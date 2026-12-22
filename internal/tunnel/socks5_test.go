package tunnel

import (
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	"AHaSSHTools/internal/config"
)

func configTunnelRuleSOCKS5(id string, listenPort int) config.TunnelRule {
	return config.TunnelRule{ID: id, Kind: config.TunnelKindSOCKS5, Name: id, ListenHost: "127.0.0.1", ListenPort: listenPort}
}

// socks5ClientRequest 构造一个 SOCKS5 CONNECT 请求并读取服务器回应。
func socks5ClientRequest(t *testing.T, conn net.Conn, host string, port int) {
	t.Helper()
	conn.Write([]byte{0x05, 0x01, 0x00})
	reply := make([]byte, 2)
	if _, err := io.ReadFull(conn, reply); err != nil {
		t.Fatal(err)
	}
	if reply[0] != 0x05 || reply[1] != 0x00 {
		t.Fatalf("握手失败: %v", reply)
	}

	request := []byte{0x05, 0x01, 0x00}
	if ip := net.ParseIP(host); ip != nil && ip.To4() != nil {
		request = append(request, 0x01)
		request = append(request, ip.To4()...)
	} else if ip := net.ParseIP(host); ip != nil && ip.To16() != nil {
		request = append(request, 0x04)
		request = append(request, ip.To16()...)
	} else {
		request = append(request, 0x03, byte(len(host)))
		request = append(request, host...)
	}
	request = append(request, byte(port>>8), byte(port&0xff))
	if _, err := conn.Write(request); err != nil {
		t.Fatal(err)
	}
}

func readSocks5Reply(t *testing.T, conn net.Conn) byte {
	t.Helper()
	reply := make([]byte, 10)
	if _, err := io.ReadFull(conn, reply); err != nil {
		t.Fatal(err)
	}
	return reply[1]
}

func TestSOCKS5ConnectForwardsBytes(t *testing.T) {
	targetPort := startEcho(t, echoHandler)
	engine := NewEngine(loopDialer{}, stubRemoteFactory{})
	t.Cleanup(engine.Close)

	rule := configTunnelRuleSOCKS5("s1", freePort(t))
	if err := engine.StartRule(rule); err != nil {
		t.Fatal(err)
	}

	conn, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(rule.ListenPort)))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))

	socks5ClientRequest(t, conn, "127.0.0.1", targetPort)
	if rep := readSocks5Reply(t, conn); rep != 0x00 {
		t.Fatalf("CONNECT 应成功，回复码 %d", rep)
	}

	conn.Write([]byte("hello"))
	got := make([]byte, 5)
	if _, err := io.ReadFull(conn, got); err != nil || string(got) != "hello" {
		t.Fatalf("SOCKS5 数据转发失败: %q %v", got, err)
	}
}

func TestSOCKS5RejectsUnsupportedCommand(t *testing.T) {
	engine := NewEngine(loopDialer{}, stubRemoteFactory{})
	t.Cleanup(engine.Close)
	rule := configTunnelRuleSOCKS5("s1", freePort(t))
	if err := engine.StartRule(rule); err != nil {
		t.Fatal(err)
	}

	conn, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(rule.ListenPort)))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(2 * time.Second))

	conn.Write([]byte{0x05, 0x01, 0x00})
	if _, err := io.ReadFull(conn, make([]byte, 2)); err != nil {
		t.Fatal(err)
	}
	// BIND 命令 0x02
	conn.Write([]byte{0x05, 0x02, 0x00, 0x01, 0, 0, 0, 0, 0, 80})
	reply := make([]byte, 10)
	if _, err := io.ReadFull(conn, reply); err != nil {
		t.Fatal(err)
	}
	if reply[1] != 0x07 {
		t.Fatalf("应返回不支持命令 0x07，实际 %d", reply[1])
	}
}

func TestSOCKS5RejectsUnknownAuthMethod(t *testing.T) {
	engine := NewEngine(loopDialer{}, stubRemoteFactory{})
	t.Cleanup(engine.Close)
	rule := configTunnelRuleSOCKS5("s1", freePort(t))
	if err := engine.StartRule(rule); err != nil {
		t.Fatal(err)
	}

	conn, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(rule.ListenPort)))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(2 * time.Second))

	conn.Write([]byte{0x05, 0x01, 0x02})
	reply := make([]byte, 2)
	if _, err := io.ReadFull(conn, reply); err != nil {
		t.Fatal(err)
	}
	if reply[0] != 0x05 || reply[1] != 0xFF {
		t.Fatalf("应拒绝认证方法，实际 %v", reply)
	}
}

func TestSOCKS5ReportsConnectionFailure(t *testing.T) {
	engine := NewEngine(loopDialer{}, stubRemoteFactory{})
	t.Cleanup(engine.Close)
	rule := configTunnelRuleSOCKS5("s1", freePort(t))
	if err := engine.StartRule(rule); err != nil {
		t.Fatal(err)
	}

	conn, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(rule.ListenPort)))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))

	// 指向一个必然关闭的端口
	dead := freePort(t)
	socks5ClientRequest(t, conn, "127.0.0.1", dead)
	if rep := readSocks5Reply(t, conn); rep == 0x00 {
		t.Fatal("目标不可达时应返回失败回复码")
	}
}

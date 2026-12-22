package tunnel

import (
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	"AHaSSHTools/internal/config"
)

type loopDialer struct{}

func (loopDialer) Dial(network, addr string) (net.Conn, error) { return net.Dial(network, addr) }

// stubRemoteFactory 模拟 SSH 服务器侧监听：在本机回环上起监听器。
type stubRemoteFactory struct{}

func (stubRemoteFactory) Listen(network, addr string) (net.Listener, error) {
	_, port, _ := net.SplitHostPort(addr)
	return net.Listen(network, net.JoinHostPort("127.0.0.1", port))
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	return port
}

func startEcho(t *testing.T, handler func(net.Conn)) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go handler(conn)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func echoHandler(conn net.Conn) {
	defer conn.Close()
	_, _ = io.Copy(conn, conn)
}

func localRule(id string, listenPort, targetPort int) config.TunnelRule {
	return config.TunnelRule{ID: id, Kind: config.TunnelKindLocal, Name: id, ListenHost: "127.0.0.1", ListenPort: listenPort, TargetHost: "127.0.0.1", TargetPort: targetPort}
}

func TestEngineLocalRuleForwardsBytes(t *testing.T) {
	targetPort := startEcho(t, echoHandler)
	engine := NewEngine(loopDialer{}, stubRemoteFactory{})
	t.Cleanup(engine.Close)

	rule := localRule("r1", freePort(t), targetPort)
	if err := engine.StartRule(rule); err != nil {
		t.Fatal(err)
	}

	conn, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(rule.ListenPort)))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, 5)
	if _, err := io.ReadFull(conn, got); err != nil || string(got) != "hello" {
		t.Fatalf("回显失败: %q %v", got, err)
	}
}

func TestEngineStopRuleReleasesPortAndConnections(t *testing.T) {
	targetPort := startEcho(t, echoHandler)
	engine := NewEngine(loopDialer{}, stubRemoteFactory{})
	t.Cleanup(engine.Close)

	listenPort := freePort(t)
	rule := localRule("r1", listenPort, targetPort)
	if err := engine.StartRule(rule); err != nil {
		t.Fatal(err)
	}

	conn, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(listenPort)))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	if err := engine.StopRule("r1"); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Read(make([]byte, 1)); err == nil {
		t.Fatal("停止后活动连接应被关闭")
	}
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(listenPort)))
	if err != nil {
		t.Fatalf("停止后端口应可重新监听: %v", err)
	}
	ln.Close()
}

func TestEnginePortConflictReportsError(t *testing.T) {
	targetPort := startEcho(t, echoHandler)
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()

	engine := NewEngine(loopDialer{}, stubRemoteFactory{})
	t.Cleanup(engine.Close)
	rule := localRule("r1", occupied.Addr().(*net.TCPAddr).Port, targetPort)
	if err := engine.StartRule(rule); err == nil {
		t.Fatal("端口被占用时应返回错误")
	}
}

func TestEngineRemoteRuleUsesRemoteListener(t *testing.T) {
	engine := NewEngine(loopDialer{}, stubRemoteFactory{})
	t.Cleanup(engine.Close)

	// 本机目标：回显服务
	localTarget := startEcho(t, echoHandler)
	rule := config.TunnelRule{ID: "r2", Kind: config.TunnelKindRemote, Name: "回连", ListenHost: "127.0.0.1", ListenPort: freePort(t), TargetHost: "127.0.0.1", TargetPort: localTarget}
	if err := engine.StartRule(rule); err != nil {
		t.Fatal(err)
	}

	conn, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(rule.ListenPort)))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(2 * time.Second))
	conn.Write([]byte("ping"))
	got := make([]byte, 4)
	if _, err := io.ReadFull(conn, got); err != nil || string(got) != "ping" {
		t.Fatalf("远程转发回显失败: %q %v", got, err)
	}
}

func TestEngineRejectsUnknownRuleID(t *testing.T) {
	engine := NewEngine(loopDialer{}, stubRemoteFactory{})
	defer engine.Close()
	if err := engine.StopRule("nope"); err != nil {
		t.Fatalf("停止不存在的规则应静默成功: %v", err)
	}
}

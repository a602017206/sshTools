package tunnel

import (
	"io"
	"net"
	"strconv"
	"sync"
	"testing"
	"time"

	"AHaSSHTools/internal/config"
)

// fakeSSHConn 用本机回环模拟 SSH 通道与远端监听。
type fakeSSHConn struct {
	closed bool
	mu     sync.Mutex
}

func (f *fakeSSHConn) Dials() Dialer                   { return loopDialer{} }
func (f *fakeSSHConn) Listener() RemoteListenerFactory { return stubRemoteFactory{} }
func (f *fakeSSHConn) Close() error {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
	return nil
}

func testRuntime(t *testing.T) *Runtime {
	t.Helper()
	rt := NewRuntime(func(*config.ConnectionConfig) (SSHConn, error) { return &fakeSSHConn{}, nil })
	t.Cleanup(rt.CloseAll)
	return rt
}

func testTunnel(rules ...config.TunnelRule) *config.ConnectionConfig {
	return &config.ConnectionConfig{ID: "t1", Name: "开发隧道", Type: "tunnel", TunnelRules: rules}
}

func TestRuntimeStartStartsAllRules(t *testing.T) {
	targetPort := startEcho(t, echoHandler)
	rt := testRuntime(t)
	tunnel := testTunnel(localRule("r1", freePort(t), targetPort))
	server := &config.ConnectionConfig{ID: "s1", Type: "ssh"}
	if err := rt.Start(tunnel, server); err != nil {
		t.Fatal(err)
	}

	state := rt.State(tunnel)
	if !state.Running || !state.Connected || len(state.Rules) != 1 || !state.Rules[0].Running {
		t.Fatalf("启动后状态不符: %+v", state)
	}

	conn, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(tunnel.TunnelRules[0].ListenPort)))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(2 * time.Second))
	conn.Write([]byte("ok"))
	got := make([]byte, 2)
	if _, err := io.ReadFull(conn, got); err != nil || string(got) != "ok" {
		t.Fatalf("规则未转发: %q %v", got, err)
	}
}

func TestRuntimeStopReleasesEverything(t *testing.T) {
	targetPort := startEcho(t, echoHandler)
	rt := testRuntime(t)
	port := freePort(t)
	tunnel := testTunnel(localRule("r1", port, targetPort))
	if err := rt.Start(tunnel, &config.ConnectionConfig{ID: "s1"}); err != nil {
		t.Fatal(err)
	}
	if err := rt.Stop(tunnel.ID); err != nil {
		t.Fatal(err)
	}
	if state := rt.State(tunnel); state.Running {
		t.Fatalf("停止后不应运行: %+v", state)
	}
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		t.Fatalf("端口应已释放: %v", err)
	}
	ln.Close()
}

func TestRuntimeRejectsInvalidConfigAndDuplicateStart(t *testing.T) {
	rt := testRuntime(t)
	empty := testTunnel()
	if err := rt.Start(empty, &config.ConnectionConfig{ID: "s1"}); err == nil {
		t.Fatal("没有规则时应拒绝启动")
	}

	targetPort := startEcho(t, echoHandler)
	tunnel := testTunnel(localRule("r1", freePort(t), targetPort))
	if err := rt.Start(tunnel, &config.ConnectionConfig{ID: "s1"}); err != nil {
		t.Fatal(err)
	}
	if err := rt.Start(tunnel, &config.ConnectionConfig{ID: "s1"}); err == nil {
		t.Fatal("重复启动应被拒绝")
	}
}

func TestRuntimeSingleRuleFailureIsIsolated(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	targetPort := startEcho(t, echoHandler)

	rt := testRuntime(t)
	tunnel := testTunnel(
		localRule("r1", freePort(t), targetPort),
		localRule("r2", occupied.Addr().(*net.TCPAddr).Port, targetPort),
	)
	if err := rt.Start(tunnel, &config.ConnectionConfig{ID: "s1"}); err != nil {
		t.Fatal(err)
	}
	state := rt.State(tunnel)
	running := map[string]bool{}
	for _, rule := range state.Rules {
		running[rule.Rule.ID] = rule.Running
	}
	if !running["r1"] || running["r2"] {
		t.Fatalf("应只有 r1 运行: %+v", state.Rules)
	}
	if len(state.Rules) != 2 || state.Rules[1].Rule.ID != "r2" || state.Rules[1].Error == "" {
		t.Fatalf("首次监听失败的规则应保留在原位置并显示错误: %+v", state.Rules)
	}
	occupied.Close()
	if err := rt.StartRule(tunnel, "r2"); err != nil {
		t.Fatal(err)
	}
	state = rt.State(tunnel)
	if len(state.Rules) != 2 || !state.Rules[0].Running || !state.Rules[1].Running ||
		state.Rules[1].Rule.ID != "r2" || state.Rules[1].Error != "" {
		t.Fatalf("重试应恢复原规则，并清除监听错误: %+v", state.Rules)
	}
}

func TestRuntimeMissingServerConfig(t *testing.T) {
	rt := testRuntime(t)
	if err := rt.Start(testTunnel(localRule("r1", freePort(t), freePort(t))), nil); err == nil {
		t.Fatal("缺少服务器配置应报错")
	}
}

func TestRuntimeStopRuleIndependent(t *testing.T) {
	targetPort := startEcho(t, echoHandler)
	rt := testRuntime(t)
	tunnel := testTunnel(localRule("r1", freePort(t), targetPort), localRule("r2", freePort(t), targetPort))
	if err := rt.Start(tunnel, &config.ConnectionConfig{ID: "s1"}); err != nil {
		t.Fatal(err)
	}
	if err := rt.StopRule(tunnel.ID, "r1"); err != nil {
		t.Fatal(err)
	}
	state := rt.State(tunnel)
	for _, rule := range state.Rules {
		if rule.Rule.ID == "r1" && rule.Running {
			t.Fatal("r1 应已停止")
		}
		if rule.Rule.ID == "r2" && !rule.Running {
			t.Fatal("r2 应仍在运行")
		}
	}
	if err := rt.StartRule(tunnel, "r1"); err != nil {
		t.Fatal(err)
	}
}

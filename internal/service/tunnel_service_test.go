package service

import (
	"testing"

	"AHaSSHTools/internal/config"
)

func tunnelConfig(id, serverID string, rules []config.TunnelRule) config.ConnectionConfig {
	return config.ConnectionConfig{
		ID:          id,
		Name:        "开发隧道",
		Type:        "tunnel",
		Metadata:    map[string]string{"server_connection_id": serverID},
		TunnelRules: rules,
	}
}

func newTunnelTestService(t *testing.T) *TunnelService {
	t.Helper()
	cm := config.NewFallbackConfigManager()
	svc := NewConnectionService(cm, nil)
	if err := svc.AddConnection(config.ConnectionConfig{ID: "ssh1", Name: "服务器", Type: "ssh", Host: "127.0.0.1", Port: 22, User: "root", AuthType: "key", KeyPath: "/tmp/key"}); err != nil {
		t.Fatal(err)
	}
	ts := NewTunnelService(svc)
	t.Cleanup(ts.CloseAll)
	return ts
}

func TestTunnelServiceRejectsMissingServer(t *testing.T) {
	ts := newTunnelTestService(t)
	svc := ts.connections
	if err := svc.AddConnection(tunnelConfig("t1", "", []config.TunnelRule{{
		ID: "r1", Kind: config.TunnelKindSOCKS5, Name: "代理", ListenHost: "127.0.0.1", ListenPort: 1080,
	}})); err != nil {
		t.Fatal(err)
	}
	if err := ts.Start("t1"); err == nil {
		t.Fatal("未选择服务器时应报错")
	}
}

func TestTunnelServiceRejectsUnknownServerAndNonTunnel(t *testing.T) {
	ts := newTunnelTestService(t)
	svc := ts.connections
	if err := svc.AddConnection(tunnelConfig("t2", "missing", []config.TunnelRule{{
		ID: "r1", Kind: config.TunnelKindSOCKS5, Name: "代理", ListenHost: "127.0.0.1", ListenPort: 1080,
	}})); err != nil {
		t.Fatal(err)
	}
	if err := ts.Start("t2"); err == nil {
		t.Fatal("服务器不存在时应报错")
	}
	if err := ts.Start("ssh1"); err == nil {
		t.Fatal("SSH 连接不能按隧道启动")
	}
}

func TestTunnelServiceRejectsInvalidRules(t *testing.T) {
	ts := newTunnelTestService(t)
	svc := ts.connections
	if err := svc.AddConnection(tunnelConfig("t3", "ssh1", nil)); err != nil {
		t.Fatal(err)
	}
	if err := ts.Start("t3"); err == nil {
		t.Fatal("没有规则时应报错")
	}
}

func TestTunnelServiceStatusWithoutRunning(t *testing.T) {
	ts := newTunnelTestService(t)
	svc := ts.connections
	if err := svc.AddConnection(tunnelConfig("t4", "ssh1", []config.TunnelRule{{
		ID: "r1", Kind: config.TunnelKindSOCKS5, Name: "代理", ListenHost: "127.0.0.1", ListenPort: 1080,
	}})); err != nil {
		t.Fatal(err)
	}
	state, err := ts.Status("t4")
	if err != nil {
		t.Fatal(err)
	}
	if state.Running || len(state.Rules) != 1 || state.Rules[0].Running {
		t.Fatalf("未启动状态不符: %+v", state)
	}
}

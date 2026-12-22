package config

import (
	"encoding/json"
	"strings"
	"testing"
)

func validLocalRule() TunnelRule {
	return TunnelRule{ID: "r1", Kind: TunnelKindLocal, Name: "数据库", ListenHost: "127.0.0.1", ListenPort: 13306, TargetHost: "127.0.0.1", TargetPort: 3306}
}

func TestValidateTunnelRulesAcceptsAllKinds(t *testing.T) {
	rules := []TunnelRule{
		validLocalRule(),
		{ID: "r2", Kind: TunnelKindRemote, Name: "回连", ListenHost: "127.0.0.1", ListenPort: 18080, TargetHost: "127.0.0.1", TargetPort: 8080},
		{ID: "r3", Kind: TunnelKindSOCKS5, Name: "代理", ListenHost: "127.0.0.1", ListenPort: 1080},
	}
	if err := ValidateTunnelRules(rules); err != nil {
		t.Fatalf("合法规则应通过校验: %v", err)
	}
	if err := ValidateTunnelRules(nil); err == nil {
		t.Fatal("没有规则时应拒绝保存")
	}
}

func TestValidateTunnelRulesRejectsInvalid(t *testing.T) {
	cases := map[string][]TunnelRule{
		"未知类型":    {{ID: "a", Kind: "dynamic", Name: "x", ListenHost: "127.0.0.1", ListenPort: 1080}},
		"端口越界":    {{ID: "a", Kind: TunnelKindSOCKS5, Name: "x", ListenHost: "127.0.0.1", ListenPort: 70000}},
		"端口为零":    {{ID: "a", Kind: TunnelKindSOCKS5, Name: "x", ListenHost: "127.0.0.1", ListenPort: 0}},
		"缺少名称":    {{ID: "a", Kind: TunnelKindSOCKS5, Name: "  ", ListenHost: "127.0.0.1", ListenPort: 1080}},
		"缺少监听地址":  {{ID: "a", Kind: TunnelKindSOCKS5, Name: "x", ListenPort: 1080}},
		"本地转发缺目标": {{ID: "a", Kind: TunnelKindLocal, Name: "x", ListenHost: "127.0.0.1", ListenPort: 1080, TargetPort: 80}},
		"重复监听":    {validLocalRule(), {ID: "b", Kind: TunnelKindRemote, Name: "y", ListenHost: "127.0.0.1", ListenPort: 13306, TargetHost: "127.0.0.1", TargetPort: 8080}},
	}
	for name, rules := range cases {
		if err := ValidateTunnelRules(rules); err == nil {
			t.Fatalf("%s 应被拒绝", name)
		}
	}
}

func TestConnectionConfigTunnelRulesJSON(t *testing.T) {
	conn := ConnectionConfig{ID: "t1", Name: "开发隧道", Type: "tunnel", TunnelRules: []TunnelRule{validLocalRule()}}
	data, err := json.Marshal(conn)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"tunnel_rules"`) {
		t.Fatalf("序列化应包含 tunnel_rules: %s", data)
	}
	var back ConnectionConfig
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if len(back.TunnelRules) != 1 || back.TunnelRules[0].ListenPort != 13306 {
		t.Fatalf("规则未能往返: %+v", back.TunnelRules)
	}
}

func TestLegacyConfigWithoutTunnelRulesStillLoads(t *testing.T) {
	var conn ConnectionConfig
	if err := json.Unmarshal([]byte(`{"id":"ssh1","name":"服务器","type":"ssh","host":"10.0.0.1","port":22}`), &conn); err != nil {
		t.Fatalf("旧配置应能反序列化: %v", err)
	}
	if len(conn.TunnelRules) != 0 {
		t.Fatalf("旧配置不应凭空产生规则: %+v", conn.TunnelRules)
	}
}

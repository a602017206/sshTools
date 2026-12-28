package service

import (
	"testing"

	"AHaSSHTools/internal/config"
)

func TestSSHJumpConfig(t *testing.T) {
	assets := &fakeDockerAssets{conns: map[string]config.ConnectionConfig{
		"key":      {Type: "ssh", Host: "jump", User: "user", AuthType: "key", KeyPath: "private"},
		"password": {Type: "ssh", Host: "jump", User: "user", AuthType: "password", Port: 2022},
		"db":       {Type: "database"},
		"cycle":    {Type: "ssh", Metadata: map[string]string{"jump_connection_id": "cycle"}},
		"nested":   {Type: "ssh", Host: "two", User: "second", AuthType: "key", KeyPath: "protected", Metadata: map[string]string{"jump_connection_id": "password"}},
	}, passwords: map[string]string{"password": "saved"}}
	for _, id := range []string{"", "missing", "db", "cycle"} {
		if _, err := sshJumpConfig(assets, id, ""); err == nil {
			t.Errorf("accepted invalid jump %q", id)
		}
	}
	chain, err := resolveJumpChain(assets, "nested", map[string]string{"nested": "phrase", "password": "outer"})
	if err != nil || chain.Jump == nil || chain.Passphrase != "phrase" || chain.Jump.Password != "outer" || chain.Jump.Jump != nil {
		t.Fatal("错误的跳板路径或凭据", err)
	}
	key, err := sshJumpConfig(assets, "key", "temporary")
	if err != nil || key.Port != 22 || key.KeyPath != "private" || key.Passphrase != "temporary" || key.Password != "" {
		t.Fatal("key settings")
	}
	for secret, want := range map[string]string{"": "saved", "once": "once"} {
		cfg, err := sshJumpConfig(assets, "password", secret)
		if err != nil || cfg.Password != want || cfg.Port != 2022 || cfg.Passphrase != "" {
			t.Fatal("password settings")
		}
	}
}

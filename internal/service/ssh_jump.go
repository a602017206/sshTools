package service

import (
	"fmt"

	"AHaSSHTools/internal/config"
	"AHaSSHTools/internal/ssh"
)

type sshAssetStore interface {
	GetConnection(id string) (config.ConnectionConfig, error)
	GetPassword(id string) (string, error)
}

// SSHLogin 将单次认证参数转换为连接配置，不写入连接资产。
func SSHLogin(host string, port int, user, authType, value, passphrase string) *ssh.Config {
	cfg := &ssh.Config{Host: host, Port: port, User: user}
	if authType == "key" {
		cfg.KeyPath = value
		cfg.Passphrase = passphrase
	} else {
		cfg.Password = value
	}
	return cfg
}

// JumpConfig 兼容已有单跳接口，上游沿用已保存的认证设置。
func (s *ConnectionService) JumpConfig(id, secret string) (*ssh.Config, error) {
	return sshJumpConfig(s, id, secret)
}
func sshJumpConfig(assets sshAssetStore, id, secret string) (*ssh.Config, error) {
	return resolveJumpChain(assets, id, map[string]string{id: secret})
}

func (s *ConnectionService) Route(cfg *ssh.Config, id string, secrets map[string]string) error {
	cfg.HostKeys = s.HostKeys
	if id == "" {
		return nil
	}
	jump, err := resolveJumpChain(s, id, secrets)
	if err != nil {
		return err
	}
	cfg.Jump = jump
	return nil
}

func resolveJumpChain(assets sshAssetStore, id string, secrets map[string]string) (*ssh.Config, error) {
	if id == "" {
		return nil, fmt.Errorf("未选择 SSH 跳板机")
	}
	var route *ssh.Config
	next := &route
	seen := map[string]bool{}
	for id != "" {
		if seen[id] {
			return nil, fmt.Errorf("SSH 跳板存在循环引用")
		}
		if len(seen) >= ssh.MaxJumps {
			return nil, fmt.Errorf("SSH 最多支持 %d 跳", ssh.MaxJumps)
		}
		seen[id] = true
		asset, err := assets.GetConnection(id)
		if err != nil || (asset.Type != "" && asset.Type != "ssh") {
			return nil, fmt.Errorf("跳板机不存在或类型不正确，请重新选择")
		}
		port := asset.Port
		if port == 0 {
			port = 22
		}
		secret := secrets[id]
		if asset.AuthType == "key" {
			*next = SSHLogin(asset.Host, port, asset.User, "key", asset.KeyPath, secret)
		} else {
			if secret == "" {
				secret, err = assets.GetPassword(id)
			}
			if err != nil || secret == "" {
				return nil, fmt.Errorf("请输入跳板机「%s」的密码或先保存密码", asset.Name)
			}
			*next = SSHLogin(asset.Host, port, asset.User, "password", secret, "")
		}
		next = &(*next).Jump
		id = asset.Metadata["jump_connection_id"]
	}
	return route, nil
}

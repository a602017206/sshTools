package service

import (
	"fmt"

	"AHaSSHTools/internal/config"
	"AHaSSHTools/internal/ssh"
	"AHaSSHTools/internal/tunnel"
)

// TunnelService 负责隧道配置解析、凭据获取与运行时调用。
type TunnelService struct {
	connections *ConnectionService
	runtime     *tunnel.Runtime
}

func NewTunnelService(connections *ConnectionService) *TunnelService {
	return &TunnelService{
		connections: connections,
		runtime: tunnel.NewRuntime(func(cfg *config.ConnectionConfig) (tunnel.SSHConn, error) {
			var jump *ssh.Config
			if id := cfg.Metadata["jump_connection_id"]; id != "" {
				var err error
				jump, err = connections.JumpConfig(id, "")
				if err != nil {
					return nil, err
				}
			}
			return dialTunnelSSH(cfg, jump, connections.HostKeys)
		}),
	}
}

// dialTunnelSSH 使用已保存的 SSH 连接配置建立不申请 PTY 的后台连接。
func dialTunnelSSH(cfg *config.ConnectionConfig, jump *ssh.Config, keys *ssh.HostKeys) (tunnel.SSHConn, error) {
	sshConfig := &ssh.Config{
		Jump: jump, HostKeys: keys,
		Host: cfg.Host,
		Port: cfg.Port,
		User: cfg.User,
	}
	if cfg.AuthType == "key" {
		sshConfig.KeyPath = cfg.KeyPath
	} else {
		sshConfig.Password = cfg.TunnelPassword
	}
	client, err := ssh.NewClient(sshConfig)
	if err != nil {
		return nil, err
	}
	if err := client.Connect(); err != nil {
		return nil, err
	}
	return sshConnAdapter{client: client}, nil
}

type sshConnAdapter struct {
	client *ssh.Client
}

func (a sshConnAdapter) Dials() tunnel.Dialer { return a.client }
func (a sshConnAdapter) Listener() tunnel.RemoteListenerFactory {
	return a.client
}
func (a sshConnAdapter) Close() error { return a.client.Close() }

// tunnelItem 仅加载规则，不依赖 SSH 服务器或凭据。
func (s *TunnelService) tunnelItem(tunnelID string) (*config.ConnectionConfig, error) {
	item, err := s.connections.GetConnection(tunnelID)
	if err != nil {
		return nil, err
	}
	if item.Type != "tunnel" {
		return nil, fmt.Errorf("连接 %s 不是隧道类型", tunnelID)
	}
	if err := config.ValidateTunnelRules(item.TunnelRules); err != nil {
		return nil, err
	}
	return &item, nil
}

func (s *TunnelService) tunnelServer(item *config.ConnectionConfig) (*config.ConnectionConfig, error) {
	serverID := item.Metadata["server_connection_id"]
	if serverID == "" {
		return nil, fmt.Errorf("隧道「%s」未选择 SSH 服务器", item.Name)
	}
	if serverID == item.ID {
		return nil, fmt.Errorf("隧道关联了自身，请编辑隧道并重新选择 SSH 服务器")
	}
	server, err := s.connections.GetConnection(serverID)
	if err != nil {
		return nil, fmt.Errorf("关联的 SSH 服务器不存在，请重新选择服务器")
	}
	if server.Type != "ssh" && server.Type != "" {
		return nil, fmt.Errorf("关联的连接不是 SSH 服务器，请重新选择服务器")
	}
	return &server, nil
}

// ValidateConfig 在保存前检查隧道关联，不连接服务器。
func (s *TunnelService) ValidateConfig(item config.ConnectionConfig) error {
	if err := config.ValidateTunnelRules(item.TunnelRules); err != nil {
		return err
	}
	_, err := s.tunnelServer(&item)
	return err
}

// Start 启动整条隧道，只有此处需要建立新的 SSH 连接并读取凭据。
func (s *TunnelService) Start(tunnelID string) error {
	item, err := s.tunnelItem(tunnelID)
	if err != nil {
		return err
	}
	server, err := s.tunnelServer(item)
	if err != nil {
		return err
	}
	password := server.TunnelPassword
	if password == "" && server.AuthType != "key" {
		stored, getErr := s.connections.GetPassword(server.ID)
		if getErr != nil || stored == "" {
			return fmt.Errorf("SSH 服务器「%s」没有可用密码，请先在连接中保存密码", server.Name)
		}
		password = stored
	}
	server.TunnelPassword = password
	return s.runtime.Start(item, server)
}

// Stop 停止隧道。
func (s *TunnelService) Stop(tunnelID string) error {
	return s.runtime.Stop(tunnelID)
}

// StartRule 启动单条规则。
func (s *TunnelService) StartRule(tunnelID, ruleID string) error {
	item, err := s.tunnelItem(tunnelID)
	if err != nil {
		return err
	}
	return s.runtime.StartRule(item, ruleID)
}

// StopRule 停止单条规则。
func (s *TunnelService) StopRule(tunnelID, ruleID string) error {
	return s.runtime.StopRule(tunnelID, ruleID)
}

// Status 返回隧道当前状态；未运行时也返回配置中的规则。
func (s *TunnelService) Status(tunnelID string) (tunnel.TunnelState, error) {
	item, err := s.tunnelItem(tunnelID)
	if err != nil {
		return tunnel.TunnelState{}, err
	}
	state := s.runtime.State(item)
	if !state.Running {
		if _, err := s.tunnelServer(item); err != nil {
			state.Error = err.Error()
		}
	}
	return state, nil
}

// CloseAll 应用退出时回收全部隧道。
func (s *TunnelService) CloseAll() {
	if s == nil || s.runtime == nil {
		return
	}
	s.runtime.CloseAll()
}

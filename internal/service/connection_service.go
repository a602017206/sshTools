package service

import (
	"fmt"

	"AHaSSHTools/internal/config"
	"AHaSSHTools/internal/ssh"
	"AHaSSHTools/internal/store"
	"github.com/google/uuid"
)

// ConnectionService handles SSH connection management operations
type ConnectionService struct {
	HostKeys        *ssh.HostKeys
	configManager   *config.ConfigManager
	credentialStore *store.CredentialStore
}

// NewConnectionService creates a new connection service
func NewConnectionService(cm *config.ConfigManager, cs *store.CredentialStore) *ConnectionService {
	return &ConnectionService{
		configManager:   cm,
		credentialStore: cs,
	}
}

// GetConnections returns all saved connections
func (s *ConnectionService) GetConnections() ([]config.ConnectionConfig, error) {
	if s.configManager == nil {
		return []config.ConnectionConfig{}, nil
	}
	return s.configManager.GetConfig().Connections, nil
}

// GetConnection retrieves a single connection by ID
func (s *ConnectionService) GetConnection(id string) (config.ConnectionConfig, error) {
	if s.configManager == nil {
		return config.ConnectionConfig{}, fmt.Errorf("config manager not initialized")
	}
	return s.configManager.GetConnection(id)
}

// AddConnection adds a new SSH connection
func (s *ConnectionService) AddConnection(conn config.ConnectionConfig) error {
	if s.configManager == nil {
		return fmt.Errorf("config manager not initialized")
	}
	return s.configManager.AddConnection(conn)
}

// UpdateConnection updates an existing SSH connection
func (s *ConnectionService) UpdateConnection(conn config.ConnectionConfig) error {
	if s.configManager == nil {
		return fmt.Errorf("config manager not initialized")
	}
	return s.configManager.UpdateConnection(conn)
}

// RemoveConnection removes an SSH connection and its saved password
func (s *ConnectionService) RemoveConnection(id string) error {
	if s.configManager == nil {
		return fmt.Errorf("config manager not initialized")
	}
	if err := s.configManager.RemoveConnection(id); err != nil {
		return err
	}
	// 连带删除保存的密码；删密码失败不阻断连接删除本身
	if s.credentialStore != nil {
		_ = s.credentialStore.Delete(id)
	}
	return nil
}

// EnsureConnectionIDs 给历史数据中缺少 ID 的连接补生成 ID 并落盘。
// 早期移动端新增连接时传了空 ID，导致按 ID 的删除/更新全部失效；
// 服务启动时调用一次本方法即可修复存量数据。
func (s *ConnectionService) EnsureConnectionIDs() error {
	if s.configManager == nil {
		return fmt.Errorf("config manager not initialized")
	}
	cfg := s.configManager.GetConfig()
	changed := false
	for i := range cfg.Connections {
		if cfg.Connections[i].ID == "" {
			cfg.Connections[i].ID = uuid.NewString()
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return s.configManager.Save()
}

// TestConnection tests an SSH connection
// authType: "password" or "key"
// authValue: password for password auth, or key file path for key auth
// passphrase: passphrase for encrypted keys (optional)
func (s *ConnectionService) TestConnection(host string, port int, user, authType, authValue, passphrase string) error {
	cfg := SSHLogin(host, port, user, authType, authValue, passphrase)
	cfg.HostKeys = s.HostKeys
	return TestSSHLogin(cfg)
}

// TestSSHLogin tests the same connection path used by the desktop shell.
func TestSSHLogin(sshConfig *ssh.Config) error {

	client, err := ssh.NewClient(sshConfig)
	if err != nil {
		return fmt.Errorf("failed to create client: %w", err)
	}

	if err := client.Connect(); err != nil {
		return fmt.Errorf("connection failed: %w", err)
	}

	client.Close()
	return nil
}

// SavePassword saves a password for a connection (encrypted)
func (s *ConnectionService) SavePassword(connectionID, password string) error {
	if s.credentialStore == nil {
		return fmt.Errorf("credential store not initialized")
	}
	return s.credentialStore.Store(connectionID, password)
}

// GetPassword retrieves a saved password for a connection
func (s *ConnectionService) GetPassword(connectionID string) (string, error) {
	if s.credentialStore == nil {
		return "", fmt.Errorf("credential store not initialized")
	}
	return s.credentialStore.Get(connectionID)
}

// GetEncryptedPassword returns the encrypted password without decrypting
func (s *ConnectionService) GetEncryptedPassword(connectionID string) (string, error) {
	if s.credentialStore == nil {
		return "", fmt.Errorf("credential store not initialized")
	}
	return s.credentialStore.GetEncrypted(connectionID)
}

// HasPassword checks if a password is saved for a connection
func (s *ConnectionService) HasPassword(connectionID string) bool {
	if s.credentialStore == nil {
		return false
	}
	return s.credentialStore.Has(connectionID)
}

// DeletePassword removes a saved password for a connection
func (s *ConnectionService) DeletePassword(connectionID string) error {
	if s.credentialStore == nil {
		return fmt.Errorf("credential store not initialized")
	}
	return s.credentialStore.Delete(connectionID)
}

// StoreEncryptedPassword stores an already-encrypted password
func (s *ConnectionService) StoreEncryptedPassword(connectionID, encrypted string) error {
	if s.credentialStore == nil {
		return fmt.Errorf("credential store not initialized")
	}
	return s.credentialStore.StoreEncrypted(connectionID, encrypted)
}

package service

import (
	"fmt"
	"time"

	"AHaSSHTools/internal/ssh"
)

// OutputCallback is a callback function for SSH output
type OutputCallback func(data []byte)

// CloseCallback is called when a session exits from the remote/local side.
type CloseCallback func(err error)

// SessionService handles SSH session operations
type SessionService struct {
	sessionManager *ssh.SessionManager
	HostKeys       *ssh.HostKeys
}

// NewSessionService creates a new session service
func NewSessionService(sm *ssh.SessionManager) *SessionService {
	return &SessionService{
		sessionManager: sm,
	}
}

// ConnectSSH creates and starts an SSH session
// authType: "password" or "key"
// authValue: password for password auth, or key file path for key auth
// passphrase: passphrase for encrypted keys (optional)
// outputCallback: callback function for SSH output data
func (s *SessionService) ConnectSSH(sessionID, host string, port int, user, authType, authValue, passphrase string, cols, rows int, outputCallback OutputCallback, closeCallback CloseCallback) error {
	cfg := SSHLogin(host, port, user, authType, authValue, passphrase)
	cfg.HostKeys = s.HostKeys
	return s.StartSSH(sessionID, cfg, cols, rows, outputCallback, closeCallback)
}

// StartSSH opens a shell with a fully resolved SSH route.
func (s *SessionService) StartSSH(sessionID string, sshConfig *ssh.Config, cols, rows int, outputCallback OutputCallback, closeCallback CloseCallback) error {

	// Create session
	_, err := s.sessionManager.CreateSession(sessionID, sshConfig)
	if err != nil {
		return fmt.Errorf("failed to create session: %w", err)
	}

	// Start shell with output handler
	err = s.sessionManager.StartShell(sessionID, cols, rows, outputCallback, closeCallback)
	if err != nil {
		s.sessionManager.CloseSession(sessionID)
		return fmt.Errorf("failed to start shell: %w", err)
	}

	return nil
}

// StartCWDTracking 只为桌面端已打开的 SSH 会话初始化目录跟踪。
func (s *SessionService) StartCWDTracking(sessionID string) {
	managed, err := s.sessionManager.GetSession(sessionID)
	if err != nil || managed.Type != ssh.SessionTypeSSH {
		return
	}
	go func() {
		if err := managed.SetupCWDTracking(); err != nil {
			fmt.Printf("Failed to setup CWD tracking for session %s: %v\n", sessionID, err)
		}
	}()
}

// SendData sends data to an SSH session
func (s *SessionService) SendData(sessionID string, data string) error {
	return s.sessionManager.WriteToSession(sessionID, []byte(data))
}

// SendDataBytes sends raw bytes to an SSH session
func (s *SessionService) SendDataBytes(sessionID string, data []byte) error {
	return s.sessionManager.WriteToSession(sessionID, data)
}

// SendLocalData sends data to a local shell session
func (s *SessionService) SendLocalData(sessionID string, data string) error {
	return s.sessionManager.WriteToLocalSession(sessionID, []byte(data))
}

// SendLocalDataBytes sends raw bytes to a local shell session
func (s *SessionService) SendLocalDataBytes(sessionID string, data []byte) error {
	return s.sessionManager.WriteToLocalSession(sessionID, data)
}

// ResizeLocalTerminal resizes terminal for a local shell session
func (s *SessionService) ResizeLocalTerminal(sessionID string, cols, rows int) error {
	return s.sessionManager.ResizeLocalSession(sessionID, cols, rows)
}

// ResizeTerminal resizes the terminal for an SSH session
func (s *SessionService) ResizeTerminal(sessionID string, cols, rows int) error {
	return s.sessionManager.ResizeSession(sessionID, cols, rows)
}

// CloseSession closes an SSH session
func (s *SessionService) CloseSession(sessionID string) error {
	return s.sessionManager.CloseSession(sessionID)
}

// CloseAllSessions closes every active SSH/local session.
func (s *SessionService) CloseAllSessions() error {
	if s == nil || s.sessionManager == nil {
		return nil
	}
	return s.sessionManager.CloseAllSessions()
}

// ListSessions returns all active session IDs
func (s *SessionService) ListSessions() []string {
	return s.sessionManager.ListSessions()
}

// ExecuteCommand runs a command on the session connection without using the user PTY.
func (s *SessionService) ExecuteCommand(sessionID, cmd string, timeout time.Duration) (string, string, error) {
	return s.sessionManager.ExecuteCommand(sessionID, cmd, timeout)
}

// GetSFTPClient gets or creates an SFTP client for a session
func (s *SessionService) GetSFTPClient(sessionID string) (*ssh.SFTPClient, error) {
	return s.sessionManager.GetOrCreateSFTPClient(sessionID)
}

// ConnectLocalShell creates and starts a local shell session
func (s *SessionService) ConnectLocalShell(sessionID string, shellType string, cols, rows int, outputCallback OutputCallback, closeCallback CloseCallback) error {
	_, err := s.sessionManager.CreateLocalSession(sessionID, shellType)
	if err != nil {
		return fmt.Errorf("failed to create local session: %w", err)
	}

	err = s.sessionManager.StartLocalShell(sessionID, cols, rows, outputCallback, closeCallback)
	if err != nil {
		s.sessionManager.CloseSession(sessionID)
		return fmt.Errorf("failed to start local shell: %w", err)
	}

	return nil
}

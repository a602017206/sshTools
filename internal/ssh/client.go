package ssh

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"time"

	cryptossh "golang.org/x/crypto/ssh"
)

// sshDial is used by Connect; tests may stub slow dials.
var sshDial = dialWithHandshakeTimeout

func dialWithHandshakeTimeout(network, addr string, config *cryptossh.ClientConfig) (*cryptossh.Client, error) {
	conn, err := net.DialTimeout(network, addr, config.Timeout)
	if err != nil {
		return nil, err
	}
	if config.Timeout > 0 {
		if err = conn.SetDeadline(time.Now().Add(config.Timeout)); err != nil {
			conn.Close()
			return nil, err
		}
		defer conn.SetDeadline(time.Time{})
	}
	return handshake(conn, addr, config)
}

func handshake(conn net.Conn, addr string, config *cryptossh.ClientConfig) (*cryptossh.Client, error) {
	cc, channels, requests, err := cryptossh.NewClientConn(conn, addr, config)
	if err != nil {
		conn.Close()
		return nil, err
	}
	return cryptossh.NewClient(cc, channels, requests), nil
}

// Client represents an SSH client
type Client struct {
	config   *cryptossh.ClientConfig
	client   *cryptossh.Client
	address  string
	jump     *Client
	route    []string
	identity string
}

// Config holds SSH connection configuration
type Config struct {
	Host       string
	Port       int
	User       string
	Password   string
	KeyPath    string
	Passphrase string // Passphrase for encrypted private keys
	Timeout    time.Duration
	Jump       *Config
	HostKeys   *HostKeys
}

const MaxJumps = 8

func NewClient(cfg *Config) (*Client, error) {
	return newClient(cfg, cfg.HostKeys, 0)
}

func newClient(cfg *Config, trust *HostKeys, depth int) (*Client, error) {
	if depth > MaxJumps {
		return nil, fmt.Errorf("SSH 跳板存在循环或超过 %d 跳", MaxJumps)
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 30 * time.Second
	}

	address := net.JoinHostPort(cfg.Host, fmt.Sprint(cfg.Port))
	var jump *Client
	if cfg.Jump != nil {
		var err error
		jump, err = newClient(cfg.Jump, trust, depth+1)
		if err != nil {
			return nil, fmt.Errorf("跳板机认证配置错误: %w", err)
		}
	}

	route := []string{strings.ToLower(address)}
	identity := ""
	var verified string
	if jump != nil {
		route = append(append([]string(nil), jump.route...), route...)
		identity = jump.identity
	}
	// Build auth methods
	var authMethods []cryptossh.AuthMethod

	// Try key-based authentication first (if key path is provided)
	if cfg.KeyPath != "" {
		keyAuth, err := getKeyAuth(cfg.KeyPath, cfg.Passphrase)
		if err != nil {
			return nil, fmt.Errorf("failed to load SSH key: %w", err)
		}
		authMethods = append(authMethods, keyAuth)
	}

	// Add password authentication
	if cfg.Password != "" {
		authMethods = append(authMethods, cryptossh.Password(cfg.Password))

		// Add keyboard-interactive authentication (some servers require this instead of password)
		authMethods = append(authMethods, cryptossh.KeyboardInteractive(func(user, instruction string, questions []string, echos []bool) ([]string, error) {
			answers := make([]string, len(questions))
			for i := range questions {
				answers[i] = cfg.Password
			}
			return answers, nil
		}))
	}

	if len(authMethods) == 0 {
		return nil, fmt.Errorf("no authentication method provided (need password or key path)")
	}

	c := &Client{address: address, jump: jump, route: route}
	config := &cryptossh.ClientConfig{
		User: cfg.User,
		Auth: authMethods,
		HostKeyCallback: func(_ string, _ net.Addr, key cryptossh.PublicKey) error {
			if verified != "" {
				if cryptossh.FingerprintSHA256(key) != verified {
					return ErrHostKey
				}
				return nil
			}
			if err := trust.Verify(route, key); err != nil {
				return err
			}
			verified = cryptossh.FingerprintSHA256(key)
			if jump != nil {
				identity = jump.identity
			}
			c.identity = fmt.Sprintf("%s%q@%q:%s;", identity, cfg.User, route[len(route)-1], cryptossh.FingerprintSHA256(key))
			return nil
		},
		Timeout: cfg.Timeout,
	}

	c.config = config
	return c, nil
}

// Connect establishes SSH connection
func (c *Client) Connect() error {
	if c.jump != nil {
		if err := c.jump.Connect(); err != nil {
			return fmt.Errorf("连接跳板机失败: %w", err)
		}
		// SSH 转发的 net.Conn 不支持 deadline，超时直接关闭本次专用的跳板连接。
		timer := time.AfterFunc(c.config.Timeout, func() { c.jump.Close() })
		conn, err := c.jump.Dial("tcp", c.address)
		if err == nil {
			c.client, err = handshake(conn, c.address, c.config)
		}
		if !timer.Stop() {
			c.Close()
			return errors.New("通过跳板机连接目标超时")
		}
		if err != nil {
			c.Close()
			return fmt.Errorf("通过跳板机连接目标失败: %w", err)
		}
		return nil
	}
	client, err := sshDial("tcp", c.address, c.config)
	if err != nil {
		return fmt.Errorf("failed to connect: %w", err)
	}
	c.client = client
	return nil
}

// Close closes the SSH connection
func (c *Client) Close() error {
	if c.jump != nil {
		_ = c.jump.Close()
	}
	if c.client != nil {
		return c.client.Close()
	}
	return nil
}

// IsConnected checks if client is connected
func (c *Client) IsConnected() bool {
	return c.client != nil
}

// Dial opens a connection to addr on the remote host over the SSH connection.
func (c *Client) Dial(network, addr string) (net.Conn, error) {
	if c.client == nil {
		return nil, fmt.Errorf("ssh client not connected")
	}
	return c.client.Dial(network, addr)
}

// Listen asks the remote server to listen on addr (remote port forwarding).
func (c *Client) Listen(network, addr string) (net.Listener, error) {
	if c.client == nil {
		return nil, fmt.Errorf("ssh client not connected")
	}
	return c.client.Listen(network, addr)
}

// CombinedOutput runs cmd in a new session on the remote host and returns
// its combined stdout and stderr. It does not allocate a PTY.
func (c *Client) CombinedOutput(cmd string) ([]byte, error) {
	if c.client == nil {
		return nil, fmt.Errorf("ssh client not connected")
	}
	session, err := c.client.NewSession()
	if err != nil {
		return nil, fmt.Errorf("failed to create ssh session: %w", err)
	}
	defer session.Close()
	return session.CombinedOutput(cmd)
}

// StreamOutput starts cmd in a new session (no PTY) and returns a reader that
// yields its merged stdout and stderr as they arrive. Closing the reader tears
// down the session, which terminates the remote command.
func (c *Client) StreamOutput(cmd string) (io.ReadCloser, error) {
	if c.client == nil {
		return nil, fmt.Errorf("ssh client not connected")
	}
	session, err := c.client.NewSession()
	if err != nil {
		return nil, fmt.Errorf("failed to create ssh session: %w", err)
	}
	pr, pw := io.Pipe()
	// io.Pipe 的写入是串行的，stdout/stderr 可安全共用同一个 writer。
	session.Stdout = pw
	session.Stderr = pw
	if err := session.Start(cmd); err != nil {
		_ = session.Close()
		_ = pw.Close()
		return nil, fmt.Errorf("failed to start command: %w", err)
	}
	go func() {
		err := session.Wait()
		_ = session.Close()
		var ee *cryptossh.ExitError
		if err != nil && !errors.As(err, &ee) {
			_ = pw.CloseWithError(err)
			return
		}
		_ = pw.Close()
	}()
	return &streamReader{PipeReader: pr, session: session}, nil
}

type streamReader struct {
	*io.PipeReader
	session *cryptossh.Session
}

func (s *streamReader) Close() error {
	_ = s.session.Close()
	return s.PipeReader.Close()
}

// getKeyAuth loads a private key file and returns an SSH auth method
func getKeyAuth(keyPath, passphrase string) (cryptossh.AuthMethod, error) {
	// Read the private key file
	keyBytes, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read key file: %w", err)
	}

	var signer cryptossh.Signer

	// Try to parse the key with passphrase if provided
	if passphrase != "" {
		signer, err = cryptossh.ParsePrivateKeyWithPassphrase(keyBytes, []byte(passphrase))
		if err != nil {
			return nil, fmt.Errorf("failed to parse encrypted key (check passphrase): %w", err)
		}
	} else {
		// Try to parse without passphrase
		signer, err = cryptossh.ParsePrivateKey(keyBytes)
		if err != nil {
			// If it fails, it might be an encrypted key without passphrase provided
			var missing *cryptossh.PassphraseMissingError
			if errors.As(err, &missing) {
				return nil, fmt.Errorf("private key is encrypted, please provide passphrase")
			}
			return nil, fmt.Errorf("failed to parse key: %w", err)
		}
	}

	return cryptossh.PublicKeys(signer), nil
}

package ssh

import (
	"net"
	"testing"
	"time"

	cryptossh "golang.org/x/crypto/ssh"
)

func TestSSHHandshakeTimeout(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err == nil {
			defer conn.Close()
			time.Sleep(1200 * time.Millisecond)
		}
	}()
	start := time.Now()
	client, err := sshDial("tcp", ln.Addr().String(), &cryptossh.ClientConfig{User: "tester", HostKeyCallback: cryptossh.InsecureIgnoreHostKey(), Timeout: 100 * time.Millisecond})
	if client != nil {
		client.Close()
	}
	if err == nil || time.Since(start) > time.Second {
		t.Fatal("未按时结束无响应的 SSH 握手")
	}
}

func TestSSHJumpRejectsChain(t *testing.T) {
	cfg := &Config{Host: "localhost", User: "test", Port: 22, Password: "p"}
	cfg.Jump = cfg
	if _, err := NewClient(cfg); err == nil {
		t.Fatal("不应接受循环跳板")
	}
}

package main

import (
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"AHaSSHTools/internal/service"
	"AHaSSHTools/internal/ssh"
	"github.com/google/uuid"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type pendingHostKey struct {
	prompt ssh.HostPrompt
	answer chan bool
}

func (a *App) confirmHostKey(prompt ssh.HostPrompt) bool {
	id := uuid.NewString()
	request := pendingHostKey{prompt, make(chan bool, 1)}
	a.sshQuestions.Store(id, request)
	defer func() { a.sshQuestions.Delete(id); runtime.EventsEmit(a.ctx, "ssh:host-question-closed", id) }()
	runtime.EventsEmit(a.ctx, "ssh:host-question", id, prompt)
	select {
	case answer := <-request.answer:
		return answer
	case <-time.After(27 * time.Second):
		return false
	case <-a.ctx.Done():
		return false
	}
}

// ResolveSSHHostKey 只处理当前握手，替换信任时必须明确输入完整的新指纹。
func (a *App) ResolveSSHHostKey(id string, accept bool, typed string) {
	value, ok := a.sshQuestions.LoadAndDelete(id)
	if !ok {
		return
	}
	request := value.(pendingHostKey)
	request.answer <- accept && (request.prompt.Previous == "" || strings.TrimSpace(typed) == request.prompt.Fingerprint)
}

func (a *App) TestSSHRoute(host string, port int, user, authType, value, passphrase, jumpID string, secrets map[string]string) error {
	cfg := service.SSHLogin(host, port, user, authType, value, passphrase)
	if err := a.connectionService.Route(cfg, jumpID, secrets); err != nil {
		return err
	}
	return service.TestSSHLogin(cfg)
}

type sshRetry struct {
	cfg  *ssh.Config
	busy atomic.Bool
}

func (a *App) ConnectSSHRoute(id, host string, port int, user, authType, value, passphrase string, cols, rows int, jumpID string, secrets map[string]string, auto bool) error {
	cfg := service.SSHLogin(host, port, user, authType, value, passphrase)
	if err := a.connectionService.Route(cfg, jumpID, secrets); err != nil {
		return err
	}
	if !auto {
		return a.startSSH(id, cfg, cols, rows)
	}
	retry := &sshRetry{cfg: cfg}
	retry.busy.Store(true)
	if _, exists := a.sshRetries.LoadOrStore(id, retry); exists {
		return errors.New("会话已存在")
	}
	defer retry.busy.Store(false)
	err := a.startSSH(id, cfg, cols, rows)
	if err != nil {
		a.sshRetries.CompareAndDelete(id, retry)
	}
	return err
}

func (a *App) RetrySSH(id string, cols, rows int) error {
	value, ok := a.sshRetries.Load(id)
	if !ok {
		return errors.New("自动重连已停止")
	}
	entry := value.(*sshRetry)
	if !entry.busy.CompareAndSwap(false, true) {
		return errors.New("正在重连")
	}
	defer entry.busy.Store(false)
	cfg := *entry.cfg
	// 无人值守时不可新增或修改信任，也不会读取修改后的资产覆盖原路由。
	cfg.HostKeys = &ssh.HostKeys{Dir: cfg.HostKeys.Dir}
	err := a.startSSH(id, &cfg, cols, rows)
	if current, _ := a.sshRetries.Load(id); current != entry {
		if err == nil {
			a.CloseSSH(id)
		}
		return errors.New("自动重连已停止")
	}
	if err != nil && (errors.Is(err, ssh.ErrHostKey) || strings.Contains(err.Error(), "unable to authenticate") || strings.Contains(err.Error(), "failed to load SSH key")) {
		a.sshRetries.CompareAndDelete(id, entry)
		return fmt.Errorf("自动重连已停止: %w", err)
	}
	return err
}

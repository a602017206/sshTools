package ssh

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	protocol "golang.org/x/crypto/ssh"
)

var ErrHostKey = errors.New("SSH 主机指纹校验失败")
var hostFileMu sync.Mutex

type HostPrompt struct {
	Route       []string `json:"route"`
	Algorithm   string   `json:"algorithm"`
	Fingerprint string   `json:"fingerprint"`
	Previous    string   `json:"previous"`
}
type HostKeys struct {
	Dir     string
	Confirm func(HostPrompt) bool
}

func UserDataDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".ahasshtools"), nil
}

func readPin(file string) (string, error) {
	data, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	pin := strings.TrimSpace(string(data))
	if !strings.HasPrefix(pin, "SHA256:") {
		return "", errors.New("指纹记录损坏")
	}
	return pin, nil
}

// Verify 仅在认证前检查服务端实际公钥。自动连接没有交互回调，不能新增或替换信任。
func (h *HostKeys) Verify(route []string, key protocol.PublicKey) error {
	if h == nil {
		h = &HostKeys{}
	}
	dir := h.Dir
	if dir == "" {
		base, err := UserDataDir()
		if err != nil {
			return fmt.Errorf("%w: %v", ErrHostKey, err)
		}
		dir = filepath.Join(base, "host-keys")
	}
	id, _ := json.Marshal(route)
	file := filepath.Join(dir, fmt.Sprintf("%x", sha256.Sum256(id)))
	got := protocol.FingerprintSHA256(key)
	old, err := readPin(file)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrHostKey, err)
	}
	if got == old {
		return nil
	}
	path := strings.Join(route, " → ")
	if h.Confirm == nil || !h.Confirm(HostPrompt{route, key.Type(), got, old}) {
		if old != "" {
			return fmt.Errorf("%w: %s 指纹已变化，原 %s，当前 %s", ErrHostKey, path, old, got)
		}
		return fmt.Errorf("%w: %s 未信任 %s", ErrHostKey, path, got)
	}
	hostFileMu.Lock()
	defer hostFileMu.Unlock()
	current, err := readPin(file)
	if err != nil || current != old && current != got {
		return fmt.Errorf("%w: 信任记录已更改，请重新核对", ErrHostKey)
	}
	if current != got {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return fmt.Errorf("%w: %v", ErrHostKey, err)
		}
		tmp, err := os.CreateTemp(dir, ".host-*")
		if err != nil {
			return fmt.Errorf("%w: %v", ErrHostKey, err)
		}
		defer os.Remove(tmp.Name())
		_, err = tmp.WriteString(got + "\n")
		closeErr := tmp.Close()
		if err == nil {
			err = closeErr
		}
		if err == nil {
			err = os.Rename(tmp.Name(), file)
		}
		if err != nil {
			return fmt.Errorf("%w: 保存失败 %v", ErrHostKey, err)
		}
	}
	if old != "" {
		return fmt.Errorf("%w: 已更新受信任指纹，请核对后重新连接", ErrHostKey)
	}
	return nil
}

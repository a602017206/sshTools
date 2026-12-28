package ssh

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"testing"

	protocol "golang.org/x/crypto/ssh"
)

func TestHostTrust(t *testing.T) {
	newKey := func() protocol.PublicKey {
		pub, _, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		key, err := protocol.NewPublicKey(pub)
		if err != nil {
			t.Fatal(err)
		}
		return key
	}
	a, b := newKey(), newKey()
	dir := t.TempDir()
	store := &HostKeys{Dir: dir}
	path := []string{"gateway:22", "internal:22"}
	if !errors.Is(store.Verify(path, a), ErrHostKey) {
		t.Fatal("不能默认信任未知主机")
	}
	store.Confirm = func(p HostPrompt) bool { return p.Fingerprint == protocol.FingerprintSHA256(a) }
	if err := store.Verify(path, a); err != nil {
		t.Fatal(err)
	}
	strict := &HostKeys{Dir: dir}
	if err := strict.Verify(path, a); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(strict.Verify(path, b), ErrHostKey) {
		t.Fatal("换钥时必须阻断")
	}
	if !errors.Is(strict.Verify([]string{"other:22", "internal:22"}, a), ErrHostKey) {
		t.Fatal("不得混用跨网段主机")
	}
	if err := strict.Verify(path, a); err != nil {
		t.Fatal("原记录被替换")
	}
	store.Confirm = func(p HostPrompt) bool { return p.Previous == protocol.FingerprintSHA256(a) }
	if !errors.Is(store.Verify(path, b), ErrHostKey) {
		t.Fatal("换钥确认仅对下次连接生效")
	}
	if err := strict.Verify(path, b); err != nil {
		t.Fatal(err)
	}
}

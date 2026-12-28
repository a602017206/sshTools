package ssh

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestResumeIsolationAndStaleData(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	file := func(name string) *os.File {
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		if _, err = f.WriteString("123456789"); err != nil {
			t.Fatal(err)
		}
		return f
	}
	local, remote := file("local"), file("remote")
	stat, err := local.Stat()
	if err != nil {
		t.Fatal(err)
	}
	checkpoint := func(user, kind string) (*resumePoint, error) {
		client := &SFTPClient{sshClient: &Client{identity: user}}
		return client.checkpoint(kind, local.Name(), "/dest", stat)
	}
	start, err := checkpoint("one", "upload")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = checkpoint("one", "upload"); err == nil {
		t.Fatal("同一断点不可并发写入")
	}
	start.Offset = 6
	start.digest.Write([]byte("123456"))
	if err = start.save(); err != nil {
		t.Fatal(err)
	}
	start.unlock()
	for _, args := range [][2]string{{"two", "upload"}, {"one", "download"}} {
		other, err := checkpoint(args[0], args[1])
		if err != nil || other.Offset != 0 {
			t.Fatal("断点跨身份或方向复用", err)
		}
		other.unlock()
	}
	restore := func() error {
		state, err := checkpoint("one", "upload")
		if err != nil {
			t.Fatal(err)
		}
		defer state.unlock()
		if state.Offset != 6 {
			t.Fatal("未恢复进度")
		}
		return state.restore(context.Background(), local, remote, true)
	}
	if err = restore(); err != nil {
		t.Fatal(err)
	}
	if _, err = remote.WriteAt([]byte("0"), 3); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(restore(), errStalePart) {
		t.Fatal("暂存件已变化")
	}
	if _, err = remote.WriteAt([]byte("4"), 3); err != nil {
		t.Fatal(err)
	}
	if _, err = local.WriteAt([]byte("0"), 3); err != nil {
		t.Fatal(err)
	}
	if err = os.Chtimes(local.Name(), stat.ModTime(), stat.ModTime()); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(restore(), errStalePart) {
		t.Fatal("同长度同时间的源文件被替换")
	}
}

func TestResumePauseAndCancel(t *testing.T) {
	tm := NewTransferManager()
	for _, pause := range []bool{true, false} {
		task, err := tm.StartTransfer("session", "upload", []string{"file"})
		if err != nil {
			t.Fatal(err)
		}
		want := context.Canceled
		if pause {
			err = tm.PauseTransfer(task.ID)
			want = ErrPaused
		} else {
			err = tm.CancelTransfer(task.ID)
		}
		tm.CleanupTransfer(task.ID)
		if err != nil || !errors.Is(context.Cause(task.Context()), want) {
			t.Fatal("暂停和取消必须分开处理", err)
		}
	}
}

func TestResumeDiscardStaleTask(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	f := filepath.Join(dir, "source")
	if err := os.WriteFile(f, []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(f)
	if err != nil {
		t.Fatal(err)
	}
	sc := &SFTPClient{sshClient: &Client{identity: "lab"}}
	point, err := sc.checkpoint("download", f, "/test", info)
	if err != nil {
		t.Fatal(err)
	}
	part := filepath.Join(dir, point.name("download"))
	if err = os.WriteFile(part, []byte("a"), 0600); err != nil {
		t.Fatal(err)
	}
	point.Offset = 1
	point.digest.Write([]byte("a"))
	pause := func() *PausedTransfer {
		t.Helper()
		ctx, cancel := context.WithCancelCause(context.Background())
		cancel(ErrPaused)
		result := ctx.Err()
		point.finish(ctx, &result, part, false, func() error { return os.Remove(part) })
		var task *PausedTransfer
		if !errors.As(result, &task) {
			t.Fatal(result)
		}
		return task
	}
	old := pause()
	current := pause()
	point.unlock()
	if old.CheckPausedFile() == nil {
		t.Fatal("不应允许旧的历史记录覆盖新传输")
	}
	if err = old.Discard(sc); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(part); err != nil {
		t.Fatal("旧记录误删新断点")
	}
	if err = current.Discard(sc); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{part, point.file} {
		if _, err = os.Stat(name); !os.IsNotExist(err) {
			t.Fatal("取消后仍保留临时文件", name)
		}
	}
}

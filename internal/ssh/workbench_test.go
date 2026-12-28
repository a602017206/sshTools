package ssh

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pkg/sftp"
	protocol "golang.org/x/crypto/ssh"
)

// 仅回显 PTY 输入、接收窗口变更或访问内存 SFTP，不运行主机上的任何命令。
func serveWorkbenchChannel(incoming protocol.NewChannel, resized chan<- [2]uint32) {
	if incoming.ChannelType() != "session" {
		incoming.Reject(protocol.UnknownChannelType, "session only")
		return
	}
	ch, requests, err := incoming.Accept()
	if err != nil {
		return
	}
	defer ch.Close()
	for req := range requests {
		switch req.Type {
		case "pty-req":
			req.Reply(true, nil)
		case "shell":
			req.Reply(true, nil)
			go io.Copy(ch, ch)
		case "window-change":
			var size struct{ Width, Height, PixelsX, PixelsY uint32 }
			if protocol.Unmarshal(req.Payload, &size) == nil {
				resized <- [2]uint32{size.Width, size.Height}
			}
		case "subsystem":
			var sub struct{ Name string }
			if protocol.Unmarshal(req.Payload, &sub) != nil || sub.Name != "sftp" {
				req.Reply(false, nil)
				return
			}
			req.Reply(true, nil)
			srv := sftp.NewRequestServer(ch, sftp.InMemHandler())
			defer srv.Close()
			srv.Serve()
			return
		default:
			req.Reply(false, nil)
		}
	}
}

func TestWorkbenchSSHAndSFTP(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := protocol.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	config := &protocol.ServerConfig{PasswordCallback: func(meta protocol.ConnMetadata, password []byte) (*protocol.Permissions, error) {
		if meta.User() != "test" || string(password) != "loopback" {
			return nil, errors.New("invalid test identity")
		}
		return nil, nil
	}}
	config.AddHostKey(signer)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	resized := make(chan [2]uint32, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(15 * time.Second))
		server, channels, requests, err := protocol.NewServerConn(conn, config)
		if err != nil {
			return
		}
		defer server.Close()
		go protocol.DiscardRequests(requests)
		for channel := range channels {
			go serveWorkbenchChannel(channel, resized)
		}
	}()
	client, err := NewClient(&Config{Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port, User: "test", Password: "loopback", HostKeys: &HostKeys{
		Dir: t.TempDir(), Confirm: func(prompt HostPrompt) bool {
			return prompt.Fingerprint == protocol.FingerprintSHA256(signer.PublicKey())
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Connect(); err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if err := session.RequestPTY("xterm", 24, 80); err != nil {
		t.Fatal(err)
	}
	if err := session.Shell(); err != nil {
		t.Fatal(err)
	}
	if err := session.Resize(40, 120); err != nil {
		t.Fatal(err)
	}
	select {
	case size := <-resized:
		if size != [2]uint32{120, 40} {
			t.Fatalf("窗口尺寸 %v", size)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("未收到窗口变化")
	}
	data := []byte("多语言回显\r\n")
	if _, err := session.Write(data); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, len(data))
	if _, err := io.ReadFull(session, buf); err != nil || !bytes.Equal(data, buf) {
		t.Fatalf("回显 %q %v", buf, err)
	}
	files, err := NewSFTPClient(client)
	if err != nil {
		t.Fatal(err)
	}
	defer files.Close()
	dir := t.TempDir()
	if err := files.CreateDirectory("/资料"); err != nil {
		t.Fatal(err)
	}
	for _, content := range [][]byte{nil, bytes.Repeat([]byte("文件\x00\xff"), 25000)} {
		source, target := filepath.Join(dir, "in"), filepath.Join(dir, "out")
		if err := os.WriteFile(source, content, 0600); err != nil {
			t.Fatal(err)
		}
		completed := 0
		progress := func(p TransferProgress) {
			if p.Status == "completed" && p.Percentage == 100 && p.BytesSent == int64(len(content)) {
				completed++
			}
		}
		if err := files.UploadFile(source, "/资料/a b.bin", progress); err != nil {
			t.Fatal(err)
		}
		if err := files.RenameFile("/资料/a b.bin", "/资料/new.bin"); err != nil {
			t.Fatal(err)
		}
		if items, err := files.ListDirectory("/资料"); err != nil || len(items) != 1 || items[0].Name != "new.bin" {
			t.Fatalf("列表 %+v %v", items, err)
		}
		if err := files.DownloadFile("/资料/new.bin", target, progress); err != nil {
			t.Fatal(err)
		}
		if got, err := os.ReadFile(target); err != nil || !bytes.Equal(got, content) || completed != 2 {
			t.Fatalf("文件不一致或进度错误 %d %v", completed, err)
		}
		if len(content) > 0 {
			testResume(t, files, source, target)
			testCancelOverwrites(t, files, source, target, content)
		}
		if err := files.DeleteFile("/资料/new.bin"); err != nil {
			t.Fatal(err)
		}
	}
}

func testResume(t *testing.T, files *SFTPClient, source, target string) {
	t.Helper()
	const remote = "/资料/resumable"
	if files.Identity() == "" {
		t.Fatal("会话未绑定主机指纹")
	}
	original, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	data := bytes.Repeat(original, 12)
	if err := os.WriteFile(source, data, 0600); err != nil {
		t.Fatal(err)
	}
	for _, direction := range []string{"upload", "download"} {
		run := func(ctx context.Context, cb func(TransferProgress)) error {
			if direction == "upload" {
				return files.UploadFileContext(ctx, source, remote, cb)
			}
			return files.DownloadFileContext(ctx, remote, target, cb)
		}
		ctx, cancel := context.WithCancelCause(context.Background())
		var stopped, at int64
		err := run(ctx, func(p TransferProgress) {
			if p.BytesSent > 0 {
				stopped = p.BytesSent
				cancel(ErrPaused)
			}
		})
		cancel(nil)
		if !errors.Is(err, ErrPaused) || stopped <= 0 || stopped >= int64(len(data)) {
			t.Fatalf("%s 暂停失败 %v %d", direction, err, stopped)
		}
		err = run(context.Background(), func(p TransferProgress) { at = max(at, p.ResumedAt) })
		if err != nil || at != stopped {
			t.Fatalf("%s 未从 %d 恢复，实际 %d: %v", direction, stopped, at, err)
		}
	}
	if out, err := os.ReadFile(target); err != nil || !bytes.Equal(out, data) {
		t.Fatal("续传文件内容不同")
	}
	if err := files.DeleteFile(remote); err != nil {
		t.Fatal(err)
	}
}

func testCancelOverwrites(t *testing.T, files *SFTPClient, source, target string, content []byte) {
	t.Helper()
	const remote = "/资料/new.bin"
	if err := os.WriteFile(source, bytes.Repeat([]byte("other"), 65536), 0600); err != nil {
		t.Fatal(err)
	}
	for _, direction := range []string{"upload", "download"} {
		ctx, cancel := context.WithCancel(context.Background())
		completed := false
		onProgress := func(p TransferProgress) {
			if p.Status == "completed" {
				completed = true
			}
			if p.BytesSent > 0 {
				cancel()
			}
		}
		var err error
		if direction == "upload" {
			err = files.UploadFileContext(ctx, source, remote, onProgress)
		} else {
			if err := os.WriteFile(target, []byte("original"), 0600); err != nil {
				cancel()
				t.Fatal(err)
			}
			err = files.DownloadFileContext(ctx, remote, target, onProgress)
		}
		cancel()
		if !errors.Is(err, context.Canceled) || completed {
			t.Fatalf("%s 取消结果 %v completed=%t", direction, err, completed)
		}
		if direction == "download" {
			if b, err := os.ReadFile(target); err != nil || string(b) != "original" {
				t.Fatal("下载取消后原件被修改")
			}
		}
	}
	if err := files.DownloadFile(remote, target, nil); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(target); err != nil || !bytes.Equal(b, content) {
		t.Fatal("取消覆盖后远端原件被修改")
	}
	if items, err := files.ListDirectory("/资料"); err != nil || len(items) != 1 {
		t.Fatal("远端临时文件未清理")
	}
	if items, err := os.ReadDir(filepath.Dir(target)); err != nil || len(items) != 2 {
		t.Fatal("本地临时文件未清理")
	}
}

type testDestination struct {
	io.Writer
	closeErr error
	closed   int
}

func (w *testDestination) Close() error { w.closed++; return w.closeErr }

type partialOutput struct{ bytes.Buffer }

func (w *partialOutput) Write(b []byte) (int, error) { return w.Buffer.Write(b[:len(b)-1]) }

func TestWorkbenchIncompleteTransfer(t *testing.T) {
	for _, tc := range []struct {
		name string
		out  *testDestination
		size int64
		want error
	}{
		{"short write", &testDestination{Writer: &partialOutput{}}, 4, io.ErrShortWrite},
		{"early eof", &testDestination{Writer: io.Discard}, 9, io.ErrUnexpectedEOF},
		{"close failed", &testDestination{Writer: io.Discard, closeErr: io.ErrClosedPipe}, 4, io.ErrClosedPipe},
	} {
		t.Run(tc.name, func(t *testing.T) {
			completed := false
			err := (&SFTPClient{}).streamWithProgress(bytes.NewBufferString("data"), tc.out, tc.size, func(p TransferProgress) { completed = completed || p.Status == "completed" })
			if tc.out.closed != 1 {
				t.Fatalf("目标关闭次数 %d", tc.out.closed)
			}
			if !errors.Is(err, tc.want) || completed {
				t.Fatalf("错误 %v 完成 %v", err, completed)
			}
		})
	}
}

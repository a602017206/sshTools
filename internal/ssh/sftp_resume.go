package ssh

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"net"
	"os"
	"path"
	"path/filepath"
	"sync"

	"github.com/google/uuid"
	"github.com/pkg/sftp"
)

var errStalePart = errors.New("断点已失效，请重新开始")
var ErrPaused = errors.New("传输已暂停")
var resumeLocks sync.Map

// 记录保存在本机。远程暂存路径只能由当前目标目录和随机文件名组成。
type resumePoint struct {
	Token    string
	Revision string
	Offset   int64
	Total    int64
	Modified int64
	Digest   string
	file     string
	digest   hash.Hash
}

func (sc *SFTPClient) Identity() string { return sc.sshClient.identity }

func (sc *SFTPClient) checkpoint(kind, local, remote string, stat os.FileInfo) (*resumePoint, error) {
	root, err := UserDataDir()
	if err != nil {
		return nil, err
	}
	local, err = filepath.Abs(local)
	if err != nil {
		return nil, err
	}
	key, _ := json.Marshal([]string{sc.Identity(), kind, local, remote})
	file := filepath.Join(root, "sftp-resume", fmt.Sprintf("%x.json", sha256.Sum256(key)))
	if _, busy := resumeLocks.LoadOrStore(file, true); busy {
		return nil, errors.New("相同文件正在传输")
	}
	state := &resumePoint{Token: uuid.NewString(), file: file, Total: stat.Size(), Modified: stat.ModTime().UnixNano(), digest: sha256.New()}
	data, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return state, nil
	}
	if err != nil {
		state.unlock()
		return nil, err
	}
	if err = json.Unmarshal(data, state); err != nil || uuid.Validate(state.Token) != nil || len(state.Token) != 36 || state.Offset <= 0 || state.Offset > state.Total {
		state.unlock()
		return nil, errors.New("断点记录损坏，拒绝写入")
	}
	return state, nil
}

func (s *resumePoint) unlock()                 { resumeLocks.Delete(s.file) }
func (s *resumePoint) name(kind string) string { return ".aha-" + kind + "-" + s.Token + ".part" }

func (s *resumePoint) save() error {
	s.Revision = uuid.NewString()
	s.Digest = fmt.Sprintf("%x", s.digest.Sum(nil))
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.file)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".resume-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), s.file)
}

// PausedTransfer 只在内存中传递清理信息，路径不由界面指定。
type PausedTransfer struct {
	checkpoint, part, revision string
	remote                     bool
	Offset                     int64
}

func (p *PausedTransfer) Error() string { return ErrPaused.Error() }
func (p *PausedTransfer) Unwrap() error { return ErrPaused }

func (p *PausedTransfer) current() (bool, error) {
	data, err := os.ReadFile(p.checkpoint)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var saved resumePoint
	if err = json.Unmarshal(data, &saved); err != nil {
		return false, err
	}
	return saved.Revision == p.revision, nil
}

// CheckPausedFile 防止从已被重新选择、完成或替换的历史任务再次覆盖文件。
func (p *PausedTransfer) CheckPausedFile() error {
	if p == nil {
		return nil
	}
	match, err := p.current()
	if err != nil {
		return err
	}
	if !match {
		return errors.New("该断点已失效，请取消旧任务并检查文件")
	}
	return nil
}

func (p *PausedTransfer) Discard(client *SFTPClient) error {
	if p == nil {
		return nil
	}
	if _, busy := resumeLocks.LoadOrStore(p.checkpoint, true); busy {
		return errors.New("相同文件正在传输")
	}
	defer resumeLocks.Delete(p.checkpoint)
	match, err := p.current()
	if err != nil || !match {
		return err
	}
	if p.remote {
		err = client.client.Remove(p.part)
	} else {
		err = os.Remove(p.part)
	}
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.Remove(p.checkpoint)
}

func interrupted(err error) bool {
	var network net.Error
	return errors.Is(err, sftp.ErrSSHFxConnectionLost) || errors.Is(err, sftp.ErrSSHFxNoConnection) || errors.Is(err, io.ErrClosedPipe) || errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) || errors.As(err, &network)
}

// 仅保存已得到写入确认的字节。提交或显式取消后移除断点。
func (s *resumePoint) finish(ctx context.Context, result *error, part string, remote bool, remove func() error) {
	if *result == nil {
		_ = os.Remove(s.file)
		return
	}
	cause := context.Cause(ctx)
	if s.Offset > 0 && s.Offset <= s.Total && (errors.Is(cause, ErrPaused) || cause == nil && s.Offset < s.Total && interrupted(*result)) {
		if err := s.save(); err == nil {
			*result = &PausedTransfer{checkpoint: s.file, part: part, revision: s.Revision, remote: remote, Offset: s.Offset}
			return
		} else {
			*result = fmt.Errorf("保存断点失败: %w", err)
		}
	}
	_ = remove()
	_ = os.Remove(s.file)
}

type seekableFile interface {
	io.ReaderAt
	io.Seeker
	Stat() (os.FileInfo, error)
}

// 校验本地完整前缀，远端只取断点附近、首部和中部，避免重新下载整个前缀。
func (s *resumePoint) restore(ctx context.Context, local, remote seekableFile, upload bool) error {
	if s.Offset == 0 {
		return nil
	}
	a, err := local.Stat()
	if err != nil {
		return err
	}
	b, err := remote.Stat()
	if err != nil {
		return err
	}
	source, dest := b, a
	if upload {
		source, dest = a, b
	}
	if !source.Mode().IsRegular() || !dest.Mode().IsRegular() || source.Size() != s.Total || source.ModTime().UnixNano() != s.Modified || dest.Size() < s.Offset || dest.Size() > s.Total {
		return fmt.Errorf("源文件或暂存大小已变化，%w", errStalePart)
	}
	r := io.NewSectionReader(local, 0, s.Offset)
	buf := make([]byte, 256*1024)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := r.Read(buf)
		s.digest.Write(buf[:n])
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	if fmt.Sprintf("%x", s.digest.Sum(nil)) != s.Digest {
		return fmt.Errorf("本地文件与断点不匹配，%w", errStalePart)
	}
	n := min(int64(32768), s.Offset)
	for _, off := range []int64{0, (s.Offset - n) / 2, s.Offset - n} {
		x, y := buf[:n], buf[n:2*n]
		if _, err = local.ReadAt(x, off); err != nil {
			return err
		}
		if _, err = remote.ReadAt(y, off); err != nil {
			return err
		}
		if !bytes.Equal(x, y) {
			return fmt.Errorf("远端内容与断点不匹配，%w", errStalePart)
		}
	}
	if _, err := local.Seek(s.Offset, io.SeekStart); err != nil {
		return err
	}
	_, err = remote.Seek(s.Offset, io.SeekStart)
	return err
}

func (sc *SFTPClient) uploadPart(s *resumePoint, remote string) (string, error) {
	tmp := path.Join(path.Dir(remote), s.name("upload"))
	if s.Offset > 0 {
		info, err := sc.client.Lstat(tmp)
		if os.IsNotExist(err) {
			_ = os.Remove(s.file)
		}
		if err != nil || !info.Mode().IsRegular() {
			return "", errors.New("远端断点文件不可用")
		}
	}
	return tmp, nil
}

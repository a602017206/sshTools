package ssh

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
)

// FileInfo represents file metadata for frontend_old
type FileInfo struct {
	Name       string    `json:"name"`
	Path       string    `json:"path"`
	Size       int64     `json:"size"`
	Mode       string    `json:"mode"`
	ModTime    time.Time `json:"mod_time" ts_type:"string"`
	IsDir      bool      `json:"is_dir"`
	IsSymlink  bool      `json:"is_symlink"`
	LinkTarget string    `json:"link_target,omitempty"`
}

// TransferProgress represents transfer progress for frontend_old
type TransferProgress struct {
	ResumedAt  int64   `json:"resumed_at,omitempty"`
	TransferID string  `json:"transfer_id"`
	SessionID  string  `json:"session_id"`
	Filename   string  `json:"filename"`
	BytesSent  int64   `json:"bytes_sent"`
	TotalBytes int64   `json:"total_bytes"`
	Percentage float64 `json:"percentage"`
	Speed      int64   `json:"speed"` // bytes per second
	Status     string  `json:"status"`
	Error      string  `json:"error,omitempty"`
}

// SFTPClient wraps pkg/sftp client with metadata
type SFTPClient struct {
	client      *sftp.Client
	sshClient   *Client
	currentPath string
	mu          sync.Mutex
}

// NewSFTPClient creates a new SFTP client from an existing SSH client
func NewSFTPClient(sshClient *Client) (*SFTPClient, error) {
	if sshClient == nil || sshClient.client == nil {
		return nil, fmt.Errorf("invalid SSH client")
	}

	// Create SFTP client from SSH connection
	sftpClient, err := sftp.NewClient(sshClient.client, sftp.UseConcurrentWrites(true), sftp.MaxConcurrentRequestsPerFile(16))
	if err != nil {
		return nil, fmt.Errorf("failed to create SFTP client: %w", err)
	}

	// Get home directory as initial path
	homeDir, err := sftpClient.Getwd()
	if err != nil {
		homeDir = "/"
	}

	return &SFTPClient{
		client:      sftpClient,
		sshClient:   sshClient,
		currentPath: homeDir,
	}, nil
}

// Close closes the SFTP client
func (sc *SFTPClient) Close() error {
	if sc.client != nil {
		return sc.client.Close()
	}
	return nil
}

// ListDirectory lists files in a directory
func (sc *SFTPClient) ListDirectory(dirPath string) ([]FileInfo, error) {
	sc.mu.Lock()
	defer sc.mu.Unlock()

	// Normalize path
	if dirPath == "" {
		dirPath = sc.currentPath
	}
	dirPath = normalizePath(dirPath)

	files, err := sc.client.ReadDir(dirPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read directory: %w", err)
	}

	result := make([]FileInfo, 0, len(files))
	for _, file := range files {
		filePath := path.Join(dirPath, file.Name())

		fileInfo := FileInfo{
			Name:      file.Name(),
			Path:      filePath,
			Size:      file.Size(),
			Mode:      file.Mode().String(),
			ModTime:   file.ModTime(),
			IsDir:     file.IsDir(),
			IsSymlink: file.Mode()&os.ModeSymlink != 0,
		}

		// Read symlink target if it's a symlink
		if fileInfo.IsSymlink {
			target, err := sc.client.ReadLink(filePath)
			if err == nil {
				fileInfo.LinkTarget = target
			}
		}

		result = append(result, fileInfo)
	}

	return result, nil
}

// GetFileInfo gets information about a specific file
func (sc *SFTPClient) GetFileInfo(filePath string) (*FileInfo, error) {
	sc.mu.Lock()
	defer sc.mu.Unlock()

	filePath = normalizePath(filePath)

	stat, err := sc.client.Stat(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to stat file: %w", err)
	}

	fileInfo := &FileInfo{
		Name:      stat.Name(),
		Path:      filePath,
		Size:      stat.Size(),
		Mode:      stat.Mode().String(),
		ModTime:   stat.ModTime(),
		IsDir:     stat.IsDir(),
		IsSymlink: stat.Mode()&os.ModeSymlink != 0,
	}

	// Read symlink target if it's a symlink
	if fileInfo.IsSymlink {
		target, err := sc.client.ReadLink(filePath)
		if err == nil {
			fileInfo.LinkTarget = target
		}
	}

	return fileInfo, nil
}

// UploadFile uploads a file from local to remote with progress tracking
func (sc *SFTPClient) UploadFile(localPath, remotePath string, progressCb func(TransferProgress)) error {
	return sc.UploadFileContext(context.Background(), localPath, remotePath, progressCb)
}

func (sc *SFTPClient) UploadFileContext(ctx context.Context, localPath, remotePath string, progressCb func(TransferProgress)) (result error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	localFile, err := os.Open(localPath)
	if err != nil {
		return fmt.Errorf("failed to open local file: %w", err)
	}
	defer localFile.Close()

	stat, err := localFile.Stat()
	if err != nil {
		return fmt.Errorf("failed to stat local file: %w", err)
	}
	totalBytes := stat.Size()

	remotePath = normalizePath(remotePath)
	info, err := sc.client.Lstat(remotePath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("检查远端文件失败: %w", err)
	}
	if info != nil && info.IsDir() {
		return fmt.Errorf("remote path is a directory: %s", remotePath)
	}
	state, err := sc.checkpoint("upload", localPath, remotePath, stat)
	if err != nil {
		return err
	}
	defer state.unlock()
	tmp, err := sc.uploadPart(state, remotePath)
	if err != nil {
		return err
	}
	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if state.Offset > 0 {
		flags = os.O_RDWR
	}
	remoteFile, err := sc.client.OpenFile(tmp, flags)
	if err != nil {
		return fmt.Errorf("failed to create remote file: %w", err)
	}
	if err := state.restore(ctx, localFile, remoteFile, true); err != nil {
		remoteFile.Close()
		if errors.Is(err, errStalePart) || errors.Is(context.Cause(ctx), context.Canceled) {
			_ = sc.client.Remove(tmp)
			_ = os.Remove(state.file)
		}
		return err
	}
	defer state.finish(ctx, &result, tmp, true, func() error { return sc.client.Remove(tmp) })
	if info != nil && info.Mode().IsRegular() {
		if err := remoteFile.Chmod(info.Mode().Perm()); err != nil {
			remoteFile.Close()
			return fmt.Errorf("保留远端权限失败: %w", err)
		}
	}
	return streamTransfer(ctx, state, localFile, remoteFile, totalBytes, progressCb, func() error {
		if info == nil {
			return sc.client.Rename(tmp, remotePath)
		}
		if _, ok := sc.client.HasExtension("posix-rename@openssh.com"); ok {
			return sc.client.PosixRename(tmp, remotePath)
		}
		// 无原子覆盖扩展时，保留原件直至新文件提交成功。
		backup := tmp + ".old"
		if err := sc.client.Rename(remotePath, backup); err != nil {
			return err
		}
		if err := sc.client.Rename(tmp, remotePath); err != nil {
			if restore := sc.client.Rename(backup, remotePath); restore != nil {
				return fmt.Errorf("替换失败，原文件保留在 %s: %v: %w", backup, restore, err)
			}
			return err
		}
		if err := sc.client.Remove(backup); err != nil {
			return fmt.Errorf("已上传，未能移除备份 %s: %w", backup, err)
		}
		return nil
	})
}

// DownloadFile downloads a file from remote to local with progress tracking
func (sc *SFTPClient) DownloadFile(remotePath, localPath string, progressCb func(TransferProgress)) error {
	return sc.DownloadFileContext(context.Background(), remotePath, localPath, progressCb)
}

func (sc *SFTPClient) DownloadFileContext(ctx context.Context, remotePath, localPath string, progressCb func(TransferProgress)) (result error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	remotePath = normalizePath(remotePath)

	// Open remote file
	remoteFile, err := sc.client.Open(remotePath)
	if err != nil {
		return fmt.Errorf("failed to open remote file: %w", err)
	}
	defer remoteFile.Close()

	// Get file size
	stat, err := remoteFile.Stat()
	if err != nil {
		return fmt.Errorf("failed to stat remote file: %w", err)
	}
	totalBytes := stat.Size()

	// 在同目录暂存，取消和断线不截断原文件。
	state, err := sc.checkpoint("download", localPath, remotePath, stat)
	if err != nil {
		return err
	}
	defer state.unlock()
	tmp := filepath.Join(filepath.Dir(localPath), state.name("download"))
	flags := os.O_CREATE | os.O_EXCL | os.O_RDWR
	if state.Offset > 0 {
		info, err := os.Lstat(tmp)
		if os.IsNotExist(err) {
			_ = os.Remove(state.file)
		}
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("本地断点文件不可用")
		}
		flags = os.O_RDWR
	}
	localFile, err := os.OpenFile(tmp, flags, 0600)
	if err != nil {
		return fmt.Errorf("failed to create local file: %w", err)
	}
	if err := state.restore(ctx, localFile, remoteFile, false); err != nil {
		localFile.Close()
		if errors.Is(err, errStalePart) || errors.Is(context.Cause(ctx), context.Canceled) {
			_ = os.Remove(tmp)
			_ = os.Remove(state.file)
		}
		return err
	}
	defer state.finish(ctx, &result, tmp, false, func() error { return os.Remove(tmp) })
	return streamTransfer(ctx, state, remoteFile, localFile, totalBytes, progressCb, func() error {
		return os.Rename(tmp, localPath)
	})
}

// streamWithProgress 接管目标文件的关闭。远端可能在关闭时才报告写入错误，成功事件必须等到关闭后发送。
func (sc *SFTPClient) streamWithProgress(reader io.Reader, writer io.WriteCloser, totalBytes int64, progressCb func(TransferProgress)) (result error) {
	return streamTransfer(context.Background(), nil, reader, writer, totalBytes, progressCb, nil)
}

func streamTransfer(ctx context.Context, state *resumePoint, reader io.Reader, writer io.WriteCloser, totalBytes int64, progressCb func(TransferProgress), commit func() error) (result error) {
	const bufferSize = 512 * 1024
	buffer := make([]byte, bufferSize)

	var bytesTransferred int64
	if state != nil {
		bytesTransferred = state.Offset
	}
	start := bytesTransferred
	if start > 0 && progressCb != nil {
		progressCb(TransferProgress{ResumedAt: start, BytesSent: start, TotalBytes: totalBytes, Percentage: float64(start) * 100 / float64(totalBytes), Status: "running"})
	}
	lastProgress := start
	var lastTime time.Time = time.Now()
	var speed int64
	defer func() {
		if err := writer.Close(); result == nil && err != nil {
			result = fmt.Errorf("close destination: %w", err)
		}
		if result == nil {
			result = ctx.Err()
		}
		if result == nil && commit != nil {
			result = commit()
		}
		if result == nil && progressCb != nil {
			progressCb(TransferProgress{ResumedAt: start, BytesSent: bytesTransferred, TotalBytes: bytesTransferred,
				Percentage: 100, Speed: speed, Status: "completed"})
		}
	}()

	// Throttle progress updates: emit every 1MB or 5% (whichever is smaller)
	progressThreshold := min(1024*1024, int64(float64(totalBytes)*0.05))
	if progressThreshold < bufferSize {
		progressThreshold = bufferSize
	}

	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := reader.Read(buffer)
		if n > 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
			written, writeErr := writer.Write(buffer[:n])
			if writeErr != nil {
				return fmt.Errorf("write error: %w", writeErr)
			}

			if written != n {
				return fmt.Errorf("write error: %w", io.ErrShortWrite)
			}
			bytesTransferred += int64(n)
			if state != nil {
				state.Offset = bytesTransferred
				state.digest.Write(buffer[:n])
			}

			// Emit progress if threshold reached
			if bytesTransferred-lastProgress >= progressThreshold || bytesTransferred == totalBytes {
				now := time.Now()
				elapsed := now.Sub(lastTime).Seconds()
				if elapsed > 0 {
					speed = int64(float64(bytesTransferred-lastProgress) / elapsed)
				}

				if progressCb != nil {
					// 部分动态文件报告零长度，追加中的日志也可能超过初始长度。
					percentage := 0.0
					if totalBytes > 0 {
						percentage = float64(min(bytesTransferred, totalBytes)) / float64(totalBytes) * 100
					}
					progressCb(TransferProgress{
						ResumedAt: start, BytesSent: bytesTransferred,
						TotalBytes: totalBytes,
						Percentage: percentage,
						Speed:      speed,
						Status:     "running",
					})
				}

				lastProgress = bytesTransferred
				lastTime = now
			}
		}

		if err == io.EOF {
			if bytesTransferred < totalBytes {
				return fmt.Errorf("只传输了 %d / %d 字节: %w", bytesTransferred, totalBytes, io.ErrUnexpectedEOF)
			}
			break
		}

		if err != nil {
			return fmt.Errorf("read error: %w", err)
		}
	}

	return nil
}

// DeleteFile deletes a file
func (sc *SFTPClient) DeleteFile(filePath string) error {
	sc.mu.Lock()
	defer sc.mu.Unlock()

	filePath = normalizePath(filePath)

	err := sc.client.Remove(filePath)
	if err != nil {
		return fmt.Errorf("failed to delete file: %w", err)
	}

	return nil
}

// DeleteDirectory deletes a directory recursively
func (sc *SFTPClient) DeleteDirectory(dirPath string) error {
	sc.mu.Lock()
	defer sc.mu.Unlock()

	dirPath = normalizePath(dirPath)

	// Recursive delete
	return sc.deleteRecursive(dirPath)
}

// deleteRecursive recursively deletes a directory
func (sc *SFTPClient) deleteRecursive(dirPath string) error {
	// List directory contents
	files, err := sc.client.ReadDir(dirPath)
	if err != nil {
		return fmt.Errorf("failed to read directory: %w", err)
	}

	// Delete all contents first
	for _, file := range files {
		filePath := path.Join(dirPath, file.Name())

		if file.IsDir() {
			// Recursively delete subdirectory
			if err := sc.deleteRecursive(filePath); err != nil {
				return err
			}
		} else {
			// Delete file
			if err := sc.client.Remove(filePath); err != nil {
				return fmt.Errorf("failed to delete file %s: %w", filePath, err)
			}
		}
	}

	// Delete the directory itself
	if err := sc.client.RemoveDirectory(dirPath); err != nil {
		return fmt.Errorf("failed to delete directory %s: %w", dirPath, err)
	}

	return nil
}

// RenameFile renames a file or directory
func (sc *SFTPClient) RenameFile(oldPath, newPath string) error {
	sc.mu.Lock()
	defer sc.mu.Unlock()

	oldPath = normalizePath(oldPath)
	newPath = normalizePath(newPath)

	err := sc.client.Rename(oldPath, newPath)
	if err != nil {
		return fmt.Errorf("failed to rename: %w", err)
	}

	return nil
}

// CreateDirectory creates a directory
func (sc *SFTPClient) CreateDirectory(dirPath string) error {
	sc.mu.Lock()
	defer sc.mu.Unlock()

	dirPath = normalizePath(dirPath)

	err := sc.client.Mkdir(dirPath)
	if err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	return nil
}

// EnsureDirectory creates dirPath and any missing parents.
func (sc *SFTPClient) EnsureDirectory(dirPath string) error {
	sc.mu.Lock()
	defer sc.mu.Unlock()

	dirPath = normalizePath(dirPath)
	if dirPath == "/" || dirPath == "." {
		return nil
	}

	if err := sc.client.MkdirAll(dirPath); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	return nil
}

// CreateFile creates an empty file and fails if it already exists.
func (sc *SFTPClient) CreateFile(filePath string) error {
	sc.mu.Lock()
	defer sc.mu.Unlock()

	filePath = normalizePath(filePath)
	file, err := sc.client.OpenFile(filePath, os.O_CREATE|os.O_EXCL|os.O_WRONLY)
	if err != nil {
		return fmt.Errorf("failed to create file: %w", err)
	}
	return file.Close()
}

// CopyFile copies a remote file to a new remote path.
func (sc *SFTPClient) CopyFile(srcPath, dstPath string) error {
	sc.mu.Lock()
	defer sc.mu.Unlock()

	srcPath = normalizePath(srcPath)
	dstPath = normalizePath(dstPath)

	stat, err := sc.client.Stat(srcPath)
	if err != nil {
		return fmt.Errorf("failed to stat source: %w", err)
	}
	if stat.IsDir() {
		return fmt.Errorf("复制目录尚未支持")
	}

	src, err := sc.client.Open(srcPath)
	if err != nil {
		return fmt.Errorf("failed to open source: %w", err)
	}
	defer src.Close()

	dst, err := sc.client.OpenFile(dstPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY)
	if err != nil {
		return fmt.Errorf("failed to create destination: %w", err)
	}
	defer dst.Close()

	if _, err := io.Copy(dst, src); err != nil {
		return fmt.Errorf("failed to copy file: %w", err)
	}
	if err := sc.client.Chmod(dstPath, stat.Mode()); err != nil {
		return fmt.Errorf("failed to copy permissions: %w", err)
	}
	return nil
}

// ChmodFile updates remote file permissions from an octal mode string such as 644.
func (sc *SFTPClient) ChmodFile(filePath, mode string) error {
	sc.mu.Lock()
	defer sc.mu.Unlock()

	parsed, err := parseOctalFileMode(mode)
	if err != nil {
		return err
	}
	filePath = normalizePath(filePath)
	if err := sc.client.Chmod(filePath, parsed); err != nil {
		return fmt.Errorf("failed to chmod: %w", err)
	}
	return nil
}

func parseOctalFileMode(value string) (os.FileMode, error) {
	value = strings.TrimSpace(value)
	if len(value) < 3 || len(value) > 4 {
		return 0, fmt.Errorf("权限必须是 3 或 4 位八进制，例如 644")
	}
	var parsed os.FileMode
	for _, ch := range value {
		if ch < '0' || ch > '7' {
			return 0, fmt.Errorf("权限必须是 3 或 4 位八进制，例如 644")
		}
		parsed = parsed<<3 | os.FileMode(ch-'0')
	}
	return parsed, nil
}

// ChangeDirectory changes the current working directory
func (sc *SFTPClient) ChangeDirectory(dirPath string) error {
	sc.mu.Lock()
	defer sc.mu.Unlock()

	dirPath = normalizePath(dirPath)

	// Verify directory exists
	stat, err := sc.client.Stat(dirPath)
	if err != nil {
		return fmt.Errorf("directory does not exist: %w", err)
	}

	if !stat.IsDir() {
		return fmt.Errorf("not a directory: %s", dirPath)
	}

	sc.currentPath = dirPath
	return nil
}

// GetCurrentPath returns the current working directory
func (sc *SFTPClient) GetCurrentPath() string {
	sc.mu.Lock()
	defer sc.mu.Unlock()

	return sc.currentPath
}

// SetCurrentPath updates the current working directory
// This is used to sync the path from the terminal session to the SFTP client
func (sc *SFTPClient) SetCurrentPath(path string) {
	sc.mu.Lock()
	defer sc.mu.Unlock()

	sc.currentPath = path
}

// normalizePath normalizes a file path to Unix-style
func normalizePath(p string) string {
	// Convert backslashes to forward slashes
	p = filepath.ToSlash(p)

	// Clean the path
	p = path.Clean(p)

	// Ensure absolute path
	if !path.IsAbs(p) {
		p = "/" + p
	}

	return p
}

// min returns the minimum of two int64 values
func min(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

// SearchResult represents a directory search result
type SearchResult struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Depth int    `json:"depth"`
}

// SearchDirectories searches for directories matching the query recursively
// searchPath: starting directory for search
// query: search term (case-insensitive)
// maxDepth: maximum recursion depth (0 = unlimited, but capped at 5 for safety)
// maxResults: maximum number of results to return (0 = unlimited, but capped at 100)
func (sc *SFTPClient) SearchDirectories(searchPath, query string, maxDepth, maxResults int) ([]SearchResult, error) {
	sc.mu.Lock()
	defer sc.mu.Unlock()

	searchPath = normalizePath(searchPath)
	query = strings.ToLower(query)

	// Safety limits
	if maxDepth <= 0 || maxDepth > 5 {
		maxDepth = 5
	}
	if maxResults <= 0 || maxResults > 100 {
		maxResults = 100
	}

	var results []SearchResult
	searchQueue := []struct {
		path  string
		depth int
	}{{searchPath, 0}}

	searched := make(map[string]bool)

	for len(searchQueue) > 0 && len(results) < maxResults {
		// Pop from queue
		current := searchQueue[0]
		searchQueue = searchQueue[1:]

		// Skip if already searched
		if searched[current.path] {
			continue
		}
		searched[current.path] = true

		// Skip if exceeds max depth
		if current.depth > maxDepth {
			continue
		}

		// Read directory contents
		files, err := sc.client.ReadDir(current.path)
		if err != nil {
			// Permission denied or other errors, skip this directory
			continue
		}

		for _, file := range files {
			if !file.IsDir() {
				continue
			}

			fileName := file.Name()
			filePath := path.Join(current.path, fileName)

			// Check for circular references (symlinks)
			if file.Mode()&os.ModeSymlink != 0 {
				target, err := sc.client.ReadLink(filePath)
				if err == nil && searched[target] {
					continue
				}
			}

			// Check if name matches query
			if strings.Contains(strings.ToLower(fileName), query) {
				results = append(results, SearchResult{
					Path:  filePath,
					Name:  fileName,
					Depth: current.depth + 1,
				})

				if len(results) >= maxResults {
					break
				}
			}

			// Add subdirectory to queue for further searching
			if current.depth < maxDepth {
				searchQueue = append(searchQueue, struct {
					path  string
					depth int
				}{filePath, current.depth + 1})
			}
		}
	}

	return results, nil
}

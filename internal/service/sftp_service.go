package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"AHaSSHTools/internal/ssh"
)

// ProgressCallback is a callback function for transfer progress
type ProgressCallback func(progress ssh.TransferProgress)

// SFTPService handles SFTP file operations
type SFTPService struct {
	sessionManager  *ssh.SessionManager
	transferManager *ssh.TransferManager
	uploadGates     sync.Map
	paused          sync.Map
}

// NewSFTPService creates a new SFTP service
func NewSFTPService(sm *ssh.SessionManager, tm *ssh.TransferManager) *SFTPService {
	return &SFTPService{
		sessionManager:  sm,
		transferManager: tm,
	}
}

func (s *SFTPService) lockSessionUpload(sessionID string) func() {
	value, _ := s.uploadGates.LoadOrStore(sessionID, &sync.Mutex{})
	mu := value.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// ListFiles lists files in a directory
func (s *SFTPService) ListFiles(sessionID string, path string) ([]ssh.FileInfo, error) {
	sftpClient, err := s.sessionManager.GetOrCreateSFTPClient(sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get SFTP client: %w", err)
	}

	return sftpClient.ListDirectory(path)
}

// ChangeDirectory changes the current working directory for a session
func (s *SFTPService) ChangeDirectory(sessionID string, path string) error {
	sftpClient, err := s.sessionManager.GetOrCreateSFTPClient(sessionID)
	if err != nil {
		return fmt.Errorf("failed to get SFTP client: %w", err)
	}

	return sftpClient.ChangeDirectory(path)
}

// GetCurrentPath returns current working directory from the SSH session
// This queries the actual terminal session to get the real current directory (not SFTP's cached path)
func (s *SFTPService) GetCurrentPath(sessionID string) (string, error) {
	return s.sessionManager.GetCurrentWorkingDirectory(sessionID)
}

// UpdateCurrentPath updates the tracked current directory for a session
func (s *SFTPService) UpdateCurrentPath(sessionID, path string) error {
	return s.sessionManager.UpdateCurrentWorkingDirectory(sessionID, path)
}

// GetFileInfo gets information about a file
func (s *SFTPService) GetFileInfo(sessionID string, path string) (*ssh.FileInfo, error) {
	sftpClient, err := s.sessionManager.GetOrCreateSFTPClient(sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get SFTP client: %w", err)
	}

	return sftpClient.GetFileInfo(path)
}

// UploadFile uploads a single file
// Returns transferID for progress tracking
func (s *SFTPService) UploadFile(sessionID string, localPath string, remotePath string, progressCallback ProgressCallback) (string, error) {
	sftpClient, err := s.sessionManager.GetOrCreateSFTPClient(sessionID)
	if err != nil {
		return "", fmt.Errorf("failed to get SFTP client: %w", err)
	}

	localFilename := filepath.Base(localPath)
	remoteFilePath := joinRemoteUploadPath(remotePath, localFilename)
	return s.startFileUpload(sessionID, sftpClient, localPath, remoteFilePath, localFilename, progressCallback)
}

func (s *SFTPService) startFileUpload(sessionID string, sftpClient *ssh.SFTPClient, localPath, remoteFilePath, displayName string, progressCallback ProgressCallback) (string, error) {
	transfer, err := s.transferManager.StartTransfer(sessionID, "upload", []string{localPath})
	if err != nil {
		return "", fmt.Errorf("failed to start transfer: %w", err)
	}

	go func() {
		unlock := s.lockSessionUpload(sessionID)
		defer unlock()
		progressCb := func(progress ssh.TransferProgress) {
			progress.TransferID = transfer.ID
			progress.SessionID = sessionID
			progress.Filename = displayName

			s.transferManager.UpdateProgress(transfer.ID, progress)

			if progressCallback != nil {
				progressCallback(progress)
			}
		}

		err := sftpClient.UploadFileContext(transfer.Context(), localPath, remoteFilePath, progressCb)
		if err != nil {
			errorProgress := ssh.TransferProgress{
				TransferID: transfer.ID,
				SessionID:  sessionID,
				Filename:   displayName,
				Status:     transferErrorStatus(err),
				Error:      err.Error(),
			}
			s.transferManager.UpdateProgress(transfer.ID, errorProgress)
			if progressCallback != nil {
				progressCallback(errorProgress)
			}
		}

		s.transferManager.CleanupTransfer(transfer.ID)
	}()

	return transfer.ID, nil
}

// UploadFiles uploads files and directories. Directories are expanded into a
// relative tree under remotePath (the folder name is preserved).
func (s *SFTPService) UploadFiles(sessionID string, localPaths []string, remotePath string, progressCallback ProgressCallback) ([]string, error) {
	items, err := ExpandLocalUploadPaths(localPaths)
	if err != nil {
		return nil, err
	}
	return s.UploadItems(sessionID, remotePath, items, progressCallback)
}

// UploadItems uploads an already expanded local tree, using each item's RelPath.
// Directories and files share one transfer and run one at a time on the existing
// SFTP channel so a large folder cannot fan out thousands of goroutines or stall sshd.
func (s *SFTPService) UploadItems(sessionID, remotePath string, items []LocalUploadItem, progressCallback ProgressCallback) ([]string, error) {
	if len(items) == 0 {
		return []string{}, nil
	}

	sftpClient, err := s.sessionManager.GetOrCreateSFTPClient(sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get SFTP client: %w", err)
	}

	return s.queueUpload(sessionID, remotePath, items, sftpClient, progressCallback)
}

func (s *SFTPService) queueUpload(sessionID, remotePath string, items []LocalUploadItem, sftpClient *ssh.SFTPClient, progressCallback ProgressCallback) ([]string, error) {
	_, files := partitionLocalUploadItems(items)
	paths := make([]string, 0, len(files))
	for _, file := range files {
		paths = append(paths, file.LocalPath)
	}
	transfer, err := s.transferManager.StartTransfer(sessionID, "upload", paths)
	if err != nil {
		return nil, fmt.Errorf("failed to start transfer: %w", err)
	}

	go s.runItemUpload(sessionID, remotePath, items, sftpClient, transfer, progressCallback)
	return []string{transfer.ID}, nil
}

func (s *SFTPService) runItemUpload(
	sessionID, remotePath string,
	items []LocalUploadItem,
	sftpClient *ssh.SFTPClient,
	transfer *ssh.TransferContext,
	progressCallback ProgressCallback,
) {
	defer s.transferManager.CleanupTransfer(transfer.ID)
	unlock := s.lockSessionUpload(sessionID)
	defer unlock()

	_, files := partitionLocalUploadItems(items)
	rels := make([]string, 0, len(files))
	sizes := make(map[string]int64, len(files))
	var totalBytes int64
	for _, file := range files {
		name := stringsTrimUploadName(file.RelPath, file.LocalPath)
		rels = append(rels, name)
		info, statErr := os.Stat(file.LocalPath)
		if statErr != nil {
			s.emitUpload(transfer, sessionID, progressCallback, ssh.TransferProgress{
				Filename: name,
				Status:   "failed",
				Error:    statErr.Error(),
			})
			return
		}
		sizes[file.LocalPath] = info.Size()
		totalBytes += info.Size()
	}

	label := UploadBatchLabel(rels)
	currentName := label
	var completedBytes, resumedAt int64
	next := 0
	emit := func(name string, sent int64, speed int64, status, errMsg string) {
		if name == "" {
			name = currentName
		}
		percentage := transferPercentage(sent, totalBytes)
		if status == "completed" {
			percentage = 100
			sent = totalBytes
		}
		s.emitUpload(transfer, sessionID, progressCallback, ssh.TransferProgress{
			Filename:   name,
			ResumedAt:  resumedAt,
			BytesSent:  sent,
			TotalBytes: totalBytes,
			Percentage: percentage,
			Speed:      speed,
			Status:     status,
			Error:      errMsg,
		})
	}

	if len(rels) > 0 {
		emit(rels[0], 0, 0, "running", "")
	}

	err := runFolderUpload(folderUploadRunner{
		mkdir: sftpClient.EnsureDirectory,
		upload: func(localPath, remoteFile string) error {
			name := stringsTrimUploadName("", localPath)
			for _, file := range files {
				if file.LocalPath == localPath {
					name = stringsTrimUploadName(file.RelPath, file.LocalPath)
					break
				}
			}
			currentName = name
			fileSize := sizes[localPath]
			uploadErr := sftpClient.UploadFileContext(transfer.Context(), localPath, remoteFile, func(progress ssh.TransferProgress) {
				resumedAt = progress.ResumedAt
				emit(name, completedBytes+progress.BytesSent, progress.Speed, "running", "")
			})
			if uploadErr != nil {
				return uploadErr
			}
			next++
			completedBytes += fileSize
			emit(name, completedBytes, 0, "running", "")
			return nil
		},
		cancelled: transfer.IsCancelled,
	}, remotePath, items)

	switch {
	case err != nil && (errors.Is(err, ssh.ErrPaused) || errors.Is(context.Cause(transfer.Context()), ssh.ErrPaused)):
		dirs, _ := partitionLocalUploadItems(items)
		var part *ssh.PausedTransfer
		sent := completedBytes
		if errors.As(err, &part) {
			sent += part.Offset
		}
		s.paused.Store(transfer.ID, resumeJob{part: part, identity: sftpClient.Identity(), remote: remotePath, items: append(dirs, files[next:]...)})
		emit(currentName, sent, 0, "paused", err.Error())
	case errors.Is(err, errFolderUploadCancelled), errors.Is(err, context.Canceled):
		emit(currentName, completedBytes, 0, "cancelled", err.Error())
	case err != nil:
		emit(currentName, completedBytes, 0, "failed", err.Error())
	default:
		emit(label, totalBytes, 0, "completed", "")
	}
}

func stringsTrimUploadName(relPath, localPath string) string {
	name := filepath.ToSlash(relPath)
	if name == "" || name == "." {
		name = filepath.Base(localPath)
	}
	return name
}

func (s *SFTPService) emitUpload(transfer *ssh.TransferContext, sessionID string, progressCallback ProgressCallback, progress ssh.TransferProgress) {
	progress.TransferID = transfer.ID
	progress.SessionID = sessionID
	s.transferManager.UpdateProgress(transfer.ID, progress)
	if progressCallback != nil {
		progressCallback(progress)
	}
}

// DownloadFile downloads a single file
// Returns transferID for progress tracking
func (s *SFTPService) DownloadFile(sessionID string, remotePath string, localPath string, progressCallback ProgressCallback) (string, error) {
	sftpClient, err := s.sessionManager.GetOrCreateSFTPClient(sessionID)
	if err != nil {
		return "", fmt.Errorf("failed to get SFTP client: %w", err)
	}

	return s.queueDownload(sessionID, remotePath, localPath, sftpClient, progressCallback)
}

func (s *SFTPService) queueDownload(sessionID, remotePath, localPath string, sftpClient *ssh.SFTPClient, progressCallback ProgressCallback) (string, error) {
	// Extract filename from remote path and append to local directory
	remoteFilename := filepath.Base(remotePath)
	localFilePath := filepath.Join(localPath, remoteFilename)

	// Create transfer context
	transfer, err := s.transferManager.StartTransfer(sessionID, "download", []string{remotePath})
	if err != nil {
		return "", fmt.Errorf("failed to start transfer: %w", err)
	}

	// Start download in goroutine
	go func() {
		// Progress callback wrapper
		progressCb := func(progress ssh.TransferProgress) {
			progress.TransferID = transfer.ID
			progress.SessionID = sessionID
			progress.Filename = remoteFilename

			// Update transfer manager
			s.transferManager.UpdateProgress(transfer.ID, progress)

			// Call external callback
			if progressCallback != nil {
				progressCallback(progress)
			}
		}

		// Perform download
		err := sftpClient.DownloadFileContext(transfer.Context(), remotePath, localFilePath, progressCb)
		if err != nil && (errors.Is(err, ssh.ErrPaused) || errors.Is(context.Cause(transfer.Context()), ssh.ErrPaused)) {
			progress := transfer.GetProgress()
			var part *ssh.PausedTransfer
			if errors.As(err, &part) {
				progress.BytesSent = part.Offset
				progress.Percentage = transferPercentage(part.Offset, progress.TotalBytes)
			}
			s.paused.Store(transfer.ID, resumeJob{part: part, identity: sftpClient.Identity(), remote: remotePath, local: localPath})
			progress.Status = "paused"
			progress.Speed = 0
			progress.Error = err.Error()
			progressCb(progress)
		} else if err != nil {
			errorProgress := ssh.TransferProgress{
				TransferID: transfer.ID,
				SessionID:  sessionID,
				Filename:   remoteFilename,
				Status:     transferErrorStatus(err),
				Error:      err.Error(),
			}
			s.transferManager.UpdateProgress(transfer.ID, errorProgress)
			if progressCallback != nil {
				progressCallback(errorProgress)
			}
		}

		s.transferManager.CleanupTransfer(transfer.ID)
	}()

	return transfer.ID, nil
}

// DownloadFiles downloads multiple files
func (s *SFTPService) DownloadFiles(sessionID string, remotePaths []string, localPath string, progressCallback ProgressCallback) ([]string, error) {
	transferIDs := make([]string, 0, len(remotePaths))

	for _, remotePath := range remotePaths {
		transferID, err := s.DownloadFile(sessionID, remotePath, localPath, progressCallback)
		if err != nil {
			return transferIDs, err
		}
		transferIDs = append(transferIDs, transferID)
	}

	return transferIDs, nil
}

// DeleteFile deletes a single file or directory
func (s *SFTPService) DeleteFile(sessionID string, path string) error {
	sftpClient, err := s.sessionManager.GetOrCreateSFTPClient(sessionID)
	if err != nil {
		return fmt.Errorf("failed to get SFTP client: %w", err)
	}

	// Check if it's a directory
	fileInfo, err := sftpClient.GetFileInfo(path)
	if err != nil {
		return fmt.Errorf("failed to get file info: %w", err)
	}

	if fileInfo.IsDir {
		return sftpClient.DeleteDirectory(path)
	}

	return sftpClient.DeleteFile(path)
}

// DeleteFiles deletes multiple files or directories
func (s *SFTPService) DeleteFiles(sessionID string, paths []string) error {
	for _, path := range paths {
		if err := s.DeleteFile(sessionID, path); err != nil {
			return err
		}
	}
	return nil
}

// RenameFile renames a file or directory
func (s *SFTPService) RenameFile(sessionID string, oldPath string, newPath string) error {
	sftpClient, err := s.sessionManager.GetOrCreateSFTPClient(sessionID)
	if err != nil {
		return fmt.Errorf("failed to get SFTP client: %w", err)
	}

	return sftpClient.RenameFile(oldPath, newPath)
}

// CreateDirectory creates a new directory
func (s *SFTPService) CreateDirectory(sessionID string, path string) error {
	sftpClient, err := s.sessionManager.GetOrCreateSFTPClient(sessionID)
	if err != nil {
		return fmt.Errorf("failed to get SFTP client: %w", err)
	}

	return sftpClient.CreateDirectory(path)
}

// ReadTextFile loads a remote UTF-8 text file for the online editor.
func (s *SFTPService) ReadTextFile(sessionID string, path string) (*ssh.RemoteTextFile, error) {
	sftpClient, err := s.sessionManager.GetOrCreateSFTPClient(sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get SFTP client: %w", err)
	}
	return sftpClient.ReadTextFile(path)
}

// WriteTextFile writes UTF-8 text back to an existing remote file.
func (s *SFTPService) WriteTextFile(sessionID string, path string, content string) error {
	sftpClient, err := s.sessionManager.GetOrCreateSFTPClient(sessionID)
	if err != nil {
		return fmt.Errorf("failed to get SFTP client: %w", err)
	}
	return sftpClient.WriteTextFile(path, content)
}

// CreateFile creates an empty remote file.
func (s *SFTPService) CreateFile(sessionID string, path string) error {
	sftpClient, err := s.sessionManager.GetOrCreateSFTPClient(sessionID)
	if err != nil {
		return fmt.Errorf("failed to get SFTP client: %w", err)
	}

	return sftpClient.CreateFile(path)
}

// CopyFile copies a remote file to another remote path.
func (s *SFTPService) CopyFile(sessionID string, srcPath string, dstPath string) error {
	sftpClient, err := s.sessionManager.GetOrCreateSFTPClient(sessionID)
	if err != nil {
		return fmt.Errorf("failed to get SFTP client: %w", err)
	}

	return sftpClient.CopyFile(srcPath, dstPath)
}

// ChmodFile updates remote file permissions.
func (s *SFTPService) ChmodFile(sessionID string, path string, mode string) error {
	sftpClient, err := s.sessionManager.GetOrCreateSFTPClient(sessionID)
	if err != nil {
		return fmt.Errorf("failed to get SFTP client: %w", err)
	}

	return sftpClient.ChmodFile(path, mode)
}

func transferErrorStatus(err error) string {
	if errors.Is(err, context.Canceled) {
		return "cancelled"
	}
	return "failed"
}

type resumeJob struct {
	part                    *ssh.PausedTransfer
	identity, remote, local string
	items                   []LocalUploadItem
}

func (s *SFTPService) PauseTransfer(id string) error { return s.transferManager.PauseTransfer(id) }

// 只使用已校验过的同一路由和账号，校验后沿用该客户端，避免会话切换时误传。
func (s *SFTPService) ResumeTransfer(id, sessionID string, cb ProgressCallback) (string, error) {
	return s.resolvePaused(id, sessionID, cb, false)
}

func (s *SFTPService) DiscardPausedTransfer(id, sessionID string) error {
	_, err := s.resolvePaused(id, sessionID, nil, true)
	return err
}
func (s *SFTPService) resolvePaused(id, sessionID string, cb ProgressCallback, discard bool) (string, error) {
	value, ok := s.paused.Load(id)
	if !ok {
		return "", errors.New("没有可继续的传输")
	}
	job := value.(resumeJob)
	client, err := s.sessionManager.GetOrCreateSFTPClient(sessionID)
	if err != nil || job.identity == "" || client.Identity() != job.identity {
		return "", errors.New("请先切换到原 SSH 连接并确认已登录")
	}
	if !discard {
		if err = job.part.CheckPausedFile(); err != nil {
			return "", err
		}
	}
	if _, ok = s.paused.LoadAndDelete(id); !ok {
		return "", errors.New("任务已继续")
	}
	var transferID string
	if discard {
		err = job.part.Discard(client)
	} else if job.items != nil {
		var ids []string
		ids, err = s.queueUpload(sessionID, job.remote, job.items, client, cb)
		if err == nil {
			transferID = ids[0]
		}
	} else {
		transferID, err = s.queueDownload(sessionID, job.remote, job.local, client, cb)
	}
	if err != nil {
		s.paused.Store(id, job)
	}
	return transferID, err
}

// CancelTransfer cancels a file transfer
func (s *SFTPService) CancelTransfer(transferID string) error {
	return s.transferManager.CancelTransfer(transferID)
}

// GetTransferStatus gets the status of a transfer
func (s *SFTPService) GetTransferStatus(transferID string) (*ssh.TransferProgress, error) {
	progress, err := s.transferManager.GetProgress(transferID)
	if err != nil {
		return nil, err
	}
	return &progress, nil
}

// SearchDirectories searches for directories matching the query recursively
func (s *SFTPService) SearchDirectories(sessionID string, searchPath string, query string, maxDepth int, maxResults int) ([]ssh.SearchResult, error) {
	sftpClient, err := s.sessionManager.GetOrCreateSFTPClient(sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get SFTP client: %w", err)
	}

	return sftpClient.SearchDirectories(searchPath, query, maxDepth, maxResults)
}

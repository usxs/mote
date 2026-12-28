package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/usxs/mote/internal/autobackup"
	"github.com/usxs/mote/internal/backup"
	"github.com/usxs/mote/internal/safehttp"
	"github.com/usxs/mote/internal/version"
)

type restoreRequestError struct {
	status int
	code   string
	msg    string
}

func (e *restoreRequestError) Error() string { return e.msg }

const maxBackupPasswordLength = 1024

func validateBackupPassword(password string) error {
	if len(password) > maxBackupPasswordLength {
		return &restoreRequestError{status: http.StatusBadRequest, code: "invalid_password", msg: "备份密码过长"}
	}
	return nil
}

// createBackupFile renders a full backup archive into a temporary file in the
// data directory. The caller owns and removes the returned file.
func (s *Server) createBackupFile(cfgPath string) (string, *backup.Info, error) {
	st := s.db()
	if st == nil {
		return "", nil, errors.New("数据库尚未就绪")
	}
	cfg := s.configSnapshot()
	if cfgPath != "" {
		cfg.DataDir = cfgPath
	}
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		return "", nil, fmt.Errorf("创建临时目录失败: %w", err)
	}
	tmp, err := os.CreateTemp(cfg.DataDir, ".mote-backup-*.zip")
	if err != nil {
		return "", nil, fmt.Errorf("创建备份文件失败: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		_ = tmp.Close()
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	info, err := backup.Create(context.Background(), backupEnv(cfg), st.DB(), version.Version, tmp)
	if err != nil {
		return "", nil, fmt.Errorf("生成备份失败: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return "", nil, fmt.Errorf("写入备份失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", nil, fmt.Errorf("关闭备份文件失败: %w", err)
	}
	cleanup = false
	return tmpName, info, nil
}

// handleAdminBackupDownload creates an optionally password-encrypted backup.
// The password travels only inside the POST JSON body and is never persisted.
func (s *Server) handleAdminBackupDownload(w http.ResponseWriter, r *http.Request) {
	if s.requireStore(w) == nil {
		return
	}
	var req struct {
		Password        string `json:"password"`
		ConfirmPassword string `json:"confirm_password"`
	}
	if !decodeJSON(w, r, &req, 8<<10) {
		return
	}
	if err := validateBackupPassword(req.Password); err != nil {
		s.writeRestoreError(w, err)
		return
	}
	if req.Password != "" && req.Password != req.ConfirmPassword {
		writeFail(w, http.StatusBadRequest, "password_mismatch", "两次输入的备份密码不一致")
		return
	}
	cfg := s.configSnapshot()
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
	zipPath, info, err := s.createBackupFile(cfg.DataDir)
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "backup_failed", err.Error())
		return
	}
	defer os.Remove(zipPath)

	servePath := zipPath
	encrypted := false
	if req.Password != "" {
		encFile, err := os.CreateTemp(cfg.DataDir, ".mote-backup-enc-*.zip")
		if err != nil {
			writeFail(w, http.StatusInternalServerError, "backup_failed", "创建加密备份文件失败: "+err.Error())
			return
		}
		encPath := encFile.Name()
		defer os.Remove(encPath)
		in, err := os.Open(zipPath)
		if err != nil {
			_ = encFile.Close()
			writeFail(w, http.StatusInternalServerError, "backup_failed", "读取备份失败: "+err.Error())
			return
		}
		encErr := backup.EncryptStream(r.Context(), in, encFile, req.Password)
		_ = in.Close()
		if encErr == nil {
			encErr = encFile.Sync()
		}
		closeErr := encFile.Close()
		if encErr == nil {
			encErr = closeErr
		}
		if encErr != nil {
			writeFail(w, http.StatusInternalServerError, "backup_failed", "加密备份失败: "+encErr.Error())
			return
		}
		servePath = encPath
		encrypted = true
	}

	f, err := os.Open(servePath)
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "backup_failed", "读取备份失败: "+err.Error())
		return
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "backup_failed", "读取备份失败: "+err.Error())
		return
	}
	filename := fmt.Sprintf("mote-backup-%s.zip", time.Now().Format("20060102-150405"))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Backup-Database", info.Database)
	if encrypted {
		w.Header().Set("X-Backup-Encrypted", "1")
	}
	http.ServeContent(w, r, filename, stat.ModTime(), f)
}

// stageRestore validates an archive (decrypting it when needed) and stages it
// for the next restart. Decrypted plaintext copies are always removed.
func (s *Server) stageRestore(ctx context.Context, archivePath, password string) (*backup.State, error) {
	if err := validateBackupPassword(password); err != nil {
		return nil, err
	}
	cfg := s.configSnapshot()
	stagePath := archivePath
	encrypted, err := backup.IsEncryptedFile(archivePath)
	if err != nil {
		return nil, &restoreRequestError{status: http.StatusBadRequest, code: "invalid_backup", msg: "无法读取备份文件"}
	}
	if encrypted {
		if password == "" {
			return nil, &restoreRequestError{status: http.StatusBadRequest, code: "password_required", msg: "该备份已加密，请输入备份密码"}
		}
		dec, err := os.CreateTemp(cfg.DataDir, ".mote-restore-dec-*.zip")
		if err != nil {
			return nil, &restoreRequestError{status: http.StatusInternalServerError, code: "restore_failed", msg: "创建临时文件失败"}
		}
		decPath := dec.Name()
		defer os.Remove(decPath)
		in, err := os.Open(archivePath)
		if err != nil {
			_ = dec.Close()
			return nil, &restoreRequestError{status: http.StatusBadRequest, code: "invalid_backup", msg: "无法读取备份文件"}
		}
		decErr := backup.DecryptStream(ctx, in, dec, password)
		_ = in.Close()
		if decErr == nil {
			decErr = dec.Sync()
		}
		closeErr := dec.Close()
		if decErr == nil {
			decErr = closeErr
		}
		if decErr != nil {
			if errors.Is(decErr, backup.ErrEncryptedWrongPassword) || errors.Is(decErr, backup.ErrEncryptedCorruption) ||
				errors.Is(decErr, backup.ErrEncryptedTruncated) || errors.Is(decErr, backup.ErrEncryptedInvalidFormat) {
				return nil, &restoreRequestError{status: http.StatusBadRequest, code: "invalid_password", msg: "备份密码错误或文件已损坏"}
			}
			return nil, &restoreRequestError{status: http.StatusBadRequest, code: "invalid_backup", msg: "解密备份失败"}
		}
		stagePath = decPath
	}
	state, err := backup.Stage(ctx, backupEnv(cfg), stagePath)
	if err != nil {
		return nil, &restoreRequestError{status: http.StatusBadRequest, code: "invalid_backup", msg: err.Error()}
	}
	return state, nil
}

func (s *Server) writeRestoreError(w http.ResponseWriter, err error) {
	var re *restoreRequestError
	if errors.As(err, &re) {
		writeFail(w, re.status, re.code, re.msg)
		return
	}
	writeFail(w, http.StatusBadRequest, "invalid_backup", err.Error())
}

// handleAdminRestore stages an uploaded archive (plain or encrypted).
func (s *Server) handleAdminRestore(w http.ResponseWriter, r *http.Request) {
	st := s.db()
	if st == nil {
		writeFail(w, http.StatusServiceUnavailable, "database_missing", "数据库尚未就绪")
		return
	}
	cfg := s.configSnapshot()
	_ = http.NewResponseController(w).SetReadDeadline(time.Time{})
	r.Body = http.MaxBytesReader(w, r.Body, backup.MaxUploadBytes)
	if r.ContentLength > backup.MaxUploadBytes {
		writeFail(w, http.StatusRequestEntityTooLarge, "too_large", "备份文件过大")
		return
	}
	reader, err := r.MultipartReader()
	if err != nil {
		writeFail(w, http.StatusBadRequest, "invalid_upload", "请使用 multipart/form-data 上传备份文件")
		return
	}
	tmp, err := os.CreateTemp(cfg.DataDir, ".mote-restore-*.zip")
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "restore_failed", "创建临时文件失败: "+err.Error())
		return
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	var (
		received bool
		copyErr  error
		password string
		passErr  error
	)
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			copyErr = err
			break
		}
		switch part.FormName() {
		case "password":
			buf, err := io.ReadAll(io.LimitReader(part, maxBackupPasswordLength+1))
			_ = part.Close()
			if err != nil {
				passErr = err
				break
			}
			if len(buf) > maxBackupPasswordLength {
				passErr = &restoreRequestError{status: http.StatusBadRequest, code: "invalid_password", msg: "备份密码过长"}
				break
			}
			password = string(buf)
			continue
		case "file":
		default:
			_ = part.Close()
			continue
		}
		if part.FileName() == "" {
			_ = part.Close()
			continue
		}
		if received {
			_ = part.Close()
			copyErr = fmt.Errorf("一次只能上传一个备份文件")
			break
		}
		received = true
		if _, copyErr = io.Copy(tmp, io.LimitReader(part, backup.MaxUploadBytes+1)); copyErr != nil {
			_ = part.Close()
			break
		}
		_ = part.Close()
		if size, err := tmp.Seek(0, io.SeekCurrent); err == nil && size > backup.MaxUploadBytes {
			copyErr = fmt.Errorf("备份文件过大")
			break
		}
	}
	closeErr := tmp.Close()
	if passErr != nil {
		s.writeRestoreError(w, passErr)
		return
	}
	if copyErr == nil {
		copyErr = closeErr
	}
	if copyErr != nil {
		var maxErr *http.MaxBytesError
		if errors.As(copyErr, &maxErr) {
			writeFail(w, http.StatusRequestEntityTooLarge, "too_large", "备份文件过大")
			return
		}
		writeFail(w, http.StatusBadRequest, "invalid_upload", "读取上传文件失败: "+copyErr.Error())
		return
	}
	if !received {
		writeFail(w, http.StatusBadRequest, "invalid_upload", "请选择备份压缩包")
		return
	}
	state, err := s.stageRestore(r.Context(), tmpName, password)
	if err != nil {
		s.writeRestoreError(w, err)
		return
	}
	writeOK(w, map[string]any{
		"pending":          state,
		"restart_required": true,
	}, nil)
}

// handleAdminRestoreLocal stages one of the managed local auto-backup files.
func (s *Server) handleAdminRestoreLocal(w http.ResponseWriter, r *http.Request) {
	m := s.autoBackupManagerOrFail(w)
	if m == nil {
		return
	}
	var req struct {
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &req, 16<<10) {
		return
	}
	path, err := m.LocalFilePath(req.Name)
	if err != nil {
		switch {
		case errors.Is(err, autobackup.ErrInvalidName):
			writeFail(w, http.StatusBadRequest, "invalid_name", "备份文件名无效")
		case errors.Is(err, autobackup.ErrNotFound):
			writeFail(w, http.StatusNotFound, "not_found", "备份文件不存在")
		default:
			writeFail(w, http.StatusInternalServerError, "restore_failed", "读取备份文件失败")
		}
		return
	}
	state, err := s.stageRestore(r.Context(), path, req.Password)
	if err != nil {
		s.writeRestoreError(w, err)
		return
	}
	writeOK(w, map[string]any{"pending": state, "restart_required": true}, nil)
}

// handleAdminRestoreURL downloads a remote backup archive with SSRF
// protections and stages it for the next restart.
func (s *Server) handleAdminRestoreURL(w http.ResponseWriter, r *http.Request) {
	if s.requireStore(w) == nil {
		return
	}
	var req struct {
		URL      string `json:"url"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &req, 16<<10) {
		return
	}
	if err := validateBackupPassword(req.Password); err != nil {
		s.writeRestoreError(w, err)
		return
	}
	cfg := s.configSnapshot()
	tmpName := filepath.Join(cfg.DataDir, fmt.Sprintf(".mote-restore-remote-%d.zip", time.Now().UnixNano()))
	defer os.Remove(tmpName)

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Minute)
	defer cancel()
	_, err := safehttp.GetToFile(ctx, req.URL, tmpName, safehttp.Options{Timeout: 30 * time.Minute, MaxBytes: backup.MaxUploadBytes})
	if err != nil {
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			writeFail(w, http.StatusGatewayTimeout, "timeout", "远程备份下载超时")
		case errors.Is(err, safehttp.ErrBlockedURL):
			writeFail(w, http.StatusBadRequest, "blocked_url", "仅允许访问公网 HTTPS 地址")
		case errors.Is(err, safehttp.ErrTooLarge):
			writeFail(w, http.StatusRequestEntityTooLarge, "too_large", "远程备份文件过大")
		default:
			writeFail(w, http.StatusBadRequest, "download_failed", "远程备份下载失败")
		}
		return
	}
	state, err := s.stageRestore(r.Context(), tmpName, req.Password)
	if err != nil {
		s.writeRestoreError(w, err)
		return
	}
	writeOK(w, map[string]any{"pending": state, "restart_required": true}, nil)
}

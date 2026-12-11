package server

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/usxs/mote/internal/backup"
	"github.com/usxs/mote/internal/version"
)

// handleAdminBackup streams a zip containing the database and uploads.
func (s *Server) handleAdminBackup(w http.ResponseWriter, r *http.Request) {
	st := s.db()
	if st == nil {
		writeFail(w, http.StatusServiceUnavailable, "database_missing", "数据库尚未就绪")
		return
	}
	cfg := s.configSnapshot()
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		writeFail(w, http.StatusInternalServerError, "backup_failed", "创建临时目录失败: "+err.Error())
		return
	}
	// Backups can exceed the server's normal write timeout.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
	tmp, err := os.CreateTemp(cfg.DataDir, ".mote-backup-*.zip")
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "backup_failed", "创建备份文件失败: "+err.Error())
		return
	}
	tmpName := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}()
	info, err := backup.Create(r.Context(), &cfg, st.DB(), version.Version, tmp)
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "backup_failed", "生成备份失败: "+err.Error())
		return
	}
	if err := tmp.Sync(); err != nil {
		writeFail(w, http.StatusInternalServerError, "backup_failed", "写入备份失败: "+err.Error())
		return
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		writeFail(w, http.StatusInternalServerError, "backup_failed", "读取备份失败: "+err.Error())
		return
	}
	filename := fmt.Sprintf("mote-backup-%s.zip", time.Now().Format("20060102-150405"))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Backup-Database", info.Database)
	http.ServeContent(w, r, filename, info.CreatedAt, tmp)
}

// handleAdminRestore stages an uploaded archive. The replacement happens on
// the next start so the running process never swaps a live database file.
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
		if part.FormName() != "file" || part.FileName() == "" {
			_ = part.Close()
			continue
		}
		if received {
			_ = part.Close()
			copyErr = fmt.Errorf("一次只能上传一个备份文件")
			break
		}
		received = true
		_, copyErr = io.Copy(tmp, io.LimitReader(part, backup.MaxUploadBytes+1))
		_ = part.Close()
		if copyErr != nil {
			break
		}
		if size, err := tmp.Seek(0, io.SeekCurrent); err == nil && size > backup.MaxUploadBytes {
			copyErr = fmt.Errorf("备份文件过大")
			break
		}
	}
	closeErr := tmp.Close()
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
	state, err := backup.Stage(r.Context(), &cfg, tmpName)
	if err != nil {
		writeFail(w, http.StatusBadRequest, "invalid_backup", err.Error())
		return
	}
	writeOK(w, map[string]any{
		"pending":          state,
		"restart_required": true,
	}, nil)
}

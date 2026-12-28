package server

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/usxs/mote/internal/backup"
	"github.com/usxs/mote/internal/config"
	"github.com/usxs/mote/internal/version"
)

// backupEnv adapts server configuration to the backup package's plain-value
// environment so backup does not import config.
func backupEnv(cfg config.Config) backup.Env {
	return backup.Env{
		DataDir:    cfg.DataDir,
		UploadsDir: cfg.UploadsDir(),
		SQLiteFile: cfg.SQLiteFile(),
		Database: backup.Database{
			Driver: cfg.Database.Driver,
			DSN:    cfg.Database.DSN,
		},
	}
}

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
	info, err := backup.Create(r.Context(), backupEnv(cfg), st.DB(), version.Version, tmp)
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

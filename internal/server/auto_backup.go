package server

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/usxs/mote/internal/autobackup"
	"github.com/usxs/mote/internal/backup"
	"github.com/usxs/mote/internal/notify"
	"github.com/usxs/mote/internal/version"
)

type autoBackupSettings struct {
	s *Server
}

func (a autoBackupSettings) Setting(key, fallback string) string {
	st := a.s.db()
	if st == nil {
		return fallback
	}
	return st.Setting(key, fallback)
}

func (a autoBackupSettings) SetSettings(ctx context.Context, values map[string]string) error {
	st := a.s.db()
	if st == nil {
		return errors.New("数据库尚未就绪")
	}
	return st.SetSettings(ctx, values)
}

func (s *Server) nowAutoBackupMeta() autobackup.Meta {
	cfg := s.configSnapshot()
	meta := autobackup.Meta{DataDir: cfg.DataDir, Timezone: autobackup.DefaultTimezone}
	if sc, err := s.siteSettings(); err == nil {
		meta.SiteTitle = sc.Title
		if strings.TrimSpace(sc.Timezone) != "" {
			meta.Timezone = sc.Timezone
		}
	}
	return meta
}

func (s *Server) newAutoBackupManager() *autobackup.Manager {
	return autobackup.NewManager(autobackup.ManagerOptions{
		Store: autoBackupSettings{s: s},
		Meta:  s.nowAutoBackupMeta,
		Backup: func(ctx context.Context, w io.Writer) error {
			cfg := s.configSnapshot()
			st := s.db()
			if st == nil {
				return errors.New("数据库尚未就绪")
			}
			_, err := backup.Create(ctx, backupEnv(cfg), st.DB(), version.Version, w)
			return err
		},
		Notifier: s.autoBackupNotifier,
	})
}

// startAutoBackupManager starts a manager against the current database,
// replacing any previous one. The lifecycle manager calls it when the
// autobackup component starts or is restarted.
func (s *Server) startAutoBackupManager() {
	s.autoBackupMu.Lock()
	defer s.autoBackupMu.Unlock()
	if s.autoBackupMgr != nil {
		s.autoBackupMgr.Close()
		s.autoBackupMgr = nil
	}
	if s.db() == nil {
		return
	}
	m := s.newAutoBackupManager()
	s.autoBackupMgr = m
	m.Start()
}

func (s *Server) stopAutoBackup() {
	s.autoBackupMu.Lock()
	m := s.autoBackupMgr
	s.autoBackupMgr = nil
	s.autoBackupMu.Unlock()
	if m != nil {
		m.Close()
	}
}

func (s *Server) autoBackup() *autobackup.Manager {
	s.autoBackupMu.Lock()
	defer s.autoBackupMu.Unlock()
	return s.autoBackupMgr
}

type autoBackupPayload struct {
	Config   autobackup.Config     `json:"config"`
	State    autobackup.StateView  `json:"state"`
	Running  bool                  `json:"running"`
	Phase    string                `json:"phase"`
	Timezone string                `json:"timezone"`
	Files    []autobackup.FileInfo `json:"files"`
}

func (s *Server) autoBackupPayload(m *autobackup.Manager) (autoBackupPayload, error) {
	snap := m.Snapshot()
	files, err := m.ListLocal()
	if err != nil {
		return autoBackupPayload{}, err
	}
	running := snap.State.Running
	phase := snap.State.Phase
	if !running {
		phase = autobackup.PhaseIdle
	}
	return autoBackupPayload{
		Config:   snap.Config,
		State:    snap.State,
		Running:  running,
		Phase:    phase,
		Timezone: snap.Timezone,
		Files:    files,
	}, nil
}

func (s *Server) autoBackupManagerOrFail(w http.ResponseWriter) *autobackup.Manager {
	if s.requireStore(w) == nil {
		return nil
	}
	m := s.autoBackup()
	if m == nil {
		writeFail(w, http.StatusServiceUnavailable, "auto_backup_unavailable", "自动备份服务尚未就绪")
		return nil
	}
	return m
}

func (s *Server) handleAdminGetAutoBackup(w http.ResponseWriter, r *http.Request) {
	m := s.autoBackupManagerOrFail(w)
	if m == nil {
		return
	}
	payload, err := s.autoBackupPayload(m)
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "auto_backup_failed", "读取自动备份数据失败："+err.Error())
		return
	}
	if s.demo {
		// Demo visitors can inspect the schedule, but not remote endpoints,
		// credentials, or backup file names.
		payload.Config.Remote = autobackup.RemoteConfig{Type: "off"}
		payload.Files = nil
	}
	writeOK(w, payload, nil)
}

func (s *Server) handleAdminSaveAutoBackup(w http.ResponseWriter, r *http.Request) {
	m := s.autoBackupManagerOrFail(w)
	if m == nil {
		return
	}
	var req autobackup.Config
	if !decodeJSON(w, r, &req, 64<<10) {
		return
	}
	if err := m.ValidateConfig(req); err != nil {
		s.badRequest(w, err.Error())
		return
	}
	if _, err := m.SaveConfig(r.Context(), req); err != nil {
		if errors.Is(err, autobackup.ErrClosed) {
			writeFail(w, http.StatusServiceUnavailable, "auto_backup_unavailable", "自动备份服务尚未就绪")
			return
		}
		writeStoreError(w, err)
		return
	}
	payload, err := s.autoBackupPayload(m)
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "auto_backup_failed", "读取自动备份数据失败："+err.Error())
		return
	}
	writeOK(w, payload, nil)
}

func (s *Server) handleAdminTestAutoBackup(w http.ResponseWriter, r *http.Request) {
	m := s.autoBackupManagerOrFail(w)
	if m == nil {
		return
	}
	var req autobackup.Config
	if !decodeJSON(w, r, &req, 64<<10) {
		return
	}
	if err := m.TestConnection(r.Context(), req); err != nil {
		writeFail(w, http.StatusBadRequest, "connection_failed", err.Error())
		return
	}
	writeOK(w, map[string]any{"ok": true}, nil)
}

func (s *Server) handleAdminRunAutoBackup(w http.ResponseWriter, r *http.Request) {
	m := s.autoBackupManagerOrFail(w)
	if m == nil {
		return
	}
	if err := m.RunManual(); err != nil {
		switch {
		case errors.Is(err, autobackup.ErrBusy):
			writeFail(w, http.StatusConflict, "backup_busy", "已有备份任务正在运行")
		case errors.Is(err, autobackup.ErrRestorePending):
			writeFail(w, http.StatusConflict, "restore_pending", "存在待完成的恢复操作，请先完成恢复或重启服务")
		case errors.Is(err, autobackup.ErrClosed):
			writeFail(w, http.StatusServiceUnavailable, "auto_backup_unavailable", "自动备份服务尚未就绪")
		default:
			writeFail(w, http.StatusInternalServerError, "auto_backup_failed", err.Error())
		}
		return
	}
	payload, err := s.autoBackupPayload(m)
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "auto_backup_failed", "读取自动备份数据失败："+err.Error())
		return
	}
	writeOK(w, payload, nil)
}

func (s *Server) handleAdminDownloadAutoBackup(w http.ResponseWriter, r *http.Request) {
	m := s.autoBackupManagerOrFail(w)
	if m == nil {
		return
	}
	name := r.PathValue("name")
	path, err := m.LocalFilePath(name)
	if err != nil {
		if errors.Is(err, autobackup.ErrInvalidName) {
			writeFail(w, http.StatusBadRequest, "invalid_name", "备份文件名无效")
		} else if errors.Is(err, autobackup.ErrNotFound) {
			writeFail(w, http.StatusNotFound, "not_found", "备份文件不存在")
		} else {
			writeFail(w, http.StatusInternalServerError, "auto_backup_failed", "读取备份文件失败")
		}
		return
	}
	f, err := os.Open(path)
	if err != nil {
		writeFail(w, http.StatusNotFound, "not_found", "备份文件不存在")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		writeFail(w, http.StatusNotFound, "not_found", "备份文件不存在")
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, name, info.ModTime(), f)
}

func (s *Server) handleAdminDeleteAutoBackup(w http.ResponseWriter, r *http.Request) {
	m := s.autoBackupManagerOrFail(w)
	if m == nil {
		return
	}
	name := r.PathValue("name")
	if err := m.DeleteLocal(name); err != nil {
		switch {
		case errors.Is(err, autobackup.ErrInvalidName):
			writeFail(w, http.StatusBadRequest, "invalid_name", "备份文件名无效")
		case errors.Is(err, autobackup.ErrNotFound):
			writeFail(w, http.StatusNotFound, "not_found", "备份文件不存在")
		default:
			writeFail(w, http.StatusInternalServerError, "auto_backup_failed", "删除备份文件失败："+err.Error())
		}
		return
	}
	payload, err := s.autoBackupPayload(m)
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "auto_backup_failed", "读取自动备份数据失败："+err.Error())
		return
	}
	writeOK(w, payload, nil)
}

func (s *Server) autoBackupNotifier(ctx context.Context, info autobackup.FailureInfo) error {
	errTextForEvent := ""
	if info.Err != nil {
		errTextForEvent = info.Err.Error()
	}
	failedData := map[string]any{
		"file":        info.File,
		"phase":       info.Phase,
		"remote_type": info.RemoteType,
		"error":       errTextForEvent,
	}
	if !info.OccurredAt.IsZero() {
		failedData["occurred_at"] = info.OccurredAt.Unix()
	}
	s.dispatchBackupFailed(failedData)
	cfg := s.notifyConfig()
	if !cfg.Enabled {
		return nil
	}
	english := s.notificationLanguage() == "en"
	site := strings.TrimSpace(info.SiteTitle)
	if site == "" {
		site = "Mote"
	}
	loc, err := time.LoadLocation(info.Timezone)
	if err != nil || strings.TrimSpace(info.Timezone) == "" {
		loc, _ = time.LoadLocation(autobackup.DefaultTimezone)
	}
	if loc == nil {
		loc = time.UTC
	}
	when := info.OccurredAt.In(loc).Format("2006-01-02 15:04:05 MST")
	errText := ""
	if info.Err != nil {
		errText = info.Err.Error()
	}
	phaseZh := "生成本地备份"
	phaseEn := "creating local backup"
	if info.Phase == "upload" {
		phaseZh = "上传远端备份"
		phaseEn = "uploading backup"
	}
	target := info.RemoteType
	if info.RemoteType == autobackup.RemoteWebDAV {
		target = "WebDAV"
	} else if info.RemoteType == autobackup.RemoteS3 {
		target = "S3"
	}

	var subject, title, body string
	if english {
		subject = fmt.Sprintf("[%s] Automatic backup failed", site)
		title = "Automatic backup failed"
		targetLine := ""
		if info.RemoteType != "" {
			targetLine = fmt.Sprintf("Remote: %s\n", target)
		}
		body = fmt.Sprintf("Site: %s\nPhase: %s\nTime: %s\nFile: %s\n%sError: %s\n",
			site, phaseEn, when, info.File, targetLine, errText)
	} else {
		subject = fmt.Sprintf("【%s】自动备份失败", site)
		title = "自动备份失败"
		targetLine := ""
		if info.RemoteType != "" {
			targetLine = fmt.Sprintf("远端类型：%s\n", target)
		}
		body = fmt.Sprintf("站点：%s\n失败阶段：%s\n时间：%s\n文件名：%s\n%s错误：%s\n",
			site, phaseZh, when, info.File, targetLine, errText)
	}

	nctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var errs []error
	if cfg.AdminEmail != "" {
		htmlBody := "<p>" + strings.ReplaceAll(html.EscapeString(body), "\n", "<br>") + "</p>"
		if err := cfg.SendMail(nctx, notify.Message{To: cfg.AdminEmail, Subject: subject, HTML: htmlBody, Text: body}); err != nil {
			slog.Warn("auto backup failure email failed", "error", err)
			errs = append(errs, err)
		}
	}
	if cfg.BarkEnabled && cfg.BarkDeviceKey != "" {
		if err := cfg.SendBarkWith(nctx, title, body, "", "", "", ""); err != nil {
			slog.Warn("auto backup failure bark failed", "error", err)
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

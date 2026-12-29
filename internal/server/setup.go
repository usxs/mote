package server

import (
	"bytes"
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/usxs/mote/internal/config"
	"github.com/usxs/mote/internal/i18n"
	"github.com/usxs/mote/internal/server/themes"
	"github.com/usxs/mote/internal/store"
	"github.com/usxs/mote/internal/theme"
	"github.com/usxs/mote/internal/version"
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{3,32}$`)

type setupSitePreview struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Logo        string `json:"logo"`
	SiteURL     string `json:"site_url,omitempty"`
	Language    string `json:"language"`
}

type setupDatabaseStatus struct {
	Driver     string `json:"driver"`
	Configured bool   `json:"configured"`
	Connected  bool   `json:"connected"`
	Summary    any    `json:"summary"`
}

type setupThemeStatus struct {
	Available          bool   `json:"available"`
	Active             string `json:"active"`
	OfficialID         string `json:"official_id"`
	OfficialRepository string `json:"official_repository"`
	UploadLimitMB      int    `json:"upload_limit_mb"`
}

type setupStatus struct {
	Initialized        bool                `json:"initialized"`
	Stage              string              `json:"stage"`
	Version            string              `json:"version"`
	Repo               string              `json:"repo"`
	Site               setupSitePreview    `json:"site"`
	Database           setupDatabaseStatus `json:"database"`
	AdminExists        bool                `json:"admin_exists"`
	Theme              setupThemeStatus    `json:"theme"`
	LoggedIn           bool                `json:"logged_in"`
	SetupTokenRequired bool                `json:"setup_token_required"`
	SuggestedSite      string              `json:"suggested_site"`
	Language           string              `json:"language"`
	DetectedLanguage   string              `json:"detected_language"`
	Steps              []map[string]any    `json:"steps"`
}

func (s *Server) computeSetupStage(ctx context.Context) (string, error) {
	cfg := s.configSnapshot()
	if cfg.Initialized {
		return config.StageDone, nil
	}
	if cfg.PendingSite == nil || strings.TrimSpace(cfg.PendingSite.Name) == "" {
		return config.StageSite, nil
	}
	st := s.db()
	if st == nil {
		return config.StageDatabase, nil
	}
	n, err := st.CountAdmins(ctx)
	if err != nil {
		return "", err
	}
	if n == 0 {
		return config.StageAdmin, nil
	}
	// The administrator exists but initialization is not marked complete
	// until the final theme step (install, upload or explicit skip).
	return config.StageTheme, nil
}

func (s *Server) buildSetupStatus(ctx context.Context, r *http.Request) (setupStatus, error) {
	cfg := s.configSnapshot()
	stage, err := s.computeSetupStage(ctx)
	if err != nil {
		return setupStatus{}, err
	}
	detected := i18n.DetectForSetup(r.Header.Get("Accept-Language"))
	language := detected
	if cfg.PendingSite != nil && cfg.PendingSite.Language != "" {
		language = i18n.Normalize(cfg.PendingSite.Language)
	}
	status := setupStatus{
		Initialized:        cfg.Initialized || stage == config.StageDone,
		Stage:              stage,
		Version:            version.Version,
		Repo:               "https://github.com/usxs/mote",
		SetupTokenRequired: s.setupTok != "",
		SuggestedSite:      requestBaseURL(r),
		Language:           language,
		DetectedLanguage:   detected,
		Theme: setupThemeStatus{
			OfficialID:         themes.OfficialThemeID,
			OfficialRepository: themes.OfficialThemeRepository,
			UploadLimitMB:      themes.MaxThemeUpload >> 20,
		},
	}
	if cfg.PendingSite != nil {
		status.Site = setupSitePreview{
			Name:        cfg.PendingSite.Name,
			Description: cfg.PendingSite.Description,
			Logo:        cfg.PendingSite.Logo,
			SiteURL:     cfg.PendingSite.SiteURL,
			Language:    language,
		}
	} else {
		status.Site.Language = language
	}
	if sc, err := s.siteSettings(); err == nil {
		if status.Site.Name == "" {
			status.Site.Name = sc.Title
		}
		if status.Site.Description == "" {
			status.Site.Description = sc.Description
		}
		if status.Site.SiteURL == "" {
			status.Site.SiteURL = sc.SiteURL
		}
	}
	if st := s.db(); st != nil {
		status.Database = setupDatabaseStatus{
			Driver:     cfg.Database.Driver,
			Configured: true,
			Connected:  st.Ping(ctx) == nil,
			Summary:    cfg.DBSummary(),
		}
		if n, err := st.CountAdmins(ctx); err == nil && n > 0 {
			status.AdminExists = true
		}
	} else {
		status.Database = setupDatabaseStatus{Driver: cfg.Database.Driver, Summary: cfg.DBSummary()}
	}
	if info, _ := s.authenticate(r); info != nil {
		status.LoggedIn = true
	}
	if s.themes != nil {
		if active := s.activeThemeID(); active != "" {
			status.Theme.Available = true
			status.Theme.Active = active
		}
	}
	status.Steps = []map[string]any{
		{"key": "site", "title": "网站信息", "done": stage != config.StageSite},
		{"key": "database", "title": "数据库", "done": status.Database.Connected},
		{"key": "admin", "title": "管理员", "done": status.AdminExists},
		{"key": "theme", "title": "主题", "done": status.Theme.Available},
	}
	return status, nil
}

func (s *Server) handleSetupStatus(w http.ResponseWriter, r *http.Request) {
	status, err := s.buildSetupStatus(r.Context(), r)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, status, nil)
}

func (s *Server) requireSetupToken(w http.ResponseWriter, r *http.Request) bool {
	if s.setupTok == "" {
		return true
	}
	// The setup token is accepted only from the request header. Query-string
	// tokens leak into browser history, proxy logs and Referer headers.
	provided := strings.TrimSpace(r.Header.Get("X-Setup-Token"))
	if subtle.ConstantTimeCompare([]byte(provided), []byte(s.setupTok)) == 1 {
		return true
	}
	writeFail(w, http.StatusUnauthorized, "setup_token_required", "需要安装令牌：请在请求头 X-Setup-Token 中提供")
	return false
}

func (s *Server) setupWritable(w http.ResponseWriter, r *http.Request) bool {
	if !s.requireSetupToken(w, r) {
		return false
	}
	if !s.setupLimiter.allow("setup:" + clientIP(r)) {
		writeFail(w, http.StatusTooManyRequests, "rate_limited", "操作过于频繁，请稍后再试")
		return false
	}
	if s.configSnapshot().Initialized {
		writeFail(w, http.StatusConflict, "already_initialized", "站点已完成初始化")
		return false
	}
	return true
}

// ---------------- Step 1: site ----------------

type setupSiteRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Logo        string `json:"logo"`
	SiteURL     string `json:"site_url"`
	Language    string `json:"language"`
}

func (s *Server) handleSetupSite(w http.ResponseWriter, r *http.Request) {
	if !s.setupWritable(w, r) {
		return
	}
	var req setupSiteRequest
	if !decodeJSON(w, r, &req, 64<<10) {
		return
	}
	sc := defaultSiteConfig()
	sc.Language = i18n.Normalize(req.Language)
	if strings.TrimSpace(req.Language) == "" {
		sc.Language = i18n.DetectForSetup(r.Header.Get("Accept-Language"))
	}
	sc.Title = strings.TrimSpace(req.Name)
	sc.Description = strings.TrimSpace(req.Description)
	if sc.Description == "" && sc.Language == "en" {
		sc.Description = "A lightweight, open, AI-friendly blog and navigation system"
	}
	sc.Logo = strings.TrimSpace(req.Logo)
	// The site is served from one origin. Remember the origin the administrator
	// used during setup; this keeps canonical URLs and RSS links correct without
	// asking for a second frontend/backend domain.
	sc.SiteURL = strings.TrimSpace(req.SiteURL)
	if sc.SiteURL == "" {
		sc.SiteURL = requestBaseURL(r)
	}
	sc = sc.normalized()
	if err := sc.Validate(); err != nil {
		s.badRequest(w, err.Error())
		return
	}
	s.setupMu.Lock()
	defer s.setupMu.Unlock()
	if st := s.db(); st != nil {
		if err := st.SetSettings(r.Context(), siteSettingsMap(sc)); err != nil {
			writeStoreError(w, err)
			return
		}
	}
	if err := s.updateConfig(func(cfg *config.Config) {
		cfg.PendingSite = &config.SiteSetup{
			Name:        sc.Title,
			Description: sc.Description,
			Logo:        sc.Logo,
			SiteURL:     sc.SiteURL,
			Language:    sc.Language,
		}
		cfg.SetupStage = config.StageDatabase
	}); err != nil {
		writeFail(w, http.StatusInternalServerError, "save_config_failed", "保存配置失败: "+err.Error())
		return
	}
	status, err := s.buildSetupStatus(r.Context(), r)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, status, nil)
}

// ---------------- Step 2: database ----------------

type setupDatabaseRequest struct {
	Driver   string `json:"driver"`
	DSN      string `json:"dsn"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Database string `json:"database"`
	Username string `json:"username"`
	Password string `json:"password"`
}

func (req setupDatabaseRequest) normalize() (config.Database, error) {
	driver := strings.ToLower(strings.TrimSpace(req.Driver))
	if driver == "" {
		driver = "sqlite"
	}
	switch driver {
	case "sqlite":
		return config.Database{Driver: "sqlite"}, nil
	case "mysql":
		dsn := strings.TrimSpace(req.DSN)
		if dsn == "" {
			host := strings.TrimSpace(req.Host)
			if host == "" {
				host = "127.0.0.1"
			}
			port := req.Port
			if port == 0 {
				port = 3306
			}
			dbName := strings.TrimSpace(req.Database)
			if dbName == "" {
				return config.Database{}, fmt.Errorf("请填写 MySQL 数据库名")
			}
			mc := mysqldriver.NewConfig()
			mc.User = req.Username
			mc.Passwd = req.Password
			mc.Net = "tcp"
			mc.Addr = net.JoinHostPort(host, strconv.Itoa(port))
			mc.DBName = dbName
			mc.ParseTime = false
			mc.Timeout = 8 * time.Second
			mc.ReadTimeout = 15 * time.Second
			mc.WriteTimeout = 15 * time.Second
			mc.Params = map[string]string{"charset": "utf8mb4", "collation": "utf8mb4_unicode_ci"}
			dsn = mc.FormatDSN()
		}
		return config.Database{Driver: "mysql", DSN: dsn}, nil
	default:
		return config.Database{}, fmt.Errorf("不支持的数据库类型: %s", req.Driver)
	}
}

// testDatabase opens a throwaway connection. SQLite uses a temporary file so a
// failed probe does not leave a half-configured database behind.
func (s *Server) testDatabase(ctx context.Context, db config.Database) (*store.Store, func(), error) {
	cleanup := func() {}
	testDB := db
	if db.Driver == "sqlite" {
		p := filepath.Join(s.configSnapshot().DataDir, ".setup-test-"+randomHex(6)+".db")
		testDB.DSN = "file:" + p
		cleanup = func() {
			_ = os.Remove(p)
			_ = os.Remove(p + "-wal")
			_ = os.Remove(p + "-shm")
		}
	}
	st, err := openStore(testDB, s.configSnapshot().DataDir)
	if err != nil {
		cleanup()
		return nil, func() {}, err
	}
	if err := st.Ping(ctx); err != nil {
		_ = st.Close()
		cleanup()
		return nil, func() {}, err
	}
	if db.Driver == "sqlite" {
		// The real database is created during the next step, not by the probe.
		return st, func() { _ = st.Close(); cleanup() }, nil
	}
	return st, func() {}, nil
}

func (s *Server) handleSetupDatabaseTest(w http.ResponseWriter, r *http.Request) {
	if !s.setupWritable(w, r) {
		return
	}
	var req setupDatabaseRequest
	if !decodeJSON(w, r, &req, 64<<10) {
		return
	}
	db, err := req.normalize()
	if err != nil {
		s.badRequest(w, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	st, cleanup, err := s.testDatabase(ctx, db)
	defer cleanup()
	if err != nil {
		writeFail(w, http.StatusBadRequest, "database_connect_failed", "连接失败: "+err.Error())
		return
	}
	_ = st.Close()
	cfg := s.configSnapshot()
	cfg.Database = db
	writeOK(w, map[string]any{
		"driver":  db.Driver,
		"message": "连接成功，数据库结构已就绪",
		"summary": cfg.DBSummary(),
	}, nil)
}

func (s *Server) handleSetupDatabase(w http.ResponseWriter, r *http.Request) {
	if !s.setupWritable(w, r) {
		return
	}
	var req setupDatabaseRequest
	if !decodeJSON(w, r, &req, 64<<10) {
		return
	}
	db, err := req.normalize()
	if err != nil {
		s.badRequest(w, err.Error())
		return
	}
	s.setupMu.Lock()
	defer s.setupMu.Unlock()

	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	st, err := openStore(db, s.configSnapshot().DataDir)
	if err != nil {
		writeFail(w, http.StatusBadRequest, "database_connect_failed", "连接失败: "+err.Error())
		return
	}
	cfg := s.configSnapshot()
	if cfg.PendingSite == nil || strings.TrimSpace(cfg.PendingSite.Name) == "" {
		_ = st.Close()
		writeFail(w, http.StatusConflict, "site_missing", "请先完成网站信息设置")
		return
	}
	sc := siteSetupToSiteConfig(*cfg.PendingSite)
	if err := st.SetSettings(ctx, siteSettingsMap(sc)); err != nil {
		_ = st.Close()
		writeStoreError(w, err)
		return
	}
	if err := st.SeedNavDefaults(ctx); err != nil {
		_ = st.Close()
		writeStoreError(w, err)
		return
	}
	if err := s.updateConfig(func(cfg *config.Config) {
		cfg.Database = db
		cfg.SetupStage = config.StageAdmin
	}); err != nil {
		_ = st.Close()
		writeFail(w, http.StatusInternalServerError, "save_config_failed", "保存配置失败: "+err.Error())
		return
	}
	s.setStore(st)
	status, err := s.buildSetupStatus(r.Context(), r)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, status, nil)
}

// ---------------- Step 3: admin ----------------

type setupAdminRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	// DeferCompletion lets the wizard create the administrator and continue to
	// the theme step before initialization is finalized. Callers that omit it
	// keep the original behavior of finalizing immediately.
	DeferCompletion bool `json:"defer_completion"`
}

func (s *Server) handleSetupAdmin(w http.ResponseWriter, r *http.Request) {
	if !s.setupWritable(w, r) {
		return
	}
	var req setupAdminRequest
	if !decodeJSON(w, r, &req, 32<<10) {
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if !usernamePattern.MatchString(req.Username) {
		s.badRequest(w, "用户名需为 3-32 位字母、数字或 _ . -")
		return
	}
	if len([]rune(req.Password)) < 8 || len([]byte(req.Password)) > 72 {
		s.badRequest(w, "密码至少 8 个字符，且不能超过 72 字节（一个中文字符约占 3 字节）")
		return
	}
	s.setupMu.Lock()
	defer s.setupMu.Unlock()
	st := s.db()
	if st == nil {
		writeFail(w, http.StatusConflict, "database_missing", "请先完成数据库设置")
		return
	}
	count, err := st.CountAdmins(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	var admin *store.Admin
	if count > 0 {
		// A previous attempt may have created the administrator right before
		// saving config.json failed. Let the same credentials finish setup
		// instead of trapping the operator behind admin_exists forever.
		existing, lookupErr := st.AdminByUsername(r.Context(), req.Username)
		if lookupErr != nil {
			if errors.Is(lookupErr, store.ErrNotFound) {
				writeFail(w, http.StatusConflict, "admin_exists", "管理员已存在")
				return
			}
			writeStoreError(w, lookupErr)
			return
		}
		if bcrypt.CompareHashAndPassword([]byte(existing.PasswordHash), []byte(req.Password)) != nil {
			writeFail(w, http.StatusConflict, "admin_exists", "管理员已存在")
			return
		}
		admin = existing
	} else {
		hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), 12)
		if err != nil {
			writeFail(w, http.StatusInternalServerError, "hash_failed", "生成密码哈希失败")
			return
		}
		admin, err = st.CreateAdmin(r.Context(), req.Username, string(hash))
		if err != nil {
			writeStoreError(w, err)
			return
		}
	}
	if err := s.updateConfig(func(cfg *config.Config) {
		if req.DeferCompletion {
			cfg.SetupStage = config.StageTheme
			return
		}
		cfg.MarkInitialized()
	}); err != nil {
		writeFail(w, http.StatusInternalServerError, "save_config_failed", "保存配置失败，请重试: "+err.Error())
		return
	}

	// Log the new administrator in immediately so the wizard can hand over to
	// the admin console without a second login round-trip.
	now := time.Now()
	token := "mote_" + randomHex(32)
	expires := now.Add(7 * 24 * time.Hour)
	sess := &store.Session{
		TokenHash:  hashToken(token),
		AdminID:    admin.ID,
		Name:       "初始化向导",
		IP:         clientIP(r),
		UserAgent:  strings.TrimSpace(r.UserAgent()),
		CreatedAt:  now.Unix(),
		LastSeenAt: now.Unix(),
		ExpiresAt:  expires.Unix(),
	}
	if err := st.CreateSession(r.Context(), sess); err == nil {
		s.setSessionCookie(w, r, token, expires)
	}
	status, err := s.buildSetupStatus(r.Context(), r)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	redirect := s.adminPathNow() + "/"
	if req.DeferCompletion {
		redirect = "/"
	}
	writeCreated(w, map[string]any{
		"admin":    map[string]any{"id": admin.ID, "username": admin.Username},
		"status":   status,
		"redirect": redirect,
	})
}

// ---------------- Step 4: theme ----------------

// requireSetupThemeStage limits setup theme writes to the window after site,
// database and administrator setup succeeded and before final completion.
func (s *Server) requireSetupThemeStage(w http.ResponseWriter, r *http.Request) bool {
	stage, err := s.computeSetupStage(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return false
	}
	if stage != config.StageTheme {
		writeFail(w, http.StatusConflict, "setup_stage_invalid", "请先完成网站信息、数据库和管理员设置")
		return false
	}
	return true
}

// requireSetupAdminAuth protects the post-admin setup window. Once the first
// administrator exists, theme mutations and completion must be performed by
// that administrator rather than by any anonymous visitor racing the wizard.
func (s *Server) requireSetupAdminAuth(w http.ResponseWriter, r *http.Request) bool {
	info, err := s.authenticate(r)
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "auth_failed", "认证服务暂时不可用")
		return false
	}
	if info == nil {
		writeFail(w, http.StatusUnauthorized, "unauthorized", "请先登录管理员账号")
		return false
	}
	if info.Kind == authAPIKey && info.Scope != "write" {
		writeFail(w, http.StatusForbidden, "read_only_key", "该 API Key 只有只读权限")
		return false
	}
	if info.Kind == authCookie && !s.csrfOK(r) {
		writeFail(w, http.StatusForbidden, "csrf", "跨站请求已被拒绝")
		return false
	}
	return true
}

func (s *Server) setupThemeResult(w http.ResponseWriter, r *http.Request, t theme.Theme, replaced, activated bool, status int) {
	statusPayload, err := s.buildSetupStatus(r.Context(), r)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	payload := map[string]any{
		"theme":     t,
		"replaced":  replaced,
		"activated": activated,
		"active":    statusPayload.Theme.Active,
		"status":    statusPayload,
	}
	if status == http.StatusCreated {
		writeCreated(w, payload)
		return
	}
	writeOK(w, payload, nil)
}

// handleSetupThemeOfficial installs and activates the official theme from its
// fixed GitHub release source. It never accepts a URL or repository argument.
func (s *Server) handleSetupThemeOfficial(w http.ResponseWriter, r *http.Request) {
	if !s.setupWritable(w, r) {
		return
	}
	if !s.requireSetupThemeStage(w, r) || !s.requireSetupAdminAuth(w, r) {
		return
	}
	result, installErr := s.themeService().InstallOfficialTheme(r.Context())
	if installErr != nil {
		writeFail(w, installErr.Status, installErr.Code, installErr.Message)
		return
	}
	statusPayload, err := s.buildSetupStatus(r.Context(), r)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{
		"theme":           result.Theme,
		"replaced":        result.Replaced,
		"activated":       result.Activated,
		"active":          result.Active,
		"release_version": result.ReleaseVersion,
		"status":          statusPayload,
	}, nil)
}

// handleSetupThemeUpload installs a locally uploaded theme zip and activates
// it when no usable theme is active. Offline installations use this path.
func (s *Server) handleSetupThemeUpload(w http.ResponseWriter, r *http.Request) {
	if !s.setupWritable(w, r) {
		return
	}
	if !s.requireSetupThemeStage(w, r) || !s.requireSetupAdminAuth(w, r) {
		return
	}
	hadActive := false
	if s.themes != nil {
		hadActive = s.activeThemeID() != ""
	}
	r.Body = http.MaxBytesReader(w, r.Body, themes.MaxThemeUpload+(1<<20))
	if err := r.ParseMultipartForm(themes.MaxThemeUpload + (1 << 20)); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) || strings.Contains(err.Error(), "request body too large") {
			writeFail(w, http.StatusRequestEntityTooLarge, "theme_too_large", "主题包不能超过 30MB")
			return
		}
		writeFail(w, http.StatusBadRequest, "invalid_request", "无法读取上传内容")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeFail(w, http.StatusBadRequest, "invalid_request", "请选择主题 zip 文件")
		return
	}
	defer file.Close()
	if !strings.HasSuffix(strings.ToLower(header.Filename), ".zip") {
		writeFail(w, http.StatusBadRequest, "theme_invalid", "仅支持 .zip 主题包")
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, themes.MaxThemeUpload+1))
	if err != nil {
		writeFail(w, http.StatusBadRequest, "invalid_request", "读取上传内容失败")
		return
	}
	if len(data) > themes.MaxThemeUpload {
		writeFail(w, http.StatusRequestEntityTooLarge, "theme_too_large", "主题包不能超过 30MB")
		return
	}
	mgr := s.themes
	if mgr == nil {
		writeFail(w, http.StatusServiceUnavailable, "theme_unavailable", "主题目录尚未就绪")
		return
	}
	t, replaced, err := mgr.InstallZipUpdate(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		switch {
		case errors.Is(err, theme.ErrInvalidTheme):
			writeFail(w, http.StatusBadRequest, "theme_invalid", err.Error())
		case errors.Is(err, theme.ErrExists):
			writeFail(w, http.StatusConflict, "theme_exists", "主题包与现有文件冲突")
		default:
			writeStoreError(w, err)
		}
		return
	}
	activated := false
	if !hadActive {
		if err := s.themeService().ActivateTheme(r.Context(), t.ID); err != nil {
			writeFail(w, http.StatusInternalServerError, "theme_activate_failed", "主题已安装，但启用失败，请稍后重试")
			return
		}
		activated = true
	}
	status := http.StatusOK
	if !replaced {
		status = http.StatusCreated
	}
	s.setupThemeResult(w, r, t, replaced, activated, status)
}

type setupCompleteRequest struct {
	SkipTheme bool `json:"skip_theme"`
}

// handleSetupComplete finalizes initialization. Without an installed theme the
// caller must explicitly skip it; the response then points at the admin themes
// page instead of the public site.
func (s *Server) handleSetupComplete(w http.ResponseWriter, r *http.Request) {
	if !s.setupWritable(w, r) {
		return
	}
	var req setupCompleteRequest
	if r.ContentLength != 0 {
		if !decodeJSON(w, r, &req, 4<<10) {
			return
		}
	}
	s.setupMu.Lock()
	defer s.setupMu.Unlock()
	stage, err := s.computeSetupStage(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if stage != config.StageTheme {
		writeFail(w, http.StatusConflict, "setup_incomplete", "请先完成网站信息、数据库和管理员设置")
		return
	}
	if !s.requireSetupAdminAuth(w, r) {
		return
	}
	available := false
	if s.themes != nil {
		available = s.activeThemeID() != ""
	}
	skipped := false
	if !available && !req.SkipTheme {
		writeFail(w, http.StatusConflict, "theme_required", "请先安装官方主题或上传主题包，或选择暂时跳过")
		return
	}
	if !available && req.SkipTheme {
		skipped = true
	}
	if err := s.updateConfig(func(cfg *config.Config) { cfg.MarkInitialized() }); err != nil {
		writeFail(w, http.StatusInternalServerError, "save_config_failed", "保存配置失败，请重试: "+err.Error())
		return
	}
	redirect := "/"
	if skipped {
		redirect = s.adminPathNow() + "/#/themes"
	}
	statusPayload, err := s.buildSetupStatus(r.Context(), r)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{
		"initialized":   true,
		"theme_skipped": skipped,
		"redirect":      redirect,
		"status":        statusPayload,
	}, nil)
}

package server

import (
	"context"
	"crypto/subtle"
	"fmt"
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
	"github.com/usxs/mote/internal/store"
	"github.com/usxs/mote/internal/version"
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{3,32}$`)

type setupSitePreview struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Logo        string `json:"logo"`
	FrontendURL string `json:"frontend_url"`
	BackendURL  string `json:"backend_url"`
}

type setupDatabaseStatus struct {
	Driver     string `json:"driver"`
	Configured bool   `json:"configured"`
	Connected  bool   `json:"connected"`
	Summary    any    `json:"summary"`
}

type setupStatus struct {
	Initialized        bool                `json:"initialized"`
	Stage              string              `json:"stage"`
	Version            string              `json:"version"`
	Repo               string              `json:"repo"`
	Site               setupSitePreview    `json:"site"`
	Database           setupDatabaseStatus `json:"database"`
	AdminExists        bool                `json:"admin_exists"`
	FrontendReady      bool                `json:"frontend_ready"`
	LoggedIn           bool                `json:"logged_in"`
	SetupTokenRequired bool                `json:"setup_token_required"`
	SuggestedBackend   string              `json:"suggested_backend"`
	SuggestedFrontend  string              `json:"suggested_frontend"`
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
	return config.StageFrontend, nil
}

func (s *Server) buildSetupStatus(ctx context.Context, r *http.Request) (setupStatus, error) {
	cfg := s.configSnapshot()
	stage, err := s.computeSetupStage(ctx)
	if err != nil {
		return setupStatus{}, err
	}
	status := setupStatus{
		Initialized:        cfg.Initialized || stage == config.StageDone,
		Stage:              stage,
		Version:            version.Version,
		Repo:               "https://github.com/usxs/mote",
		SetupTokenRequired: s.setupTok != "",
		SuggestedBackend:   requestBaseURL(r),
	}
	if cfg.PendingSite != nil {
		status.Site = setupSitePreview{
			Name:        cfg.PendingSite.Name,
			Description: cfg.PendingSite.Description,
			Logo:        cfg.PendingSite.Logo,
			FrontendURL: cfg.PendingSite.FrontendURL,
			BackendURL:  cfg.PendingSite.BackendURL,
		}
	}
	if sc, err := s.siteSettings(); err == nil {
		if status.Site.Name == "" {
			status.Site.Name = sc.Title
		}
		if status.Site.Description == "" {
			status.Site.Description = sc.Description
		}
		if status.Site.FrontendURL == "" {
			status.Site.FrontendURL = sc.FrontendURL
		}
		if status.Site.BackendURL == "" {
			status.Site.BackendURL = sc.BackendURL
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
			status.FrontendReady = true
		}
	} else {
		status.Database = setupDatabaseStatus{Driver: cfg.Database.Driver, Summary: cfg.DBSummary()}
	}
	if info, _ := s.authenticate(r); info != nil {
		status.LoggedIn = true
	}
	status.Steps = []map[string]any{
		{"key": "site", "title": "网站信息", "done": stage != config.StageSite},
		{"key": "database", "title": "数据库", "done": status.Database.Connected},
		{"key": "admin", "title": "管理员", "done": status.AdminExists},
		{"key": "frontend", "title": "前端部署", "done": cfg.Initialized},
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
	provided := strings.TrimSpace(r.Header.Get("X-Setup-Token"))
	if provided == "" {
		provided = strings.TrimSpace(r.URL.Query().Get("token"))
	}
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
	FrontendURL string `json:"frontend_url"`
	BackendURL  string `json:"backend_url"`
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
	sc.Title = strings.TrimSpace(req.Name)
	sc.Description = strings.TrimSpace(req.Description)
	sc.Logo = strings.TrimSpace(req.Logo)
	sc.FrontendURL = strings.TrimSpace(req.FrontendURL)
	sc.BackendURL = strings.TrimSpace(req.BackendURL)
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
			FrontendURL: sc.FrontendURL,
			BackendURL:  sc.BackendURL,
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
	st, err := store.Open(testDB, s.configSnapshot().DataDir)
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
	st, err := store.Open(db, s.configSnapshot().DataDir)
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
	if len([]rune(req.Password)) < 8 || len(req.Password) > 128 {
		s.badRequest(w, "密码长度需在 8 到 128 个字符之间")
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
	if count > 0 {
		writeFail(w, http.StatusConflict, "admin_exists", "管理员已存在")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), 12)
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "hash_failed", "生成密码哈希失败")
		return
	}
	admin, err := st.CreateAdmin(r.Context(), req.Username, string(hash))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if err := s.updateConfig(func(cfg *config.Config) { cfg.SetupStage = config.StageFrontend }); err != nil {
		writeFail(w, http.StatusInternalServerError, "save_config_failed", "保存配置失败: "+err.Error())
		return
	}

	// Log the new administrator in immediately so the final wizard page can be
	// reloaded without a second login round-trip.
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
	writeCreated(w, map[string]any{
		"admin":  map[string]any{"id": admin.ID, "username": admin.Username},
		"status": status,
	})
}

// ---------------- Step 4: frontend bundle + finish ----------------

func (s *Server) handleSetupFrontendZip(w http.ResponseWriter, r *http.Request) {
	if !s.setupWritable(w, r) {
		return
	}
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
	if count == 0 {
		writeFail(w, http.StatusConflict, "admin_missing", "请先创建管理员账号")
		return
	}
	s.writeFrontendZip(w, r)
}

func (s *Server) handleSetupFinish(w http.ResponseWriter, r *http.Request) {
	if !s.setupWritable(w, r) {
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
	if count == 0 {
		writeFail(w, http.StatusConflict, "admin_missing", "请先创建管理员账号")
		return
	}
	cfg := s.configSnapshot()
	if cfg.PendingSite != nil {
		sc := siteSetupToSiteConfig(*cfg.PendingSite)
		if err := st.SetSettings(r.Context(), siteSettingsMap(sc)); err != nil {
			writeStoreError(w, err)
			return
		}
	}
	if err := st.SeedNavDefaults(r.Context()); err != nil {
		writeStoreError(w, err)
		return
	}
	if err := s.updateConfig(func(cfg *config.Config) { cfg.MarkInitialized() }); err != nil {
		writeFail(w, http.StatusInternalServerError, "save_config_failed", "保存配置失败: "+err.Error())
		return
	}
	status, _ := s.buildSetupStatus(r.Context(), r)
	writeOK(w, map[string]any{
		"initialized": true,
		"stage":       config.StageDone,
		"status":      status,
		"redirect":    s.adminPath + "/",
	}, nil)
}

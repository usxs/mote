package server

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/usxs/mote/internal/config"
	"github.com/usxs/mote/internal/store"
	"github.com/usxs/mote/internal/version"
)

// SiteConfig is the public personality of the instance.
type SiteConfig struct {
	Title              string `json:"title"`
	Description        string `json:"description"`
	Logo               string `json:"logo"`
	FrontendURL        string `json:"frontend_url"`
	BackendURL         string `json:"backend_url"`
	Footer             string `json:"footer"`
	ICP                string `json:"icp"`
	Analytics          string `json:"analytics"`
	CORSOrigins        string `json:"cors_origins,omitempty"`
	CommentsEnabled    bool   `json:"comments_enabled"`
	CommentsModeration bool   `json:"comments_moderation"`
	PostsPerPage       int    `json:"posts_per_page"`
	Timezone           string `json:"timezone"`
}

func defaultSiteConfig() SiteConfig {
	return SiteConfig{
		Title:              "Mote",
		Description:        "一个轻量、开放、AI 友好的博客与导航系统",
		CommentsEnabled:    true,
		CommentsModeration: true,
		PostsPerPage:       10,
		Timezone:           "Asia/Shanghai",
	}
}

func (s *Server) siteSettings() (SiteConfig, error) {
	sc := defaultSiteConfig()
	cfg := s.configSnapshot()
	// During the wizard the pending setup values are the only source; once the
	// instance is initialized the database settings are authoritative so that
	// later edits in the admin console are not shadowed by stale wizard data.
	if !cfg.Initialized && cfg.PendingSite != nil {
		if cfg.PendingSite.Name != "" {
			sc.Title = cfg.PendingSite.Name
		}
		if cfg.PendingSite.Description != "" {
			sc.Description = cfg.PendingSite.Description
		}
		sc.Logo = cfg.PendingSite.Logo
		sc.FrontendURL = cfg.PendingSite.FrontendURL
		sc.BackendURL = cfg.PendingSite.BackendURL
	}
	st := s.db()
	if st == nil {
		return sc, nil
	}
	sc.Title = st.Setting("site.title", sc.Title)
	sc.Description = st.Setting("site.description", sc.Description)
	sc.Logo = st.Setting("site.logo", sc.Logo)
	sc.FrontendURL = st.Setting("site.frontend_url", sc.FrontendURL)
	sc.BackendURL = st.Setting("site.backend_url", sc.BackendURL)
	sc.Footer = st.Setting("site.footer", sc.Footer)
	sc.ICP = st.Setting("site.icp", sc.ICP)
	sc.Analytics = st.Setting("site.analytics", sc.Analytics)
	sc.CORSOrigins = st.Setting("site.cors_origins", sc.CORSOrigins)
	sc.CommentsEnabled = boolSetting(st, "site.comments_enabled", sc.CommentsEnabled)
	sc.CommentsModeration = boolSetting(st, "site.comments_moderation", sc.CommentsModeration)
	if n, err := strconv.Atoi(st.Setting("site.posts_per_page", "")); err == nil && n > 0 {
		sc.PostsPerPage = n
	}
	sc.Timezone = st.Setting("site.timezone", sc.Timezone)
	return sc.normalized(), nil
}

func (sc SiteConfig) normalized() SiteConfig {
	sc.Title = strings.TrimSpace(sc.Title)
	sc.Description = strings.TrimSpace(sc.Description)
	sc.Logo = strings.TrimSpace(sc.Logo)
	sc.Footer = strings.TrimSpace(sc.Footer)
	sc.ICP = strings.TrimSpace(sc.ICP)
	sc.Analytics = strings.TrimSpace(sc.Analytics)
	sc.CORSOrigins = strings.TrimSpace(sc.CORSOrigins)
	sc.FrontendURL = strings.TrimRight(strings.TrimSpace(sc.FrontendURL), "/")
	sc.BackendURL = strings.TrimRight(strings.TrimSpace(sc.BackendURL), "/")
	sc.Timezone = strings.TrimSpace(sc.Timezone)
	if sc.Timezone == "" {
		sc.Timezone = "Asia/Shanghai"
	}
	if sc.PostsPerPage < 1 {
		sc.PostsPerPage = 10
	}
	if sc.PostsPerPage > 50 {
		sc.PostsPerPage = 50
	}
	if sc.Title == "" {
		sc.Title = "Mote"
	}
	return sc
}

func (sc SiteConfig) Validate() error {
	if len([]rune(sc.Title)) == 0 {
		return fmt.Errorf("网站名不能为空")
	}
	if len([]rune(sc.Title)) > 80 {
		return fmt.Errorf("网站名不能超过 80 个字符")
	}
	if len([]rune(sc.Description)) > 500 {
		return fmt.Errorf("网站简介不能超过 500 个字符")
	}
	for name, raw := range map[string]string{
		"前端域名": sc.FrontendURL,
		"后端域名": sc.BackendURL,
		"Logo": sc.Logo,
	} {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if name == "Logo" {
			if !validHTTPURL(raw) {
				return fmt.Errorf("Logo 必须是 http(s) URL 或站内路径")
			}
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return fmt.Errorf("%s 必须是完整的 http(s) 地址", name)
		}
	}
	if sc.Timezone != "" {
		if _, err := time.LoadLocation(sc.Timezone); err != nil {
			return fmt.Errorf("时区无效: %s", sc.Timezone)
		}
	}
	if sc.PostsPerPage < 1 || sc.PostsPerPage > 50 {
		return fmt.Errorf("每页文章数必须在 1 到 50 之间")
	}
	for _, raw := range strings.Split(sc.CORSOrigins, ",") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if normalizeOrigin(raw) == "" {
			return fmt.Errorf("跨域来源无效: %s", raw)
		}
	}
	return nil
}

func siteSettingsMap(sc SiteConfig) map[string]string {
	sc = sc.normalized()
	return map[string]string{
		"site.title":               sc.Title,
		"site.description":         sc.Description,
		"site.logo":                sc.Logo,
		"site.frontend_url":        sc.FrontendURL,
		"site.backend_url":         sc.BackendURL,
		"site.footer":              sc.Footer,
		"site.icp":                 sc.ICP,
		"site.analytics":           sc.Analytics,
		"site.cors_origins":        sc.CORSOrigins,
		"site.comments_enabled":    boolString(sc.CommentsEnabled),
		"site.comments_moderation": boolString(sc.CommentsModeration),
		"site.posts_per_page":      strconv.Itoa(sc.PostsPerPage),
		"site.timezone":            sc.Timezone,
	}
}

func (s *Server) saveSiteSettings(ctx context.Context, sc SiteConfig) error {
	sc = sc.normalized()
	if err := sc.Validate(); err != nil {
		return err
	}
	st := s.db()
	if st == nil {
		return fmt.Errorf("数据库尚未初始化")
	}
	if err := st.SetSettings(ctx, siteSettingsMap(sc)); err != nil {
		return err
	}
	// Keep the bootstrap record in sync so the setup status view and generated
	// frontend bundles never point at an old domain.
	pending := config.SiteSetup{
		Name:        sc.Title,
		Description: sc.Description,
		Logo:        sc.Logo,
		FrontendURL: sc.FrontendURL,
		BackendURL:  sc.BackendURL,
	}
	_ = s.updateConfig(func(cfg *config.Config) { cfg.PendingSite = &pending })
	return nil
}

func siteSetupToSiteConfig(site config.SiteSetup) SiteConfig {
	sc := defaultSiteConfig()
	sc.Title = site.Name
	if site.Description != "" {
		sc.Description = site.Description
	}
	sc.Logo = site.Logo
	sc.FrontendURL = site.FrontendURL
	sc.BackendURL = site.BackendURL
	return sc.normalized()
}

func boolString(v bool) string {
	if v {
		return "1"
	}
	return "0"
}

func boolSetting(st *store.Store, key string, fallback bool) bool {
	raw := strings.TrimSpace(st.Setting(key, ""))
	if raw == "" {
		return fallback
	}
	return raw == "1" || strings.EqualFold(raw, "true") || strings.EqualFold(raw, "yes")
}

// settingsPayload is returned by both the admin settings screen and, partly,
// by the public site endpoint.
type settingsPayload struct {
	Site   SiteConfig `json:"site"`
	System systemInfo `json:"system"`
}

type systemInfo struct {
	Version         string `json:"version"`
	Commit          string `json:"commit"`
	BuildDate       string `json:"build_date"`
	GoVersion       string `json:"go_version"`
	Database        string `json:"database"`
	DatabaseSummary any    `json:"database_summary"`
	DataDir         string `json:"data_dir"`
	FrontendBuiltin bool   `json:"frontend_builtin"`
	Repo            string `json:"repo"`
	UpdateEnabled   bool   `json:"update_enabled"`
	ServerTime      int64  `json:"server_time"`
	Timezone        string `json:"timezone"`
}

func (s *Server) systemInfo() systemInfo {
	cfg := s.configSnapshot()
	info := systemInfo{
		Version:         version.Version,
		Commit:          version.Commit,
		BuildDate:       version.BuildDate,
		GoVersion:       runtime.Version(),
		Database:        cfg.Database.Driver,
		DatabaseSummary: cfg.DBSummary(),
		DataDir:         cfg.DataDir,
		FrontendBuiltin: s.frontend != nil,
		Repo:            "https://github.com/usxs/mote",
		UpdateEnabled:   s.updater.Enabled(),
		ServerTime:      time.Now().Unix(),
	}
	if sc, err := s.siteSettings(); err == nil {
		info.Timezone = sc.Timezone
	}
	return info
}

// handleAdminGetSettings returns the full editable configuration.
func (s *Server) handleAdminGetSettings(w http.ResponseWriter, r *http.Request) {
	sc, err := s.siteSettings()
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, settingsPayload{Site: sc, System: s.systemInfo()}, nil)
}

type settingsRequest struct {
	Site SiteConfig `json:"site"`
}

// handleAdminSaveSettings persists the site configuration.
func (s *Server) handleAdminSaveSettings(w http.ResponseWriter, r *http.Request) {
	var req settingsRequest
	if !decodeJSON(w, r, &req, 256<<10) {
		return
	}
	sc := req.Site.normalized()
	if err := s.saveSiteSettings(r.Context(), sc); err != nil {
		s.badRequest(w, err.Error())
		return
	}
	writeOK(w, settingsPayload{Site: sc, System: s.systemInfo()}, nil)
}

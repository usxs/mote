// Package themes owns theme discovery, activation, installation, updates,
// preview and per-theme settings. It is an isolated leaf package that depends
// only on the standard library, httpx, store, theme and version; the server
// injects narrow port callbacks.
package themes

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/usxs/mote/internal/server/httpx"
	"github.com/usxs/mote/internal/store"
	"github.com/usxs/mote/internal/theme"
	"github.com/usxs/mote/internal/version"
)

// MaxThemeUpload is the maximum accepted theme archive size.
const MaxThemeUpload = 30 << 20

// Official theme source. Install-official always uses this fixed repository and
// release asset; it never accepts a caller-provided URL or repository.
const (
	OfficialThemeID         = "folio"
	OfficialThemeRepository = "usxs/mote-theme-folio"
	OfficialThemeAsset      = "folio.zip"
	OfficialThemeName       = "Mote Folio"
)

// Deps are the narrow ports the themes service needs from the server.
// DB is fetched dynamically so setup/restore swaps are picked up.
type Deps struct {
	DB          func() *store.Store
	Manager     func() *theme.Manager
	APIBase     func() string
	HTTPClient  func() *http.Client
	HeroEnabled func() (bool, error)
	Updates     *UpdateCache
}

// Service owns theme administration, resolution and settings handlers.
type Service struct {
	deps Deps
}

// New creates a themes service with the given ports.
func New(deps Deps) *Service {
	if deps.Updates == nil {
		deps.Updates = NewUpdateCache()
	}
	return &Service{deps: deps}
}

func (s *Service) db() *store.Store {
	if s.deps.DB == nil {
		return nil
	}
	return s.deps.DB()
}

func (s *Service) requireStore(w http.ResponseWriter) *store.Store {
	return httpx.RequireStore(w, s.db())
}

func (s *Service) manager() *theme.Manager {
	if s.deps.Manager == nil {
		return nil
	}
	return s.deps.Manager()
}

func (s *Service) apiBase() string {
	if s.deps.APIBase == nil {
		return ""
	}
	return s.deps.APIBase()
}

func (s *Service) heroEnabled() (bool, error) {
	if s.deps.HeroEnabled == nil {
		return true, nil
	}
	return s.deps.HeroEnabled()
}

func (s *Service) invalidateThemeUpdates(id string) {
	if s.deps.Updates != nil {
		s.deps.Updates.InvalidateTheme(id)
	}
}

// UsableTheme returns an installed theme only when its directory contains the
// required public entry file. A broken or partially extracted directory is
// treated as absent so the site never renders an empty response.
func (s *Service) UsableTheme(id string) (theme.Theme, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return theme.Theme{}, false
	}
	t, err := s.manager().Get(id)
	if err != nil || !t.External || t.Path == "" {
		return theme.Theme{}, false
	}
	info, err := os.Stat(filepath.Join(t.Path, "index.html"))
	if err != nil || info.IsDir() {
		return theme.Theme{}, false
	}
	return t, true
}

// ActiveTheme resolves the enabled theme. If the stored id is missing or
// broken it falls back to the official theme id when installed, then to the
// first usable installed theme. The fallback is deliberately not persisted:
// an operator temporarily replacing files keeps their selection once valid.
func (s *Service) ActiveTheme() (theme.Theme, bool) {
	if st := s.db(); st != nil {
		if t, ok := s.UsableTheme(st.Setting("active_theme", "")); ok {
			return t, true
		}
	}
	if t, ok := s.UsableTheme("folio"); ok {
		return t, true
	}
	for _, item := range s.manager().List() {
		if t, ok := s.UsableTheme(item.ID); ok {
			return t, true
		}
	}
	return theme.Theme{}, false
}

// ActiveThemeID returns the active theme id, or "" when none is usable.
func (s *Service) ActiveThemeID() string {
	t, ok := s.ActiveTheme()
	if !ok {
		return ""
	}
	return t.ID
}

// ActiveThemeDir returns the directory of the active, usable theme.
func (s *Service) ActiveThemeDir() (string, bool) {
	t, ok := s.ActiveTheme()
	if !ok || t.Path == "" {
		return "", false
	}
	return t.Path, true
}

// ActiveFrontendRoot selects the active theme directory. It is intentionally
// uncached so switching or updating a theme takes effect on the next request
// without restarting the process.
func (s *Service) ActiveFrontendRoot() fs.FS {
	dir, ok := s.ActiveThemeDir()
	if !ok {
		return nil
	}
	return os.DirFS(dir)
}

// ActiveThemeIsExternal reports whether an external theme directory is active.
func (s *Service) ActiveThemeIsExternal() bool {
	_, ok := s.ActiveThemeDir()
	return ok
}

// HandleAdminThemes lists installed themes and the active id.
func (s *Service) HandleAdminThemes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		httpx.WriteFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	mgr := s.manager()
	httpx.WriteOK(w, map[string]any{
		"themes": mgr.List(),
		"active": s.ActiveThemeID(),
		"dir":    mgr.Dir(),
	}, nil)
}

// HandleAdminThemeActivate persists active_theme for a usable theme.
func (s *Service) HandleAdminThemeActivate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		httpx.WriteFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if _, ok := s.UsableTheme(id); !ok {
		httpx.WriteFail(w, http.StatusNotFound, "theme_not_found", "主题不存在或已损坏")
		return
	}
	if err := st.SetSettings(r.Context(), map[string]string{"active_theme": id}); err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	httpx.WriteOK(w, map[string]any{"active": id}, nil)
}

// HandleAdminTheme deletes an inactive theme.
func (s *Service) HandleAdminTheme(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		w.Header().Set("Allow", "DELETE")
		httpx.WriteFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		httpx.WriteFail(w, http.StatusNotFound, "theme_not_found", "主题不存在")
		return
	}
	if id == s.ActiveThemeID() {
		httpx.WriteFail(w, http.StatusConflict, "theme_active", "当前启用的主题不能删除，请先启用其他主题")
		return
	}
	if err := s.manager().Remove(id); err != nil {
		if errors.Is(err, theme.ErrNotFound) {
			httpx.WriteFail(w, http.StatusNotFound, "theme_not_found", "主题不存在")
			return
		}
		httpx.WriteStoreError(w, err)
		return
	}
	s.invalidateThemeUpdates(id)
	httpx.WriteOK(w, map[string]any{"deleted": true, "active": s.ActiveThemeID()}, nil)
}

// InstallResult is the payload returned after installing or replacing a theme.
type InstallResult struct {
	theme.Theme
	Replaced bool `json:"replaced"`
}

// HandleAdminThemeInstall accepts a zip upload and installs or replaces a theme.
func (s *Service) HandleAdminThemeInstall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		httpx.WriteFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	if s.requireStore(w) == nil {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxThemeUpload+(1<<20))
	if err := r.ParseMultipartForm(MaxThemeUpload + (1 << 20)); err != nil {
		httpx.BadRequest(w, "无法读取上传内容")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		httpx.BadRequest(w, "请选择主题 zip 文件")
		return
	}
	defer file.Close()
	if !strings.HasSuffix(strings.ToLower(header.Filename), ".zip") {
		httpx.BadRequest(w, "仅支持 .zip 主题包")
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, MaxThemeUpload+1))
	if err != nil {
		httpx.BadRequest(w, "读取上传内容失败")
		return
	}
	if len(data) > MaxThemeUpload {
		httpx.BadRequest(w, "主题包不能超过 30MB")
		return
	}
	t, replaced, err := s.manager().InstallZipUpdate(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		switch {
		case errors.Is(err, theme.ErrInvalidTheme):
			httpx.BadRequest(w, err.Error())
		case errors.Is(err, theme.ErrExists):
			httpx.WriteFail(w, http.StatusConflict, "theme_exists", "主题包与现有文件冲突")
		default:
			httpx.WriteStoreError(w, err)
		}
		return
	}
	s.invalidateThemeUpdates(t.ID)
	result := InstallResult{Theme: t, Replaced: replaced}
	if replaced {
		httpx.WriteOK(w, result, nil)
		return
	}
	httpx.WriteCreated(w, result)
}

// HandleAdminThemePreview serves a theme's preview image.
func (s *Service) HandleAdminThemePreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		httpx.WriteFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	t, err := s.manager().Get(id)
	if err != nil || !t.External {
		http.NotFound(w, r)
		return
	}
	file, err := s.manager().PreviewFile(id, t.Preview)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentTypeFor(filepath.Base(file)))
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, file)
}

type githubReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

type githubReleaseInfo struct {
	TagName     string               `json:"tag_name"`
	Draft       bool                 `json:"draft"`
	Prerelease  bool                 `json:"prerelease"`
	HTMLURL     string               `json:"html_url"`
	PublishedAt string               `json:"published_at"`
	Assets      []githubReleaseAsset `json:"assets"`
}

// ThemeGitHubBase returns the GitHub API base, honoring the test hook.
func (s *Service) ThemeGitHubBase() string {
	if base := strings.TrimRight(strings.TrimSpace(s.apiBase()), "/"); base != "" {
		return base
	}
	return "https://api.github.com"
}

// ThemeHTTP returns the HTTP client used for release checks, honoring the test hook.
func (s *Service) ThemeHTTP() *http.Client {
	if s.deps.HTTPClient != nil {
		if c := s.deps.HTTPClient(); c != nil {
			return c
		}
	}
	return &http.Client{Timeout: 60 * time.Second}
}

// HandleAdminThemeUpdate downloads the latest GitHub release asset declared by
// the theme and atomically replaces its directory. Theme settings live under
// theme.<id>.<key> in the database, so they survive the update.
func (s *Service) HandleAdminThemeUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		httpx.WriteFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	if s.requireStore(w) == nil {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	t, err := s.manager().Get(id)
	if err != nil || !t.External {
		httpx.WriteFail(w, http.StatusNotFound, "theme_not_found", "主题不存在或已损坏")
		return
	}
	if t.Repository == "" {
		httpx.WriteFail(w, http.StatusBadRequest, "theme_update_unavailable", "该主题未声明更新仓库，请手动上传 zip 更新")
		return
	}
	data, tag, err := s.FetchThemeRelease(r.Context(), t)
	if err != nil {
		httpx.WriteFail(w, http.StatusBadGateway, "theme_update_failed", err.Error())
		return
	}
	updated, err := s.manager().ReplaceZip(bytes.NewReader(data), int64(len(data)), id)
	if err != nil {
		switch {
		case errors.Is(err, theme.ErrNotFound):
			httpx.WriteFail(w, http.StatusNotFound, "theme_not_found", "主题不存在")
		case errors.Is(err, theme.ErrInvalidTheme):
			httpx.WriteFail(w, http.StatusBadRequest, "theme_update_invalid", err.Error())
		default:
			httpx.WriteFail(w, http.StatusBadGateway, "theme_update_failed", "应用主题更新失败")
		}
		return
	}
	s.invalidateThemeUpdates(id)
	httpx.WriteOK(w, map[string]any{
		"theme":           updated,
		"active":          s.ActiveThemeID(),
		"latest_version":  strings.TrimPrefix(tag, "v"),
		"release_version": tag,
	}, nil)
}

// OfficialThemeInstallResult is the payload returned after installing the
// official theme from its fixed release source.
type OfficialThemeInstallResult struct {
	Theme          theme.Theme `json:"theme"`
	Replaced       bool        `json:"replaced"`
	Activated      bool        `json:"activated"`
	Active         string      `json:"active"`
	ReleaseVersion string      `json:"release_version"`
}

// ThemeInstallError carries an HTTP-ready error for official theme installs.
type ThemeInstallError struct {
	Status  int
	Code    string
	Message string
}

func (e *ThemeInstallError) Error() string { return e.Message }

// ActivateTheme persists active_theme for a usable installed theme.
func (s *Service) ActivateTheme(ctx context.Context, id string) error {
	st := s.db()
	if st == nil {
		return errors.New("store unavailable")
	}
	if _, ok := s.UsableTheme(id); !ok {
		return theme.ErrNotFound
	}
	return st.SetSettings(ctx, map[string]string{"active_theme": id})
}

// InstallOfficialTheme downloads the official theme release paired with this
// build when version.ThemeVersion pins one (falling back to latest for
// development builds), validates and atomically installs it, and activates it
// when the instance has no usable active theme yet.
func (s *Service) InstallOfficialTheme(ctx context.Context) (OfficialThemeInstallResult, *ThemeInstallError) {
	var empty OfficialThemeInstallResult
	if s.db() == nil {
		return empty, &ThemeInstallError{Status: http.StatusServiceUnavailable, Code: "setup_required", Message: "站点尚未初始化"}
	}
	mgr := s.manager()
	if mgr == nil {
		return empty, &ThemeInstallError{Status: http.StatusServiceUnavailable, Code: "theme_unavailable", Message: "主题目录尚未就绪"}
	}
	hadActive := s.ActiveThemeID() != ""
	descriptor := theme.Theme{
		ID:           OfficialThemeID,
		Name:         OfficialThemeName,
		Repository:   OfficialThemeRepository,
		ReleaseAsset: OfficialThemeAsset,
	}
	pinnedTag := OfficialThemePinnedTag()
	data, tag, err := s.FetchThemeReleaseTag(ctx, descriptor, pinnedTag)
	if err != nil {
		return empty, &ThemeInstallError{
			Status:  http.StatusBadGateway,
			Code:    "theme_install_failed",
			Message: "下载官方主题失败: " + err.Error(),
		}
	}
	updated, replaced, err := mgr.InstallZipExpecting(bytes.NewReader(data), int64(len(data)), OfficialThemeID)
	if err != nil {
		message := "应用官方主题失败"
		if errors.Is(err, theme.ErrInvalidTheme) {
			message = "官方主题包无效: " + err.Error()
		}
		return empty, &ThemeInstallError{
			Status:  http.StatusBadGateway,
			Code:    "theme_install_failed",
			Message: message,
		}
	}
	activated := false
	if !hadActive {
		if err := s.ActivateTheme(ctx, updated.ID); err != nil {
			return empty, &ThemeInstallError{
				Status:  http.StatusInternalServerError,
				Code:    "theme_activate_failed",
				Message: "官方主题已安装，但启用失败，请稍后在主题管理中重试",
			}
		}
		activated = true
	}
	s.invalidateThemeUpdates(updated.ID)
	return OfficialThemeInstallResult{
		Theme:          updated,
		Replaced:       replaced,
		Activated:      activated,
		Active:         s.ActiveThemeID(),
		ReleaseVersion: tag,
	}, nil
}

// HandleAdminThemeInstallOfficial installs the official theme from its fixed
// release source. Existing active themes are preserved.
func (s *Service) HandleAdminThemeInstallOfficial(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		httpx.WriteFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	if s.requireStore(w) == nil {
		return
	}
	result, installErr := s.InstallOfficialTheme(r.Context())
	if installErr != nil {
		httpx.WriteFail(w, installErr.Status, installErr.Code, installErr.Message)
		return
	}
	httpx.WriteOK(w, result, nil)
}

// OfficialThemePinnedTag returns the official theme release tag paired with
// this build, or "" when new installs should use the latest release.
func OfficialThemePinnedTag() string {
	tag := strings.TrimSpace(version.ThemeVersion)
	if tag == "" || strings.EqualFold(tag, "latest") {
		return ""
	}
	return tag
}

// FetchThemeRelease resolves and downloads the theme's latest release asset.
func (s *Service) FetchThemeRelease(ctx context.Context, t theme.Theme) ([]byte, string, error) {
	return s.FetchThemeReleaseTag(ctx, t, "")
}

// FetchThemeReleaseTag resolves and downloads a theme release asset. An empty
// tag or "latest" selects releases/latest; a specific tag selects
// releases/tags/{tag}.
func (s *Service) FetchThemeReleaseTag(ctx context.Context, t theme.Theme, tag string) ([]byte, string, error) {
	base := s.ThemeGitHubBase()
	client := s.ThemeHTTP()
	token := strings.TrimSpace(os.Getenv("MOTE_UPDATE_TOKEN"))

	releasePath := "/repos/" + t.Repository + "/releases/latest"
	if tag = strings.TrimSpace(tag); tag != "" && !strings.EqualFold(tag, "latest") {
		releasePath = "/repos/" + t.Repository + "/releases/tags/" + url.PathEscape(tag)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+releasePath, nil)
	if err != nil {
		return nil, "", fmt.Errorf("构造主题更新请求失败")
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Mote/"+version.Version)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("检查主题更新失败: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, "", fmt.Errorf("主题仓库没有已发布的 Release")
	case http.StatusForbidden, http.StatusTooManyRequests:
		return nil, "", fmt.Errorf("GitHub API 触发限流，请稍后再试")
	default:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, "", fmt.Errorf("GitHub API 返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var release githubReleaseInfo
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&release); err != nil {
		return nil, "", fmt.Errorf("解析主题 Release 信息失败: %w", err)
	}
	if release.Draft {
		return nil, "", fmt.Errorf("主题仓库的最新 Release 仍为草稿")
	}
	assetName := t.ReleaseAssetName()
	assetURL := ""
	assetSize := int64(-1)
	for _, asset := range release.Assets {
		if asset.Name == assetName {
			assetURL = strings.TrimSpace(asset.BrowserDownloadURL)
			assetSize = asset.Size
			break
		}
	}
	if assetURL == "" {
		return nil, "", fmt.Errorf("最新 Release 中未找到主题包 %s", assetName)
	}
	if assetSize > MaxThemeUpload {
		return nil, "", fmt.Errorf("主题包 %s 超过 30MB 限制", assetName)
	}
	parsed, err := url.Parse(assetURL)
	if err != nil || parsed.Host == "" {
		return nil, "", fmt.Errorf("主题包下载地址无效")
	}
	official := base == "https://api.github.com"
	if official {
		host := strings.ToLower(parsed.Hostname())
		if parsed.Scheme != "https" || (!strings.HasSuffix(host, ".github.com") && host != "github.com" && !strings.HasSuffix(host, ".githubusercontent.com")) {
			return nil, "", fmt.Errorf("主题包下载地址不在 GitHub 域名内")
		}
	} else if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, "", fmt.Errorf("主题包下载地址无效")
	}

	dlReq, err := http.NewRequestWithContext(ctx, http.MethodGet, assetURL, nil)
	if err != nil {
		return nil, "", fmt.Errorf("构造主题包下载请求失败")
	}
	dlReq.Header.Set("User-Agent", "Mote/"+version.Version)
	if token != "" && official {
		dlReq.Header.Set("Authorization", "Bearer "+token)
	}
	dlResp, err := client.Do(dlReq)
	if err != nil {
		return nil, "", fmt.Errorf("下载主题包失败: %w", err)
	}
	defer dlResp.Body.Close()
	if dlResp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("下载主题包失败：HTTP %d", dlResp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(dlResp.Body, MaxThemeUpload+1))
	if err != nil {
		return nil, "", fmt.Errorf("读取主题包失败: %w", err)
	}
	if len(data) > MaxThemeUpload {
		return nil, "", fmt.Errorf("主题包不能超过 30MB")
	}
	return data, release.TagName, nil
}

// contentTypeFor mirrors the server's extension-to-content-type mapping.
func contentTypeFor(name string) string {
	if ct := mime.TypeByExtension(path.Ext(name)); ct != "" {
		return ct
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".woff2":
		return "font/woff2"
	case ".woff":
		return "font/woff"
	case ".ttf":
		return "font/ttf"
	case ".webmanifest":
		return "application/manifest+json"
	case ".md":
		return "text/markdown; charset=utf-8"
	}
	return "application/octet-stream"
}

package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/usxs/mote/internal/theme"
	"github.com/usxs/mote/internal/version"
)

const maxThemeUpload = 30 << 20

// usableTheme returns an installed theme only when its directory contains the
// required public entry file. A broken or partially extracted directory is
// treated as absent so the site never renders an empty response.
func (s *Server) usableTheme(id string) (theme.Theme, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return theme.Theme{}, false
	}
	t, err := s.themes.Get(id)
	if err != nil || !t.External || t.Path == "" {
		return theme.Theme{}, false
	}
	info, err := os.Stat(filepath.Join(t.Path, "index.html"))
	if err != nil || info.IsDir() {
		return theme.Theme{}, false
	}
	return t, true
}

// activeTheme resolves the enabled theme. If the stored id is missing or
// broken it falls back to the official theme id when installed, then to the
// first usable installed theme. The fallback is deliberately not persisted:
// an operator temporarily replacing files keeps their selection once valid.
func (s *Server) activeTheme() (theme.Theme, bool) {
	if st := s.db(); st != nil {
		if t, ok := s.usableTheme(st.Setting("active_theme", "")); ok {
			return t, true
		}
	}
	if t, ok := s.usableTheme("folio"); ok {
		return t, true
	}
	for _, item := range s.themes.List() {
		if t, ok := s.usableTheme(item.ID); ok {
			return t, true
		}
	}
	return theme.Theme{}, false
}

func (s *Server) activeThemeID() string {
	t, ok := s.activeTheme()
	if !ok {
		return ""
	}
	return t.ID
}

// activeThemeDir returns the directory of the active, usable theme.
func (s *Server) activeThemeDir() (string, bool) {
	t, ok := s.activeTheme()
	if !ok || t.Path == "" {
		return "", false
	}
	return t.Path, true
}

// activeFrontendRoot selects the active theme directory. It is intentionally
// uncached so switching or updating a theme takes effect on the next request
// without restarting the process.
func (s *Server) activeFrontendRoot() fs.FS {
	dir, ok := s.activeThemeDir()
	if !ok {
		return nil
	}
	return os.DirFS(dir)
}

func (s *Server) activeThemeIsExternal() bool {
	_, ok := s.activeThemeDir()
	return ok
}

func (s *Server) handleAdminThemes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		writeFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	writeOK(w, map[string]any{
		"themes": s.themes.List(),
		"active": s.activeThemeID(),
		"dir":    s.themes.Dir(),
	}, nil)
}

func (s *Server) handleAdminThemeActivate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if _, ok := s.usableTheme(id); !ok {
		writeFail(w, http.StatusNotFound, "theme_not_found", "主题不存在或已损坏")
		return
	}
	if err := st.SetSettings(r.Context(), map[string]string{"active_theme": id}); err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{"active": id}, nil)
}

func (s *Server) handleAdminTheme(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		w.Header().Set("Allow", "DELETE")
		writeFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeFail(w, http.StatusNotFound, "theme_not_found", "主题不存在")
		return
	}
	if id == s.activeThemeID() {
		writeFail(w, http.StatusConflict, "theme_active", "当前启用的主题不能删除，请先启用其他主题")
		return
	}
	if err := s.themes.Remove(id); err != nil {
		if errors.Is(err, theme.ErrNotFound) {
			writeFail(w, http.StatusNotFound, "theme_not_found", "主题不存在")
			return
		}
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{"deleted": true, "active": s.activeThemeID()}, nil)
}

type themeInstallResult struct {
	theme.Theme
	Replaced bool `json:"replaced"`
}

func (s *Server) handleAdminThemeInstall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	if s.requireStore(w) == nil {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxThemeUpload+(1<<20))
	if err := r.ParseMultipartForm(maxThemeUpload + (1 << 20)); err != nil {
		s.badRequest(w, "无法读取上传内容")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		s.badRequest(w, "请选择主题 zip 文件")
		return
	}
	defer file.Close()
	if !strings.HasSuffix(strings.ToLower(header.Filename), ".zip") {
		s.badRequest(w, "仅支持 .zip 主题包")
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, maxThemeUpload+1))
	if err != nil {
		s.badRequest(w, "读取上传内容失败")
		return
	}
	if len(data) > maxThemeUpload {
		s.badRequest(w, "主题包不能超过 30MB")
		return
	}
	t, replaced, err := s.themes.InstallZipUpdate(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		switch {
		case errors.Is(err, theme.ErrInvalidTheme):
			s.badRequest(w, err.Error())
		case errors.Is(err, theme.ErrExists):
			writeFail(w, http.StatusConflict, "theme_exists", "主题包与现有文件冲突")
		default:
			writeStoreError(w, err)
		}
		return
	}
	result := themeInstallResult{Theme: t, Replaced: replaced}
	if replaced {
		writeOK(w, result, nil)
		return
	}
	writeCreated(w, result)
}

func (s *Server) handleAdminThemePreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		writeFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	t, err := s.themes.Get(id)
	if err != nil || !t.External {
		http.NotFound(w, r)
		return
	}
	file, err := s.themes.PreviewFile(id, t.Preview)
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
	TagName string               `json:"tag_name"`
	Draft   bool                 `json:"draft"`
	Assets  []githubReleaseAsset `json:"assets"`
}

func (s *Server) themeGitHubBase() string {
	if base := strings.TrimRight(strings.TrimSpace(s.themeAPIBase), "/"); base != "" {
		return base
	}
	return "https://api.github.com"
}

func (s *Server) themeHTTP() *http.Client {
	if s.themeHTTPClient != nil {
		return s.themeHTTPClient
	}
	return &http.Client{Timeout: 60 * time.Second}
}

// handleAdminThemeUpdate downloads the latest GitHub release asset declared by
// the theme and atomically replaces its directory. Theme settings live under
// theme.<id>.<key> in the database, so they survive the update.
func (s *Server) handleAdminThemeUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	if s.requireStore(w) == nil {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	t, err := s.themes.Get(id)
	if err != nil || !t.External {
		writeFail(w, http.StatusNotFound, "theme_not_found", "主题不存在或已损坏")
		return
	}
	if t.Repository == "" {
		writeFail(w, http.StatusBadRequest, "theme_update_unavailable", "该主题未声明更新仓库，请手动上传 zip 更新")
		return
	}
	data, tag, err := s.fetchThemeRelease(r.Context(), t)
	if err != nil {
		writeFail(w, http.StatusBadGateway, "theme_update_failed", err.Error())
		return
	}
	updated, err := s.themes.ReplaceZip(bytes.NewReader(data), int64(len(data)), id)
	if err != nil {
		switch {
		case errors.Is(err, theme.ErrNotFound):
			writeFail(w, http.StatusNotFound, "theme_not_found", "主题不存在")
		case errors.Is(err, theme.ErrInvalidTheme):
			writeFail(w, http.StatusBadRequest, "theme_update_invalid", err.Error())
		default:
			writeFail(w, http.StatusBadGateway, "theme_update_failed", "应用主题更新失败")
		}
		return
	}
	writeOK(w, map[string]any{
		"theme":           updated,
		"active":          s.activeThemeID(),
		"latest_version":  strings.TrimPrefix(tag, "v"),
		"release_version": tag,
	}, nil)
}

func (s *Server) fetchThemeRelease(ctx context.Context, t theme.Theme) ([]byte, string, error) {
	base := s.themeGitHubBase()
	client := s.themeHTTP()
	token := strings.TrimSpace(os.Getenv("MOTE_UPDATE_TOKEN"))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/repos/"+t.Repository+"/releases/latest", nil)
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
	if assetSize > maxThemeUpload {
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
	data, err := io.ReadAll(io.LimitReader(dlResp.Body, maxThemeUpload+1))
	if err != nil {
		return nil, "", fmt.Errorf("读取主题包失败: %w", err)
	}
	if len(data) > maxThemeUpload {
		return nil, "", fmt.Errorf("主题包不能超过 30MB")
	}
	return data, release.TagName, nil
}

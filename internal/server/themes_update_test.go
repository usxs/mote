package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/usxs/mote/internal/config"
)

type updateTestClient struct {
	t      *testing.T
	srv    *Server
	cookie *http.Cookie
}

type updateTestResponse struct {
	OK    bool            `json:"ok"`
	Data  json.RawMessage `json:"data"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func (c *updateTestClient) call(method, path string, body any) (int, updateTestResponse, []byte) {
	c.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			c.t.Fatalf("marshal: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Host = "blog.example.com"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if method != http.MethodGet {
		req.Header.Set("Origin", "http://blog.example.com")
	}
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	rec := httptest.NewRecorder()
	c.srv.ServeHTTP(rec, req)
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == "mote_session" {
			c.cookie = ck
		}
	}
	var resp updateTestResponse
	raw := rec.Body.Bytes()
	if len(raw) > 0 && strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		_ = json.Unmarshal(raw, &resp)
	}
	return rec.Code, resp, raw
}

func updateTestThemeFiles(version, marker, repository string) map[string]string {
	meta := `{
		"id": "folio",
		"name": "Folio Test",
		"version": "` + version + `",
		"description": "Theme fixture",
		"repository": "` + repository + `",
		"release_asset": "folio.zip",
		"settings": [{
			"key": "general",
			"label": "General",
			"fields": [
				{"key": "headline", "label": "Headline", "type": "text", "default": "Default headline", "max_length": 40}
			]
		}]
	}`
	return map[string]string{
		"theme.json":       meta,
		"index.html":       `<!doctype html><html lang="zh-CN"><head><!--seo:start--><title>blog</title><!--seo:end--></head><body><header class="theme-version">` + marker + `</header><main id="main"></main></body></html>`,
		"assets/style.css": "body{}",
	}
}

func updateTestZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(data)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func newUpdateTestServer(t *testing.T) (*Server, *updateTestClient) {
	t.Helper()
	t.Setenv("MOTE_DATA_DIR", t.TempDir())
	themesDir := t.TempDir()
	writeTheme := func(id string, files map[string]string) {
		dir := filepath.Join(themesDir, id)
		for name, data := range files {
			full := filepath.Join(dir, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(data), 0o644); err != nil {
				t.Fatalf("write theme %s/%s: %v", id, name, err)
			}
		}
	}
	writeTheme("folio", updateTestThemeFiles("1.0.0", "VERSION-1", "usxs/mote-theme-folio"))
	writeTheme("plain", map[string]string{
		"theme.json": `{"id":"plain","name":"Plain","version":"1.0.0"}`,
		"index.html": `<!doctype html><html><body><main id="main">PLAIN</main></body></html>`,
	})
	t.Setenv("MOTE_THEMES_DIR", themesDir)
	t.Setenv("MOTE_LISTEN", "127.0.0.1:0")
	t.Setenv("MOTE_ADMIN_PATH", "")
	t.Setenv("MOTE_DEMO", "0")
	t.Setenv("MOTE_UPDATE_TOKEN", "")
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	adminFS := fstest.MapFS{
		"index.html":       &fstest.MapFile{Data: []byte(`<!doctype html><html><head><meta name="mote-admin-path" content="__MOTE_ADMIN_PATH__"></head><body>admin</body></html>`), Mode: 0o444},
		"assets/admin.css": &fstest.MapFile{Data: []byte("body{}"), Mode: 0o444},
		"assets/admin.js":  &fstest.MapFile{Data: []byte("console.log('admin')"), Mode: 0o444},
	}
	srv, err := New(Options{Config: cfg, AdminFS: adminFS})
	if err != nil {
		t.Fatalf("server: %v", err)
	}
	c := &updateTestClient{t: t, srv: srv}
	for _, step := range []struct {
		path string
		body map[string]string
	}{
		{"/api/setup/site", map[string]string{"name": "Mote Test", "description": "testing", "site_url": "https://blog.example.com"}},
		{"/api/setup/database", map[string]string{"driver": "sqlite"}},
		{"/api/setup/admin", map[string]string{"username": "tester", "password": "very-secret-123"}},
	} {
		code, resp, _ := c.call(http.MethodPost, step.path, step.body)
		if code != http.StatusOK && code != http.StatusCreated {
			t.Fatalf("setup %s: %d %+v", step.path, code, resp.Error)
		}
	}
	if c.cookie == nil {
		t.Fatal("missing session cookie after setup")
	}
	return srv, c
}

func TestAdminThemeUpdate(t *testing.T) {
	srv, c := newUpdateTestServer(t)

	// Persist a per-theme setting and verify it survives the atomic replacement.
	code, resp, _ := c.call(http.MethodPut, "/api/admin/theme-settings", map[string]any{
		"theme_id": "folio",
		"values":   map[string]any{"headline": "Custom headline"},
	})
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("save theme settings: %d %+v", code, resp.Error)
	}

	// Unknown and non-updatable themes are rejected before touching GitHub.
	if code, resp, _ := c.call(http.MethodPost, "/api/admin/themes/missing/update", nil); code != http.StatusNotFound || resp.Error == nil || resp.Error.Code != "theme_not_found" {
		t.Fatalf("missing theme update: %d %+v", code, resp.Error)
	}
	if code, resp, _ := c.call(http.MethodPost, "/api/admin/themes/plain/update", nil); code != http.StatusBadRequest || resp.Error == nil || resp.Error.Code != "theme_update_unavailable" {
		t.Fatalf("theme without repository update: %d %+v", code, resp.Error)
	}

	// A failed upstream lookup leaves the installed theme untouched.
	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	}))
	defer failing.Close()
	srv.themeAPIBase = failing.URL
	srv.themeHTTPClient = failing.Client()
	if code, resp, _ := c.call(http.MethodPost, "/api/admin/themes/folio/update", nil); code != http.StatusBadGateway || resp.Error == nil || resp.Error.Code != "theme_update_failed" {
		t.Fatalf("failed update: %d %+v", code, resp.Error)
	}
	if _, raw := fetchPublic(t, c.srv, "/"); !strings.Contains(string(raw), "VERSION-1") {
		t.Fatalf("theme files changed after failed update: %s", raw)
	}

	nextZip := updateTestZip(t, updateTestThemeFiles("2.0.0", "VERSION-2", "usxs/mote-theme-folio"))
	var gh *httptest.Server
	gh = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/usxs/mote-theme-folio/releases/latest":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v2.0.0",
				"draft":    false,
				"assets": []map[string]any{{
					"name":                 "folio.zip",
					"size":                 len(nextZip),
					"browser_download_url": gh.URL + "/download/folio.zip",
				}},
			})
		case "/download/folio.zip":
			w.Header().Set("Content-Type", "application/zip")
			_, _ = w.Write(nextZip)
		default:
			http.NotFound(w, r)
		}
	}))
	defer gh.Close()
	srv.themeAPIBase = gh.URL
	srv.themeHTTPClient = gh.Client()

	code, resp, _ = c.call(http.MethodPost, "/api/admin/themes/folio/update", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("theme update: %d %+v", code, resp.Error)
	}
	var result struct {
		Theme struct {
			ID      string `json:"id"`
			Version string `json:"version"`
		} `json:"theme"`
		Active         string `json:"active"`
		LatestVersion  string `json:"latest_version"`
		ReleaseVersion string `json:"release_version"`
	}
	if err := json.Unmarshal(resp.Data, &result); err != nil {
		t.Fatal(err)
	}
	if result.Theme.ID != "folio" || result.Theme.Version != "2.0.0" || result.Active != "folio" || result.LatestVersion != "2.0.0" || result.ReleaseVersion != "v2.0.0" {
		t.Fatalf("unexpected update result: %+v", result)
	}
	if _, raw := fetchPublic(t, c.srv, "/"); !strings.Contains(string(raw), "VERSION-2") || strings.Contains(string(raw), "VERSION-1") {
		t.Fatalf("public page did not switch to updated theme files: %s", raw)
	}
	code, resp, _ = c.call(http.MethodGet, "/api/v1/theme", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("theme settings after update: %d %+v", code, resp.Error)
	}
	var view struct {
		Groups []struct {
			Fields []struct {
				Key   string `json:"key"`
				Value any    `json:"value"`
			} `json:"fields"`
		} `json:"groups"`
	}
	if err := json.Unmarshal(resp.Data, &view); err != nil {
		t.Fatal(err)
	}
	gotSetting := ""
	for _, group := range view.Groups {
		for _, field := range group.Fields {
			if field.Key == "headline" {
				gotSetting, _ = field.Value.(string)
			}
		}
	}
	if gotSetting != "Custom headline" {
		t.Fatalf("theme setting after update = %q, want preserved value", gotSetting)
	}
}

func fetchPublic(t *testing.T, srv *Server, path string) (int, []byte) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Host = "blog.example.com"
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"

	"github.com/usxs/mote/internal/config"
	"github.com/usxs/mote/internal/server/themes"
)

type setupThemeServerOpts struct {
	adminPath  string
	setupToken string
	demo       bool
	themes     map[string]map[string]string
}

func newSetupThemeTestServer(t *testing.T, opt setupThemeServerOpts) (*Server, *updateTestClient, string) {
	t.Helper()
	t.Setenv("MOTE_DATA_DIR", t.TempDir())
	themesDir := t.TempDir()
	for id, files := range opt.themes {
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
	t.Setenv("MOTE_THEMES_DIR", themesDir)
	t.Setenv("MOTE_LISTEN", "127.0.0.1:0")
	t.Setenv("MOTE_ADMIN_PATH", opt.adminPath)
	if opt.demo {
		t.Setenv("MOTE_DEMO", "1")
	} else {
		t.Setenv("MOTE_DEMO", "0")
	}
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
	srv, err := New(Options{Config: cfg, AdminFS: adminFS, SetupToken: opt.setupToken})
	if err != nil {
		t.Fatalf("server: %v", err)
	}
	return srv, &updateTestClient{t: t, srv: srv}, themesDir
}

type testSetupStatus struct {
	Initialized bool   `json:"initialized"`
	Stage       string `json:"stage"`
	AdminExists bool   `json:"admin_exists"`
	Theme       struct {
		Available          bool   `json:"available"`
		Active             string `json:"active"`
		OfficialID         string `json:"official_id"`
		OfficialRepository string `json:"official_repository"`
		UploadLimitMB      int    `json:"upload_limit_mb"`
	} `json:"theme"`
	Steps []struct {
		Key   string `json:"key"`
		Title string `json:"title"`
		Done  bool   `json:"done"`
	} `json:"steps"`
}

func fetchTestSetupStatus(t *testing.T, c *updateTestClient) testSetupStatus {
	t.Helper()
	code, resp, _ := c.call(http.MethodGet, "/api/setup/status", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("setup status = %d %+v", code, resp.Error)
	}
	var status testSetupStatus
	if err := json.Unmarshal(resp.Data, &status); err != nil {
		t.Fatalf("decode setup status: %v", err)
	}
	return status
}

func setupTestSiteAndDatabase(t *testing.T, c *updateTestClient) {
	t.Helper()
	if code, resp, _ := c.call(http.MethodPost, "/api/setup/site", map[string]string{
		"name": "Mote Test", "description": "testing", "site_url": "https://blog.example.com", "language": "zh-CN",
	}); code != http.StatusOK || !resp.OK {
		t.Fatalf("setup site = %d %+v", code, resp.Error)
	}
	if code, resp, _ := c.call(http.MethodPost, "/api/setup/database", map[string]string{
		"driver": "sqlite",
	}); code != http.StatusOK || !resp.OK {
		t.Fatalf("setup database = %d %+v", code, resp.Error)
	}
}

func setupTestAdmin(t *testing.T, c *updateTestClient, deferCompletion bool) updateTestResponse {
	t.Helper()
	body := map[string]any{"username": "tester", "password": "very-secret-123"}
	if deferCompletion {
		body["defer_completion"] = true
	}
	code, resp, _ := c.call(http.MethodPost, "/api/setup/admin", body)
	if code != http.StatusCreated || !resp.OK {
		t.Fatalf("setup admin = %d %+v", code, resp.Error)
	}
	return resp
}

func setupDeferredAdmin(t *testing.T, c *updateTestClient) updateTestResponse {
	t.Helper()
	setupTestSiteAndDatabase(t, c)
	return setupTestAdmin(t, c, true)
}

func setupTestThemeZip(t *testing.T, id, marker string) []byte {
	t.Helper()
	return updateTestZip(t, map[string]string{
		"theme.json": `{"id":"` + id + `","name":"` + id + `","version":"1.0.0"}`,
		"index.html": `<!doctype html><html lang="zh-CN"><head><!--seo:start--><title>Local</title><!--seo:end--></head><body><header class="theme-version">` + marker + `</header><main id="main"></main></body></html>`,
	})
}

func setupTestZipWithSymlink(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range map[string]string{
		"theme.json": `{"id":"linked","name":"Linked","version":"1.0.0"}`,
		"index.html": `<!doctype html><html><body><main id="main">LINKED</main></body></html>`,
	} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(data)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	header := &zip.FileHeader{Name: "escape-link", Method: zip.Store}
	header.SetMode(os.ModeSymlink | 0o777)
	w, err := zw.CreateHeader(header)
	if err != nil {
		t.Fatalf("zip create symlink: %v", err)
	}
	if _, err := w.Write([]byte("/etc/passwd")); err != nil {
		t.Fatalf("zip write symlink: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func doTestJSONRequest(t *testing.T, srv *Server, method, path string, body any, cookie *http.Cookie, origin, token string) (int, updateTestResponse, *http.Cookie) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Host = "blog.example.com"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if token != "" {
		req.Header.Set("X-Setup-Token", token)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	var resp updateTestResponse
	raw := rec.Body.Bytes()
	if len(raw) > 0 && strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		_ = json.Unmarshal(raw, &resp)
	}
	var nextCookie *http.Cookie
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == "mote_session" {
			nextCookie = ck
		}
	}
	return rec.Code, resp, nextCookie
}

func doTestThemeUpload(t *testing.T, srv *Server, path, filename string, data []byte, cookie *http.Cookie, token string) (int, updateTestResponse) {
	t.Helper()
	return doTestThemeUploadWithOrigin(t, srv, path, filename, data, cookie, token, "http://blog.example.com")
}

func doTestThemeUploadWithOrigin(t *testing.T, srv *Server, path, filename string, data []byte, cookie *http.Cookie, token, origin string) (int, updateTestResponse) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("multipart: %v", err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatalf("multipart write: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("multipart close: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.Host = "blog.example.com"
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if token != "" {
		req.Header.Set("X-Setup-Token", token)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	var resp updateTestResponse
	if strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	}
	return rec.Code, resp
}

func setupTestErrorCode(resp updateTestResponse) string {
	if resp.Error == nil {
		return ""
	}
	return resp.Error.Code
}

func listDirEntries(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir %s: %v", dir, err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func makeOfficialThemeFixture(t *testing.T, marker string) (*httptest.Server, *atomic.Bool, func() []string) {
	t.Helper()
	zipData := updateTestZip(t, updateTestThemeFiles("1.2.3", marker, "usxs/mote-theme-folio"))
	var fail atomic.Bool
	var mu sync.Mutex
	var paths []string
	var gh *httptest.Server
	gh = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		if r.URL.Path == "/repos/usxs/mote-theme-folio/releases/latest" {
			if fail.Load() {
				http.Error(w, "upstream unavailable", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v1.2.3",
				"draft":    false,
				"assets": []map[string]any{{
					"name":                 "folio.zip",
					"size":                 len(zipData),
					"browser_download_url": gh.URL + "/download/folio.zip",
				}},
			})
			return
		}
		if r.URL.Path == "/download/folio.zip" {
			w.Header().Set("Content-Type", "application/zip")
			_, _ = w.Write(zipData)
			return
		}
		http.NotFound(w, r)
	}))
	readPaths := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), paths...)
	}
	return gh, &fail, readPaths
}

func assertOnlyOfficialPaths(t *testing.T, paths []string) {
	t.Helper()
	if len(paths) == 0 {
		t.Fatal("expected requests to the injected official theme source")
	}
	for _, p := range paths {
		if p != "/repos/usxs/mote-theme-folio/releases/latest" && p != "/download/folio.zip" {
			t.Fatalf("unexpected outbound theme request path %q", p)
		}
	}
}

func TestSetupStatusHasThemeStepAndDeferredAdminFlow(t *testing.T) {
	srv, c, _ := newSetupThemeTestServer(t, setupThemeServerOpts{})

	status := fetchTestSetupStatus(t, c)
	if status.Initialized || status.Stage != config.StageSite {
		t.Fatalf("fresh setup status = %+v", status)
	}
	if len(status.Steps) != 4 {
		t.Fatalf("steps = %+v, want 4", status.Steps)
	}
	for i, want := range []string{"site", "database", "admin", "theme"} {
		if status.Steps[i].Key != want {
			t.Fatalf("step %d = %+v, want key %q", i, status.Steps[i], want)
		}
	}
	if status.Steps[3].Done || status.Theme.Available || status.Theme.OfficialID != "folio" || status.Theme.UploadLimitMB != 30 {
		t.Fatalf("theme status = %+v / %+v", status.Steps[3], status.Theme)
	}
	if code, _, _ := c.call(http.MethodGet, "/setup", nil); code != http.StatusOK {
		t.Fatalf("GET /setup before init = %d, want 200", code)
	}
	if code, resp, _ := c.call(http.MethodPost, "/api/setup/theme/official", nil); code != http.StatusConflict || setupTestErrorCode(resp) != "setup_stage_invalid" {
		t.Fatalf("theme before stages = %d %+v", code, resp.Error)
	}
	if code, resp, _ := c.call(http.MethodPost, "/api/setup/complete", map[string]any{}); code != http.StatusConflict || setupTestErrorCode(resp) != "setup_incomplete" {
		t.Fatalf("complete before admin = %d %+v", code, resp.Error)
	}

	resp := setupDeferredAdmin(t, c)
	var adminResp struct {
		Redirect string          `json:"redirect"`
		Status   testSetupStatus `json:"status"`
	}
	if err := json.Unmarshal(resp.Data, &adminResp); err != nil {
		t.Fatalf("decode admin response: %v", err)
	}
	if adminResp.Redirect != "/" || adminResp.Status.Initialized || adminResp.Status.Stage != config.StageTheme || !adminResp.Status.AdminExists {
		t.Fatalf("deferred admin response = %+v", adminResp)
	}
	if adminResp.Status.Steps[3].Done || adminResp.Status.Theme.Available {
		t.Fatalf("theme should still be pending: %+v", adminResp.Status)
	}

	// A refreshed tab or a new browser without the session cookie can still
	// observe and resume the theme step without being trapped.
	anon := &updateTestClient{t: t, srv: srv}
	again := fetchTestSetupStatus(t, anon)
	if again.Initialized || again.Stage != config.StageTheme || !again.AdminExists || again.Steps[3].Done {
		t.Fatalf("refreshed status = %+v", again)
	}
	if code, _, _ := anon.call(http.MethodGet, "/setup", nil); code != http.StatusOK {
		t.Fatalf("GET /setup while theme pending = %d, want 200", code)
	}
	if code, resp, _ := c.call(http.MethodPost, "/api/setup/complete", map[string]any{}); code != http.StatusConflict || setupTestErrorCode(resp) != "theme_required" {
		t.Fatalf("complete without theme = %d %+v", code, resp.Error)
	}
	if st := fetchTestSetupStatus(t, anon); st.Initialized || st.Stage != config.StageTheme {
		t.Fatalf("failed complete changed status: %+v", st)
	}
	if code, _, _ := anon.call(http.MethodGet, "/setup", nil); code != http.StatusOK {
		t.Fatalf("GET /setup after rejected complete = %d, want 200", code)
	}
}

func TestSetupPresetThemeSkipsThemeStep(t *testing.T) {
	srv, c, themesDir := newSetupThemeTestServer(t, setupThemeServerOpts{
		themes: map[string]map[string]string{
			"folio": updateTestThemeFiles("1.0.0", "PRESET-THEME-MARKER", "usxs/mote-theme-folio"),
		},
	})

	initial := fetchTestSetupStatus(t, c)
	if initial.Stage != config.StageSite || !initial.Theme.Available || initial.Theme.Active != "folio" || !initial.Steps[3].Done {
		t.Fatalf("preset theme initial status = %+v", initial)
	}
	setupDeferredAdmin(t, c)
	status := fetchTestSetupStatus(t, c)
	if status.Stage != config.StageTheme || !status.Theme.Available || !status.Steps[3].Done || status.Initialized {
		t.Fatalf("preset theme pending status = %+v", status)
	}
	code, resp, _ := c.call(http.MethodPost, "/api/setup/complete", map[string]any{})
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("complete with preset theme = %d %+v", code, resp.Error)
	}
	var completed struct {
		Initialized  bool   `json:"initialized"`
		ThemeSkipped bool   `json:"theme_skipped"`
		Redirect     string `json:"redirect"`
	}
	_ = json.Unmarshal(resp.Data, &completed)
	if !completed.Initialized || completed.ThemeSkipped || completed.Redirect != "/" {
		t.Fatalf("complete with preset theme = %+v", completed)
	}
	if entries := listDirEntries(t, themesDir); len(entries) != 1 || entries[0] != "folio" {
		t.Fatalf("preset themes dir = %v", entries)
	}
	if code, body := fetchPublic(t, srv, "/"); code != http.StatusOK || !strings.Contains(string(body), "PRESET-THEME-MARKER") {
		t.Fatalf("preset theme public home = %d", code)
	}
}

func TestSetupOfficialThemeInstallRetryComplete(t *testing.T) {
	srv, c, themesDir := newSetupThemeTestServer(t, setupThemeServerOpts{})
	setupDeferredAdmin(t, c)

	gh, fail, readPaths := makeOfficialThemeFixture(t, "OFFICIAL-THEME-MARKER")
	defer gh.Close()
	fail.Store(true)
	srv.themeAPIBase = gh.URL
	srv.themeHTTPClient = gh.Client()

	code, resp, _ := c.call(http.MethodPost, "/api/setup/theme/official?url=https://evil.example/theme.zip&repo=evil", nil)
	if code != http.StatusBadGateway || setupTestErrorCode(resp) != "theme_install_failed" || resp.Error == nil || !strings.Contains(resp.Error.Message, "下载官方主题失败") {
		t.Fatalf("failed official install = %d %+v", code, resp.Error)
	}
	if entries := listDirEntries(t, themesDir); len(entries) != 0 {
		t.Fatalf("failed install left theme files: %v", entries)
	}
	if st := fetchTestSetupStatus(t, c); st.Initialized || st.Stage != config.StageTheme || st.Theme.Available {
		t.Fatalf("status after failed install = %+v", st)
	}
	if code, _, _ := c.call(http.MethodGet, "/setup", nil); code != http.StatusOK {
		t.Fatalf("GET /setup after failed install = %d, want 200", code)
	}

	fail.Store(false)
	code, resp, _ = c.call(http.MethodPost, "/api/setup/theme/official?url=https://evil.example/theme.zip&repo=evil", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("official install retry = %d %+v", code, resp.Error)
	}
	var installed struct {
		Theme     struct{ ID string } `json:"theme"`
		Activated bool                `json:"activated"`
		Active    string              `json:"active"`
		Status    testSetupStatus     `json:"status"`
	}
	if err := json.Unmarshal(resp.Data, &installed); err != nil {
		t.Fatalf("decode official install: %v", err)
	}
	if installed.Theme.ID != "folio" || !installed.Activated || installed.Active != "folio" || !installed.Status.Theme.Available || installed.Status.Initialized {
		t.Fatalf("official install result = %+v", installed)
	}
	assertOnlyOfficialPaths(t, readPaths())
	if entries := listDirEntries(t, themesDir); len(entries) != 1 || entries[0] != "folio" {
		t.Fatalf("themes dir after install = %v", entries)
	}
	code, resp, _ = c.call(http.MethodPost, "/api/setup/complete", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("complete = %d %+v", code, resp.Error)
	}
	var completed struct {
		Initialized  bool            `json:"initialized"`
		ThemeSkipped bool            `json:"theme_skipped"`
		Redirect     string          `json:"redirect"`
		Status       testSetupStatus `json:"status"`
	}
	if err := json.Unmarshal(resp.Data, &completed); err != nil {
		t.Fatalf("decode complete: %v", err)
	}
	if !completed.Initialized || completed.ThemeSkipped || completed.Redirect != "/" || !completed.Status.Initialized {
		t.Fatalf("complete result = %+v", completed)
	}
	if code, _, _ := c.call(http.MethodGet, "/setup", nil); code != http.StatusNotFound {
		t.Fatalf("GET /setup after complete = %d, want 404", code)
	}
	if code, body := fetchPublic(t, srv, "/"); code != http.StatusOK || !strings.Contains(string(body), "OFFICIAL-THEME-MARKER") {
		t.Fatalf("public home after complete = %d", code)
	}
	if code, resp, _ := c.call(http.MethodPost, "/api/setup/theme/official", nil); code != http.StatusConflict || setupTestErrorCode(resp) != "already_initialized" {
		t.Fatalf("official after init = %d %+v", code, resp.Error)
	}
	if st := fetchTestSetupStatus(t, &updateTestClient{t: t, srv: srv}); !st.Initialized || st.Stage != config.StageDone {
		t.Fatalf("final status = %+v", st)
	}
}

func TestSetupThemeEndpointsRequireSetupTokenAndStage(t *testing.T) {
	const token = "setup-token-123"
	srv, _, themesDir := newSetupThemeTestServer(t, setupThemeServerOpts{setupToken: token})
	validZip := setupTestThemeZip(t, "starter", "STARTER")
	site := map[string]string{"name": "Mote Test", "description": "testing", "site_url": "https://blog.example.com"}
	db := map[string]string{"driver": "sqlite"}
	admin := map[string]any{"username": "tester", "password": "very-secret-123", "defer_completion": true}

	if code, resp := doTestThemeUpload(t, srv, "/api/setup/theme/upload", "starter.zip", validZip, nil, ""); code != http.StatusUnauthorized || setupTestErrorCode(resp) != "setup_token_required" {
		t.Fatalf("upload without token = %d %+v", code, resp.Error)
	}
	if code, resp, _ := doTestJSONRequest(t, srv, http.MethodPost, "/api/setup/theme/official", nil, nil, "http://blog.example.com", ""); code != http.StatusUnauthorized || setupTestErrorCode(resp) != "setup_token_required" {
		t.Fatalf("official without token = %d %+v", code, resp.Error)
	}
	if code, resp := doTestThemeUpload(t, srv, "/api/setup/theme/upload", "starter.zip", validZip, nil, token); code != http.StatusConflict || setupTestErrorCode(resp) != "setup_stage_invalid" {
		t.Fatalf("upload with token before stages = %d %+v", code, resp.Error)
	}
	if code, resp, _ := doTestJSONRequest(t, srv, http.MethodPost, "/api/setup/theme/official", nil, nil, "http://blog.example.com", token); code != http.StatusConflict || setupTestErrorCode(resp) != "setup_stage_invalid" {
		t.Fatalf("official with token before stages = %d %+v", code, resp.Error)
	}

	var cookie *http.Cookie
	for _, step := range []struct {
		path string
		body any
	}{
		{"/api/setup/site", site},
		{"/api/setup/database", db},
		{"/api/setup/admin", admin},
	} {
		code, resp, ck := doTestJSONRequest(t, srv, http.MethodPost, step.path, step.body, cookie, "http://blog.example.com", token)
		if code != http.StatusOK && code != http.StatusCreated {
			t.Fatalf("%s with token = %d %+v", step.path, code, resp.Error)
		}
		if ck != nil {
			cookie = ck
		}
	}
	if code, resp := doTestThemeUpload(t, srv, "/api/setup/theme/upload", "starter.zip", validZip, cookie, ""); code != http.StatusUnauthorized || setupTestErrorCode(resp) != "setup_token_required" {
		t.Fatalf("upload in theme stage without token = %d %+v", code, resp.Error)
	}
	if code, resp := doTestThemeUpload(t, srv, "/api/setup/theme/upload", "starter.zip", validZip, cookie, token); code != http.StatusCreated || !resp.OK {
		t.Fatalf("upload in theme stage with token = %d %+v", code, resp.Error)
	}
	if entries := listDirEntries(t, themesDir); len(entries) != 1 || entries[0] != "starter" {
		t.Fatalf("themes dir = %v", entries)
	}
}

func TestSetupThemeUploadValidationAndActivation(t *testing.T) {
	srv, c, themesDir := newSetupThemeTestServer(t, setupThemeServerOpts{adminPath: "/console"})
	setupDeferredAdmin(t, c)

	checkClean := func(label string) {
		t.Helper()
		if entries := listDirEntries(t, themesDir); len(entries) != 0 {
			t.Fatalf("%s left theme files: %v", label, entries)
		}
		if st := fetchTestSetupStatus(t, c); st.Initialized || st.Stage != config.StageTheme || st.Theme.Available {
			t.Fatalf("%s changed status: %+v", label, st)
		}
		if code, _, _ := c.call(http.MethodGet, "/setup", nil); code != http.StatusOK {
			t.Fatalf("GET /setup after %s = %d, want 200", label, code)
		}
	}

	if code, resp := doTestThemeUpload(t, srv, "/api/setup/theme/upload", "broken.zip", []byte("not a zip"), c.cookie, ""); code != http.StatusBadRequest || setupTestErrorCode(resp) != "theme_invalid" {
		t.Fatalf("corrupt zip = %d %+v", code, resp.Error)
	}
	checkClean("corrupt zip")

	slipZip := updateTestZip(t, map[string]string{
		"theme.json": `{"id":"slip","name":"Slip","version":"1.0.0"}`,
		"index.html": `<!doctype html><html><body><main id="main">SLIP</main></body></html>`,
		"../escaped": "escaped",
	})
	if code, resp := doTestThemeUpload(t, srv, "/api/setup/theme/upload", "slip.zip", slipZip, c.cookie, ""); code != http.StatusBadRequest || setupTestErrorCode(resp) != "theme_invalid" {
		t.Fatalf("zip slip = %d %+v", code, resp.Error)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(themesDir), "escaped")); !os.IsNotExist(err) {
		t.Fatalf("zip slip wrote outside themes dir (err=%v)", err)
	}
	checkClean("zip slip")

	symlinkZip := setupTestZipWithSymlink(t)
	if code, resp := doTestThemeUpload(t, srv, "/api/setup/theme/upload", "symlink.zip", symlinkZip, c.cookie, ""); code != http.StatusBadRequest || setupTestErrorCode(resp) != "theme_invalid" {
		t.Fatalf("symlink zip = %d %+v", code, resp.Error)
	}
	checkClean("symlink zip")

	validZip := setupTestThemeZip(t, "starter", "LOCAL-THEME-MARKER")
	if code, resp := doTestThemeUpload(t, srv, "/api/setup/theme/upload", "starter.tar", validZip, c.cookie, ""); code != http.StatusBadRequest || setupTestErrorCode(resp) != "theme_invalid" {
		t.Fatalf("non-zip filename = %d %+v", code, resp.Error)
	}
	checkClean("non-zip filename")

	oversize := bytes.Repeat([]byte{'x'}, themes.MaxThemeUpload+1)
	if code, resp := doTestThemeUpload(t, srv, "/api/setup/theme/upload", "big.zip", oversize, c.cookie, ""); code != http.StatusRequestEntityTooLarge || setupTestErrorCode(resp) != "theme_too_large" {
		t.Fatalf("oversize zip = %d %+v", code, resp.Error)
	}
	checkClean("oversize zip")

	code, resp := doTestThemeUpload(t, srv, "/api/setup/theme/upload", "starter.zip", validZip, c.cookie, "")
	if code != http.StatusCreated || !resp.OK {
		t.Fatalf("valid upload = %d %+v", code, resp.Error)
	}
	var uploaded struct {
		Theme     struct{ ID string } `json:"theme"`
		Replaced  bool                `json:"replaced"`
		Activated bool                `json:"activated"`
		Active    string              `json:"active"`
		Status    testSetupStatus     `json:"status"`
	}
	if err := json.Unmarshal(resp.Data, &uploaded); err != nil {
		t.Fatalf("decode upload: %v", err)
	}
	if uploaded.Theme.ID != "starter" || uploaded.Replaced || !uploaded.Activated || uploaded.Active != "starter" || !uploaded.Status.Theme.Available || uploaded.Status.Initialized {
		t.Fatalf("upload result = %+v", uploaded)
	}
	if entries := listDirEntries(t, themesDir); len(entries) != 1 || entries[0] != "starter" {
		t.Fatalf("themes dir after upload = %v", entries)
	}
	code, resp, _ = c.call(http.MethodPost, "/api/setup/complete", map[string]any{"skip_theme": false})
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("complete after upload = %d %+v", code, resp.Error)
	}
	var completed struct {
		Initialized  bool   `json:"initialized"`
		ThemeSkipped bool   `json:"theme_skipped"`
		Redirect     string `json:"redirect"`
	}
	_ = json.Unmarshal(resp.Data, &completed)
	if !completed.Initialized || completed.ThemeSkipped || completed.Redirect != "/" {
		t.Fatalf("complete after upload = %+v", completed)
	}
	if code, _, _ := c.call(http.MethodGet, "/setup", nil); code != http.StatusNotFound {
		t.Fatalf("GET /setup after upload complete = %d, want 404", code)
	}
	if code, body := fetchPublic(t, srv, "/"); code != http.StatusOK || !strings.Contains(string(body), "LOCAL-THEME-MARKER") {
		t.Fatalf("public home after upload complete = %d", code)
	}
}

func TestSetupSkipThemeRedirectsToAdminThemesAnd503GuidesUserLocalized(t *testing.T) {
	for _, tc := range []struct {
		name     string
		language string
		want     []string
		notWant  string
	}{
		{
			name:     "zh",
			language: "zh-CN",
			want:     []string{"站点暂不可用", "尚未安装或启用任何主题", "管理后台 → 系统 → 主题管理", "安装官方主题或上传主题包"},
			notWant:  "/console",
		},
		{
			name:     "en",
			language: "en",
			want:     []string{"Site unavailable", "No theme is installed or enabled", "System → Themes", "install the official theme or upload a theme package"},
			notWant:  "/console",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, c, themesDir := newSetupThemeTestServer(t, setupThemeServerOpts{adminPath: "/console"})
			if code, resp, _ := c.call(http.MethodPost, "/api/setup/site", map[string]string{
				"name": "Mote Test", "description": "testing", "site_url": "https://blog.example.com", "language": tc.language,
			}); code != http.StatusOK || !resp.OK {
				t.Fatalf("site = %d %+v", code, resp.Error)
			}
			if code, resp, _ := c.call(http.MethodPost, "/api/setup/database", map[string]string{"driver": "sqlite"}); code != http.StatusOK || !resp.OK {
				t.Fatalf("database = %d %+v", code, resp.Error)
			}
			setupTestAdmin(t, c, true)

			// The theme step must not default to "done" merely because the
			// user wants to skip: before completion the public site keeps
			// redirecting to the setup wizard.
			if code, _ := fetchPublic(t, srv, "/"); code != http.StatusFound {
				t.Fatalf("public before completion = %d, want 302 to /setup", code)
			}
			code, resp, _ := c.call(http.MethodPost, "/api/setup/complete", map[string]any{"skip_theme": true})
			if code != http.StatusOK || !resp.OK {
				t.Fatalf("skip complete = %d %+v", code, resp.Error)
			}
			var completed struct {
				Initialized  bool            `json:"initialized"`
				ThemeSkipped bool            `json:"theme_skipped"`
				Redirect     string          `json:"redirect"`
				Status       testSetupStatus `json:"status"`
			}
			if err := json.Unmarshal(resp.Data, &completed); err != nil {
				t.Fatalf("decode complete: %v", err)
			}
			if !completed.Initialized || !completed.ThemeSkipped || completed.Redirect != "/console/#/themes" || completed.Status.Theme.Available {
				t.Fatalf("skip complete result = %+v", completed)
			}
			if entries := listDirEntries(t, themesDir); len(entries) != 0 {
				t.Fatalf("skip left theme files: %v", entries)
			}
			if code, _, _ := c.call(http.MethodGet, "/setup", nil); code != http.StatusNotFound {
				t.Fatalf("GET /setup after skip complete = %d, want 404", code)
			}
			code, body := fetchPublic(t, srv, "/")
			if code != http.StatusServiceUnavailable {
				t.Fatalf("public after skip complete = %d, want 503", code)
			}
			text := string(body)
			for _, want := range tc.want {
				if !strings.Contains(text, want) {
					t.Errorf("503 body missing %q: %s", want, text)
				}
			}
			if strings.Contains(text, tc.notWant) {
				t.Fatalf("503 body leaked admin path %q", tc.notWant)
			}
		})
	}
}

func TestSetupAdminLegacyCallStillCompletesImmediately(t *testing.T) {
	srv, c, _ := newSetupThemeTestServer(t, setupThemeServerOpts{adminPath: "/console"})
	setupTestSiteAndDatabase(t, c)
	resp := setupTestAdmin(t, c, false)
	var adminResp struct {
		Redirect string          `json:"redirect"`
		Status   testSetupStatus `json:"status"`
	}
	if err := json.Unmarshal(resp.Data, &adminResp); err != nil {
		t.Fatalf("decode admin response: %v", err)
	}
	if adminResp.Redirect != "/console/" || !adminResp.Status.Initialized || adminResp.Status.Stage != config.StageDone {
		t.Fatalf("legacy admin response = %+v", adminResp)
	}
	if code, _, _ := c.call(http.MethodGet, "/setup", nil); code != http.StatusNotFound {
		t.Fatalf("GET /setup after legacy init = %d, want 404", code)
	}
	if code, resp, _ := c.call(http.MethodPost, "/api/setup/complete", map[string]any{}); code != http.StatusConflict || setupTestErrorCode(resp) != "already_initialized" {
		t.Fatalf("complete after legacy init = %d %+v", code, resp.Error)
	}
	if code, resp := doTestThemeUpload(t, srv, "/api/setup/theme/upload", "starter.zip", setupTestThemeZip(t, "starter", "X"), c.cookie, ""); code != http.StatusConflict || setupTestErrorCode(resp) != "already_initialized" {
		t.Fatalf("upload after legacy init = %d %+v", code, resp.Error)
	}
	if code, body := fetchPublic(t, srv, "/"); code != http.StatusServiceUnavailable || !strings.Contains(string(body), "系统 → 主题管理") {
		t.Fatalf("legacy no-theme home = %d, want guided 503", code)
	}
}

func TestAdminThemeInstallOfficialAuthCSRFAndFixedSource(t *testing.T) {
	srv, c, themesDir := newSetupThemeTestServer(t, setupThemeServerOpts{})
	setupTestSiteAndDatabase(t, c)
	setupTestAdmin(t, c, false)

	gh, fail, readPaths := makeOfficialThemeFixture(t, "ADMIN-OFFICIAL-MARKER")
	defer gh.Close()
	srv.themeAPIBase = gh.URL
	srv.themeHTTPClient = gh.Client()

	anon := &updateTestClient{t: t, srv: srv}
	if code, resp, _ := anon.call(http.MethodPost, "/api/admin/themes/install-official", nil); code != http.StatusUnauthorized || setupTestErrorCode(resp) != "unauthorized" {
		t.Fatalf("unauthorized install-official = %d %+v", code, resp.Error)
	}
	if code, resp, _ := doTestJSONRequest(t, srv, http.MethodPost, "/api/admin/themes/install-official", map[string]any{"url": "https://evil.example/x.zip"}, c.cookie, "https://evil.example", ""); code != http.StatusForbidden || setupTestErrorCode(resp) != "csrf" {
		t.Fatalf("csrf install-official = %d %+v", code, resp.Error)
	}
	if paths := readPaths(); len(paths) != 0 {
		t.Fatalf("blocked requests contacted outbound source: %v", paths)
	}

	fail.Store(true)
	if code, resp, _ := c.call(http.MethodPost, "/api/admin/themes/install-official", nil); code != http.StatusBadGateway || setupTestErrorCode(resp) != "theme_install_failed" {
		t.Fatalf("failed admin official install = %d %+v", code, resp.Error)
	}
	if entries := listDirEntries(t, themesDir); len(entries) != 0 {
		t.Fatalf("failed admin install left theme files: %v", entries)
	}

	fail.Store(false)
	// Query parameters and request bodies must never redirect the fixed
	// official source to an arbitrary URL or repository.
	code, resp, _ := c.call(http.MethodPost, "/api/admin/themes/install-official?url=https://evil.example/x.zip&repository=evil", map[string]any{"url": "https://evil.example/x.zip"})
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("admin official retry = %d %+v", code, resp.Error)
	}
	var installed struct {
		Theme     struct{ ID string } `json:"theme"`
		Activated bool                `json:"activated"`
		Active    string              `json:"active"`
	}
	if err := json.Unmarshal(resp.Data, &installed); err != nil {
		t.Fatalf("decode admin official: %v", err)
	}
	if installed.Theme.ID != "folio" || !installed.Activated || installed.Active != "folio" {
		t.Fatalf("admin official result = %+v", installed)
	}
	assertOnlyOfficialPaths(t, readPaths())

	code, resp, _ = c.call(http.MethodGet, "/api/admin/themes", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("themes list = %d %+v", code, resp.Error)
	}
	var list struct {
		Themes []struct{ ID string } `json:"themes"`
		Active string                `json:"active"`
	}
	if err := json.Unmarshal(resp.Data, &list); err != nil {
		t.Fatalf("decode themes list: %v", err)
	}
	if list.Active != "folio" || len(list.Themes) != 1 || list.Themes[0].ID != "folio" {
		t.Fatalf("themes list after admin install = %+v", list)
	}
	if code, body := fetchPublic(t, srv, "/"); code != http.StatusOK || !strings.Contains(string(body), "ADMIN-OFFICIAL-MARKER") {
		t.Fatalf("public home after admin install = %d", code)
	}
}

func TestAdminThemeInstallOfficialPreservesExistingActiveTheme(t *testing.T) {
	plainFiles := map[string]string{
		"theme.json": `{"id":"plain","name":"Plain","version":"1.0.0"}`,
		"index.html": `<!doctype html><html><head><!--seo:start--><title>Plain</title><!--seo:end--></head><body><header class="theme-version">PLAIN</header><main id="main"></main></body></html>`,
	}
	srv, c, themesDir := newSetupThemeTestServer(t, setupThemeServerOpts{
		themes: map[string]map[string]string{"plain": plainFiles},
	})
	setupTestSiteAndDatabase(t, c)
	setupTestAdmin(t, c, false)
	if code, resp, _ := c.call(http.MethodPost, "/api/admin/themes/plain/activate", nil); code != http.StatusOK || !resp.OK {
		t.Fatalf("activate preset plain theme = %d %+v", code, resp.Error)
	}
	if st := fetchTestSetupStatus(t, c); !st.Theme.Available || st.Theme.Active != "plain" {
		t.Fatalf("preset theme status = %+v", st)
	}

	gh, _, _ := makeOfficialThemeFixture(t, "PRESERVED-OFFICIAL")
	defer gh.Close()
	srv.themeAPIBase = gh.URL
	srv.themeHTTPClient = gh.Client()

	code, resp, _ := c.call(http.MethodPost, "/api/admin/themes/install-official", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("install official with active theme = %d %+v", code, resp.Error)
	}
	var installed struct {
		Theme     struct{ ID string } `json:"theme"`
		Activated bool                `json:"activated"`
		Active    string              `json:"active"`
	}
	if err := json.Unmarshal(resp.Data, &installed); err != nil {
		t.Fatalf("decode install: %v", err)
	}
	if installed.Theme.ID != "folio" || installed.Activated || installed.Active != "plain" {
		t.Fatalf("install with existing active = %+v", installed)
	}
	if entries := listDirEntries(t, themesDir); len(entries) != 2 {
		t.Fatalf("themes dir = %v, want plain+folio", entries)
	}
	if code, body := fetchPublic(t, srv, "/"); code != http.StatusOK || !strings.Contains(string(body), "PLAIN") {
		t.Fatalf("public home preserved theme = %d", code)
	}
}

func TestAdminThemeInstallOfficialDemoReadOnly(t *testing.T) {
	srv, c, _ := newSetupThemeTestServer(t, setupThemeServerOpts{demo: true})
	setupTestSiteAndDatabase(t, c)
	setupTestAdmin(t, c, false)

	gh, _, _ := makeOfficialThemeFixture(t, "DEMO")
	defer gh.Close()
	srv.themeAPIBase = gh.URL
	srv.themeHTTPClient = gh.Client()

	code, resp, _ := c.call(http.MethodPost, "/api/admin/themes/install-official", nil)
	if code != http.StatusForbidden || setupTestErrorCode(resp) != "demo_restricted" {
		t.Fatalf("demo install-official = %d %+v", code, resp.Error)
	}
}

func TestSetupThemeMutationsRequireAdminSessionAndCSRF(t *testing.T) {
	srv, c, themesDir := newSetupThemeTestServer(t, setupThemeServerOpts{})
	srv.setupLimiter = newRateLimiter(100, 100)
	setupDeferredAdmin(t, c)
	validZip := setupTestThemeZip(t, "starter", "LOCAL-THEME-MARKER")

	anon := &updateTestClient{t: t, srv: srv}
	if code, resp, _ := anon.call(http.MethodPost, "/api/setup/theme/official", nil); code != http.StatusUnauthorized || setupTestErrorCode(resp) != "unauthorized" {
		t.Fatalf("anonymous official install = %d %+v", code, resp.Error)
	}
	if code, resp := doTestThemeUpload(t, srv, "/api/setup/theme/upload", "starter.zip", validZip, nil, ""); code != http.StatusUnauthorized || setupTestErrorCode(resp) != "unauthorized" {
		t.Fatalf("anonymous upload = %d %+v", code, resp.Error)
	}
	if code, resp, _ := anon.call(http.MethodPost, "/api/setup/complete", map[string]any{"skip_theme": true}); code != http.StatusUnauthorized || setupTestErrorCode(resp) != "unauthorized" {
		t.Fatalf("anonymous complete = %d %+v", code, resp.Error)
	}
	if st := fetchTestSetupStatus(t, c); st.Initialized || st.Stage != config.StageTheme || len(listDirEntries(t, themesDir)) != 0 {
		t.Fatalf("anonymous mutation changed setup state: %+v themes=%v", st, listDirEntries(t, themesDir))
	}

	if code, resp, _ := doTestJSONRequest(t, srv, http.MethodPost, "/api/setup/theme/official", nil, c.cookie, "https://evil.example", ""); code != http.StatusForbidden || setupTestErrorCode(resp) != "csrf" {
		t.Fatalf("cross-origin official install = %d %+v", code, resp.Error)
	}
	if code, resp := doTestThemeUploadWithOrigin(t, srv, "/api/setup/theme/upload", "starter.zip", validZip, c.cookie, "", "https://evil.example"); code != http.StatusForbidden || setupTestErrorCode(resp) != "csrf" {
		t.Fatalf("cross-origin upload = %d %+v", code, resp.Error)
	}
	if code, resp, _ := doTestJSONRequest(t, srv, http.MethodPost, "/api/setup/complete", map[string]any{"skip_theme": true}, c.cookie, "https://evil.example", ""); code != http.StatusForbidden || setupTestErrorCode(resp) != "csrf" {
		t.Fatalf("cross-origin complete = %d %+v", code, resp.Error)
	}
	if st := fetchTestSetupStatus(t, c); st.Initialized || len(listDirEntries(t, themesDir)) != 0 {
		t.Fatalf("cross-origin mutation changed setup state: %+v themes=%v", st, listDirEntries(t, themesDir))
	}

	// Losing the setup cookie must not trap the operator: signing in with the
	// administrator credentials created in step 3 restores the session and
	// lets the theme step finish.
	code, resp, loginCookie := doTestJSONRequest(t, srv, http.MethodPost, "/api/auth/login", map[string]string{
		"username": "tester", "password": "very-secret-123",
	}, nil, "http://blog.example.com", "")
	if code != http.StatusOK || !resp.OK || loginCookie == nil {
		t.Fatalf("admin login recovery = %d %+v cookie=%v", code, resp.Error, loginCookie)
	}
	if code, resp := doTestThemeUpload(t, srv, "/api/setup/theme/upload", "starter.zip", validZip, loginCookie, ""); code != http.StatusCreated || !resp.OK {
		t.Fatalf("upload after login recovery = %d %+v", code, resp.Error)
	}
	code, resp, _ = doTestJSONRequest(t, srv, http.MethodPost, "/api/setup/complete", map[string]any{"skip_theme": false}, loginCookie, "http://blog.example.com", "")
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("complete after login recovery = %d %+v", code, resp.Error)
	}
	if st := fetchTestSetupStatus(t, c); !st.Initialized || st.Stage != config.StageDone {
		t.Fatalf("status after recovered completion = %+v", st)
	}
}

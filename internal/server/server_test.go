package server_test

import (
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
	"github.com/usxs/mote/internal/server"
)

type response struct {
	OK    bool            `json:"ok"`
	Data  json.RawMessage `json:"data"`
	Meta  json.RawMessage `json:"meta"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type client struct {
	t      *testing.T
	srv    *server.Server
	cookie *http.Cookie
	last   http.Header
}

func (c *client) lastHeader(name string) string {
	if c.last == nil {
		return ""
	}
	return c.last.Get(name)
}

func newTestServer(t *testing.T) *server.Server {
	t.Helper()
	return newTestServerAt(t, "")
}

func newTestServerAt(t *testing.T, adminPath string) *server.Server {
	t.Helper()
	return newTestServerWithDemo(t, adminPath, false)
}

const testThemeIndexHTML = `<!doctype html>
<html lang="zh-CN" data-seo-lang>
<head>
  <meta charset="utf-8">
  <!--seo:start-->
  <title>博客</title>
  <!--seo:end-->
  <link rel="stylesheet" href="/assets/style.css">
</head>
<body>
<header>
  <a class="brand" href="/">
    <span class="brand-logo" id="brand-logo"{{MOTE_BRAND_LOGO_ATTR}}>
      <img id="brand-logo-img" src="{{MOTE_BRAND_LOGO_URL}}" alt="{{MOTE_SITE_TITLE}}" width="36" height="36">
    </span>
    <span class="brand-mark" id="brand-mark" aria-hidden="true"{{MOTE_BRAND_MARK_ATTR}}>{{MOTE_SITE_MARK}}</span>
    <span class="brand-name" id="brand-name">{{MOTE_SITE_TITLE}}</span>
    <span class="brand-tagline" id="brand-tagline">{{MOTE_SITE_DESCRIPTION}}</span>
  </a>
</header>
<main id="main"></main>
<footer>
  <span class="footer-logo" id="footer-logo"{{MOTE_BRAND_LOGO_ATTR}}>
    <img id="footer-logo-img" src="{{MOTE_BRAND_LOGO_URL}}" alt="" width="30" height="30">
  </span>
  <span class="footer-mark" id="footer-mark" aria-hidden="true"{{MOTE_BRAND_MARK_ATTR}}>{{MOTE_SITE_MARK}}</span>
  <span id="footer-name">{{MOTE_SITE_TITLE}}</span>
  <p class="footer-desc" id="footer-desc">{{MOTE_SITE_DESCRIPTION}}</p>
  <section class="footer-newsletter" id="footer-newsletter"{{MOTE_NEWSLETTER_FORM_ATTR}}></section>
</footer>
<script src="/assets/app.js"></script>
</body>
</html>`

const testThemeErrorHTML = `<!doctype html>
<html lang="zh-CN" data-seo-lang>
<head>
  <!--seo:start--><title>fallback</title><!--seo:end-->
</head>
<body>
<header>
  <span class="brand-logo" id="brand-logo"{{MOTE_BRAND_LOGO_ATTR}}>
    <img id="brand-logo-img" src="{{MOTE_BRAND_LOGO_URL}}" alt="{{MOTE_SITE_TITLE}}">
  </span>
  <span class="brand-mark" id="brand-mark" aria-hidden="true"{{MOTE_BRAND_MARK_ATTR}}>{{MOTE_SITE_MARK}}</span>
</header>
<main id="main">
  <a class="state-brand" href="/">
    <img class="state-brand-logo" src="{{MOTE_BRAND_LOGO_URL}}" alt=""{{MOTE_BRAND_LOGO_ATTR}}>
    <span class="state-brand-mark" aria-hidden="true"{{MOTE_BRAND_MARK_ATTR}}>{{MOTE_SITE_MARK}}</span>
  </a>
  <p>HTTP {{MOTE_ERROR_CODE}} {{MOTE_ERROR_TITLE}} {{MOTE_ERROR_MESSAGE}}</p>
</main>
</body>
</html>`

const testThemeHeroHTML = `<section class="home-hero" id="home-hero" aria-label="站点介绍">
  <a class="home-hero-logo{{MOTE_HERO_LOGO_CLASS}}" href="#home-posts" aria-label="查看文章列表">{{MOTE_HERO_LOGO_CONTENT}}</a>
  <h1 class="home-hero-title">{{MOTE_SITE_TITLE}}</h1>
  <p class="home-hero-tagline"{{MOTE_SITE_DESCRIPTION_ATTR}}>{{MOTE_SITE_DESCRIPTION}}</p>
  <a class="home-hero-scroll" href="#home-posts">向下滚动阅读</a>
</section>`

const testThemeMetadata = `{
  "id": "folio",
  "name": "Mote Folio",
  "version": "1.0.0",
  "author": "Mote Test",
  "repository": "usxs/mote-theme-folio",
  "release_asset": "folio.zip",
  "hero": {"template": "hero.html", "setting": "hero_enabled"},
  "settings": [{
    "key": "hero",
    "label": "Hero",
    "fields": [{
      "key": "hero_enabled", "label": "Enable hero", "type": "boolean", "default": true
    }]
  }]
}`

func seedTestTheme(t *testing.T, themesDir string) {
	t.Helper()
	dir := filepath.Join(themesDir, "folio")
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"theme.json":       testThemeMetadata,
		"index.html":       testThemeIndexHTML,
		"error.html":       testThemeErrorHTML,
		"hero.html":        testThemeHeroHTML,
		"assets/app.js":    "console.log(1)",
		"assets/style.css": "body{}",
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(data), 0o644); err != nil {
			t.Fatalf("write fixture theme %s: %v", name, err)
		}
	}
}

func newTestServerWithDemo(t *testing.T, adminPath string, demo bool) *server.Server {
	t.Helper()
	t.Setenv("MOTE_DATA_DIR", t.TempDir())
	themesDir := t.TempDir()
	seedTestTheme(t, themesDir)
	t.Setenv("MOTE_THEMES_DIR", themesDir)
	t.Setenv("MOTE_LISTEN", "127.0.0.1:0")
	t.Setenv("MOTE_ADMIN_PATH", adminPath)
	if demo {
		t.Setenv("MOTE_DEMO", "1")
	} else {
		t.Setenv("MOTE_DEMO", "0")
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	adminFS := fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte(`<!doctype html><html><head>
<meta name="mote-admin-path" content="__MOTE_ADMIN_PATH__">
<link rel="stylesheet" href="__MOTE_ADMIN_PATH__/assets/admin.css">
</head><body>admin</body></html>`), Mode: 0o444},
		"assets/admin.css": &fstest.MapFile{Data: []byte("body{}"), Mode: 0o444},
		"assets/admin.js":  &fstest.MapFile{Data: []byte("console.log('admin')"), Mode: 0o444},
	}
	srv, err := server.New(server.Options{Config: cfg, AdminFS: adminFS})
	if err != nil {
		t.Fatalf("server: %v", err)
	}
	return srv
}

func (c *client) call(method, path, origin string, body any) (int, response, []byte) {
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
	if origin != "" {
		req.Header.Set("Origin", origin)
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
	c.last = rec.Header().Clone()
	var resp response
	raw := rec.Body.Bytes()
	if len(raw) > 0 && strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		_ = json.Unmarshal(raw, &resp)
	}
	return rec.Code, resp, raw
}

func TestFullSetupAndContentFlow(t *testing.T) {
	srv := newTestServer(t)
	c := &client{t: t, srv: srv}

	code, resp, _ := c.call(http.MethodGet, "/api/setup/status", "", nil)
	if code != 200 || !resp.OK {
		t.Fatalf("status: %d %s", code, resp.Error)
	}
	var status struct {
		Stage string `json:"stage"`
	}
	_ = json.Unmarshal(resp.Data, &status)
	if status.Stage != "site" {
		t.Fatalf("stage = %q", status.Stage)
	}

	// Uninitialised API is rejected with a clear code.
	if code, resp, _ := c.call(http.MethodGet, "/api/v1/posts", "", nil); code != 503 || resp.Error.Code != "setup_required" {
		t.Fatalf("uninitialised posts: %d %+v", code, resp.Error)
	}

	code, _, _ = c.call(http.MethodPost, "/api/setup/site", "http://blog.example.com", map[string]string{
		"name": "Mote Test", "description": "testing", "site_url": "https://blog.example.com",
	})
	if code != 200 {
		t.Fatalf("setup site: %d", code)
	}
	code, _, _ = c.call(http.MethodPost, "/api/setup/database", "http://blog.example.com", map[string]string{"driver": "sqlite"})
	if code != 200 {
		t.Fatalf("setup db: %d", code)
	}
	code, resp, _ = c.call(http.MethodPost, "/api/setup/admin", "http://blog.example.com", map[string]string{
		"username": "tester", "password": "very-secret-123",
	})
	if code != 201 {
		t.Fatalf("setup admin: %d %+v", code, resp.Error)
	}
	if c.cookie == nil {
		t.Fatal("expected session cookie after admin setup")
	}

	// The setup document is sealed after initialization, while the status
	// endpoint remains readable and the write endpoints reject setup writes.
	for _, path := range []string{"/setup", "/setup/"} {
		if rec := getPath(t, srv, path); rec.Code != http.StatusNotFound {
			t.Fatalf("%s after init = %d, want 404", path, rec.Code)
		}
	}
	if code, resp, _ := c.call(http.MethodGet, "/api/setup/status", "", nil); code != http.StatusOK || !resp.OK {
		t.Fatalf("status after init: %d %+v", code, resp.Error)
	}
	if code, resp, _ := c.call(http.MethodPost, "/api/setup/site", "http://blog.example.com", map[string]string{
		"name": "Again", "description": "again", "site_url": "https://blog.example.com",
	}); code != http.StatusConflict || resp.Error == nil || resp.Error.Code != "already_initialized" {
		t.Fatalf("setup write after init: %d %+v", code, resp.Error)
	}

	code, resp, _ = c.call(http.MethodGet, "/api/v1/site", "", nil)
	if code != 200 || !resp.OK {
		t.Fatalf("site: %d", code)
	}
	var site struct {
		Site struct {
			Title string `json:"title"`
		} `json:"site"`
	}
	_ = json.Unmarshal(resp.Data, &site)
	if site.Site.Title != "Mote Test" {
		t.Fatalf("site title = %q", site.Site.Title)
	}

	// Login with the password (independent of the setup cookie).
	login := &client{t: t, srv: srv}
	code, resp, _ = login.call(http.MethodPost, "/api/auth/login", "", map[string]string{
		"username": "tester", "password": "very-secret-123",
	})
	if code != 200 || login.cookie == nil {
		t.Fatalf("login: %d %+v", code, resp.Error)
	}
	c = login
	if code, resp, _ := c.call(http.MethodGet, "/api/auth/me", "", nil); code != 200 || !strings.Contains(string(resp.Data), `"authenticated":true`) {
		t.Fatalf("me: %d %s", code, resp.Data)
	}

	// Category + post.
	code, resp, _ = c.call(http.MethodPost, "/api/admin/categories", "http://blog.example.com", map[string]any{
		"name": "技术", "slug": "tech",
	})
	if code != 201 {
		t.Fatalf("create category: %d %+v", code, resp.Error)
	}
	var category struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(resp.Data, &category)

	code, resp, _ = c.call(http.MethodPost, "/api/admin/posts", "http://blog.example.com", map[string]any{
		"title": "Hello Mote", "slug": "hello-mote", "content": "# Hi\n\nBody text.",
		"status": "published", "category_id": category.ID, "tags": []string{"Go"},
	})
	if code != 201 {
		t.Fatalf("create post: %d %+v", code, resp.Error)
	}
	var post struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(resp.Data, &post)

	code, resp, _ = c.call(http.MethodGet, "/api/v1/posts/hello-mote", "", nil)
	if code != 200 {
		t.Fatalf("public post: %d %+v", code, resp.Error)
	}

	// The public export is raw JSON and includes list + detail shapes.
	code, _, snapshotBody := c.call(http.MethodGet, "/api/v1/snapshot", "", nil)
	if code != 200 {
		t.Fatalf("snapshot: %d %s", code, snapshotBody)
	}
	var snapshot struct {
		Version     int   `json:"version"`
		GeneratedAt int64 `json:"generated_at"`
		Site        struct {
			Site struct {
				Title string `json:"title"`
			} `json:"site"`
		} `json:"site"`
		Posts       []map[string]any `json:"posts"`
		PostDetails map[string]struct {
			Data struct {
				Title   string `json:"title"`
				Content string `json:"content"`
			} `json:"data"`
			Meta struct {
				CommentsEnabled bool `json:"comments_enabled"`
			} `json:"meta"`
		} `json:"post_details"`
	}
	if err := json.Unmarshal(snapshotBody, &snapshot); err != nil {
		t.Fatalf("snapshot decode: %v", err)
	}
	if snapshot.Version != 1 || snapshot.GeneratedAt <= 0 {
		t.Fatalf("snapshot header = %+v", snapshot)
	}
	if snapshot.Site.Site.Title != "Mote Test" || len(snapshot.Posts) != 1 {
		t.Fatalf("snapshot site/posts = %q/%d", snapshot.Site.Site.Title, len(snapshot.Posts))
	}
	detail, ok := snapshot.PostDetails["hello-mote"]
	if !ok || detail.Data.Title != "Hello Mote" || detail.Data.Content == "" || !detail.Meta.CommentsEnabled {
		t.Fatalf("snapshot post detail = %+v", detail)
	}

	// CSRF: cookie writes from another origin are refused.
	evil := &client{t: t, srv: srv, cookie: c.cookie}
	if code, _, _ := evil.call(http.MethodPost, "/api/admin/posts", "https://evil.example", map[string]any{
		"title": "evil", "content": "nope",
	}); code != http.StatusForbidden {
		t.Fatalf("csrf create = %d, want 403", code)
	}

	// Comment goes to moderation by default.
	code, resp, _ = c.call(http.MethodPost, "/api/v1/posts/hello-mote/comments", "", map[string]any{
		"name": "Alice", "content": "你好 Mote", "started_at": 1700000000,
	})
	if code != 201 || !strings.Contains(string(resp.Data), `"status":"pending"`) {
		t.Fatalf("comment: %d %s", code, resp.Data)
	}
	code, resp, _ = c.call(http.MethodGet, "/api/v1/posts/hello-mote/comments", "", nil)
	if code != 200 || strings.TrimSpace(string(resp.Data)) != "[]" {
		t.Fatalf("pending comment visible: %d %s", code, resp.Data)
	}
	code, resp, _ = c.call(http.MethodGet, "/api/admin/comments?status=pending", "", nil)
	if code != 200 {
		t.Fatalf("admin comments: %d %+v", code, resp.Error)
	}
	var comments struct {
		ID int64 `json:"id"`
	}
	var list []struct {
		ID   int64 `json:"id"`
		Post struct {
			ID int64 `json:"id"`
		} `json:"post"`
	}
	_ = json.Unmarshal(resp.Data, &list)
	if len(list) != 1 {
		t.Fatalf("pending list = %d", len(list))
	}
	comments.ID = list[0].ID
	code, _, _ = c.call(http.MethodPut, "/api/admin/comments/"+i64(comments.ID), "http://blog.example.com", map[string]string{"status": "approved"})
	if code != 200 {
		t.Fatalf("approve comment: %d", code)
	}
	code, resp, _ = c.call(http.MethodGet, "/api/v1/posts/hello-mote/comments", "", nil)
	if code != 200 || !strings.Contains(string(resp.Data), `"name":"Alice"`) {
		t.Fatalf("approved comment: %d %s", code, resp.Data)
	}

	// API keys: read scope can read admin data but not write.
	code, resp, _ = c.call(http.MethodPost, "/api/admin/api-keys", "http://blog.example.com", map[string]string{"name": "ci", "scope": "read"})
	if code != 201 {
		t.Fatalf("api key: %d %+v", code, resp.Error)
	}
	var keyResp struct {
		Key    string `json:"key"`
		APIKey struct {
			ID   int64  `json:"id"`
			Kind string `json:"kind"`
		} `json:"api_key"`
	}
	_ = json.Unmarshal(resp.Data, &keyResp)
	if !strings.HasPrefix(keyResp.Key, "msk_") {
		t.Fatalf("key = %q", keyResp.Key)
	}
	if keyResp.APIKey.ID == 0 || keyResp.APIKey.Kind != "api" {
		t.Fatalf("ordinary api key kind/id = %+v", keyResp.APIKey)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/admin/posts", nil)
	req.Host = "blog.example.com"
	req.Header.Set("X-API-Key", keyResp.Key)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("api key read = %d", rec.Code)
	}
	req = httptest.NewRequest(http.MethodDelete, "/api/admin/posts/"+i64(post.ID), nil)
	req.Host = "blog.example.com"
	req.Header.Set("X-API-Key", keyResp.Key)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("api key write = %d, want 403", rec.Code)
	}

	// Mobile binding: only a browser session may mint the write key and QR.
	code, resp, _ = c.call(http.MethodPost, "/api/admin/mobile/bind", "http://blog.example.com", nil)
	if code != 201 {
		t.Fatalf("mobile bind: %d %+v", code, resp.Error)
	}
	var mobile struct {
		URL       string `json:"url"`
		Key       string `json:"key"`
		QRContent string `json:"qr_content"`
		QRDataURL string `json:"qr_data_url"`
		Warning   string `json:"warning"`
		Notice    string `json:"notice"`
		APIKey    struct {
			ID    int64  `json:"id"`
			Name  string `json:"name"`
			Scope string `json:"scope"`
			Kind  string `json:"kind"`
		} `json:"api_key"`
	}
	_ = json.Unmarshal(resp.Data, &mobile)
	if mobile.URL != "https://blog.example.com" || mobile.APIKey.Scope != "write" || mobile.APIKey.Kind != "app" {
		t.Fatalf("mobile bind payload = %+v", mobile)
	}
	if !strings.HasPrefix(mobile.APIKey.Name, "App · ") {
		t.Fatalf("mobile bind key name = %q", mobile.APIKey.Name)
	}
	if !strings.HasPrefix(mobile.Key, "msk_") || !strings.HasPrefix(mobile.QRDataURL, "data:image/png;base64,") {
		t.Fatalf("mobile bind key/qr missing: %+v", mobile)
	}
	if !strings.Contains(mobile.Warning, "超级管理员") || !strings.Contains(mobile.Notice, "Mote App") {
		t.Fatalf("mobile bind warning/notice = %q / %q", mobile.Warning, mobile.Notice)
	}
	var qrPayload struct {
		URL string `json:"url"`
		Key string `json:"key"`
	}
	if err := json.Unmarshal([]byte(mobile.QRContent), &qrPayload); err != nil {
		t.Fatalf("qr content is not json: %v (%q)", err, mobile.QRContent)
	}
	if qrPayload.URL != mobile.URL || qrPayload.Key != mobile.Key {
		t.Fatalf("qr payload = %+v", qrPayload)
	}
	req = httptest.NewRequest(http.MethodPost, "/api/admin/mobile/bind", nil)
	req.Host = "blog.example.com"
	req.Header.Set("X-API-Key", mobile.Key)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "session_required") {
		t.Fatalf("api key mobile bind = %d %s", rec.Code, rec.Body.String())
	}

	// A successful authenticated request from the paired app records the
	// device description and source IP for the admin device list.
	t.Setenv("MOTE_TRUSTED_PROXIES", "192.0.2.1/32")
	req = httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	req.Host = "blog.example.com"
	req.Header.Set("X-API-Key", mobile.Key)
	req.Header.Set("X-Mote-Device", "iPhone17,3 (iOS 26.2)")
	req.Header.Set("X-Forwarded-For", "203.0.113.9")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("mobile key me = %d %s", rec.Code, rec.Body.String())
	}
	code, resp, _ = c.call(http.MethodGet, "/api/admin/api-keys", "", nil)
	if code != 200 {
		t.Fatalf("list keys: %d %+v", code, resp.Error)
	}
	type keyRow struct {
		ID             int64  `json:"id"`
		Name           string `json:"name"`
		LastUsedIP     string `json:"last_used_ip"`
		LastUsedDevice string `json:"last_used_device"`
	}
	var keys []keyRow
	if err := json.Unmarshal(resp.Data, &keys); err != nil {
		t.Fatalf("decode keys: %v", err)
	}
	for _, key := range keys {
		if key.ID == mobile.APIKey.ID {
			t.Fatalf("paired mobile key leaked into ordinary API key list: %+v", key)
		}
	}
	var normalFound bool
	for _, key := range keys {
		if key.ID == keyResp.APIKey.ID {
			normalFound = true
		}
	}
	if !normalFound {
		t.Fatalf("ordinary API key missing from list: %+v", keys)
	}

	code, resp, _ = c.call(http.MethodGet, "/api/admin/mobile/devices", "", nil)
	if code != 200 {
		t.Fatalf("list mobile devices: %d %+v", code, resp.Error)
	}
	var devices []keyRow
	if err := json.Unmarshal(resp.Data, &devices); err != nil {
		t.Fatalf("decode devices: %v", err)
	}
	var paired *keyRow
	for i := range devices {
		if devices[i].ID == mobile.APIKey.ID {
			paired = &devices[i]
			break
		}
	}
	if len(devices) != 1 || paired == nil || paired.LastUsedIP != "203.0.113.9" || paired.LastUsedDevice != "iPhone17,3 (iOS 26.2)" {
		t.Fatalf("paired device metadata = %+v (want id %d)", devices, mobile.APIKey.ID)
	}
	if paired.Name != mobile.APIKey.Name {
		t.Fatalf("paired device name = %q, want %q", paired.Name, mobile.APIKey.Name)
	}

	// Ordinary API keys and paired devices live in separate namespaces and
	// cannot be deleted through each other's endpoint.
	if code, resp, _ = c.call(http.MethodDelete, "/api/admin/api-keys/"+i64(mobile.APIKey.ID), "http://blog.example.com", nil); code != http.StatusNotFound || resp.Error == nil || resp.Error.Message != "API Key 不存在" {
		t.Fatalf("delete paired device via api-keys = %d %+v (want 404)", code, resp.Error)
	}
	if code, resp, _ = c.call(http.MethodDelete, "/api/admin/mobile/devices/"+i64(keyResp.APIKey.ID), "http://blog.example.com", nil); code != http.StatusNotFound || resp.Error == nil || resp.Error.Message != "绑定设备不存在" {
		t.Fatalf("delete ordinary key via mobile devices = %d %+v (want 404)", code, resp.Error)
	}
	if code, resp, _ = c.call(http.MethodDelete, "/api/admin/mobile/devices/"+i64(mobile.APIKey.ID), "http://blog.example.com", nil); code != 200 || !strings.Contains(string(resp.Data), `"deleted":true`) {
		t.Fatalf("delete paired device = %d %+v", code, resp.Error)
	}
	if code, resp, _ = c.call(http.MethodGet, "/api/admin/mobile/devices", "", nil); code != 200 || strings.TrimSpace(string(resp.Data)) != "[]" {
		t.Fatalf("devices after delete = %d %s", code, resp.Data)
	}
	if code, resp, _ = c.call(http.MethodGet, "/api/admin/api-keys", "", nil); code != 200 || !strings.Contains(string(resp.Data), `"id":`+i64(keyResp.APIKey.ID)) {
		t.Fatalf("ordinary key lost after device delete = %d %s", code, resp.Data)
	}

	// Changing the single public origin in settings must be reflected by the
	// public site, while config.js stays same-origin and carries no API host.
	code, resp, _ = c.call(http.MethodGet, "/api/admin/settings", "", nil)
	if code != 200 {
		t.Fatalf("get settings: %d", code)
	}
	var settings struct {
		Site map[string]any `json:"site"`
	}
	_ = json.Unmarshal(resp.Data, &settings)
	settings.Site["site_url"] = "https://new.example.com"
	code, _, _ = c.call(http.MethodPut, "/api/admin/settings", "http://blog.example.com", map[string]any{"site": settings.Site})
	if code != 200 {
		t.Fatalf("save settings: %d", code)
	}
	code, resp, _ = c.call(http.MethodGet, "/api/v1/site", "", nil)
	if code != 200 || !strings.Contains(string(resp.Data), "new.example.com") {
		t.Fatalf("site did not pick up new domain: %d %s", code, resp.Data)
	}
	code, _, cfgBody := c.call(http.MethodGet, "/assets/config.js", "", nil)
	if code != 200 || !bytes.Contains(cfgBody, []byte("window.MOTE_CONFIG")) || !bytes.Contains(cfgBody, []byte("Mote Test")) {
		t.Fatalf("dynamic config.js: %d %s", code, cfgBody)
	}
	if bytes.Contains(cfgBody, []byte("apiBase")) || bytes.Contains(cfgBody, []byte("backendUrl")) {
		t.Fatalf("dynamic config.js still exposes split-origin fields: %s", cfgBody)
	}

	// The site URL must stay a bare origin; a rejected write must not persist.
	settings.Site["site_url"] = "https://new.example.com/v1"
	code, resp, _ = c.call(http.MethodPut, "/api/admin/settings", "http://blog.example.com", map[string]any{"site": settings.Site})
	if code != http.StatusBadRequest || resp.Error == nil || !strings.Contains(resp.Error.Message, "路径") {
		t.Fatalf("invalid site URL accepted: %d %+v", code, resp.Error)
	}
	code, resp, _ = c.call(http.MethodGet, "/api/admin/settings", "", nil)
	if code != 200 || !strings.Contains(string(resp.Data), `"site_url":"https://new.example.com"`) {
		t.Fatalf("site URL changed after rejected write: %d %s", code, resp.Data)
	}

	// Navigation exposes the icon fallback chain.
	code, resp, _ = c.call(http.MethodGet, "/api/v1/nav", "", nil)
	if code != 200 || !strings.Contains(string(resp.Data), `"icon_kind":"favicon"`) {
		t.Fatalf("nav: %d %s", code, resp.Data)
	}

	// Theme assets remain reachable through the embedded frontend.
	code, _, body := c.call(http.MethodGet, "/assets/app.js", "", nil)
	if code != 200 || !strings.HasPrefix(string(body), "console.log") {
		t.Fatalf("frontend asset: %d %q", code, body)
	}

	// The server-rendered home keeps the theme's two-column layout, and the
	// moments page uses the timeline markup expected by the stylesheet.
	code, _, homeBody := c.call(http.MethodGet, "/", "", nil)
	if code != 200 || !bytes.Contains(homeBody, []byte(`class="home-layout"`)) || !bytes.Contains(homeBody, []byte(`class="sidebar"`)) {
		t.Fatalf("home SSR layout: %d %s", code, homeBody)
	}
	code, resp, _ = c.call(http.MethodPost, "/api/admin/moments", "http://blog.example.com", map[string]any{
		"content": "今天也有在好好记录。", "status": "published",
	})
	if code != 201 {
		t.Fatalf("create moment: %d %+v", code, resp.Error)
	}
	code, _, momentsBody := c.call(http.MethodGet, "/moments", "", nil)
	if code != 200 || !bytes.Contains(momentsBody, []byte(`class="moment-rail"`)) || !bytes.Contains(momentsBody, []byte(`class="moment-card"`)) {
		t.Fatalf("moments SSR timeline: %d %s", code, momentsBody)
	}
}

func TestMomentCommentsSwitch(t *testing.T) {
	srv := newTestServer(t)
	c := &client{t: t, srv: srv}
	if code, _, _ := c.call(http.MethodPost, "/api/setup/site", "http://blog.example.com", map[string]string{
		"name": "Mote Test", "description": "testing", "site_url": "https://blog.example.com",
	}); code != 200 {
		t.Fatalf("setup site: %d", code)
	}
	if code, _, _ := c.call(http.MethodPost, "/api/setup/database", "http://blog.example.com", map[string]string{"driver": "sqlite"}); code != 200 {
		t.Fatalf("setup db: %d", code)
	}
	if code, resp, _ := c.call(http.MethodPost, "/api/setup/admin", "http://blog.example.com", map[string]string{
		"username": "tester", "password": "very-secret-123",
	}); code != 201 {
		t.Fatalf("setup admin: %d %+v", code, resp.Error)
	}
	if code, resp, _ := c.call(http.MethodPost, "/api/admin/moments", "http://blog.example.com", map[string]any{
		"content": "今天也有在好好记录。", "status": "published",
	}); code != 201 {
		t.Fatalf("create moment: %d %+v", code, resp.Error)
	}

	saveSwitches := func(siteComments, momentComments bool) {
		t.Helper()
		code, resp, _ := c.call(http.MethodGet, "/api/admin/settings", "", nil)
		if code != 200 {
			t.Fatalf("get settings: %d", code)
		}
		var settings struct {
			Site map[string]any `json:"site"`
		}
		_ = json.Unmarshal(resp.Data, &settings)
		settings.Site["comments_enabled"] = siteComments
		settings.Site["moments_comments_enabled"] = momentComments
		if code, resp, _ := c.call(http.MethodPut, "/api/admin/settings", "http://blog.example.com", map[string]any{"site": settings.Site}); code != 200 {
			t.Fatalf("save settings: %d %+v", code, resp.Error)
		}
	}

	// Enabled by default.
	code, resp, _ := c.call(http.MethodGet, "/api/v1/moments", "", nil)
	if code != 200 || !bytes.Contains(resp.Meta, []byte(`"moments_comments_enabled":true`)) {
		t.Fatalf("moments meta: %d %s", code, resp.Meta)
	}

	// Independent from the site-wide switch.
	saveSwitches(false, true)
	code, resp, _ = c.call(http.MethodGet, "/api/v1/moments/1/comments", "", nil)
	if code != 200 || !bytes.Contains(resp.Meta, []byte(`"moments_comments_enabled":true`)) || !bytes.Contains(resp.Meta, []byte(`"comments_enabled":false`)) {
		t.Fatalf("moment comments meta: %d %s", code, resp.Meta)
	}
	code, resp, _ = c.call(http.MethodPost, "/api/v1/moments/1/comments", "http://blog.example.com", map[string]any{
		"name": "访客", "content": "写得不错", "started_at": 1700000000,
	})
	if code != 201 {
		t.Fatalf("moment comment with site comments off: %d %+v", code, resp.Error)
	}

	// Turned off: reported as disabled and rejected on submit.
	saveSwitches(true, false)
	code, resp, _ = c.call(http.MethodGet, "/api/v1/moments", "", nil)
	if code != 200 || !bytes.Contains(resp.Meta, []byte(`"moments_comments_enabled":false`)) {
		t.Fatalf("moments meta after off: %d %s", code, resp.Meta)
	}
	code, resp, _ = c.call(http.MethodGet, "/api/v1/moments/1/comments", "", nil)
	if code != 200 || !bytes.Contains(resp.Meta, []byte(`"moments_comments_enabled":false`)) {
		t.Fatalf("moment comments meta after off: %d %s", code, resp.Meta)
	}
	code, resp, _ = c.call(http.MethodPost, "/api/v1/moments/1/comments", "http://blog.example.com", map[string]any{
		"name": "访客", "content": "第二条",
	})
	if code != http.StatusForbidden || resp.Error == nil || resp.Error.Code != "comments_disabled" {
		t.Fatalf("moment comment while off: %d %+v", code, resp.Error)
	}
}

func TestAdminRequiresAuth(t *testing.T) {
	srv := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/admin/stats", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("stats unauth = %d", rec.Code)
	}
}

func getPath(t *testing.T, srv *server.Server, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

func TestAdminConsoleDefaultPath(t *testing.T) {
	srv := newTestServer(t)
	for _, path := range []string{
		"/admin", "/admin/", "/admin/assets/admin.css", "/admin/assets/admin.js",
	} {
		rec := getPath(t, srv, path)
		if rec.Code != http.StatusOK {
			t.Errorf("%s = %d, want 200", path, rec.Code)
		}
		if loc := rec.Header().Get("Location"); loc != "" {
			t.Errorf("%s redirected to %q", path, loc)
		}
	}
	for _, path := range []string{"/admin/setup", "/admin/setup/"} {
		if rec := getPath(t, srv, path); rec.Code != http.StatusNotFound {
			t.Errorf("%s = %d, want 404", path, rec.Code)
		}
	}
	body := getPath(t, srv, "/admin").Body.String()
	for _, want := range []string{
		`name="mote-admin-path" content="/admin"`,
		`href="/admin/assets/admin.css"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("admin index missing %q\n%s", want, body)
		}
	}
	if strings.Contains(body, "__MOTE_ADMIN_PATH__") {
		t.Error("admin index still contains the path placeholder")
	}
	if csp := getPath(t, srv, "/admin").Header().Get("Content-Security-Policy"); !strings.Contains(csp, "img-src 'self' data: blob: https:") {
		t.Errorf("admin CSP must allow blob: previews, got %q", csp)
	}
	setup := getPath(t, srv, "/setup")
	if setup.Code != http.StatusOK {
		t.Fatalf("/setup = %d, want 200", setup.Code)
	}
	if !strings.Contains(setup.Body.String(), `name="mote-admin-path" content="/admin"`) {
		t.Errorf("/setup does not use the console path meta\n%s", setup.Body.String())
	}
}

func TestAdminConsoleCustomPath(t *testing.T) {
	srv := newTestServerAt(t, "my-secret-panel/")
	for _, path := range []string{
		"/my-secret-panel", "/my-secret-panel/",
		"/my-secret-panel/assets/admin.css", "/my-secret-panel/assets/admin.js",
	} {
		rec := getPath(t, srv, path)
		if rec.Code != http.StatusOK {
			t.Errorf("%s = %d, want 200", path, rec.Code)
		}
		if loc := rec.Header().Get("Location"); loc != "" {
			t.Errorf("%s redirected to %q", path, loc)
		}
	}
	for _, path := range []string{"/my-secret-panel/setup", "/my-secret-panel/setup/"} {
		if rec := getPath(t, srv, path); rec.Code != http.StatusNotFound {
			t.Errorf("%s = %d, want 404", path, rec.Code)
		}
	}

	body := getPath(t, srv, "/my-secret-panel").Body.String()
	for _, want := range []string{
		`name="mote-admin-path" content="/my-secret-panel"`,
		`href="/my-secret-panel/assets/admin.css"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("custom admin index missing %q\n%s", want, body)
		}
	}

	// The old mount point must be rejected outright and must not advertise
	// the new one.
	for _, path := range []string{
		"/admin", "/admin/", "/admin/setup", "/admin/assets/admin.js",
	} {
		rec := getPath(t, srv, path)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s = %d, want 401", path, rec.Code)
		}
		if loc := rec.Header().Get("Location"); loc != "" {
			t.Errorf("%s redirected to %q", path, loc)
		}
		if strings.Contains(rec.Body.String(), "my-secret-panel") {
			t.Errorf("%s leaked the new admin path", path)
		}
	}

	// The setup entry is fixed at /setup and serves the console shell directly,
	// while still pointing its assets at the configured console prefix.
	rec := getPath(t, srv, "/setup")
	if rec.Code != http.StatusOK {
		t.Fatalf("/setup = %d, want 200", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "" {
		t.Fatalf("/setup redirected to %q", loc)
	}
	for _, want := range []string{
		`name="mote-admin-path" content="/my-secret-panel"`,
		`href="/my-secret-panel/assets/admin.css"`,
	} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("/setup missing %q\n%s", want, rec.Body.String())
		}
	}

	// Moving the console page does not weaken the admin API guard.
	rec = getPath(t, srv, "/api/admin/stats")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("stats unauth = %d", rec.Code)
	}

	// Do not advertise a custom console prefix in the public robots.txt.
	robots := getPath(t, srv, "/robots.txt")
	if robots.Code != http.StatusOK {
		t.Fatalf("robots = %d", robots.Code)
	}
	if strings.Contains(robots.Body.String(), "my-secret-panel") {
		t.Fatalf("robots.txt leaks the custom admin path:\n%s", robots.Body.String())
	}
	if !strings.Contains(robots.Body.String(), "Disallow: /api/") {
		t.Fatalf("robots.txt missing API rule:\n%s", robots.Body.String())
	}
}

func TestServerRejectsInvalidAdminPath(t *testing.T) {
	cfg := &config.Config{DataDir: t.TempDir(), AdminPath: "/api"}
	if _, err := server.New(server.Options{Config: cfg}); err == nil {
		t.Fatal("expected invalid admin path error")
	}
}

func i64(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

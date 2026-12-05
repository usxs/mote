package server_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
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
}

func newTestServer(t *testing.T) *server.Server {
	t.Helper()
	t.Setenv("MOTE_DATA_DIR", t.TempDir())
	t.Setenv("MOTE_LISTEN", "127.0.0.1:0")
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	adminFS := fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("<html>admin</html>"), Mode: 0o444},
	}
	frontFS := fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte(`<!doctype html>
<html lang="zh-CN" data-seo-lang>
<head>
  <!--seo:start-->
  <title>博客</title>
  <!--seo:end-->
</head>
<body><main id="main"></main></body>
</html>`), Mode: 0o444},
		"assets/app.js": &fstest.MapFile{Data: []byte("console.log(1)"), Mode: 0o444},
	}
	srv, err := server.New(server.Options{Config: cfg, AdminFS: adminFS, FrontendFS: frontFS})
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
		"name": "Mote Test", "description": "testing", "frontend_url": "https://mote.example.com",
		"backend_url": "https://api.mote.example.com",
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

	code, _, zipBody := c.call(http.MethodGet, "/api/setup/frontend.zip", "", nil)
	if code != 200 || !bytes.HasPrefix(zipBody, []byte("PK")) {
		t.Fatalf("frontend zip: %d prefix=%q", code, zipBody[:min(4, len(zipBody))])
	}
	if zr, err := zip.NewReader(bytes.NewReader(zipBody), int64(len(zipBody))); err != nil {
		t.Fatalf("frontend zip reader: %v", err)
	} else {
		found := false
		for _, file := range zr.File {
			if file.Name == "snapshot.json" {
				found = true
				break
			}
		}
		if !found {
			t.Fatal("frontend zip missing snapshot.json")
		}
	}
	code, resp, _ = c.call(http.MethodPost, "/api/setup/finish", "http://blog.example.com", nil)
	if code != 200 {
		t.Fatalf("finish: %d %+v", code, resp.Error)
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

	// The offline snapshot is raw JSON and includes list + detail shapes.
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
		"name": "Alice", "content": "你好 Mote",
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
		Key string `json:"key"`
	}
	_ = json.Unmarshal(resp.Data, &keyResp)
	if !strings.HasPrefix(keyResp.Key, "msk_") {
		t.Fatalf("key = %q", keyResp.Key)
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

	// The admin console can re-download the Pages bundle after setup.
	code, _, zipBody = c.call(http.MethodGet, "/api/admin/frontend.zip", "", nil)
	if code != 200 || !bytes.HasPrefix(zipBody, []byte("PK")) {
		t.Fatalf("admin frontend zip: %d", code)
	}

	// Changing the domains in settings must not be shadowed by stale wizard data.
	code, resp, _ = c.call(http.MethodGet, "/api/admin/settings", "", nil)
	if code != 200 {
		t.Fatalf("get settings: %d", code)
	}
	var settings struct {
		Site map[string]any `json:"site"`
	}
	_ = json.Unmarshal(resp.Data, &settings)
	settings.Site["frontend_url"] = "https://new.example.com"
	settings.Site["backend_url"] = "https://new-api.example.com"
	code, _, _ = c.call(http.MethodPut, "/api/admin/settings", "http://blog.example.com", map[string]any{"site": settings.Site})
	if code != 200 {
		t.Fatalf("save settings: %d", code)
	}
	code, resp, _ = c.call(http.MethodGet, "/api/v1/site", "", nil)
	if code != 200 || !strings.Contains(string(resp.Data), "new.example.com") {
		t.Fatalf("site did not pick up new domain: %d %s", code, resp.Data)
	}
	code, _, cfgBody := c.call(http.MethodGet, "/assets/config.js", "", nil)
	if code != 200 || !bytes.Contains(cfgBody, []byte("window.MOTE_CONFIG")) || !bytes.Contains(cfgBody, []byte("new-api.example.com")) {
		t.Fatalf("dynamic config.js: %d %s", code, cfgBody)
	}

	code, _, zipBody = c.call(http.MethodGet, "/api/admin/frontend.zip", "", nil)
	if code != 200 {
		t.Fatalf("zip after settings: %d", code)
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBody), int64(len(zipBody)))
	if err != nil {
		t.Fatalf("unzip: %v", err)
	}
	found := false
	foundMiddleware := false
	for _, f := range zr.File {
		if f.Name == "functions/_middleware.js" {
			rc, _ := f.Open()
			js, _ := io.ReadAll(rc)
			_ = rc.Close()
			if !bytes.Contains(js, []byte("new-api.example.com")) || !bytes.Contains(js, []byte("/sitemap.xml")) {
				t.Fatalf("middleware missing API base or sitemap route: %s", js)
			}
			foundMiddleware = true
			continue
		}
		if f.Name != "assets/config.js" {
			continue
		}
		rc, _ := f.Open()
		cfg, _ := io.ReadAll(rc)
		_ = rc.Close()
		if !bytes.Contains(cfg, []byte("new-api.example.com")) {
			t.Fatalf("config.js stale: %s", cfg)
		}
		found = true
	}
	if !found {
		t.Fatal("config.js missing from bundle")
	}
	if !foundMiddleware {
		t.Fatal("Pages sitemap middleware missing from bundle")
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

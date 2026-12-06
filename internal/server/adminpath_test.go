package server_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/usxs/mote/internal/config"
	"github.com/usxs/mote/internal/server"
)

func setupAdminSession(t *testing.T, srv *server.Server) *client {
	t.Helper()
	c := &client{t: t, srv: srv}
	if code, resp, _ := c.call(http.MethodPost, "/api/setup/site", "http://blog.example.com", map[string]string{
		"name": "Mote Test", "description": "testing", "site_url": "https://blog.example.com",
	}); code != 200 {
		t.Fatalf("setup site: %d %+v", code, resp.Error)
	}
	if code, resp, _ := c.call(http.MethodPost, "/api/setup/database", "http://blog.example.com", map[string]string{"driver": "sqlite"}); code != 200 {
		t.Fatalf("setup database: %d %+v", code, resp.Error)
	}
	if code, resp, _ := c.call(http.MethodPost, "/api/setup/admin", "http://blog.example.com", map[string]string{
		"username": "tester", "password": "very-secret-123",
	}); code != 201 {
		t.Fatalf("setup admin: %d %+v", code, resp.Error)
	}
	if c.cookie == nil {
		t.Fatal("expected session cookie")
	}
	return c
}

func TestAdminPathChangeFlow(t *testing.T) {
	srv := newTestServer(t)
	c := setupAdminSession(t, srv)

	code, resp, _ := c.call(http.MethodGet, "/api/admin/security/admin-path", "", nil)
	if code != 200 || !resp.OK {
		t.Fatalf("get admin path: %d %+v", code, resp.Error)
	}
	var state struct {
		Path     string `json:"path"`
		Editable bool   `json:"editable"`
	}
	if err := json.Unmarshal(resp.Data, &state); err != nil {
		t.Fatal(err)
	}
	if state.Path != "/admin" || !state.Editable {
		t.Fatalf("unexpected initial state: %+v", state)
	}

	code, resp, _ = c.call(http.MethodPut, "/api/admin/security/admin-path", "http://blog.example.com", map[string]string{
		"current_path": "/admin",
		"new_path":     "/control-panel",
		"password":     "very-secret-123",
	})
	if code != 200 || !resp.OK {
		t.Fatalf("change path: %d %+v", code, resp.Error)
	}

	for _, path := range []string{
		"/control-panel", "/control-panel/", "/control-panel/login",
		"/control-panel/dashboard", "/control-panel/assets/admin.css",
		"/control-panel/assets/admin.js",
	} {
		if code, resp, _ := c.call(http.MethodGet, path, "", nil); code != 200 {
			t.Errorf("%s = %d %+v", path, code, resp.Error)
		}
	}

	for _, path := range []string{
		"/admin", "/admin/", "/admin/login", "/admin/dashboard",
		"/admin/assets/admin.js",
	} {
		code, _, body := c.call(http.MethodGet, path, "", nil)
		if code != http.StatusUnauthorized {
			t.Errorf("%s = %d, want 401", path, code)
		}
		if strings.Contains(string(body), "control-panel") {
			t.Errorf("%s leaked the new admin path: %s", path, body)
		}
	}

	// The fixed admin API prefix remains protected by authentication.
	if code, _, _ := c.call(http.MethodGet, "/api/admin/stats", "", nil); code != 200 {
		t.Fatalf("authenticated admin API broke after path change: %d", code)
	}
	unauth := &client{t: t, srv: srv}
	if code, _, _ := unauth.call(http.MethodGet, "/api/admin/stats", "", nil); code != 401 {
		t.Fatalf("unauthenticated admin API = %d, want 401", code)
	}

	// Invalid paths must be rejected without moving the console.
	invalid := []string{
		"", "   ", "/post", "/api", "/static", "/../admin", "/%2e%2e/admin",
		"/foo?x=1", "/foo#x", `/\foo`, "/", "/foo//bar", "/管理", "/POST",
	}
	for _, path := range invalid {
		code, resp, _ := c.call(http.MethodPut, "/api/admin/security/admin-path", "http://blog.example.com", map[string]string{
			"current_path": "/control-panel",
			"new_path":     path,
			"password":     "very-secret-123",
		})
		if code != http.StatusBadRequest {
			t.Errorf("invalid path %q = %d %+v, want 400", path, code, resp.Error)
		}
	}
	if code, _, _ := c.call(http.MethodGet, "/control-panel", "", nil); code != 200 {
		t.Fatalf("console moved after rejected changes: %d", code)
	}

	// A concurrent/stale editor must not overwrite a newer mount point.
	code, resp, _ = c.call(http.MethodPut, "/api/admin/security/admin-path", "http://blog.example.com", map[string]string{
		"current_path": "/admin",
		"new_path":     "/other-panel",
		"password":     "very-secret-123",
	})
	if code != http.StatusConflict || resp.Error == nil || resp.Error.Code != "admin_path_changed" {
		t.Fatalf("stale change = %d %+v", code, resp.Error)
	}

	// Wrong password is rejected.
	code, resp, _ = c.call(http.MethodPut, "/api/admin/security/admin-path", "http://blog.example.com", map[string]string{
		"current_path": "/control-panel",
		"new_path":     "/other-panel",
		"password":     "wrong-password",
	})
	if code != http.StatusBadRequest || resp.Error == nil || resp.Error.Code != "wrong_password" {
		t.Fatalf("wrong password = %d %+v", code, resp.Error)
	}
	if code, _, _ := c.call(http.MethodGet, "/control-panel", "", nil); code != 200 {
		t.Fatalf("console moved after wrong password: %d", code)
	}
}

func TestAdminPathRequiresSecondFactor(t *testing.T) {
	srv := newTestServer(t)
	c := setupAdminSession(t, srv)

	code, resp, _ := c.call(http.MethodPost, "/api/auth/2fa/setup", "", nil)
	if code != 200 {
		t.Fatalf("2fa setup: %d %+v", code, resp.Error)
	}
	var setup struct {
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(resp.Data, &setup); err != nil {
		t.Fatal(err)
	}
	code, resp, _ = c.call(http.MethodPost, "/api/auth/2fa/enable", "", map[string]string{
		"code": totpCodeAt(setup.Secret, time.Now(), 0),
	})
	if code != 200 {
		t.Fatalf("2fa enable: %d %+v", code, resp.Error)
	}

	code, resp, _ = c.call(http.MethodPut, "/api/admin/security/admin-path", "http://blog.example.com", map[string]string{
		"current_path": "/admin",
		"new_path":     "/control-panel",
		"password":     "very-secret-123",
	})
	if code != http.StatusBadRequest {
		t.Fatalf("missing code = %d %+v, want 400", code, resp.Error)
	}
	code, resp, _ = c.call(http.MethodPut, "/api/admin/security/admin-path", "http://blog.example.com", map[string]string{
		"current_path": "/admin",
		"new_path":     "/control-panel",
		"password":     "very-secret-123",
		"code":         "000000",
	})
	if code != http.StatusBadRequest || resp.Error == nil || resp.Error.Code != "invalid_code" {
		t.Fatalf("wrong code = %d %+v", code, resp.Error)
	}
	code, resp, _ = c.call(http.MethodPut, "/api/admin/security/admin-path", "http://blog.example.com", map[string]string{
		"current_path": "/admin",
		"new_path":     "/control-panel",
		"password":     "very-secret-123",
		"code":         totpCodeAt(setup.Secret, time.Now(), 0),
	})
	if code != 200 {
		t.Fatalf("valid code = %d %+v", code, resp.Error)
	}
}

func TestAdminPathPersistsAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MOTE_DATA_DIR", dir)
	t.Setenv("MOTE_LISTEN", "127.0.0.1:0")
	t.Setenv("MOTE_ADMIN_PATH", "")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	adminFS := fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte(`<!doctype html><meta name="mote-admin-path" content="__MOTE_ADMIN_PATH__">`)},
	}
	srv, err := server.New(server.Options{Config: cfg, AdminFS: adminFS})
	if err != nil {
		t.Fatal(err)
	}
	c := setupAdminSession(t, srv)
	code, resp, _ := c.call(http.MethodPut, "/api/admin/security/admin-path", "http://blog.example.com", map[string]string{
		"current_path": "/admin",
		"new_path":     "/control-panel",
		"password":     "very-secret-123",
	})
	if code != 200 {
		t.Fatalf("change path: %d %+v", code, resp.Error)
	}

	reloaded, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.AdminPath != "/control-panel" {
		t.Fatalf("persisted path = %q", reloaded.AdminPath)
	}
	foundRetired := false
	for _, p := range reloaded.RetiredAdminPaths {
		if p == "/admin" {
			foundRetired = true
		}
	}
	if !foundRetired {
		t.Fatalf("retired paths = %v, want /admin", reloaded.RetiredAdminPaths)
	}

	restarted, err := server.New(server.Options{Config: reloaded, AdminFS: adminFS})
	if err != nil {
		t.Fatal(err)
	}
	afterRestart := &client{t: t, srv: restarted}
	if code, _, _ := afterRestart.call(http.MethodGet, "/control-panel", "", nil); code != 200 {
		t.Fatalf("new path after restart = %d", code)
	}
	if code, body, _ := afterRestart.call(http.MethodGet, "/admin", "", nil); code != http.StatusUnauthorized {
		t.Fatalf("old path after restart = %d, want 401 (%+v)", code, body.Error)
	}
}

func TestAdminPathLockedByEnvironment(t *testing.T) {
	srv := newTestServerAt(t, "locked-panel")
	c := setupAdminSession(t, srv)
	code, resp, _ := c.call(http.MethodGet, "/api/admin/security/admin-path", "", nil)
	if code != 200 {
		t.Fatalf("get path: %d %+v", code, resp.Error)
	}
	var state struct {
		Path     string `json:"path"`
		Editable bool   `json:"editable"`
	}
	_ = json.Unmarshal(resp.Data, &state)
	if state.Path != "/locked-panel" || state.Editable {
		t.Fatalf("locked state = %+v", state)
	}
	code, resp, _ = c.call(http.MethodPut, "/api/admin/security/admin-path", "http://blog.example.com", map[string]string{
		"current_path": "/locked-panel",
		"new_path":     "/other-panel",
		"password":     "very-secret-123",
	})
	if code != http.StatusConflict || resp.Error == nil || resp.Error.Code != "admin_path_locked" {
		t.Fatalf("locked update = %d %+v", code, resp.Error)
	}
}

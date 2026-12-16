package server_test

import (
	"encoding/json"
	"net/http"
	"testing"
)

func initializeTestSite(t *testing.T, c *client) {
	t.Helper()
	if code, resp, _ := c.call(http.MethodPost, "/api/setup/site", "http://blog.example.com", map[string]string{
		"name": "Demo", "description": "demo", "site_url": "https://blog.example.com",
	}); code != http.StatusOK {
		t.Fatalf("setup site: %d %+v", code, resp.Error)
	}
	if code, resp, _ := c.call(http.MethodPost, "/api/setup/database", "http://blog.example.com", map[string]string{
		"driver": "sqlite",
	}); code != http.StatusOK {
		t.Fatalf("setup database: %d %+v", code, resp.Error)
	}
	if code, resp, _ := c.call(http.MethodPost, "/api/setup/admin", "http://blog.example.com", map[string]string{
		"username": "tester", "password": "very-secret-123",
	}); code != http.StatusCreated {
		t.Fatalf("setup admin: %d %+v", code, resp.Error)
	}
}

func TestDemoRestrictionsAndSetupSeal(t *testing.T) {
	srv := newTestServerWithDemo(t, "", true)
	c := &client{t: t, srv: srv}
	initializeTestSite(t, c)

	// The setup API still reports status, but the document routes are sealed.
	if code, resp, _ := c.call(http.MethodGet, "/api/setup/status", "", nil); code != http.StatusOK || !resp.OK {
		t.Fatalf("setup status after init: %d %+v", code, resp.Error)
	}
	for _, path := range []string{"/setup", "/setup/", "/admin/setup", "/admin/setup/"} {
		if code, _, _ := c.call(http.MethodGet, path, "", nil); code != http.StatusNotFound {
			t.Errorf("%s after init = %d, want 404", path, code)
		}
	}

	for _, tc := range []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodPut, "/api/admin/menu", map[string]any{"items": []any{}}},
		{http.MethodPost, "/api/admin/nav/groups", map[string]any{"name": "Demo"}},
		{http.MethodPut, "/api/admin/settings", map[string]any{}},
		{http.MethodPost, "/api/auth/password", map[string]any{"current_password": "very-secret-123", "new_password": "another-secret-123"}},
		{http.MethodPost, "/api/auth/2fa/setup", map[string]any{}},
		{http.MethodPost, "/api/auth/2fa/enable", map[string]any{}},
		{http.MethodGet, "/api/auth/sessions", nil},
		{http.MethodDelete, "/api/auth/sessions", nil},
		{http.MethodGet, "/api/admin/api-keys", nil},
		{http.MethodGet, "/api/admin/mobile/devices", nil},
		{http.MethodDelete, "/api/admin/mobile/devices/1", nil},
		{http.MethodGet, "/api/admin/backup", nil},
	} {
		code, resp, _ := c.call(tc.method, tc.path, "http://blog.example.com", tc.body)
		if code != http.StatusForbidden || resp.Error == nil || resp.Error.Code != "demo_restricted" {
			t.Errorf("%s %s = %d %+v, want demo_restricted", tc.method, tc.path, code, resp.Error)
		}
	}

	// Menu configuration remains readable for the admin UI.
	if code, resp, _ := c.call(http.MethodGet, "/api/admin/menu", "", nil); code != http.StatusOK || !resp.OK {
		t.Fatalf("admin menu read: %d %+v", code, resp.Error)
	}

	// Login exposes demo mode so the UI can render read-only states.
	login := &client{t: t, srv: srv}
	code, resp, _ := login.call(http.MethodPost, "/api/auth/login", "", map[string]string{
		"username": "tester", "password": "very-secret-123",
	})
	if code != http.StatusOK {
		t.Fatalf("login: %d %+v", code, resp.Error)
	}
	var payload struct {
		Demo bool `json:"demo"`
	}
	_ = json.Unmarshal(resp.Data, &payload)
	if !payload.Demo {
		t.Fatal("login response did not advertise demo mode")
	}
	if code, resp, _ := login.call(http.MethodGet, "/api/auth/me", "", nil); code != http.StatusOK || !resp.OK {
		t.Fatalf("me: %d %+v", code, resp.Error)
	}
}

func TestDemoAllowsContentAndPasskeys(t *testing.T) {
	srv := newTestServerWithDemo(t, "", true)
	c := &client{t: t, srv: srv}
	initializeTestSite(t, c)

	// These writes are part of the hands-on demo and must not be rejected by
	// the demo guard (individual handlers may still validate bad payloads).
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/auth/passkeys/register/begin"},
		{http.MethodPost, "/api/v1/posts"},
		{http.MethodPost, "/api/v1/moments"},
		{http.MethodPost, "/api/admin/media"},
	} {
		code, resp, _ := c.call(tc.method, tc.path, "http://blog.example.com", map[string]any{})
		if code == http.StatusForbidden && resp.Error != nil && resp.Error.Code == "demo_restricted" {
			t.Errorf("%s %s was blocked by demo mode", tc.method, tc.path)
		}
	}
}

package server_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHomeHeroSSRForFirstPageOnly(t *testing.T) {
	srv := newTestServer(t)
	c := setupAdminSession(t, srv)

	code, _, body := c.call(http.MethodGet, "/", "", nil)
	html := string(body)
	if code != http.StatusOK {
		t.Fatalf("home status = %d", code)
	}
	for _, want := range []string{
		`<body class="has-hero">`,
		`id="home-hero"`,
		`<h1 class="home-hero-title">Mote Test</h1>`,
		`<p class="home-hero-tagline">testing</p>`,
		`<div class="container" id="home-posts">`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("home page missing %q", want)
		}
	}

	for _, path := range []string{"/?utm_source=test", "/?page=2", "/page/2"} {
		_, _, body = c.call(http.MethodGet, path, "", nil)
		if strings.Contains(string(body), "has-hero") || strings.Contains(string(body), `id="home-hero"`) {
			t.Errorf("%s should not render the home hero", path)
		}
	}
}

func TestHomeHeroCanBeDisabledFromThemeSettings(t *testing.T) {
	srv := newTestServer(t)
	c := setupAdminSession(t, srv)

	code, resp, _ := c.call(http.MethodGet, "/api/admin/theme-settings", "", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("get theme settings: %d %+v", code, resp.Error)
	}
	var view themeSettingsView
	if err := json.Unmarshal(resp.Data, &view); err != nil {
		t.Fatal(err)
	}
	if view.Groups == nil || view.Groups[0].Key != "hero" {
		t.Fatalf("expected hero settings group first, got %+v", view.Groups)
	}
	if value, ok := view.field("hero_enabled"); !ok || value != true {
		t.Fatalf("default hero_enabled = %#v (present=%v)", value, ok)
	}

	code, resp, _ = c.call(http.MethodPut, "/api/admin/theme-settings", "http://blog.example.com", map[string]any{
		"theme_id": "folio",
		"values":   map[string]any{"hero_enabled": false},
	})
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("disable hero: %d %+v", code, resp.Error)
	}

	code, _, body := c.call(http.MethodGet, "/", "", nil)
	html := string(body)
	if code != http.StatusOK {
		t.Fatalf("home status = %d", code)
	}
	if strings.Contains(html, `id="home-hero"`) || strings.Contains(html, `has-hero`) {
		t.Fatalf("disabled hero still rendered: %s", html)
	}
	if !strings.Contains(html, `<div class="container"><div class="home-layout">`) {
		t.Fatalf("home should fall back to the plain container layout: %s", html)
	}

	code, resp, _ = c.call(http.MethodGet, "/api/admin/settings", "", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("get settings: %d %+v", code, resp.Error)
	}
	var settings struct {
		Site struct {
			HeroEnabled bool `json:"hero_enabled"`
		} `json:"site"`
	}
	if err := json.Unmarshal(resp.Data, &settings); err != nil {
		t.Fatal(err)
	}
	if !settings.Site.HeroEnabled {
		t.Fatal("legacy site.hero_enabled should not be rewritten by theme settings")
	}

	code, resp, _ = c.call(http.MethodPut, "/api/admin/theme-settings", "http://blog.example.com", map[string]any{
		"theme_id": "folio",
		"values":   map[string]any{"hero_enabled": true},
	})
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("enable hero: %d %+v", code, resp.Error)
	}
	if _, _, body = c.call(http.MethodGet, "/", "", nil); !strings.Contains(string(body), `id="home-hero"`) {
		t.Fatal("re-enabled hero did not render")
	}
}

func TestHomeHeroIsSkippedForExternalThemes(t *testing.T) {
	srv := newTestServer(t)
	c := setupAdminSession(t, srv)

	code, resp, _ := c.call(http.MethodGet, "/api/admin/themes", "", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("list themes: %d %+v", code, resp.Error)
	}
	var listing struct {
		Dir string `json:"dir"`
	}
	if err := json.Unmarshal(resp.Data, &listing); err != nil {
		t.Fatal(err)
	}
	themeDir := filepath.Join(listing.Dir, "external-home")
	if err := os.MkdirAll(themeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, "theme.json"), []byte(`{"id":"external-home","name":"External Home","version":"1.0.0","author":"tester"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, "index.html"), []byte(`<!doctype html><html><body>EXTERNAL-HOME</body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, resp, _ := c.call(http.MethodPost, "/api/admin/themes/external-home/activate", "http://blog.example.com", nil); code != http.StatusOK || !resp.OK {
		t.Fatalf("activate theme: %d %+v", code, resp.Error)
	}

	code, _, body := c.call(http.MethodGet, "/", "", nil)
	if code != http.StatusOK {
		t.Fatalf("home status = %d", code)
	}
	if !strings.Contains(string(body), "EXTERNAL-HOME") {
		t.Fatalf("external home output missing: %s", body)
	}
	if strings.Contains(string(body), `id="home-hero"`) || strings.Contains(string(body), `has-hero`) {
		t.Fatalf("theme without a hero declaration should not get a hero: %s", body)
	}
}

package server_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

type themeSettingsView struct {
	Theme struct {
		ID       string `json:"id"`
		External bool   `json:"external"`
	} `json:"theme"`
	Groups []struct {
		Key    string `json:"key"`
		Fields []struct {
			Key   string `json:"key"`
			Value any    `json:"value"`
		} `json:"fields"`
	} `json:"groups"`
}

func (v themeSettingsView) field(key string) (any, bool) {
	for _, group := range v.Groups {
		for _, field := range group.Fields {
			if field.Key == key {
				return field.Value, true
			}
		}
	}
	return nil, false
}

func TestThemeSettingsFlow(t *testing.T) {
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
	themeDir := filepath.Join(listing.Dir, "settings-demo")
	if err := os.MkdirAll(themeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	meta := `{
		"id": "settings-demo",
		"name": "Settings Demo",
		"version": "1.0.0",
		"author": "tester",
		"settings": [{
			"key": "general",
			"label": "General",
			"fields": [
				{"key": "headline", "label": "Headline", "type": "text", "default": "Hello", "max_length": 20},
				{"key": "accent", "label": "Accent", "type": "color", "default": "#2f6f5e"},
				{"key": "per_page", "label": "Per page", "type": "number", "default": 8, "min": 1, "max": 20, "integer": true},
				{"key": "featured", "label": "Featured", "type": "boolean", "default": true},
				{"key": "layout", "label": "Layout", "type": "select", "default": "cards", "options": [
					{"value": "cards", "label": "Cards"},
					{"value": "list", "label": "List"}
				]}
			]
		}]
	}`
	if err := os.WriteFile(filepath.Join(themeDir, "theme.json"), []byte(meta), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, "index.html"), []byte(`<!doctype html><html><body>SETTINGS-DEMO</body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, resp, _ := c.call(http.MethodPost, "/api/admin/themes/settings-demo/activate", "http://blog.example.com", nil); code != http.StatusOK || !resp.OK {
		t.Fatalf("activate theme: %d %+v", code, resp.Error)
	}

	code, resp, _ = c.call(http.MethodGet, "/api/v1/theme", "", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("public theme settings: %d %+v", code, resp.Error)
	}
	var view themeSettingsView
	if err := json.Unmarshal(resp.Data, &view); err != nil {
		t.Fatal(err)
	}
	if view.Theme.ID != "settings-demo" || !view.Theme.External || len(view.Groups) != 1 {
		t.Fatalf("unexpected theme payload: %+v", view)
	}
	if v, _ := view.field("per_page"); v != float64(8) {
		t.Fatalf("default per_page = %#v", v)
	}
	if v, _ := view.field("featured"); v != true {
		t.Fatalf("default featured = %#v", v)
	}

	code, resp, _ = c.call(http.MethodPut, "/api/admin/theme-settings", "http://blog.example.com", map[string]any{
		"theme_id": "settings-demo",
		"values": map[string]any{
			"headline": "Port OK",
			"accent":   "#123abc",
			"per_page": 12,
			"featured": false,
			"layout":   "list",
		},
	})
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("save theme settings: %d %+v", code, resp.Error)
	}
	if err := json.Unmarshal(resp.Data, &view); err != nil {
		t.Fatal(err)
	}
	if v, _ := view.field("headline"); v != "Port OK" {
		t.Fatalf("saved headline = %#v", v)
	}
	if v, _ := view.field("per_page"); v != float64(12) {
		t.Fatalf("saved per_page = %#v", v)
	}
	if v, _ := view.field("featured"); v != false {
		t.Fatalf("saved featured = %#v", v)
	}

	code, _, _ = c.call(http.MethodPut, "/api/admin/theme-settings", "http://blog.example.com", map[string]any{
		"theme_id": "settings-demo",
		"values":   map[string]any{"accent": "red"},
	})
	if code != http.StatusBadRequest {
		t.Fatalf("invalid color status = %d", code)
	}
	code, _, _ = c.call(http.MethodPut, "/api/admin/theme-settings", "http://blog.example.com", map[string]any{
		"theme_id": "default",
		"values":   map[string]any{"featured": true},
	})
	if code != http.StatusConflict {
		t.Fatalf("stale theme status = %d", code)
	}

	code, resp, _ = c.call(http.MethodDelete, "/api/admin/themes/settings-demo", "http://blog.example.com", nil)
	if code != http.StatusConflict || resp.Error == nil || resp.Error.Code != "theme_active" {
		t.Fatalf("delete active theme: %d %+v", code, resp.Error)
	}

	code, resp, _ = c.call(http.MethodPost, "/api/admin/themes/folio/activate", "http://blog.example.com", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("activate folio: %d %+v", code, resp.Error)
	}
	code, resp, _ = c.call(http.MethodDelete, "/api/admin/themes/folio", "http://blog.example.com", nil)
	if code != http.StatusConflict || resp.Error == nil || resp.Error.Code != "theme_active" {
		t.Fatalf("delete active folio theme: %d %+v", code, resp.Error)
	}

	updateSettings(t, c, "http://blog.example.com", map[string]any{
		"posts_per_page": 9,
		"footer":         "测试页脚",
	})
	code, resp, _ = c.call(http.MethodGet, "/api/admin/settings", "", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("get site settings: %d %+v", code, resp.Error)
	}
	var settings struct {
		Site struct {
			PostsPerPage int    `json:"posts_per_page"`
			Footer       string `json:"footer"`
		} `json:"site"`
	}
	if err := json.Unmarshal(resp.Data, &settings); err != nil {
		t.Fatal(err)
	}
	if settings.Site.PostsPerPage != 9 || settings.Site.Footer != "测试页脚" {
		t.Fatalf("site settings did not persist: %+v", settings.Site)
	}
}

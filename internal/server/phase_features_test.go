package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPublicLinksOnlyExposeApprovedWithoutEmail(t *testing.T) {
	srv := newTestServer(t)
	c := setupAdminSession(t, srv)

	code, resp, _ := c.call(http.MethodPost, "/api/admin/links", "http://blog.example.com", map[string]any{
		"name":        "Approved Site",
		"url":         "https://approved.example.com",
		"email":       "secret@example.com",
		"description": "A friend",
		"sort_order":  3,
	})
	if code != http.StatusCreated || !resp.OK {
		t.Fatalf("create approved link: %d %+v", code, resp.Error)
	}
	var approved struct {
		ID     int64  `json:"id"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(resp.Data, &approved); err != nil {
		t.Fatal(err)
	}
	if approved.Status != "approved" || approved.ID == 0 {
		t.Fatalf("unexpected created link: %+v", approved)
	}

	code, resp, _ = c.call(http.MethodPost, "/api/v1/links/apply", "http://blog.example.com", map[string]any{
		"name": "Pending Site", "url": "https://pending.example.com", "email": "pending@example.com",
	})
	if code != http.StatusCreated || !resp.OK {
		t.Fatalf("apply link: %d %+v", code, resp.Error)
	}
	code, _, body := c.call(http.MethodGet, "/api/v1/links", "", nil)
	if code != http.StatusOK {
		t.Fatalf("public links status = %d", code)
	}
	if strings.Contains(string(body), "secret@example.com") || strings.Contains(string(body), "pending@example.com") {
		t.Fatalf("public links leaked an email: %s", body)
	}
	var payload struct {
		Data []struct {
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Data) != 1 || payload.Data[0].Name != "Approved Site" {
		t.Fatalf("unexpected public links: %+v", payload.Data)
	}

	code, _, body = c.call(http.MethodGet, "/api/admin/links?status=pending", "", nil)
	if code != http.StatusOK {
		t.Fatalf("admin pending links status = %d", code)
	}
	if !strings.Contains(string(body), `"Pending Site"`) || !strings.Contains(string(body), "pending@example.com") {
		t.Fatalf("admin pending list missing data: %s", body)
	}

	code, resp, _ = c.call(http.MethodPost, "/api/v1/links/apply", "http://blog.example.com", map[string]any{
		"name": "Duplicate", "url": "https://approved.example.com",
	})
	if code != http.StatusConflict || resp.Error == nil || resp.Error.Code != "link_exists" {
		t.Fatalf("duplicate apply = %d %+v", code, resp.Error)
	}
}

func TestModuleSwitchHidesLinksRoutes(t *testing.T) {
	srv := newTestServer(t)
	c := setupAdminSession(t, srv)

	code, resp, _ := c.call(http.MethodPut, "/api/admin/modules", "http://blog.example.com", map[string]any{
		"modules": map[string]bool{"links": false},
	})
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("disable links: %d %+v", code, resp.Error)
	}
	for _, path := range []string{"/api/v1/links", "/api/admin/links", "/links"} {
		code, _, _ := c.call(http.MethodGet, path, "", nil)
		if code != http.StatusNotFound {
			t.Errorf("%s with links disabled = %d, want 404", path, code)
		}
	}

	code, _, body := c.call(http.MethodGet, "/api/v1/site", "", nil)
	if code != http.StatusOK {
		t.Fatalf("public site status = %d", code)
	}
	if !strings.Contains(string(body), `"links":false`) {
		t.Fatalf("public site should expose disabled module state: %s", body)
	}

	code, resp, _ = c.call(http.MethodPut, "/api/admin/modules", "http://blog.example.com", map[string]any{
		"modules": map[string]bool{"links": true},
	})
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("enable links: %d %+v", code, resp.Error)
	}
	if code, _, _ := c.call(http.MethodGet, "/api/v1/links", "", nil); code != http.StatusOK {
		t.Fatalf("public links after re-enable = %d", code)
	}
}

func TestAllModuleSwitchesHideRoutes(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()
	c := setupAdminSession(t, srv)

	code, resp, _ := c.call(http.MethodPut, "/api/admin/modules", "http://blog.example.com", map[string]any{
		"modules": map[string]bool{"links": false, "probe": false, "monitor": false, "stats": false},
	})
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("disable modules: %d %+v", code, resp.Error)
	}
	routes := []string{
		"/api/v1/links", "/api/admin/links", "/links",
		"/api/v1/probe", "/api/admin/probe", "/probe",
		"/api/admin/monitors",
		"/api/admin/insights", "/api/admin/analytics",
	}
	for _, path := range routes {
		if code, _, _ := c.call(http.MethodGet, path, "", nil); code != http.StatusNotFound {
			t.Errorf("%s with module disabled = %d, want 404", path, code)
		}
	}
	code, _, body := c.call(http.MethodGet, "/api/v1/site", "", nil)
	if code != http.StatusOK {
		t.Fatalf("public site: %d", code)
	}
	for _, id := range []string{"links", "probe", "monitor", "stats"} {
		if !strings.Contains(string(body), `"`+id+`":false`) {
			t.Fatalf("public site missing disabled module %s: %s", id, body)
		}
	}

	code, resp, _ = c.call(http.MethodPut, "/api/admin/modules", "http://blog.example.com", map[string]any{
		"modules": map[string]bool{"links": true, "probe": true, "monitor": true, "stats": true},
	})
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("enable modules: %d %+v", code, resp.Error)
	}
	// An enabled links module with no approved links is intentionally a 404
	// now, so seed one before checking that the public route came back.
	code, resp, _ = c.call(http.MethodPost, "/api/admin/links", "http://blog.example.com", map[string]any{
		"name": "Example", "url": "https://example.com", "status": "approved",
	})
	if code != http.StatusCreated {
		t.Fatalf("create link after re-enable: %d %+v", code, resp.Error)
	}
	for _, path := range routes {
		if code, _, _ := c.call(http.MethodGet, path, "", nil); code != http.StatusOK {
			t.Errorf("%s after re-enable = %d, want 200", path, code)
		}
	}
}

func TestMonitorManualCheckAndLogs(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("monitor request missing User-Agent")
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	srv := newTestServer(t)
	c := setupAdminSession(t, srv)
	code, resp, _ := c.call(http.MethodPost, "/api/admin/monitors", "http://blog.example.com", map[string]any{
		"name": "Upstream", "url": upstream.URL, "interval_sec": 3600, "timeout_sec": 3, "enabled": true,
	})
	if code != http.StatusCreated || !resp.OK {
		t.Fatalf("create monitor: %d %+v", code, resp.Error)
	}
	var created struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(resp.Data, &created); err != nil {
		t.Fatal(err)
	}
	code, resp, _ = c.call(http.MethodPost, "/api/admin/monitors/"+jsonNumber(created.ID)+"/check", "http://blog.example.com", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("check monitor: %d %+v", code, resp.Error)
	}
	var checked struct {
		IsUp      bool `json:"is_up"`
		LastCode  int  `json:"last_status"`
		LatencyMS int  `json:"last_latency_ms"`
	}
	if err := json.Unmarshal(resp.Data, &checked); err != nil {
		t.Fatal(err)
	}
	if !checked.IsUp || checked.LastCode != http.StatusOK || checked.LatencyMS < 0 {
		t.Fatalf("unexpected check result: %+v", checked)
	}

	code, _, body := c.call(http.MethodGet, "/api/admin/monitors/"+jsonNumber(created.ID)+"/logs", "", nil)
	if code != http.StatusOK || !strings.Contains(string(body), `"status_code":200`) {
		t.Fatalf("monitor logs: %d %s", code, body)
	}

	code, _, body = c.call(http.MethodGet, "/api/v1/monitors", "", nil)
	if code != http.StatusOK {
		t.Fatalf("public monitors: %d %s", code, body)
	}
	if strings.Contains(string(body), `"url"`) || strings.Contains(string(body), upstream.URL) {
		t.Fatalf("public monitors leaked configured URL: %s", body)
	}
	var public struct {
		Data struct {
			Monitors []map[string]any `json:"monitors"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &public); err != nil {
		t.Fatal(err)
	}
	if len(public.Data.Monitors) != 1 || public.Data.Monitors[0]["name"] != "Upstream" {
		t.Fatalf("unexpected public monitors payload: %s", body)
	}
	if _, ok := public.Data.Monitors[0]["interval_sec"]; ok {
		t.Fatalf("public monitors exposed admin configuration: %s", body)
	}
}

func jsonNumber(v int64) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

func TestUmamiProxyAndPublicCredentialRedaction(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer secret-token" {
			t.Errorf("umami authorization = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/stats"):
			_, _ = w.Write([]byte(`{"pageviews":10,"visitors":4,"visits":5,"bounces":1,"totaltime":100}`))
		case strings.HasSuffix(r.URL.Path, "/pageviews"):
			_, _ = w.Write([]byte(`{"pageviews":[{"x":"2026-12-01","y":7}]}`))
		case strings.HasSuffix(r.URL.Path, "/metrics"):
			if r.URL.Query().Get("type") == "path" {
				_, _ = w.Write([]byte(`[{"x":"/post/hello","y":3}]`))
				return
			}
			_, _ = w.Write([]byte(`[{"x":"https://source.example.com","y":2}]`))
		case strings.HasSuffix(r.URL.Path, "/active"):
			_, _ = w.Write([]byte(`{"visitors":2}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	srv := newTestServer(t)
	c := setupAdminSession(t, srv)

	code, resp, _ := c.call(http.MethodGet, "/api/admin/settings", "", nil)
	if code != http.StatusOK {
		t.Fatalf("get settings: %d %+v", code, resp.Error)
	}
	var settings struct {
		Site map[string]any `json:"site"`
	}
	if err := json.Unmarshal(resp.Data, &settings); err != nil {
		t.Fatal(err)
	}
	settings.Site["stats"] = map[string]any{
		"umami": map[string]any{
			"base_url": upstream.URL, "website_id": "site-1", "token": "secret-token",
			"username": "analyst", "password": "analyst-pass",
		},
		"uptime_kuma_url": "https://status.example.com/private",
	}
	code, resp, _ = c.call(http.MethodPut, "/api/admin/settings", "http://blog.example.com", map[string]any{"site": settings.Site})
	if code != http.StatusOK {
		t.Fatalf("save stats settings: %d %+v", code, resp.Error)
	}

	code, _, body := c.call(http.MethodGet, "/api/v1/site", "", nil)
	if code != http.StatusOK {
		t.Fatalf("public site: %d", code)
	}
	for _, secret := range []string{"secret-token", "analyst-pass", "status.example.com"} {
		if strings.Contains(string(body), secret) {
			t.Fatalf("public site leaked %q: %s", secret, body)
		}
	}

	code, resp, _ = c.call(http.MethodGet, "/api/admin/analytics", "", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("analytics: %d %+v", code, resp.Error)
	}
	var dashboard struct {
		Configured bool `json:"configured"`
		Today      struct {
			Pageviews  int64   `json:"pageviews"`
			Visitors   int64   `json:"visitors"`
			BounceRate float64 `json:"bounce_rate"`
		} `json:"today"`
		Online    int64 `json:"online"`
		Trend     []any `json:"trend"`
		Pages     []any `json:"pages"`
		Referrers []any `json:"referrers"`
	}
	if err := json.Unmarshal(resp.Data, &dashboard); err != nil {
		t.Fatal(err)
	}
	if !dashboard.Configured || dashboard.Today.Pageviews != 10 || dashboard.Today.Visitors != 4 ||
		dashboard.Today.BounceRate != 20 || dashboard.Online != 2 || len(dashboard.Trend) != 1 ||
		len(dashboard.Pages) != 1 || len(dashboard.Referrers) != 1 {
		t.Fatalf("unexpected dashboard: %+v", dashboard)
	}
}

func TestThemeHotSwitch(t *testing.T) {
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
	themeDir := filepath.Join(listing.Dir, "hot")
	if err := os.MkdirAll(themeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	meta := `{"id":"hot","name":"Hot Theme","version":"1.0.0","author":"tester","description":"hot switch"}`
	if err := os.WriteFile(filepath.Join(themeDir, "theme.json"), []byte(meta), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, "index.html"), []byte(`<!doctype html><html><body>HOT-THEME-MARKER</body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}

	code, resp, _ = c.call(http.MethodPost, "/api/admin/themes/hot/activate", "http://blog.example.com", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("activate theme: %d %+v", code, resp.Error)
	}
	code, _, body := c.call(http.MethodGet, "/", "", nil)
	if code != http.StatusOK || !strings.Contains(string(body), "HOT-THEME-MARKER") {
		t.Fatalf("active theme not served: %d %s", code, body)
	}

	code, resp, _ = c.call(http.MethodDelete, "/api/admin/themes/hot", "http://blog.example.com", nil)
	if code != http.StatusConflict || resp.Error == nil || resp.Error.Code != "theme_active" {
		t.Fatalf("delete active theme: %d %+v", code, resp.Error)
	}
	if code, resp, _ := c.call(http.MethodPost, "/api/admin/themes/folio/activate", "http://blog.example.com", nil); code != http.StatusOK || !resp.OK {
		t.Fatalf("activate folio: %d %+v", code, resp.Error)
	}
	code, resp, _ = c.call(http.MethodDelete, "/api/admin/themes/hot", "http://blog.example.com", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("delete inactive theme: %d %+v", code, resp.Error)
	}
	code, _, body = c.call(http.MethodGet, "/", "", nil)
	if code != http.StatusOK || strings.Contains(string(body), "HOT-THEME-MARKER") {
		t.Fatalf("deleted theme still served: %d %s", code, body)
	}
}

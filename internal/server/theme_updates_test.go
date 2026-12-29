package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/usxs/mote/internal/config"
	"github.com/usxs/mote/internal/server/themes"
	"github.com/usxs/mote/internal/store"
)

func writeServerSeedTheme(t *testing.T, root, id string, files map[string]string) {
	t.Helper()
	dir := filepath.Join(root, id)
	for name, data := range files {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func doBearerAPIRequest(t *testing.T, srv *Server, method, path, token, origin string) (int, updateTestResponse) {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	req.Host = "blog.example.com"
	req.Header.Set("Authorization", "Bearer "+token)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	var resp updateTestResponse
	if strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	}
	return rec.Code, resp
}

func decodeThemeUpdates(t *testing.T, resp updateTestResponse) themes.ThemeUpdatesResponse {
	t.Helper()
	var payload themes.ThemeUpdatesResponse
	if err := json.Unmarshal(resp.Data, &payload); err != nil {
		t.Fatalf("decode theme updates: %v (data=%s)", err, resp.Data)
	}
	return payload
}

func TestAdminThemeUpdatesHTTPAuthCacheAndForce(t *testing.T) {
	srv, c := newUpdateTestServer(t)
	var requests atomic.Int32
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path != "/repos/usxs/mote-theme-folio/releases/latest" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name":     "v1.0.5",
			"html_url":     "https://github.com/usxs/mote-theme-folio/releases/tag/v1.0.5",
			"published_at": "2026-02-03T04:05:06Z",
		})
	}))
	defer gh.Close()
	srv.themeAPIBase = gh.URL
	srv.themeHTTPClient = gh.Client()
	now := time.Unix(1_700_000_000, 0)
	srv.getThemeUpdates().SetNow(func() time.Time { return now })

	anon := &updateTestClient{t: t, srv: srv}
	if code, resp, _ := anon.call(http.MethodGet, "/api/admin/themes/updates", nil); code != http.StatusUnauthorized || setupTestErrorCode(resp) != "unauthorized" {
		t.Fatalf("anonymous updates = %d %+v", code, resp.Error)
	}

	code, resp, _ := c.call(http.MethodGet, "/api/admin/themes/updates", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("updates = %d %+v", code, resp.Error)
	}
	payload := decodeThemeUpdates(t, resp)
	if !payload.Enabled || len(payload.States) != 1 {
		t.Fatalf("payload = %+v", payload)
	}
	if _, ok := payload.States["plain"]; ok {
		t.Fatal("theme without repository must not appear")
	}
	st := payload.States["folio"]
	if st.ID != "folio" || st.Repository != "usxs/mote-theme-folio" || st.Current != "1.0.0" || st.Latest != "1.0.5" ||
		!st.HasUpdate || st.Relation != "update_available" || st.ReleaseURL != "https://github.com/usxs/mote-theme-folio/releases/tag/v1.0.5" ||
		st.ReleasedAt != "2026-02-03T04:05:06Z" || st.CheckedAt != now.Unix() || st.Error != "" {
		t.Fatalf("folio state = %+v", st)
	}
	if requests.Load() != 1 {
		t.Fatalf("requests = %d, want 1", requests.Load())
	}

	// Cache valid for 6h.
	now = now.Add(6*time.Hour - time.Second)
	if code, _, _ := c.call(http.MethodGet, "/api/admin/themes/updates", nil); code != http.StatusOK || requests.Load() != 1 {
		t.Fatalf("cached get: code=%d requests=%d", code, requests.Load())
	}
	now = now.Add(2 * time.Second)
	if code, _, _ := c.call(http.MethodGet, "/api/admin/themes/updates", nil); code != http.StatusOK || requests.Load() != 2 {
		t.Fatalf("expired get: code=%d requests=%d", code, requests.Load())
	}

	// Manual check forces refresh regardless of TTL.
	code, resp, _ = c.call(http.MethodPost, "/api/admin/themes/updates/check", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("force check = %d %+v", code, resp.Error)
	}
	if requests.Load() != 3 {
		t.Fatalf("requests after force = %d, want 3", requests.Load())
	}
	if got := decodeThemeUpdates(t, resp); !got.Enabled || got.States["folio"].HasUpdate != true {
		t.Fatalf("force payload = %+v", got)
	}

	// Read-only API keys can read but cannot force a refresh.
	readKey := "msk_read_key"
	if _, err := srv.db().CreateAPIKey(context.Background(), "reader", "msk_read", hashToken(readKey), "read", store.APIKeyKindAPI); err != nil {
		t.Fatalf("create read key: %v", err)
	}
	if code, resp := doBearerAPIRequest(t, srv, http.MethodGet, "/api/admin/themes/updates", readKey, ""); code != http.StatusOK || !resp.OK {
		t.Fatalf("read key GET = %d %+v", code, resp.Error)
	}
	if code, resp := doBearerAPIRequest(t, srv, http.MethodPost, "/api/admin/themes/updates/check", readKey, "http://blog.example.com"); code != http.StatusForbidden || setupTestErrorCode(resp) != "read_only_key" {
		t.Fatalf("read key POST = %d %+v", code, resp.Error)
	}

	// Cookie writes require a valid Origin.
	if code, resp := doBearerAPIRequest(t, srv, http.MethodPost, "/api/admin/themes/updates/check", "", ""); code != http.StatusUnauthorized {
		t.Fatalf("anonymous POST = %d %+v", code, resp.Error)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/admin/themes/updates/check", nil)
	req.Host = "blog.example.com"
	req.Header.Set("Origin", "https://evil.example")
	req.AddCookie(c.cookie)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	var csrfResp updateTestResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &csrfResp)
	if rec.Code != http.StatusForbidden || setupTestErrorCode(csrfResp) != "csrf" {
		t.Fatalf("bad origin POST = %d %+v", rec.Code, csrfResp.Error)
	}
	if requests.Load() != 3 {
		t.Fatalf("rejected calls changed requests = %d", requests.Load())
	}
}

func TestAdminThemeUpdatesInvalidatedAfterThemeUpdate(t *testing.T) {
	srv, c := newUpdateTestServer(t)
	nextZip := updateTestZip(t, updateTestThemeFiles("2.0.0", "VERSION-2", "usxs/mote-theme-folio"))
	var latestRequests atomic.Int32
	var gh *httptest.Server
	gh = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/usxs/mote-theme-folio/releases/latest":
			latestRequests.Add(1)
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
			_, _ = w.Write(nextZip)
		default:
			http.NotFound(w, r)
		}
	}))
	defer gh.Close()
	srv.themeAPIBase = gh.URL
	srv.themeHTTPClient = gh.Client()

	code, resp, _ := c.call(http.MethodGet, "/api/admin/themes/updates", nil)
	if code != http.StatusOK {
		t.Fatalf("initial updates = %d", code)
	}
	initial := decodeThemeUpdates(t, resp).States["folio"]
	if !initial.HasUpdate || initial.Current != "1.0.0" || initial.Latest != "2.0.0" || latestRequests.Load() != 1 {
		t.Fatalf("initial state = %+v requests=%d", initial, latestRequests.Load())
	}

	code, resp, _ = c.call(http.MethodPost, "/api/admin/themes/folio/update", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("theme update = %d %+v", code, resp.Error)
	}
	if latestRequests.Load() != 2 {
		t.Fatalf("latest requests after update = %d, want 2", latestRequests.Load())
	}

	// A second GET must not serve the pre-update cached "update available" state.
	code, resp, _ = c.call(http.MethodGet, "/api/admin/themes/updates", nil)
	if code != http.StatusOK {
		t.Fatalf("updates after update = %d", code)
	}
	after := decodeThemeUpdates(t, resp).States["folio"]
	if after.Current != "2.0.0" || after.Latest != "2.0.0" || after.HasUpdate || after.Relation != "up_to_date" {
		t.Fatalf("state after update = %+v", after)
	}
	if latestRequests.Load() != 3 {
		t.Fatalf("latest requests after refreshed GET = %d, want 3", latestRequests.Load())
	}
}

func TestStartupSeedsBundledThemesAndSetupSkipsThemeStep(t *testing.T) {
	seedDir := t.TempDir()
	writeServerSeedTheme(t, seedDir, "folio", updateTestThemeFiles("1.0.0", "SEEDED-STARTUP", "usxs/mote-theme-folio"))
	t.Setenv("MOTE_THEMES_SEED_DIR", seedDir)
	srv, c, themesDir := newSetupThemeTestServer(t, setupThemeServerOpts{})

	if entries := listDirEntries(t, themesDir); len(entries) != 1 || entries[0] != "folio" {
		t.Fatalf("seeded themes dir = %v", entries)
	}
	raw, err := os.ReadFile(filepath.Join(themesDir, "folio", "index.html"))
	if err != nil || !strings.Contains(string(raw), "SEEDED-STARTUP") {
		t.Fatalf("seeded theme file: %q %v", raw, err)
	}

	initial := fetchTestSetupStatus(t, c)
	if initial.Stage != config.StageSite || !initial.Theme.Available || initial.Theme.Active != "folio" || !initial.Steps[3].Done {
		t.Fatalf("initial status after seeding = %+v", initial)
	}
	setupDeferredAdmin(t, c)
	status := fetchTestSetupStatus(t, c)
	if status.Stage != config.StageTheme || !status.Theme.Available || !status.Steps[3].Done || status.Initialized {
		t.Fatalf("pending status after seeding = %+v", status)
	}
	code, resp, _ := c.call(http.MethodPost, "/api/setup/complete", map[string]any{})
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("complete after seeding = %d %+v", code, resp.Error)
	}
	var completed struct {
		Initialized  bool   `json:"initialized"`
		ThemeSkipped bool   `json:"theme_skipped"`
		Redirect     string `json:"redirect"`
	}
	_ = json.Unmarshal(resp.Data, &completed)
	if !completed.Initialized || completed.ThemeSkipped || completed.Redirect != "/" {
		t.Fatalf("completed = %+v", completed)
	}
	if code, body := fetchPublic(t, srv, "/"); code != http.StatusOK || !strings.Contains(string(body), "SEEDED-STARTUP") {
		t.Fatalf("public home after seeded setup = %d", code)
	}
}

func TestStartupSeedingPreservesExistingTheme(t *testing.T) {
	seedDir := t.TempDir()
	writeServerSeedTheme(t, seedDir, "folio", updateTestThemeFiles("9.9.9", "FROM-SEED", "usxs/mote-theme-folio"))
	writeServerSeedTheme(t, seedDir, "extra", map[string]string{
		"theme.json": `{"id":"extra","name":"Extra","version":"1.0.0"}`,
		"index.html": `<!doctype html><html><body>SEED-EXTRA</body></html>`,
	})
	t.Setenv("MOTE_THEMES_SEED_DIR", seedDir)
	_, _, themesDir := newSetupThemeTestServer(t, setupThemeServerOpts{
		themes: map[string]map[string]string{
			"folio": updateTestThemeFiles("1.0.0", "EXISTING-FOLIO", "usxs/mote-theme-folio"),
		},
	})
	entries := listDirEntries(t, themesDir)
	if len(entries) != 2 || !contains(entries, "folio") || !contains(entries, "extra") {
		t.Fatalf("themes dir entries = %v", entries)
	}
	existing, err := os.ReadFile(filepath.Join(themesDir, "folio", "index.html"))
	if err != nil || !strings.Contains(string(existing), "EXISTING-FOLIO") || strings.Contains(string(existing), "FROM-SEED") {
		t.Fatalf("existing folio overwritten: %q %v", existing, err)
	}
	extra, err := os.ReadFile(filepath.Join(themesDir, "extra", "index.html"))
	if err != nil || !strings.Contains(string(extra), "SEED-EXTRA") {
		t.Fatalf("missing seeded extra theme: %q %v", extra, err)
	}
}

func contains(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

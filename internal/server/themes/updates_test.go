package themes

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/usxs/mote/internal/theme"
	"github.com/usxs/mote/internal/version"
)

func writeThemeDir(t *testing.T, root, id, version, versionTag, repository string) {
	t.Helper()
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	meta := map[string]any{"id": id, "name": id, "version": versionTag}
	if repository != "" {
		meta["repository"] = repository
	}
	raw, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "theme.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html><html><body>theme</body></html>"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newUpdateTestService(t *testing.T, themesDir string, apiBase string, client *http.Client, cache *UpdateCache) *Service {
	t.Helper()
	if cache == nil {
		cache = NewUpdateCache()
	}
	return New(Deps{
		Manager:    func() *theme.Manager { return theme.NewManager(themesDir) },
		APIBase:    func() string { return apiBase },
		HTTPClient: func() *http.Client { return client },
		Updates:    cache,
	})
}

func TestCheckThemeUpdatesRelationsAndFields(t *testing.T) {
	themesDir := t.TempDir()
	writeThemeDir(t, themesDir, "upd", "1.0.0", "1.0.4", "owner/update")
	writeThemeDir(t, themesDir, "same", "1.0.0", "v1.0.4", "owner/same")
	writeThemeDir(t, themesDir, "ahead", "1.0.0", "2.0.0", "owner/ahead")
	writeThemeDir(t, themesDir, "none", "1.0.0", "1.0.4", "owner/none")
	writeThemeDir(t, themesDir, "draft", "1.0.0", "1.0.4", "owner/draft")
	writeThemeDir(t, themesDir, "pre", "1.0.0", "1.0.4", "owner/pre")
	writeThemeDir(t, themesDir, "rate", "1.0.0", "1.0.4", "owner/rate")
	writeThemeDir(t, themesDir, "forbidden", "1.0.0", "1.0.4", "owner/forbidden")
	writeThemeDir(t, themesDir, "broken", "1.0.0", "1.0.4", "owner/broken")
	writeThemeDir(t, themesDir, "badtag", "1.0.0", "1.0.4", "owner/badtag")
	writeThemeDir(t, themesDir, "badcur", "1.0.0", "not-a-version", "owner/badcur")
	writeThemeDir(t, themesDir, "norepo", "1.0.0", "1.0.4", "")
	writeThemeDir(t, themesDir, "badrepo", "1.0.0", "1.0.4", ".bad/repo")

	var mu sync.Mutex
	var paths []string
	headers := map[string]string{}
	var gh *httptest.Server
	gh = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		if headers["Accept"] == "" {
			headers["Accept"] = r.Header.Get("Accept")
			headers["User-Agent"] = r.Header.Get("User-Agent")
			headers["Authorization"] = r.Header.Get("Authorization")
		}
		mu.Unlock()
		writeJSON := func(v any) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(v)
		}
		switch r.URL.Path {
		case "/repos/owner/update/releases/latest":
			writeJSON(map[string]any{
				"tag_name": "v1.0.5", "html_url": "https://github.com/owner/update/releases/tag/v1.0.5",
				"published_at": "2026-01-02T03:04:05Z",
			})
		case "/repos/owner/same/releases/latest",
			"/repos/owner/ahead/releases/latest":
			writeJSON(map[string]any{"tag_name": "v1.0.4", "html_url": "https://example.test/v1.0.4"})
		case "/repos/owner/none/releases/latest":
			http.NotFound(w, r)
		case "/repos/owner/draft/releases/latest":
			writeJSON(map[string]any{"tag_name": "v9.9.9", "draft": true})
		case "/repos/owner/pre/releases/latest":
			writeJSON(map[string]any{"tag_name": "v9.9.9", "prerelease": true})
		case "/repos/owner/rate/releases/latest":
			http.Error(w, "rate limited", http.StatusTooManyRequests)
		case "/repos/owner/forbidden/releases/latest":
			http.Error(w, "forbidden", http.StatusForbidden)
		case "/repos/owner/broken/releases/latest":
			http.Error(w, "boom", http.StatusInternalServerError)
		case "/repos/owner/badtag/releases/latest":
			writeJSON(map[string]any{"tag_name": "nightly"})
		case "/repos/owner/badcur/releases/latest":
			writeJSON(map[string]any{"tag_name": "v2.0.0"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer gh.Close()
	_ = url.URL{}

	t.Setenv("MOTE_UPDATE_TOKEN", "secret-token")
	cache := NewUpdateCache()
	now := time.Unix(1_700_000_000, 0)
	cache.SetNow(func() time.Time { return now })
	svc := newUpdateTestService(t, themesDir, gh.URL, gh.Client(), cache)
	resp := svc.CheckThemeUpdates(context.Background(), false)
	if !resp.Enabled {
		t.Fatal("enabled must be true")
	}
	if len(resp.States) != 11 {
		t.Fatalf("states count = %d (%v), want 11", len(resp.States), resp.States)
	}
	if _, ok := resp.States["norepo"]; ok {
		t.Fatal("theme without repository must be skipped")
	}
	if _, ok := resp.States["badrepo"]; ok {
		t.Fatal("theme with invalid repository must be skipped")
	}

	upd := resp.States["upd"]
	if upd.ID != "upd" || upd.Repository != "owner/update" || upd.Current != "1.0.4" || upd.Latest != "1.0.5" ||
		!upd.HasUpdate || upd.Relation != "update_available" || upd.ReleaseURL != "https://github.com/owner/update/releases/tag/v1.0.5" ||
		upd.ReleasedAt != "2026-01-02T03:04:05Z" || upd.CheckedAt != now.Unix() || upd.Error != "" {
		t.Fatalf("update state = %+v", upd)
	}
	same := resp.States["same"]
	if same.Current != "1.0.4" || same.Latest != "1.0.4" || same.HasUpdate || same.Relation != "up_to_date" || same.Error != "" {
		t.Fatalf("same state = %+v", same)
	}
	ahead := resp.States["ahead"]
	if ahead.Current != "2.0.0" || ahead.Latest != "1.0.4" || ahead.HasUpdate || ahead.Relation != "ahead" || ahead.Error != "" {
		t.Fatalf("ahead state = %+v", ahead)
	}
	for _, id := range []string{"none", "draft", "pre"} {
		st := resp.States[id]
		if st.Relation != "no_release" || st.Latest != "" || st.HasUpdate || st.Error != "" || st.ReleaseURL != "" || st.ReleasedAt != "" {
			t.Fatalf("%s state = %+v", id, st)
		}
	}
	for _, id := range []string{"rate", "forbidden", "broken", "badtag", "badcur"} {
		st := resp.States[id]
		if st.Relation != "unknown" || st.Error == "" || st.HasUpdate || st.Latest != "" {
			t.Fatalf("%s state = %+v", id, st)
		}
	}
	if !strings.Contains(resp.States["rate"].Error, "限流") || !strings.Contains(resp.States["forbidden"].Error, "限流") {
		t.Fatalf("rate limit errors = %q / %q", resp.States["rate"].Error, resp.States["forbidden"].Error)
	}

	mu.Lock()
	for _, p := range paths {
		if strings.Contains(p, "/owner/badcur/") {
			t.Fatalf("invalid current version should not trigger network request: %q", p)
		}
	}
	if headers["Accept"] != "application/vnd.github+json" || headers["User-Agent"] != "Mote/"+version.Version || headers["Authorization"] != "Bearer secret-token" {
		t.Fatalf("request headers = %+v", headers)
	}
	mu.Unlock()
}

func TestCheckThemeUpdatesTokenOptional(t *testing.T) {
	themesDir := t.TempDir()
	writeThemeDir(t, themesDir, "upd", "1.0.0", "1.0.0", "owner/upd")
	var gotAuth string
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": "v1.0.0"})
	}))
	defer gh.Close()
	t.Setenv("MOTE_UPDATE_TOKEN", "")
	svc := newUpdateTestService(t, themesDir, gh.URL, gh.Client(), nil)
	resp := svc.CheckThemeUpdates(context.Background(), false)
	if gotAuth != "" {
		t.Fatalf("Authorization header = %q, want empty", gotAuth)
	}
	if resp.States["upd"].Relation != "up_to_date" {
		t.Fatalf("state = %+v", resp.States["upd"])
	}
}

func TestThemeUpdateCacheTTLsAndForce(t *testing.T) {
	cases := []struct {
		name         string
		status       int
		relation     string
		hasError     bool
		successTTL   time.Duration
		expireBefore time.Duration
		expireAfter  time.Duration
	}{
		{name: "success 6h", status: http.StatusOK, relation: "up_to_date", expireBefore: 6*time.Hour - time.Second, expireAfter: 6*time.Hour + time.Second},
		{name: "failure 10m", status: http.StatusInternalServerError, relation: "unknown", hasError: true, expireBefore: 10*time.Minute - time.Second, expireAfter: 10*time.Minute + time.Second},
		{name: "no release 1h", status: http.StatusNotFound, relation: "no_release", expireBefore: time.Hour - time.Second, expireAfter: time.Hour + time.Second},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			themesDir := t.TempDir()
			writeThemeDir(t, themesDir, "upd", "1.0.0", "1.0.0", "owner/upd")
			var requests atomic.Int32
			gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if tc.status != http.StatusOK {
					http.Error(w, "fail", tc.status)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": "v1.0.0"})
			}))
			defer gh.Close()
			cache := NewUpdateCache()
			now := time.Unix(1_700_000_000, 0)
			cache.SetNow(func() time.Time { return now })
			svc := newUpdateTestService(t, themesDir, gh.URL, gh.Client(), cache)

			first := svc.CheckThemeUpdates(context.Background(), false)
			st := first.States["upd"]
			if st.Relation != tc.relation || (st.Error != "") != tc.hasError {
				t.Fatalf("first state = %+v", st)
			}
			if requests.Load() != 1 {
				t.Fatalf("requests = %d, want 1", requests.Load())
			}

			now = now.Add(tc.expireBefore)
			svc.CheckThemeUpdates(context.Background(), false)
			if requests.Load() != 1 {
				t.Fatalf("requests before expiry = %d, want 1", requests.Load())
			}

			now = now.Add(tc.expireAfter - tc.expireBefore)
			svc.CheckThemeUpdates(context.Background(), false)
			if requests.Load() != 2 {
				t.Fatalf("requests after expiry = %d, want 2", requests.Load())
			}

			svc.CheckThemeUpdates(context.Background(), true)
			if requests.Load() != 3 {
				t.Fatalf("requests after force = %d, want 3", requests.Load())
			}
		})
	}
}

func TestCheckThemeUpdatesConcurrentSingleflight(t *testing.T) {
	themesDir := t.TempDir()
	writeThemeDir(t, themesDir, "upd", "1.0.0", "1.0.0", "owner/upd")
	var requests atomic.Int32
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		time.Sleep(50 * time.Millisecond)
		_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": "v1.0.0"})
	}))
	defer gh.Close()
	svc := newUpdateTestService(t, themesDir, gh.URL, gh.Client(), nil)
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make(chan string, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			resp := svc.CheckThemeUpdates(context.Background(), false)
			if resp.States["upd"].Relation != "up_to_date" {
				errs <- string(resp.States["upd"].Relation)
			}
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for msg := range errs {
		t.Fatalf("unexpected state relation: %s", msg)
	}
	if requests.Load() != 1 {
		t.Fatalf("concurrent requests = %d, want 1", requests.Load())
	}
}

func TestThemeUpdateCacheInvalidationAndClear(t *testing.T) {
	themesDir := t.TempDir()
	writeThemeDir(t, themesDir, "upd", "1.0.0", "1.0.0", "owner/upd")
	var requests atomic.Int32
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": "v1.0.0"})
	}))
	defer gh.Close()
	cache := NewUpdateCache()
	svc := newUpdateTestService(t, themesDir, gh.URL, gh.Client(), cache)
	svc.CheckThemeUpdates(context.Background(), false)
	svc.CheckThemeUpdates(context.Background(), false)
	if requests.Load() != 1 {
		t.Fatalf("requests = %d", requests.Load())
	}
	cache.InvalidateTheme("other")
	svc.CheckThemeUpdates(context.Background(), false)
	if requests.Load() != 1 {
		t.Fatalf("unrelated invalidation caused request: %d", requests.Load())
	}
	cache.InvalidateTheme("upd")
	svc.CheckThemeUpdates(context.Background(), false)
	if requests.Load() != 2 {
		t.Fatalf("requests after invalidate = %d, want 2", requests.Load())
	}
	cache.Clear()
	svc.CheckThemeUpdates(context.Background(), false)
	if requests.Load() != 3 {
		t.Fatalf("requests after clear = %d, want 3", requests.Load())
	}
}

func TestCheckThemeUpdatesSuccessTTLOverride(t *testing.T) {
	themesDir := t.TempDir()
	writeThemeDir(t, themesDir, "upd", "1.0.0", "1.0.0", "owner/upd")
	var requests atomic.Int32
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": "v1.0.0"})
	}))
	defer gh.Close()
	cache := NewUpdateCache()
	now := time.Unix(1_700_000_000, 0)
	cache.SetNow(func() time.Time { return now })
	cache.SetTTLs(time.Minute, time.Second, 2*time.Second)
	svc := newUpdateTestService(t, themesDir, gh.URL, gh.Client(), cache)
	svc.CheckThemeUpdates(context.Background(), false)
	now = now.Add(30 * time.Second)
	svc.CheckThemeUpdates(context.Background(), false)
	if requests.Load() != 1 {
		t.Fatalf("requests before custom ttl = %d", requests.Load())
	}
	now = now.Add(31 * time.Second)
	svc.CheckThemeUpdates(context.Background(), false)
	if requests.Load() != 2 {
		t.Fatalf("requests after custom ttl = %d", requests.Load())
	}
}

func TestOfficialThemePinnedTag(t *testing.T) {
	old := version.ThemeVersion
	t.Cleanup(func() { version.ThemeVersion = old })
	for _, tc := range []struct {
		pin  string
		want string
	}{
		{"", ""},
		{"latest", ""},
		{"LATEST", ""},
		{"v1.0.4", "v1.0.4"},
		{"1.0.4", "1.0.4"},
	} {
		version.ThemeVersion = tc.pin
		if got := OfficialThemePinnedTag(); got != tc.want {
			t.Fatalf("pin %q => %q, want %q", tc.pin, got, tc.want)
		}
	}
}

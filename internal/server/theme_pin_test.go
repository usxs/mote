package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/usxs/mote/internal/version"
)

func withPinnedThemeVersion(t *testing.T, pin string) {
	t.Helper()
	old := version.ThemeVersion
	t.Cleanup(func() { version.ThemeVersion = old })
	version.ThemeVersion = pin
}

func newPinnedOfficialFixture(t *testing.T, tag, version, marker string) (*httptest.Server, func() []string) {
	t.Helper()
	zipData := updateTestZip(t, updateTestThemeFiles(version, marker, "usxs/mote-theme-folio"))
	var mu sync.Mutex
	var paths []string
	tagPath := "/repos/usxs/mote-theme-folio/releases/tags/" + tag
	var gh *httptest.Server
	gh = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		switch r.URL.Path {
		case tagPath:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": tag,
				"draft":    false,
				"assets": []map[string]any{{
					"name":                 "folio.zip",
					"size":                 len(zipData),
					"browser_download_url": gh.URL + "/download/" + tag + "/folio.zip",
				}},
			})
		case "/download/" + tag + "/folio.zip":
			w.Header().Set("Content-Type", "application/zip")
			_, _ = w.Write(zipData)
		default:
			http.NotFound(w, r)
		}
	}))
	readPaths := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), paths...)
	}
	return gh, readPaths
}

func TestSetupOfficialThemeUsesPinnedVersion(t *testing.T) {
	withPinnedThemeVersion(t, "v1.0.4")
	srv, c, themesDir := newSetupThemeTestServer(t, setupThemeServerOpts{})
	setupDeferredAdmin(t, c)
	gh, readPaths := newPinnedOfficialFixture(t, "v1.0.4", "1.0.4", "PINNED-SETUP")
	defer gh.Close()
	srv.themeAPIBase = gh.URL
	srv.themeHTTPClient = gh.Client()

	code, resp, _ := c.call(http.MethodPost, "/api/setup/theme/official", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("pinned official install = %d %+v", code, resp.Error)
	}
	var installed struct {
		Theme          struct{ Version string } `json:"theme"`
		ReleaseVersion string                   `json:"release_version"`
	}
	if err := json.Unmarshal(resp.Data, &installed); err != nil {
		t.Fatal(err)
	}
	if installed.ReleaseVersion != "v1.0.4" || installed.Theme.Version != "1.0.4" {
		t.Fatalf("installed = %+v", installed)
	}
	wantPaths := []string{"/repos/usxs/mote-theme-folio/releases/tags/v1.0.4", "/download/v1.0.4/folio.zip"}
	if got := readPaths(); !reflect.DeepEqual(got, wantPaths) {
		t.Fatalf("paths = %v, want %v", got, wantPaths)
	}
	if entries := listDirEntries(t, themesDir); len(entries) != 1 || entries[0] != "folio" {
		t.Fatalf("themes dir = %v", entries)
	}
}

func TestAdminOfficialInstallUsesPinnedVersion(t *testing.T) {
	withPinnedThemeVersion(t, "v1.0.4")
	srv, c, _ := newSetupThemeTestServer(t, setupThemeServerOpts{})
	setupTestSiteAndDatabase(t, c)
	setupTestAdmin(t, c, false)
	gh, readPaths := newPinnedOfficialFixture(t, "v1.0.4", "1.0.4", "PINNED-ADMIN")
	defer gh.Close()
	srv.themeAPIBase = gh.URL
	srv.themeHTTPClient = gh.Client()

	code, resp, _ := c.call(http.MethodPost, "/api/admin/themes/install-official", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("admin pinned install = %d %+v", code, resp.Error)
	}
	var installed struct {
		ReleaseVersion string `json:"release_version"`
	}
	_ = json.Unmarshal(resp.Data, &installed)
	if installed.ReleaseVersion != "v1.0.4" {
		t.Fatalf("release_version = %q", installed.ReleaseVersion)
	}
	if got := readPaths(); len(got) != 2 || got[0] != "/repos/usxs/mote-theme-folio/releases/tags/v1.0.4" {
		t.Fatalf("admin pinned paths = %v", got)
	}
}

func TestThemeUpdateAlwaysUsesLatestEvenWhenPinned(t *testing.T) {
	withPinnedThemeVersion(t, "v1.0.4")
	srv, c := newUpdateTestServer(t)
	nextZip := updateTestZip(t, updateTestThemeFiles("2.0.0", "LATEST-UPDATE", "usxs/mote-theme-folio"))
	var paths []string
	var mu sync.Mutex
	var gh *httptest.Server
	gh = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		switch r.URL.Path {
		case "/repos/usxs/mote-theme-folio/releases/latest":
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

	code, resp, _ := c.call(http.MethodPost, "/api/admin/themes/folio/update", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("update while pinned = %d %+v", code, resp.Error)
	}
	var result struct {
		ReleaseVersion string `json:"release_version"`
		LatestVersion  string `json:"latest_version"`
	}
	_ = json.Unmarshal(resp.Data, &result)
	if result.ReleaseVersion != "v2.0.0" || result.LatestVersion != "2.0.0" {
		t.Fatalf("update result = %+v", result)
	}
	mu.Lock()
	got := append([]string(nil), paths...)
	mu.Unlock()
	want := []string{"/repos/usxs/mote-theme-folio/releases/latest", "/download/folio.zip"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("update paths = %v, want %v", got, want)
	}
	if code, body := fetchPublic(t, srv, "/"); code != http.StatusOK {
		t.Fatalf("public after update = %d", code)
	} else if !strings.Contains(string(body), "LATEST-UPDATE") {
		t.Fatal("updated marker missing")
	}
}

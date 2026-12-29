package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/usxs/mote/internal/config"
	"github.com/usxs/mote/internal/version"
)

func buildThemeZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create zip entry %s: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("write zip entry %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

func writeTempZip(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func themeMetadata(id, name, version string) string {
	return fmt.Sprintf(`{"id":%q,"name":%q,"version":%q}`, id, name, version)
}

func TestRunThemeInstallLocalZip(t *testing.T) {
	t.Run("root layout", func(t *testing.T) {
		dest := filepath.Join(t.TempDir(), "themes")
		data := buildThemeZip(t, map[string]string{
			"theme.json":   themeMetadata("custom-one", "Custom One", "2.1.0"),
			"index.html":   "<h1>custom one</h1>",
			"assets/a.css": "body{}",
		})
		zipPath := writeTempZip(t, "custom.zip", data)
		var out, errOut bytes.Buffer
		if err := runTheme([]string{"install", "--file", zipPath, "--dest", dest}, &out, &errOut); err != nil {
			t.Fatalf("runTheme install failed: %v (stderr=%s)", err, errOut.String())
		}
		wantPath := filepath.Join(dest, "custom-one")
		if !strings.Contains(out.String(), "Custom One") || !strings.Contains(out.String(), "2.1.0") || !strings.Contains(out.String(), wantPath) {
			t.Fatalf("unexpected output: %q", out.String())
		}
		if !strings.Contains(out.String(), "已安装") {
			t.Fatalf("expected installed message, got %q", out.String())
		}
		index, err := os.ReadFile(filepath.Join(wantPath, "index.html"))
		if err != nil {
			t.Fatal(err)
		}
		if string(index) != "<h1>custom one</h1>" {
			t.Fatalf("unexpected index.html: %q", index)
		}
		meta, err := os.ReadFile(filepath.Join(wantPath, "theme.json"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(meta), "custom-one") {
			t.Fatalf("unexpected theme.json: %q", meta)
		}
	})

	t.Run("single wrapper directory", func(t *testing.T) {
		dest := filepath.Join(t.TempDir(), "themes")
		data := buildThemeZip(t, map[string]string{
			"pkg/theme.json":      themeMetadata("wrapped-theme", "Wrapped Theme", "1.2.3"),
			"pkg/index.html":      "<h1>wrapped</h1>",
			"pkg/styles/main.css": "h1{}",
		})
		zipPath := writeTempZip(t, "wrapped.zip", data)
		var out, errOut bytes.Buffer
		if err := runTheme([]string{"install", "--file", zipPath, "--dest", dest}, &out, &errOut); err != nil {
			t.Fatalf("runTheme install failed: %v", err)
		}
		wantPath := filepath.Join(dest, "wrapped-theme")
		if _, err := os.Stat(filepath.Join(wantPath, "index.html")); err != nil {
			t.Fatalf("wrapped index.html missing: %v", err)
		}
		if _, err := os.Stat(filepath.Join(wantPath, "styles", "main.css")); err != nil {
			t.Fatalf("wrapped asset missing: %v", err)
		}
	})

	t.Run("file flag overrides env and ignores release env", func(t *testing.T) {
		dest := filepath.Join(t.TempDir(), "themes")
		data := buildThemeZip(t, map[string]string{
			"theme.json": themeMetadata("env-theme", "Env Theme", "1.0.0"),
			"index.html": "ok",
		})
		zipPath := writeTempZip(t, "env.zip", data)
		t.Setenv("MOTE_THEME_ZIP", filepath.Join(t.TempDir(), "missing.zip"))
		t.Setenv("MOTE_THEME_REPO", "not a repo")
		t.Setenv("MOTE_THEME_ASSET", "not-a-zip")
		t.Setenv("MOTE_THEME_VERSION", "bad/version")
		var out, errOut bytes.Buffer
		if err := runTheme([]string{"install", "--file", zipPath, "--dest", dest}, &out, &errOut); err != nil {
			t.Fatalf("install failed: %v", err)
		}
		if _, err := os.Stat(filepath.Join(dest, "env-theme", "index.html")); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("install from MOTE_THEME_ZIP", func(t *testing.T) {
		dest := filepath.Join(t.TempDir(), "themes")
		data := buildThemeZip(t, map[string]string{
			"theme.json": themeMetadata("from-env", "From Env", "1.0.0"),
			"index.html": "ok",
		})
		zipPath := writeTempZip(t, "env.zip", data)
		t.Setenv("MOTE_THEME_ZIP", zipPath)
		var out, errOut bytes.Buffer
		if err := runTheme([]string{"install", "--dest", dest}, &out, &errOut); err != nil {
			t.Fatalf("install failed: %v", err)
		}
		if _, err := os.Stat(filepath.Join(dest, "from-env", "index.html")); err != nil {
			t.Fatal(err)
		}
	})
}

func TestRunThemeInstallLocalErrors(t *testing.T) {
	parent := t.TempDir()
	dest := filepath.Join(parent, "themes")

	t.Run("missing file", func(t *testing.T) {
		var out, errOut bytes.Buffer
		err := runTheme([]string{"install", "--file", filepath.Join(parent, "nope.zip"), "--dest", dest}, &out, &errOut)
		if err == nil || !strings.Contains(err.Error(), "读取本地主题包") {
			t.Fatalf("expected read error, got %v", err)
		}
	})

	t.Run("directory instead of file", func(t *testing.T) {
		var out, errOut bytes.Buffer
		err := runTheme([]string{"install", "--file", parent, "--dest", dest}, &out, &errOut)
		if err == nil || !strings.Contains(err.Error(), "不是普通文件") {
			t.Fatalf("expected regular file error, got %v", err)
		}
	})

	t.Run("invalid zip", func(t *testing.T) {
		zipPath := writeTempZip(t, "bad.zip", []byte("not a zip"))
		var out, errOut bytes.Buffer
		err := runTheme([]string{"install", "--file", zipPath, "--dest", dest}, &out, &errOut)
		if err == nil || !strings.Contains(err.Error(), "无法读取 zip") {
			t.Fatalf("expected invalid zip error, got %v", err)
		}
	})

	t.Run("missing theme.json", func(t *testing.T) {
		zipPath := writeTempZip(t, "no-meta.zip", buildThemeZip(t, map[string]string{
			"index.html": "only html",
		}))
		var out, errOut bytes.Buffer
		err := runTheme([]string{"install", "--file", zipPath, "--dest", dest}, &out, &errOut)
		if err == nil || !strings.Contains(err.Error(), "theme.json") {
			t.Fatalf("expected missing theme.json error, got %v", err)
		}
	})

	t.Run("zip slip", func(t *testing.T) {
		zipPath := writeTempZip(t, "slip.zip", buildThemeZip(t, map[string]string{
			"theme.json":  themeMetadata("slip", "Slip", "1.0.0"),
			"index.html":  "ok",
			"../evil.txt": "escaped",
		}))
		var out, errOut bytes.Buffer
		err := runTheme([]string{"install", "--file", zipPath, "--dest", dest}, &out, &errOut)
		if err == nil || !strings.Contains(err.Error(), "路径") {
			t.Fatalf("expected zip slip error, got %v", err)
		}
		if _, statErr := os.Stat(filepath.Join(parent, "evil.txt")); !os.IsNotExist(statErr) {
			t.Fatalf("zip slip wrote outside destination: %v", statErr)
		}
		if _, statErr := os.Stat(filepath.Join(dest, "slip")); !os.IsNotExist(statErr) {
			t.Fatalf("invalid theme should not be installed")
		}
		assertNoTempDirs(t, dest)
	})
}

func assertNoTempDirs(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return
		}
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".install-") || strings.HasPrefix(entry.Name(), ".backup-") {
			t.Fatalf("staging/backup directory left behind: %s", entry.Name())
		}
	}
}

func TestRunThemeInstallLocalAtomicReplace(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "themes")
	v1 := writeTempZip(t, "v1.zip", buildThemeZip(t, map[string]string{
		"theme.json": themeMetadata("atomic", "Atomic Theme", "1.0.0"),
		"index.html": "version one",
	}))
	v2 := writeTempZip(t, "v2.zip", buildThemeZip(t, map[string]string{
		"theme.json": themeMetadata("atomic", "Atomic Theme", "2.0.0"),
		"index.html": "version two",
	}))
	bad := writeTempZip(t, "bad.zip", buildThemeZip(t, map[string]string{
		"theme.json": themeMetadata("atomic", "Atomic Theme", "3.0.0"),
	}))

	var out, errOut bytes.Buffer
	if err := runTheme([]string{"install", "--file", v1, "--dest", dest}, &out, &errOut); err != nil {
		t.Fatalf("install v1: %v", err)
	}
	out.Reset()
	if err := runTheme([]string{"install", "--file", v2, "--dest", dest}, &out, &errOut); err != nil {
		t.Fatalf("replace with v2: %v", err)
	}
	if !strings.Contains(out.String(), "已更新") || !strings.Contains(out.String(), "2.0.0") {
		t.Fatalf("unexpected replace output: %q", out.String())
	}
	indexPath := filepath.Join(dest, "atomic", "index.html")
	if got, err := os.ReadFile(indexPath); err != nil || string(got) != "version two" {
		t.Fatalf("v2 not installed: %q, %v", got, err)
	}
	assertNoTempDirs(t, dest)

	out.Reset()
	if err := runTheme([]string{"install", "--file", bad, "--dest", dest}, &out, &errOut); err == nil {
		t.Fatal("expected invalid replacement to fail")
	}
	if got, err := os.ReadFile(indexPath); err != nil || string(got) != "version two" {
		t.Fatalf("failed replace should preserve old theme: %q, %v", got, err)
	}
	assertNoTempDirs(t, dest)
}

func TestResolveThemeDest(t *testing.T) {
	t.Run("dest flag wins and is absolute", func(t *testing.T) {
		base := t.TempDir()
		t.Setenv("MOTE_THEMES_DIR", filepath.Join(base, "env-themes"))
		t.Setenv("MOTE_DATA_DIR", filepath.Join(base, "env-data"))
		got, err := resolveThemeDest(filepath.Join(base, "explicit"), "", themeRunnerDeps{
			loadConfig: func(string) (*config.Config, error) {
				t.Fatal("loadConfig should not be called when --dest is set")
				return nil, nil
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		if got != filepath.Join(base, "explicit") {
			t.Fatalf("got %q", got)
		}
		if _, err := os.Stat(filepath.Join(base, "env-data")); !os.IsNotExist(err) {
			t.Fatalf("--dest should not create data dir: %v", err)
		}
	})

	t.Run("MOTE_THEMES_DIR", func(t *testing.T) {
		base := t.TempDir()
		themesDir := filepath.Join(base, "env-themes")
		t.Setenv("MOTE_THEMES_DIR", themesDir)
		t.Setenv("MOTE_DATA_DIR", filepath.Join(base, "env-data"))
		deps := themeRunnerDeps{}.withDefaults()
		got, err := resolveThemeDest("", "", deps)
		if err != nil {
			t.Fatal(err)
		}
		if got != themesDir {
			t.Fatalf("got %q want %q", got, themesDir)
		}
	})

	t.Run("MOTE_DATA_DIR fallback without touching data dir", func(t *testing.T) {
		base := t.TempDir()
		dataDir := filepath.Join(base, "env-data")
		t.Setenv("MOTE_THEMES_DIR", "")
		t.Setenv("MOTE_DATA_DIR", dataDir)
		deps := themeRunnerDeps{
			executable: func() (string, error) { return "", fmt.Errorf("no executable") },
			loadConfig: config.LoadReadOnly,
		}.withDefaults()
		got, err := resolveThemeDest("", "", deps)
		if err != nil {
			t.Fatal(err)
		}
		if got != filepath.Join(dataDir, "themes") {
			t.Fatalf("got %q", got)
		}
		if _, err := os.Stat(dataDir); !os.IsNotExist(err) {
			t.Fatalf("read-only config resolution must not create data dir: %v", err)
		}
	})

	t.Run("data-dir flag overrides env", func(t *testing.T) {
		base := t.TempDir()
		envData := filepath.Join(base, "env-data")
		flagData := filepath.Join(base, "flag-data")
		t.Setenv("MOTE_THEMES_DIR", "")
		t.Setenv("MOTE_DATA_DIR", envData)
		deps := themeRunnerDeps{
			executable: func() (string, error) { return "", fmt.Errorf("no executable") },
			loadConfig: config.LoadReadOnly,
		}.withDefaults()
		got, err := resolveThemeDest("", flagData, deps)
		if err != nil {
			t.Fatal(err)
		}
		if got != filepath.Join(flagData, "themes") {
			t.Fatalf("got %q", got)
		}
		if _, err := os.Stat(envData); !os.IsNotExist(err) {
			t.Fatalf("env data dir should not be created: %v", err)
		}
	})

	t.Run("executable-adjacent themes", func(t *testing.T) {
		base := t.TempDir()
		binDir := filepath.Join(base, "bin")
		if err := os.MkdirAll(binDir, 0o755); err != nil {
			t.Fatal(err)
		}
		exePath := filepath.Join(binDir, "mote")
		if err := os.WriteFile(exePath, []byte("binary"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("MOTE_THEMES_DIR", "")
		t.Setenv("MOTE_DATA_DIR", filepath.Join(base, "data"))
		deps := themeRunnerDeps{
			executable: func() (string, error) { return exePath, nil },
			loadConfig: config.LoadReadOnly,
		}.withDefaults()
		got, err := resolveThemeDest("", "", deps)
		if err != nil {
			t.Fatal(err)
		}
		if got != filepath.Join(binDir, "themes") {
			t.Fatalf("got %q want %q", got, filepath.Join(binDir, "themes"))
		}
	})
}

func TestThemeDownloadSuccess(t *testing.T) {
	zipData := buildThemeZip(t, map[string]string{
		"theme.json": themeMetadata("folio", "Mote Folio", "1.2.0"),
		"index.html": "<h1>folio</h1>",
	})
	var gotPath, gotUA string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotUA = r.UserAgent()
		w.Header().Set("Content-Type", "application/zip")
		_, _ = w.Write(zipData)
	}))
	defer server.Close()

	t.Setenv("MOTE_PROXIES", "")
	t.Setenv("MOTE_THEME_ZIP", "")
	dest := filepath.Join(t.TempDir(), "themes")
	var out, errOut bytes.Buffer
	deps := themeRunnerDeps{
		httpClient: server.Client(),
		githubBase: server.URL,
		version:    "9.9.9",
	}
	if err := runThemeWith(deps, []string{"install", "--dest", dest}, &out, &errOut); err != nil {
		t.Fatalf("install failed: %v", err)
	}
	if gotPath != "/usxs/mote-theme-folio/releases/latest/download/folio.zip" {
		t.Fatalf("unexpected path: %q", gotPath)
	}
	if gotUA != "Mote/9.9.9" {
		t.Fatalf("unexpected UA: %q", gotUA)
	}
	wantPath := filepath.Join(dest, "folio")
	if !strings.Contains(out.String(), "Mote Folio") || !strings.Contains(out.String(), "1.2.0") || !strings.Contains(out.String(), wantPath) {
		t.Fatalf("unexpected output: %q", out.String())
	}
	if _, err := os.Stat(filepath.Join(wantPath, "index.html")); err != nil {
		t.Fatal(err)
	}
}

func TestThemeDownloadTagAndFlags(t *testing.T) {
	zipData := buildThemeZip(t, map[string]string{
		"theme.json": themeMetadata("folio", "Mote Folio", "1.0.0"),
		"index.html": "ok",
	})
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write(zipData)
	}))
	defer server.Close()

	t.Setenv("MOTE_PROXIES", "")
	t.Setenv("MOTE_THEME_ZIP", "")
	t.Setenv("MOTE_THEME_VERSION", "1.0.0")
	t.Setenv("MOTE_THEME_REPO", "owner/repo")
	t.Setenv("MOTE_THEME_ASSET", "custom.zip")
	dest := filepath.Join(t.TempDir(), "themes")
	var out, errOut bytes.Buffer
	deps := themeRunnerDeps{
		httpClient: server.Client(),
		githubBase: server.URL,
		version:    "1.1.1",
	}
	if err := runThemeWith(deps, []string{"install", "--dest", dest}, &out, &errOut); err != nil {
		t.Fatalf("install failed: %v", err)
	}
	if gotPath != "/owner/repo/releases/download/v1.0.0/custom.zip" {
		t.Fatalf("unexpected path: %q", gotPath)
	}

	// CLI flags take precedence over the environment.
	gotPath = ""
	if err := runThemeWith(deps, []string{"install", "--dest", dest, "--version", "v2.0.0", "--repo", "other/theme", "--asset", "other.zip"}, &out, &errOut); err != nil {
		t.Fatalf("install with flags failed: %v", err)
	}
	if gotPath != "/other/theme/releases/download/v2.0.0/other.zip" {
		t.Fatalf("unexpected flag path: %q", gotPath)
	}
}

func TestThemeDownloadOfficialIDRejected(t *testing.T) {
	zipData := buildThemeZip(t, map[string]string{
		"theme.json": themeMetadata("evil", "Not Folio", "1.0.0"),
		"index.html": "not folio",
	})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(zipData)
	}))
	defer server.Close()

	t.Setenv("MOTE_PROXIES", "")
	t.Setenv("MOTE_THEME_ZIP", "")
	dest := filepath.Join(t.TempDir(), "themes")
	var out, errOut bytes.Buffer
	deps := themeRunnerDeps{
		httpClient: server.Client(),
		githubBase: server.URL,
		version:    "1.1.1",
	}
	err := runThemeWith(deps, []string{"install", "--dest", dest}, &out, &errOut)
	if err == nil || !strings.Contains(err.Error(), "预期主题 folio") {
		t.Fatalf("expected expected-id error, got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dest, "evil")); !os.IsNotExist(statErr) {
		t.Fatalf("non-folio package must not be installed")
	}
}

func TestThemeDownloadProxyFallback(t *testing.T) {
	zipData := buildThemeZip(t, map[string]string{
		"theme.json": themeMetadata("folio", "Mote Folio", "1.0.0"),
		"index.html": "ok",
	})
	var directHits, proxy1Hits, proxy2Hits int32
	direct := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&directHits, 1)
		http.Error(w, "direct blocked", http.StatusBadGateway)
	}))
	defer direct.Close()
	proxy1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&proxy1Hits, 1)
		http.Error(w, "proxy1 blocked", http.StatusBadGateway)
	}))
	defer proxy1.Close()
	proxy2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&proxy2Hits, 1)
		_, _ = w.Write(zipData)
	}))
	defer proxy2.Close()

	t.Setenv("MOTE_PROXIES", proxy1.URL+" "+proxy2.URL)
	t.Setenv("MOTE_THEME_ZIP", "")
	dest := filepath.Join(t.TempDir(), "themes")
	var out, errOut bytes.Buffer
	deps := themeRunnerDeps{
		httpClient: direct.Client(),
		githubBase: direct.URL,
		version:    "1.1.1",
	}
	if err := runThemeWith(deps, []string{"install", "--dest", dest}, &out, &errOut); err != nil {
		t.Fatalf("install via proxy fallback failed: %v", err)
	}
	if atomic.LoadInt32(&directHits) != 1 || atomic.LoadInt32(&proxy1Hits) != 1 || atomic.LoadInt32(&proxy2Hits) != 1 {
		t.Fatalf("unexpected hit counts: direct=%d proxy1=%d proxy2=%d", directHits, proxy1Hits, proxy2Hits)
	}
	if _, err := os.Stat(filepath.Join(dest, "folio", "index.html")); err != nil {
		t.Fatal(err)
	}
}

func TestThemeDownloadErrors(t *testing.T) {
	newDeps := func(t *testing.T, handler http.Handler) (themeRunnerDeps, *httptest.Server) {
		t.Helper()
		server := httptest.NewServer(handler)
		t.Cleanup(server.Close)
		t.Setenv("MOTE_PROXIES", "")
		t.Setenv("MOTE_THEME_ZIP", "")
		return themeRunnerDeps{
			httpClient: server.Client(),
			githubBase: server.URL,
			version:    "1.1.1",
		}, server
	}

	t.Run("http error", func(t *testing.T) {
		deps, _ := newDeps(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.NotFound(w, r)
		}))
		dest := filepath.Join(t.TempDir(), "themes")
		var out, errOut bytes.Buffer
		err := runThemeWith(deps, []string{"install", "--dest", dest}, &out, &errOut)
		if err == nil || !strings.Contains(err.Error(), "HTTP 404") || !strings.Contains(err.Error(), "MOTE_PROXIES") || !strings.Contains(err.Error(), "--file folio.zip") {
			t.Fatalf("expected actionable HTTP error, got %v", err)
		}
	})

	t.Run("empty response", func(t *testing.T) {
		deps, _ := newDeps(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		dest := filepath.Join(t.TempDir(), "themes")
		var out, errOut bytes.Buffer
		err := runThemeWith(deps, []string{"install", "--dest", dest}, &out, &errOut)
		if err == nil || !strings.Contains(err.Error(), "响应内容为空") {
			t.Fatalf("expected empty response error, got %v", err)
		}
	})

	t.Run("non zip response", func(t *testing.T) {
		deps, _ := newDeps(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("<html>not a zip</html>"))
		}))
		dest := filepath.Join(t.TempDir(), "themes")
		var out, errOut bytes.Buffer
		err := runThemeWith(deps, []string{"install", "--dest", dest}, &out, &errOut)
		if err == nil || !strings.Contains(err.Error(), "无法读取 zip") {
			t.Fatalf("expected non-zip install error, got %v", err)
		}
	})

	t.Run("content-length over 30MB", func(t *testing.T) {
		deps, _ := newDeps(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", strconv.FormatInt(themeMaxDownloadSize+1, 10))
			w.WriteHeader(http.StatusOK)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}))
		dest := filepath.Join(t.TempDir(), "themes")
		var out, errOut bytes.Buffer
		err := runThemeWith(deps, []string{"install", "--dest", dest}, &out, &errOut)
		if err == nil || !strings.Contains(err.Error(), "30MB") {
			t.Fatalf("expected size limit error, got %v", err)
		}
	})

	t.Run("streamed body exceeds limit", func(t *testing.T) {
		deps, _ := newDeps(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write(bytes.Repeat([]byte("a"), 1024))
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			_, _ = w.Write(bytes.Repeat([]byte("b"), 1025))
		}))
		deps.maxDownloadBytes = 2048
		dest := filepath.Join(t.TempDir(), "themes")
		var out, errOut bytes.Buffer
		err := runThemeWith(deps, []string{"install", "--dest", dest}, &out, &errOut)
		if err == nil || !strings.Contains(err.Error(), "2048 字节") {
			t.Fatalf("expected streamed size error, got %v", err)
		}
	})

	t.Run("request timeout", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-time.After(200 * time.Millisecond):
			case <-r.Context().Done():
			}
		}))
		defer server.Close()
		t.Setenv("MOTE_PROXIES", "")
		t.Setenv("MOTE_THEME_ZIP", "")
		deps := themeRunnerDeps{
			httpClient: &http.Client{Timeout: 30 * time.Millisecond},
			githubBase: server.URL,
			version:    "1.1.1",
		}
		dest := filepath.Join(t.TempDir(), "themes")
		var out, errOut bytes.Buffer
		start := time.Now()
		err := runThemeWith(deps, []string{"install", "--dest", dest}, &out, &errOut)
		if err == nil {
			t.Fatal("expected timeout error")
		}
		if time.Since(start) > time.Second {
			t.Fatalf("timeout took too long: %v", time.Since(start))
		}
	})

	t.Run("proxy env empty means direct only", func(t *testing.T) {
		orig, hadOrig := os.LookupEnv("MOTE_PROXIES")
		t.Cleanup(func() {
			if hadOrig {
				_ = os.Setenv("MOTE_PROXIES", orig)
			} else {
				_ = os.Unsetenv("MOTE_PROXIES")
			}
		})
		_ = os.Unsetenv("MOTE_PROXIES")
		if got := themeProxyPrefixes(); len(got) != len(themeDefaultProxies) {
			t.Fatalf("expected default proxies, got %v", got)
		}
		t.Setenv("MOTE_PROXIES", "")
		if got := themeProxyPrefixes(); len(got) != 0 {
			t.Fatalf("expected direct only, got %v", got)
		}
	})
}

func TestThemeCommandParsing(t *testing.T) {
	t.Run("help", func(t *testing.T) {
		var out, errOut bytes.Buffer
		if err := runTheme(nil, &out, &errOut); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "mote theme install") {
			t.Fatalf("unexpected help: %q", out.String())
		}

		out.Reset()
		if err := runTheme([]string{"install", "-h"}, &out, &errOut); err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"--dest", "--file", "--version", "--repo", "--asset", "--data-dir", "MOTE_PROXIES"} {
			if !strings.Contains(out.String(), want) {
				t.Fatalf("install help missing %q: %q", want, out.String())
			}
		}
	})

	t.Run("unknown command", func(t *testing.T) {
		var out, errOut bytes.Buffer
		err := runTheme([]string{"bogus"}, &out, &errOut)
		if err == nil || !strings.Contains(err.Error(), "未知命令") || !strings.Contains(err.Error(), "用法: mote theme") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("unknown flag and positional arg", func(t *testing.T) {
		var out, errOut bytes.Buffer
		err := runTheme([]string{"install", "--bogus"}, &out, &errOut)
		if err == nil || !strings.Contains(err.Error(), "参数错误") || !strings.Contains(err.Error(), "用法: mote theme install") {
			t.Fatalf("unexpected flag error: %v", err)
		}
		err = runTheme([]string{"install", "unexpected"}, &out, &errOut)
		if err == nil || !strings.Contains(err.Error(), "未知参数") || !strings.Contains(err.Error(), "用法: mote theme install") {
			t.Fatalf("unexpected arg error: %v", err)
		}
	})

	t.Run("validation", func(t *testing.T) {
		for _, repo := range []string{"", "noslash", "owner/repo/extra", "../x", "owner/..", "owner/repo?x=1"} {
			if err := validateThemeRepo(repo); err == nil {
				t.Fatalf("repo %q should be rejected", repo)
			}
		}
		for _, repo := range []string{"usxs/mote-theme-folio", "owner/repo.name"} {
			if err := validateThemeRepo(repo); err != nil {
				t.Fatalf("repo %q should be accepted: %v", repo, err)
			}
		}
		for _, asset := range []string{"", "folio.txt", "../folio.zip", "dir/folio.zip", "folio.zip?x=1"} {
			if err := validateThemeAsset(asset); err == nil {
				t.Fatalf("asset %q should be rejected", asset)
			}
		}
		if err := validateThemeAsset("folio.zip"); err != nil {
			t.Fatalf("valid asset rejected: %v", err)
		}
		for _, version := range []string{"bad tag", "1.0/../../x", "v1.0?x=1", ".."} {
			if _, err := themeReleaseTag(version); err == nil {
				t.Fatalf("version %q should be rejected", version)
			}
		}
		tag, err := themeReleaseTag("latest")
		if err != nil || tag != "latest" {
			t.Fatalf("latest: %q, %v", tag, err)
		}
		tag, err = themeReleaseTag("1.2.3")
		if err != nil || tag != "v1.2.3" {
			t.Fatalf("1.2.3: %q, %v", tag, err)
		}
		tag, err = themeReleaseTag("v1.2.3")
		if err != nil || tag != "v1.2.3" {
			t.Fatalf("v1.2.3: %q, %v", tag, err)
		}
	})

	t.Run("release URL", func(t *testing.T) {
		u, err := themeReleaseURL("https://github.com/", "usxs/mote-theme-folio", "latest", "folio.zip")
		if err != nil {
			t.Fatal(err)
		}
		if u != "https://github.com/usxs/mote-theme-folio/releases/latest/download/folio.zip" {
			t.Fatalf("unexpected latest URL: %s", u)
		}
		u, err = themeReleaseURL("https://github.com", "owner/repo", "v1.0.0", "custom.zip")
		if err != nil {
			t.Fatal(err)
		}
		if u != "https://github.com/owner/repo/releases/download/v1.0.0/custom.zip" {
			t.Fatalf("unexpected tag URL: %s", u)
		}
		if _, err := themeReleaseURL("ftp://example.com", "owner/repo", "latest", "folio.zip"); err == nil {
			t.Fatal("expected invalid base URL error")
		}
	})
}

func TestThemeCandidateURLs(t *testing.T) {
	direct := "https://github.com/usxs/mote-theme-folio/releases/latest/download/folio.zip"
	got := themeCandidateURLs(direct, []string{"https://ghproxy.net/", "https://ghfast.top//"})
	want := []string{
		direct,
		"https://ghproxy.net/" + direct,
		"https://ghfast.top/" + direct,
	}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("candidate %d: got %q want %q", i, got[i], want[i])
		}
	}
}

func TestThemeDownloadUsesBuildPinnedVersionByDefault(t *testing.T) {
	old := version.ThemeVersion
	t.Cleanup(func() { version.ThemeVersion = old })

	zipData := buildThemeZip(t, map[string]string{
		"theme.json": themeMetadata("folio", "Mote Folio", "1.0.4"),
		"index.html": "ok",
	})
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write(zipData)
	}))
	defer server.Close()

	t.Setenv("MOTE_PROXIES", "")
	t.Setenv("MOTE_THEME_ZIP", "")
	t.Setenv("MOTE_THEME_VERSION", "")
	t.Setenv("MOTE_THEME_REPO", "")
	t.Setenv("MOTE_THEME_ASSET", "")
	dest := filepath.Join(t.TempDir(), "themes")
	deps := themeRunnerDeps{
		httpClient: server.Client(),
		githubBase: server.URL,
		version:    "1.1.1",
	}
	run := func(extra ...string) {
		t.Helper()
		gotPath = ""
		var out, errOut bytes.Buffer
		args := append([]string{"install", "--dest", dest}, extra...)
		if err := runThemeWith(deps, args, &out, &errOut); err != nil {
			t.Fatalf("install %v failed: %v (stderr=%s)", extra, err, errOut.String())
		}
	}

	version.ThemeVersion = "v1.0.4"
	run()
	if gotPath != "/usxs/mote-theme-folio/releases/download/v1.0.4/folio.zip" {
		t.Fatalf("pinned path = %q", gotPath)
	}

	run("--version", "1.2.0")
	if gotPath != "/usxs/mote-theme-folio/releases/download/v1.2.0/folio.zip" {
		t.Fatalf("explicit version path = %q", gotPath)
	}

	version.ThemeVersion = "latest"
	run()
	if gotPath != "/usxs/mote-theme-folio/releases/latest/download/folio.zip" {
		t.Fatalf("latest pin path = %q", gotPath)
	}

	version.ThemeVersion = ""
	run()
	if gotPath != "/usxs/mote-theme-folio/releases/latest/download/folio.zip" {
		t.Fatalf("empty pin path = %q", gotPath)
	}
}

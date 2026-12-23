package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDefaultAndSave(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MOTE_DATA_DIR", dir)
	t.Setenv("MOTE_LISTEN", "")
	t.Setenv("MOTE_ADMIN_PATH", "")
	t.Setenv("MOTE_DB_DRIVER", "")
	t.Setenv("MOTE_DB_DSN", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.DataDir != dir {
		t.Fatalf("data dir = %q, want %q", cfg.DataDir, dir)
	}
	if cfg.Listen != ":8787" || cfg.AdminPath != DefaultAdminPath || cfg.Database.Driver != "sqlite" || cfg.SetupStage != StageSite {
		t.Fatalf("defaults = %+v", cfg)
	}

	cfg.PendingSite = &SiteSetup{Name: "Mote", SiteURL: "https://blog.example.com"}
	cfg.Database = Database{Driver: "sqlite"}
	if err := cfg.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}
	info, err := os.Stat(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o", info.Mode().Perm())
	}

	reloaded, err := Load()
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.PendingSite == nil || reloaded.PendingSite.Name != "Mote" {
		t.Fatalf("pending site lost: %+v", reloaded.PendingSite)
	}
	if reloaded.AdminPath != DefaultAdminPath {
		t.Fatalf("admin path = %q", reloaded.AdminPath)
	}
}

func TestNormalizeAdminPath(t *testing.T) {
	valid := map[string]string{
		"":                  DefaultAdminPath,
		"admin":             "/admin",
		"/my-secret-panel/": "/my-secret-panel",
		"my-secret-panel":   "/my-secret-panel",
		"/ops/console//":    "/ops/console",
		"/administrator":    "/administrator",
		"/api2":             "/api2",
		"/a_b.c~d-e":        "/a_b.c~d-e",
		"/control-panel":    "/control-panel",
		"/manage-center/":   "/manage-center",
	}
	for raw, want := range valid {
		got, err := NormalizeAdminPath(raw)
		if err != nil {
			t.Errorf("NormalizeAdminPath(%q): %v", raw, err)
			continue
		}
		if got != want {
			t.Errorf("NormalizeAdminPath(%q) = %q, want %q", raw, got, want)
		}
	}

	invalid := []string{
		"/", "///", "..", "/foo/../bar", "/foo?bar", "/foo#bar", "/foo//bar",
		"/foo bar", "/管理", `/\foo`, "/foo/./bar",
		"/api", "/api/v1", "/media/x", "/setup", "/setup/x", "/assets",
		"/search", "/healthz", "/feed.xml", "/rss.xml", "/sitemap", "/sitemap/2",
		"/robots.txt", "/.well-known", "/.well-known/tdmrep.json",
		"/post", "/posts", "/posts/2026", "/POST", "/Login", "/home",
		"/index", "/settings", "/uploads", "/favicon.ico", "/%2e%2e/admin",
	}
	for _, raw := range invalid {
		if _, err := NormalizeAdminPath(raw); err == nil {
			t.Errorf("NormalizeAdminPath(%q) should fail", raw)
		}
	}
}

func TestLoadNormalizesAdminPath(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MOTE_DATA_DIR", dir)
	t.Setenv("MOTE_ADMIN_PATH", "")
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"admin_path":"ops-panel/"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.AdminPath != "/ops-panel" {
		t.Fatalf("admin path = %q", cfg.AdminPath)
	}
}

func TestEnvironmentOverrides(t *testing.T) {
	t.Setenv("MOTE_DATA_DIR", t.TempDir())
	t.Setenv("MOTE_LISTEN", "127.0.0.1:9999")
	t.Setenv("MOTE_ADMIN_PATH", "my-secret-panel/")
	t.Setenv("MOTE_DB_DRIVER", "mysql")
	t.Setenv("MOTE_DB_DSN", "user:pass@tcp(db:3306)/mote")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Listen != "127.0.0.1:9999" {
		t.Fatalf("listen = %q", cfg.Listen)
	}
	if cfg.AdminPath != "/my-secret-panel" {
		t.Fatalf("admin path = %q", cfg.AdminPath)
	}
	if cfg.Database.Driver != "mysql" || cfg.Database.DSN != "user:pass@tcp(db:3306)/mote" {
		t.Fatalf("database = %+v", cfg.Database)
	}
	if !cfg.AdminPathLocked() {
		t.Fatal("admin path should be locked by MOTE_ADMIN_PATH")
	}
}

func TestRetiredAdminPaths(t *testing.T) {
	got := NormalizeRetiredAdminPaths([]string{"/admin", "admin/", "/old-panel", "/api", "/old-panel", ""}, "/control-panel")
	want := []string{"/admin", "/old-panel"}
	if len(got) != len(want) {
		t.Fatalf("retired paths = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("retired paths = %#v, want %#v", got, want)
		}
	}
	got = NormalizeRetiredAdminPaths([]string{"/admin", "/control-panel"}, "/control-panel")
	if len(got) != 1 || got[0] != "/admin" {
		t.Fatalf("active path must not be retired: %#v", got)
	}
}

func TestInvalidDriverRejected(t *testing.T) {
	t.Setenv("MOTE_DATA_DIR", t.TempDir())
	t.Setenv("MOTE_ADMIN_PATH", "")
	t.Setenv("MOTE_DB_DRIVER", "postgres")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for unsupported driver")
	}
}

func TestInvalidAdminPathRejected(t *testing.T) {
	t.Setenv("MOTE_DATA_DIR", t.TempDir())
	t.Setenv("MOTE_ADMIN_PATH", "/api/v1")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for conflicting admin path")
	}
}

func TestMarkInitialized(t *testing.T) {
	t.Setenv("MOTE_DATA_DIR", t.TempDir())
	t.Setenv("MOTE_ADMIN_PATH", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.MarkInitialized()
	if !cfg.Initialized || cfg.SetupStage != StageDone {
		t.Fatalf("mark initialized: %+v", cfg)
	}
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !reloaded.Initialized || reloaded.SetupStage != StageDone {
		t.Fatalf("persisted: %+v", reloaded)
	}
}

func TestDemoEnvIsOptIn(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  bool
	}{
		{"", false},
		{"0", false},
		{"false", false},
		{"off", false},
		{"1", true},
		{"true", true},
		{"on", true},
		{"YES", true},
	} {
		t.Setenv("MOTE_DATA_DIR", t.TempDir())
		t.Setenv("MOTE_DEMO", tc.value)
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Demo != tc.want {
			t.Errorf("MOTE_DEMO=%q demo=%v, want %v", tc.value, cfg.Demo, tc.want)
		}
	}
}

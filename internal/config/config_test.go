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
	t.Setenv("MOTE_DB_DRIVER", "")
	t.Setenv("MOTE_DB_DSN", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.DataDir != dir {
		t.Fatalf("data dir = %q, want %q", cfg.DataDir, dir)
	}
	if cfg.Listen != ":8787" || cfg.Database.Driver != "sqlite" || cfg.SetupStage != StageSite {
		t.Fatalf("defaults = %+v", cfg)
	}

	cfg.PendingSite = &SiteSetup{Name: "Mote", FrontendURL: "https://blog.example.com"}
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
}

func TestEnvironmentOverrides(t *testing.T) {
	t.Setenv("MOTE_DATA_DIR", t.TempDir())
	t.Setenv("MOTE_LISTEN", "127.0.0.1:9999")
	t.Setenv("MOTE_DB_DRIVER", "mysql")
	t.Setenv("MOTE_DB_DSN", "user:pass@tcp(db:3306)/mote")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Listen != "127.0.0.1:9999" {
		t.Fatalf("listen = %q", cfg.Listen)
	}
	if cfg.Database.Driver != "mysql" || cfg.Database.DSN != "user:pass@tcp(db:3306)/mote" {
		t.Fatalf("database = %+v", cfg.Database)
	}
}

func TestInvalidDriverRejected(t *testing.T) {
	t.Setenv("MOTE_DATA_DIR", t.TempDir())
	t.Setenv("MOTE_DB_DRIVER", "postgres")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for unsupported driver")
	}
}

func TestMarkInitialized(t *testing.T) {
	t.Setenv("MOTE_DATA_DIR", t.TempDir())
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

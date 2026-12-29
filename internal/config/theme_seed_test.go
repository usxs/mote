package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/usxs/mote/internal/theme"
)

func TestThemesDirForExecutable(t *testing.T) {
	t.Run("env wins", func(t *testing.T) {
		t.Setenv("MOTE_THEMES_DIR", filepath.Join(t.TempDir(), "custom-themes"))
		cfg := &Config{DataDir: t.TempDir()}
		exe := filepath.Join(t.TempDir(), "mote")
		want, _ := filepath.Abs(os.Getenv("MOTE_THEMES_DIR"))
		if got := cfg.ThemesDirForExecutable(exe); got != want {
			t.Fatalf("ThemesDirForExecutable = %q, want %q", got, want)
		}
	})

	t.Run("writable executable-adjacent themes", func(t *testing.T) {
		t.Setenv("MOTE_THEMES_DIR", "")
		cfg := &Config{DataDir: t.TempDir()}
		bin := t.TempDir()
		exe := filepath.Join(bin, "mote")
		want := filepath.Join(bin, "themes")
		if got := cfg.ThemesDirForExecutable(exe); got != want {
			t.Fatalf("ThemesDirForExecutable = %q, want %q", got, want)
		}
		if info, err := os.Stat(want); err != nil || !info.IsDir() {
			t.Fatalf("expected themes dir created: %v", err)
		}
	})

	t.Run("read-only executable-adjacent themes falls back to data dir", func(t *testing.T) {
		t.Setenv("MOTE_THEMES_DIR", "")
		cfg := &Config{DataDir: t.TempDir()}
		bin := t.TempDir()
		exe := filepath.Join(bin, "mote")
		exeThemes := filepath.Join(bin, "themes")
		if err := os.MkdirAll(exeThemes, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(exeThemes, 0o755) })
		want := filepath.Join(cfg.DataDir, "themes")
		if got := cfg.ThemesDirForExecutable(exe); got != want {
			t.Fatalf("ThemesDirForExecutable = %q, want fallback %q", got, want)
		}
	})

	t.Run("empty executable uses data dir", func(t *testing.T) {
		t.Setenv("MOTE_THEMES_DIR", "")
		cfg := &Config{DataDir: t.TempDir()}
		if got, want := cfg.ThemesDirForExecutable(""), filepath.Join(cfg.DataDir, "themes"); got != want {
			t.Fatalf("ThemesDirForExecutable = %q, want %q", got, want)
		}
	})
}

func TestThemeSeedDirs(t *testing.T) {
	t.Run("env list overrides defaults", func(t *testing.T) {
		base := t.TempDir()
		seed1 := filepath.Join(base, "seed1")
		seed2 := filepath.Join(base, "seed2")
		t.Setenv("MOTE_THEMES_SEED_DIR", strings.Join([]string{seed1, "", " " + seed2 + " "}, string(os.PathListSeparator)))
		cfg := &Config{DataDir: t.TempDir()}
		got := cfg.ThemeSeedDirsForTarget(filepath.Join(base, "mote"), filepath.Join(base, "themes"))
		if len(got) != 2 || got[0] != seed1 || got[1] != seed2 {
			t.Fatalf("ThemeSeedDirsForTarget = %v, want [%s %s]", got, seed1, seed2)
		}
	})

	t.Run("defaults include themes-seed and executable themes", func(t *testing.T) {
		t.Setenv("MOTE_THEMES_SEED_DIR", "")
		base := t.TempDir()
		exe := filepath.Join(base, "opt", "mote")
		cfg := &Config{DataDir: filepath.Join(base, "data")}
		target := filepath.Join(base, "data", "themes")
		got := cfg.ThemeSeedDirsForTarget(exe, target)
		want := []string{filepath.Join(base, "opt", "themes-seed"), filepath.Join(base, "opt", "themes")}
		if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
			t.Fatalf("ThemeSeedDirsForTarget = %v, want %v", got, want)
		}
	})

	t.Run("source equal to destination is omitted", func(t *testing.T) {
		t.Setenv("MOTE_THEMES_SEED_DIR", "")
		base := t.TempDir()
		exe := filepath.Join(base, "opt", "mote")
		cfg := &Config{DataDir: filepath.Join(base, "data")}
		target := filepath.Join(base, "opt", "themes")
		got := cfg.ThemeSeedDirsForTarget(exe, target)
		if len(got) != 1 || got[0] != filepath.Join(base, "opt", "themes-seed") {
			t.Fatalf("ThemeSeedDirsForTarget = %v, want only themes-seed", got)
		}
	})

	t.Run("ThemeSeedDirs uses resolved destination", func(t *testing.T) {
		t.Setenv("MOTE_THEMES_SEED_DIR", "")
		t.Setenv("MOTE_THEMES_DIR", "")
		base := t.TempDir()
		bin := filepath.Join(base, "opt")
		themes := filepath.Join(bin, "themes")
		if err := os.MkdirAll(bin, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(themes, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(themes, 0o755) })
		cfg := &Config{DataDir: filepath.Join(base, "data")}
		exe := filepath.Join(bin, "mote")
		// Read-only executable themes falls back to data/themes, so the
		// executable themes directory becomes a valid seed source.
		got := cfg.ThemeSeedDirs(exe)
		if len(got) != 2 || got[0] != filepath.Join(bin, "themes-seed") || got[1] != themes {
			t.Fatalf("ThemeSeedDirs = %v", got)
		}
	})
}

func writeSeedFixture(t *testing.T, dir, id string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	meta := `{"id":"` + id + `","name":"` + id + `","version":"1.0.0"}`
	if err := os.WriteFile(filepath.Join(dir, "theme.json"), []byte(meta), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(`<!doctype html><html><body>`+id+`</body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestBundleSeedDirsCopyIntoResolvedThemesDir(t *testing.T) {
	t.Run("writable sibling themes excludes itself and copies themes-seed", func(t *testing.T) {
		t.Setenv("MOTE_THEMES_DIR", "")
		t.Setenv("MOTE_THEMES_SEED_DIR", "")
		base := t.TempDir()
		bin := filepath.Join(base, "opt")
		exe := filepath.Join(bin, "mote")
		writeSeedFixture(t, filepath.Join(bin, "themes", "folio"), "folio")
		writeSeedFixture(t, filepath.Join(bin, "themes-seed", "aura"), "aura")
		cfg := &Config{DataDir: filepath.Join(base, "data")}
		target := cfg.ThemesDirForExecutable(exe)
		if target != filepath.Join(bin, "themes") {
			t.Fatalf("target = %q", target)
		}
		copied := theme.SeedThemes(target, cfg.ThemeSeedDirsForTarget(exe, target))
		if len(copied) != 1 || copied[0] != "aura" {
			t.Fatalf("copied = %v, want [aura]", copied)
		}
		if _, err := os.Stat(filepath.Join(target, "aura", "theme.json")); err != nil {
			t.Fatalf("themes-seed theme not copied: %v", err)
		}
	})

	t.Run("read-only sibling themes becomes seed source for data dir fallback", func(t *testing.T) {
		t.Setenv("MOTE_THEMES_DIR", "")
		t.Setenv("MOTE_THEMES_SEED_DIR", "")
		base := t.TempDir()
		bin := filepath.Join(base, "opt")
		exe := filepath.Join(bin, "mote")
		exeThemes := filepath.Join(bin, "themes")
		if err := os.MkdirAll(bin, 0o755); err != nil {
			t.Fatal(err)
		}
		writeSeedFixture(t, filepath.Join(exeThemes, "folio"), "folio")
		if err := os.Chmod(exeThemes, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(exeThemes, 0o755) })
		cfg := &Config{DataDir: filepath.Join(base, "data")}
		target := cfg.ThemesDirForExecutable(exe)
		if target != filepath.Join(base, "data", "themes") {
			t.Fatalf("target = %q, want data fallback", target)
		}
		copied := theme.SeedThemes(target, cfg.ThemeSeedDirsForTarget(exe, target))
		if len(copied) != 1 || copied[0] != "folio" {
			t.Fatalf("copied = %v, want [folio]", copied)
		}
		if _, err := os.Stat(filepath.Join(target, "folio", "theme.json")); err != nil {
			t.Fatalf("fallback theme not seeded: %v", err)
		}
	})
}

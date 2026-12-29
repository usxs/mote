package theme

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSeedTheme(t *testing.T, root, dirName, id, version, marker string) string {
	t.Helper()
	dir := filepath.Join(root, dirName)
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	meta := `{"id":"` + id + `","name":"` + id + `","version":"` + version + `"}`
	if err := os.WriteFile(filepath.Join(dir, "theme.json"), []byte(meta), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(marker), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", "app.css"), []byte(marker), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func readSeedMarker(t *testing.T, dir string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestSeedThemesCopiesValidWithoutOverwriting(t *testing.T) {
	src1 := t.TempDir()
	src2 := t.TempDir()
	writeSeedTheme(t, src1, "folio", "folio", "1.0.0", "seed-folio")
	writeSeedTheme(t, src1, "aura", "aura", "1.2.0", "seed-aura")
	writeSeedTheme(t, src2, "folio", "folio", "2.0.0", "seed-later")
	writeSeedTheme(t, src2, "later", "later", "1.0.0", "seed-later-theme")

	dest := filepath.Join(t.TempDir(), "themes")
	// Pre-existing theme with the same directory name must never be overwritten.
	writeSeedTheme(t, dest, "folio", "folio", "1.0.0", "existing-folio")
	// Theme with a conflicting id under another directory name must be skipped.
	writeSeedTheme(t, dest, "renamed-aura", "aura", "1.0.0", "existing-aura")

	copied := SeedThemes(dest, []string{filepath.Join(t.TempDir(), "missing"), src1, src2})
	if len(copied) != 1 || copied[0] != "later" {
		t.Fatalf("copied = %v, want [later]", copied)
	}
	if got := readSeedMarker(t, filepath.Join(dest, "folio")); got != "existing-folio" {
		t.Fatalf("folio overwritten: %q", got)
	}
	if got := readSeedMarker(t, filepath.Join(dest, "renamed-aura")); got != "existing-aura" {
		t.Fatalf("aura overwritten: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dest, "aura")); !os.IsNotExist(err) {
		t.Fatalf("aura duplicate directory should not be created: %v", err)
	}
	if got := readSeedMarker(t, filepath.Join(dest, "later")); got != "seed-later-theme" {
		t.Fatalf("later marker = %q", got)
	}
	if raw, err := os.ReadFile(filepath.Join(dest, "later", "assets", "app.css")); err != nil || string(raw) != "seed-later-theme" {
		t.Fatalf("asset copy failed: %q %v", raw, err)
	}
	entries, err := os.ReadDir(dest)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".seed-") {
			t.Fatalf("leftover temp dir: %s", entry.Name())
		}
	}

	// Second run is a no-op.
	if again := SeedThemes(dest, []string{src2}); len(again) != 0 {
		t.Fatalf("second seed copied = %v", again)
	}
}

func TestSeedThemesRejectsInvalidAndSymlinks(t *testing.T) {
	src := t.TempDir()
	writeSeedTheme(t, src, "good", "good", "1.0.0", "good")

	// Missing theme.json.
	if err := os.MkdirAll(filepath.Join(src, "no-manifest"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Mismatched id.
	writeSeedTheme(t, src, "wrong-name", "other-id", "1.0.0", "mismatch")
	// Invalid id directory name.
	writeSeedTheme(t, src, "Bad_ID", "Bad_ID", "1.0.0", "bad-id")
	// Hidden directory.
	writeSeedTheme(t, src, ".hidden", ".hidden", "1.0.0", "hidden")
	// Invalid theme.json.
	badManifest := filepath.Join(src, "bad-json")
	_ = os.MkdirAll(badManifest, 0o755)
	_ = os.WriteFile(filepath.Join(badManifest, "theme.json"), []byte("{normal"), 0o644)
	// Symlinked theme directory.
	outside := t.TempDir()
	writeSeedTheme(t, outside, "linked", "linked", "1.0.0", "linked")
	if err := os.Symlink(filepath.Join(outside, "linked"), filepath.Join(src, "linked")); err != nil {
		t.Fatal(err)
	}
	// Theme containing an internal symlink must fail to copy.
	writeSeedTheme(t, src, "inside-link", "inside-link", "1.0.0", "inside")
	if err := os.Symlink(filepath.Join(outside, "linked", "index.html"), filepath.Join(src, "inside-link", "escape.html")); err != nil {
		t.Fatal(err)
	}
	// Locked theme with a symlinked theme.json.
	writeSeedTheme(t, src, "linked-meta", "linked-meta", "1.0.0", "meta")
	_ = os.Remove(filepath.Join(src, "linked-meta", "theme.json"))
	if err := os.Symlink(filepath.Join(outside, "linked", "theme.json"), filepath.Join(src, "linked-meta", "theme.json")); err != nil {
		t.Fatal(err)
	}
	// Symlinked source root must be ignored entirely.
	linkSource := filepath.Join(t.TempDir(), "seed-link")
	if err := os.Symlink(src, linkSource); err != nil {
		t.Fatal(err)
	}

	dest := filepath.Join(t.TempDir(), "themes")
	copied := SeedThemes(dest, []string{linkSource, src})
	if len(copied) != 1 || copied[0] != "good" {
		t.Fatalf("copied = %v, want [good]", copied)
	}
	for _, name := range []string{"no-manifest", "wrong-name", "Bad_ID", ".hidden", "bad-json", "linked", "inside-link", "linked-meta"} {
		if _, err := os.Lstat(filepath.Join(dest, name)); !os.IsNotExist(err) {
			t.Fatalf("invalid theme %q must not be copied (err=%v)", name, err)
		}
	}
	if got := readSeedMarker(t, filepath.Join(dest, "good")); got != "good" {
		t.Fatalf("good marker = %q", got)
	}
}

func TestSeedThemesReadOnlyDestDoesNotPanic(t *testing.T) {
	src := t.TempDir()
	writeSeedTheme(t, src, "folio", "folio", "1.0.0", "seed")
	parent := t.TempDir()
	dest := filepath.Join(parent, "themes")
	if err := os.MkdirAll(dest, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dest, 0o755) })
	if copied := SeedThemes(dest, []string{src}); len(copied) != 0 {
		t.Fatalf("read-only destination copied = %v", copied)
	}
}

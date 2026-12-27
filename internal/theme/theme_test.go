package theme_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/usxs/mote/internal/theme"
)

func zipArchive(t *testing.T, files map[string]string) ([]byte, int64) {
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
	return buf.Bytes(), int64(buf.Len())
}

func metadata(id string) string {
	return `{"id":"` + id + `","name":"Test Theme","version":"1.0.0","author":"tester","description":"demo","preview":"preview.png"}`
}

func TestManagerInstallListAndRemove(t *testing.T) {
	dir := t.TempDir()
	m := theme.NewManager(dir)
	raw, size := zipArchive(t, map[string]string{
		"theme.json":    metadata("aurora"),
		"index.html":    "<html>aurora</html>",
		"assets/app.js": "console.log(1)",
	})
	installed, err := m.InstallZip(bytes.NewReader(raw), size)
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if installed.ID != "aurora" || !installed.External {
		t.Fatalf("unexpected installed theme: %+v", installed)
	}
	list := m.List()
	if len(list) != 1 || list[0].ID != "aurora" {
		t.Fatalf("unexpected list: %+v", list)
	}
	if _, err := m.InstallZip(bytes.NewReader(raw), size); !errors.Is(err, theme.ErrExists) {
		t.Fatalf("duplicate install error = %v, want ErrExists", err)
	}
	if err := m.Remove("missing"); !errors.Is(err, theme.ErrNotFound) {
		t.Fatalf("remove missing error = %v, want ErrNotFound", err)
	}
	if err := m.Remove("aurora"); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, err := m.Get("aurora"); !errors.Is(err, theme.ErrNotFound) {
		t.Fatalf("get removed error = %v, want ErrNotFound", err)
	}
}

func TestManagerRejectsZipSlip(t *testing.T) {
	dir := t.TempDir()
	m := theme.NewManager(dir)
	raw, size := zipArchive(t, map[string]string{
		"theme.json":     metadata("evil"),
		"index.html":     "<html>evil</html>",
		"../escaped.txt": "nope",
	})
	if _, err := m.InstallZip(bytes.NewReader(raw), size); err == nil {
		t.Fatal("expected Zip Slip archive to be rejected")
	}
	if _, err := os.Stat(filepath.Join(dir, "..", "escaped.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("escaped file should not exist, stat err = %v", err)
	}
	if _, err := m.Get("evil"); !errors.Is(err, theme.ErrNotFound) {
		t.Fatalf("evil theme should not be installed: %v", err)
	}

	raw, size = zipArchive(t, map[string]string{
		"theme.json":         metadata("drive"),
		"index.html":         "<html>drive</html>",
		"C:/windows/evil.js": "nope",
	})
	if _, err := m.InstallZip(bytes.NewReader(raw), size); err == nil {
		t.Fatal("expected Windows drive path to be rejected")
	}
}

func TestManagerInstallWrappedDirectoryAndValidation(t *testing.T) {
	m := theme.NewManager(t.TempDir())
	raw, size := zipArchive(t, map[string]string{
		"wrapped/theme.json": metadata("wrapped"),
		"wrapped/index.html": "<html>wrapped</html>",
	})
	installed, err := m.InstallZip(bytes.NewReader(raw), size)
	if err != nil {
		t.Fatalf("wrapped install: %v", err)
	}
	if installed.ID != "wrapped" {
		t.Fatalf("installed id = %q", installed.ID)
	}
	raw, size = zipArchive(t, map[string]string{"theme.json": `{"id":"BAD ID"}`, "index.html": "x"})
	if _, err := m.InstallZip(bytes.NewReader(raw), size); err == nil {
		t.Fatal("expected invalid id to be rejected")
	}
	raw, size = zipArchive(t, map[string]string{"theme.json": metadata("noidx")})
	if _, err := m.InstallZip(bytes.NewReader(raw), size); err == nil {
		t.Fatal("expected missing index.html to be rejected")
	}
}

func TestManagerIgnoresMismatchedDirectoryID(t *testing.T) {
	dir := t.TempDir()
	m := theme.NewManager(dir)
	themeDir := filepath.Join(dir, "folder-name")
	if err := os.MkdirAll(themeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, "theme.json"), []byte(metadata("other-id")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, "index.html"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Get("folder-name"); !errors.Is(err, theme.ErrInvalidTheme) {
		t.Fatalf("Get mismatched error = %v, want ErrInvalidTheme", err)
	}
	if len(m.List()) != 0 {
		t.Fatalf("mismatched theme should not be listed: %+v", m.List())
	}
}

func TestPreviewFileStaysInsideTheme(t *testing.T) {
	dir := t.TempDir()
	m := theme.NewManager(dir)
	themeDir := filepath.Join(dir, "preview")
	if err := os.MkdirAll(filepath.Join(themeDir, "img"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, "theme.json"), []byte(metadata("preview")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, "index.html"), []byte("preview"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, "img", "cover.png"), []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := m.PreviewFile("preview", "img/cover.png"); err != nil || got == "" {
		t.Fatalf("preview = %q, %v", got, err)
	}
	for _, bad := range []string{"../theme.json", "/etc/passwd", "img/../../theme.json", "C:/Windows/win.ini"} {
		if _, err := m.PreviewFile("preview", bad); err == nil {
			t.Errorf("preview %q should be rejected", bad)
		}
	}
}

func TestManagerInstallZipUpdateReplacesAndPreservesOtherThemes(t *testing.T) {
	dir := t.TempDir()
	m := theme.NewManager(dir)
	firstRaw, firstSize := zipArchive(t, map[string]string{
		"theme.json": `{"id":"folio","name":"Folio","version":"1.0.0"}`,
		"index.html": "<html>v1</html>",
	})
	installed, replaced, err := m.InstallZipUpdate(bytes.NewReader(firstRaw), firstSize)
	if err != nil || replaced || installed.Version != "1.0.0" {
		t.Fatalf("first install = %+v replaced=%v err=%v", installed, replaced, err)
	}
	secondRaw, secondSize := zipArchive(t, map[string]string{
		"theme.json": `{"id":"folio","name":"Folio","version":"2.0.0","repository":"usxs/mote-theme-folio"}`,
		"index.html": "<html>v2</html>",
	})
	updated, replaced, err := m.InstallZipUpdate(bytes.NewReader(secondRaw), secondSize)
	if err != nil || !replaced || updated.Version != "2.0.0" || updated.Repository != "usxs/mote-theme-folio" {
		t.Fatalf("update install = %+v replaced=%v err=%v", updated, replaced, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "folio", "index.html"))
	if err != nil || string(data) != "<html>v2</html>" {
		t.Fatalf("updated index.html = %q err=%v", data, err)
	}
	if _, err := m.ReplaceZip(bytes.NewReader(firstRaw), firstSize, "other"); !errors.Is(err, theme.ErrNotFound) {
		t.Fatalf("replace missing theme error = %v, want ErrNotFound", err)
	}
	otherRaw, otherSize := zipArchive(t, map[string]string{"theme.json": metadata("other"), "index.html": "x"})
	if _, err := m.ReplaceZip(bytes.NewReader(otherRaw), otherSize, "folio"); !errors.Is(err, theme.ErrInvalidTheme) {
		t.Fatalf("replace with mismatched id error = %v, want ErrInvalidTheme", err)
	}
}

func TestHeroTemplateValidationAndReadFile(t *testing.T) {
	dir := t.TempDir()
	m := theme.NewManager(dir)
	missingTemplateRaw, missingTemplateSize := zipArchive(t, map[string]string{
		"theme.json": `{"id":"broken","name":"Broken","hero":{"template":"hero.html","setting":"hero_enabled"},"settings":[{"key":"hero","label":"Hero","fields":[{"key":"hero_enabled","label":"Enable","type":"boolean","default":true}]}]}`,
		"index.html": "<html>broken</html>",
	})
	if _, err := m.InstallZip(bytes.NewReader(missingTemplateRaw), missingTemplateSize); !errors.Is(err, theme.ErrInvalidTheme) {
		t.Fatalf("missing hero template error = %v, want ErrInvalidTheme", err)
	}
	badSettingRaw, badSettingSize := zipArchive(t, map[string]string{
		"theme.json": `{"id":"badsetting","name":"Bad","hero":{"template":"hero.html","setting":"missing"},"settings":[]}`,
		"index.html": "<html>bad</html>",
		"hero.html":  "<section>hero</section>",
	})
	if _, err := m.InstallZip(bytes.NewReader(badSettingRaw), badSettingSize); !errors.Is(err, theme.ErrInvalidTheme) {
		t.Fatalf("bad hero setting error = %v, want ErrInvalidTheme", err)
	}
	goodRaw, goodSize := zipArchive(t, map[string]string{
		"theme.json": `{"id":"good","name":"Good","hero":{"template":"hero.html","setting":"hero_enabled"},"settings":[{"key":"hero","label":"Hero","fields":[{"key":"hero_enabled","label":"Enable","type":"boolean","default":true}]}]}`,
		"index.html": "<html>good</html>",
		"hero.html":  "<section>{{MOTE_SITE_TITLE}}</section>",
	})
	tm, err := m.InstallZip(bytes.NewReader(goodRaw), goodSize)
	if err != nil {
		t.Fatalf("install good theme: %v", err)
	}
	if data, err := tm.ReadFile("hero.html"); err != nil || !bytes.Contains(data, []byte("{{MOTE_SITE_TITLE}}")) {
		t.Fatalf("ReadFile hero = %q err=%v", data, err)
	}
	if _, err := tm.ReadFile("../theme.json"); err == nil {
		t.Fatal("ReadFile must reject traversal")
	}
}

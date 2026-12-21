package renderassets_test

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/usxs/mote/internal/renderassets"
)

func TestBundledFontStylesheetReferencesExistingWoff2Files(t *testing.T) {
	data, err := fs.ReadFile(renderassets.FS, "fonts/fonts.css")
	if err != nil {
		t.Fatalf("read fonts.css: %v", err)
	}
	css := string(data)
	if got := strings.Count(css, "@font-face"); got != 209 {
		t.Fatalf("@font-face count = %d, want 209", got)
	}
	for _, family := range []string{
		"Noto Sans SC Variable", "Noto Serif SC Variable",
		"Inter Variable", "Montserrat Variable", "Playfair Display Variable",
		"Smiley Sans",
	} {
		if !strings.Contains(css, "'"+family+"'") {
			t.Errorf("fonts.css missing family %q", family)
		}
	}
	if strings.Contains(css, "woff2-variations") {
		t.Error("fonts.css still uses the non-standard woff2-variations format hint")
	}
	urls := regexp.MustCompile(`url\(\./files/([^)]+)\)`).FindAllStringSubmatch(css, -1)
	if len(urls) != 209 {
		t.Fatalf("font file references = %d, want 209", len(urls))
	}
	seen := make(map[string]bool, len(urls))
	for _, match := range urls {
		name := match[1]
		if seen[name] {
			t.Errorf("duplicate font file reference %q", name)
			continue
		}
		seen[name] = true
		data, err := fs.ReadFile(renderassets.FS, "fonts/files/"+name)
		if err != nil {
			t.Errorf("referenced font file %q is missing: %v", name, err)
			continue
		}
		if len(data) < 4 || string(data[:4]) != "wOF2" {
			t.Errorf("font file %q is not a WOFF2 file", name)
		}
	}
	if len(seen) != 209 {
		t.Errorf("unique font files = %d, want 209", len(seen))
	}
}

func TestBundledFontLicensesShipWithAssets(t *testing.T) {
	entries, err := fs.ReadDir(renderassets.FS, "fonts/licenses")
	if err != nil {
		t.Fatalf("read font licenses: %v", err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
		data, err := fs.ReadFile(renderassets.FS, "fonts/licenses/"+entry.Name())
		if err != nil {
			t.Fatalf("read license %s: %v", entry.Name(), err)
		}
		if !strings.Contains(string(data), "SIL Open Font License") {
			t.Errorf("license %s does not contain SIL Open Font License", entry.Name())
		}
	}
	if len(names) != 6 {
		t.Fatalf("font license files = %v, want six OFL files", names)
	}
}

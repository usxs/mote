package server

import (
	"os"
	"strings"
	"testing"
)

func TestPublicPagesLoadBundledFonts(t *testing.T) {
	checks := map[string][]string{
		"../../frontend/index.html": {
			`/assets/mote/fonts/fonts.css?v=1.0.4`,
			`/assets/mote/fonts/files/inter-latin-wght-normal.woff2`,
			`/assets/mote/fonts/files/SmileySans-Oblique.ttf.woff2`,
			`/assets/style.css?v=1.0.4`,
		},
		"../../frontend/error.html": {
			`/assets/mote/fonts/fonts.css?v=1.0.4`,
			`/assets/style.css?v=1.0.4`,
		},
		"../../internal/adminui/static/index.html": {
			`/assets/mote/fonts/fonts.css?v=1.0.4`,
			`/assets/admin.css?v=1.0.4`,
		},
		"../../www/index.html": {
			`assets/mote/fonts/fonts.css?v=1.0.4`,
			`assets/mote/fonts/files/inter-latin-wght-normal.woff2`,
			`assets/mote/fonts/files/SmileySans-Oblique.ttf.woff2`,
			`assets/site.css?v=6`,
		},
		"../../www/en/index.html": {
			`../assets/mote/fonts/fonts.css?v=1.0.4`,
			`../assets/mote/fonts/files/inter-latin-wght-normal.woff2`,
			`../assets/site.css?v=6`,
		},
		"../../www/404.html": {
			`/assets/mote/fonts/fonts.css?v=1.0.4`,
			`/assets/site.css?v=6`,
		},
	}
	for file, wants := range checks {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		for _, want := range wants {
			if !strings.Contains(string(data), want) {
				t.Errorf("%s missing %q", file, want)
			}
		}
	}
}

func TestBundledFontTokensAvoidProprietaryFontNames(t *testing.T) {
	files := []string{
		"../../frontend/assets/style.css",
		"../../internal/adminui/static/assets/admin.css",
		"../../www/assets/site.css",
	}
	banned := []string{
		"PingFang", "Songti", "Hiragino", "Microsoft YaHei", "BlinkMacSystemFont",
		"Iowan", "Palatino", "STSong", "SimSun", "SFMono", "Cascadia", "Menlo",
		"Consolas", "-apple-system", "system-ui", "ui-sans-serif",
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		text := string(data)
		for _, want := range []string{
			`"Inter Variable"`, `"Noto Sans SC Variable"`, `"Noto Serif SC Variable"`,
			`"Playfair Display Variable"`, `"Smiley Sans"`,
		} {
			if !strings.Contains(text, want) {
				t.Errorf("%s missing bundled font %s", file, want)
			}
		}
		for _, name := range banned {
			if strings.Contains(text, name) {
				t.Errorf("%s still references proprietary system font %q", file, name)
			}
		}
	}
}

func TestServerGeneratedPagesAndEmailsUseBundledFonts(t *testing.T) {
	for name, body := range map[string]string{
		"defaultErrorHTML":     defaultErrorHTML,
		"newsletterPage zh-CN": newsletterPageHTML("zh-CN", "标题", "<p>正文</p>"),
		"newsletterPage en":    newsletterPageHTML("en", "Title", "<p>Body</p>"),
		"emailShell zh-CN":     emailShellFor("zh-CN", "<p>正文</p>"),
		"emailShell en":        emailShellFor("en", "<p>Body</p>"),
		"defaultEmail zh-CN":   defaultEmailHTML("zh-CN", sceneLinkApproved),
		"defaultEmail en":      defaultEmailHTML("en", sceneLinkApproved),
	} {
		if !strings.Contains(body, "fonts/fonts.css?v=1.0.4") {
			t.Errorf("%s does not link bundled fonts.css", name)
		}
		if !strings.Contains(body, `"Inter Variable"`) && !strings.Contains(body, `'Inter Variable'`) {
			t.Errorf("%s does not use the bundled Inter Variable font stack", name)
		}
		if !strings.Contains(body, `"Smiley Sans"`) && !strings.Contains(body, `'Smiley Sans'`) {
			t.Errorf("%s does not use the bundled Smiley Sans display stack", name)
		}
		for _, old := range []string{"PingFang", "Microsoft YaHei", "BlinkMacSystemFont", "-apple-system", "system-ui", "Montserrat"} {
			if strings.Contains(body, old) {
				t.Errorf("%s still references %q", name, old)
			}
		}
	}
	if !strings.Contains(emailShellFor("zh-CN", ""), `{{site_url}}/assets/mote/fonts/fonts.css?v=1.0.4`) {
		t.Error("email shell fonts link is not absolute via site_url")
	}
}

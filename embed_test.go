package mote

import (
	"strings"
	"testing"
)

func TestFrontendThemeModes(t *testing.T) {
	index, err := Frontend.ReadFile("frontend/index.html")
	if err != nil {
		t.Fatalf("read frontend/index.html: %v", err)
	}
	app, err := Frontend.ReadFile("frontend/assets/app.js")
	if err != nil {
		t.Fatalf("read frontend/assets/app.js: %v", err)
	}

	for _, fragment := range []string{
		`data-theme-mode="auto"`,
		`data-theme-mode="light"`,
		`data-theme-mode="dark"`,
		`自动（跟随系统）`,
		`theme-icon-auto`,
		`aria-haspopup="menu"`,
	} {
		if !strings.Contains(string(index), fragment) {
			t.Errorf("frontend/index.html missing theme mode fragment %q", fragment)
		}
	}

	for _, fragment := range []string{
		`root.setAttribute('data-theme-mode', next)`,
		`function applyThemeMode(mode, persist)`,
		`root.removeAttribute('data-theme')`,
		`localStorage.setItem(THEME_KEY, next)`,
		`option.getAttribute('data-theme-mode') === mode`,
	} {
		if !strings.Contains(string(app), fragment) {
			t.Errorf("frontend/assets/app.js missing theme mode fragment %q", fragment)
		}
	}
}

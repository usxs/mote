package adminui

import (
	"strings"
	"testing"
)

func readStatic(t *testing.T, name string) string {
	t.Helper()
	data, err := FS.ReadFile("static/" + name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(data)
}

func TestSettingsAndSetupLayoutCSS(t *testing.T) {
	css := readStatic(t, "assets/admin.css")
	fragments := map[string]string{
		"settings panels share spacing": `.settings-tab-panel {
  display: flex;
  flex-direction: column;
  gap: var(--panel-gap);
  min-width: 0;
}`,
		"two column grid": `.settings-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--panel-gap);
  align-items: stretch;
}`,
		"cards stretch and stack": `.settings-grid > .card {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-width: 0;
}`,
		"actions pin to card bottom": `.settings-grid > .card > .card-body > form > .form-actions {
  margin-top: auto;
}`,
		"full width blocks": `.settings-grid .card-span-2 {
  grid-column: 1 / -1;
}`,
		"lists scroll at a stable height": `.session-list,
.key-list {
  display: flex;
  flex-direction: column;
  max-height: 340px;
  overflow-y: auto;`,
		"long list text truncates": `.session-info .row-sub,
.key-info .row-sub {
  margin-top: 2px;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}`,
		"setup cards share the token spacing": `.setup-card {
  display: flex;
  flex-direction: column;
  min-width: 0;
  padding: var(--panel-pad-y) var(--panel-pad-x);
}`,
		"narrow screens collapse to one column": `.settings-grid {
    grid-template-columns: minmax(0, 1fr);
  }`,
		"narrow screens reset full width spans": `.settings-grid .card-span-2 {
    grid-column: auto;
  }`,
	}
	for name, fragment := range fragments {
		if !strings.Contains(css, fragment) {
			t.Errorf("%s: CSS fragment missing:\n%s", name, fragment)
		}
	}

	narrowStart := strings.Index(css, "@media (max-width: 860px)")
	if narrowStart < 0 {
		t.Fatal("missing 860px breakpoint")
	}
	tablet := css[:narrowStart]
	tabletStart := strings.LastIndex(tablet, "@media (max-width: 1024px)")
	if tabletStart < 0 {
		t.Fatal("missing 1024px breakpoint")
	}
	tablet = tablet[tabletStart:]
	if strings.Contains(tablet, ".settings-grid {") {
		t.Error("settings grid collapses to one column at 1024px; it should stay two columns until 860px")
	}
	phone := css[narrowStart:]
	if next := strings.Index(phone[1:], "@media"); next >= 0 {
		phone = phone[:next+1]
	}
	if !strings.Contains(phone, ".settings-grid {") {
		t.Error("settings grid does not collapse to one column below 860px")
	}
}

func TestSystemSettingsGrid(t *testing.T) {
	system := readStatic(t, "assets/js/system.js")
	if !strings.Contains(system, `const systemGrid = h('div', { class: 'settings-grid' });`) {
		t.Error("system.js does not lay out system cards on the shared settings grid")
	}
	if !strings.Contains(system, `const systemPanel = h('div', { class: 'settings-tab-panel', hidden: true }, systemGrid);`) {
		t.Error("system.js does not mount the system grid in a settings tab panel")
	}
}

func TestSingleDomainSettings(t *testing.T) {
	system := readStatic(t, "assets/js/system.js")
	for _, fragment := range []string{
		`field('站点域名'`,
		`site.site_url`,
		`site_url: siteURLInput.value.trim()`,
		`isHttpOrigin(siteURL)`,
		`const siteURL = siteURLInput.value.trim();`,
	} {
		if !strings.Contains(system, fragment) {
			t.Errorf("system.js missing %q", fragment)
		}
	}
	for _, legacy := range []string{"后端域名", "前端域名", "mote-frontend.zip", "Cloudflare Pages"} {
		if strings.Contains(system, legacy) {
			t.Errorf("system.js still contains legacy split-deployment text %q", legacy)
		}
	}
	core := readStatic(t, "assets/js/core.js")
	if !strings.Contains(core, "export function isHttpOrigin(url)") {
		t.Error("core.js missing isHttpOrigin")
	}
	setup := readStatic(t, "assets/admin.js")
	if strings.Contains(setup, "buildFrontendStep") || strings.Contains(setup, "前端部署") {
		t.Error("setup wizard still contains the frontend deployment step")
	}
	if !strings.Contains(setup, "站点将使用当前访问地址") {
		t.Error("setup wizard does not explain the single-domain origin")
	}
}

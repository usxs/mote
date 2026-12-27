package adminui

import (
	"fmt"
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
		"lists grow naturally and fold overflow": `.session-list,
.key-list {
  display: flex;
  flex-direction: column;
}`,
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

func TestSettingsTabsStayOnPageAfterReload(t *testing.T) {
	system := readStatic(t, "assets/js/system.js")
	for _, fragment := range []string{
		"export async function settingsPage({ ctx, query })",
		"const requestedTab = query ? query.get('tab') : '';",
		"const initialTab = tabItems.findIndex((item) => item.key === requestedTab);",
		"activateTab(initialTab >= 0 ? initialTab : 0, { syncHash: false });",
		"history.replaceState(null, '', nextHash)",
	} {
		if !strings.Contains(system, fragment) {
			t.Errorf("system.js missing settings tab persistence fragment %q", fragment)
		}
	}
	for _, key := range []string{"general", "posts", "comments", "seo", "stats", "security", "notify", "system"} {
		if !strings.Contains(system, fmt.Sprintf("{ key: '%s', label:", key)) {
			t.Errorf("system.js missing settings tab key %q", key)
		}
	}
}

func TestSitePayloadPersistsSiteOwnedFields(t *testing.T) {
	system := readStatic(t, "assets/js/system.js")
	start := strings.Index(system, "function sitePayload() {")
	if start < 0 {
		t.Fatal("system.js missing sitePayload")
	}
	end := strings.Index(system[start:], "\n  }")
	if end < 0 {
		t.Fatal("system.js sitePayload body not terminated")
	}
	body := system[start : start+end]
	for _, fragment := range []string{
		"footer: footerInput.value.trim()",
		"copyright: copyrightInput.value.trim()",
		"icp: icpInput.value.trim()",
		"posts_per_page: readIntegerInput(postsPerPageInput)",
		"archive_per_page: readIntegerInput(archivePerPageInput)",
		"category_per_page: readIntegerInput(categoryPerPageInput)",
		"tag_per_page: readIntegerInput(tagPerPageInput)",
		"default_cover: defaultCover.control.checked",
		"hero_enabled: Boolean(site.hero_enabled)",
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("sitePayload missing site-owned field %q", fragment)
		}
	}
}

func TestThemeSettingsSaveResetsBusyState(t *testing.T) {
	system := readStatic(t, "assets/js/system.js")
	start := strings.Index(system, "export async function themeSettingsPage(")
	if start < 0 {
		t.Fatal("system.js missing themeSettingsPage")
	}
	page := system[start:]
	success := "toast('主题设置已保存', 'success');"
	busyEnd := fmt.Sprintf("%s\n        setButtonBusy(save, false);", success)
	flash := "flashButtonSuccess(save, '已保存', 1100);"
	if !strings.Contains(page, busyEnd) {
		t.Error("theme settings save does not clear the busy state after a successful save")
	}
	if strings.Index(page, busyEnd) > strings.Index(page, flash) || strings.Index(page, flash) < 0 {
		t.Error("theme settings save flashes success before clearing the busy state")
	}

	core := readStatic(t, "assets/js/core.js")
	if !strings.Contains(core, "if (btn.classList.contains('is-busy')) setButtonBusy(btn, false);\n  clearButtonSuccess(btn);") {
		t.Error("flashButtonSuccess should clear a lingering busy state before showing success")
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

func TestIconsHaveIntrinsicSize(t *testing.T) {
	core := readStatic(t, "assets/js/core.js")
	if !strings.Contains(core, `width="16" height="16" viewBox="0 0 24 24"`) {
		t.Error("svgIcon does not set intrinsic width/height; icons without a CSS rule render oversized")
	}
	css := readStatic(t, "assets/admin.css")
	if !strings.Contains(css, `.media-thumb-file svg {
  width: 34px;
  height: 34px;`) {
		t.Error("media file placeholder has no explicit SVG size")
	}
}

func TestSetupThemeUsesCurrentPalette(t *testing.T) {
	css := readStatic(t, "assets/admin.css")
	for _, fragment := range []string{
		`color-mix(in srgb, var(--accent) 11%, transparent)`,
		`border-color: var(--accent-ring);`,
		`.setup-layout {
  display: flex;
  flex-direction: column;
  gap: var(--panel-gap);
  min-width: 0;
}`,
		`grid-template-columns: repeat(3, minmax(0, 1fr));`,
		`.setup-page .notice-info {
  border-color: var(--accent-ring);
  background: color-mix(in srgb, var(--accent) 7%, var(--surface));`,
	} {
		if !strings.Contains(css, fragment) {
			t.Errorf("setup theme CSS fragment missing:\n%s", fragment)
		}
	}
	if strings.Contains(css, `radial-gradient(800px 420px at 90% -10%, rgba(15, 118, 110, 0.08)`) {
		t.Error("setup page still uses the legacy teal background")
	}
	index := readStatic(t, "index.html")
	for _, fragment := range []string{`content="#f3eee4"`, `content="#191713"`} {
		if !strings.Contains(index, fragment) {
			t.Errorf("admin index theme-color missing %q", fragment)
		}
	}
}

func TestMobileDevicesHaveDedicatedListAndPlatformIcon(t *testing.T) {
	mobile := readStatic(t, "assets/js/mobile.js")
	for _, fragment := range []string{
		"api('/api/admin/mobile/devices')",
		"api(`/api/admin/mobile/devices/${encodeURIComponent(device.id)}`, { method: 'DELETE' })",
		"identifyDevice({ name: title, defaultForm: 'phone' })",
		"Mote App",
	} {
		if !strings.Contains(mobile, fragment) {
			t.Errorf("mobile.js missing fragment %q", fragment)
		}
	}
	for _, stale := range []string{"/api/admin/api-keys", "Mote iOS App", "iOS App ·", "device.name || ''"} {
		if strings.Contains(mobile, stale) {
			t.Errorf("mobile.js still contains stale fragment %q", stale)
		}
	}
}

func TestAdminBrandingUsesUploadedLogo(t *testing.T) {
	admin := readStatic(t, "assets/admin.js")
	for _, fragment := range []string{
		"logo: String(cached.logo || ''),",
		"favicon: String(cached.favicon || ''),",
		"function brandMarkNode()",
		"paintBrandMark(mark, title, logo)",
		"brandMarkNode()",
		"window.addEventListener('mote:site-updated'",
	} {
		if !strings.Contains(admin, fragment) {
			t.Errorf("admin.js missing branding fragment %q", fragment)
		}
	}
	system := readStatic(t, "assets/js/system.js")
	for _, fragment := range []string{
		"const updatedSite = result && result.data && result.data.site;",
		"window.dispatchEvent(new CustomEvent('mote:site-updated', { detail: updatedSite }));",
	} {
		if !strings.Contains(system, fragment) {
			t.Errorf("system.js missing branding update fragment %q", fragment)
		}
	}
	css := readStatic(t, "assets/admin.css")
	if !strings.Contains(css, ".brand-mark.has-logo") {
		t.Error("admin.css has no logo state for the brand mark")
	}
}

func TestAdminUsesBundledFonts(t *testing.T) {
	index := readStatic(t, "index.html")
	for _, want := range []string{
		`/assets/mote/fonts/fonts.css?v=1.0.9`,
		`assets/admin.css?v=1.0.9`,
	} {
		if !strings.Contains(index, want) {
			t.Errorf("admin index.html missing %q", want)
		}
	}
	css := readStatic(t, "assets/admin.css")
	for _, want := range []string{
		`--font: "Inter Variable", "Noto Sans SC Variable", sans-serif;`,
		`--display: "Smiley Sans", "Inter Variable", "Noto Sans SC Variable", sans-serif;`,
		`--serif: "Playfair Display Variable", "Noto Serif SC Variable", serif;`,
	} {
		if !strings.Contains(css, want) {
			t.Errorf("admin.css missing font token %q", want)
		}
	}
	adminJS := readStatic(t, "assets/admin.js")
	if !strings.Contains(adminJS, `font-family="'Smiley Sans', 'Inter Variable', 'Noto Sans SC Variable', sans-serif" font-size="17" font-weight="400"`) {
		t.Error("admin.js favicon mark does not use the bundled Smiley display stack at weight 400")
	}
}

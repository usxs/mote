package server

import (
	"fmt"
	"strings"
	"testing"
)

func TestDefaultMenuConfig(t *testing.T) {
	cfg := defaultMenuConfig()
	if len(cfg.Items) != 7 {
		t.Fatalf("default menu has %d items, want 7", len(cfg.Items))
	}
	if cfg.Items[0].Key != "home" || cfg.Items[0].URL != "/" || cfg.Items[0].Hidden {
		t.Fatalf("home must be first and visible: %+v", cfg.Items[0])
	}
	for _, item := range cfg.Items {
		if item.Type != "system" || item.URL == "" || item.Name == "" {
			t.Fatalf("invalid default item: %+v", item)
		}
	}
}

func TestNormalizeMenuKeepsHomeFirstAndDoesNotRestoreDeletedSystemPages(t *testing.T) {
	cfg, err := normalizeMenuConfig(MenuConfig{Items: []MenuItem{
		{Key: "custom-1", Type: "custom", Name: " 项目 ", URL: "/projects"},
		{Key: "home", Type: "system", Name: " 起点 ", URL: "/evil", Hidden: true},
		{Key: "moments", Type: "system", Name: "动态", URL: "/wrong"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Items) != 3 {
		t.Fatalf("got %d items, want 3: %+v", len(cfg.Items), cfg.Items)
	}
	if cfg.Items[0].Key != "home" || cfg.Items[0].Name != "起点" || cfg.Items[0].URL != "/" || cfg.Items[0].Hidden {
		t.Fatalf("home was not normalized: %+v", cfg.Items[0])
	}
	if cfg.Items[1].Key != "custom-1" || cfg.Items[1].Name != "项目" {
		t.Fatalf("custom item was not normalized: %+v", cfg.Items[1])
	}
	if cfg.Items[2].URL != "/moments" {
		t.Fatalf("system URL must be immutable, got %q", cfg.Items[2].URL)
	}
	for _, item := range cfg.Items {
		if item.Key == "links" || item.Key == "archive" {
			t.Fatalf("deleted system page was restored: %+v", item)
		}
	}
}

func TestNormalizeMenuAddsMissingHomeAndPreservesSystemChildren(t *testing.T) {
	cfg, err := normalizeMenuConfig(MenuConfig{Items: []MenuItem{
		{Key: "moments", Type: "system", Name: "瞬间", Children: []MenuItem{
			{Type: "custom", Name: "子项", URL: "/child"},
		}},
		{Key: "custom-1", Type: "custom", Name: "资源", URL: "https://example.com", Children: []MenuItem{
			{Type: "custom", Name: "文档", URL: "/docs", Target: "_blank"},
			{Type: "system", Key: "home", Name: "首页", URL: "/"},
		}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Items[0].Key != "home" {
		t.Fatalf("missing home must be recovered first: %+v", cfg.Items)
	}
	if len(cfg.Items) != 3 {
		t.Fatalf("unexpected item count: %d: %+v", len(cfg.Items), cfg.Items)
	}
	moments := cfg.Items[1]
	if len(moments.Children) != 1 || moments.Children[0].Name != "子项" || moments.Children[0].URL != "/child" {
		t.Fatalf("system children were not preserved: %+v", moments)
	}
	resources := cfg.Items[2]
	if len(resources.Children) != 1 || resources.Children[0].Name != "文档" || resources.Children[0].Target != "_blank" {
		t.Fatalf("custom child was not preserved: %+v", resources)
	}
}

func TestNormalizeMenuRejectsUnsafeURLs(t *testing.T) {
	cfg, err := normalizeMenuConfig(MenuConfig{Items: []MenuItem{
		{Key: "home", Type: "system", Name: "首页", URL: "/"},
		{Type: "custom", Name: "脚本", URL: "javascript:alert(1)"},
		{Type: "custom", Name: "协议相对", URL: "//evil.example"},
		{Type: "custom", Name: "mailto", URL: "mailto:a@example.com"},
		{Type: "custom", Name: "正常", URL: "/ok"},
		{Type: "custom", Name: "外链", URL: "https://example.com/x"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Items) != 3 {
		t.Fatalf("unsafe links must be dropped, got %+v", cfg.Items)
	}
	if cfg.Items[1].URL != "/ok" || cfg.Items[2].URL != "https://example.com/x" {
		t.Fatalf("safe links were not kept: %+v", cfg.Items)
	}
}

func TestNormalizeMenuDeduplicatesKeys(t *testing.T) {
	cfg, err := normalizeMenuConfig(MenuConfig{Items: []MenuItem{
		{Key: "home", Type: "system", Name: "首页", URL: "/"},
		{Type: "custom", Key: "custom-3", Name: "一", URL: "/one"},
		{Type: "custom", Key: "same", Name: "二", URL: "/two", Children: []MenuItem{
			{Type: "custom", Key: "same", Name: "三", URL: "/three"},
			{Type: "custom", Key: "same", Name: "四", URL: "/four"},
		}},
		{Type: "custom", Key: "same", Name: "五", URL: "/five"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, item := range cfg.Items {
		if seen[item.Key] {
			t.Fatalf("duplicate key %q: %+v", item.Key, cfg.Items)
		}
		seen[item.Key] = true
		for _, child := range item.Children {
			if seen[child.Key] {
				t.Fatalf("duplicate child key %q: %+v", child.Key, cfg.Items)
			}
			seen[child.Key] = true
		}
	}
}

func TestNormalizeMenuEnforcesItemAndChildLimits(t *testing.T) {
	items := []MenuItem{{Key: "home", Type: "system", Name: "首页", URL: "/"}}
	for i := 0; i < menuMaxItems+3; i++ {
		items = append(items, MenuItem{Type: "custom", Name: fmt.Sprintf("链接 %d", i), URL: fmt.Sprintf("/link-%d", i)})
	}
	items[1].Children = make([]MenuItem, 0, menuMaxChildren+3)
	for i := 0; i < menuMaxChildren+3; i++ {
		items[1].Children = append(items[1].Children, MenuItem{Type: "custom", Name: fmt.Sprintf("子项 %d", i), URL: fmt.Sprintf("/child-%d", i)})
	}
	cfg, err := normalizeMenuConfig(MenuConfig{Items: items})
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Items) != menuMaxItems {
		t.Fatalf("top level has %d items, want %d", len(cfg.Items), menuMaxItems)
	}
	if cfg.Items[0].Key != "home" {
		t.Fatalf("home must remain first: %+v", cfg.Items[0])
	}
	if len(cfg.Items[1].Children) != menuMaxChildren {
		t.Fatalf("children = %d, want %d", len(cfg.Items[1].Children), menuMaxChildren)
	}

	cfg, err = normalizeMenuConfig(MenuConfig{Items: items[1:]})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Items[0].Key != "home" || len(cfg.Items) != menuMaxItems {
		t.Fatalf("missing home must be recovered within the limit: %d items, first=%+v", len(cfg.Items), cfg.Items[0])
	}
}

func TestRenderMenuHTMLAndInject(t *testing.T) {
	html := renderMenuHTML(MenuConfig{Items: []MenuItem{
		{Key: "home", Type: "system", Name: `首页 <b>`, URL: "/"},
		{Type: "custom", Name: "资源", URL: "/resources", Children: []MenuItem{
			{Type: "custom", Name: "文档", URL: "/docs", Target: "_blank"},
		}},
	}})
	if !strings.Contains(html, `data-nav="home"`) {
		t.Fatalf("system nav marker missing: %s", html)
	}
	if !strings.Contains(html, `首页 &lt;b&gt;`) {
		t.Fatalf("name was not escaped: %s", html)
	}
	if !strings.Contains(html, `nav-dropdown-menu`) || !strings.Contains(html, `target="_blank" rel="noopener noreferrer"`) {
		t.Fatalf("dropdown markup missing: %s", html)
	}
	if !strings.Contains(html, `<a href="/resources" class="nav-dropdown-link">资源</a>`) {
		t.Fatalf("dropdown parent link missing: %s", html)
	}
	if !strings.Contains(html, `aria-label="展开「资源」子菜单"`) {
		t.Fatalf("dropdown toggle label missing: %s", html)
	}
	page := string(injectMenu([]byte(`<nav>{{MOTE_NAV}}</nav>`), MenuConfig{Items: []MenuItem{
		{Key: "home", Type: "system", Name: "首页", URL: "/"},
	}}))
	if strings.Contains(page, "{{MOTE_NAV}}") || !strings.Contains(page, `href="/"`) {
		t.Fatalf("placeholder was not injected: %s", page)
	}
}

func TestRenderMenuHTMLActiveNavByPath(t *testing.T) {
	cfg := MenuConfig{Items: []MenuItem{
		{Key: "home", Type: "system", Name: "首页", URL: "/"},
		{Key: "moments", Type: "system", Name: "瞬间", URL: "/moments"},
		{Key: "detection", Type: "system", Name: "检测", URL: "/detection"},
		{Type: "custom", Name: "资源", URL: "/resources", Children: []MenuItem{
			{Type: "custom", Name: "文档", URL: "/docs"},
		}},
		{Type: "custom", Name: "外链", URL: "https://example.com/posts"},
	}}

	tests := []struct {
		name        string
		path        string
		origin      string
		wantActive  string
		wantNoMatch string
	}{
		{name: "article maps home", path: "/post/hello", wantActive: `<a href="/" data-nav="home" aria-current="page">首页</a>`, wantNoMatch: `data-nav="moments" aria-current`},
		{name: "trailing slash", path: "/moments/", wantActive: `<a href="/moments" data-nav="moments" aria-current="page">瞬间</a>`, wantNoMatch: `data-nav="home" aria-current`},
		{name: "probe alias maps detection", path: "/probe", wantActive: `<a href="/detection" data-nav="detection" aria-current="page">检测</a>`, wantNoMatch: `data-nav="home" aria-current`},
		{name: "custom exact wins", path: "/resources", wantActive: `<a href="/resources" class="nav-dropdown-link" aria-current="page">资源</a>`, wantNoMatch: `data-nav="home" aria-current`},
		{name: "child exact marks dropdown", path: "/docs", wantActive: `<div class="nav-dropdown is-active" data-nav-dropdown><a href="/resources" class="nav-dropdown-link">资源</a>`, wantNoMatch: `data-nav="home" aria-current`},
		{name: "query ignored", path: "/docs", origin: "http://localhost", wantActive: `<a href="/docs" data-menu-child="1" aria-current="page">文档</a>`, wantNoMatch: `data-nav="home" aria-current`},
		{name: "external link ignored", path: "/posts", origin: "http://localhost", wantActive: `<a href="/" data-nav="home" aria-current="page">首页</a>`, wantNoMatch: `href="https://example.com/posts" aria-current`},
		{name: "same origin absolute link matches", path: "/docs", origin: "http://localhost", wantActive: `<a href="/docs" data-menu-child="1" aria-current="page">文档</a>`, wantNoMatch: `data-nav="home" aria-current`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			html := renderMenuHTMLForPath(cfg, tc.path, tc.origin)
			if !strings.Contains(html, tc.wantActive) {
				t.Fatalf("path %q missing active markup %q:\n%s", tc.path, tc.wantActive, html)
			}
			if tc.wantNoMatch != "" && strings.Contains(html, tc.wantNoMatch) {
				t.Fatalf("path %q unexpectedly matched %q:\n%s", tc.path, tc.wantNoMatch, html)
			}
		})
	}

	// Same-origin absolute menu URLs resolve to the same path.
	absoluteCfg := MenuConfig{Items: []MenuItem{
		{Key: "home", Type: "system", Name: "首页", URL: "/"},
		{Type: "custom", Name: "文档", URL: "http://localhost/docs"},
	}}
	html := renderMenuHTMLForPath(absoluteCfg, "/docs", "http://localhost")
	if !strings.Contains(html, `<a href="http://localhost/docs" aria-current="page">文档</a>`) {
		t.Fatalf("same-origin absolute link should be active:\n%s", html)
	}
	html = renderMenuHTMLForPath(absoluteCfg, "/docs", "https://other.example")
	if strings.Contains(html, `href="http://localhost/docs" aria-current`) {
		t.Fatalf("other-origin absolute link must not be active:\n%s", html)
	}
}

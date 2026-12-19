package server_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestNavArchiveAndLinksSSR(t *testing.T) {
	_, c := configuredInstance(t)

	code, resp, _ := c.call(http.MethodPost, "/api/admin/nav/groups", "http://blog.example.com", map[string]any{
		"name": "常用推荐", "slug": "recommended", "description": "常用工具与服务",
	})
	if code != http.StatusCreated {
		t.Fatalf("create nav group: %d %+v", code, resp.Error)
	}
	var group struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(resp.Data, &group); err != nil {
		t.Fatalf("decode nav group: %v", err)
	}
	code, resp, _ = c.call(http.MethodPost, "/api/admin/nav/items", "http://blog.example.com", map[string]any{
		"group_id": group.ID, "name": "GitHub", "url": "https://github.com", "description": "代码托管",
	})
	if code != http.StatusCreated {
		t.Fatalf("create nav item: %d %+v", code, resp.Error)
	}

	code, _, body := c.call(http.MethodGet, "/nav", "", nil)
	if code != http.StatusOK {
		t.Fatalf("nav status = %d", code)
	}
	for _, want := range []string{
		`data-nav-page`,
		`class="nav-group-summary"`,
		`class="nav-group-count"`,
		`class="nav-icon nav-icon--has-image"`,
		`class="nav-item-host">github.com`,
		`data-nav-search="github 代码托管"`,
	} {
		if !strings.Contains(string(body), want) {
			t.Errorf("nav SSR missing %q", want)
		}
	}

	code, _, body = c.call(http.MethodGet, "/archive", "", nil)
	if code != http.StatusOK {
		t.Fatalf("archive status = %d", code)
	}
	for _, want := range []string{
		`class="archive-page"`,
		`class="archive-year"`,
		`class="archive-months"`,
		`class="archive-bar-fill"`,
	} {
		if !strings.Contains(string(body), want) {
			t.Errorf("archive SSR missing %q", want)
		}
	}
	if strings.Contains(string(body), `class="archive-index"`) || strings.Contains(string(body), `class="post-list"`) {
		t.Error("archive still renders the old index or post list")
	}

	code, resp, _ = c.call(http.MethodPost, "/api/admin/links", "http://blog.example.com", map[string]any{
		"name": "Example", "url": "https://example.com", "description": "示例站点", "status": "approved",
	})
	if code != http.StatusCreated {
		t.Fatalf("create link: %d %+v", code, resp.Error)
	}
	code, _, body = c.call(http.MethodGet, "/links", "", nil)
	if code != http.StatusOK {
		t.Fatalf("links status = %d", code)
	}
	for _, want := range []string{
		`class="friend-card"`,
		`href="/links/apply"`,
		`class="button"`,
		`class="friend-host">example.com`,
	} {
		if !strings.Contains(string(body), want) {
			t.Errorf("links SSR missing %q", want)
		}
	}
	if strings.Contains(string(body), `data-friend-form`) {
		t.Error("links page should link to the application page instead of embedding the form")
	}

	code, _, body = c.call(http.MethodGet, "/links/apply", "", nil)
	if code != http.StatusOK {
		t.Fatalf("links apply status = %d", code)
	}
	if got := c.last.Get("X-Robots-Tag"); !strings.Contains(got, "noindex") {
		t.Errorf("links apply X-Robots-Tag = %q", got)
	}
	for _, want := range []string{
		`data-friend-apply`,
		`data-friend-form`,
		`id="link-name"`,
		`placeholder="例如：您的网站名"`,
		`id="link-url"`,
		`data-friend-submit`,
		`href="/links"`,
	} {
		if !strings.Contains(string(body), want) {
			t.Errorf("links apply SSR missing %q", want)
		}
	}

	code, _, body = c.call(http.MethodGet, "/search?q=example", "", nil)
	if code != http.StatusOK {
		t.Fatalf("search status = %d", code)
	}
	for _, want := range []string{
		`class="search-field"`,
		`data-search-clear`,
		`<svg viewBox="0 0 24 24"`,
	} {
		if !strings.Contains(string(body), want) {
			t.Errorf("search SSR missing %q", want)
		}
	}
	if strings.Contains(string(body), `<span class="search-icon" aria-hidden="true">#</span>`) {
		t.Error("search still uses a text hash instead of an icon")
	}
}

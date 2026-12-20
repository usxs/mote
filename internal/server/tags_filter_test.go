package server_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestHomeTagsToggleMultiSelectAndPagination(t *testing.T) {
	_, c := configuredInstance(t)
	origin := "http://blog.example.com"

	create := func(slug, title string, tags []string) {
		t.Helper()
		code, resp, _ := c.call(http.MethodPost, "/api/admin/posts", origin, map[string]any{
			"title": title, "slug": slug, "content": "body", "status": "published", "tags": tags,
		})
		if code != http.StatusCreated {
			t.Fatalf("create post %s: %d %+v", slug, code, resp.Error)
		}
	}
	create("both-a", "Both A", []string{"Go", "Web"})
	create("both-b", "Both B", []string{"Go", "Web", "Other"})
	create("go-only", "Go Only", []string{"Go"})
	create("web-only", "Web Only", []string{"Web"})

	// Public API supports comma-separated tags combined with AND.
	code, resp, _ := c.call(http.MethodGet, "/api/v1/posts?tags=go,web&limit=10", "", nil)
	if code != http.StatusOK {
		t.Fatalf("public posts status = %d %+v", code, resp.Error)
	}
	var posts []struct {
		Slug string `json:"slug"`
	}
	if err := json.Unmarshal(resp.Data, &posts); err != nil {
		t.Fatalf("decode posts: %v", err)
	}
	if len(posts) != 2 || posts[0].Slug != "both-b" || posts[1].Slug != "both-a" {
		t.Fatalf("tags=go,web posts = %+v", posts)
	}
	var meta struct {
		Pagination struct {
			Total int `json:"total"`
		} `json:"pagination"`
	}
	_ = json.Unmarshal(resp.Meta, &meta)
	if meta.Pagination.Total != 2 {
		t.Fatalf("tags=go,web total = %d", meta.Pagination.Total)
	}

	// Reduce page size to verify pagination keeps the selected tags in URLs.
	code, resp, _ = c.call(http.MethodGet, "/api/admin/settings", "", nil)
	if code != http.StatusOK {
		t.Fatalf("get settings = %d %+v", code, resp.Error)
	}
	var settings struct {
		Site map[string]any `json:"site"`
	}
	if err := json.Unmarshal(resp.Data, &settings); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	settings.Site["posts_per_page"] = 1
	code, resp, _ = c.call(http.MethodPut, "/api/admin/settings", origin, map[string]any{"site": settings.Site})
	if code != http.StatusOK {
		t.Fatalf("save settings = %d %+v", code, resp.Error)
	}

	code, _, body := c.call(http.MethodGet, "/?tags=go,web", "", nil)
	if code != http.StatusOK {
		t.Fatalf("filtered home status = %d", code)
	}
	html := string(body)
	for _, want := range []string{
		`Both B`,
		`data-tag-toggle="go"`,
		`aria-pressed="true"`,
		`href="/?tags=web"`,
		`href="/?tags=go"`,
		`href="/?tags=go,other,web"`,
		`href="/?tags=go,web&amp;page=2"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("filtered home missing %q", want)
		}
	}
	if strings.Contains(html, `Go Only`) || strings.Contains(html, `Web Only`) {
		t.Error("filtered home included a post that does not contain both selected tags")
	}
	// Both A lives on page 2; make sure page 2 still carries the selected tags.
	code, _, page2 := c.call(http.MethodGet, "/?tags=go,web&page=2", "", nil)
	if code != http.StatusOK || !strings.Contains(string(page2), "Both A") {
		t.Fatalf("page 2 should preserve tag filter: status %d", code)
	}

	// A tag detail page links to the multi-select home view, keeping the base tag.
	code, _, tagPage := c.call(http.MethodGet, "/tag/go", "", nil)
	if code != http.StatusOK {
		t.Fatalf("tag page status = %d", code)
	}
	if !strings.Contains(string(tagPage), `href="/?tags=go,web"`) {
		t.Error("tag page should link to multi-select home view including the base tag")
	}

	// Empty intersection renders an empty filtered state, not a 404.
	code, _, empty := c.call(http.MethodGet, "/?tags=go,does-not-exist", "", nil)
	if code != http.StatusOK {
		t.Fatalf("empty filtered home status = %d, want 200", code)
	}
	for _, want := range []string{`没有同时包含所选标签的文章。`, `href="/"`, `清除标签筛选`} {
		if !strings.Contains(string(empty), want) {
			t.Errorf("empty filtered home missing %q", want)
		}
	}
}

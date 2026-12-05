package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/usxs/mote/internal/server"
)

func configuredInstance(t *testing.T) (*server.Server, *client) {
	t.Helper()
	srv := newTestServer(t)
	c := &client{t: t, srv: srv}
	if code, resp, _ := c.call(http.MethodPost, "/api/setup/site", "http://blog.example.com", map[string]string{
		"name": "Mote Test", "description": "A tiny test site",
		"frontend_url": "https://mote.example.com", "backend_url": "https://api.mote.example.com",
	}); code != 200 {
		t.Fatalf("setup site: %d %+v", code, resp.Error)
	}
	if code, resp, _ := c.call(http.MethodPost, "/api/setup/database", "http://blog.example.com", map[string]string{"driver": "sqlite"}); code != 200 {
		t.Fatalf("setup db: %d %+v", code, resp.Error)
	}
	if code, resp, _ := c.call(http.MethodPost, "/api/setup/admin", "http://blog.example.com", map[string]string{
		"username": "tester", "password": "very-secret-123",
	}); code != 201 {
		t.Fatalf("setup admin: %d %+v", code, resp.Error)
	}
	if code, resp, _ := c.call(http.MethodPost, "/api/setup/finish", "http://blog.example.com", nil); code != 200 {
		t.Fatalf("finish: %d %+v", code, resp.Error)
	}
	if code, resp, _ := c.call(http.MethodPost, "/api/admin/posts", "http://blog.example.com", map[string]any{
		"title": "Hello Mote", "slug": "hello-mote",
		"content": "# Hi\n\nBody text for the description.",
		"excerpt": "A hand-written excerpt.", "status": "published",
	}); code != 201 {
		t.Fatalf("create post: %d %+v", code, resp.Error)
	}
	if code, resp, _ := c.call(http.MethodPost, "/api/admin/posts", "http://blog.example.com", map[string]any{
		"title": "Secret Draft", "slug": "secret-draft", "content": "draft body", "status": "draft",
	}); code != 201 {
		t.Fatalf("create draft: %d %+v", code, resp.Error)
	}
	return srv, c
}

func TestSEOMetadataAndSitemap(t *testing.T) {
	_, c := configuredInstance(t)

	code, _, body := c.call(http.MethodGet, "/", "", nil)
	if code != 200 {
		t.Fatalf("home status = %d", code)
	}
	html := string(body)
	for _, want := range []string{
		"<title>Mote Test</title>",
		`<link rel="canonical" href="https://mote.example.com/">`,
		`<meta name="robots" content="index,follow`,
		`<meta property="og:type" content="website">`,
		`"@type":"WebSite"`,
		`"@type":"Organization"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("home HTML missing %q\n%s", want, html)
		}
	}
	if strings.Contains(html, `data-seo-lang`) {
		t.Error("lang marker was not replaced")
	}

	code, _, body = c.call(http.MethodGet, "/post/hello-mote", "", nil)
	if code != 200 {
		t.Fatalf("post status = %d", code)
	}
	html = string(body)
	for _, want := range []string{
		"<title>Hello Mote · Mote Test</title>",
		`<link rel="canonical" href="https://mote.example.com/post/hello-mote">`,
		`<meta property="og:type" content="article">`,
		`<meta name="description" content="A hand-written excerpt.">`,
		`"@type":"BlogPosting"`,
		`"@type":"BreadcrumbList"`,
		`"datePublished"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("post HTML missing %q\n%s", want, html)
		}
	}

	code, _, body = c.call(http.MethodGet, "/missing-page", "", nil)
	if code != 404 {
		t.Fatalf("missing status = %d, want 404", code)
	}
	if !strings.Contains(string(body), `content="noindex,nofollow"`) {
		t.Error("missing page should be noindex")
	}

	code, _, body = c.call(http.MethodGet, "/sitemap.xml", "", nil)
	if code != 200 {
		t.Fatalf("sitemap status = %d", code)
	}
	sitemap := string(body)
	for _, want := range []string{
		"<loc>https://mote.example.com/post/hello-mote</loc>",
		"<loc>https://mote.example.com/</loc>",
	} {
		if !strings.Contains(sitemap, want) {
			t.Errorf("sitemap missing %q\n%s", want, sitemap)
		}
	}
	for _, unwanted := range []string{"secret-draft", "/admin", "/search", "/probe"} {
		if strings.Contains(sitemap, unwanted) {
			t.Errorf("sitemap should not contain %q\n%s", unwanted, sitemap)
		}
	}

	code, _, body = c.call(http.MethodGet, "/robots.txt", "", nil)
	if code != 200 {
		t.Fatalf("robots status = %d", code)
	}
	robots := string(body)
	for _, want := range []string{"Allow: /", "Disallow: /admin/", "Disallow: /api/", "Sitemap: https://mote.example.com/sitemap.xml"} {
		if !strings.Contains(robots, want) {
			t.Errorf("robots missing %q\n%s", want, robots)
		}
	}
}

func TestSEOIndexingCanBeDisabled(t *testing.T) {
	_, c := configuredInstance(t)

	code, resp, _ := c.call(http.MethodGet, "/api/admin/settings", "", nil)
	if code != 200 {
		t.Fatalf("get settings: %d", code)
	}
	var payload struct {
		Site map[string]any `json:"site"`
	}
	if err := json.Unmarshal(resp.Data, &payload); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	payload.Site["seo"] = map[string]any{
		"default_title":       "Custom SEO title",
		"default_description": "Custom SEO description",
		"allow_indexing":      false,
		"canonical_url":       "https://canonical.example.com",
		"google_verification": "google-token_123",
		"bing_verification":   "bing-token-456",
	}
	if code, resp, _ := c.call(http.MethodPut, "/api/admin/settings", "http://blog.example.com", map[string]any{
		"site": payload.Site,
	}); code != 200 {
		t.Fatalf("save settings: %d %+v", code, resp.Error)
	}

	code, _, body := c.call(http.MethodGet, "/", "", nil)
	if code != 200 {
		t.Fatalf("home status = %d", code)
	}
	html := string(body)
	for _, want := range []string{
		"<title>Custom SEO title</title>",
		`<meta name="robots" content="noindex,nofollow">`,
		`<link rel="canonical" href="https://canonical.example.com/">`,
		`<meta name="google-site-verification" content="google-token_123">`,
		`<meta name="msvalidate.01" content="bing-token-456">`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("disabled home missing %q\n%s", want, html)
		}
	}

	if code, _, _ := c.call(http.MethodGet, "/sitemap.xml", "", nil); code != 404 {
		t.Errorf("sitemap status = %d, want 404 when indexing is disabled", code)
	}
	code, _, body = c.call(http.MethodGet, "/robots.txt", "", nil)
	if code != 200 || !strings.Contains(string(body), "Disallow: /") || strings.Contains(string(body), "Sitemap:") {
		t.Errorf("robots when indexing disabled = %d\n%s", code, body)
	}
}

func TestServerRenderedContentIsCrawlable(t *testing.T) {
	srv, c := configuredInstance(t)

	code, _, body := c.call(http.MethodGet, "/", "", nil)
	if code != 200 {
		t.Fatalf("home status = %d", code)
	}
	html := string(body)
	for _, want := range []string{
		`<h1 class="page-title">Mote Test</h1>`,
		`href="/post/hello-mote"`,
		`<link rel="alternate" type="application/rss+xml"`,
		`href="https://mote.example.com/feed.xml"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("home HTML missing %q\n%s", want, html)
		}
	}

	code, _, body = c.call(http.MethodGet, "/post/hello-mote", "", nil)
	if code != 200 {
		t.Fatalf("post status = %d", code)
	}
	html = string(body)
	for _, want := range []string{
		`<h1 class="article-title">Hello Mote</h1>`,
		`Body text for the description.`,
		`<div class="prose rich-content">`,
		`aria-label="面包屑"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("post HTML missing %q\n%s", want, html)
		}
	}

	code, _, body = c.call(http.MethodGet, "/missing-page", "", nil)
	if code != 404 {
		t.Fatalf("missing status = %d, want 404", code)
	}
	if !strings.Contains(string(body), "你访问的页面不存在") {
		t.Error("missing page should include the server-rendered 404 state")
	}

	// The public frontend proxy opts out of the API-host noindex rule.
	req := httptest.NewRequest(http.MethodGet, "http://api.mote.example.com/post/hello-mote", nil)
	req.Host = "api.mote.example.com"
	req.Header.Set("X-Mote-Public-Frontend", "1")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("proxied api status = %d", rec.Code)
	}
	if got := rec.Header().Get("X-Robots-Tag"); got != "" {
		t.Errorf("proxied api X-Robots-Tag = %q, want empty", got)
	}
	if strings.Contains(rec.Body.String(), `content="noindex,nofollow"`) {
		t.Error("proxied api page should stay indexable")
	}
}

func TestPostSlugWithDotIsServed(t *testing.T) {
	_, c := configuredInstance(t)
	const slug = "分享一个-.cc-域名"
	code, resp, _ := c.call(http.MethodPost, "/api/admin/posts", "http://blog.example.com", map[string]any{
		"title": "分享一个 .cc 域名", "slug": slug,
		"content": "带点的 slug 正文。", "status": "published",
	})
	if code != http.StatusCreated {
		t.Fatalf("create dot-slug post: %d %+v", code, resp.Error)
	}

	code, _, body := c.call(http.MethodGet, "/post/"+slug, "", nil)
	if code != http.StatusOK {
		t.Fatalf("dot-slug post status = %d", code)
	}
	html := string(body)
	for _, want := range []string{
		"<title>分享一个 .cc 域名 · Mote Test</title>",
		"带点的 slug 正文。",
		`<h1 class="article-title">分享一个 .cc 域名</h1>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("dot-slug HTML missing %q\n%s", want, html)
		}
	}
}

func TestBackendHostIsNoIndex(t *testing.T) {
	srv, _ := configuredInstance(t)

	req := httptest.NewRequest(http.MethodGet, "http://api.mote.example.com/", nil)
	req.Host = "api.mote.example.com"
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("api home status = %d", rec.Code)
	}
	if got := rec.Header().Get("X-Robots-Tag"); got != "noindex, nofollow" {
		t.Errorf("api X-Robots-Tag = %q", got)
	}
	if !strings.Contains(rec.Body.String(), `content="noindex,nofollow"`) {
		t.Error("api home should carry a noindex meta tag")
	}

	req = httptest.NewRequest(http.MethodGet, "http://api.mote.example.com/robots.txt", nil)
	req.Host = "api.mote.example.com"
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("api robots status = %d", rec.Code)
	}
	robots := rec.Body.String()
	if !strings.Contains(robots, "Disallow: /") {
		t.Errorf("api robots should disallow crawling\n%s", robots)
	}
	if strings.Contains(robots, "Sitemap:") {
		t.Errorf("api robots should not advertise a sitemap\n%s", robots)
	}

	req = httptest.NewRequest(http.MethodGet, "http://api.mote.example.com/robots.txt", nil)
	req.Host = "api.mote.example.com"
	req.Header.Set("X-Mote-Public-Frontend", "1")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("proxied robots status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Allow: /") {
		t.Errorf("proxied robots should allow crawling\n%s", rec.Body.String())
	}
}

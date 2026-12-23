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
		"site_url": "https://blog.example.com",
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

func bareInstance(t *testing.T) (*server.Server, *client) {
	t.Helper()
	srv := newTestServer(t)
	c := &client{t: t, srv: srv}
	if code, resp, _ := c.call(http.MethodPost, "/api/setup/site", "http://blog.example.com", map[string]string{
		"name": "Mote Test", "description": "A tiny test site",
		"site_url": "https://blog.example.com",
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
	return srv, c
}

func TestEmptyHomeIsNoIndexAndSitemapHasNoEmptySections(t *testing.T) {
	_, c := bareInstance(t)

	code, _, body := c.call(http.MethodGet, "/", "", nil)
	if code != 200 {
		t.Fatalf("empty home status = %d", code)
	}
	if !strings.Contains(string(body), `content="noindex,nofollow"`) {
		t.Error("empty home should carry a noindex robots meta")
	}
	if got := c.last.Get("X-Robots-Tag"); !strings.Contains(got, "noindex") {
		t.Errorf("empty home X-Robots-Tag = %q", got)
	}

	code, _, body = c.call(http.MethodGet, "/sitemap.xml", "", nil)
	if code != 200 {
		t.Fatalf("sitemap status = %d", code)
	}
	for _, unwanted := range []string{
		"<loc>https://blog.example.com/</loc>",
		"/moments</loc>", "/archive</loc>", "/links</loc>",
	} {
		if strings.Contains(string(body), unwanted) {
			t.Errorf("empty site sitemap should not contain %q\n%s", unwanted, body)
		}
	}
	if !strings.Contains(string(body), "/nav</loc>") {
		t.Errorf("seeded nav content should stay in the sitemap\n%s", body)
	}
}

func TestEmptyLinksStaysReachableWhileEmptyMomentsIs404(t *testing.T) {
	_, c := configuredInstance(t)

	code, _, body := c.call(http.MethodGet, "/links", "", nil)
	if code != http.StatusOK {
		t.Fatalf("/links status = %d, want 200", code)
	}
	for _, want := range []string{
		"友链",
		`class="friend-empty"`,
		"还没有公开的友链，欢迎成为第一位朋友。",
		`href="/links/apply"`,
	} {
		if !strings.Contains(string(body), want) {
			t.Errorf("empty /links missing %q\n%s", want, body)
		}
	}
	if strings.Contains(string(body), "HTTP 404") {
		t.Error("empty /links should render the links page, not the 404 error template")
	}

	code, _, body = c.call(http.MethodGet, "/moments", "", nil)
	if code != http.StatusNotFound {
		t.Errorf("/moments status = %d, want 404", code)
	}
	if !strings.Contains(string(body), "HTTP 404") {
		t.Errorf("/moments should use the error template, got %s", body)
	}
	if got := c.last.Get("X-Robots-Tag"); !strings.Contains(got, "noindex") {
		t.Errorf("/moments X-Robots-Tag = %q", got)
	}

	code, _, body = c.call(http.MethodGet, "/links/apply", "", nil)
	if code != http.StatusOK {
		t.Fatalf("/links/apply status = %d, want 200", code)
	}
	if !strings.Contains(string(body), `href="/links">返回友链`) {
		t.Errorf("/links/apply should always point back to /links\n%s", body)
	}

	code, _, body = c.call(http.MethodGet, "/api/v1/menu", "", nil)
	if code != http.StatusOK {
		t.Fatalf("/api/v1/menu status = %d, want 200", code)
	}
	if !strings.Contains(string(body), `"/links"`) {
		t.Errorf("public menu should keep the friend-links entry even when no links are approved\n%s", body)
	}
	if strings.Contains(string(body), `"/moments"`) {
		t.Errorf("public menu should not link to an empty moments section\n%s", body)
	}

	_, _, body = c.call(http.MethodGet, "/sitemap.xml", "", nil)
	for _, unwanted := range []string{"/links</loc>", "/moments</loc>"} {
		if strings.Contains(string(body), unwanted) {
			t.Errorf("sitemap should not contain empty section %q\n%s", unwanted, body)
		}
	}
}

func TestEmptyCategoryIs404AndHiddenFromDiscovery(t *testing.T) {
	_, c := configuredInstance(t)

	code, resp, _ := c.call(http.MethodPost, "/api/admin/categories", "http://blog.example.com", map[string]any{
		"name": "空分类", "slug": "empty-category",
	})
	if code != http.StatusCreated {
		t.Fatalf("create empty category: %d %+v", code, resp.Error)
	}

	code, _, body := c.call(http.MethodGet, "/category/empty-category", "", nil)
	if code != http.StatusNotFound {
		t.Fatalf("empty category status = %d, want 404", code)
	}
	if !strings.Contains(string(body), "HTTP 404") {
		t.Error("empty category should use the error template")
	}

	_, _, home := c.call(http.MethodGet, "/", "", nil)
	if strings.Contains(string(home), `href="/category/empty-category"`) {
		t.Error("sidebar should not link to a category with no visible posts")
	}

	_, _, sitemap := c.call(http.MethodGet, "/sitemap.xml", "", nil)
	if strings.Contains(string(sitemap), "category/empty-category") {
		t.Error("sitemap should not contain a category with no visible posts")
	}
}

func TestHiddenPostDoesNotCreateVisibleCategoryOrTag(t *testing.T) {
	_, c := configuredInstance(t)

	code, resp, _ := c.call(http.MethodPost, "/api/admin/categories", "http://blog.example.com", map[string]any{
		"name": "隐藏分类", "slug": "hidden-category",
	})
	if code != http.StatusCreated {
		t.Fatalf("create hidden category: %d %+v", code, resp.Error)
	}
	var category struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(resp.Data, &category); err != nil {
		t.Fatalf("decode category: %v", err)
	}
	code, resp, _ = c.call(http.MethodPost, "/api/admin/posts", "http://blog.example.com", map[string]any{
		"title": "Hidden Post", "slug": "hidden-post", "content": "only for the owner",
		"status": "published", "hidden": true, "category_id": category.ID,
		"tags": []string{"Hidden Tag"},
	})
	if code != http.StatusCreated {
		t.Fatalf("create hidden post: %d %+v", code, resp.Error)
	}

	for _, path := range []string{"/post/hidden-post", "/category/hidden-category", "/tag/hidden-tag"} {
		if code, _, _ := c.call(http.MethodGet, path, "", nil); code != http.StatusNotFound {
			t.Errorf("%s status = %d, want 404", path, code)
		}
	}

	_, _, home := c.call(http.MethodGet, "/", "", nil)
	for _, unwanted := range []string{"/category/hidden-category", "/tag/hidden-tag"} {
		if strings.Contains(string(home), unwanted) {
			t.Errorf("home should not link to %q", unwanted)
		}
	}

	_, _, sitemap := c.call(http.MethodGet, "/sitemap.xml", "", nil)
	for _, unwanted := range []string{"category/hidden-category", "tag/hidden-tag", "post/hidden-post"} {
		if strings.Contains(string(sitemap), unwanted) {
			t.Errorf("sitemap should not contain %q", unwanted)
		}
	}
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
		`<link rel="canonical" href="https://blog.example.com/">`,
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
		`<link rel="canonical" href="https://blog.example.com/post/hello-mote">`,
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
		"<loc>https://blog.example.com/post/hello-mote</loc>",
		"<loc>https://blog.example.com/</loc>",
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
	for _, want := range []string{
		"Allow: /", "Disallow: /admin/", "Disallow: /api/",
		"User-agent: ClaudeBot", "User-agent: Claude-SearchBot", "User-agent: Claude-User",
		"User-agent: Claude-Agent", "User-agent: anthropic-ai", "User-agent: Claude-Web",
		"User-agent: claude-code", "User-agent: claude-cli", "User-agent: claude-desktop",
		"User-agent: claude-mcp", "User-agent: anthropicbot", "Disallow: /\n",
		"Sitemap: https://blog.example.com/sitemap.xml",
	} {
		if !strings.Contains(robots, want) {
			t.Errorf("robots missing %q\n%s", want, robots)
		}
	}

	code, _, body = c.call(http.MethodGet, "/.well-known/tdmrep.json", "", nil)
	if code != 200 {
		t.Fatalf("tdmrep status = %d", code)
	}
	if strings.TrimSpace(string(body)) != `[{"location":"/","tdm-reservation":1}]` {
		t.Errorf("tdmrep body = %q", body)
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

func TestShellBrandingIsServerRendered(t *testing.T) {
	_, c := configuredInstance(t)

	code, _, body := c.call(http.MethodGet, "/", "", nil)
	if code != http.StatusOK {
		t.Fatalf("home status = %d", code)
	}
	if !strings.Contains(string(body), `<span id="brand-name">Mote Test</span>`) {
		t.Fatalf("shell branding was not injected: %s", body)
	}
}

func TestPaginationOutOfRangeIs404(t *testing.T) {
	_, c := configuredInstance(t)

	code, _, body := c.call(http.MethodGet, "/?page=999", "", nil)
	if code != http.StatusNotFound {
		t.Fatalf("out-of-range page status = %d, want 404", code)
	}
	if !strings.Contains(string(body), "HTTP 404") {
		t.Fatalf("out-of-range page body = %s", body)
	}

	code, _, body = c.call(http.MethodGet, "/archive?page=999", "", nil)
	if code != http.StatusNotFound {
		t.Fatalf("out-of-range archive status = %d, want 404", code)
	}
	if strings.Contains(string(body), "assets/app.js") {
		t.Fatal("out-of-range archive must use the error template, not the SPA shell")
	}
}

func TestServerRenderedContentIsCrawlable(t *testing.T) {
	_, c := configuredInstance(t)

	code, _, body := c.call(http.MethodGet, "/", "", nil)
	if code != 200 {
		t.Fatalf("home status = %d", code)
	}
	html := string(body)
	for _, want := range []string{
		`<h1 class="page-title">Mote Test</h1>`,
		`href="/post/hello-mote"`,
		`<link rel="alternate" type="application/rss+xml"`,
		`href="https://blog.example.com/feed.xml"`,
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

func TestNonPublicHostIsNoIndex(t *testing.T) {
	srv, _ := configuredInstance(t)

	req := httptest.NewRequest(http.MethodGet, "http://api.blog.example.com/", nil)
	req.Host = "api.blog.example.com"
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

	req = httptest.NewRequest(http.MethodGet, "http://api.blog.example.com/robots.txt", nil)
	req.Host = "api.blog.example.com"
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

	req = httptest.NewRequest(http.MethodGet, "http://blog.example.com/robots.txt", nil)
	req.Host = "blog.example.com"
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("public robots status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Allow: /") {
		t.Errorf("public robots should allow crawling\n%s", rec.Body.String())
	}
}

func TestErrorPagesUseRealStatusAndDoNotLoadSPA(t *testing.T) {
	_, c := configuredInstance(t)

	code, _, body := c.call(http.MethodGet, "/this-page-does-not-exist", "", nil)
	if code != http.StatusNotFound {
		t.Fatalf("missing page status = %d, want 404", code)
	}
	html := string(body)
	if !strings.Contains(html, "HTTP 404") || !strings.Contains(html, "页面不存在") {
		t.Fatalf("missing page body = %s", html)
	}
	if strings.Contains(html, "assets/app.js") {
		t.Fatal("404 page must not load the SPA")
	}
	if got := c.lastHeader("X-Robots-Tag"); !strings.Contains(got, "noindex") {
		t.Fatalf("404 X-Robots-Tag = %q", got)
	}
}

func TestPrivateSiteReturns401HTML(t *testing.T) {
	_, c := configuredInstance(t)

	code, resp, _ := c.call(http.MethodGet, "/api/admin/settings", "", nil)
	if code != http.StatusOK {
		t.Fatalf("get settings: %d %+v", code, resp.Error)
	}
	var payload struct {
		Site map[string]any `json:"site"`
	}
	if err := json.Unmarshal(resp.Data, &payload); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	payload.Site["private"] = true
	if code, resp, _ := c.call(http.MethodPut, "/api/admin/settings", "http://blog.example.com", map[string]any{"site": payload.Site}); code != http.StatusOK {
		t.Fatalf("save private setting: %d %+v", code, resp.Error)
	}

	code, _, body := c.call(http.MethodGet, "/", "", nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("private home status = %d, want 401", code)
	}
	html := string(body)
	if !strings.Contains(html, "HTTP 401") || !strings.Contains(html, "仅管理员") {
		t.Fatalf("private page body = %s", html)
	}
	if strings.Contains(html, "assets/app.js") {
		t.Fatal("private page must not load the SPA")
	}
}

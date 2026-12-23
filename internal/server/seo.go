package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/usxs/mote/internal/config"
	"github.com/usxs/mote/internal/store"
	"github.com/usxs/mote/internal/textutil"
)

// seoView is the fully resolved metadata for one public page. It is produced
// on the server so crawlers see correct tags in the initial HTML.
type seoView struct {
	Title       string
	Description string
	Canonical   string
	Image       string
	Type        string
	Lang        string
	Base        string
	NoIndex     bool
	NotFound    bool
	Status      int
	Section     string
	ListName    string
	ListSlug    string
	Post        *store.Post
	Page        *store.Page
	Breadcrumbs []seoBreadcrumb
}

type seoBreadcrumb struct {
	Name string
	URL  string
}

// seoBase is the public origin used by canonical links, sitemap entries and
// JSON-LD. The configured site origin wins over the request host so the public
// URL stays stable regardless of which local address reaches Mote.
func (s *Server) seoBase(r *http.Request, sc SiteConfig) string {
	if base := strings.TrimRight(strings.TrimSpace(sc.SEO.CanonicalURL), "/"); base != "" {
		return base
	}
	if base := strings.TrimRight(strings.TrimSpace(sc.SiteURL), "/"); base != "" {
		return base
	}
	return strings.TrimRight(requestBaseURL(r), "/")
}

// isNonPublicHost reports whether the request is being served from an origin
// other than the configured site URL (for example the tunnel's internal API
// hostname or a preview deployment). Those HTML responses must stay out of
// search indexes; the canonical pages are served from the single site origin.
func (s *Server) isNonPublicHost(r *http.Request, sc SiteConfig) bool {
	site := strings.TrimSpace(sc.SiteURL)
	if site == "" {
		return false
	}
	u, err := url.Parse(site)
	if err != nil || u.Hostname() == "" {
		return false
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return !strings.EqualFold(host, u.Hostname())
}

func (s *Server) seoTitle(sc SiteConfig) string {
	if title := strings.TrimSpace(sc.SEO.DefaultTitle); title != "" {
		return title
	}
	title := strings.TrimSpace(sc.Title)
	if title == "" {
		return "Mote"
	}
	return title
}

func (s *Server) seoDescription(sc SiteConfig) string {
	if desc := strings.TrimSpace(sc.SEO.DefaultDescription); desc != "" {
		return desc
	}
	return strings.TrimSpace(sc.Description)
}

func (s *Server) seoImage(base string, sc SiteConfig, cover string) string {
	for _, raw := range []string{strings.TrimSpace(cover), strings.TrimSpace(sc.SEO.ShareImage), strings.TrimSpace(sc.Logo)} {
		if raw == "" {
			continue
		}
		return absoluteURL(base, raw)
	}
	return ""
}

func absoluteURL(base, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return raw
	}
	if strings.HasPrefix(raw, "//") {
		if u, err := url.Parse(base); err == nil {
			return u.Scheme + ":" + raw
		}
		return "https:" + raw
	}
	if strings.HasPrefix(raw, "/") {
		return strings.TrimRight(base, "/") + raw
	}
	return strings.TrimRight(base, "/") + "/" + raw
}

func seoTruncate(s string, limit int) string {
	s = strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	if limit <= 0 {
		return s
	}
	return textutil.TruncateRunes(s, limit)
}

func seoSlug(path string) []string {
	path = strings.Trim(path, "/")
	if path == "" {
		return nil
	}
	parts := strings.Split(path, "/")
	for i := range parts {
		if decoded, err := url.PathUnescape(parts[i]); err == nil {
			parts[i] = decoded
		}
	}
	return parts
}

// resolveSEO maps the current public path to its page metadata. It returns a
// typed pageError for store failures so the handler can serve a real 5xx page
// instead of misclassifying every database error as a 404.
func (s *Server) resolveSEO(r *http.Request, sc SiteConfig) (seoView, error) {
	base := s.seoBase(r, sc)
	view := seoView{
		Title:       s.seoTitle(sc),
		Description: s.seoDescription(sc),
		Canonical:   base + "/",
		Type:        "website",
		Lang:        sc.Language,
		Base:        base,
		Image:       s.seoImage(base, sc, ""),
		NoIndex:     sc.Private || !sc.SEO.AllowIndexing,
		Section:     "home",
	}
	if view.Lang == "" {
		view.Lang = "zh-CN"
	}

	parts := seoSlug(r.URL.Path)
	st := s.db()
	notFound := func() seoView {
		view.Title = "页面不存在 · " + sc.Title
		view.Description = "你访问的页面不存在或已被移除。"
		view.Canonical = base + canonicalPath(r.URL.Path)
		view.NotFound = true
		view.NoIndex = true
		view.Status = http.StatusNotFound
		view.Section = "notfound"
		return view
	}
	pageNumber := func() int {
		n, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if n < 1 {
			return 1
		}
		return n
	}
	withPage := func(canonical string) string {
		if n := pageNumber(); n > 1 {
			return fmt.Sprintf("%s?page=%d", canonical, n)
		}
		return canonical
	}
	pageSuffix := func() string {
		if n := pageNumber(); n > 1 {
			return fmt.Sprintf(" · 第 %d 页", n)
		}
		return ""
	}

	if len(parts) == 0 {
		view.Title = s.seoTitle(sc) + pageSuffix()
		view.Description = s.seoDescription(sc)
		view.Canonical = withPage(base + "/")
		if st != nil {
			_, meta, err := st.ListPosts(r.Context(), store.ListOptions{Page: 1, Limit: 1}, true)
			if err == nil && meta.Total == 0 {
				// The home page stays reachable for a brand-new site, but an
				// empty stream must not be indexed as a soft 404.
				view.NoIndex = true
			}
		}
		return view, nil
	}

	switch parts[0] {
	case "moments":
		view.Section = "moments"
		view.Title = "瞬间 · " + sc.Title
		view.Description = "记录日常生活的短篇瞬间、图片与片段。"
		view.Canonical = base + "/moments"
		return view, nil
	case "nav":
		view.Section = "nav"
		view.Title = "导航 · " + sc.Title
		view.Description = "我收藏和推荐的网站、工具与资源。"
		view.Canonical = base + "/nav"
		return view, nil
	case "archive":
		view.Section = "archive"
		view.Title = "归档 · " + sc.Title
		view.Description = "按时间浏览全部文章。"
		view.Canonical = base + "/archive"
		return view, nil
	case "links":
		if len(parts) == 2 && parts[1] == "apply" {
			view.Section = "links-apply"
			view.Title = "申请友链 · " + sc.Title
			view.Description = "提交友链申请，审核通过后会展示在友链页面。"
			view.Canonical = base + "/links/apply"
			view.NoIndex = true
			return view, nil
		}
		if len(parts) > 1 {
			return notFound(), nil
		}
		view.Section = "links"
		view.Title = "友链 · " + sc.Title
		view.Description = "交换友链，发现更多有趣的站点。"
		view.Canonical = base + "/links"
		return view, nil
	case "detection", "probe":
		view.Section = "detection"
		view.Title = "检测 · " + sc.Title
		view.Description = "服务器运行状况与站点 HTTP 可用性一览。"
		view.Canonical = base + "/detection"
		view.NoIndex = true
		return view, nil
	case "search":
		view.Section = "search"
		view.Title = "搜索 · " + sc.Title
		view.Description = "搜索站内文章、页面与内容。"
		view.Canonical = base + "/search"
		view.NoIndex = true
		return view, nil
	}

	if st == nil {
		return view, errPageUnavailable(fmt.Errorf("数据库尚未初始化"))
	}

	switch parts[0] {
	case "post":
		if len(parts) != 2 {
			return notFound(), nil
		}
		post, err := st.GetPost(r.Context(), parts[1], true)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return notFound(), nil
			}
			return view, pageErrorFrom(err)
		}
		applyDefaultCover(post, sc)
		view.Type = "article"
		view.Section = "post"
		view.Title = strings.TrimSpace(post.Title) + " · " + sc.Title
		view.Canonical = base + "/post/" + url.PathEscape(post.Slug)
		view.Post = post
		desc := strings.TrimSpace(post.Excerpt)
		if desc == "" {
			desc = textutil.Excerpt(post.ContentHTML, 160)
		}
		if desc == "" {
			desc = textutil.TruncateRunes(textutil.PlainText(post.Content), 160)
		}
		if post.Encrypted {
			desc = "这是一篇受密码保护的文章，输入口令后可阅读全文。"
			view.NoIndex = true
			view.Image = s.seoImage(base, sc, "")
		} else {
			view.Image = s.seoImage(base, sc, post.Cover)
		}
		view.Description = seoTruncate(desc, 200)
		if view.Description == "" {
			view.Description = s.seoDescription(sc)
		}
		view.Breadcrumbs = []seoBreadcrumb{
			{Name: "首页", URL: base + "/"},
			{Name: post.Title, URL: view.Canonical},
		}
		return view, nil
	case "page":
		if len(parts) != 2 {
			return notFound(), nil
		}
		page, err := st.GetPage(r.Context(), parts[1], true)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return notFound(), nil
			}
			return view, pageErrorFrom(err)
		}
		view.Section = "page"
		view.Title = strings.TrimSpace(page.Title) + " · " + sc.Title
		view.Canonical = base + "/page/" + url.PathEscape(page.Slug)
		view.Page = page
		desc := textutil.Excerpt(page.ContentHTML, 160)
		if desc == "" {
			desc = textutil.TruncateRunes(textutil.PlainText(page.Content), 160)
		}
		view.Description = seoTruncate(desc, 200)
		if view.Description == "" {
			view.Description = s.seoDescription(sc)
		}
		view.Breadcrumbs = []seoBreadcrumb{
			{Name: "首页", URL: base + "/"},
			{Name: page.Title, URL: view.Canonical},
		}
		return view, nil
	case "category":
		if len(parts) != 2 {
			return notFound(), nil
		}
		category, err := st.GetCategoryBySlug(r.Context(), parts[1])
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return notFound(), nil
			}
			return view, pageErrorFrom(err)
		}
		view.Section = "category"
		view.ListName = category.Name
		view.ListSlug = category.Slug
		view.Title = "分类：" + category.Name + pageSuffix() + " · " + sc.Title
		view.Canonical = withPage(base + "/category/" + url.PathEscape(category.Slug))
		view.Description = seoTruncate(strings.TrimSpace(category.Description), 200)
		if view.Description == "" {
			view.Description = fmt.Sprintf("%s分类下的全部文章。", category.Name)
		}
		view.Breadcrumbs = []seoBreadcrumb{
			{Name: "首页", URL: base + "/"},
			{Name: "分类：" + category.Name, URL: view.Canonical},
		}
		return view, nil
	case "tag":
		if len(parts) != 2 {
			return notFound(), nil
		}
		tags, err := st.ListTags(r.Context(), true)
		if err != nil {
			return view, pageErrorFrom(err)
		}
		var name, slug string
		for _, tag := range tags {
			if tag.Slug == parts[1] {
				name, slug = tag.Name, tag.Slug
				break
			}
		}
		if slug == "" {
			return notFound(), nil
		}
		view.Section = "tag"
		view.ListName = name
		view.ListSlug = slug
		view.Title = "标签：" + name + pageSuffix() + " · " + sc.Title
		view.Canonical = withPage(base + "/tag/" + url.PathEscape(slug))
		view.Description = fmt.Sprintf("带有“%s”标签的全部文章。", name)
		view.Breadcrumbs = []seoBreadcrumb{
			{Name: "首页", URL: base + "/"},
			{Name: "标签：" + name, URL: view.Canonical},
		}
		return view, nil
	case "topic":
		if len(parts) != 2 {
			return notFound(), nil
		}
		topic, err := st.GetTopic(r.Context(), parts[1], true)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return notFound(), nil
			}
			return view, pageErrorFrom(err)
		}
		view.Section = "topic"
		view.ListName = topic.Name
		view.ListSlug = topic.Slug
		view.Title = "专题：" + topic.Name + pageSuffix() + " · " + sc.Title
		view.Canonical = withPage(base + "/topic/" + url.PathEscape(topic.Slug))
		view.Description = seoTruncate(strings.TrimSpace(topic.Description), 200)
		if view.Description == "" {
			view.Description = fmt.Sprintf("专题“%s”下的全部文章。", topic.Name)
		}
		view.Breadcrumbs = []seoBreadcrumb{
			{Name: "首页", URL: base + "/"},
			{Name: "专题：" + topic.Name, URL: view.Canonical},
		}
		return view, nil
	}
	return notFound(), nil
}

func canonicalPath(raw string) string {
	if raw == "" {
		return "/"
	}
	if !strings.HasPrefix(raw, "/") {
		raw = "/" + raw
	}
	if strings.Contains(raw, "//") {
		raw = strings.ReplaceAll(raw, "//", "/")
	}
	return raw
}

func jsonLD(data any) string {
	raw, err := json.Marshal(data)
	if err != nil {
		return ""
	}
	out := string(raw)
	out = strings.ReplaceAll(out, string(rune(0x2028)), `\u2028`)
	out = strings.ReplaceAll(out, string(rune(0x2029)), `\u2029`)
	return out
}

func rfc3339(unix int64) string {
	if unix <= 0 {
		return ""
	}
	return time.Unix(unix, 0).UTC().Format(time.RFC3339)
}

// seoHead renders the complete metadata block that replaces the static fallback
// between the seo markers in frontend/index.html.
func (s *Server) seoHead(view seoView, sc SiteConfig) string {
	var b strings.Builder
	esc := html.EscapeString
	b.WriteString("<title>" + esc(view.Title) + "</title>\n")
	if view.Description != "" {
		b.WriteString(`<meta name="description" content="` + esc(view.Description) + `">` + "\n")
	}
	if view.Canonical != "" && !view.NotFound && view.Status < http.StatusBadRequest {
		b.WriteString(`<link rel="canonical" href="` + esc(view.Canonical) + `">` + "\n")
	}
	faviconBase := strings.TrimRight(view.Base, "/")
	b.WriteString(`<link rel="icon" type="image/png" sizes="192x192" href="` + esc(faviconBase+"/favicon.png") + `">` + "\n")
	b.WriteString(`<link rel="apple-touch-icon" sizes="180x180" href="` + esc(faviconBase+"/apple-touch-icon.png") + `">` + "\n")
	b.WriteString(`<link rel="alternate" type="application/rss+xml" title="` + esc(sc.Title) + `" href="` + esc(view.Base+"/feed.xml") + `">` + "\n")
	robots := "index,follow,max-image-preview:large,max-snippet:-1,max-video-preview:-1"
	if view.NoIndex {
		robots = "noindex,nofollow"
	}
	b.WriteString(`<meta name="robots" content="` + robots + `">` + "\n")
	ogType := view.Type
	if ogType == "" {
		ogType = "website"
	}
	b.WriteString(`<meta property="og:type" content="` + esc(ogType) + `">` + "\n")
	b.WriteString(`<meta property="og:site_name" content="` + esc(sc.Title) + `">` + "\n")
	b.WriteString(`<meta property="og:title" content="` + esc(view.Title) + `">` + "\n")
	if view.Description != "" {
		b.WriteString(`<meta property="og:description" content="` + esc(view.Description) + `">` + "\n")
	}
	if view.Canonical != "" && !view.NotFound && view.Status < http.StatusBadRequest {
		b.WriteString(`<meta property="og:url" content="` + esc(view.Canonical) + `">` + "\n")
	}
	if view.Image != "" {
		b.WriteString(`<meta property="og:image" content="` + esc(view.Image) + `">` + "\n")
	}
	card := "summary"
	if view.Image != "" {
		card = "summary_large_image"
	}
	b.WriteString(`<meta name="twitter:card" content="` + card + `">` + "\n")
	b.WriteString(`<meta name="twitter:title" content="` + esc(view.Title) + `">` + "\n")
	if view.Description != "" {
		b.WriteString(`<meta name="twitter:description" content="` + esc(view.Description) + `">` + "\n")
	}
	if view.Image != "" {
		b.WriteString(`<meta name="twitter:image" content="` + esc(view.Image) + `">` + "\n")
	}
	if token := strings.TrimSpace(sc.SEO.GoogleVerification); token != "" {
		b.WriteString(`<meta name="google-site-verification" content="` + esc(token) + `">` + "\n")
	}
	if token := strings.TrimSpace(sc.SEO.BingVerification); token != "" {
		b.WriteString(`<meta name="msvalidate.01" content="` + esc(token) + `">` + "\n")
	}

	if view.Post != nil || len(view.Breadcrumbs) > 0 {
		items := make([]map[string]any, 0, len(view.Breadcrumbs))
		for i, crumb := range view.Breadcrumbs {
			items = append(items, map[string]any{
				"@type":    "ListItem",
				"position": i + 1,
				"name":     crumb.Name,
				"item":     crumb.URL,
			})
		}
		b.WriteString(`<script type="application/ld+json">` + jsonLD(map[string]any{
			"@context":        "https://schema.org",
			"@type":           "BreadcrumbList",
			"itemListElement": items,
		}) + "</script>\n")
	}
	if view.Post != nil {
		post := view.Post
		published := post.PublishedAt
		if published <= 0 {
			published = post.CreatedAt
		}
		modified := post.UpdatedAt
		if modified <= 0 {
			modified = published
		}
		author := map[string]any{"@type": "Person", "name": sc.Title, "url": view.Base + "/"}
		org := map[string]any{"@type": "Organization", "name": sc.Title, "url": view.Base + "/"}
		if logo := absoluteURL(view.Base, sc.Logo); logo != "" {
			org["logo"] = map[string]any{"@type": "ImageObject", "url": logo}
		}
		postLD := map[string]any{
			"@context":         "https://schema.org",
			"@type":            "BlogPosting",
			"headline":         post.Title,
			"description":      view.Description,
			"author":           author,
			"publisher":        org,
			"datePublished":    rfc3339(published),
			"dateModified":     rfc3339(modified),
			"mainEntityOfPage": map[string]any{"@type": "WebPage", "@id": view.Canonical},
			"url":              view.Canonical,
			"inLanguage":       view.Lang,
		}
		if view.Image != "" {
			postLD["image"] = []string{view.Image}
		}
		b.WriteString(`<script type="application/ld+json">` + jsonLD(postLD) + "</script>\n")
	}
	if view.Page != nil && !view.NotFound {
		pageLD := map[string]any{
			"@context":    "https://schema.org",
			"@type":       "WebPage",
			"name":        view.Page.Title,
			"description": view.Description,
			"url":         view.Canonical,
			"inLanguage":  view.Lang,
			"isPartOf": map[string]any{
				"@type": "WebSite",
				"name":  sc.Title,
				"url":   view.Base + "/",
			},
		}
		b.WriteString(`<script type="application/ld+json">` + jsonLD(pageLD) + "</script>\n")
	}
	switch view.Section {
	case "moments", "nav", "archive", "category", "tag", "topic":
		if !view.NotFound && view.Canonical != "" {
			collection := map[string]any{
				"@context":   "https://schema.org",
				"@type":      "CollectionPage",
				"name":       strings.TrimSuffix(view.Title, " · "+sc.Title),
				"url":        view.Canonical,
				"inLanguage": view.Lang,
			}
			if view.Description != "" {
				collection["description"] = view.Description
			}
			b.WriteString(`<script type="application/ld+json">` + jsonLD(collection) + "</script>\n")
		}
	}
	if view.Post == nil && view.Page == nil && !view.NotFound && view.Canonical != "" && !strings.HasSuffix(view.Canonical, "/search") {
		// Homepage identity plus a search action. Sub-pages already carry their
		// own breadcrumb and should not claim the site entity again.
		base := view.Base
		if canonicalWithoutQuery(view.Canonical) == base+"/" {
			website := map[string]any{
				"@context":   "https://schema.org",
				"@type":      "WebSite",
				"name":       sc.Title,
				"url":        base + "/",
				"inLanguage": view.Lang,
			}
			if view.Description != "" {
				website["description"] = view.Description
			}
			website["potentialAction"] = map[string]any{
				"@type": "SearchAction",
				"target": map[string]any{
					"@type":       "EntryPoint",
					"urlTemplate": base + "/search?q={search_term_string}",
				},
				"query-input": "required name=search_term_string",
			}
			b.WriteString(`<script type="application/ld+json">` + jsonLD(website) + "</script>\n")
			org := map[string]any{
				"@context": "https://schema.org",
				"@type":    "Organization",
				"name":     sc.Title,
				"url":      base + "/",
			}
			if logo := absoluteURL(base, sc.Logo); logo != "" {
				org["logo"] = map[string]any{"@type": "ImageObject", "url": logo}
			}
			b.WriteString(`<script type="application/ld+json">` + jsonLD(org) + "</script>\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func canonicalWithoutQuery(raw string) string {
	if i := strings.IndexByte(raw, '?'); i >= 0 {
		raw = raw[:i]
	}
	if i := strings.IndexByte(raw, '#'); i >= 0 {
		raw = raw[:i]
	}
	return strings.TrimRight(raw, "/") + "/"
}

// injectSEO replaces the static fallback metadata and lang attribute in the
// embedded SPA shell.
func injectSEO(data []byte, lang, head string) []byte {
	markup := string(data)
	start := strings.Index(markup, "<!--seo:start-->")
	end := strings.Index(markup, "<!--seo:end-->")
	if start < 0 || end <= start {
		return data
	}
	markup = markup[:start] + "<!--seo:start-->\n  " + head + "\n  <!--seo:end-->" + markup[end+len("<!--seo:end-->"):]
	if lang = strings.TrimSpace(lang); lang != "" {
		markup = strings.Replace(markup, `<html lang="zh-CN" data-seo-lang>`, `<html lang="`+html.EscapeString(lang)+`">`, 1)
	}
	return []byte(markup)
}

// sitemap entry and index helpers.

const sitemapFileSize = 2000

type sitemapEntry struct {
	Loc      string
	LastMod  int64
	Priority string
}

func (s *Server) sitemapEntries(r *http.Request, sc SiteConfig) ([]sitemapEntry, error) {
	st := s.db()
	if st == nil {
		return nil, fmt.Errorf("数据库尚未初始化")
	}
	base := s.seoBase(r, sc)
	var entries []sitemapEntry

	appendURL := func(loc string, lastmod int64, priority string) {
		if loc == "" {
			return
		}
		entries = append(entries, sitemapEntry{Loc: loc, LastMod: lastmod, Priority: priority})
	}

	// Posts: ListPosts caps a page at 100, so walk until the reported total is
	// covered instead of silently truncating a large blog.
	latest := int64(0)
	postCount := 0
	for page := 1; page <= 1000; page++ {
		posts, meta, err := st.ListPosts(r.Context(), store.ListOptions{Page: page, Limit: 100}, true)
		if err != nil {
			return nil, err
		}
		for _, post := range posts {
			postCount++
			if post.Encrypted {
				continue
			}
			lastmod := post.UpdatedAt
			if lastmod <= 0 {
				lastmod = post.PublishedAt
			}
			if lastmod > latest {
				latest = lastmod
			}
			appendURL(base+"/post/"+url.PathEscape(post.Slug), lastmod, "0.8")
		}
		if len(posts) == 0 || page*100 >= meta.Total {
			break
		}
	}

	pages, err := st.ListPages(r.Context(), true)
	if err != nil {
		return nil, err
	}
	for _, page := range pages {
		lastmod := page.UpdatedAt
		if lastmod > latest {
			latest = lastmod
		}
		appendURL(base+"/page/"+url.PathEscape(page.Slug), lastmod, "0.6")
	}

	moments, err := st.ListMoments(r.Context(), true)
	if err != nil {
		return nil, err
	}
	momentLast := int64(0)
	for _, moment := range moments {
		if moment.UpdatedAt > momentLast {
			momentLast = moment.UpdatedAt
		}
		if moment.CreatedAt > momentLast {
			momentLast = moment.CreatedAt
		}
	}
	if momentLast > latest {
		latest = momentLast
	}
	if len(moments) > 0 {
		appendURL(base+"/moments", momentLast, "0.6")
	}
	navLinks := 0
	if groups, err := s.publicNavGroups(r.Context()); err == nil {
		for _, group := range groups {
			navLinks += len(group.Items)
		}
	}
	if navLinks > 0 {
		appendURL(base+"/nav", latest, "0.4")
	}
	if postCount > 0 {
		appendURL(base+"/archive", latest, "0.5")
	}

	categories, err := st.ListCategories(r.Context(), true)
	if err != nil {
		return nil, err
	}
	for _, category := range categories {
		if category.PostCount <= 0 {
			continue
		}
		perPage := sc.CategoryPerPage
		if perPage < 1 {
			perPage = 10
		}
		pages := (category.PostCount + perPage - 1) / perPage
		for page := 1; page <= pages && page <= 200; page++ {
			loc := base + "/category/" + url.PathEscape(category.Slug)
			if page > 1 {
				loc += "?page=" + strconv.Itoa(page)
			}
			appendURL(loc, category.UpdatedAt, "0.5")
		}
	}

	tags, err := st.ListTags(r.Context(), true)
	if err != nil {
		return nil, err
	}
	for _, tag := range tags {
		if tag.PostCount <= 0 {
			continue
		}
		perPage := sc.TagPerPage
		if perPage < 1 {
			perPage = 10
		}
		pages := (tag.PostCount + perPage - 1) / perPage
		for page := 1; page <= pages && page <= 200; page++ {
			loc := base + "/tag/" + url.PathEscape(tag.Slug)
			if page > 1 {
				loc += "?page=" + strconv.Itoa(page)
			}
			appendURL(loc, tag.CreatedAt, "0.4")
		}
	}

	if latest <= 0 {
		latest = time.Now().Unix()
	}
	topics, err := st.ListTopics(r.Context(), true)
	if err != nil {
		return nil, err
	}
	for _, topic := range topics {
		if topic.PostCount <= 0 {
			continue
		}
		perPage := sc.CategoryPerPage
		if perPage < 1 {
			perPage = 10
		}
		pages := (topic.PostCount + perPage - 1) / perPage
		for page := 1; page <= pages && page <= 200; page++ {
			loc := base + "/topic/" + url.PathEscape(topic.Slug)
			if page > 1 {
				loc += "?page=" + strconv.Itoa(page)
			}
			appendURL(loc, topic.UpdatedAt, "0.5")
		}
	}
	if s.moduleEnabled("links") {
		if links, err := st.PublicLinks(r.Context()); err == nil && len(links) > 0 {
			appendURL(base+"/links", latest, "0.4")
		}
	}
	if postCount > 0 {
		appendURL(base+"/", latest, "1.0")
	}

	// Deduplicate while preserving the first (canonical) occurrence and keep
	// the newest lastmod for that URL.
	seen := make(map[string]int, len(entries))
	out := entries[:0]
	for _, entry := range entries {
		if idx, ok := seen[entry.Loc]; ok {
			if entry.LastMod > out[idx].LastMod {
				out[idx].LastMod = entry.LastMod
			}
			continue
		}
		seen[entry.Loc] = len(out)
		out = append(out, entry)
	}
	return out, nil
}

func writeSitemapURL(b *bytes.Buffer, entry sitemapEntry) {
	b.WriteString("  <url><loc>" + xmlEscape(entry.Loc) + "</loc>")
	if entry.LastMod > 0 {
		b.WriteString("<lastmod>" + time.Unix(entry.LastMod, 0).UTC().Format(time.RFC3339) + "</lastmod>")
	}
	if entry.Priority != "" {
		b.WriteString("<priority>" + entry.Priority + "</priority>")
	}
	b.WriteString("</url>\n")
}

// handleSitemap serves either one urlset or an index when the site has more
// entries than a single sitemap should carry.
func (s *Server) handleSitemap(w http.ResponseWriter, r *http.Request) {
	pageName := r.PathValue("page")
	if pageName == "" && strings.HasPrefix(r.URL.Path, "/sitemap/") {
		pageName = strings.TrimPrefix(r.URL.Path, "/sitemap/")
	}
	pageName = strings.TrimSuffix(strings.TrimSpace(pageName), ".xml")
	sc, err := s.siteSettings()
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if sc.Private || !sc.SEO.AllowIndexing {
		http.NotFound(w, r)
		return
	}
	entries, err := s.sitemapEntries(r, sc)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	chunks := (len(entries) + sitemapFileSize - 1) / sitemapFileSize
	if chunks < 1 {
		chunks = 1
	}
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	if pageName == "" {
		if chunks <= 1 {
			b.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
			for _, entry := range entries {
				writeSitemapURL(&b, entry)
			}
			b.WriteString("</urlset>\n")
		} else {
			base := s.seoBase(r, sc)
			b.WriteString(`<sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
			for i := 1; i <= chunks; i++ {
				b.WriteString("  <sitemap><loc>" + xmlEscape(fmt.Sprintf("%s/sitemap/%d.xml", base, i)) + "</loc></sitemap>\n")
			}
			b.WriteString("</sitemapindex>\n")
		}
	} else {
		n, err := strconv.Atoi(pageName)
		if err != nil || n < 1 || n > chunks {
			http.NotFound(w, r)
			return
		}
		b.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
		start := (n - 1) * sitemapFileSize
		end := start + sitemapFileSize
		if end > len(entries) {
			end = len(entries)
		}
		for _, entry := range entries[start:end] {
			writeSitemapURL(&b, entry)
		}
		b.WriteString("</urlset>\n")
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=600, stale-while-revalidate=86400")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b.Bytes())
}

// blockedCrawlerUserAgents lists Anthropic / Claude crawlers, agents and CLI
// clients that are excluded from public sites.
var blockedCrawlerUserAgents = []string{
	"ClaudeBot",
	"Claude-SearchBot",
	"Claude-User",
	"Claude-Agent",
	"anthropic-ai",
	"Claude-Web",
	"claude-code",
	"claude-cli",
	"claude-desktop",
	"claude-mcp",
	"anthropicbot",
}

func (s *Server) handleRobots(w http.ResponseWriter, r *http.Request) {
	sc, err := s.siteSettings()
	if err != nil {
		writeStoreError(w, err)
		return
	}
	base := s.seoBase(r, sc)
	public := !s.isNonPublicHost(r, sc) && !sc.Private && sc.SEO.AllowIndexing
	var b strings.Builder
	b.WriteString("User-agent: *\n")
	if !public {
		b.WriteString("Disallow: /\n")
	} else {
		b.WriteString("Allow: /\n")
		if s.adminPathNow() == config.DefaultAdminPath {
			b.WriteString("Disallow: /admin/\n")
		}
		// Custom console paths are intentionally not listed here: robots.txt is
		// public, and the console HTML already carries a noindex directive.
		b.WriteString("Disallow: /api/\n")
		b.WriteString("Disallow: /search\n")
	}
	b.WriteString("\n# Block Anthropic / Claude crawlers and agents\n")
	for _, ua := range blockedCrawlerUserAgents {
		b.WriteString("User-agent: " + ua + "\n")
	}
	b.WriteString("Disallow: /\n")
	if public {
		b.WriteString("\nSitemap: " + base + "/sitemap.xml\n")
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=600, stale-while-revalidate=86400")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
}

// handleTDMRep publishes the text and data mining reservation for every path.
func (s *Server) handleTDMRep(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=600, stale-while-revalidate=86400")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("[{\"location\":\"/\",\"tdm-reservation\":1}]\n"))
}

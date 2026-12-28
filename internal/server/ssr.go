package server

import (
	"fmt"
	"html"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/usxs/mote/internal/store"
	"github.com/usxs/mote/internal/textutil"
	"github.com/usxs/mote/internal/theme"
	"github.com/usxs/mote/internal/version"
)

// injectMain replaces the boot screen inside the SPA shell with crawler-visible
// markup. The client app still replaces this content after boot; the server
// copy exists so non-JS crawlers and slow clients see the page immediately.
func injectMain(data []byte, body string) []byte {
	markup := string(data)
	marker := strings.Index(markup, `id="main"`)
	if marker < 0 {
		return data
	}
	openStart := strings.LastIndex(markup[:marker], "<main")
	if openStart < 0 {
		return data
	}
	openEnd := strings.Index(markup[marker:], ">")
	if openEnd < 0 {
		return data
	}
	openEnd += marker + 1
	closeStart := strings.Index(markup[openEnd:], "</main>")
	if closeStart < 0 {
		return data
	}
	closeStart += openEnd
	return []byte(markup[:openEnd] + "\n" + body + "\n" + markup[closeStart:])
}

// injectAnalytics inserts the operator-supplied analytics snippet before the
// closing body tag of the public document.
func injectAnalytics(data []byte, snippet string) []byte {
	snippet = strings.TrimSpace(snippet)
	if snippet == "" {
		return data
	}
	markup := string(data)
	idx := strings.LastIndex(markup, "</body>")
	if idx < 0 {
		return data
	}
	return []byte(markup[:idx] + snippet + "\n" + markup[idx:])
}

// injectBranding fills the shell's brand placeholders so the header and footer
// remain readable when JavaScript is disabled or /api/v1/site is unavailable.
func injectBranding(data []byte, sc SiteConfig) []byte {
	title := strings.TrimSpace(sc.Title)
	if title == "" {
		title = "Mote"
	}
	logo := strings.TrimSpace(sc.Logo)
	logoAttr := " hidden"
	markAttr := ""
	newsletterAttr := " hidden"
	if sc.NewsletterFormEnabled {
		newsletterAttr = ""
	}
	logoURL := ""
	if logo != "" {
		logoAttr = ""
		markAttr = " hidden"
		logoURL = ssrAssetHref(logo)
	}
	replacer := strings.NewReplacer(
		"{{MOTE_SITE_TITLE}}", html.EscapeString(title),
		"{{MOTE_SITE_MARK}}", html.EscapeString(textutil.Initial(title)),
		"{{MOTE_SITE_DESCRIPTION}}", html.EscapeString(strings.TrimSpace(sc.Description)),
		"{{MOTE_BRAND_LOGO_ATTR}}", logoAttr,
		"{{MOTE_BRAND_LOGO_URL}}", html.EscapeString(logoURL),
		"{{MOTE_BRAND_MARK_ATTR}}", markAttr,
		"{{MOTE_NEWSLETTER_FORM_ATTR}}", newsletterAttr,
		"{{MOTE_ASSET_VERSION}}", html.EscapeString(version.Version),
	)
	return []byte(replacer.Replace(string(data)))
}

func (s *Server) renderMain(r *http.Request, view seoView, sc SiteConfig) (string, error) {
	if view.NotFound || view.Status >= http.StatusBadRequest {
		status := view.Status
		if status < http.StatusBadRequest {
			status = http.StatusNotFound
		}
		return "", errPageStatus(status)
	}
	switch view.Section {
	case "post":
		return s.renderPost(r, view, sc)
	case "page":
		return s.renderPage(view, sc)
	case "moments":
		return s.renderMoments(r, sc)
	case "nav":
		return s.renderNav(r, sc)
	case "archive":
		return s.renderArchive(r, sc, view)
	case "search":
		return s.renderSearch(r, sc, view)
	case "links":
		return s.renderLinks(r, sc)
	case "links-apply":
		return s.renderLinksApply(r, sc)
	case "detection":
		return ssrContainer(`<section class="state-page" data-page="detection"><p class="eyebrow">检测</p><h1 class="page-title">检测</h1><p class="page-lead">服务器运行状况与站点 HTTP 200 可用性一览，数据每 30 秒刷新。</p></section>`), nil
	case "category", "tag":
		return s.renderPostListPage(r, view, sc)
	default:
		return s.renderHome(r, sc)
	}
}

// showHomeHero reports whether the active theme declares a home hero and the
// current request is a clean first page of the site. The optional boolean
// setting referenced by the theme controls whether the hero is enabled.
func (s *Server) showHomeHero(r *http.Request, t theme.Theme) bool {
	if t.Hero == nil || strings.TrimSpace(t.Hero.Template) == "" {
		return false
	}
	if r.URL.Path != "/" || r.URL.RawQuery != "" || ssrPageNumber(r) != 1 {
		return false
	}
	enabled, ok := s.themeBooleanSetting(t, t.Hero.Setting)
	return ok && enabled
}

// homeHeroHTML renders the active theme's hero template with backend-provided
// site branding. Themes own the markup; the backend only fills safe values.
func (s *Server) homeHeroHTML(r *http.Request, sc SiteConfig, t theme.Theme) string {
	if !s.showHomeHero(r, t) {
		return ""
	}
	tpl, err := t.ReadFile(t.Hero.Template)
	if err != nil {
		return ""
	}
	return renderThemeHero(tpl, sc)
}

func renderThemeHero(tpl []byte, sc SiteConfig) string {
	title := strings.TrimSpace(sc.Title)
	if title == "" {
		title = "Mote"
	}
	description := strings.TrimSpace(sc.Description)
	logo := ssrAssetHref(sc.Logo)
	logoClass := ""
	logoContent := ssrEscape(textutil.Initial(title))
	if logo != "" {
		logoClass = " home-hero-logo--image"
		logoContent = `<img src="` + ssrEscape(logo) + `" alt="` + ssrEscape(title) + `" decoding="async">`
	}
	descAttr := " hidden"
	if description != "" {
		descAttr = ""
	}
	replacer := strings.NewReplacer(
		"{{MOTE_SITE_TITLE}}", ssrEscape(title),
		"{{MOTE_SITE_DESCRIPTION}}", ssrEscape(description),
		"{{MOTE_SITE_DESCRIPTION_ATTR}}", descAttr,
		"{{MOTE_SITE_MARK}}", ssrEscape(textutil.Initial(title)),
		"{{MOTE_SITE_LOGO_URL}}", ssrEscape(logo),
		"{{MOTE_HERO_LOGO_CLASS}}", logoClass,
		"{{MOTE_HERO_LOGO_CONTENT}}", logoContent,
	)
	return replacer.Replace(string(tpl))
}

func (s *Server) renderHome(r *http.Request, sc SiteConfig) (string, error) {
	body := ssrPageHead("最新文章", sc.Title, sc.Description, "")
	selectedTags := parseTagQuery(r.URL.Query().Get("tags"))
	posts, meta, err := s.listPosts(r, store.ListOptions{
		Page:  ssrPageNumber(r),
		Limit: sc.PostsPerPage,
		Tags:  selectedTags,
	})
	if err != nil {
		return "", pageErrorFrom(err)
	}
	if len(posts) == 0 && ssrPageNumber(r) > 1 {
		return "", errPageNotFound()
	}
	if meta.Total > 0 {
		body += fmt.Sprintf(`<p class="page-count">共 %d 篇文章</p>`, meta.Total)
	}
	if len(posts) == 0 && len(selectedTags) > 0 {
		body += ssrFilteredEmpty("/", "没有同时包含所选标签的文章。")
	} else {
		body += s.renderPostList(posts, sc)
	}
	body += ssrPagination(meta, r.URL.Path, selectedTags)
	st := s.db()
	var categories []store.Category
	var tags []store.Tag
	if st != nil {
		categories, _ = st.ListCategories(r.Context(), true)
		tags, _ = st.ListTags(r.Context(), true)
	}
	layout := `<div class="home-layout"><section class="post-column" aria-label="文章列表">` + body + `</section>` + s.renderSidebar(categories, tags, "home", "", sc, selectedTags, "/") + `</div>`
	if t, ok := s.activeTheme(); ok {
		if hero := s.homeHeroHTML(r, sc, t); hero != "" {
			return hero + `<div class="container" id="home-posts">` + layout + `</div>`, nil
		}
	}
	return ssrContainer(layout), nil
}

func (s *Server) renderPostListPage(r *http.Request, view seoView, sc SiteConfig) (string, error) {
	opt := store.ListOptions{Page: ssrPageNumber(r), Limit: sc.CategoryPerPage}
	eyebrow := "分类"
	title := view.ListName
	queryTags := parseTagQuery(r.URL.Query().Get("tags"))
	selectedTags := queryTags
	tagBasePath := r.URL.Path
	clearHref := r.URL.Path
	if view.Section == "tag" {
		opt.Limit = sc.TagPerPage
		opt.Tag = view.ListSlug
		eyebrow = "标签"
		queryTags = removeTagSlug(queryTags, view.ListSlug)
		selectedTags = append([]string{view.ListSlug}, queryTags...)
		tagBasePath = "/"
		clearHref = "/tag/" + url.PathEscape(view.ListSlug)
	} else {
		opt.Category = view.ListSlug
	}
	opt.Tags = queryTags
	body := ssrPageHead(eyebrow, title, view.Description, "")
	posts, meta, err := s.listPosts(r, opt)
	if err != nil {
		return "", pageErrorFrom(err)
	}
	if len(posts) == 0 && len(queryTags) == 0 {
		return "", errPageNotFound()
	}
	if meta.Total > 0 {
		body += fmt.Sprintf(`<p class="page-count">共 %d 篇文章</p>`, meta.Total)
	}
	if len(posts) == 0 {
		body += ssrFilteredEmpty(clearHref, "没有同时包含所选标签的文章。")
	} else {
		body += s.renderPostList(posts, sc)
	}
	body += ssrPagination(meta, r.URL.Path, queryTags)
	st := s.db()
	var categories []store.Category
	var tags []store.Tag
	if st != nil {
		categories, _ = st.ListCategories(r.Context(), true)
		tags, _ = st.ListTags(r.Context(), true)
	}
	activeMode := view.Section
	return ssrContainer(`<div class="home-layout"><section class="post-column" aria-label="文章列表">` + body + `</section>` + s.renderSidebar(categories, tags, activeMode, view.ListSlug, sc, selectedTags, tagBasePath) + `</div>`), nil
}

func ssrFilteredEmpty(clearHref, message string) string {
	return `<div class="empty-state"><p>` + ssrEscape(message) + `</p><p><a class="button" href="` + ssrEscape(clearHref) + `">清除标签筛选</a></p></div>`
}

const maxTagFilterSlugs = 20

// parseTagQuery decodes the comma-separated, AND-combined tags filter used by
// public list pages and the public posts API.
func parseTagQuery(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		slug := strings.TrimSpace(part)
		if slug == "" || len([]rune(slug)) > 80 || seen[slug] {
			continue
		}
		seen[slug] = true
		out = append(out, slug)
		if len(out) >= maxTagFilterSlugs {
			break
		}
	}
	return out
}

func removeTagSlug(list []string, slug string) []string {
	out := make([]string, 0, len(list))
	for _, item := range list {
		if item != slug {
			out = append(out, item)
		}
	}
	return out
}

func tagSlugSelected(list []string, slug string) bool {
	for _, item := range list {
		if item == slug {
			return true
		}
	}
	return false
}

func tagQueryString(tags []string) string {
	parts := make([]string, 0, len(tags))
	for _, tag := range tags {
		parts = append(parts, url.QueryEscape(tag))
	}
	return strings.Join(parts, ",")
}

func tagToggleHref(basePath string, selected []string, slug string) string {
	if basePath == "" {
		basePath = "/"
	}
	next := make([]string, 0, len(selected)+1)
	found := false
	for _, item := range selected {
		if item == slug {
			found = true
			continue
		}
		next = append(next, item)
	}
	if !found {
		next = append(next, slug)
	}
	sort.Strings(next)
	if len(next) == 0 {
		return basePath
	}
	return basePath + "?tags=" + tagQueryString(next)
}

func (s *Server) renderPost(r *http.Request, view seoView, sc SiteConfig) (string, error) {
	post := view.Post
	if post == nil {
		return "", errPageNotFound()
	}
	var b strings.Builder
	commentsAttr := ""
	if post.AllowComments {
		commentsAttr = ` data-comments="1"`
	}
	b.WriteString(`<article class="article-shell" data-post-slug="` + ssrEscape(url.PathEscape(post.Slug)) + `"` + commentsAttr + `>`)
	b.WriteString(`<nav class="article-kicker" aria-label="面包屑"><a href="/">首页</a><span aria-hidden="true"> / </span>`)
	if post.Category != nil {
		b.WriteString(`<a href="/category/` + ssrEscape(url.PathEscape(post.Category.Slug)) + `">` + ssrEscape(post.Category.Name) + `</a><span aria-hidden="true"> / </span>`)
	}
	b.WriteString(`<span aria-current="page">` + ssrEscape(post.Title) + `</span></nav>`)
	b.WriteString(`<header class="article-header">`)
	b.WriteString(`<h1 class="article-title">` + ssrEscape(post.Title) + `</h1>`)
	b.WriteString(`<div class="article-meta">`)
	if date, iso := ssrDate(post.PublishedAt, sc.Timezone); date != "" {
		b.WriteString(`<time class="meta-item" datetime="` + ssrEscape(iso) + `">` + ssrEscape(date) + `</time>`)
	}
	if post.ReadingMinutes > 0 {
		b.WriteString(fmt.Sprintf(`<span class="meta-item">%d 分钟阅读</span>`, post.ReadingMinutes))
	}
	b.WriteString(`</div>`)
	if len(post.Tags) > 0 {
		b.WriteString(`<div class="article-tags">`)
		for _, tag := range post.Tags {
			b.WriteString(`<a class="tag" href="/tag/` + ssrEscape(url.PathEscape(tag.Slug)) + `">` + ssrEscape(tag.Name) + `</a>`)
		}
		b.WriteString(`</div>`)
	}
	b.WriteString(`</header>`)
	if post.Encrypted || post.Locked {
		hint := "请输入口令后在页面中阅读全文。"
		if post.EncHint != "" {
			hint = "提示：" + post.EncHint
		}
		b.WriteString(`<section class="post-lock" data-post-lock><p class="post-lock-kicker">受保护的文章</p><h2 class="post-lock-title">输入访问口令</h2><p class="post-lock-hint">` + ssrEscape(hint) + `</p>`)
		b.WriteString(`<form class="post-lock-form" data-post-lock-form><input class="post-lock-input" type="password" name="password" autocomplete="current-password" placeholder="访问口令" aria-label="访问口令" data-post-lock-input required><button class="button post-lock-primary" type="submit" data-post-lock-submit>解锁阅读</button></form>`)
		b.WriteString(`<p class="post-lock-error" data-post-lock-error role="alert" hidden></p></section>`)
		b.WriteString(`<div class="prose rich-content" data-post-content hidden></div>`)
	} else {
		b.WriteString(`<div class="prose rich-content">` + post.ContentHTML + `</div>`)
	}
	b.WriteString(`</article>`)
	return ssrContainer(b.String()), nil
}

func (s *Server) renderPage(view seoView, sc SiteConfig) (string, error) {
	page := view.Page
	if page == nil {
		return "", errPageNotFound()
	}
	var b strings.Builder
	b.WriteString(`<article class="article-shell">`)
	b.WriteString(`<nav class="article-kicker" aria-label="面包屑"><a href="/">首页</a><span aria-hidden="true"> / </span><span aria-current="page">` + ssrEscape(page.Title) + `</span></nav>`)
	b.WriteString(`<header class="article-header"><h1 class="article-title">` + ssrEscape(page.Title) + `</h1>`)
	if date, iso := ssrDate(page.UpdatedAt, sc.Timezone); date != "" {
		b.WriteString(`<div class="article-meta"><time class="meta-item" datetime="` + ssrEscape(iso) + `">更新于 ` + ssrEscape(date) + `</time></div>`)
	}
	b.WriteString(`</header>`)
	b.WriteString(`<div class="prose rich-content">` + page.ContentHTML + `</div>`)
	b.WriteString(`</article>`)
	return ssrContainer(b.String()), nil
}

func (s *Server) renderMoments(r *http.Request, sc SiteConfig) (string, error) {
	st := s.db()
	if st == nil {
		return "", errPageUnavailable(fmt.Errorf("数据库尚未初始化"))
	}
	moments, err := st.ListMoments(r.Context(), true)
	if err != nil {
		return "", pageErrorFrom(err)
	}
	if len(moments) == 0 {
		return "", errPageNotFound()
	}
	body := ssrPageHead("瞬间", "瞬间", "记录日常生活的短篇瞬间、图片与片段。", fmt.Sprintf("共 %d 条", len(moments)))
	body += `<ol class="moment-list">`
	var lastDay string
	for _, moment := range moments {
		date, iso := ssrDate(moment.CreatedAt, sc.Timezone)
		day := date
		if day == "" {
			day = "未标注日期"
		}
		if day != lastDay {
			if lastDay != "" {
				body += `</ol></li>`
			}
			year := ""
			if date != "" {
				year = ssrYear(date)
			}
			body += `<li class="moment-day"><div class="moment-day-head"><div class="moment-day-meta"><time class="moment-day-date"` + ssrDateTimeAttr(iso) + `>` + ssrEscape(day) + `</time><span class="moment-day-year">` + ssrEscape(year) + `</span></div></div><ol class="moment-day-items">`
			lastDay = day
		}
		clock, timeISO := ssrClock(moment.CreatedAt, sc.Timezone)
		body += `<li class="moment-item"><div class="moment-rail"><time class="moment-time"` + ssrDateTimeAttr(timeISO) + `>` + ssrEscape(clock) + `</time></div><article class="moment-card" data-moment-id="` + strconv.FormatInt(moment.ID, 10) + `">`
		if strings.TrimSpace(moment.ContentHTML) != "" {
			body += `<div class="moment-body prose">` + moment.ContentHTML + `</div>`
		}
		if len(moment.Images) > 0 {
			body += `<div class="moment-images">`
			for _, image := range moment.Images {
				body += `<a class="moment-image-link" href="` + ssrEscape(ssrAssetHref(image)) + `"><img src="` + ssrEscape(ssrAssetHref(image)) + `" alt="" loading="lazy"></a>`
			}
			body += `</div>`
		}
		body += `</article></li>`
	}
	if lastDay != "" {
		body += `</ol></li>`
	}
	body += `</ol>`
	return ssrContainer(body), nil
}

func (s *Server) renderNav(r *http.Request, sc SiteConfig) (string, error) {
	if s.db() == nil {
		return "", errPageUnavailable(fmt.Errorf("数据库尚未初始化"))
	}
	groups, err := s.publicNavGroups(r.Context())
	if err != nil {
		return "", pageErrorFrom(err)
	}
	totalLinks := 0
	for _, group := range groups {
		totalLinks += len(group.Items)
	}
	if totalLinks == 0 {
		return "", errPageNotFound()
	}
	count := fmt.Sprintf("共 %d 个分组 · %d 个链接", len(groups), totalLinks)
	body := `<div class="nav-page" data-nav-page>` + ssrPageHead("收藏", "导航", "常用网站、服务与工具，按分组整理。", count)

	body += `<div class="nav-toolbar"><div class="search-field">` +
		ssrIcon("search", "search-icon", 17) +
		`<label class="visually-hidden" for="nav-filter">搜索导航链接</label>` +
		`<input class="search-input" id="nav-filter" type="search" placeholder="搜索链接名称或描述…" autocomplete="off" enterkeyhint="search">` +
		`<button class="search-clear" type="button" data-nav-clear aria-label="清空搜索" hidden>` + ssrIcon("close", "", 14) + `</button>` +
		`</div><p class="nav-status" data-nav-status role="status" aria-live="polite"></p></div>`

	body += `<div class="nav-groups">`
	for _, group := range groups {
		key := "mote.nav." + group.Slug
		if strings.TrimSpace(group.Slug) == "" {
			key = fmt.Sprintf("mote.nav.group-%d", group.ID)
		}
		open := ""
		if !group.Collapsed {
			open = " open"
		}
		body += `<details class="nav-group" data-nav-group data-nav-key="` + ssrEscape(key) + `"` + open + `>`
		body += `<summary class="nav-group-summary"><span class="nav-group-heading"><h2 class="nav-group-title">` + ssrEscape(group.Name) + `</h2>`
		if group.Description != "" {
			body += `<span class="nav-group-desc">` + ssrEscape(group.Description) + `</span>`
		}
		body += `</span><span class="nav-group-count" data-nav-count>` + strconv.Itoa(len(group.Items)) + ` 个链接</span>` + ssrIcon("chevron", "nav-chevron", 16) + `</summary>`

		if len(group.Items) == 0 {
			body += `<p class="nav-empty">这个分组还没有链接。</p>`
		} else {
			body += `<ul class="nav-items">`
			for _, item := range group.Items {
				body += ssrNavItem(item)
			}
			body += `</ul>`
		}
		body += `</details>`
	}
	body += `</div><div class="nav-no-results" data-nav-no-results hidden>没有找到匹配的链接。</div></div>`
	return ssrContainer(body), nil
}

func ssrNavItem(item navItemView) string {
	name := strings.TrimSpace(item.Name)
	if name == "" {
		name = strings.TrimSpace(item.URL)
	}
	if name == "" {
		name = "未命名链接"
	}
	href := strings.TrimSpace(item.URL)
	hasLink := absoluteHTTPURL(href) || strings.HasPrefix(href, "/")
	search := strings.ToLower(name + " " + item.Description)
	var b strings.Builder
	b.WriteString(`<li class="nav-item" data-nav-item data-nav-search="` + ssrEscape(search) + `">`)
	if hasLink {
		b.WriteString(`<a class="nav-item-link" href="` + ssrEscape(href) + `"` + ssrExternalAttrs(href) + `>`)
	} else {
		b.WriteString(`<div class="nav-item-link">`)
	}
	b.WriteString(ssrNavIcon(item, name))
	b.WriteString(`<span class="nav-item-body"><span class="nav-item-name">` + ssrEscape(name))
	if hasLink && strings.HasPrefix(href, "http") {
		b.WriteString(ssrIcon("external", "external-mark", 13))
	}
	b.WriteString(`</span>`)
	if item.Description != "" {
		b.WriteString(`<span class="nav-item-desc">` + ssrEscape(item.Description) + `</span>`)
	}
	if host := ssrHost(href); host != "" {
		b.WriteString(`<span class="nav-item-host">` + ssrEscape(host) + `</span>`)
	}
	b.WriteString(`</span>`)
	if hasLink {
		b.WriteString(`</a>`)
	} else {
		b.WriteString(`</div>`)
	}
	b.WriteString(`</li>`)
	return b.String()
}

func ssrNavIcon(item navItemView, name string) string {
	initial := strings.TrimSpace(item.Initial)
	if initial == "" {
		initial = textutil.Initial(name)
	}
	tone := ssrToneFor(name)
	source := ""
	if item.IconKind == "favicon" {
		source = ssrAssetHref(item.Favicon)
	} else if item.IconKind == "custom" && ssrLooksLikeImagePath(item.Icon) {
		source = ssrAssetHref(item.Icon)
	}
	if source != "" {
		return `<span class="nav-icon nav-icon--has-image" data-nav-icon data-nav-initial="` + ssrEscape(initial) + `" data-nav-tone="` + strconv.Itoa(tone) + `" aria-hidden="true"><img src="` + ssrEscape(source) + `" alt="" loading="lazy" referrerpolicy="no-referrer"></span>`
	}
	if item.IconKind == "custom" && strings.TrimSpace(item.Icon) != "" {
		return `<span class="nav-icon" aria-hidden="true"><span class="nav-icon-text">` + ssrEscape(item.Icon) + `</span></span>`
	}
	return `<span class="nav-icon" aria-hidden="true"><span class="nav-icon-badge tone-` + strconv.Itoa(tone) + `">` + ssrEscape(initial) + `</span></span>`
}

func (s *Server) renderLinks(r *http.Request, sc SiteConfig) (string, error) {
	st := s.db()
	if st == nil {
		return "", errPageUnavailable(fmt.Errorf("数据库尚未初始化"))
	}
	links, err := st.PublicLinks(r.Context())
	if err != nil {
		return "", pageErrorFrom(err)
	}
	count := "期待第一位朋友"
	if len(links) > 0 {
		count = "共 " + strconv.Itoa(len(links)) + " 位朋友"
	}
	body := `<div class="links-page"><div class="page-head page-head--list"><div><p class="eyebrow">朋友</p><h1 class="page-title">友链</h1><p class="page-lead">一些长期关注、彼此欣赏的站点。</p><p class="page-count">` + count + `</p></div><a class="button" href="/links/apply">申请友链</a></div>`
	if len(links) == 0 {
		body += `<div class="friend-empty">还没有公开的友链，欢迎成为第一位朋友。</div>`
	} else {
		body += `<div class="friend-grid">`
		for _, link := range links {
			body += ssrFriendCard(link)
		}
		body += `</div>`
	}
	body += `</div>`
	return ssrContainer(body), nil
}

func ssrFriendCard(link store.PublicLink) string {
	initial := textutil.Initial(link.Name)
	tone := ssrToneFor(link.Name)
	var b strings.Builder
	b.WriteString(`<a class="friend-card" href="` + ssrEscape(link.URL) + `"` + ssrExternalAttrs(link.URL) + `>`)
	b.WriteString(`<span class="friend-avatar tone-` + strconv.Itoa(tone) + `">` + `<span class="friend-avatar-fallback">` + ssrEscape(initial) + `</span>`)
	if strings.TrimSpace(link.Icon) != "" {
		b.WriteString(`<img src="` + ssrEscape(ssrAssetHref(link.Icon)) + `" alt="" loading="lazy" referrerpolicy="no-referrer">`)
	}
	b.WriteString(`</span><span class="friend-info"><strong class="friend-name">` + ssrEscape(link.Name) + `</strong>`)
	if link.Description != "" {
		b.WriteString(`<span class="friend-desc">` + ssrEscape(link.Description) + `</span>`)
	}
	if host := ssrHost(link.URL); host != "" {
		b.WriteString(`<span class="friend-host">` + ssrEscape(host) + `</span>`)
	}
	b.WriteString(`</span></a>`)
	return b.String()
}

func (s *Server) renderLinksApply(r *http.Request, sc SiteConfig) (string, error) {
	body := `<div class="links-page" data-friend-apply><div class="page-head page-head--list"><div><p class="eyebrow">朋友</p><h1 class="page-title">申请友链</h1><p class="page-lead">欢迎交换友链。提交后会进入人工审核，通过后自动展示。</p></div><a class="button button-secondary" href="/links">返回友链</a></div>`
	body += `<div class="friend-form-wrap">` + s.renderFriendForm(sc) + `</div></div>`
	return ssrContainer(body), nil
}

func (s *Server) renderFriendForm(sc SiteConfig) string {
	captcha := ""
	captchaKind := ""
	if sc.CommentsCaptcha {
		captchaKind = sc.activeCaptchaType()
		captcha = ` data-captcha-enabled="1" data-captcha-type="` + captchaKind + `"`
		if captchaKind == "turnstile" {
			captcha += ` data-captcha-sitekey="` + ssrEscape(sc.TurnstileSiteKey) + `"`
		}
	}
	var b strings.Builder
	b.WriteString(`<form class="friend-form" data-friend-form novalidate` + captcha + `>`)
	b.WriteString(`<div class="friend-honeypot"><input type="text" name="website" tabindex="-1" autocomplete="off" aria-hidden="true"></div>`)
	b.WriteString(`<div class="form-field"><label class="form-label" for="link-name">网站名称<span class="optional">（必填）</span></label><input class="form-input" id="link-name" name="name" type="text" maxlength="80" autocomplete="organization" placeholder="例如：您的网站名"><p class="form-error" data-error-for="name" aria-live="polite"></p></div>`)
	b.WriteString(`<div class="form-field"><label class="form-label" for="link-url">网站 URL<span class="optional">（必填）</span></label><input class="form-input" id="link-url" name="url" type="url" maxlength="500" inputmode="url" autocomplete="url" placeholder="https://example.com"><p class="form-error" data-error-for="url" aria-live="polite"></p></div>`)
	b.WriteString(`<div class="form-field"><label class="form-label" for="link-icon">网站 Icon URL<span class="optional">（选填）</span></label><input class="form-input" id="link-icon" name="icon" type="url" maxlength="500" inputmode="url" placeholder="https://example.com/avatar.png"><p class="form-hint">留空或图片加载失败时，将显示网站名称首字。</p><p class="form-error" data-error-for="icon" aria-live="polite"></p></div>`)
	b.WriteString(`<div class="form-field"><label class="form-label" for="link-email">站长邮箱<span class="optional">（选填）</span></label><input class="form-input" id="link-email" name="email" type="email" maxlength="160" autocomplete="email" placeholder="you@example.com"><p class="form-hint">仅用于联系，不会在前台展示。</p><p class="form-error" data-error-for="email" aria-live="polite"></p></div>`)
	if sc.CommentsCaptcha {
		if captchaKind == "turnstile" {
			b.WriteString(`<div class="form-field captcha-field"><span class="form-label">验证<span class="optional">（必填）</span></span><div class="captcha-turnstile" data-captcha-turnstile></div><p class="form-error" data-error-for="captcha" aria-live="polite"></p></div>`)
		} else {
			b.WriteString(`<div class="form-field captcha-field"><label class="form-label" for="link-captcha">验证<span class="optional">（必填）</span></label><div class="captcha-row"><span class="captcha-question" data-captcha-question>正在加载验证…</span><input class="form-input captcha-input" id="link-captcha" data-captcha-input type="text" autocomplete="off" maxlength="12" placeholder="答案" aria-label="验证码答案"><button class="captcha-refresh" type="button" data-captcha-refresh>刷新</button></div><p class="form-error" data-error-for="captcha" aria-live="polite"></p></div>`)
		}
	}
	b.WriteString(`<div class="form-footer"><button class="button" type="submit" data-friend-submit>提交申请</button><p class="form-status" data-friend-status role="status" aria-live="polite"></p></div></form>`)
	return b.String()
}

type ssrArchiveYear struct {
	Year   int
	Total  int
	Max    int
	Months []store.ArchiveBucket
}

func (s *Server) renderArchive(r *http.Request, sc SiteConfig, view seoView) (string, error) {
	st := s.db()
	if st == nil {
		return "", errPageUnavailable(fmt.Errorf("数据库尚未初始化"))
	}
	buckets, err := st.Archive(r.Context())
	if err != nil {
		return "", pageErrorFrom(err)
	}
	// The archive is a single overview page; paginated URLs are not valid.
	if ssrPageNumber(r) > 1 {
		return "", errPageNotFound()
	}
	years := make([]ssrArchiveYear, 0)
	totalPosts := 0
	for _, bucket := range buckets {
		if bucket.Count <= 0 {
			continue
		}
		totalPosts += bucket.Count
		if len(years) == 0 || years[len(years)-1].Year != bucket.Year {
			years = append(years, ssrArchiveYear{Year: bucket.Year})
		}
		year := &years[len(years)-1]
		year.Total += bucket.Count
		year.Months = append(year.Months, bucket)
		if bucket.Count > year.Max {
			year.Max = bucket.Count
		}
	}
	if totalPosts == 0 {
		return "", errPageNotFound()
	}
	count := fmt.Sprintf("共 %d 篇文章 · %d 个年份", totalPosts, len(years))
	var b strings.Builder
	b.WriteString(`<div class="archive-page">`)
	b.WriteString(ssrPageHead("时间", "归档", "按发布时间浏览走过的日子。", count))
	b.WriteString(`<p class="archive-note">点击年份展开月份，条目对应该月发布的文章数量。</p>`)
	b.WriteString(`<div class="archive-list">`)
	for i, year := range years {
		open := ""
		if i == 0 {
			open = " open"
		}
		b.WriteString(`<details class="archive-year"` + open + `><summary class="archive-year-summary"><span class="archive-year-title">` + strconv.Itoa(year.Year) + ` 年</span><span class="archive-year-count">` + strconv.Itoa(year.Total) + ` 篇</span>` + ssrIcon("chevron", "archive-chevron", 16) + `</summary><ul class="archive-months">`)
		for _, month := range year.Months {
			max := year.Max
			if max < 1 {
				max = 1
			}
			percent := (month.Count*100 + max/2) / max
			if percent < 5 {
				percent = 5
			}
			title := fmt.Sprintf("%d 年 %d 月 · %d 篇文章", year.Year, month.Month, month.Count)
			b.WriteString(`<li class="archive-month" title="` + ssrEscape(title) + `"><span class="archive-month-name">` + strconv.Itoa(month.Month) + ` 月</span><div class="archive-bar" aria-hidden="true"><span class="archive-bar-fill" style="width:` + strconv.Itoa(percent) + `%"></span></div><span class="archive-month-count">` + strconv.Itoa(month.Count) + ` 篇</span></li>`)
		}
		b.WriteString(`</ul></details>`)
	}
	b.WriteString(`</div>`)
	b.WriteString(`</div>`)
	return ssrContainer(b.String()), nil
}

func ssrIcon(name, class string, size int) string {
	paths := map[string][]string{
		"search":   {"M11 19a8 8 0 1 0 0-16 8 8 0 0 0 0 16Z", "m21 21-4.35-4.35"},
		"chevron":  {"m6 9 6 6 6-6"},
		"external": {"M14 4h6v6", "M20 4 10 14", "M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5"},
		"close":    {"m6 6 12 12M18 6 6 18"},
	}
	classAttr := ""
	if class != "" {
		classAttr = ` class="` + html.EscapeString(class) + `"`
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 24 24" width="%d" height="%d" aria-hidden="true" focusable="false" fill="none"%s>`, size, size, classAttr)
	for _, d := range paths[name] {
		b.WriteString(`<path d="` + d + `" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"></path>`)
	}
	b.WriteString(`</svg>`)
	return b.String()
}

func ssrLooksLikeImagePath(raw string) bool {
	value := strings.TrimSpace(raw)
	if value == "" {
		return false
	}
	lower := strings.ToLower(value)
	if strings.HasPrefix(value, "/") || strings.HasPrefix(value, "./") || strings.HasPrefix(value, "../") || strings.HasPrefix(value, "//") || strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return true
	}
	for _, ext := range []string{".svg", ".png", ".jpg", ".jpeg", ".gif", ".webp", ".ico", ".avif"} {
		if strings.Contains(lower, ext) {
			return true
		}
	}
	return false
}

func ssrHost(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Hostname() == "" {
		return ""
	}
	return strings.TrimPrefix(parsed.Hostname(), "www.")
}

func ssrToneFor(value string) int {
	var hash int32
	for _, unit := range utf16.Encode([]rune(value)) {
		hash = hash*31 + int32(unit)
	}
	abs := int64(hash)
	if abs < 0 {
		abs = -abs
	}
	return int(abs % 6)
}

func (s *Server) renderSearch(r *http.Request, sc SiteConfig, view seoView) (string, error) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	body := ssrPageHead("搜索", "搜索", view.Description, "")
	body += `<form class="search-form-large" action="/search" method="get"><div class="search-field">` +
		ssrIcon("search", "search-icon", 17) +
		`<input class="search-input" type="search" name="q" value="` + ssrEscape(query) + `" placeholder="搜索文章、页面与导航" aria-label="搜索文章、页面与导航" autocomplete="off">` +
		`<button class="search-clear" type="button" data-search-clear aria-label="清空搜索" hidden>` + ssrIcon("close", "", 14) + `</button>` +
		`</div><button class="button" type="submit">搜索</button></form>`
	if query == "" {
		body += `<p class="search-hint">输入关键词开始搜索。</p>`
		return ssrContainer(body), nil
	}
	st := s.db()
	if st == nil {
		return "", errPageUnavailable(fmt.Errorf("数据库尚未初始化"))
	}
	results, err := st.Search(r.Context(), query, 30)
	if err != nil {
		return "", pageErrorFrom(err)
	}
	if len(results) == 0 {
		body += `<div class="search-empty"><p>没有找到与“` + ssrEscape(query) + `”相关的内容。</p></div>`
		return ssrContainer(body), nil
	}
	body += fmt.Sprintf(`<p class="search-summary">找到 %d 条结果</p><div class="search-results">`, len(results))
	for _, result := range results {
		href := result.URL
		if result.Type == "post" && result.Slug != "" {
			href = "/post/" + url.PathEscape(result.Slug)
		} else if result.Type == "page" && result.Slug != "" {
			href = "/page/" + url.PathEscape(result.Slug)
		}
		if href == "" {
			continue
		}
		body += `<a class="search-result" href="` + ssrEscape(href) + `"><div class="search-result-head"><span class="search-result-title">` + ssrEscape(result.Title) + `</span><span class="search-result-type">` + ssrEscape(result.Type) + `</span></div>`
		if result.Excerpt != "" {
			body += `<p class="search-result-excerpt">` + ssrEscape(result.Excerpt) + `</p>`
		}
		body += `</a>`
	}
	body += `</div>`
	return ssrContainer(body), nil
}

func (s *Server) renderSidebar(categories []store.Category, tags []store.Tag, mode, slug string, sc SiteConfig, selectedTags []string, tagBasePath string) string {
	var b strings.Builder
	b.WriteString(`<aside class="sidebar" aria-label="文章筛选">`)
	b.WriteString(`<section class="sidebar-card"><h2 class="sidebar-title">分类<small>按主题浏览</small></h2>`)
	visibleCategories := 0
	for _, category := range categories {
		if category.PostCount > 0 {
			visibleCategories++
		}
	}
	switch {
	case categories == nil:
		b.WriteString(`<div class="sidebar-error"><span>分类加载失败。</span></div>`)
	case visibleCategories == 0:
		b.WriteString(`<p class="sidebar-note">还没有分类。</p>`)
	default:
		b.WriteString(`<ul class="category-list">`)
		for _, category := range categories {
			if category.PostCount <= 0 {
				continue
			}
			active := ""
			if mode == "category" && category.Slug == slug {
				active = " is-active"
			}
			b.WriteString(`<li><a class="category-link` + active + `" href="/category/` + ssrEscape(url.PathEscape(category.Slug)) + `"><span>` + ssrEscape(category.Name) + `</span><span class="count">` + strconv.Itoa(category.PostCount) + `</span></a></li>`)
		}
		b.WriteString(`</ul>`)
	}
	b.WriteString(`</section>`)

	b.WriteString(`<section class="sidebar-card"><h2 class="sidebar-title">标签<small>按关键词浏览</small></h2>`)
	switch {
	case tags == nil:
		b.WriteString(`<div class="sidebar-error"><span>标签加载失败。</span></div>`)
	case len(tags) == 0:
		b.WriteString(`<p class="sidebar-note">还没有标签。</p>`)
	default:
		b.WriteString(`<div class="tag-cloud">`)
		for _, tag := range tags {
			active := tagSlugSelected(selectedTags, tag.Slug)
			class := "tag-cloud-link"
			pressed := "false"
			if active {
				class += " is-active"
				pressed = "true"
			}
			href := tagToggleHref(tagBasePath, selectedTags, tag.Slug)
			b.WriteString(`<a class="` + class + `" href="` + ssrEscape(href) + `" role="button" aria-pressed="` + pressed + `" data-tag-toggle="` + ssrEscape(tag.Slug) + `"><span>` + ssrEscape(tag.Name) + `</span>`)
			if tag.PostCount > 0 {
				b.WriteString(`<span class="count">` + strconv.Itoa(tag.PostCount) + `</span>`)
			}
			b.WriteString(`</a>`)
		}
		b.WriteString(`</div>`)
	}
	b.WriteString(`</section>`)

	description := strings.TrimSpace(sc.Description)
	if description == "" {
		description = strings.TrimSpace(sc.Title)
	}
	b.WriteString(`<section class="sidebar-card sidebar-card--wide"><h2 class="sidebar-title">关于本站</h2><p class="sidebar-note" data-no-i18n>` + ssrEscape(description) + `</p><a class="tag-cloud-link" style="margin-top:12px" href="/feed.xml">RSS 订阅</a></section>`)
	b.WriteString(`</aside>`)
	return b.String()
}

func (s *Server) renderPostList(posts []store.Post, sc SiteConfig) string {
	if len(posts) == 0 {
		return `<div class="empty-state"><p>这里还没有发布文章。</p></div>`
	}
	var b strings.Builder
	b.WriteString(`<ol class="post-list">`)
	for _, post := range posts {
		applyDefaultCover(&post, sc)
		cardClass := "post-card"
		if strings.TrimSpace(post.Cover) != "" {
			cardClass += " post-card--with-cover"
		}
		b.WriteString(`<li><article class="` + cardClass + `">`)
		if strings.TrimSpace(post.Cover) != "" {
			b.WriteString(`<a class="post-card-cover" href="/post/` + ssrEscape(url.PathEscape(post.Slug)) + `" tabindex="-1" aria-hidden="true"><img src="` + ssrEscape(ssrAssetHref(post.Cover)) + `" alt="" loading="lazy"></a>`)
		}
		b.WriteString(`<div class="post-card-body"><div class="post-card-kicker">`)
		if post.Pinned {
			b.WriteString(`<span class="badge">置顶</span>`)
		}
		if post.Category != nil {
			b.WriteString(`<a href="/category/` + ssrEscape(url.PathEscape(post.Category.Slug)) + `">` + ssrEscape(post.Category.Name) + `</a>`)
		}
		if date, iso := ssrDate(post.PublishedAt, sc.Timezone); date != "" {
			b.WriteString(`<time datetime="` + ssrEscape(iso) + `">` + ssrEscape(date) + `</time>`)
		}
		b.WriteString(`</div><h2 class="post-card-title"><a href="/post/` + ssrEscape(url.PathEscape(post.Slug)) + `">` + ssrEscape(post.Title) + `</a></h2>`)
		if !post.Encrypted && post.Excerpt != "" {
			b.WriteString(`<p class="post-card-excerpt">` + ssrEscape(post.Excerpt) + `</p>`)
		}
		if post.ReadingMinutes > 0 {
			b.WriteString(`<div class="post-card-meta"><span>` + strconv.Itoa(post.ReadingMinutes) + ` 分钟阅读</span></div>`)
		}
		if len(post.Tags) > 0 {
			b.WriteString(`<div class="post-card-tags">`)
			for _, tag := range post.Tags {
				b.WriteString(`<a class="tag" href="/tag/` + ssrEscape(url.PathEscape(tag.Slug)) + `">` + ssrEscape(tag.Name) + `</a>`)
			}
			b.WriteString(`</div>`)
		}
		b.WriteString(`</div></article></li>`)
	}
	b.WriteString(`</ol>`)
	return b.String()
}

func (s *Server) listPosts(r *http.Request, opt store.ListOptions) ([]store.Post, store.PageMeta, error) {
	st := s.db()
	if st == nil {
		return nil, store.PageMeta{}, errPageUnavailable(fmt.Errorf("数据库尚未初始化"))
	}
	return st.ListPosts(r.Context(), opt, true)
}

func ssrContainer(body string) string {
	return `<div class="container">` + body + `</div>`
}

func ssrPageHead(eyebrow, title, lead, count string) string {
	var b strings.Builder
	b.WriteString(`<div class="page-head">`)
	if eyebrow != "" {
		b.WriteString(`<p class="eyebrow">` + ssrEscape(eyebrow) + `</p>`)
	}
	b.WriteString(`<h1 class="page-title">` + ssrEscape(title) + `</h1>`)
	if lead != "" {
		b.WriteString(`<p class="page-lead">` + ssrEscape(lead) + `</p>`)
	}
	if count != "" {
		b.WriteString(`<p class="page-count">` + ssrEscape(count) + `</p>`)
	}
	b.WriteString(`</div>`)
	return b.String()
}

func ssrStatePage(eyebrow, title, message, href, label string) string {
	return ssrContainer(`<section class="state-page"><p class="eyebrow">` + ssrEscape(eyebrow) + `</p><h1 class="page-title">` + ssrEscape(title) + `</h1><p class="page-lead">` + ssrEscape(message) + `</p><p><a class="button" href="` + ssrEscape(href) + `">` + ssrEscape(label) + `</a></p></section>`)
}

func ssrPagination(meta store.PageMeta, path string, tags []string) string {
	if meta.TotalPages <= 1 {
		return ""
	}
	page := meta.Page
	if page < 1 {
		page = 1
	}
	tagQuery := ""
	if len(tags) > 0 {
		tagQuery = "tags=" + tagQueryString(tags)
	}
	pageURL := func(n int) string {
		if n <= 1 {
			if tagQuery == "" {
				return path
			}
			return path + "?" + tagQuery
		}
		if tagQuery == "" {
			return fmt.Sprintf("%s?page=%d", path, n)
		}
		return fmt.Sprintf("%s?%s&page=%d", path, tagQuery, n)
	}
	var b strings.Builder
	b.WriteString(`<div class="pagination-wrap"><nav class="pagination" aria-label="分页">`)
	if page > 1 {
		b.WriteString(`<a class="page-link" href="` + ssrEscape(pageURL(page-1)) + `" rel="prev">上一页</a>`)
	}
	start := page - 2
	if start < 1 {
		start = 1
	}
	end := start + 4
	if end > meta.TotalPages {
		end = meta.TotalPages
		start = end - 4
		if start < 1 {
			start = 1
		}
	}
	for n := start; n <= end; n++ {
		if n == page {
			b.WriteString(`<span class="page-link page-link-current" aria-current="page">` + strconv.Itoa(n) + `</span>`)
			continue
		}
		b.WriteString(`<a class="page-link" href="` + ssrEscape(pageURL(n)) + `">` + strconv.Itoa(n) + `</a>`)
	}
	if page < meta.TotalPages {
		b.WriteString(`<a class="page-link" href="` + ssrEscape(pageURL(page+1)) + `" rel="next">下一页</a>`)
	}
	b.WriteString(`</nav><p class="pagination-info">第 ` + strconv.Itoa(page) + ` / ` + strconv.Itoa(meta.TotalPages) + ` 页 · 共 ` + strconv.Itoa(meta.Total) + ` 篇</p></div>`)
	return b.String()
}

func ssrPageNumber(r *http.Request) int {
	n, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if n < 1 {
		return 1
	}
	return n
}

func ssrDate(unix int64, timezone string) (string, string) {
	if unix <= 0 {
		return "", ""
	}
	loc := time.Local
	if timezone != "" {
		if loaded, err := time.LoadLocation(timezone); err == nil {
			loc = loaded
		}
	}
	value := time.Unix(unix, 0).In(loc)
	return value.Format("2006-01-02"), value.Format(time.RFC3339)
}

func ssrClock(unix int64, timezone string) (string, string) {
	if unix <= 0 {
		return "", ""
	}
	loc := time.Local
	if timezone != "" {
		if loaded, err := time.LoadLocation(timezone); err == nil {
			loc = loaded
		}
	}
	value := time.Unix(unix, 0).In(loc)
	return value.Format("15:04"), value.Format(time.RFC3339)
}

func ssrDateTimeAttr(value string) string {
	if value == "" {
		return ""
	}
	return ` datetime="` + ssrEscape(value) + `"`
}

func ssrYear(date string) string {
	if len(date) >= 4 {
		return date[:4]
	}
	return ""
}

func ssrAssetHref(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "//") {
		return raw
	}
	if strings.HasPrefix(raw, "/") {
		return raw
	}
	return "/" + raw
}

func ssrExternalAttrs(raw string) string {
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return ` target="_blank" rel="noopener noreferrer"`
	}
	return ""
}

func ssrEscape(value string) string {
	return html.EscapeString(value)
}

package server

import (
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/usxs/mote/internal/store"
	"github.com/usxs/mote/internal/textutil"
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

// injectBranding fills the shell's brand placeholders so the header and footer
// remain readable when JavaScript is disabled or /api/v1/site is unavailable.
func injectBranding(data []byte, sc SiteConfig) []byte {
	title := strings.TrimSpace(sc.Title)
	if title == "" {
		title = "Mote"
	}
	replacer := strings.NewReplacer(
		"{{MOTE_SITE_TITLE}}", html.EscapeString(title),
		"{{MOTE_SITE_MARK}}", html.EscapeString(textutil.Initial(title)),
		"{{MOTE_SITE_DESCRIPTION}}", html.EscapeString(strings.TrimSpace(sc.Description)),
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
	case "detection":
		return ssrContainer(`<section class="state-page" data-page="detection"><p class="eyebrow">检测</p><h1 class="page-title">检测</h1><p class="page-lead">服务器运行状况与站点 HTTP 200 可用性一览，数据每 30 秒刷新。</p></section>`), nil
	case "category", "tag":
		return s.renderPostListPage(r, view, sc)
	default:
		return s.renderHome(r, sc)
	}
}

func (s *Server) renderHome(r *http.Request, sc SiteConfig) (string, error) {
	body := ssrPageHead("最新文章", sc.Title, sc.Description, "")
	posts, meta, err := s.listPosts(r, store.ListOptions{
		Page:  ssrPageNumber(r),
		Limit: sc.PostsPerPage,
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
	body += s.renderPostList(posts, sc)
	body += ssrPagination(meta, r.URL.Path)
	st := s.db()
	var categories []store.Category
	var tags []store.Tag
	if st != nil {
		categories, _ = st.ListCategories(r.Context(), true)
		tags, _ = st.ListTags(r.Context(), true)
	}
	return ssrContainer(`<div class="home-layout"><section class="post-column" aria-label="文章列表">` + body + `</section>` + s.renderSidebar(categories, tags, "home", "", sc) + `</div>`), nil
}

func (s *Server) renderPostListPage(r *http.Request, view seoView, sc SiteConfig) (string, error) {
	opt := store.ListOptions{Page: ssrPageNumber(r), Limit: sc.CategoryPerPage}
	eyebrow := "分类"
	title := view.ListName
	if view.Section == "tag" {
		opt.Limit = sc.TagPerPage
		opt.Tag = view.ListSlug
		eyebrow = "标签"
	} else {
		opt.Category = view.ListSlug
	}
	body := ssrPageHead(eyebrow, title, view.Description, "")
	posts, meta, err := s.listPosts(r, opt)
	if err != nil {
		return "", pageErrorFrom(err)
	}
	if len(posts) == 0 && ssrPageNumber(r) > 1 {
		return "", errPageNotFound()
	}
	if meta.Total > 0 {
		body += fmt.Sprintf(`<p class="page-count">共 %d 篇文章</p>`, meta.Total)
	}
	body += s.renderPostList(posts, sc)
	body += ssrPagination(meta, r.URL.Path)
	st := s.db()
	var categories []store.Category
	var tags []store.Tag
	if st != nil {
		categories, _ = st.ListCategories(r.Context(), true)
		tags, _ = st.ListTags(r.Context(), true)
	}
	activeMode := view.Section
	return ssrContainer(`<div class="home-layout"><section class="post-column" aria-label="文章列表">` + body + `</section>` + s.renderSidebar(categories, tags, activeMode, view.ListSlug, sc) + `</div>`), nil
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
		b.WriteString(`<div class="post-lock"><p class="post-lock-kicker">受保护的文章</p><h2 class="post-lock-title">这是一篇受密码保护的文章</h2><p class="post-lock-hint">请输入口令后在页面中阅读全文。</p></div>`)
	} else {
		b.WriteString(`<div class="prose rich-content">` + post.ContentHTML + `</div>`)
	}
	if st := s.db(); st != nil {
		if neighbors, err := st.PostNeighbors(r.Context(), post); err == nil {
			if neighbors.Prev != nil || neighbors.Next != nil {
				b.WriteString(`<nav class="post-nav" aria-label="文章导航">`)
				if neighbors.Prev != nil {
					b.WriteString(`<a class="post-nav-link" href="/post/` + ssrEscape(url.PathEscape(neighbors.Prev.Slug)) + `"><span class="post-nav-label">上一篇</span><span class="post-nav-title">` + ssrEscape(neighbors.Prev.Title) + `</span></a>`)
				} else {
					b.WriteString(`<span class="post-nav-link post-nav-placeholder"></span>`)
				}
				if neighbors.Next != nil {
					b.WriteString(`<a class="post-nav-link post-nav-link--next" href="/post/` + ssrEscape(url.PathEscape(neighbors.Next.Slug)) + `"><span class="post-nav-label">下一篇</span><span class="post-nav-title">` + ssrEscape(neighbors.Next.Title) + `</span></a>`)
				} else {
					b.WriteString(`<span class="post-nav-link post-nav-placeholder"></span>`)
				}
				b.WriteString(`</nav>`)
			}
		}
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
	body := ssrPageHead("瞬间", "瞬间", "记录日常生活的短篇瞬间、图片与片段。", fmt.Sprintf("共 %d 条", len(moments)))
	if len(moments) == 0 {
		return ssrContainer(body + `<div class="empty-state"><p>这里还没有发布瞬间。</p></div>`), nil
	}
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
	st := s.db()
	if st == nil {
		return "", errPageUnavailable(fmt.Errorf("数据库尚未初始化"))
	}
	groups, err := st.ListNavGroups(r.Context())
	if err != nil {
		return "", pageErrorFrom(err)
	}
	body := ssrPageHead("导航", "导航", "我收藏和推荐的网站、工具与资源。", fmt.Sprintf("共 %d 个分组", len(groups)))
	if len(groups) == 0 {
		return ssrContainer(body + `<div class="empty-state"><p>这里还没有添加导航。</p></div>`), nil
	}
	body += `<div class="nav-page">`
	for _, group := range groups {
		body += `<section class="nav-group"><h2 class="nav-group-title">` + ssrEscape(group.Name) + `</h2>`
		if group.Description != "" {
			body += `<p class="nav-group-desc">` + ssrEscape(group.Description) + `</p>`
		}
		body += `<ul class="nav-items">`
		for _, item := range group.Items {
			body += `<li class="nav-item"><a class="nav-item-link" href="` + ssrEscape(item.URL) + `"` + ssrExternalAttrs(item.URL) + `><span class="nav-item-name">` + ssrEscape(item.Name) + `</span>`
			if item.Description != "" {
				body += `<span class="nav-item-desc">` + ssrEscape(item.Description) + `</span>`
			}
			body += `</a></li>`
		}
		body += `</ul></section>`
	}
	body += `</div>`
	return ssrContainer(body), nil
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
	body := ssrPageHead("友链", "友链", "交换友链，发现更多有趣的站点。", fmt.Sprintf("共 %d 个站点", len(links)))
	if len(links) == 0 {
		return ssrContainer(body + `<div class="empty-state"><p>这里还没有友链，欢迎申请成为第一个。</p></div>`), nil
	}
	body += `<div class="links-page"><div class="friend-grid">`
	for i, link := range links {
		initial := textutil.Initial(link.Name)
		body += `<a class="friend-card" href="` + ssrEscape(link.URL) + `"` + ssrExternalAttrs(link.URL) + `>`
		body += `<span class="friend-avatar tone-` + strconv.Itoa(i%6) + `"><span class="friend-avatar-fallback">` + ssrEscape(initial) + `</span>`
		if link.Icon != "" {
			body += `<img src="` + ssrEscape(link.Icon) + `" alt="" loading="lazy" referrerpolicy="no-referrer">`
		}
		body += `</span><span class="friend-info"><strong class="friend-name">` + ssrEscape(link.Name) + `</strong>`
		if link.Description != "" {
			body += `<span class="friend-desc">` + ssrEscape(link.Description) + `</span>`
		}
		body += `</span></a>`
	}
	body += `</div></div>`
	return ssrContainer(body), nil
}

func (s *Server) renderArchive(r *http.Request, sc SiteConfig, view seoView) (string, error) {
	body := ssrPageHead("归档", "归档", view.Description, "")
	st := s.db()
	if st == nil {
		return "", errPageUnavailable(fmt.Errorf("数据库尚未初始化"))
	}
	buckets, err := st.Archive(r.Context())
	if err != nil {
		return "", pageErrorFrom(err)
	}
	if len(buckets) > 0 {
		body += `<ul class="archive-index">`
		for _, bucket := range buckets {
			body += fmt.Sprintf(`<li><span>%d 年 %d 月</span> <span>%d 篇</span></li>`, bucket.Year, bucket.Month, bucket.Count)
		}
		body += `</ul>`
	}
	posts, meta, err := s.listPosts(r, store.ListOptions{Page: ssrPageNumber(r), Limit: sc.ArchivePerPage})
	if err != nil {
		return "", pageErrorFrom(err)
	}
	if len(posts) == 0 && ssrPageNumber(r) > 1 {
		return "", errPageNotFound()
	}
	if meta.Total > 0 {
		body += fmt.Sprintf(`<p class="page-count">共 %d 篇文章</p>`, meta.Total)
	}
	body += s.renderPostList(posts, sc)
	body += ssrPagination(meta, r.URL.Path)
	return ssrContainer(body), nil
}

func (s *Server) renderSearch(r *http.Request, sc SiteConfig, view seoView) (string, error) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	body := ssrPageHead("搜索", "搜索", view.Description, "")
	body += `<form class="search-form-large" action="/search" method="get"><label class="search-field"><span class="search-icon" aria-hidden="true">#</span><input class="search-input" type="search" name="q" value="` + ssrEscape(query) + `" placeholder="搜索文章、页面与导航" autocomplete="off"></label><button class="button" type="submit">搜索</button></form>`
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

func (s *Server) renderSidebar(categories []store.Category, tags []store.Tag, mode, slug string, sc SiteConfig) string {
	var b strings.Builder
	b.WriteString(`<aside class="sidebar" aria-label="文章筛选">`)
	b.WriteString(`<section class="sidebar-card"><h2 class="sidebar-title">分类<small>按主题浏览</small></h2>`)
	switch {
	case categories == nil:
		b.WriteString(`<div class="sidebar-error"><span>分类加载失败。</span></div>`)
	case len(categories) == 0:
		b.WriteString(`<p class="sidebar-note">还没有分类。</p>`)
	default:
		b.WriteString(`<ul class="category-list">`)
		for _, category := range categories {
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
			active := ""
			if mode == "tag" && tag.Slug == slug {
				active = " is-active"
			}
			b.WriteString(`<a class="tag-cloud-link` + active + `" href="/tag/` + ssrEscape(url.PathEscape(tag.Slug)) + `"><span>` + ssrEscape(tag.Name) + `</span>`)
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
		if post.Excerpt != "" {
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

func ssrPagination(meta store.PageMeta, path string) string {
	if meta.TotalPages <= 1 {
		return ""
	}
	page := meta.Page
	if page < 1 {
		page = 1
	}
	pageURL := func(n int) string {
		if n <= 1 {
			return path
		}
		return fmt.Sprintf("%s?page=%d", path, n)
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

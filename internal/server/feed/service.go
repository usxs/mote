// Package feed owns the RSS feed handler (/feed.xml and /rss.xml). It is an
// isolated leaf package that depends only on the standard library, httpx and
// store; the server injects narrow site/request ports.
package feed

import (
	"bytes"
	"html"
	"net/http"
	"strings"
	"time"

	"github.com/usxs/mote/internal/server/httpx"
	"github.com/usxs/mote/internal/store"
)

const feedPostLimit = 30

// Deps are the narrow ports the feed service needs from the composition root.
// DB is fetched dynamically so setup/restore swaps are picked up.
type Deps struct {
	DB          func() *store.Store
	Site        func() (SiteURL, Title, Description string)
	Language    func() string
	RequestBase func(*http.Request) string
}

// Service renders the RSS feed.
type Service struct {
	deps Deps
}

// New creates a stateless feed service with the given ports.
func New(deps Deps) *Service { return &Service{deps: deps} }

func (s *Service) db() *store.Store {
	if s.deps.DB == nil {
		return nil
	}
	return s.deps.DB()
}

func (s *Service) site() (siteURL, title, description string) {
	if s.deps.Site == nil {
		return "", "", ""
	}
	return s.deps.Site()
}

func (s *Service) requestBase(r *http.Request) string {
	if s.deps.RequestBase == nil {
		return ""
	}
	return s.deps.RequestBase(r)
}

// MediaBase returns the public origin used for media links inside feed content.
func MediaBase(siteURL, requestBase string) string {
	if base := strings.TrimRight(strings.TrimSpace(siteURL), "/"); base != "" {
		return base
	}
	return strings.TrimRight(requestBase, "/")
}

// Base returns the canonical public origin for links in feeds.
func (s *Service) Base(r *http.Request) string {
	siteURL, _, _ := s.site()
	if base := strings.TrimRight(strings.TrimSpace(siteURL), "/"); base != "" {
		return base
	}
	return strings.TrimRight(s.requestBase(r), "/")
}

// RFC1123 formats a unix timestamp in the UTC RFC1123Z form used by feeds,
// falling back to the current time when the timestamp is not positive.
func RFC1123(unix int64) string {
	if unix <= 0 {
		unix = time.Now().Unix()
	}
	return time.Unix(unix, 0).UTC().Format(time.RFC1123Z)
}

// EscapeXML escapes text for XML element content.
func EscapeXML(s string) string { return html.EscapeString(s) }

// CDATA wraps s in a CDATA section, splitting any embedded "]]>" sequence.
func CDATA(s string) string {
	return "<![CDATA[" + strings.ReplaceAll(s, "]]>", "]]]]><![CDATA[>") + "]]>"
}

// AbsoluteMediaHTML rewrites root-relative /media/ links so feed readers, which
// may not resolve them against the feed URL, load images from the public site.
func AbsoluteMediaHTML(content, base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		return content
	}
	content = strings.ReplaceAll(content, `src="/media/`, `src="`+base+`/media/`)
	content = strings.ReplaceAll(content, `href="/media/`, `href="`+base+`/media/`)
	return content
}

// HandleFeed renders the site RSS feed.
func (s *Service) HandleFeed(w http.ResponseWriter, r *http.Request) {
	st := httpx.RequireStore(w, s.db())
	if st == nil {
		return
	}
	siteURL, title, description := s.site()
	lang := "zh-CN"
	if s.deps.Language != nil {
		if v := strings.TrimSpace(s.deps.Language()); v != "" {
			lang = v
		}
	}
	posts, _, err := st.ListPosts(r.Context(), store.ListOptions{Page: 1, Limit: feedPostLimit, WithContent: true}, true)
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	reqBase := s.requestBase(r)
	base := MediaBase(siteURL, reqBase)
	mediaBase := MediaBase(siteURL, reqBase)
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<rss version="2.0" xmlns:atom="http://www.w3.org/2005/Atom" xmlns:content="http://purl.org/rss/1.0/modules/content/">` + "\n")
	b.WriteString("<channel>\n")
	b.WriteString("  <title>" + EscapeXML(title) + "</title>\n")
	b.WriteString("  <link>" + EscapeXML(base+"/") + "</link>\n")
	b.WriteString("  <description>" + EscapeXML(description) + "</description>\n")
	b.WriteString("  <language>" + EscapeXML(lang) + "</language>\n")
	b.WriteString("  <lastBuildDate>" + RFC1123(time.Now().Unix()) + "</lastBuildDate>\n")
	b.WriteString(`  <atom:link href="` + EscapeXML(base+"/feed.xml") + `" rel="self" type="application/rss+xml"/>` + "\n")
	for _, p := range posts {
		link := base + "/post/" + p.Slug
		b.WriteString("  <item>\n")
		b.WriteString("    <title>" + EscapeXML(p.Title) + "</title>\n")
		b.WriteString("    <link>" + EscapeXML(link) + "</link>\n")
		b.WriteString(`    <guid isPermaLink="true">` + EscapeXML(link) + "</guid>\n")
		b.WriteString("    <pubDate>" + RFC1123(p.PublishedAt) + "</pubDate>\n")
		desc := p.Excerpt
		if p.Encrypted {
			desc = p.EncHint
			if desc == "" {
				desc = "这篇文章受密码保护，请访问原文输入密码阅读。"
			}
		} else if desc == "" {
			desc = strings.TrimSpace(p.Content)
			if r := []rune(desc); len(r) > 180 {
				desc = string(r[:180])
			}
		}
		b.WriteString("    <description>" + CDATA(desc) + "</description>\n")
		if !p.Encrypted && p.ContentHTML != "" {
			b.WriteString("    <content:encoded>" + CDATA(AbsoluteMediaHTML(p.ContentHTML, mediaBase)) + "</content:encoded>\n")
		}
		for _, t := range p.Tags {
			b.WriteString("    <category>" + EscapeXML(t.Name) + "</category>\n")
		}
		b.WriteString("  </item>\n")
	}
	b.WriteString("</channel>\n</rss>\n")
	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b.Bytes())
}

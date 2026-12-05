package server

import (
	"bytes"
	"html"
	"net/http"
	"strings"
	"time"

	"github.com/usxs/mote/internal/store"
)

// feedBase returns the canonical public origin for links in feeds, sitemaps and
// generated frontend configuration.
func (s *Server) feedBase(r *http.Request) string {
	sc, _ := s.siteSettings()
	if base := strings.TrimRight(strings.TrimSpace(sc.FrontendURL), "/"); base != "" {
		return base
	}
	return strings.TrimRight(requestBaseURL(r), "/")
}

func rfc1123(unix int64) string {
	if unix <= 0 {
		unix = time.Now().Unix()
	}
	return time.Unix(unix, 0).UTC().Format(time.RFC1123Z)
}

func xmlEscape(s string) string { return html.EscapeString(s) }

// absoluteMediaHTML rewrites root-relative /media/ links so feed readers, which
// may not resolve them against the feed URL, load images from the backend.
func absoluteMediaHTML(content, base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		return content
	}
	content = strings.ReplaceAll(content, `src="/media/`, `src="`+base+`/media/`)
	content = strings.ReplaceAll(content, `href="/media/`, `href="`+base+`/media/`)
	return content
}

func (s *Server) feedMediaBase(r *http.Request, sc SiteConfig) string {
	if base := strings.TrimRight(strings.TrimSpace(sc.BackendURL), "/"); base != "" {
		return base
	}
	return strings.TrimRight(requestBaseURL(r), "/")
}

func cdata(s string) string {
	return "<![CDATA[" + strings.ReplaceAll(s, "]]>", "]]]]><![CDATA[>") + "]]>"
}

func (s *Server) handleFeed(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	sc, err := s.siteSettings()
	if err != nil {
		writeStoreError(w, err)
		return
	}
	posts, _, err := st.ListPosts(r.Context(), store.ListOptions{Page: 1, Limit: 30, WithContent: true}, true)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	base := s.feedBase(r)
	mediaBase := s.feedMediaBase(r, sc)
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<rss version="2.0" xmlns:atom="http://www.w3.org/2005/Atom" xmlns:content="http://purl.org/rss/1.0/modules/content/">` + "\n")
	b.WriteString("<channel>\n")
	b.WriteString("  <title>" + xmlEscape(sc.Title) + "</title>\n")
	b.WriteString("  <link>" + xmlEscape(base+"/") + "</link>\n")
	b.WriteString("  <description>" + xmlEscape(sc.Description) + "</description>\n")
	b.WriteString("  <language>zh-CN</language>\n")
	b.WriteString("  <lastBuildDate>" + rfc1123(time.Now().Unix()) + "</lastBuildDate>\n")
	b.WriteString(`  <atom:link href="` + xmlEscape(base+"/feed.xml") + `" rel="self" type="application/rss+xml"/>` + "\n")
	for _, p := range posts {
		link := base + "/post/" + p.Slug
		b.WriteString("  <item>\n")
		b.WriteString("    <title>" + xmlEscape(p.Title) + "</title>\n")
		b.WriteString("    <link>" + xmlEscape(link) + "</link>\n")
		b.WriteString(`    <guid isPermaLink="true">` + xmlEscape(link) + "</guid>\n")
		b.WriteString("    <pubDate>" + rfc1123(p.PublishedAt) + "</pubDate>\n")
		desc := p.Excerpt
		if desc == "" {
			desc = strings.TrimSpace(p.Content)
			if r := []rune(desc); len(r) > 180 {
				desc = string(r[:180])
			}
		}
		b.WriteString("    <description>" + cdata(desc) + "</description>\n")
		if p.ContentHTML != "" {
			b.WriteString("    <content:encoded>" + cdata(absoluteMediaHTML(p.ContentHTML, mediaBase)) + "</content:encoded>\n")
		}
		for _, t := range p.Tags {
			b.WriteString("    <category>" + xmlEscape(t.Name) + "</category>\n")
		}
		b.WriteString("  </item>\n")
	}
	b.WriteString("</channel>\n</rss>\n")
	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b.Bytes())
}

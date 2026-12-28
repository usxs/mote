package server

import (
	"net/http"

	"github.com/usxs/mote/internal/server/feed"
)

// feedBase returns the canonical public origin for links in feeds, sitemaps and
// generated frontend configuration.
func (s *Server) feedBase(r *http.Request) string {
	return s.feedService().Base(r)
}

func rfc1123(unix int64) string { return feed.RFC1123(unix) }

func xmlEscape(s string) string { return feed.EscapeXML(s) }

// absoluteMediaHTML rewrites root-relative /media/ links so feed readers, which
// may not resolve them against the feed URL, load images from the public site.
func absoluteMediaHTML(content, base string) string {
	return feed.AbsoluteMediaHTML(content, base)
}

func (s *Server) feedMediaBase(r *http.Request, sc SiteConfig) string {
	return feed.MediaBase(sc.SiteURL, requestBaseURL(r))
}

func cdata(s string) string { return feed.CDATA(s) }

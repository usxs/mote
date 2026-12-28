package server

import (
	"net/http"

	"github.com/usxs/mote/internal/server/feed"
)

// feedService builds a stateless feed service with narrow ports back into the
// server's live store, site settings and request base URL. A server can be
// constructed as a struct literal in tests, so every dep is resolved lazily per
// call.
func (s *Server) feedService() *feed.Service {
	return feed.New(feed.Deps{
		DB: s.db,
		Site: func() (SiteURL, Title, Description string) {
			sc, _ := s.siteSettings()
			return sc.SiteURL, sc.Title, sc.Description
		},
		Language: func() string {
			sc, _ := s.siteSettings()
			return sc.Language
		},
		RequestBase: requestBaseURL,
	})
}

// handleFeed delegates to the isolated feed service. The legacy method name is
// kept because server routing refers to it.
func (s *Server) handleFeed(w http.ResponseWriter, r *http.Request) {
	s.feedService().HandleFeed(w, r)
}

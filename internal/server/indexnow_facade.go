package server

import "github.com/usxs/mote/internal/server/indexnow"

// indexNowService builds a stateless IndexNow service with narrow ports back
// into the server's live store, module gate, site URL, worker wake hook and
// HTTP client. A server can be constructed as a struct literal in tests, so
// every dependency is resolved lazily per call.
func (s *Server) indexNowService() *indexnow.Service {
	return indexnow.New(indexnow.Deps{
		DB:         s.db,
		Gate:       func() bool { return s.moduleEnabled("indexnow") },
		SiteURL:    s.indexNowSiteURL,
		Wake:       s.wakeIndexNow,
		HTTPClient: s.indexNowClient,
	})
}

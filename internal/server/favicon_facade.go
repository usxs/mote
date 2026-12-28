package server

import (
	"io/fs"
	"net/http"

	"github.com/usxs/mote/internal/server/favicon"
)

// faviconService lazily builds the isolated favicon service and wires its
// narrow ports back into the server's live settings, theme assets and uploads.
// A server can be constructed as a struct literal in tests, so every dep is
// resolved lazily per call and nil-checked. The service instance is cached on
// the server so its icon cache and mutex state persist across requests.
func (s *Server) faviconService() *favicon.Service {
	s.svcMu.Lock()
	defer s.svcMu.Unlock()
	if s.faviconSvc == nil {
		s.faviconSvc = favicon.New(favicon.Deps{
			Favicon: func() string {
				sc, err := s.siteSettings()
				if err != nil {
					sc = defaultSiteConfig()
				}
				return sc.Favicon
			},
			DefaultFavicon: defaultSiteConfig().Favicon,
			FrontendRoot: func() fs.FS {
				return s.activeFrontendRoot()
			},
			UploadsDir: func() string { return s.uploads },
		})
	}
	return s.faviconSvc
}

// handleFavicon delegates to the isolated favicon service. The legacy method
// name is kept because server routing refers to it.
func (s *Server) handleFavicon(w http.ResponseWriter, r *http.Request) {
	s.faviconService().HandleFavicon(w, r)
}

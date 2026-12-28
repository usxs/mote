package server

import (
	"net/http"

	"github.com/usxs/mote/internal/server/portability"
)

// portabilityService builds a stateless portability service with narrow ports
// back into the server's live store, uploads directory and media processing.
// A server can be constructed as a struct literal in tests, so every dep is
// resolved lazily per call and nil-checked.
func (s *Server) portabilityService() *portability.Service {
	return portability.New(portability.Deps{
		DB:                 s.db,
		UploadsDir:         func() string { return s.uploads },
		TempDir:            func() string { return s.configSnapshot().DataDir },
		MediaUploadLimit:   s.mediaUploadLimit,
		ProcessMediaUpload: s.processMediaUpload,
		RemoveMediaFiles:   s.removeMediaFiles,
	})
}

// Content export/import handlers delegate to the isolated portability service.
// The legacy method names are kept because server routing relies on them.
func (s *Server) handleAdminExport(w http.ResponseWriter, r *http.Request) {
	s.portabilityService().HandleAdminExport(w, r)
}

func (s *Server) handleAdminImport(w http.ResponseWriter, r *http.Request) {
	s.portabilityService().HandleAdminImport(w, r)
}

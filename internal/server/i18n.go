package server

import (
	"net/http"

	"github.com/usxs/mote/internal/i18n"
)

// handleEnglishDictionary serves the runtime UI dictionary. It is public and
// static for the lifetime of a build, so it can be cached aggressively.
func (s *Server) handleEnglishDictionary(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(i18n.English())
}

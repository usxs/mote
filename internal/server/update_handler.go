package server

import (
	"net/http"
)

func (s *Server) handleAdminUpdateState(w http.ResponseWriter, r *http.Request) {
	if s.updater == nil || !s.updater.Enabled() {
		writeOK(w, map[string]any{"enabled": false}, nil)
		return
	}
	writeOK(w, map[string]any{"enabled": true, "state": s.updater.State(r.Context())}, nil)
}

func (s *Server) handleAdminUpdateCheck(w http.ResponseWriter, r *http.Request) {
	if s.updater == nil || !s.updater.Enabled() {
		writeOK(w, map[string]any{"enabled": false}, nil)
		return
	}
	writeOK(w, map[string]any{"enabled": true, "state": s.updater.Refresh(r.Context())}, nil)
}

package server

import "net/http"

// Probe HTTP handlers delegate to the isolated probe service. The legacy method
// names are kept because server routing and tests refer to them.
func (s *Server) handlePublicProbe(w http.ResponseWriter, r *http.Request) {
	s.probeService().HandlePublic(w, r)
}

func (s *Server) handleAdminProbeSettings(w http.ResponseWriter, r *http.Request) {
	s.probeService().HandleAdminSettings(w, r)
}

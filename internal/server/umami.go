package server

import "net/http"

// Analytics and Umami proxy handlers live in internal/server/analytics. The
// server keeps only thin routing facades with the historical method names.

func (s *Server) handleAdminAnalytics(w http.ResponseWriter, r *http.Request) {
	s.analyticsService().HandleAdminAnalytics(w, r)
}

func (s *Server) handleAdminInsights(w http.ResponseWriter, r *http.Request) {
	s.analyticsService().HandleAdminInsights(w, r)
}

package server

import "net/http"

// Redirect routing lives in internal/server/redirects. These thin methods keep
// the route table and frontend entry point stable while the domain package owns
// the implementation.

func (s *Server) handleAdminListRedirects(w http.ResponseWriter, r *http.Request) {
	s.redirectsService().List(w, r)
}

func (s *Server) handleAdminGetRedirect(w http.ResponseWriter, r *http.Request) {
	s.redirectsService().Get(w, r)
}

func (s *Server) handleAdminCreateRedirect(w http.ResponseWriter, r *http.Request) {
	s.redirectsService().Create(w, r)
}

func (s *Server) handleAdminUpdateRedirect(w http.ResponseWriter, r *http.Request) {
	s.redirectsService().Update(w, r)
}

func (s *Server) handleAdminDeleteRedirect(w http.ResponseWriter, r *http.Request) {
	s.redirectsService().Delete(w, r)
}

func (s *Server) resolvePublicRedirect(r *http.Request) string {
	return s.redirectsService().Resolve(r)
}

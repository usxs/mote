package server

import "net/http"

// Media handlers delegate to the isolated media service. The server keeps
// these thin wrappers so routing stays stable while the implementation lives
// in internal/server/media.
func (s *Server) handleMedia(w http.ResponseWriter, r *http.Request) {
	s.mediaService().HandleFile(w, r)
}

func (s *Server) handleAdminListMedia(w http.ResponseWriter, r *http.Request) {
	s.mediaService().HandleAdminListMedia(w, r)
}

func (s *Server) handleAdminUploadMedia(w http.ResponseWriter, r *http.Request) {
	s.mediaService().HandleAdminUploadMedia(w, r)
}

func (s *Server) handleAdminDeleteMedia(w http.ResponseWriter, r *http.Request) {
	s.mediaService().HandleAdminDeleteMedia(w, r)
}

func (s *Server) handleAdminUpdateMediaAlt(w http.ResponseWriter, r *http.Request) {
	s.mediaService().HandleAdminUpdateMediaAlt(w, r)
}

func (s *Server) handleAdminListMediaGroups(w http.ResponseWriter, r *http.Request) {
	s.mediaService().HandleAdminListGroups(w, r)
}

func (s *Server) handleAdminCreateMediaGroup(w http.ResponseWriter, r *http.Request) {
	s.mediaService().HandleAdminCreateGroup(w, r)
}

func (s *Server) handleAdminUpdateMediaGroup(w http.ResponseWriter, r *http.Request) {
	s.mediaService().HandleAdminUpdateGroup(w, r)
}

func (s *Server) handleAdminDeleteMediaGroup(w http.ResponseWriter, r *http.Request) {
	s.mediaService().HandleAdminDeleteGroup(w, r)
}

func (s *Server) handleAdminMoveMedia(w http.ResponseWriter, r *http.Request) {
	s.mediaService().HandleAdminMove(w, r)
}

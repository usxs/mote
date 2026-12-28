package server

import (
	"net/http"
	"strings"
)

func (s *Server) handlePublicPages(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	items, err := st.ListPages(r.Context(), true)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, items, nil)
}

func (s *Server) handlePublicPage(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	page, err := st.GetPage(r.Context(), strings.TrimSpace(r.PathValue("slug")), true)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, page, nil)
}

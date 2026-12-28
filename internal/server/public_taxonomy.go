package server

import (
	"net/http"
)

// ---------------- Taxonomy ----------------

func (s *Server) handlePublicCategories(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	items, err := st.ListCategories(r.Context(), true)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, items, nil)
}

func (s *Server) handlePublicTags(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	items, err := st.ListTags(r.Context(), true)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, items, nil)
}

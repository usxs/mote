package server

import (
	"net/http"
	"strings"
)

// ---------------- Search / archive ----------------

func (s *Server) handlePublicSearch(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		s.badRequest(w, "请输入搜索关键词")
		return
	}
	if n := len([]rune(q)); n > 100 {
		s.badRequest(w, "搜索关键词不能超过 100 个字符")
		return
	}
	limit := queryInt(r, "limit", 20, 1, 50)
	items, err := st.Search(r.Context(), q, limit)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, items, map[string]any{"query": q, "count": len(items)})
}

func (s *Server) handlePublicArchive(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	buckets, err := st.Archive(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, buckets, nil)
}

// requireStore writes a consistent 503 and returns nil when the database is not

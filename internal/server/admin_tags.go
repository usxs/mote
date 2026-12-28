package server

import (
	"net/http"
	"strings"
)

// ---------------- Tags ----------------

func (s *Server) handleAdminListTags(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	items, err := st.ListTags(r.Context(), false)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, items, nil)
}

type tagRequest struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

func (s *Server) handleAdminCreateTag(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	var req tagRequest
	if !decodeJSON(w, r, &req, 16<<10) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len([]rune(req.Name)) > 40 {
		s.badRequest(w, "标签名称需在 1 到 40 个字符之间")
		return
	}
	item, err := st.CreateTag(r.Context(), req.Name, strings.TrimSpace(req.Slug))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeCreated(w, item)
}

func (s *Server) handleAdminUpdateTag(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "标签 ID 无效")
		return
	}
	var req tagRequest
	if !decodeJSON(w, r, &req, 16<<10) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len([]rune(req.Name)) > 40 {
		s.badRequest(w, "标签名称需在 1 到 40 个字符之间")
		return
	}
	if err := st.UpdateTag(r.Context(), id, req.Name, strings.TrimSpace(req.Slug)); err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{"updated": true}, nil)
}

func (s *Server) handleAdminDeleteTag(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "标签 ID 无效")
		return
	}
	if err := st.DeleteTag(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{"deleted": true}, nil)
}

package server

import (
	"net/http"
	"strings"
)

// ---------------- Categories ----------------

func (s *Server) handleAdminListCategories(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	items, err := st.ListCategories(r.Context(), false)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, items, nil)
}

type categoryRequest struct {
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	Sort        int    `json:"sort"`
}

func (s *Server) handleAdminCreateCategory(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	var req categoryRequest
	if !decodeJSON(w, r, &req, 32<<10) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len([]rune(req.Name)) > 60 {
		s.badRequest(w, "分类名称需在 1 到 60 个字符之间")
		return
	}
	item, err := st.CreateCategory(r.Context(), req.Name, strings.TrimSpace(req.Slug), strings.TrimSpace(req.Description), req.Sort)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeCreated(w, item)
}

func (s *Server) handleAdminUpdateCategory(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "分类 ID 无效")
		return
	}
	var req categoryRequest
	if !decodeJSON(w, r, &req, 32<<10) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len([]rune(req.Name)) > 60 {
		s.badRequest(w, "分类名称需在 1 到 60 个字符之间")
		return
	}
	item, err := st.UpdateCategory(r.Context(), id, req.Name, strings.TrimSpace(req.Slug), strings.TrimSpace(req.Description), req.Sort)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, item, nil)
}

func (s *Server) handleAdminDeleteCategory(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "分类 ID 无效")
		return
	}
	if err := st.DeleteCategory(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{"deleted": true}, nil)
}

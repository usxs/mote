package server

import (
	"net/http"
	"strings"

	"github.com/usxs/mote/internal/store"
)

// ---------------- Pages ----------------

func (s *Server) handleAdminListPages(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	items, err := st.ListPages(r.Context(), false)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, items, nil)
}

func (s *Server) handleAdminGetPage(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "页面 ID 无效")
		return
	}
	item, err := st.GetPageByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, item, nil)
}

func readPageInput(w http.ResponseWriter, r *http.Request) (store.PageInput, bool) {
	var in store.PageInput
	if !decodeJSON(w, r, &in, 512<<10) {
		return in, false
	}
	in.Title = strings.TrimSpace(in.Title)
	in.Slug = strings.TrimSpace(in.Slug)
	if in.Title == "" || len([]rune(in.Title)) > 120 {
		writeFail(w, http.StatusBadRequest, "invalid_title", "页面标题需在 1 到 120 个字符之间")
		return in, false
	}
	if len(in.Content) > 512*1024 {
		writeFail(w, http.StatusBadRequest, "content_too_large", "页面内容不能超过 512KB")
		return in, false
	}
	if in.Status != "" && in.Status != "draft" && in.Status != "published" {
		writeFail(w, http.StatusBadRequest, "invalid_status", "状态只能是 draft 或 published")
		return in, false
	}
	return in, true
}

func (s *Server) handleAdminCreatePage(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	in, ok := readPageInput(w, r)
	if !ok {
		return
	}
	item, err := st.CreatePage(r.Context(), in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.notifyPageChange(nil, item)
	writeCreated(w, item)
}

func (s *Server) handleAdminUpdatePage(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "页面 ID 无效")
		return
	}
	in, ok := readPageInput(w, r)
	if !ok {
		return
	}
	previous, _ := st.GetPageByID(r.Context(), id)
	item, err := st.UpdatePage(r.Context(), id, in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.notifyPageChange(previous, item)
	writeOK(w, item, nil)
}

func (s *Server) handleAdminDeletePage(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "页面 ID 无效")
		return
	}
	previous, _ := st.GetPageByID(r.Context(), id)
	if err := st.DeletePage(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	s.notifyPageDeleted(previous)
	writeOK(w, map[string]any{"deleted": true}, nil)
}

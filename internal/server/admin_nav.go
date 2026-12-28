package server

import (
	"net/http"
	"strings"

	"github.com/usxs/mote/internal/store"
)

// ---------------- Navigation ----------------

func (s *Server) handleAdminNav(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	items, err := st.ListNavGroups(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, items, nil)
}

type navGroupUpdate struct {
	Name        *string `json:"name"`
	Slug        *string `json:"slug"`
	Description *string `json:"description"`
	Sort        *int    `json:"sort"`
	Collapsed   *bool   `json:"collapsed"`
}

func (s *Server) handleAdminCreateNavGroup(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	var req store.NavGroupInput
	if !decodeJSON(w, r, &req, 32<<10) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Slug = strings.TrimSpace(req.Slug)
	if req.Name == "" || len([]rune(req.Name)) > 60 {
		s.badRequest(w, "分组名称需在 1 到 60 个字符之间")
		return
	}
	item, err := st.CreateNavGroup(r.Context(), req.Name, req.Slug, strings.TrimSpace(req.Description), req.Collapsed)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeCreated(w, item)
}

func (s *Server) handleAdminUpdateNavGroup(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "分组 ID 无效")
		return
	}
	var req navGroupUpdate
	if !decodeJSON(w, r, &req, 32<<10) {
		return
	}
	name, slug, desc := "", "", ""
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
		if name == "" || len([]rune(name)) > 60 {
			s.badRequest(w, "分组名称需在 1 到 60 个字符之间")
			return
		}
	}
	if req.Slug != nil {
		slug = strings.TrimSpace(*req.Slug)
	}
	if req.Description != nil {
		desc = strings.TrimSpace(*req.Description)
	}
	item, err := st.UpdateNavGroup(r.Context(), id, name, slug, desc, req.Collapsed, req.Sort)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, item, nil)
}

func (s *Server) handleAdminDeleteNavGroup(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "分组 ID 无效")
		return
	}
	if err := st.DeleteNavGroup(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{"deleted": true}, nil)
}

func (s *Server) handleAdminCreateNavItem(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	var req store.NavItemInput
	if !decodeJSON(w, r, &req, 32<<10) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.URL = strings.TrimSpace(req.URL)
	if req.GroupID == 0 {
		s.badRequest(w, "请选择所属分组")
		return
	}
	if req.Name == "" || len([]rune(req.Name)) > 60 {
		s.badRequest(w, "名称需在 1 到 60 个字符之间")
		return
	}
	if !validHTTPURL(req.URL) {
		s.badRequest(w, "链接必须是 http(s) 地址或站内路径")
		return
	}
	item, err := st.CreateNavItem(r.Context(), req)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeCreated(w, item)
}

func (s *Server) handleAdminUpdateNavItem(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "链接 ID 无效")
		return
	}
	var req store.NavItemInput
	if !decodeJSON(w, r, &req, 32<<10) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.URL = strings.TrimSpace(req.URL)
	if req.Name == "" || len([]rune(req.Name)) > 60 {
		s.badRequest(w, "名称需在 1 到 60 个字符之间")
		return
	}
	if !validHTTPURL(req.URL) {
		s.badRequest(w, "链接必须是 http(s) 地址或站内路径")
		return
	}
	item, err := st.UpdateNavItem(r.Context(), id, req)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, item, nil)
}

func (s *Server) handleAdminDeleteNavItem(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "链接 ID 无效")
		return
	}
	if err := st.DeleteNavItem(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{"deleted": true}, nil)
}

func (s *Server) handleAdminReorderNav(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	var req store.NavReorder
	if !decodeJSON(w, r, &req, 64<<10) {
		return
	}
	if len(req.GroupIDs) > 500 || len(req.ItemIDs) > 2000 {
		s.badRequest(w, "排序数据过大")
		return
	}
	if err := st.ReorderNav(r.Context(), req); err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{"reordered": true}, nil)
}

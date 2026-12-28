package server

import (
	"net/http"
	"strings"

	"github.com/usxs/mote/internal/store"
)

// ---------------- Moments ----------------

func (s *Server) handleAdminListMoments(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	items, err := st.ListMoments(r.Context(), false)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, items, nil)
}

func (s *Server) handleAdminGetMoment(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "瞬间 ID 无效")
		return
	}
	item, err := st.GetMoment(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, item, nil)
}

func readMomentInput(w http.ResponseWriter, r *http.Request) (store.MomentInput, bool) {
	var in store.MomentInput
	if !decodeJSON(w, r, &in, 256<<10) {
		return in, false
	}
	in.Content = strings.TrimSpace(in.Content)
	if in.Content == "" && len(in.Images) == 0 {
		writeFail(w, http.StatusBadRequest, "empty_moment", "瞬间需要文字或图片")
		return in, false
	}
	if len([]rune(in.Content)) > 2000 {
		writeFail(w, http.StatusBadRequest, "content_too_large", "瞬间内容不能超过 2000 个字符")
		return in, false
	}
	if len(in.Images) > 9 {
		writeFail(w, http.StatusBadRequest, "too_many_images", "每条瞬间最多 9 张图片")
		return in, false
	}
	for _, img := range in.Images {
		if !validHTTPURL(img) {
			writeFail(w, http.StatusBadRequest, "invalid_image", "图片地址必须是 http(s) 或站内路径")
			return in, false
		}
	}
	if in.Status != "" && in.Status != "draft" && in.Status != "published" {
		writeFail(w, http.StatusBadRequest, "invalid_status", "状态只能是 draft 或 published")
		return in, false
	}
	return in, true
}

func (s *Server) handleAdminCreateMoment(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	in, ok := readMomentInput(w, r)
	if !ok {
		return
	}
	item, err := st.CreateMoment(r.Context(), in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.notifyMomentChange(nil, item)
	writeCreated(w, item)
}

func (s *Server) handleAdminUpdateMoment(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "瞬间 ID 无效")
		return
	}
	in, ok := readMomentInput(w, r)
	if !ok {
		return
	}
	previous, _ := st.GetMoment(r.Context(), id)
	item, err := st.UpdateMoment(r.Context(), id, in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.notifyMomentChange(previous, item)
	writeOK(w, item, nil)
}

func (s *Server) handleAdminDeleteMoment(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "瞬间 ID 无效")
		return
	}
	previous, _ := st.GetMoment(r.Context(), id)
	if err := st.DeleteMoment(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	s.notifyMomentDeleted(previous)
	writeOK(w, map[string]any{"deleted": true}, nil)
}

package comments

import (
	"net/http"
	"strings"

	"github.com/usxs/mote/internal/server/httpx"
)

// HandleAdminListComments serves GET /api/admin/comments.
func (s *Service) HandleAdminListComments(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status != "" && status != "pending" && status != "approved" && status != "spam" && status != "rejected" {
		httpx.BadRequest(w, "评论状态无效")
		return
	}
	target := strings.TrimSpace(r.URL.Query().Get("target"))
	if target != "" && target != "post" && target != "moment" {
		httpx.BadRequest(w, "评论目标无效")
		return
	}
	page := httpx.QueryInt(r, "page", 1, 1, 100000)
	limit := httpx.QueryInt(r, "limit", 20, 1, 100)
	items, meta, err := st.ListComments(r.Context(), status, target, page, limit)
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	httpx.WriteOK(w, items, map[string]any{"pagination": meta})
}

type commentReplyRequest struct {
	Content  string `json:"content"`
	ParentID *int64 `json:"parent_id"`
}

// HandleAdminCommentReply serves POST /api/admin/comments/{id}/reply.
func (s *Service) HandleAdminCommentReply(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "评论 ID 无效")
		return
	}
	comment, err := st.GetComment(r.Context(), id)
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	var req commentReplyRequest
	if !httpx.DecodeJSON(w, r, &req, 16<<10) {
		return
	}
	req.Content = strings.TrimSpace(req.Content)
	if n := len([]rune(req.Content)); n < 1 || n > 2000 {
		httpx.BadRequest(w, "回复长度需在 1 到 2000 个字符之间")
		return
	}
	cfg := s.config()
	reply, err := st.CreateOwnerReply(r.Context(), comment.PostID, comment.MomentID, &comment.ID, cfg.OwnerNickname, req.Content)
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	if target, err := s.targetFor(r.Context(), comment); err == nil {
		s.notifyApproved(reply, target)
		s.dispatch("comment.replied", reply, target)
	}
	httpx.WriteCreated(w, reply)
}

// HandleAdminMomentComments serves GET /api/admin/moments/{id}/comments.
func (s *Service) HandleAdminMomentComments(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "瞬间 ID 无效")
		return
	}
	items, err := st.ListMomentComments(r.Context(), id, false)
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	httpx.WriteOK(w, items, nil)
}

// HandleAdminMomentReply serves POST /api/admin/moments/{id}/comments.
func (s *Service) HandleAdminMomentReply(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "瞬间 ID 无效")
		return
	}
	moment, err := st.GetMoment(r.Context(), id)
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	var req commentReplyRequest
	if !httpx.DecodeJSON(w, r, &req, 16<<10) {
		return
	}
	req.Content = strings.TrimSpace(req.Content)
	if n := len([]rune(req.Content)); n < 1 || n > 2000 {
		httpx.BadRequest(w, "回复长度需在 1 到 2000 个字符之间")
		return
	}
	if req.ParentID != nil {
		parent, err := st.GetComment(r.Context(), *req.ParentID)
		if err != nil || parent.MomentID != moment.ID {
			httpx.BadRequest(w, "回复的留言不存在")
			return
		}
	}
	cfg := s.config()
	reply, err := st.CreateOwnerReply(r.Context(), 0, moment.ID, req.ParentID, cfg.OwnerNickname, req.Content)
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	target, _ := s.targetFor(r.Context(), reply)
	s.notifyApproved(reply, target)
	s.dispatch("comment.replied", reply, target)
	httpx.WriteCreated(w, reply)
}

type commentStatusRequest struct {
	Status string `json:"status"`
}

// HandleAdminUpdateComment serves PUT /api/admin/comments/{id}.
func (s *Service) HandleAdminUpdateComment(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "评论 ID 无效")
		return
	}
	var req commentStatusRequest
	if !httpx.DecodeJSON(w, r, &req, 8<<10) {
		return
	}
	req.Status = strings.ToLower(strings.TrimSpace(req.Status))
	switch req.Status {
	case "pending", "approved", "spam", "rejected":
	default:
		httpx.BadRequest(w, "评论状态无效")
		return
	}
	before, _ := st.GetComment(r.Context(), id)
	if err := st.UpdateCommentStatus(r.Context(), id, req.Status); err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	if req.Status == "approved" && before != nil && before.Status != "approved" {
		if target, err := s.targetFor(r.Context(), before); err == nil {
			s.notifyApproved(before, target)
			before.Status = "approved"
			s.dispatch("comment.approved", before, target)
		}
	}
	httpx.WriteOK(w, map[string]any{"updated": true, "status": req.Status}, nil)
}

// HandleAdminDeleteComment serves DELETE /api/admin/comments/{id}.
func (s *Service) HandleAdminDeleteComment(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "评论 ID 无效")
		return
	}
	if err := st.DeleteComment(r.Context(), id); err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	httpx.WriteOK(w, map[string]any{"deleted": true}, nil)
}

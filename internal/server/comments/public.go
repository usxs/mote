package comments

import (
	"net/http"
	"net/mail"
	"strings"

	"github.com/usxs/mote/internal/server/httpx"
	"github.com/usxs/mote/internal/store"
)

// PublicComment is the public representation of a comment.
type PublicComment struct {
	ID        int64  `json:"id"`
	PostID    int64  `json:"post_id,omitempty"`
	MomentID  int64  `json:"moment_id,omitempty"`
	ParentID  *int64 `json:"parent_id"`
	Name      string `json:"name"`
	Content   string `json:"content"`
	IsOwner   bool   `json:"is_owner"`
	CreatedAt int64  `json:"created_at"`
}

// HandlePublicComments serves GET /api/v1/posts/{slug}/comments.
func (s *Service) HandlePublicComments(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	post, err := st.GetPost(r.Context(), strings.TrimSpace(r.PathValue("slug")), true)
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	if post.Encrypted {
		httpx.WriteFail(w, http.StatusForbidden, "post_locked", "文章已加密，解锁后才能评论")
		return
	}
	comments, err := st.ListPostComments(r.Context(), post.ID)
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	out := make([]PublicComment, 0, len(comments))
	for _, c := range comments {
		out = append(out, PublicComment{ID: c.ID, PostID: c.PostID, MomentID: c.MomentID, ParentID: c.ParentID, Name: c.Name, Content: c.Content, IsOwner: c.IsOwner, CreatedAt: c.CreatedAt})
	}
	cfg := s.config()
	kind, sitekey := s.captchaMeta()
	meta := map[string]any{
		"comments_enabled":    cfg.CommentsEnabled && post.AllowComments,
		"moderation_required": cfg.CommentsModeration,
		"captcha_enabled":     cfg.CommentsCaptcha && cfg.CommentsEnabled && post.AllowComments,
		"captcha_type":        kind,
	}
	if sitekey != "" {
		meta["captcha_sitekey"] = sitekey
	}
	httpx.WriteOK(w, out, meta)
}

// HandlePublicCommentCreate serves POST /api/v1/posts/{slug}/comments.
func (s *Service) HandlePublicCommentCreate(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	cfg := s.config()
	if !cfg.CommentsEnabled {
		writeForbidden(w, "comments_disabled")
		return
	}
	post, err := st.GetPost(r.Context(), strings.TrimSpace(r.PathValue("slug")), true)
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	if !post.AllowComments || post.Encrypted {
		writeForbidden(w, "comments_disabled")
		return
	}
	ip := s.clientIP(r)
	if !s.allowRate("comment:" + ip) {
		httpx.WriteFail(w, http.StatusTooManyRequests, "rate_limited", "留言太频繁，请稍后再试")
		return
	}
	var req Submission
	if !httpx.DecodeJSON(w, r, &req, 16<<10) {
		return
	}
	if strings.TrimSpace(req.Website) != "" {
		// Silently accept bots into a dead end.
		httpx.WriteCreated(w, map[string]any{"status": "pending", "message": "留言已提交，等待审核。"})
		return
	}
	if cfg.CommentsCaptcha {
		if status, code, message := s.verifyCaptcha(r.Context(), req.CaptchaFields); status != 0 {
			httpx.WriteFail(w, status, code, message)
			return
		}
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Content = strings.TrimSpace(req.Content)
	if n := len([]rune(req.Name)); n < 1 || n > 40 {
		httpx.BadRequest(w, "昵称长度需在 1 到 40 个字符之间")
		return
	}
	if NicknameBlocked(req.Name, cfg) {
		httpx.BadRequest(w, "该昵称不可用，请换一个")
		return
	}
	if n := len([]rune(req.Content)); n < 2 || n > 2000 {
		httpx.BadRequest(w, "留言长度需在 2 到 2000 个字符之间")
		return
	}
	if req.Email != "" {
		if len(req.Email) > 160 {
			httpx.BadRequest(w, "邮箱地址过长")
			return
		}
		if _, err := mail.ParseAddress(req.Email); err != nil {
			httpx.BadRequest(w, "邮箱格式不正确")
			return
		}
	}
	if code, msg, ok := ValidateSpam(cfg, req); !ok {
		status := http.StatusBadRequest
		if code == "rate_limited" {
			status = http.StatusTooManyRequests
		}
		httpx.WriteFail(w, status, code, msg)
		return
	}
	if req.ParentID != nil {
		parent, err := st.GetComment(r.Context(), *req.ParentID)
		if err != nil || parent.PostID != post.ID || parent.Status != "approved" {
			httpx.BadRequest(w, "回复的留言不存在")
			return
		}
	}
	comment, err := st.CreateComment(r.Context(), post.ID, store.CommentInput{
		Name: req.Name, Email: req.Email, Content: req.Content, ParentID: req.ParentID,
	}, ip, truncateText(r.UserAgent(), 180))
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	if !cfg.CommentsModeration {
		if err := st.UpdateCommentStatus(r.Context(), comment.ID, "approved"); err == nil {
			comment.Status = "approved"
		}
	}
	target, _ := s.targetFor(r.Context(), comment)
	s.notifyNew(comment, target)
	s.dispatch("comment.created", comment, target)
	if comment.Status == "approved" {
		s.notifyApproved(comment, target)
		s.dispatch("comment.approved", comment, target)
	}
	message := "留言已提交，等待审核。"
	if comment.Status == "approved" {
		message = "留言已发布。"
	}
	httpx.WriteCreated(w, map[string]any{"status": comment.Status, "message": message})
}

// HandlePublicMomentComments serves GET /api/v1/moments/{id}/comments.
func (s *Service) HandlePublicMomentComments(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "瞬间 ID 无效")
		return
	}
	moment, err := st.GetPublicMoment(r.Context(), id)
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	if moment.Status != "published" || moment.Hidden {
		httpx.WriteFail(w, http.StatusNotFound, "not_found", "记录不存在")
		return
	}
	comments, err := st.ListMomentComments(r.Context(), id, true)
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	out := make([]PublicComment, 0, len(comments))
	for _, c := range comments {
		out = append(out, PublicComment{ID: c.ID, MomentID: c.MomentID, ParentID: c.ParentID, Name: c.Name, Content: c.Content, IsOwner: c.IsOwner, CreatedAt: c.CreatedAt})
	}
	cfg := s.config()
	kind, sitekey := s.captchaMeta()
	meta := map[string]any{
		"comments_enabled":         cfg.CommentsEnabled,
		"moments_comments_enabled": cfg.MomentsCommentsEnabled,
		"moderation_required":      cfg.CommentsModeration,
		"captcha_enabled":          cfg.CommentsCaptcha && cfg.MomentsCommentsEnabled,
		"captcha_type":             kind,
	}
	if sitekey != "" {
		meta["captcha_sitekey"] = sitekey
	}
	httpx.WriteOK(w, out, meta)
}

// HandlePublicMomentCommentCreate serves POST /api/v1/moments/{id}/comments.
func (s *Service) HandlePublicMomentCommentCreate(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	cfg := s.config()
	// Moment comments are gated by their own switch only; the site-wide switch
	// governs post comments.
	if !cfg.MomentsCommentsEnabled {
		writeForbidden(w, "comments_disabled")
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "瞬间 ID 无效")
		return
	}
	moment, err := st.GetPublicMoment(r.Context(), id)
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	if moment.Status != "published" || moment.Hidden {
		httpx.WriteFail(w, http.StatusNotFound, "not_found", "记录不存在")
		return
	}
	ip := s.clientIP(r)
	if !s.allowRate("moment-comment:" + ip) {
		httpx.WriteFail(w, http.StatusTooManyRequests, "rate_limited", "留言太频繁，请稍后再试")
		return
	}
	var req Submission
	if !httpx.DecodeJSON(w, r, &req, 16<<10) {
		return
	}
	if strings.TrimSpace(req.Website) != "" {
		httpx.WriteCreated(w, map[string]any{"status": "pending", "message": "留言已提交，等待审核。"})
		return
	}
	if cfg.CommentsCaptcha {
		if status, code, message := s.verifyCaptcha(r.Context(), req.CaptchaFields); status != 0 {
			httpx.WriteFail(w, status, code, message)
			return
		}
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Content = strings.TrimSpace(req.Content)
	if n := len([]rune(req.Name)); n < 1 || n > 40 {
		httpx.BadRequest(w, "昵称长度需在 1 到 40 个字符之间")
		return
	}
	if NicknameBlocked(req.Name, cfg) {
		httpx.BadRequest(w, "该昵称不可用，请换一个")
		return
	}
	if n := len([]rune(req.Content)); n < 2 || n > 2000 {
		httpx.BadRequest(w, "留言长度需在 2 到 2000 个字符之间")
		return
	}
	if req.Email != "" {
		if len(req.Email) > 160 {
			httpx.BadRequest(w, "邮箱地址过长")
			return
		}
		if _, err := mail.ParseAddress(req.Email); err != nil {
			httpx.BadRequest(w, "邮箱格式不正确")
			return
		}
	}
	if code, msg, ok := ValidateSpam(cfg, req); !ok {
		status := http.StatusBadRequest
		if code == "rate_limited" {
			status = http.StatusTooManyRequests
		}
		httpx.WriteFail(w, status, code, msg)
		return
	}
	if req.ParentID != nil {
		parent, err := st.GetComment(r.Context(), *req.ParentID)
		if err != nil || parent.MomentID != moment.ID || parent.Status != "approved" {
			httpx.BadRequest(w, "回复的留言不存在")
			return
		}
	}
	comment, err := st.CreateMomentComment(r.Context(), moment.ID, store.CommentInput{
		Name: req.Name, Email: req.Email, Content: req.Content, ParentID: req.ParentID,
	}, ip, truncateText(r.UserAgent(), 180))
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	if !cfg.CommentsModeration {
		if err := st.UpdateCommentStatus(r.Context(), comment.ID, "approved"); err == nil {
			comment.Status = "approved"
		}
	}
	target, _ := s.targetFor(r.Context(), comment)
	s.notifyNew(comment, target)
	s.dispatch("comment.created", comment, target)
	if comment.Status == "approved" {
		s.notifyApproved(comment, target)
		s.dispatch("comment.approved", comment, target)
	}
	message := "留言已提交，等待审核。"
	if comment.Status == "approved" {
		message = "留言已发布。"
	}
	httpx.WriteCreated(w, map[string]any{"status": comment.Status, "message": message})
}

package server

import (
	"net/http"
)

// ---------------- Moments / pages ----------------

func (s *Server) handlePublicMoments(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	items, err := st.ListMoments(r.Context(), true)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	liked, err := st.LikedMomentIDs(r.Context(), s.likeVisitor(w, r))
	if err == nil {
		for i := range items {
			items[i].Liked = liked[items[i].ID]
		}
	}
	sc, _ := s.siteSettings()
	kind, sitekey := sc.captchaMeta()
	meta := map[string]any{
		"comments_enabled":         sc.CommentsEnabled,
		"moments_comments_enabled": sc.MomentsCommentsEnabled,
		"moderation_required":      sc.CommentsModeration,
		"captcha_enabled":          sc.CommentsCaptcha && sc.MomentsCommentsEnabled,
		"captcha_type":             kind,
	}
	if sitekey != "" {
		meta["captcha_sitekey"] = sitekey
	}
	writeOK(w, items, meta)
}

func (s *Server) handlePublicMomentLike(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "瞬间 ID 无效")
		return
	}
	moment, err := st.GetPublicMoment(r.Context(), id)
	if err != nil {
		notFoundOrStore(w, err)
		return
	}
	if moment.Status != "published" {
		writeFail(w, http.StatusNotFound, "not_found", "记录不存在")
		return
	}
	if !s.likeLimiter.allow("like:" + clientIP(r)) {
		writeFail(w, http.StatusTooManyRequests, "rate_limited", "操作太频繁，请稍后再试")
		return
	}
	liked, count, err := st.ToggleMomentLike(r.Context(), id, s.likeVisitor(w, r))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{"liked": liked, "like_count": count}, nil)
}

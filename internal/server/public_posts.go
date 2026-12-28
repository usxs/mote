package server

import (
	"errors"
	"net/http"
	"strings"

	"github.com/usxs/mote/internal/markdown"
	"github.com/usxs/mote/internal/store"
)

// ---------------- Posts ----------------

// redactPublicPost removes every piece of author-supplied plaintext from an
// encrypted post before it appears in any public representation (API lists,
// detail, RSS, snapshot and SSR cards).
func redactPublicPost(post *store.Post) {
	if post == nil || !post.Encrypted {
		return
	}
	post.Content = ""
	post.ContentHTML = ""
	post.Excerpt = ""
	post.Locked = true
}

func (s *Server) handlePublicPosts(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	sc, _ := s.siteSettings()
	page := queryInt(r, "page", 1, 1, 100000)
	limit := queryInt(r, "limit", sc.PostsPerPage, 1, 50)
	opt := store.ListOptions{
		Page: page, Limit: limit,
		Query:    strings.TrimSpace(r.URL.Query().Get("q")),
		Category: strings.TrimSpace(r.URL.Query().Get("category")),
		Tag:      strings.TrimSpace(r.URL.Query().Get("tag")),
		Tags:     parseTagQuery(r.URL.Query().Get("tags")),
	}
	posts, meta, err := st.ListPosts(r.Context(), opt, true)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	for i := range posts {
		applyDefaultCover(&posts[i], sc)
		redactPublicPost(&posts[i])
	}
	writeOK(w, posts, map[string]any{"pagination": meta, "filters": map[string]string{
		"category": opt.Category, "tag": opt.Tag, "tags": strings.Join(opt.Tags, ","), "q": opt.Query,
	}})
}

func (s *Server) handlePublicPost(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	slug := strings.TrimSpace(r.PathValue("slug"))
	post, err := st.GetPost(r.Context(), slug, true)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeFail(w, http.StatusNotFound, "not_found", "文章不存在")
			return
		}
		writeStoreError(w, err)
		return
	}
	st.IncrementPostViews(r.Context(), post.ID)
	post.Views++
	comments, err := st.CountApprovedComments(r.Context(), post.ID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	sc, _ := s.siteSettings()
	applyDefaultCover(post, sc)
	locked := post.Encrypted
	redactPublicPost(post)
	writeOK(w, post, map[string]any{
		"comments_count":   comments,
		"comments_enabled": sc.CommentsEnabled && post.AllowComments && !locked,
	})
}

// handlePublicPostUnlock decrypts a password-protected post for one response.
// The password is never stored or echoed.
func (s *Server) handlePublicPostUnlock(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	ip := clientIP(r)
	if !s.unlockLimiter.allow("unlock:" + ip) {
		writeFail(w, http.StatusTooManyRequests, "rate_limited", "尝试过于频繁，请稍后再试")
		return
	}
	post, err := st.GetPost(r.Context(), strings.TrimSpace(r.PathValue("slug")), true)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeFail(w, http.StatusNotFound, "not_found", "文章不存在")
			return
		}
		writeStoreError(w, err)
		return
	}
	if !post.Encrypted {
		writeFail(w, http.StatusBadRequest, "not_encrypted", "文章未加密")
		return
	}
	var in struct {
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &in, 64<<10) {
		return
	}
	content, err := post.Decrypt(in.Password)
	if err != nil {
		if errors.Is(err, store.ErrWrongPassword) {
			writeFail(w, http.StatusForbidden, "wrong_password", "口令错误")
			return
		}
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{
		"content":      content,
		"content_html": markdown.Render(content),
	}, nil)
}

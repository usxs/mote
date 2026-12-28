package server

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/usxs/mote/internal/markdown"
	"github.com/usxs/mote/internal/store"
	"github.com/usxs/mote/internal/textutil"
)

// ---------------- Posts ----------------

func (s *Server) handleAdminListPosts(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	opt := store.ListOptions{
		Page:     queryInt(r, "page", 1, 1, 100000),
		Limit:    queryInt(r, "limit", 20, 1, 100),
		Query:    strings.TrimSpace(r.URL.Query().Get("q")),
		Status:   strings.TrimSpace(r.URL.Query().Get("status")),
		Category: strings.TrimSpace(r.URL.Query().Get("category")),
		Tag:      strings.TrimSpace(r.URL.Query().Get("tag")),
	}
	posts, meta, err := st.ListPosts(r.Context(), opt, false)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, posts, map[string]any{"pagination": meta})
}

func (s *Server) handleAdminGetPost(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "文章 ID 无效")
		return
	}
	post, err := st.GetPostByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, post, nil)
}

func (s *Server) handleAdminCreatePost(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	in, ok := readPostInput(w, r)
	if !ok {
		return
	}
	s.applySlugStrategy(&in)
	post, err := st.CreatePost(r.Context(), in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.notifyPostChange(nil, post)
	writeCreated(w, post)
}

// applySlugStrategy fills an empty slug according to the site setting. An
// explicitly supplied slug always wins, so existing links stay stable.
func (s *Server) applySlugStrategy(in *store.PostInput) {
	if in == nil || strings.TrimSpace(in.Slug) != "" {
		return
	}
	sc, _ := s.siteSettings()
	switch sc.SlugStrategy {
	case "date":
		loc := time.Local
		if tz, err := time.LoadLocation(sc.Timezone); err == nil {
			loc = tz
		}
		base := textutil.Slugify(in.Title)
		if base == "" {
			base = "post"
		}
		in.Slug = time.Now().In(loc).Format("20060102") + "-" + base
	case "random":
		buf := make([]byte, 4)
		if _, err := rand.Read(buf); err != nil {
			in.Slug = "post-" + time.Now().Format("20060102150405")
			return
		}
		in.Slug = "post-" + hex.EncodeToString(buf)
	}
}

func (s *Server) handleAdminUnlockPost(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "文章 ID 无效")
		return
	}
	var in struct {
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &in, 64<<10) {
		return
	}
	post, err := st.GetPostByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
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
	writeOK(w, map[string]any{"content": content}, nil)
}

func (s *Server) handleAdminUpdatePost(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "文章 ID 无效")
		return
	}
	in, ok := readPostInput(w, r)
	if !ok {
		return
	}
	previous, _ := st.GetPostByID(r.Context(), id)
	post, err := st.UpdatePost(r.Context(), id, in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.notifyPostChange(previous, post)
	writeOK(w, post, nil)
}

func (s *Server) handleAdminDeletePost(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "文章 ID 无效")
		return
	}
	previous, _ := st.GetPostByID(r.Context(), id)
	if err := st.DeletePost(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	s.notifyPostDeleted(previous)
	writeOK(w, map[string]any{"deleted": true}, nil)
}

// handleAdminPreviewPost renders Markdown for the editor preview without
// saving anything. It uses the same renderer as published content so the
// preview and the public page stay in sync.
func (s *Server) handleAdminPreviewPost(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Content string `json:"content"`
	}
	if !decodeJSON(w, r, &in, 1<<20) {
		return
	}
	writeOK(w, map[string]string{"html": markdown.Render(in.Content)}, nil)
}

func readPostInput(w http.ResponseWriter, r *http.Request) (store.PostInput, bool) {
	var in store.PostInput
	if !decodeJSON(w, r, &in, 1<<20) {
		return in, false
	}
	in.Title = strings.TrimSpace(in.Title)
	in.Slug = strings.TrimSpace(in.Slug)
	in.Excerpt = strings.TrimSpace(in.Excerpt)
	in.Cover = strings.TrimSpace(in.Cover)
	in.EncHint = strings.TrimSpace(in.EncHint)
	if in.Title == "" {
		writeFail(w, http.StatusBadRequest, "invalid_title", "请填写文章标题")
		return in, false
	}
	if n := len([]rune(in.Title)); n > 200 {
		writeFail(w, http.StatusBadRequest, "invalid_title", "标题不能超过 200 个字符")
		return in, false
	}
	if len(in.Content) > 512*1024 {
		writeFail(w, http.StatusBadRequest, "content_too_large", "文章内容不能超过 512KB")
		return in, false
	}
	if n := len([]rune(in.Excerpt)); n > 500 {
		writeFail(w, http.StatusBadRequest, "invalid_excerpt", "摘要不能超过 500 个字符")
		return in, false
	}
	if len(in.Tags) > 20 {
		writeFail(w, http.StatusBadRequest, "too_many_tags", "最多设置 20 个标签")
		return in, false
	}
	if n := len([]rune(in.EncHint)); n > 120 {
		writeFail(w, http.StatusBadRequest, "invalid_enc_hint", "加密提示不能超过 120 个字符")
		return in, false
	}
	if len(in.EncPassword) > 200 {
		writeFail(w, http.StatusBadRequest, "invalid_password", "访问口令不能超过 200 个字符")
		return in, false
	}
	if in.Cover != "" && !validHTTPURL(in.Cover) {
		writeFail(w, http.StatusBadRequest, "invalid_cover", "封面地址必须是 http(s) 或站内路径")
		return in, false
	}
	if in.Status != "" && in.Status != "draft" && in.Status != "published" {
		writeFail(w, http.StatusBadRequest, "invalid_status", "文章状态只能是 draft 或 published")
		return in, false
	}
	if len([]rune(in.Slug)) > 120 {
		writeFail(w, http.StatusBadRequest, "invalid_slug", "短链接不能超过 120 个字符")
		return in, false
	}
	return in, true
}

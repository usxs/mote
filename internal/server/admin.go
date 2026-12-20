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

// ---------------- Dashboard ----------------

func (s *Server) handleAdminStats(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	stats, err := st.Stats(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	payload := map[string]any{"stats": stats, "version": versionPayload(), "system": s.systemInfo()}
	if s.updater != nil && s.updater.Enabled() {
		payload["update"] = s.updater.State(r.Context())
	}
	writeOK(w, payload, nil)
}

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

// ---------------- Comments ----------------

func (s *Server) handleAdminListComments(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status != "" && status != "pending" && status != "approved" && status != "spam" && status != "rejected" {
		s.badRequest(w, "评论状态无效")
		return
	}
	target := strings.TrimSpace(r.URL.Query().Get("target"))
	if target != "" && target != "post" && target != "moment" {
		s.badRequest(w, "评论目标无效")
		return
	}
	page := queryInt(r, "page", 1, 1, 100000)
	limit := queryInt(r, "limit", 20, 1, 100)
	items, meta, err := st.ListComments(r.Context(), status, target, page, limit)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, items, map[string]any{"pagination": meta})
}

type commentReplyRequest struct {
	Content  string `json:"content"`
	ParentID *int64 `json:"parent_id"`
}

func (s *Server) handleAdminCommentReply(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "评论 ID 无效")
		return
	}
	comment, err := st.GetComment(r.Context(), id)
	if err != nil {
		notFoundOrStore(w, err)
		return
	}
	var req commentReplyRequest
	if !decodeJSON(w, r, &req, 16<<10) {
		return
	}
	req.Content = strings.TrimSpace(req.Content)
	if n := len([]rune(req.Content)); n < 1 || n > 2000 {
		s.badRequest(w, "回复长度需在 1 到 2000 个字符之间")
		return
	}
	sc, _ := s.siteSettings()
	reply, err := st.CreateOwnerReply(r.Context(), comment.PostID, comment.MomentID, &comment.ID, sc.OwnerNickname, req.Content)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if target, err := s.commentNotifyTargetFor(r.Context(), comment); err == nil {
		s.notifyCommentApproved(reply, target)
		s.dispatchCommentEvent("comment.replied", reply, target)
	}
	writeCreated(w, reply)
}

func (s *Server) handleAdminMomentComments(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "瞬间 ID 无效")
		return
	}
	items, err := st.ListMomentComments(r.Context(), id, false)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, items, nil)
}

func (s *Server) handleAdminMomentReply(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "瞬间 ID 无效")
		return
	}
	moment, err := st.GetMoment(r.Context(), id)
	if err != nil {
		notFoundOrStore(w, err)
		return
	}
	var req commentReplyRequest
	if !decodeJSON(w, r, &req, 16<<10) {
		return
	}
	req.Content = strings.TrimSpace(req.Content)
	if n := len([]rune(req.Content)); n < 1 || n > 2000 {
		s.badRequest(w, "回复长度需在 1 到 2000 个字符之间")
		return
	}
	if req.ParentID != nil {
		parent, err := st.GetComment(r.Context(), *req.ParentID)
		if err != nil || parent.MomentID != moment.ID {
			s.badRequest(w, "回复的留言不存在")
			return
		}
	}
	sc, _ := s.siteSettings()
	reply, err := st.CreateOwnerReply(r.Context(), 0, moment.ID, req.ParentID, sc.OwnerNickname, req.Content)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	target := commentNotifyTarget{Kind: "moment", Title: momentNotificationTitle(moment), URL: s.momentURL(moment.ID)}
	s.notifyCommentApproved(reply, target)
	s.dispatchCommentEvent("comment.replied", reply, target)
	writeCreated(w, reply)
}

type commentStatusRequest struct {
	Status string `json:"status"`
}

func (s *Server) handleAdminUpdateComment(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "评论 ID 无效")
		return
	}
	var req commentStatusRequest
	if !decodeJSON(w, r, &req, 8<<10) {
		return
	}
	req.Status = strings.ToLower(strings.TrimSpace(req.Status))
	switch req.Status {
	case "pending", "approved", "spam", "rejected":
	default:
		s.badRequest(w, "评论状态无效")
		return
	}
	before, _ := st.GetComment(r.Context(), id)
	if err := st.UpdateCommentStatus(r.Context(), id, req.Status); err != nil {
		writeStoreError(w, err)
		return
	}
	if req.Status == "approved" && before != nil && before.Status != "approved" {
		if target, err := s.commentNotifyTargetFor(r.Context(), before); err == nil {
			s.notifyCommentApproved(before, target)
			before.Status = "approved"
			s.dispatchCommentEvent("comment.approved", before, target)
		}
	}
	writeOK(w, map[string]any{"updated": true, "status": req.Status}, nil)
}

func (s *Server) handleAdminDeleteComment(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "评论 ID 无效")
		return
	}
	if err := st.DeleteComment(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{"deleted": true}, nil)
}

// notFoundOrStore maps ErrNotFound to a 404 response.
func notFoundOrStore(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeFail(w, http.StatusNotFound, "not_found", "记录不存在")
		return
	}
	writeStoreError(w, err)
}

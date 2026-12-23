package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/usxs/mote/internal/markdown"
	"github.com/usxs/mote/internal/store"
	"github.com/usxs/mote/internal/textutil"
)

// ---------------- Site / metadata ----------------

func (s *Server) handlePublicSite(w http.ResponseWriter, r *http.Request) {
	payload, err := s.publicSitePayload(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, payload, nil)
}

// publicSitePayload is shared by /api/v1/site and the offline snapshot.
func (s *Server) publicSitePayload(ctx context.Context) (map[string]any, error) {
	sc, err := s.siteSettings()
	if err != nil {
		return nil, err
	}
	// Never expose security lists or integration credentials through the public
	// site payload.
	publicSite := sc
	if !s.moduleEnabled("newsletter") {
		publicSite.NewsletterFormEnabled = false
	}
	publicSite.BlockedIPs = ""
	publicSite.Stats = StatsConfig{}
	publicSite.TurnstileSecretKey = ""
	payload := map[string]any{
		"site":        publicSite,
		"menu":        s.visibleMenu(),
		"modules":     s.modulesPayload(),
		"version":     versionPayload(),
		"initialized": s.configSnapshot().Initialized,
	}
	if st := s.db(); st != nil {
		if stats, err := st.Stats(ctx); err == nil {
			payload["counts"] = map[string]any{
				"posts": stats.Posts, "moments": stats.Moments, "pages": stats.Pages,
				"categories": stats.Categories, "tags": stats.Tags,
			}
		}
	}
	return payload, nil
}

// ---------------- Posts ----------------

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
	if locked {
		post.Content = ""
		post.ContentHTML = ""
		post.Excerpt = ""
		post.Locked = true
	}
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

// ---------------- Comments ----------------

type publicComment struct {
	ID        int64  `json:"id"`
	PostID    int64  `json:"post_id,omitempty"`
	MomentID  int64  `json:"moment_id,omitempty"`
	ParentID  *int64 `json:"parent_id"`
	Name      string `json:"name"`
	Content   string `json:"content"`
	IsOwner   bool   `json:"is_owner"`
	CreatedAt int64  `json:"created_at"`
}

func (s *Server) handlePublicComments(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	post, err := st.GetPost(r.Context(), strings.TrimSpace(r.PathValue("slug")), true)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if post.Encrypted {
		writeFail(w, http.StatusForbidden, "post_locked", "文章已加密，解锁后才能评论")
		return
	}
	comments, err := st.ListPostComments(r.Context(), post.ID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	out := make([]publicComment, 0, len(comments))
	for _, c := range comments {
		out = append(out, publicComment{ID: c.ID, PostID: c.PostID, MomentID: c.MomentID, ParentID: c.ParentID, Name: c.Name, Content: c.Content, IsOwner: c.IsOwner, CreatedAt: c.CreatedAt})
	}
	sc, _ := s.siteSettings()
	kind, sitekey := sc.captchaMeta()
	meta := map[string]any{
		"comments_enabled":    sc.CommentsEnabled && post.AllowComments,
		"moderation_required": sc.CommentsModeration,
		"captcha_enabled":     sc.CommentsCaptcha && sc.CommentsEnabled && post.AllowComments,
		"captcha_type":        kind,
	}
	if sitekey != "" {
		meta["captcha_sitekey"] = sitekey
	}
	writeOK(w, out, meta)
}

type commentSubmission struct {
	Name      string `json:"name"`
	Email     string `json:"email"`
	Content   string `json:"content"`
	ParentID  *int64 `json:"parent_id"`
	Website   string `json:"website"`    // honeypot, must stay empty
	StartedAt int64  `json:"started_at"` // unix seconds when the form was rendered
	captchaFields
}

var commentLinkPattern = regexp.MustCompile(`(?i)(?:https?://|www\.)[^\s<>"']+`)

// allowCommentRate applies configurable per-IP comment rate limits.
func (s *Server) allowCommentRate(sc SiteConfig, key string) bool {
	perMinute, burst := float64(sc.CommentRateLimit), float64(sc.CommentRateBurst)
	if perMinute < 1 {
		perMinute = 20
	}
	if burst < 1 {
		burst = 5
	}
	s.commentLimitMu.Lock()
	defer s.commentLimitMu.Unlock()
	if s.commentLimiter == nil || s.commentLimitPerMin != perMinute || s.commentLimitBurst != burst {
		s.commentLimiter = newRateLimiter(perMinute, burst)
		s.commentLimitPerMin, s.commentLimitBurst = perMinute, burst
	}
	return s.commentLimiter.allow(key)
}

// validateCommentSpam enforces min-fill time, blocked keywords/regex and link count.
func validateCommentSpam(sc SiteConfig, req commentSubmission) (string, string, bool) {
	if sc.CommentMinSeconds > 0 && req.StartedAt > 0 {
		elapsed := time.Now().Unix() - req.StartedAt
		if elapsed >= 0 && elapsed < int64(sc.CommentMinSeconds) {
			return "rate_limited", "提交过快，请稍后再试", false
		}
	}
	content := strings.ToLower(strings.TrimSpace(req.Content))
	for _, raw := range strings.FieldsFunc(sc.CommentKeywords, func(r rune) bool {
		return r == '\n' || r == '\r' || r == ',' || r == '，' || r == ';' || r == '；'
	}) {
		rule := strings.TrimSpace(raw)
		if rule == "" {
			continue
		}
		if strings.HasPrefix(strings.ToLower(rule), "re:") {
			re, err := regexp.Compile("(?i)" + strings.TrimSpace(rule[3:]))
			if err == nil && re.MatchString(content) {
				return "blocked_content", "评论包含不允许的内容", false
			}
			continue
		}
		if strings.Contains(content, strings.ToLower(rule)) {
			return "blocked_content", "评论包含不允许的内容", false
		}
	}
	if sc.CommentMaxLinks > 0 {
		links := len(commentLinkPattern.FindAllStringIndex(content, -1))
		if links > sc.CommentMaxLinks {
			return "too_many_links", "评论中的链接数量过多", false
		}
	}
	return "", "", true
}

func (s *Server) handlePublicCommentCreate(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	sc, _ := s.siteSettings()
	if !sc.CommentsEnabled {
		s.forbidden(w, "comments_disabled")
		return
	}
	post, err := st.GetPost(r.Context(), strings.TrimSpace(r.PathValue("slug")), true)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if !post.AllowComments || post.Encrypted {
		s.forbidden(w, "comments_disabled")
		return
	}
	ip := clientIP(r)
	if !s.allowCommentRate(sc, "comment:"+ip) {
		writeFail(w, http.StatusTooManyRequests, "rate_limited", "留言太频繁，请稍后再试")
		return
	}
	var req commentSubmission
	if !decodeJSON(w, r, &req, 16<<10) {
		return
	}
	if strings.TrimSpace(req.Website) != "" {
		// Silently accept bots into a dead end.
		writeCreated(w, map[string]any{"status": "pending", "message": "留言已提交，等待审核。"})
		return
	}
	if sc.CommentsCaptcha {
		if status, code, message := s.verifyPublicCaptcha(r.Context(), sc, req.captchaFields); status != 0 {
			writeFail(w, status, code, message)
			return
		}
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Content = strings.TrimSpace(req.Content)
	if n := len([]rune(req.Name)); n < 1 || n > 40 {
		s.badRequest(w, "昵称长度需在 1 到 40 个字符之间")
		return
	}
	if nicknameBlocked(req.Name, sc) {
		s.badRequest(w, "该昵称不可用，请换一个")
		return
	}
	if n := len([]rune(req.Content)); n < 2 || n > 2000 {
		s.badRequest(w, "留言长度需在 2 到 2000 个字符之间")
		return
	}
	if req.Email != "" {
		if len(req.Email) > 160 {
			s.badRequest(w, "邮箱地址过长")
			return
		}
		if _, err := mail.ParseAddress(req.Email); err != nil {
			s.badRequest(w, "邮箱格式不正确")
			return
		}
	}
	if code, msg, ok := validateCommentSpam(sc, req); !ok {
		status := http.StatusBadRequest
		if code == "rate_limited" {
			status = http.StatusTooManyRequests
		}
		writeFail(w, status, code, msg)
		return
	}
	if req.ParentID != nil {
		parent, err := st.GetComment(r.Context(), *req.ParentID)
		if err != nil || parent.PostID != post.ID || parent.Status != "approved" {
			s.badRequest(w, "回复的留言不存在")
			return
		}
	}
	comment, err := st.CreateComment(r.Context(), post.ID, store.CommentInput{
		Name: req.Name, Email: req.Email, Content: req.Content, ParentID: req.ParentID,
	}, ip, textTruncate(r.UserAgent(), 180))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if !sc.CommentsModeration {
		if err := st.UpdateCommentStatus(r.Context(), comment.ID, "approved"); err == nil {
			comment.Status = "approved"
		}
	}
	target := commentNotifyTarget{Kind: "post", Title: post.Title, URL: s.postURL(post.Slug)}
	s.notifyNewComment(comment, target)
	s.dispatchCommentEvent("comment.created", comment, target)
	if comment.Status == "approved" {
		s.notifyCommentApproved(comment, target)
		s.dispatchCommentEvent("comment.approved", comment, target)
	}
	message := "留言已提交，等待审核。"
	if comment.Status == "approved" {
		message = "留言已发布。"
	}
	writeCreated(w, map[string]any{"status": comment.Status, "message": message})
}

// ---------------- Taxonomy ----------------

func (s *Server) handlePublicCategories(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	items, err := st.ListCategories(r.Context(), true)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, items, nil)
}

func (s *Server) handlePublicTags(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	items, err := st.ListTags(r.Context(), true)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, items, nil)
}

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
	moment, err := st.GetMoment(r.Context(), id)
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

func (s *Server) handlePublicMomentComments(w http.ResponseWriter, r *http.Request) {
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
	if moment.Status != "published" {
		writeFail(w, http.StatusNotFound, "not_found", "记录不存在")
		return
	}
	comments, err := st.ListMomentComments(r.Context(), id, true)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	out := make([]publicComment, 0, len(comments))
	for _, c := range comments {
		out = append(out, publicComment{ID: c.ID, MomentID: c.MomentID, ParentID: c.ParentID, Name: c.Name, Content: c.Content, IsOwner: c.IsOwner, CreatedAt: c.CreatedAt})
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
	writeOK(w, out, meta)
}

func (s *Server) handlePublicMomentCommentCreate(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	sc, _ := s.siteSettings()
	// Moment comments are gated by their own switch only; the site-wide switch
	// governs post comments.
	if !sc.MomentsCommentsEnabled {
		s.forbidden(w, "comments_disabled")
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
	if moment.Status != "published" {
		writeFail(w, http.StatusNotFound, "not_found", "记录不存在")
		return
	}
	ip := clientIP(r)
	if !s.allowCommentRate(sc, "moment-comment:"+ip) {
		writeFail(w, http.StatusTooManyRequests, "rate_limited", "留言太频繁，请稍后再试")
		return
	}
	var req commentSubmission
	if !decodeJSON(w, r, &req, 16<<10) {
		return
	}
	if strings.TrimSpace(req.Website) != "" {
		writeCreated(w, map[string]any{"status": "pending", "message": "留言已提交，等待审核。"})
		return
	}
	if sc.CommentsCaptcha {
		if status, code, message := s.verifyPublicCaptcha(r.Context(), sc, req.captchaFields); status != 0 {
			writeFail(w, status, code, message)
			return
		}
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Content = strings.TrimSpace(req.Content)
	if n := len([]rune(req.Name)); n < 1 || n > 40 {
		s.badRequest(w, "昵称长度需在 1 到 40 个字符之间")
		return
	}
	if nicknameBlocked(req.Name, sc) {
		s.badRequest(w, "该昵称不可用，请换一个")
		return
	}
	if n := len([]rune(req.Content)); n < 2 || n > 2000 {
		s.badRequest(w, "留言长度需在 2 到 2000 个字符之间")
		return
	}
	if req.Email != "" {
		if len(req.Email) > 160 {
			s.badRequest(w, "邮箱地址过长")
			return
		}
		if _, err := mail.ParseAddress(req.Email); err != nil {
			s.badRequest(w, "邮箱格式不正确")
			return
		}
	}
	if code, msg, ok := validateCommentSpam(sc, req); !ok {
		status := http.StatusBadRequest
		if code == "rate_limited" {
			status = http.StatusTooManyRequests
		}
		writeFail(w, status, code, msg)
		return
	}
	if req.ParentID != nil {
		parent, err := st.GetComment(r.Context(), *req.ParentID)
		if err != nil || parent.MomentID != moment.ID || parent.Status != "approved" {
			s.badRequest(w, "回复的留言不存在")
			return
		}
	}
	comment, err := st.CreateMomentComment(r.Context(), moment.ID, store.CommentInput{
		Name: req.Name, Email: req.Email, Content: req.Content, ParentID: req.ParentID,
	}, ip, textTruncate(r.UserAgent(), 180))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if !sc.CommentsModeration {
		if err := st.UpdateCommentStatus(r.Context(), comment.ID, "approved"); err == nil {
			comment.Status = "approved"
		}
	}
	target := commentNotifyTarget{Kind: "moment", Title: momentNotificationTitle(moment), URL: s.momentURL(moment.ID)}
	s.notifyNewComment(comment, target)
	s.dispatchCommentEvent("comment.created", comment, target)
	if comment.Status == "approved" {
		s.notifyCommentApproved(comment, target)
		s.dispatchCommentEvent("comment.approved", comment, target)
	}
	message := "留言已提交，等待审核。"
	if comment.Status == "approved" {
		message = "留言已发布。"
	}
	writeCreated(w, map[string]any{"status": comment.Status, "message": message})
}

func (s *Server) handlePublicPages(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	items, err := st.ListPages(r.Context(), true)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, items, nil)
}

func (s *Server) handlePublicPage(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	page, err := st.GetPage(r.Context(), strings.TrimSpace(r.PathValue("slug")), true)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, page, nil)
}

// ---------------- Navigation ----------------

type navItemView struct {
	ID          int64  `json:"id"`
	GroupID     int64  `json:"group_id"`
	Name        string `json:"name"`
	URL         string `json:"url"`
	Icon        string `json:"icon"`
	Favicon     string `json:"favicon,omitempty"`
	Initial     string `json:"initial"`
	IconKind    string `json:"icon_kind"` // custom | favicon | initial
	Description string `json:"description"`
	Sort        int    `json:"sort"`
}

type navGroupView struct {
	ID          int64         `json:"id"`
	Name        string        `json:"name"`
	Slug        string        `json:"slug"`
	Description string        `json:"description"`
	Sort        int           `json:"sort"`
	Collapsed   bool          `json:"collapsed"`
	ItemCount   int           `json:"item_count"`
	Items       []navItemView `json:"items"`
}

func resolveNavItem(item store.NavItem) navItemView {
	view := navItemView{
		ID: item.ID, GroupID: item.GroupID, Name: item.Name, URL: item.URL,
		Icon: item.Icon, Description: item.Description, Sort: item.Sort,
		Initial: textutil.Initial(item.Name),
	}
	switch {
	case strings.TrimSpace(item.Icon) != "":
		view.IconKind = "custom"
	case faviconURL(item.URL) != "":
		view.Favicon = faviconURL(item.URL)
		view.IconKind = "favicon"
	default:
		view.IconKind = "initial"
	}
	return view
}

func faviconURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "#") {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host + "/favicon.ico"
}

func (s *Server) handlePublicNav(w http.ResponseWriter, r *http.Request) {
	if s.requireStore(w) == nil {
		return
	}
	out, err := s.publicNavGroups(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, out, nil)
}

func (s *Server) publicNavGroups(ctx context.Context) ([]navGroupView, error) {
	st := s.db()
	if st == nil {
		return nil, store.ErrNotFound
	}
	groups, err := st.ListNavGroups(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]navGroupView, 0, len(groups))
	for _, g := range groups {
		out = append(out, buildPublicNavGroup(g))
	}
	return out, nil
}

func buildPublicNavGroup(g store.NavGroup) navGroupView {
	view := navGroupView{ID: g.ID, Name: g.Name, Slug: g.Slug, Description: g.Description, Sort: g.Sort, Collapsed: g.Collapsed, ItemCount: len(g.Items)}
	view.Items = make([]navItemView, 0, len(g.Items))
	for _, item := range g.Items {
		view.Items = append(view.Items, resolveNavItem(item))
	}
	return view
}

func (s *Server) handlePublicNavGroup(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	group, err := st.GetNavGroupBySlug(r.Context(), strings.TrimSpace(r.PathValue("slug")))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, buildPublicNavGroup(*group), nil)
}

// ---------------- Search / archive ----------------

func (s *Server) handlePublicSearch(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		s.badRequest(w, "请输入搜索关键词")
		return
	}
	if n := len([]rune(q)); n > 100 {
		s.badRequest(w, "搜索关键词不能超过 100 个字符")
		return
	}
	limit := queryInt(r, "limit", 20, 1, 50)
	items, err := st.Search(r.Context(), q, limit)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, items, map[string]any{"query": q, "count": len(items)})
}

func (s *Server) handlePublicArchive(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	buckets, err := st.Archive(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, buckets, nil)
}

// requireStore writes a consistent 503 and returns nil when the database is not
// ready yet (fresh install before the database step).
func (s *Server) requireStore(w http.ResponseWriter) *store.Store {
	st := s.db()
	if st == nil {
		writeFail(w, http.StatusServiceUnavailable, "setup_required", "站点尚未初始化")
	}
	return st
}

func utcNow() time.Time { return time.Now().UTC() }

var _ = fmt.Sprintf

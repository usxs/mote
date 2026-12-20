package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/usxs/mote/internal/safehttp"
	"github.com/usxs/mote/internal/store"
)

// ---------------- Revisions ----------------

func (s *Server) handleAdminListPostRevisions(w http.ResponseWriter, r *http.Request) {
	s.listAdminRevisions(w, r, "post")
}

func (s *Server) handleAdminListPageRevisions(w http.ResponseWriter, r *http.Request) {
	s.listAdminRevisions(w, r, "page")
}

func (s *Server) listAdminRevisions(w http.ResponseWriter, r *http.Request, target string) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "ID 无效")
		return
	}
	items, err := st.ListRevisions(r.Context(), target, id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, items, nil)
}

func (s *Server) handleAdminGetRevision(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "版本 ID 无效")
		return
	}
	rev, err := st.GetRevision(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(rev.Payload), &data); err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{
		"id": rev.ID, "target_type": rev.TargetType, "target_id": rev.TargetID,
		"title": rev.Title, "created_at": rev.CreatedAt, "data": data,
	}, nil)
}

type postRevisionPayload struct {
	Title         string   `json:"title"`
	Excerpt       string   `json:"excerpt"`
	Content       string   `json:"content"`
	Cover         string   `json:"cover"`
	CategoryID    *int64   `json:"category_id"`
	Tags          []string `json:"tags"`
	Status        string   `json:"status"`
	AllowComments bool     `json:"allow_comments"`
	Pinned        bool     `json:"pinned"`
	Hidden        bool     `json:"hidden"`
	EncHint       string   `json:"enc_hint"`
	TopicIDs      []int64  `json:"topic_ids"`
	RelatedIDs    []int64  `json:"related_ids"`
}

func (s *Server) handleAdminRestoreRevision(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "版本 ID 无效")
		return
	}
	rev, err := st.GetRevision(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	switch rev.TargetType {
	case "post":
		current, err := st.GetPostByID(r.Context(), rev.TargetID)
		if err != nil {
			writeStoreError(w, err)
			return
		}
		if current.Encrypted {
			writeFail(w, http.StatusBadRequest, "encrypted_post", "加密文章不支持从历史版本恢复，请先取消加密或手动编辑。")
			return
		}
		var data postRevisionPayload
		if err := json.Unmarshal([]byte(rev.Payload), &data); err != nil {
			writeStoreError(w, err)
			return
		}
		allow := data.AllowComments
		in := store.PostInput{
			Slug: current.Slug, Title: data.Title, Excerpt: data.Excerpt, Content: data.Content,
			Cover: data.Cover, CategoryID: data.CategoryID, Tags: data.Tags, Status: data.Status,
			Pinned: data.Pinned, AllowComments: &allow, Hidden: data.Hidden,
			Encrypted: false, PublishedAt: current.PublishedAt,
			TopicIDs: data.TopicIDs, RelatedIDs: data.RelatedIDs,
		}
		post, err := st.UpdatePost(r.Context(), rev.TargetID, in)
		if err != nil {
			writeStoreError(w, err)
			return
		}
		s.notifyPostChange(current, post)
		writeOK(w, map[string]any{"restored": true, "post": post}, nil)
	case "page":
		var data struct {
			Title   string `json:"title"`
			Content string `json:"content"`
			Status  string `json:"status"`
			Pinned  bool   `json:"pinned"`
			Hidden  bool   `json:"hidden"`
		}
		if err := json.Unmarshal([]byte(rev.Payload), &data); err != nil {
			writeStoreError(w, err)
			return
		}
		current, err := st.GetPageByID(r.Context(), rev.TargetID)
		if err != nil {
			writeStoreError(w, err)
			return
		}
		page, err := st.UpdatePage(r.Context(), rev.TargetID, store.PageInput{
			Slug: current.Slug, Title: data.Title, Content: data.Content, Status: data.Status,
			Pinned: data.Pinned, Hidden: data.Hidden,
		})
		if err != nil {
			writeStoreError(w, err)
			return
		}
		s.notifyPageChange(current, page)
		writeOK(w, map[string]any{"restored": true, "page": page}, nil)
	default:
		s.badRequest(w, "不支持的版本类型")
	}
}

// ---------------- Topics ----------------

func readTopicInput(w http.ResponseWriter, r *http.Request) (store.TopicInput, bool) {
	var in store.TopicInput
	if !decodeJSON(w, r, &in, 64<<10) {
		return in, false
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Slug = strings.TrimSpace(in.Slug)
	in.Description = strings.TrimSpace(in.Description)
	if n := len([]rune(in.Name)); n < 1 || n > 60 {
		writeFail(w, http.StatusBadRequest, "invalid_name", "专题名称需在 1 到 60 个字符之间")
		return in, false
	}
	if len([]rune(in.Description)) > 500 {
		writeFail(w, http.StatusBadRequest, "description_too_long", "专题简介不能超过 500 个字符")
		return in, false
	}
	if in.Sort < 0 {
		in.Sort = 0
	}
	return in, true
}

func (s *Server) handleAdminListTopics(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	items, err := st.ListTopics(r.Context(), false)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, items, nil)
}

func (s *Server) handleAdminCreateTopic(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	in, ok := readTopicInput(w, r)
	if !ok {
		return
	}
	item, err := st.CreateTopic(r.Context(), in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeCreated(w, item)
}

func (s *Server) handleAdminUpdateTopic(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "专题 ID 无效")
		return
	}
	in, ok := readTopicInput(w, r)
	if !ok {
		return
	}
	item, err := st.UpdateTopic(r.Context(), id, in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, item, nil)
}

func (s *Server) handleAdminDeleteTopic(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "专题 ID 无效")
		return
	}
	if err := st.DeleteTopic(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{"deleted": true}, nil)
}

func (s *Server) handlePublicTopics(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	items, err := st.ListTopics(r.Context(), true)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, items, nil)
}

func (s *Server) handlePublicTopic(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	slug := strings.TrimSpace(r.PathValue("slug"))
	topic, err := st.GetTopic(r.Context(), slug, true)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	sc, _ := s.siteSettings()
	page := queryInt(r, "page", 1, 1, 100000)
	limit := queryInt(r, "limit", sc.CategoryPerPage, 1, 50)
	opt := store.ListOptions{Page: page, Limit: limit, Topic: slug, Tags: parseTagQuery(r.URL.Query().Get("tags"))}
	posts, meta, err := st.ListPosts(r.Context(), opt, true)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	for i := range posts {
		applyDefaultCover(&posts[i], sc)
	}
	writeOK(w, map[string]any{"topic": topic, "posts": posts}, map[string]any{
		"pagination": meta,
		"filters":    map[string]string{"tags": strings.Join(opt.Tags, ",")},
	})
}

func (s *Server) handlePublicRelatedPosts(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	slug := strings.TrimSpace(r.PathValue("slug"))
	limit := queryInt(r, "limit", 6, 1, 12)
	posts, err := st.RelatedPosts(r.Context(), slug, limit)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	sc, _ := s.siteSettings()
	for i := range posts {
		applyDefaultCover(&posts[i], sc)
	}
	writeOK(w, posts, nil)
}

// ---------------- Media ALT ----------------

func (s *Server) handleAdminUpdateMediaAlt(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "媒体 ID 无效")
		return
	}
	var in struct {
		Alt string `json:"alt"`
	}
	if !decodeJSON(w, r, &in, 16<<10) {
		return
	}
	if len([]rune(strings.TrimSpace(in.Alt))) > 200 {
		writeFail(w, http.StatusBadRequest, "alt_too_long", "替代文本不能超过 200 个字符")
		return
	}
	item, err := st.UpdateMediaAlt(r.Context(), id, in.Alt)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, item, nil)
}

// ---------------- Link checks ----------------

var (
	hrefLinkPattern = regexp.MustCompile(`(?i)href\s*=\s*["']([^"']+)["']`)
	mdLinkPattern   = regexp.MustCompile(`!?\[[^\]]*\]\(([^)\s]+)(?:\s+["'][^"']*["'])?\)`)
)

func extractLinks(content string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(raw string) {
		raw = strings.TrimSpace(strings.Trim(raw, "<>\"'"))
		if raw == "" || strings.HasPrefix(raw, "#") || seen[raw] {
			return
		}
		low := strings.ToLower(raw)
		for _, skip := range []string{"mailto:", "tel:", "javascript:", "data:", "blob:"} {
			if strings.HasPrefix(low, skip) {
				return
			}
		}
		seen[raw] = true
		out = append(out, raw)
	}
	for _, m := range mdLinkPattern.FindAllStringSubmatch(content, -1) {
		if len(m) > 1 {
			add(m[1])
		}
	}
	for _, m := range hrefLinkPattern.FindAllStringSubmatch(content, -1) {
		if len(m) > 1 {
			add(m[1])
		}
	}
	return out
}

func (s *Server) internalLinkValid(ctx context.Context, st *store.Store, raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	if u.IsAbs() {
		sc, _ := s.siteSettings()
		base, err := url.Parse(strings.TrimRight(sc.SiteURL, "/"))
		if err != nil || base.Host == "" || !strings.EqualFold(base.Host, u.Host) {
			return false
		}
	}
	path := strings.TrimSuffix(u.Path, "/")
	if path == "" {
		return true
	}
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	switch parts[0] {
	case "post":
		if len(parts) == 2 {
			_, err := st.GetPost(ctx, parts[1], true)
			return err == nil
		}
	case "page":
		if len(parts) == 2 {
			_, err := st.GetPage(ctx, parts[1], true)
			return err == nil
		}
	case "category":
		if len(parts) == 2 {
			items, err := st.ListCategories(ctx, true)
			if err == nil {
				for _, item := range items {
					if item.Slug == parts[1] {
						return true
					}
				}
			}
			return false
		}
	case "tag":
		if len(parts) == 2 {
			items, err := st.ListTags(ctx, true)
			if err == nil {
				for _, item := range items {
					if item.Slug == parts[1] {
						return true
					}
				}
			}
			return false
		}
	case "topic":
		if len(parts) == 2 {
			_, err := st.GetTopic(ctx, parts[1], true)
			return err == nil
		}
	case "moments", "archive", "search", "links", "nav", "detection", "probe":
		if len(parts) == 1 || (parts[0] == "links" && len(parts) == 2 && parts[1] == "apply") {
			return true
		}
	case "feed.xml", "rss.xml", "sitemap.xml", "robots.txt", "uploads", "assets", "media":
		return true
	}
	return false
}

func (s *Server) runLinkCheck(ctx context.Context) ([]store.LinkCheckResult, error) {
	st := s.requireStore(writerDiscard{})
	if st == nil {
		return nil, errors.New("store unavailable")
	}
	s.linkCheckMu.Lock()
	defer s.linkCheckMu.Unlock()
	sc, _ := s.siteSettings()
	var contents []string
	for page := 1; ; page++ {
		posts, meta, err := st.ListPosts(ctx, store.ListOptions{Page: page, Limit: 100, WithContent: true}, false)
		if err != nil {
			return nil, err
		}
		for _, p := range posts {
			if p.DeletedAt == 0 {
				contents = append(contents, p.Content)
			}
		}
		if page >= meta.TotalPages || page >= 200 {
			break
		}
	}
	pages, err := st.ListPages(ctx, false)
	if err != nil {
		return nil, err
	}
	for _, p := range pages {
		contents = append(contents, p.Content)
	}
	type candidate struct{ typ, raw, check string }
	seen := map[string]bool{}
	candidates := []candidate{}
	externalCount := 0
	for _, content := range contents {
		for _, raw := range extractLinks(content) {
			typ := "internal"
			check := raw
			u, err := url.Parse(raw)
			if err != nil {
				continue
			}
			if strings.HasPrefix(raw, "//") {
				raw = "https:" + raw
				check = raw
				u, err = url.Parse(raw)
				if err != nil {
					continue
				}
			}
			if u.IsAbs() {
				if !strings.HasPrefix(strings.ToLower(u.Scheme), "http") {
					continue
				}
				sameHost := false
				if siteBase, err := url.Parse(strings.TrimRight(sc.SiteURL, "/")); err == nil && siteBase.Host != "" {
					sameHost = strings.EqualFold(siteBase.Host, u.Host)
				}
				if !sameHost {
					if !sc.LinkCheckExternal {
						continue
					}
					typ = "external"
				}
			}
			key := typ + "|" + raw
			if seen[key] {
				continue
			}
			if typ == "external" {
				if externalCount >= 80 {
					continue
				}
				externalCount++
			}
			seen[key] = true
			candidates = append(candidates, candidate{typ: typ, raw: raw, check: check})
		}
	}
	out := make([]store.LinkCheckResult, 0, len(candidates))
	var client *http.Client
	safeOpts := safehttp.Options{Timeout: 5 * time.Second, MaxRedirects: 3, MaxBytes: 1 << 20, AllowHTTP: true}
	if sc.LinkCheckExternal {
		client = safehttp.NewClient(safeOpts)
	}
	for _, c := range candidates {
		res := store.LinkCheckResult{TargetType: c.typ, URL: c.raw, Status: "ok"}
		if c.typ == "internal" {
			if !s.internalLinkValid(ctx, st, c.raw) {
				res.Status = "broken"
				res.StatusCode = 404
				res.Error = "站内链接目标不存在"
			}
		} else {
			if _, err := safehttp.ValidateURL(c.check, safeOpts); err != nil {
				res.Status, res.Error = "broken", "链接地址不允许访问或不安全"
			} else if req, err := http.NewRequestWithContext(ctx, http.MethodHead, c.check, nil); err != nil {
				res.Status, res.Error = "broken", "链接格式无效"
			} else {
				req.Header.Set("User-Agent", "Mote-LinkChecker/1.0")
				resp, err := client.Do(req)
				if err != nil {
					res.Status, res.Error = "broken", err.Error()
				} else {
					res.StatusCode = resp.StatusCode
					_ = resp.Body.Close()
					if resp.StatusCode >= 400 {
						res.Status, res.Error = "broken", fmt.Sprintf("HTTP %d", resp.StatusCode)
					}
				}
			}
		}
		res.CheckedAt = time.Now().Unix()
		out = append(out, res)
	}
	if err := st.ReplaceLinkChecks(ctx, out); err != nil {
		return nil, err
	}
	_ = st.SetSettings(ctx, map[string]string{"linkcheck.last_run": strconv.FormatInt(time.Now().Unix(), 10)})
	return out, nil
}

// writerDiscard lets runLinkCheck reuse requireStore without an HTTP response.
type writerDiscard struct{}

func (writerDiscard) Header() http.Header        { return http.Header{} }
func (writerDiscard) Write([]byte) (int, error)  { return 0, nil }
func (writerDiscard) WriteHeader(statusCode int) {}

func (s *Server) handleAdminGetLinkChecks(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	sc, _ := s.siteSettings()
	items, err := st.ListLinkChecks(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	lastRun, _ := strconv.ParseInt(st.Setting("linkcheck.last_run", "0"), 10, 64)
	writeOK(w, items, map[string]any{
		"enabled": sc.LinkCheckEnabled, "external": sc.LinkCheckExternal,
		"interval_hours": sc.LinkCheckIntervalHours, "last_run": lastRun,
	})
}

func (s *Server) handleAdminRunLinkChecks(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	items, err := s.runLinkCheck(ctx)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	broken := 0
	for _, item := range items {
		if item.Status == "broken" {
			broken++
		}
	}
	writeOK(w, items, map[string]any{"total": len(items), "broken": broken})
}

func (s *Server) startLinkCheckWorker() {
	if s.st == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.linkCheckCancel = cancel
	s.linkCheckWG.Add(1)
	go func() {
		defer s.linkCheckWG.Done()
		timer := time.NewTimer(20 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				s.maybeRunScheduledLinkCheck(ctx)
				timer.Reset(time.Minute)
			}
		}
	}()
}

func (s *Server) maybeRunScheduledLinkCheck(ctx context.Context) {
	st := s.db()
	if st == nil {
		return
	}
	sc, err := s.siteSettings()
	if err != nil || !sc.LinkCheckEnabled {
		return
	}
	last, _ := strconv.ParseInt(st.Setting("linkcheck.last_run", "0"), 10, 64)
	interval := int64(sc.LinkCheckIntervalHours) * 3600
	if interval < 3600 {
		interval = 3600
	}
	if last > 0 && time.Now().Unix()-last < interval {
		return
	}
	runCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	_, _ = s.runLinkCheck(runCtx)
}

func (s *Server) stopLinkCheckWorker() {
	if s.linkCheckCancel != nil {
		s.linkCheckCancel()
		s.linkCheckCancel = nil
	}
	s.linkCheckWG.Wait()
}

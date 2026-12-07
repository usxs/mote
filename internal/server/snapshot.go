package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"time"

	"github.com/usxs/mote/internal/store"
)

// snapshotVersion must match SNAPSHOT_VERSION in frontend/assets/app.js.
const snapshotVersion = 1

type snapshotDetail struct {
	Data any            `json:"data"`
	Meta map[string]any `json:"meta,omitempty"`
}

// snapshotDocument is the static fallback consumed by the browser when the API
// cannot be reached. It deliberately uses the public API response shapes so the
// frontend can answer requests from it without a second data model.
type snapshotDocument struct {
	Version     int                       `json:"version"`
	GeneratedAt int64                     `json:"generated_at"`
	Site        map[string]any            `json:"site"`
	Posts       []store.Post              `json:"posts"`
	PostDetails map[string]snapshotDetail `json:"post_details"`
	Pages       []store.Page              `json:"pages"`
	PageDetails map[string]snapshotDetail `json:"page_details"`
	Moments     []store.Moment            `json:"moments"`
	Nav         []navGroupView            `json:"nav"`
	Archive     []store.ArchiveBucket     `json:"archive"`
	Categories  []store.Category          `json:"categories"`
	Tags        []store.Tag               `json:"tags"`
}

// handlePublicSnapshot returns the complete public site as raw JSON (not the
// usual {ok,data} envelope). It is intended for the build-time snapshot tool and
// for hosts that would rather fetch the whole site once than crawl every page.
func (s *Server) handlePublicSnapshot(w http.ResponseWriter, r *http.Request) {
	if s.db() == nil {
		writeFail(w, http.StatusServiceUnavailable, "setup_required", "站点尚未初始化")
		return
	}
	data, err := s.snapshotPayload(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeSnapshotJSON(w, data)
}

// snapshotPayload builds one snapshot at most once per minute. Both the live
// API and the /snapshot.json offline fallback share this cache.
func (s *Server) snapshotPayload(ctx context.Context) ([]byte, error) {
	s.snapshotMu.Lock()
	defer s.snapshotMu.Unlock()
	if len(s.snapshotCache) > 0 && time.Since(s.snapshotAt) < time.Minute {
		return s.snapshotCache, nil
	}
	data, err := s.buildSnapshot(ctx)
	if err != nil {
		return nil, err
	}
	s.snapshotCache = data
	s.snapshotAt = time.Now()
	return data, nil
}

func writeSnapshotJSON(w http.ResponseWriter, data []byte) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// handleOfflineSnapshot serves a fresh snapshot as a short-lived cacheable file.
// It replaces the old build-time file that could stay empty long after launch.
func (s *Server) handleOfflineSnapshot(w http.ResponseWriter, r *http.Request) {
	if s.db() == nil {
		s.serveEmbeddedSnapshot(w, r)
		return
	}
	data, err := s.snapshotPayload(r.Context())
	if err != nil {
		// Keep serving the last good snapshot while the database recovers;
		// only fall back to the build-time file before the first build.
		s.snapshotMu.Lock()
		data = append([]byte(nil), s.snapshotCache...)
		s.snapshotMu.Unlock()
		if len(data) == 0 {
			s.serveEmbeddedSnapshot(w, r)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) serveEmbeddedSnapshot(w http.ResponseWriter, r *http.Request) {
	if s.frontend == nil {
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(s.frontend, "snapshot.json")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data)
}

func (s *Server) buildSnapshot(ctx context.Context) ([]byte, error) {
	st := s.db()
	if st == nil {
		return nil, errors.New("站点尚未初始化")
	}
	site, err := s.publicSitePayload(ctx)
	if err != nil {
		return nil, err
	}

	posts := make([]store.Post, 0)
	for page := 1; ; page++ {
		batch, meta, err := st.ListPosts(ctx, store.ListOptions{Page: page, Limit: 50}, true)
		if err != nil {
			return nil, fmt.Errorf("读取文章列表: %w", err)
		}
		posts = append(posts, batch...)
		if len(batch) == 0 || meta.TotalPages <= 0 || page >= meta.TotalPages {
			break
		}
	}

	sc, err := s.siteSettings()
	if err != nil {
		return nil, fmt.Errorf("读取站点设置: %w", err)
	}
	for i := range posts {
		applyDefaultCover(&posts[i], sc)
	}
	postDetails := make(map[string]snapshotDetail, len(posts))
	for _, listed := range posts {
		post, err := st.GetPost(ctx, listed.Slug, true)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				continue
			}
			return nil, fmt.Errorf("读取文章 %s: %w", listed.Slug, err)
		}
		neighbors, err := st.PostNeighbors(ctx, post)
		if err != nil {
			return nil, fmt.Errorf("读取文章 %s 的相邻文章: %w", listed.Slug, err)
		}
		comments, err := st.CountApprovedComments(ctx, post.ID)
		if err != nil {
			return nil, fmt.Errorf("读取文章 %s 的评论数: %w", listed.Slug, err)
		}
		applyDefaultCover(post, sc)
		locked := post.Encrypted
		if locked {
			post.Content = ""
			post.ContentHTML = ""
			post.Excerpt = ""
			post.Locked = true
		}
		postDetails[listed.Slug] = snapshotDetail{
			Data: post,
			Meta: map[string]any{
				"neighbors":        neighbors,
				"comments_count":   comments,
				"comments_enabled": sc.CommentsEnabled && post.AllowComments && !locked,
			},
		}
	}

	pages, err := st.ListPages(ctx, true)
	if err != nil {
		return nil, fmt.Errorf("读取页面列表: %w", err)
	}
	if pages == nil {
		pages = []store.Page{}
	}
	pageDetails := make(map[string]snapshotDetail, len(pages))
	for _, listed := range pages {
		page, err := st.GetPage(ctx, listed.Slug, true)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				continue
			}
			return nil, fmt.Errorf("读取页面 %s: %w", listed.Slug, err)
		}
		pageDetails[listed.Slug] = snapshotDetail{Data: page}
	}

	moments, err := st.ListMoments(ctx, true)
	if err != nil {
		return nil, fmt.Errorf("读取瞬间: %w", err)
	}
	if moments == nil {
		moments = []store.Moment{}
	}
	categories, err := st.ListCategories(ctx, true)
	if err != nil {
		return nil, fmt.Errorf("读取分类: %w", err)
	}
	if categories == nil {
		categories = []store.Category{}
	}
	tags, err := st.ListTags(ctx, true)
	if err != nil {
		return nil, fmt.Errorf("读取标签: %w", err)
	}
	if tags == nil {
		tags = []store.Tag{}
	}
	archive, err := st.Archive(ctx)
	if err != nil {
		return nil, fmt.Errorf("读取归档: %w", err)
	}
	if archive == nil {
		archive = []store.ArchiveBucket{}
	}
	nav, err := s.publicNavGroups(ctx)
	if err != nil {
		return nil, fmt.Errorf("读取导航: %w", err)
	}

	doc := snapshotDocument{
		Version:     snapshotVersion,
		GeneratedAt: time.Now().Unix(),
		Site:        site,
		Posts:       posts,
		PostDetails: postDetails,
		Pages:       pages,
		PageDetails: pageDetails,
		Moments:     moments,
		Nav:         nav,
		Archive:     archive,
		Categories:  categories,
		Tags:        tags,
	}
	return json.Marshal(doc)
}

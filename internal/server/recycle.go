package server

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/usxs/mote/internal/store"
)

// handleAdminListRecycle returns soft-deleted posts, pages and moments.
func (s *Server) handleAdminListRecycle(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	q := r.URL.Query()
	kind := strings.TrimSpace(q.Get("kind"))
	items, meta, err := st.ListRecycle(r.Context(), kind, strings.TrimSpace(q.Get("q")),
		queryInt(r, "page", 1, 1, 100000), queryInt(r, "limit", 20, 1, 100))
	if err != nil {
		if strings.Contains(err.Error(), "unknown content kind") {
			writeFail(w, http.StatusBadRequest, "invalid_kind", "内容类型无效")
			return
		}
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{"items": items, "retention_days": s.recycleRetentionDays()}, map[string]any{"pagination": meta})
}

// handleAdminBulkRecycle applies delete/restore/purge/pin/unpin/hide/show to
// up to 100 mixed-kind rows in one transaction.
func (s *Server) handleAdminBulkRecycle(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	var req struct {
		Action string                `json:"action"`
		Items  []store.ContentTarget `json:"items"`
	}
	if !decodeJSON(w, r, &req, 128<<10) {
		return
	}
	if len(req.Items) == 0 {
		writeFail(w, http.StatusBadRequest, "empty_items", "请选择要操作的内容")
		return
	}
	if len(req.Items) > 100 {
		writeFail(w, http.StatusBadRequest, "too_many_items", "一次最多操作 100 项")
		return
	}
	action := strings.TrimSpace(req.Action)
	switch action {
	case "delete", "restore", "purge", "pin", "unpin", "hide", "show":
	default:
		writeFail(w, http.StatusBadRequest, "invalid_action", "不支持的操作")
		return
	}
	type recycleKey struct {
		kind string
		id   int64
	}
	normalizeKind := func(kind string) string {
		switch strings.TrimSpace(kind) {
		case "post", "posts":
			return "post"
		case "page", "pages":
			return "page"
		case "moment", "moments":
			return "moment"
		}
		return ""
	}
	beforePosts := map[int64]*store.Post{}
	beforePages := map[int64]*store.Page{}
	beforeMoments := map[int64]*store.Moment{}
	if action == "delete" {
		for _, target := range req.Items {
			switch normalizeKind(target.Kind) {
			case "post":
				if item, err := st.GetPostByID(r.Context(), target.ID); err == nil {
					beforePosts[target.ID] = item
				}
			case "page":
				if item, err := st.GetPageByID(r.Context(), target.ID); err == nil {
					beforePages[target.ID] = item
				}
			case "moment":
				if item, err := st.GetMoment(r.Context(), target.ID); err == nil {
					beforeMoments[target.ID] = item
				}
			}
		}
	}
	res, err := st.BulkTargetAction(r.Context(), req.Items, action)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	applied := map[recycleKey]bool{}
	for _, target := range res.Applied {
		applied[recycleKey{kind: normalizeKind(target.Kind), id: target.ID}] = true
	}
	switch action {
	case "delete":
		for id, item := range beforePosts {
			if applied[recycleKey{"post", id}] {
				s.notifyPostDeleted(item)
			}
		}
		for id, item := range beforePages {
			if applied[recycleKey{"page", id}] {
				s.notifyPageDeleted(item)
			}
		}
		for id, item := range beforeMoments {
			if applied[recycleKey{"moment", id}] {
				s.notifyMomentDeleted(item)
			}
		}
	case "restore", "show", "unpin":
		for _, target := range req.Items {
			if !applied[recycleKey{normalizeKind(target.Kind), target.ID}] {
				continue
			}
			switch normalizeKind(target.Kind) {
			case "post":
				if item, err := st.GetPostByID(r.Context(), target.ID); err == nil && item.Status == "published" && !item.Hidden {
					s.notifyPostChange(nil, item)
				}
			case "page":
				if item, err := st.GetPageByID(r.Context(), target.ID); err == nil && item.Status == "published" && !item.Hidden {
					s.notifyPageChange(nil, item)
				}
			case "moment":
				if item, err := st.GetMoment(r.Context(), target.ID); err == nil && item.Status == "published" && !item.Hidden {
					s.notifyMomentChange(nil, item)
				}
			}
		}
	}
	writeOK(w, map[string]any{
		"action":  action,
		"applied": len(res.Applied),
		"skipped": len(res.Skipped),
		"results": res,
	}, nil)
}

// handleAdminClearRecycle permanently removes every row currently in the
// recycle bin. It requires the caller to pass confirm=true.
func (s *Server) handleAdminClearRecycle(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	var req struct {
		Confirm bool `json:"confirm"`
	}
	if !decodeJSON(w, r, &req, 8<<10) {
		return
	}
	if !req.Confirm {
		writeFail(w, http.StatusBadRequest, "confirm_required", "请确认清空回收站")
		return
	}
	items, _, err := st.ListRecycle(r.Context(), "", "", 1, 100)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	total := 0
	skipped := 0
	for len(items) > 0 {
		targets := make([]store.ContentTarget, 0, len(items))
		for _, it := range items {
			targets = append(targets, store.ContentTarget{Kind: it.Kind, ID: it.ID})
		}
		res, err := st.BulkTargetAction(r.Context(), targets, "purge")
		if err != nil {
			writeStoreError(w, err)
			return
		}
		total += len(res.Applied)
		skipped += len(res.Skipped)
		if len(res.Applied) == 0 {
			break
		}
		items, _, err = st.ListRecycle(r.Context(), "", "", 1, 100)
		if err != nil {
			writeStoreError(w, err)
			return
		}
	}
	writeOK(w, map[string]any{"purged": total, "skipped": skipped}, nil)
}

// purgeExpiredRecycle removes items older than the configured retention.
// retention=0 disables automatic cleanup.
func (s *Server) purgeExpiredRecycle(ctx context.Context) int64 {
	st := s.db()
	if st == nil {
		return 0
	}
	days := s.recycleRetentionDays()
	if days <= 0 {
		return 0
	}
	cutoff := time.Now().Add(-time.Duration(days) * 24 * time.Hour).Unix()
	n, err := st.PurgeExpiredRecycle(ctx, cutoff)
	if err != nil {
		slog.Warn("recycle cleanup failed", "error", err)
		return 0
	}
	return n
}

func (s *Server) startRecycleCleanup() {
	s.stopRecycleCleanup()
	ctx, cancel := context.WithCancel(context.Background())
	s.recycleCleanupMu.Lock()
	s.recycleCleanupCancel = cancel
	s.recycleCleanupMu.Unlock()
	s.recycleCleanupWG.Add(1)
	go func() {
		defer s.recycleCleanupWG.Done()
		s.purgeExpiredRecycle(ctx)
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.purgeExpiredRecycle(ctx)
			}
		}
	}()
}

func (s *Server) stopRecycleCleanup() {
	s.recycleCleanupMu.Lock()
	cancel := s.recycleCleanupCancel
	s.recycleCleanupCancel = nil
	s.recycleCleanupMu.Unlock()
	if cancel != nil {
		cancel()
		s.recycleCleanupWG.Wait()
	}
}

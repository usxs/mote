package server

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/usxs/mote/internal/safehttp"
	"github.com/usxs/mote/internal/server/indexnow"
	"github.com/usxs/mote/internal/store"
)

// Compatibility shims and thin facades kept for existing server call sites,
// routing and tests while the implementation lives in internal/server/indexnow.

const (
	indexNowEndpoint   = indexnow.Endpoint
	indexNowBatchLimit = indexnow.BatchLimit
	indexNowTicker     = indexnow.Ticker
)

func indexNowEnabledSetting(st *store.Store) bool {
	return indexnow.EnabledSetting(st)
}

func validIndexNowKey(key string) bool {
	return indexnow.ValidKey(key)
}

func generateIndexNowKey() (string, error) {
	return indexnow.GenerateKey()
}

func validateIndexNowSiteURL(raw string) (*url.URL, error) {
	return indexnow.ValidateSiteURL(raw)
}

func indexNowKeyURL(siteURL, key string) string {
	return indexnow.KeyURL(siteURL, key)
}

func indexNowBackoff(attempts int) time.Duration {
	return indexnow.Backoff(attempts)
}

func (s *Server) indexNowSiteURL() string {
	st := s.db()
	if st == nil {
		return ""
	}
	raw := strings.TrimSpace(st.Setting("site.url", ""))
	if raw == "" {
		raw = strings.TrimSpace(st.Setting("site.frontend_url", ""))
	}
	return strings.TrimRight(raw, "/")
}

func (s *Server) handleIndexNowKeyFile(w http.ResponseWriter, r *http.Request) bool {
	return s.indexNowService().HandleKeyFile(w, r)
}

func (s *Server) indexNowStatus(ctx context.Context) (map[string]any, error) {
	return s.indexNowService().Status(ctx)
}

func (s *Server) handleAdminGetIndexNow(w http.ResponseWriter, r *http.Request) {
	s.indexNowService().HandleAdminGet(w, r)
}

func (s *Server) ensureIndexNowKey(ctx context.Context) (string, error) {
	return s.indexNowService().EnsureKey(ctx)
}

func (s *Server) handleAdminSaveIndexNow(w http.ResponseWriter, r *http.Request) {
	s.indexNowService().HandleAdminSave(w, r)
}

func (s *Server) handleAdminRegenerateIndexNowKey(w http.ResponseWriter, r *http.Request) {
	s.indexNowService().HandleAdminRegenerateKey(w, r)
}

func (s *Server) collectPublicSEOURLs(ctx context.Context, st *store.Store) ([]string, error) {
	return s.indexNowService().CollectPublicURLs(ctx, st)
}

func (s *Server) handleAdminSubmitIndexNow(w http.ResponseWriter, r *http.Request) {
	s.indexNowService().HandleAdminSubmit(w, r)
}

func (s *Server) queueIndexNowURLs(ctx context.Context, rawURLs ...string) {
	s.indexNowService().QueueURLs(ctx, rawURLs...)
}

func (s *Server) queuePostIndexNow(post *store.Post) {
	s.indexNowService().QueuePost(post)
}

func (s *Server) queuePageIndexNow(page *store.Page) {
	s.indexNowService().QueuePage(page)
}

func (s *Server) wakeIndexNow() {
	s.ensureWorkers()
	s.indexNowWorker.Wake()
}

func (s *Server) indexNowClient() *http.Client {
	if s.indexNowHTTPClient != nil {
		return s.indexNowHTTPClient
	}
	return safehttp.NewClient(safehttp.Options{
		AllowPrivate: false,
		AllowHTTP:    false,
		Timeout:      20 * time.Second,
		MaxRedirects: 2,
		MaxBytes:     1 << 20,
	})
}

func (s *Server) processIndexNow(ctx context.Context) int {
	return s.indexNowService().Process(ctx)
}

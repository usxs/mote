package server

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/usxs/mote/internal/store"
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

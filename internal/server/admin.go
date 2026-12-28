package server

import (
	"errors"
	"net/http"

	"github.com/usxs/mote/internal/store"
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

func notFoundOrStore(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeFail(w, http.StatusNotFound, "not_found", "记录不存在")
		return
	}
	writeStoreError(w, err)
}

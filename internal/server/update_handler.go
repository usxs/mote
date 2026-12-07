package server

import (
	"net/http"

	"github.com/usxs/mote/internal/markdown"
	"github.com/usxs/mote/internal/update"
)

func (s *Server) updatePayload(state update.State) map[string]any {
	return map[string]any{
		"enabled":            true,
		"state":              state,
		"release_notes_html": markdown.RenderSafe(state.ReleaseNotes),
	}
}

func (s *Server) handleAdminUpdateState(w http.ResponseWriter, r *http.Request) {
	if s.updater == nil || !s.updater.Enabled() {
		writeOK(w, map[string]any{"enabled": false}, nil)
		return
	}
	writeOK(w, s.updatePayload(s.updater.State(r.Context())), nil)
}

func (s *Server) handleAdminUpdateCheck(w http.ResponseWriter, r *http.Request) {
	if s.updater == nil || !s.updater.Enabled() {
		writeOK(w, map[string]any{"enabled": false}, nil)
		return
	}
	writeOK(w, s.updatePayload(s.updater.Refresh(r.Context())), nil)
}

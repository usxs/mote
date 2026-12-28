package server

import (
	"github.com/usxs/mote/internal/server/links"
	"github.com/usxs/mote/internal/store"
)

// Compatibility shims kept for existing server call sites and tests while the
// implementation lives in internal/server/links.

// linkInput validates and normalizes a link payload. Public applications are
// forced to pending before this is called.
func (s *Server) linkInput(req store.LinkInput, admin bool) (store.LinkInput, error) {
	return links.ValidateInput(req, admin)
}

func absoluteHTTPURL(raw string) bool {
	return links.AbsoluteHTTPURL(raw)
}

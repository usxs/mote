package server

import (
	"errors"
	"net/http"
	"strings"

	"github.com/usxs/mote/internal/store"
)

func writeRedirectError(w http.ResponseWriter, err error) {
	var re *store.RedirectError
	if errors.As(err, &re) {
		status := http.StatusBadRequest
		if re.Code == "redirect_exists" {
			status = http.StatusConflict
		}
		writeFail(w, status, re.Code, re.Message)
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		writeFail(w, http.StatusNotFound, "not_found", "跳转规则不存在")
		return
	}
	writeStoreError(w, err)
}

func (s *Server) handleAdminListRedirects(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	q := r.URL.Query()
	items, meta, err := st.ListRedirects(r.Context(), strings.TrimSpace(q.Get("q")),
		queryInt(r, "page", 1, 1, 100000), queryInt(r, "limit", 20, 1, 100))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, items, map[string]any{"pagination": meta})
}

func (s *Server) handleAdminGetRedirect(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "跳转规则 ID 无效")
		return
	}
	item, err := st.GetRedirect(r.Context(), id)
	if err != nil {
		writeRedirectError(w, err)
		return
	}
	writeOK(w, item, nil)
}

func readRedirectInput(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	var in struct {
		Source string `json:"source"`
		Target string `json:"target"`
	}
	if !decodeJSON(w, r, &in, 16<<10) {
		return "", "", false
	}
	return strings.TrimSpace(in.Source), strings.TrimSpace(in.Target), true
}

func (s *Server) handleAdminCreateRedirect(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	source, target, ok := readRedirectInput(w, r)
	if !ok {
		return
	}
	item, err := st.CreateRedirect(r.Context(), source, target)
	if err != nil {
		writeRedirectError(w, err)
		return
	}
	writeCreated(w, item)
}

func (s *Server) handleAdminUpdateRedirect(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "跳转规则 ID 无效")
		return
	}
	source, target, ok := readRedirectInput(w, r)
	if !ok {
		return
	}
	item, err := st.UpdateRedirect(r.Context(), id, source, target)
	if err != nil {
		writeRedirectError(w, err)
		return
	}
	writeOK(w, item, nil)
}

func (s *Server) handleAdminDeleteRedirect(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "跳转规则 ID 无效")
		return
	}
	if err := st.DeleteRedirect(r.Context(), id); err != nil {
		writeRedirectError(w, err)
		return
	}
	writeOK(w, map[string]any{"deleted": true}, nil)
}

// resolvePublicRedirect follows manual/auto rules, validating auto targets.
// It returns "" when no active redirect applies.
func (s *Server) resolvePublicRedirect(r *http.Request) string {
	st := s.db()
	if st == nil {
		return ""
	}
	start := r.URL.Path
	cur := start
	seen := map[string]bool{cur: true}
	for i := 0; i < 8; i++ {
		rule, err := st.ResolveRedirect(r.Context(), cur)
		if err != nil || rule == nil {
			break
		}
		next := rule.Target
		if next == "" || seen[next] || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") {
			break
		}
		seen[next] = true
		cur = next
	}
	if cur == start || cur == "" {
		return ""
	}
	return cur
}

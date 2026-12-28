// Package redirects owns admin redirect-rule management and public request
// resolution. It depends only on internal/store and the shared HTTP helpers.
package redirects

import (
	"errors"
	"net/http"
	"strings"

	"github.com/usxs/mote/internal/server/httpx"
	"github.com/usxs/mote/internal/store"
)

// Service implements redirect routes and resolution against a replaceable
// store, so a running server can swap its database during setup/restore.
type Service struct {
	db func() *store.Store
}

// New creates a redirect service. db is called on every request so it always
// sees the server's current store.
func New(db func() *store.Store) *Service {
	return &Service{db: db}
}

func (s *Service) store(w http.ResponseWriter) *store.Store {
	var st *store.Store
	if s.db != nil {
		st = s.db()
	}
	return httpx.RequireStore(w, st)
}

func writeError(w http.ResponseWriter, err error) {
	var re *store.RedirectError
	if errors.As(err, &re) {
		status := http.StatusBadRequest
		if re.Code == "redirect_exists" {
			status = http.StatusConflict
		}
		httpx.WriteFail(w, status, re.Code, re.Message)
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		httpx.WriteFail(w, http.StatusNotFound, "not_found", "跳转规则不存在")
		return
	}
	httpx.WriteStoreError(w, err)
}

// List handles GET /api/admin/redirects.
func (s *Service) List(w http.ResponseWriter, r *http.Request) {
	st := s.store(w)
	if st == nil {
		return
	}
	q := r.URL.Query()
	items, meta, err := st.ListRedirects(r.Context(), strings.TrimSpace(q.Get("q")),
		httpx.QueryInt(r, "page", 1, 1, 100000), httpx.QueryInt(r, "limit", 20, 1, 100))
	if err != nil {
		writeError(w, err)
		return
	}
	httpx.WriteOK(w, items, map[string]any{"pagination": meta})
}

// Get handles GET /api/admin/redirects/{id}.
func (s *Service) Get(w http.ResponseWriter, r *http.Request) {
	st := s.store(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "跳转规则 ID 无效")
		return
	}
	item, err := st.GetRedirect(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	httpx.WriteOK(w, item, nil)
}

func readInput(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	var in struct {
		Source string `json:"source"`
		Target string `json:"target"`
	}
	if !httpx.DecodeJSON(w, r, &in, 16<<10) {
		return "", "", false
	}
	return strings.TrimSpace(in.Source), strings.TrimSpace(in.Target), true
}

// Create handles POST /api/admin/redirects.
func (s *Service) Create(w http.ResponseWriter, r *http.Request) {
	st := s.store(w)
	if st == nil {
		return
	}
	source, target, ok := readInput(w, r)
	if !ok {
		return
	}
	item, err := st.CreateRedirect(r.Context(), source, target)
	if err != nil {
		writeError(w, err)
		return
	}
	httpx.WriteCreated(w, item)
}

// Update handles PUT /api/admin/redirects/{id}.
func (s *Service) Update(w http.ResponseWriter, r *http.Request) {
	st := s.store(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "跳转规则 ID 无效")
		return
	}
	source, target, ok := readInput(w, r)
	if !ok {
		return
	}
	item, err := st.UpdateRedirect(r.Context(), id, source, target)
	if err != nil {
		writeError(w, err)
		return
	}
	httpx.WriteOK(w, item, nil)
}

// Delete handles DELETE /api/admin/redirects/{id}.
func (s *Service) Delete(w http.ResponseWriter, r *http.Request) {
	st := s.store(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "跳转规则 ID 无效")
		return
	}
	if err := st.DeleteRedirect(r.Context(), id); err != nil {
		writeError(w, err)
		return
	}
	httpx.WriteOK(w, map[string]any{"deleted": true}, nil)
}

// Resolve follows manual/auto rules, validating auto targets. It returns ""
// when no active redirect applies.
func (s *Service) Resolve(r *http.Request) string {
	if s.db == nil {
		return ""
	}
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

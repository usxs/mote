package server

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/usxs/mote/internal/store"
	"github.com/usxs/mote/internal/textutil"
)

// ---------------- Navigation ----------------

type navItemView struct {
	ID          int64  `json:"id"`
	GroupID     int64  `json:"group_id"`
	Name        string `json:"name"`
	URL         string `json:"url"`
	Icon        string `json:"icon"`
	Favicon     string `json:"favicon,omitempty"`
	Initial     string `json:"initial"`
	IconKind    string `json:"icon_kind"` // custom | favicon | initial
	Description string `json:"description"`
	Sort        int    `json:"sort"`
}

type navGroupView struct {
	ID          int64         `json:"id"`
	Name        string        `json:"name"`
	Slug        string        `json:"slug"`
	Description string        `json:"description"`
	Sort        int           `json:"sort"`
	Collapsed   bool          `json:"collapsed"`
	ItemCount   int           `json:"item_count"`
	Items       []navItemView `json:"items"`
}

func resolveNavItem(item store.NavItem) navItemView {
	view := navItemView{
		ID: item.ID, GroupID: item.GroupID, Name: item.Name, URL: item.URL,
		Icon: item.Icon, Description: item.Description, Sort: item.Sort,
		Initial: textutil.Initial(item.Name),
	}
	switch {
	case strings.TrimSpace(item.Icon) != "":
		view.IconKind = "custom"
	case faviconURL(item.URL) != "":
		view.Favicon = faviconURL(item.URL)
		view.IconKind = "favicon"
	default:
		view.IconKind = "initial"
	}
	return view
}

func faviconURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "#") {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host + "/favicon.ico"
}

func (s *Server) handlePublicNav(w http.ResponseWriter, r *http.Request) {
	if s.requireStore(w) == nil {
		return
	}
	out, err := s.publicNavGroups(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, out, nil)
}

func (s *Server) publicNavGroups(ctx context.Context) ([]navGroupView, error) {
	st := s.db()
	if st == nil {
		return nil, store.ErrNotFound
	}
	groups, err := st.ListNavGroups(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]navGroupView, 0, len(groups))
	for _, g := range groups {
		out = append(out, buildPublicNavGroup(g))
	}
	return out, nil
}

func buildPublicNavGroup(g store.NavGroup) navGroupView {
	view := navGroupView{ID: g.ID, Name: g.Name, Slug: g.Slug, Description: g.Description, Sort: g.Sort, Collapsed: g.Collapsed, ItemCount: len(g.Items)}
	view.Items = make([]navItemView, 0, len(g.Items))
	for _, item := range g.Items {
		view.Items = append(view.Items, resolveNavItem(item))
	}
	return view
}

func (s *Server) handlePublicNavGroup(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	group, err := st.GetNavGroupBySlug(r.Context(), strings.TrimSpace(r.PathValue("slug")))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, buildPublicNavGroup(*group), nil)
}

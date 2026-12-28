package server

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"
)

const (
	menuSettingsKey = "site.menu"
	menuMaxItems    = 12
	menuMaxChildren = 20
)

// MenuItem is one entry in the public header. Type is "system" for the seven
// built-in pages and "custom" for admin-created links. Children are one level
// deep and may only be custom links.
type MenuItem struct {
	Key      string     `json:"key"`
	Type     string     `json:"type"`
	Name     string     `json:"name"`
	URL      string     `json:"url,omitempty"`
	Target   string     `json:"target,omitempty"`
	Hidden   bool       `json:"hidden,omitempty"`
	Children []MenuItem `json:"children,omitempty"`
}

// MenuConfig is the persisted site.menu payload.
type MenuConfig struct {
	Items []MenuItem `json:"items"`
}

// SystemMenuItem describes an immutable built-in destination. Admins may
// rename, hide or remove it, but never change its URL.
type SystemMenuItem struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	URL    string `json:"url"`
	Module string `json:"module,omitempty"`
}

func systemMenuDefinitions() []SystemMenuItem {
	return []SystemMenuItem{
		{Key: "home", Name: "首页", URL: "/"},
		{Key: "moments", Name: "瞬间", URL: "/moments"},
		{Key: "links", Name: "友链", URL: "/links", Module: "links"},
		{Key: "detection", Name: "检测", URL: "/detection", Module: "probe"},
		{Key: "nav", Name: "导航", URL: "/nav"},
		{Key: "archive", Name: "归档", URL: "/archive"},
		{Key: "search", Name: "搜索", URL: "/search"},
	}
}

func defaultMenuConfig() MenuConfig {
	defs := systemMenuDefinitions()
	items := make([]MenuItem, 0, len(defs))
	for _, def := range defs {
		items = append(items, MenuItem{
			Key:    def.Key,
			Type:   "system",
			Name:   def.Name,
			URL:    def.URL,
			Target: "_self",
		})
	}
	return MenuConfig{Items: items}
}

func systemMenuByKey(key string) (SystemMenuItem, bool) {
	for _, def := range systemMenuDefinitions() {
		if def.Key == key {
			return def, true
		}
	}
	return SystemMenuItem{}, false
}

// loadMenuConfig returns a normalized menu. Invalid or missing saved data
// falls back to the complete default menu, which is also the safety net for a
// half-written settings row.
func (s *Server) loadMenuConfig() MenuConfig {
	st := s.db()
	if st == nil {
		return defaultMenuConfig()
	}
	raw := strings.TrimSpace(st.Setting(menuSettingsKey, ""))
	if raw == "" {
		return defaultMenuConfig()
	}
	var cfg MenuConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return defaultMenuConfig()
	}
	cfg, err := normalizeMenuConfig(cfg)
	if err != nil {
		return defaultMenuConfig()
	}
	return cfg
}

func normalizeMenuConfig(cfg MenuConfig) (MenuConfig, error) {
	var out []MenuItem
	seenSystem := make(map[string]bool)
	seenKeys := make(map[string]bool)
	// Reserve built-in keys so a normalized custom key can never shadow one.
	for _, def := range systemMenuDefinitions() {
		seenKeys[def.Key] = true
	}
	customCount := 0

	for _, raw := range cfg.Items {
		item := raw
		item.Name = strings.TrimSpace(item.Name)
		item.URL = strings.TrimSpace(item.URL)
		item.Target = normalizeMenuTarget(item.Target)

		if item.Type == "system" || item.Key != "" && systemDefExists(item.Key) {
			def, ok := systemMenuByKey(item.Key)
			if !ok || seenSystem[def.Key] {
				continue
			}
			seenSystem[def.Key] = true
			item.Key = def.Key
			item.Type = "system"
			item.URL = def.URL
			item.Target = "_self"
			if item.Name == "" {
				item.Name = def.Name
			}
			item.Name = clampRunes(item.Name, 24)
			item.Children = normalizeMenuChildren(item.Children, seenKeys)
			if def.Key == "home" {
				item.Hidden = false
			}
			out = append(out, item)
			continue
		}

		if item.Type != "" && item.Type != "custom" {
			continue
		}
		item.Type = "custom"
		item.Key = uniqueMenuKey(normalizeMenuKey(item.Key, customCount), seenKeys)
		customCount++
		seenKeys[item.Key] = true
		if item.Name == "" || item.URL == "" || !safeMenuURL(item.URL) {
			continue
		}
		item.Name = clampRunes(item.Name, 24)
		item.Children = normalizeMenuChildren(item.Children, seenKeys)
		out = append(out, item)
	}

	// Home is mandatory and always first. Other system pages may be removed;
	// a missing home is recovered so the header can never become unusable.
	home := MenuItem{Key: "home", Type: "system", Name: "首页", URL: "/", Target: "_self"}
	for _, item := range out {
		if item.Key == "home" {
			home.Name = item.Name
			home.Hidden = false
			break
		}
	}
	if !seenSystem["home"] {
		out = append([]MenuItem{home}, out...)
		seenSystem["home"] = true
	} else {
		// Move whatever home entry exists to the front.
		for i, item := range out {
			if item.Key == "home" {
				if i > 0 {
					out = append([]MenuItem{item}, append(out[:i], out[i+1:]...)...)
				}
				break
			}
		}
	}
	if len(out) > menuMaxItems {
		out = out[:menuMaxItems]
	}
	if len(out) == 0 {
		return defaultMenuConfig(), nil
	}
	return MenuConfig{Items: out}, nil
}

func normalizeMenuChildren(children []MenuItem, seenKeys map[string]bool) []MenuItem {
	out := make([]MenuItem, 0, len(children))
	for i, raw := range children {
		if len(out) >= menuMaxChildren {
			break
		}
		item := raw
		if item.Type == "system" || (item.Key != "" && systemDefExists(item.Key)) {
			continue
		}
		item.Type = "custom"
		item.Name = clampRunes(strings.TrimSpace(item.Name), 24)
		item.URL = strings.TrimSpace(item.URL)
		if item.Name == "" || item.URL == "" || !safeMenuURL(item.URL) {
			continue
		}
		item.Key = uniqueMenuKey(normalizeMenuKey(item.Key, i), seenKeys)
		seenKeys[item.Key] = true
		item.Target = normalizeMenuTarget(item.Target)
		item.Children = nil
		out = append(out, item)
	}
	return out
}

func systemDefExists(key string) bool {
	_, ok := systemMenuByKey(key)
	return ok
}

func normalizeMenuKey(key string, index int) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return fmt.Sprintf("custom-%d", index+1)
	}
	var b strings.Builder
	for _, r := range key {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		}
		if b.Len() >= 64 {
			break
		}
	}
	if b.Len() == 0 {
		return fmt.Sprintf("custom-%d", index+1)
	}
	return b.String()
}

// uniqueMenuKey guarantees that a sanitized key is not already in use. The
// suffix is deliberately readable so an admin can still recognize the entry
// in the raw settings row.
func uniqueMenuKey(base string, seen map[string]bool) string {
	if base == "" {
		base = "custom"
	}
	if !seen[base] {
		return base
	}
	for n := 2; ; n++ {
		candidate := fmt.Sprintf("%s-%d", base, n)
		if !seen[candidate] {
			return candidate
		}
	}
}

func normalizeMenuTarget(target string) string {
	if strings.EqualFold(strings.TrimSpace(target), "_blank") {
		return "_blank"
	}
	return "_self"
}

func clampRunes(value string, max int) string {
	if utf8.RuneCountInString(value) <= max {
		return value
	}
	runes := []rune(value)
	return string(runes[:max])
}

// safeMenuURL accepts site-relative paths and http(s) links only. Protocol
// relative URLs and script-capable schemes are rejected at the trust boundary.
func safeMenuURL(raw string) bool {
	if raw == "" || len(raw) > 500 {
		return false
	}
	if strings.HasPrefix(raw, "/") {
		if strings.HasPrefix(raw, "//") || strings.HasPrefix(raw, "/\\") {
			return false
		}
		parsed, err := url.Parse(raw)
		return err == nil && parsed.Scheme == "" && parsed.Host == ""
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return false
	}
	return parsed.Scheme == "http" || parsed.Scheme == "https"
}

// visibleMenu applies module switches and hidden flags for public rendering.
func (s *Server) visibleMenu() MenuConfig {
	cfg := s.loadMenuConfig()
	modules := s.modulesPayload()
	items := make([]MenuItem, 0, len(cfg.Items))
	for _, item := range cfg.Items {
		if item.Hidden || item.Key == "" {
			continue
		}
		if item.Type == "system" {
			def, ok := systemMenuByKey(item.Key)
			if !ok {
				continue
			}
			if def.Module == "links" && !modules["links"] {
				continue
			}
			if def.Module == "probe" && !modules["probe"] && !modules["monitor"] {
				continue
			}
			if !s.systemMenuHasContent(item.Key) {
				continue
			}
		}
		children := make([]MenuItem, 0, len(item.Children))
		for _, child := range item.Children {
			if !child.Hidden {
				children = append(children, child)
			}
		}
		item.Children = children
		items = append(items, item)
	}
	return MenuConfig{Items: items}
}

// systemMenuHasContent keeps header links away from public routes that now
// return 404 because their section has no content yet. On a database error we
// keep the link instead of hiding navigation; the route itself reports 5xx.
func (s *Server) systemMenuHasContent(key string) bool {
	st := s.db()
	if st == nil {
		return true
	}
	ctx := context.Background()
	switch key {
	case "moments":
		items, err := st.ListMoments(ctx, true)
		return err != nil || len(items) > 0
	case "links":
		// /links also serves as the friend-link application entry, so it stays
		// reachable even before the first approved link exists.
		return true
	case "nav":
		groups, err := s.publicNavGroups(ctx)
		if err != nil {
			return true
		}
		for _, group := range groups {
			if len(group.Items) > 0 {
				return true
			}
		}
		return false
	case "archive":
		buckets, err := st.Archive(ctx)
		if err != nil {
			return true
		}
		for _, bucket := range buckets {
			if bucket.Count > 0 {
				return true
			}
		}
		return false
	default:
		return true
	}
}

// normalizeMenuPath matches the theme's location.pathname comparison: keep
// the root slash and ignore trailing slashes only.
func normalizeMenuPath(value string) string {
	if value == "" {
		return "/"
	}
	for len(value) > 1 && strings.HasSuffix(value, "/") {
		value = strings.TrimSuffix(value, "/")
	}
	if !strings.HasPrefix(value, "/") {
		value = "/" + value
	}
	return value
}

// activeMenuKeyForPath maps article/detail routes to home and system pages to
// their own key, matching the theme's activeNavFor fallback.
func activeMenuKeyForPath(currentPath string) string {
	switch normalizeMenuPath(currentPath) {
	case "/moments":
		return "moments"
	case "/links":
		return "links"
	case "/detection", "/probe":
		return "detection"
	case "/nav":
		return "nav"
	case "/archive":
		return "archive"
	case "/search":
		return "search"
	default:
		return "home"
	}
}

// menuItemLinkPath returns the normalized same-origin pathname for a menu URL.
// External links and malformed URLs never participate in active matching.
func menuItemLinkPath(rawURL, origin string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Path == "" || !strings.HasPrefix(parsed.Path, "/") {
		return ""
	}
	if parsed.Scheme != "" || parsed.Host != "" {
		normalizedOrigin := strings.TrimRight(strings.TrimSpace(origin), "/")
		if normalizedOrigin == "" || !strings.EqualFold(parsed.Scheme+"://"+parsed.Host, normalizedOrigin) {
			return ""
		}
	}
	return normalizeMenuPath(parsed.Path)
}

type menuRenderState struct {
	currentPath string
	origin      string
	activeKey   string
	hasExact    bool
}

func newMenuRenderState(cfg MenuConfig, currentPath, origin string) menuRenderState {
	if currentPath == "" {
		return menuRenderState{}
	}
	current := normalizeMenuPath(currentPath)
	state := menuRenderState{
		currentPath: current,
		origin:      origin,
		activeKey:   activeMenuKeyForPath(current),
	}
	var hasExact func(MenuItem) bool
	hasExact = func(item MenuItem) bool {
		if item.Hidden {
			return false
		}
		if menuItemLinkPath(item.URL, origin) == current {
			return true
		}
		for _, child := range item.Children {
			if hasExact(child) {
				return true
			}
		}
		return false
	}
	for _, item := range cfg.Items {
		if hasExact(item) {
			state.hasExact = true
			break
		}
	}
	return state
}

func (state menuRenderState) itemActive(item MenuItem) bool {
	if state.currentPath == "" || item.Hidden {
		return false
	}
	if state.hasExact {
		return menuItemLinkPath(item.URL, state.origin) == state.currentPath
	}
	return item.Type == "system" && item.Key == state.activeKey
}

func renderMenuHTML(cfg MenuConfig) string {
	return renderMenuHTMLForPath(cfg, "", "")
}

func renderMenuHTMLForPath(cfg MenuConfig, currentPath, origin string) string {
	state := newMenuRenderState(cfg, currentPath, origin)
	var b strings.Builder
	for _, item := range cfg.Items {
		if item.Hidden {
			continue
		}
		if len(item.Children) > 0 {
			parentActive := state.itemActive(item)
			var childrenHTML strings.Builder
			childActive := false
			for _, child := range item.Children {
				if child.Hidden {
					continue
				}
				active := state.itemActive(child)
				if active {
					childActive = true
				}
				childrenHTML.WriteString(menuLinkHTML(child, true, "", active))
			}
			dropdownClass := "nav-dropdown"
			if parentActive || childActive {
				dropdownClass += " is-active"
			}
			b.WriteString(`<div class="`)
			b.WriteString(dropdownClass)
			b.WriteString(`" data-nav-dropdown>`)
			b.WriteString(menuLinkHTML(item, false, "nav-dropdown-link", parentActive))
			b.WriteString(`<button type="button" class="nav-dropdown-toggle" aria-expanded="false" aria-haspopup="true" aria-label="展开「`)
			b.WriteString(html.EscapeString(item.Name))
			b.WriteString(`」子菜单">`)
			b.WriteString(`<svg class="nav-dropdown-chevron" viewBox="0 0 24 24" width="14" height="14" aria-hidden="true" focusable="false"><path d="m6 9 6 6 6-6" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg>`)
			b.WriteString(`</button><div class="nav-dropdown-menu" hidden>`)
			b.WriteString(childrenHTML.String())
			b.WriteString(`</div></div>`)
			continue
		}
		b.WriteString(menuLinkHTML(item, false, "", state.itemActive(item)))
	}
	return b.String()
}

func menuLinkHTML(item MenuItem, child bool, class string, active bool) string {
	var b strings.Builder
	b.WriteString(`<a href="`)
	b.WriteString(html.EscapeString(item.URL))
	b.WriteString(`"`)
	if class != "" {
		b.WriteString(` class="`)
		b.WriteString(html.EscapeString(class))
		b.WriteString(`"`)
	}
	if item.Type == "system" {
		b.WriteString(` data-nav="`)
		b.WriteString(html.EscapeString(item.Key))
		b.WriteString(`"`)
	}
	if child {
		b.WriteString(` data-menu-child="1"`)
	}
	if item.Target == "_blank" {
		b.WriteString(` target="_blank" rel="noopener noreferrer"`)
	}
	if active {
		b.WriteString(` aria-current="page"`)
	}
	b.WriteString(`>`)
	b.WriteString(html.EscapeString(item.Name))
	b.WriteString(`</a>`)
	return b.String()
}

func injectMenu(data []byte, menu MenuConfig) []byte {
	return injectMenuForPath(data, menu, "", "")
}

func injectMenuForPath(data []byte, menu MenuConfig, currentPath, origin string) []byte {
	return []byte(strings.ReplaceAll(string(data), "{{MOTE_NAV}}", renderMenuHTMLForPath(menu, currentPath, origin)))
}

func (s *Server) handleAdminMenu(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		cfg := s.loadMenuConfig()
		defaults := make(map[string]string)
		for _, def := range systemMenuDefinitions() {
			defaults[def.Key] = def.Name
		}
		writeOK(w, map[string]any{
			"items":    cfg.Items,
			"defaults": defaults,
			"system":   systemMenuDefinitions(),
			"demo":     s.demo,
		}, nil)
	case http.MethodPut:
		var req MenuConfig
		if !decodeJSON(w, r, &req, 128<<10) {
			return
		}
		cfg, err := normalizeMenuConfig(req)
		if err != nil {
			writeFail(w, http.StatusBadRequest, "invalid_menu", err.Error())
			return
		}
		raw, err := json.Marshal(cfg)
		if err != nil {
			writeFail(w, http.StatusInternalServerError, "invalid_menu", "菜单数据无法保存")
			return
		}
		st := s.requireStore(w)
		if st == nil {
			return
		}
		if err := st.SetSettings(r.Context(), map[string]string{menuSettingsKey: string(raw)}); err != nil {
			writeStoreError(w, err)
			return
		}
		writeOK(w, map[string]any{"items": cfg.Items}, nil)
	default:
		w.Header().Set("Allow", "GET, PUT")
		writeFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "请求方法不被允许")
	}
}

func (s *Server) handlePublicMenu(w http.ResponseWriter, r *http.Request) {
	writeOK(w, s.visibleMenu(), nil)
}

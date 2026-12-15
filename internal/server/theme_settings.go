package server

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/usxs/mote/internal/theme"
)

// Theme settings are declarative: a theme ships its form schema in theme.json,
// and the admin UI renders it without theme-specific code. The built-in theme
// exposes a small schema backed by the existing site.* keys, so moving those
// controls into the theme screen does not change how the frontend reads them.

type themeSettingFieldView struct {
	theme.Setting
	Value any `json:"value"`
}

type themeSettingGroupView struct {
	Key         string                  `json:"key"`
	Label       string                  `json:"label"`
	Description string                  `json:"description,omitempty"`
	Fields      []themeSettingFieldView `json:"fields"`
}

type themeSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Author      string `json:"author"`
	Description string `json:"description"`
	Preview     string `json:"preview"`
	External    bool   `json:"external"`
}

type themeSettingsPayload struct {
	Theme  themeSummary            `json:"theme"`
	Groups []themeSettingGroupView `json:"groups"`
}

type themeSettingsRequest struct {
	ThemeID string                     `json:"theme_id,omitempty"`
	Values  map[string]json.RawMessage `json:"values"`
}

func float64Ptr(v float64) *float64 { return &v }

func defaultThemeSettingGroups() []theme.SettingGroup {
	return []theme.SettingGroup{
		{
			Key:         "hero",
			Label:       "首页 Hero",
			Description: "首次访问首页时展示的欢迎页，直接使用站点标题、描述和 Logo。",
			Fields: []theme.Setting{
				{
					Key: "hero_enabled", Label: "启用首页 Hero", Type: "boolean", Default: true,
					Help: "首页 Hero 每个浏览器只展示一次；关闭后首页直接展示文章列表。",
				},
			},
		},
		{
			Key:         "listing",
			Label:       "列表与分页",
			Description: "控制首页、归档、分类和标签页每页显示的内容数量。",
			Fields: []theme.Setting{
				{
					Key: "posts_per_page", Label: "首页每页文章数", Type: "number",
					Default: float64(10), Min: float64Ptr(1), Max: float64Ptr(50), Integer: true, Unit: "篇",
					Help: "1 – 50。公开 API 与首页共用该值。",
				},
				{
					Key: "archive_per_page", Label: "归档页每页条数", Type: "number",
					Default: float64(30), Min: float64Ptr(1), Max: float64Ptr(100), Integer: true, Unit: "篇",
				},
				{
					Key: "category_per_page", Label: "分类页每页条数", Type: "number",
					Default: float64(10), Min: float64Ptr(1), Max: float64Ptr(100), Integer: true, Unit: "篇",
				},
				{
					Key: "tag_per_page", Label: "标签页每页条数", Type: "number",
					Default: float64(10), Min: float64Ptr(1), Max: float64Ptr(100), Integer: true, Unit: "篇",
				},
			},
		},
		{
			Key:         "cover",
			Label:       "文章封面",
			Description: "没有自定义封面的文章如何使用默认视觉。",
			Fields: []theme.Setting{
				{
					Key: "default_cover", Label: "启用默认封面", Type: "boolean", Default: false,
					Help: "开启后，没有自定义封面的文章会自动使用内置预设封面；已有封面不受影响。",
				},
			},
		},
		{
			Key:         "footer",
			Label:       "页脚信息",
			Description: "显示在默认主题页脚。留空时只显示站点名称。",
			Fields: []theme.Setting{
				{
					Key: "footer", Label: "页脚说明", Type: "text", Default: "",
					MaxLength: 200, Placeholder: "例如：保持好奇，持续记录。",
				},
				{
					Key: "copyright", Label: "版权信息", Type: "text", Default: "",
					MaxLength: 200, Placeholder: "© 2026 Mote",
				},
				{
					Key: "icp", Label: "ICP 备案号", Type: "text", Default: "",
					MaxLength: 80, Placeholder: "例如：京ICP备00000000号",
				},
			},
		},
	}
}

func (s *Server) handlePublicThemeSettings(w http.ResponseWriter, r *http.Request) {
	payload, err := s.themeSettingsPayload()
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, payload, nil)
}

func (s *Server) handleAdminGetThemeSettings(w http.ResponseWriter, r *http.Request) {
	payload, err := s.themeSettingsPayload()
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, payload, nil)
}

func (s *Server) handleAdminSaveThemeSettings(w http.ResponseWriter, r *http.Request) {
	var req themeSettingsRequest
	if !decodeJSON(w, r, &req, 128<<10) {
		return
	}
	activeID := s.activeThemeID()
	if req.ThemeID != "" && req.ThemeID != activeID {
		writeFail(w, http.StatusConflict, "theme_changed", "当前主题已切换，请刷新后重试")
		return
	}
	t, err := s.themes.Get(activeID)
	if err != nil {
		writeFail(w, http.StatusNotFound, "theme_not_found", "当前主题不存在或已损坏")
		return
	}
	groups := themeSettingGroups(t)
	fields := make(map[string]theme.Setting)
	for _, group := range groups {
		for _, f := range group.Fields {
			fields[f.Key] = f
		}
	}
	if len(req.Values) == 0 {
		writeFail(w, http.StatusBadRequest, "invalid_settings", "没有需要保存的设置")
		return
	}
	for key := range req.Values {
		if _, ok := fields[key]; !ok {
			writeFail(w, http.StatusBadRequest, "invalid_settings", "未知的主题设置项: "+key)
			return
		}
	}
	keys := make([]string, 0, len(req.Values))
	for key := range req.Values {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	if !t.External {
		if err := s.saveDefaultThemeSettings(r, req.Values, fields); err != nil {
			s.badRequest(w, err.Error())
			return
		}
	} else {
		updates := make(map[string]string, len(req.Values))
		for _, key := range keys {
			f := fields[key]
			_, stored, err := decodeThemeSettingInput(f, req.Values[key])
			if err != nil {
				s.badRequest(w, err.Error())
				return
			}
			updates[themeSettingStorageKey(t.ID, key)] = stored
		}
		st := s.requireStore(w)
		if st == nil {
			return
		}
		if err := st.SetSettings(r.Context(), updates); err != nil {
			writeStoreError(w, err)
			return
		}
	}

	payload, err := s.themeSettingsPayload()
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, payload, nil)
}

func (s *Server) saveDefaultThemeSettings(r *http.Request, values map[string]json.RawMessage, fields map[string]theme.Setting) error {
	sc, err := s.siteSettings()
	if err != nil {
		return err
	}
	for key, raw := range values {
		f := fields[key]
		value, _, err := decodeThemeSettingInput(f, raw)
		if err != nil {
			return err
		}
		switch key {
		case "hero_enabled":
			sc.HeroEnabled = value.(bool)
		case "posts_per_page":
			sc.PostsPerPage = int(value.(float64))
		case "archive_per_page":
			sc.ArchivePerPage = int(value.(float64))
		case "category_per_page":
			sc.CategoryPerPage = int(value.(float64))
		case "tag_per_page":
			sc.TagPerPage = int(value.(float64))
		case "default_cover":
			sc.DefaultCover = value.(bool)
		case "footer":
			sc.Footer = value.(string)
		case "copyright":
			sc.Copyright = value.(string)
		case "icp":
			sc.ICP = value.(string)
		default:
			return fmt.Errorf("未知的主题设置项: %s", key)
		}
	}
	return s.saveSiteSettings(r.Context(), sc)
}

func themeSettingGroups(t theme.Theme) []theme.SettingGroup {
	if t.External {
		return t.Settings
	}
	return defaultThemeSettingGroups()
}

func themeSummaryOf(t theme.Theme) themeSummary {
	return themeSummary{
		ID: t.ID, Name: t.Name, Version: t.Version, Author: t.Author,
		Description: t.Description, Preview: t.Preview, External: t.External,
	}
}

func (s *Server) themeSettingsPayload() (themeSettingsPayload, error) {
	id := s.activeThemeID()
	t, err := s.themes.Get(id)
	if err != nil {
		t, err = s.themes.Get(theme.DefaultID)
		if err != nil {
			return themeSettingsPayload{}, err
		}
	}
	groups := themeSettingGroups(t)
	out := themeSettingsPayload{Theme: themeSummaryOf(t), Groups: make([]themeSettingGroupView, 0, len(groups))}
	if !t.External {
		sc, err := s.siteSettings()
		if err != nil {
			return themeSettingsPayload{}, err
		}
		for _, group := range groups {
			view := themeSettingGroupView{Key: group.Key, Label: group.Label, Description: group.Description}
			for _, f := range group.Fields {
				view.Fields = append(view.Fields, themeSettingFieldView{Setting: f, Value: defaultThemeSettingValue(sc, f)})
			}
			out.Groups = append(out.Groups, view)
		}
		return out, nil
	}

	st := s.db()
	stored := map[string]string{}
	if st != nil {
		stored = st.Settings()
	}
	for _, group := range groups {
		view := themeSettingGroupView{Key: group.Key, Label: group.Label, Description: group.Description}
		for _, f := range group.Fields {
			view.Fields = append(view.Fields, themeSettingFieldView{
				Setting: f,
				Value:   storedThemeSettingValue(f, stored[themeSettingStorageKey(t.ID, f.Key)]),
			})
		}
		out.Groups = append(out.Groups, view)
	}
	return out, nil
}

func defaultThemeSettingValue(sc SiteConfig, f theme.Setting) any {
	switch f.Key {
	case "hero_enabled":
		return sc.HeroEnabled
	case "posts_per_page":
		return float64(sc.PostsPerPage)
	case "archive_per_page":
		return float64(sc.ArchivePerPage)
	case "category_per_page":
		return float64(sc.CategoryPerPage)
	case "tag_per_page":
		return float64(sc.TagPerPage)
	case "default_cover":
		return sc.DefaultCover
	case "footer":
		return sc.Footer
	case "copyright":
		return sc.Copyright
	case "icp":
		return sc.ICP
	default:
		return f.Default
	}
}

func themeSettingStorageKey(themeID, key string) string {
	return "theme." + themeID + "." + key
}

// decodeThemeSettingInput validates one admin-submitted value and returns both
// its JSON representation and the compact string kept in the settings table.
func decodeThemeSettingInput(f theme.Setting, raw json.RawMessage) (any, string, error) {
	label := f.Label
	if label == "" {
		label = f.Key
	}
	switch f.Type {
	case "boolean":
		var b bool
		if err := json.Unmarshal(raw, &b); err != nil {
			var s string
			if json.Unmarshal(raw, &s) != nil {
				return nil, "", fmt.Errorf("%s 必须是布尔值", label)
			}
			parsed, err := strconv.ParseBool(strings.TrimSpace(s))
			if err != nil {
				return nil, "", fmt.Errorf("%s 必须是布尔值", label)
			}
			b = parsed
		}
		return b, strconv.FormatBool(b), nil
	case "number":
		var n float64
		if err := json.Unmarshal(raw, &n); err != nil {
			var s string
			if json.Unmarshal(raw, &s) != nil {
				return nil, "", fmt.Errorf("%s 必须是数字", label)
			}
			parsed, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
			if err != nil {
				return nil, "", fmt.Errorf("%s 必须是数字", label)
			}
			n = parsed
		}
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return nil, "", fmt.Errorf("%s 必须是有效数字", label)
		}
		if f.Integer && math.Trunc(n) != n {
			return nil, "", fmt.Errorf("%s 必须是整数", label)
		}
		if f.Min != nil && n < *f.Min {
			return nil, "", fmt.Errorf("%s 不能小于 %s", label, formatSettingNumber(*f.Min))
		}
		if f.Max != nil && n > *f.Max {
			return nil, "", fmt.Errorf("%s 不能大于 %s", label, formatSettingNumber(*f.Max))
		}
		if f.Integer {
			i := int64(n)
			return float64(i), strconv.FormatInt(i, 10), nil
		}
		return n, strconv.FormatFloat(n, 'f', -1, 64), nil
	}

	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, "", fmt.Errorf("%s 必须是文本", label)
	}
	s = strings.TrimSpace(s)
	maxLen := f.MaxLength
	if maxLen <= 0 {
		switch f.Type {
		case "textarea":
			maxLen = 5000
		case "url":
			maxLen = 500
		case "color":
			maxLen = 32
		default:
			maxLen = 500
		}
	}
	if len([]rune(s)) > maxLen {
		return nil, "", fmt.Errorf("%s 不能超过 %d 个字符", label, maxLen)
	}
	switch f.Type {
	case "select":
		for _, opt := range f.Options {
			if opt.Value == s {
				return s, s, nil
			}
		}
		return nil, "", fmt.Errorf("%s 的取值无效", label)
	case "url":
		if s != "" && !validHTTPURL(s) {
			return nil, "", fmt.Errorf("%s 必须是 http(s) 地址或站内 / 路径", label)
		}
	case "color":
		if s != "" && !validHexColor(s) {
			return nil, "", fmt.Errorf("%s 必须是十六进制颜色，例如 #1f6feb", label)
		}
	}
	return s, s, nil
}

func validHexColor(raw string) bool {
	if len(raw) != 4 && len(raw) != 7 {
		return false
	}
	if raw[0] != '#' {
		return false
	}
	for _, r := range raw[1:] {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return false
		}
	}
	return true
}

func formatSettingNumber(v float64) string {
	if v == math.Trunc(v) {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// storedThemeSettingValue converts a persisted string back to the type declared
// by the schema. Values that no longer validate (for example after a theme
// update) gracefully fall back to the schema default.
func storedThemeSettingValue(f theme.Setting, raw string) any {
	if raw == "" {
		return f.Default
	}
	switch f.Type {
	case "boolean":
		v, err := strconv.ParseBool(raw)
		if err != nil {
			return f.Default
		}
		return v
	case "number":
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return f.Default
		}
		if f.Integer && math.Trunc(v) != v {
			return f.Default
		}
		if f.Min != nil && v < *f.Min || f.Max != nil && v > *f.Max {
			return f.Default
		}
		return v
	case "select":
		for _, opt := range f.Options {
			if opt.Value == raw {
				return raw
			}
		}
		return f.Default
	default:
		return raw
	}
}

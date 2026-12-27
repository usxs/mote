package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/usxs/mote/internal/theme"
)

// Theme settings are declarative: a theme ships its form schema in theme.json,
// and the admin UI renders it without theme-specific code. Values are stored
// under theme.<id>.<key> in the settings table so they survive theme updates.
// Site-level settings (pagination, footer, default cover) remain part of the
// backend's site settings and are no longer written by this screen.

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
	ID           string `json:"id"`
	Name         string `json:"name"`
	Version      string `json:"version"`
	Author       string `json:"author"`
	Description  string `json:"description"`
	Preview      string `json:"preview"`
	Repository   string `json:"repository,omitempty"`
	ReleaseAsset string `json:"release_asset,omitempty"`
	External     bool   `json:"external"`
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

var errNoActiveTheme = errors.New("no active theme")

func (s *Server) writeThemeSettingsError(w http.ResponseWriter, err error) {
	if errors.Is(err, errNoActiveTheme) {
		writeFail(w, http.StatusNotFound, "theme_not_found", "尚未安装或启用任何主题")
		return
	}
	writeStoreError(w, err)
}

func (s *Server) handlePublicThemeSettings(w http.ResponseWriter, r *http.Request) {
	payload, err := s.themeSettingsPayload()
	if err != nil {
		s.writeThemeSettingsError(w, err)
		return
	}
	writeOK(w, payload, nil)
}

func (s *Server) handleAdminGetThemeSettings(w http.ResponseWriter, r *http.Request) {
	payload, err := s.themeSettingsPayload()
	if err != nil {
		s.writeThemeSettingsError(w, err)
		return
	}
	writeOK(w, payload, nil)
}

func (s *Server) handleAdminSaveThemeSettings(w http.ResponseWriter, r *http.Request) {
	var req themeSettingsRequest
	if !decodeJSON(w, r, &req, 128<<10) {
		return
	}
	t, ok := s.activeTheme()
	if !ok {
		writeFail(w, http.StatusNotFound, "theme_not_found", "尚未安装或启用任何主题")
		return
	}
	activeID := t.ID
	if req.ThemeID != "" && req.ThemeID != activeID {
		writeFail(w, http.StatusConflict, "theme_changed", "当前主题已切换，请刷新后重试")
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

	st := s.requireStore(w)
	if st == nil {
		return
	}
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
	if err := st.SetSettings(r.Context(), updates); err != nil {
		writeStoreError(w, err)
		return
	}

	payload, err := s.themeSettingsPayload()
	if err != nil {
		s.writeThemeSettingsError(w, err)
		return
	}
	writeOK(w, payload, nil)
}

func themeSettingGroups(t theme.Theme) []theme.SettingGroup {
	return t.Settings
}

func themeSummaryOf(t theme.Theme) themeSummary {
	return themeSummary{
		ID: t.ID, Name: t.Name, Version: t.Version, Author: t.Author,
		Description: t.Description, Preview: t.Preview,
		Repository: t.Repository, ReleaseAsset: t.ReleaseAsset, External: t.External,
	}
}

func (s *Server) themeSettingsPayload() (themeSettingsPayload, error) {
	t, ok := s.activeTheme()
	if !ok {
		return themeSettingsPayload{}, errNoActiveTheme
	}
	groups := themeSettingGroups(t)
	out := themeSettingsPayload{Theme: themeSummaryOf(t), Groups: make([]themeSettingGroupView, 0, len(groups))}
	st := s.db()
	stored := map[string]string{}
	if st != nil {
		stored = st.Settings()
	}
	legacyHero := true
	if sc, err := s.siteSettings(); err == nil {
		legacyHero = sc.HeroEnabled
	}
	for _, group := range groups {
		view := themeSettingGroupView{Key: group.Key, Label: group.Label, Description: group.Description}
		for _, f := range group.Fields {
			raw := stored[themeSettingStorageKey(t.ID, f.Key)]
			value := storedThemeSettingValue(f, raw)
			if raw == "" && f.Key == "hero_enabled" {
				value = legacyHero
			}
			view.Fields = append(view.Fields, themeSettingFieldView{Setting: f, Value: value})
		}
		out.Groups = append(out.Groups, view)
	}
	return out, nil
}

// themeBooleanSetting resolves a boolean theme setting, falling back to the
// legacy site.hero_enabled value for themes migrated from the old built-in UI.
func (s *Server) themeBooleanSetting(t theme.Theme, key string) (bool, bool) {
	if strings.TrimSpace(key) == "" {
		return true, true
	}
	var field *theme.Setting
	for gi := range t.Settings {
		for fi := range t.Settings[gi].Fields {
			if t.Settings[gi].Fields[fi].Key == key {
				field = &t.Settings[gi].Fields[fi]
				break
			}
		}
		if field != nil {
			break
		}
	}
	if field == nil || field.Type != "boolean" {
		return false, false
	}
	raw := ""
	if st := s.db(); st != nil {
		raw = st.Setting(themeSettingStorageKey(t.ID, key), "")
	}
	if raw == "" && key == "hero_enabled" {
		if sc, err := s.siteSettings(); err == nil {
			return sc.HeroEnabled, true
		}
	}
	v, ok := storedThemeSettingValue(*field, raw).(bool)
	return v, ok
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

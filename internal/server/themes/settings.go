package themes

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/usxs/mote/internal/server/httpx"
	"github.com/usxs/mote/internal/theme"
)

// Theme settings are declarative: a theme ships its form schema in theme.json,
// and the admin UI renders it without theme-specific code. Values are stored
// under theme.<id>.<key> in the settings table so they survive theme updates.
// Site-level settings (pagination, footer, default cover) remain part of the
// backend's site settings and are no longer written by this screen.

// SettingFieldView pairs a schema field with its effective value.
type SettingFieldView struct {
	theme.Setting
	Value any `json:"value"`
}

// SettingGroupView is one rendered settings group.
type SettingGroupView struct {
	Key         string             `json:"key"`
	Label       string             `json:"label"`
	Description string             `json:"description,omitempty"`
	Fields      []SettingFieldView `json:"fields"`
}

// Summary is the public summary of the active theme.
type Summary struct {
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

// SettingsPayload is the theme settings API response.
type SettingsPayload struct {
	Theme  Summary            `json:"theme"`
	Groups []SettingGroupView `json:"groups"`
}

// SettingsRequest is the admin save request body.
type SettingsRequest struct {
	ThemeID string                     `json:"theme_id,omitempty"`
	Values  map[string]json.RawMessage `json:"values"`
}

// Float64Ptr returns a pointer to v.
func Float64Ptr(v float64) *float64 { return &v }

// ErrNoActiveTheme is returned when no usable theme is installed.
var ErrNoActiveTheme = errors.New("no active theme")

// WriteThemeSettingsError maps theme settings errors onto API responses.
func (s *Service) WriteThemeSettingsError(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrNoActiveTheme) {
		httpx.WriteFail(w, http.StatusNotFound, "theme_not_found", "尚未安装或启用任何主题")
		return
	}
	httpx.WriteStoreError(w, err)
}

// HandlePublicThemeSettings serves the active theme's settings payload.
func (s *Service) HandlePublicThemeSettings(w http.ResponseWriter, r *http.Request) {
	payload, err := s.SettingsPayload()
	if err != nil {
		s.WriteThemeSettingsError(w, err)
		return
	}
	httpx.WriteOK(w, payload, nil)
}

// HandleAdminGetThemeSettings serves the active theme's settings payload.
func (s *Service) HandleAdminGetThemeSettings(w http.ResponseWriter, r *http.Request) {
	payload, err := s.SettingsPayload()
	if err != nil {
		s.WriteThemeSettingsError(w, err)
		return
	}
	httpx.WriteOK(w, payload, nil)
}

// HandleAdminSaveThemeSettings validates and persists theme.<id>.<key> values.
func (s *Service) HandleAdminSaveThemeSettings(w http.ResponseWriter, r *http.Request) {
	var req SettingsRequest
	if !httpx.DecodeJSON(w, r, &req, 128<<10) {
		return
	}
	t, ok := s.ActiveTheme()
	if !ok {
		httpx.WriteFail(w, http.StatusNotFound, "theme_not_found", "尚未安装或启用任何主题")
		return
	}
	activeID := t.ID
	if req.ThemeID != "" && req.ThemeID != activeID {
		httpx.WriteFail(w, http.StatusConflict, "theme_changed", "当前主题已切换，请刷新后重试")
		return
	}
	groups := SettingGroups(t)
	fields := make(map[string]theme.Setting)
	for _, group := range groups {
		for _, f := range group.Fields {
			fields[f.Key] = f
		}
	}
	if len(req.Values) == 0 {
		httpx.WriteFail(w, http.StatusBadRequest, "invalid_settings", "没有需要保存的设置")
		return
	}
	for key := range req.Values {
		if _, ok := fields[key]; !ok {
			httpx.WriteFail(w, http.StatusBadRequest, "invalid_settings", "未知的主题设置项: "+key)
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
		_, stored, err := DecodeSettingInput(f, req.Values[key])
		if err != nil {
			httpx.BadRequest(w, err.Error())
			return
		}
		updates[SettingStorageKey(t.ID, key)] = stored
	}
	if err := st.SetSettings(r.Context(), updates); err != nil {
		httpx.WriteStoreError(w, err)
		return
	}

	payload, err := s.SettingsPayload()
	if err != nil {
		s.WriteThemeSettingsError(w, err)
		return
	}
	httpx.WriteOK(w, payload, nil)
}

// SettingGroups returns the declared setting groups for a theme.
func SettingGroups(t theme.Theme) []theme.SettingGroup {
	return t.Settings
}

// SummaryOf builds the public summary of a theme.
func SummaryOf(t theme.Theme) Summary {
	return Summary{
		ID: t.ID, Name: t.Name, Version: t.Version, Author: t.Author,
		Description: t.Description, Preview: t.Preview,
		Repository: t.Repository, ReleaseAsset: t.ReleaseAsset, External: t.External,
	}
}

// SettingsPayload builds the active theme's settings response with stored
// values and legacy hero fallback applied.
func (s *Service) SettingsPayload() (SettingsPayload, error) {
	t, ok := s.ActiveTheme()
	if !ok {
		return SettingsPayload{}, ErrNoActiveTheme
	}
	groups := SettingGroups(t)
	out := SettingsPayload{Theme: SummaryOf(t), Groups: make([]SettingGroupView, 0, len(groups))}
	st := s.db()
	stored := map[string]string{}
	if st != nil {
		stored = st.Settings()
	}
	legacyHero := true
	if enabled, err := s.heroEnabled(); err == nil {
		legacyHero = enabled
	}
	for _, group := range groups {
		view := SettingGroupView{Key: group.Key, Label: group.Label, Description: group.Description}
		for _, f := range group.Fields {
			raw := stored[SettingStorageKey(t.ID, f.Key)]
			value := StoredSettingValue(f, raw)
			if raw == "" && f.Key == "hero_enabled" {
				value = legacyHero
			}
			view.Fields = append(view.Fields, SettingFieldView{Setting: f, Value: value})
		}
		out.Groups = append(out.Groups, view)
	}
	return out, nil
}

// BooleanSetting resolves a boolean theme setting, falling back to the
// legacy site.hero_enabled value for themes migrated from the old built-in UI.
func (s *Service) BooleanSetting(t theme.Theme, key string) (bool, bool) {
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
		raw = st.Setting(SettingStorageKey(t.ID, key), "")
	}
	if raw == "" && key == "hero_enabled" {
		if enabled, err := s.heroEnabled(); err == nil {
			return enabled, true
		}
	}
	v, ok := StoredSettingValue(*field, raw).(bool)
	return v, ok
}

// SettingStorageKey returns the settings table key for a theme setting.
func SettingStorageKey(themeID, key string) string {
	return "theme." + themeID + "." + key
}

// DecodeSettingInput validates one admin-submitted value and returns both
// its JSON representation and the compact string kept in the settings table.
func DecodeSettingInput(f theme.Setting, raw json.RawMessage) (any, string, error) {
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
			return nil, "", fmt.Errorf("%s 不能小于 %s", label, FormatSettingNumber(*f.Min))
		}
		if f.Max != nil && n > *f.Max {
			return nil, "", fmt.Errorf("%s 不能大于 %s", label, FormatSettingNumber(*f.Max))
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

// validHTTPURL allows absolute http(s) URLs or site-relative paths.
func validHTTPURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return true
	}
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
		return true
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// ValidHexColor reports whether raw is a 3- or 6-digit hex color.
func ValidHexColor(raw string) bool {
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

func validHexColor(raw string) bool { return ValidHexColor(raw) }

// FormatSettingNumber renders a setting bound without trailing zeros.
func FormatSettingNumber(v float64) string {
	if v == math.Trunc(v) {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func formatSettingNumber(v float64) string { return FormatSettingNumber(v) }

// StoredSettingValue converts a persisted string back to the type declared
// by the schema. Values that no longer validate (for example after a theme
// update) gracefully fall back to the schema default.
func StoredSettingValue(f theme.Setting, raw string) any {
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

func storedThemeSettingValue(f theme.Setting, raw string) any {
	return StoredSettingValue(f, raw)
}

package server

import (
	"github.com/usxs/mote/internal/server/themes"
	"github.com/usxs/mote/internal/theme"
)

// Compatibility shims kept for existing server call sites and tests while the
// implementation lives in internal/server/themes.

const maxThemeUpload = themes.MaxThemeUpload

var errNoActiveTheme = themes.ErrNoActiveTheme

type themeInstallResult = themes.InstallResult
type themeSettingFieldView = themes.SettingFieldView
type themeSettingGroupView = themes.SettingGroupView
type themeSummary = themes.Summary
type themeSettingsPayload = themes.SettingsPayload
type themeSettingsRequest = themes.SettingsRequest

func float64Ptr(v float64) *float64 { return themes.Float64Ptr(v) }

func themeSettingGroups(t theme.Theme) []theme.SettingGroup { return themes.SettingGroups(t) }

func themeSummaryOf(t theme.Theme) themeSummary { return themes.SummaryOf(t) }

func themeSettingStorageKey(themeID, key string) string {
	return themes.SettingStorageKey(themeID, key)
}

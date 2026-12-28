package server

import (
	"encoding/json"

	"github.com/usxs/mote/internal/server/themes"
	"github.com/usxs/mote/internal/theme"
)

// Compatibility helpers kept for existing server call sites and tests while
// theme settings live in internal/server/themes.

func decodeThemeSettingInput(f theme.Setting, raw json.RawMessage) (any, string, error) {
	return themes.DecodeSettingInput(f, raw)
}

func storedThemeSettingValue(f theme.Setting, raw string) any {
	return themes.StoredSettingValue(f, raw)
}

func validHexColor(raw string) bool { return themes.ValidHexColor(raw) }

func formatSettingNumber(v float64) string { return themes.FormatSettingNumber(v) }

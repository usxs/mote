// Package sitecfg holds pure site-configuration value types and their
// normalization/validation rules. It deliberately has no dependency on the
// HTTP server, persistence layer, or template rendering.
package sitecfg

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// ProbeConfig points the public "探针" page at an external monitoring service.
// The page itself is rendered by Mote; only the JSON feed is fetched here.
type ProbeConfig struct {
	Enabled  bool   `json:"enabled"`
	Provider string `json:"provider"` // cf | minimal
	Label    string `json:"label"`
	URL      string `json:"url"`
	PanelURL string `json:"panel_url"`
}

// Normalized fills defaults and trims user input.
func (p ProbeConfig) Normalized() ProbeConfig {
	p.Provider = strings.ToLower(strings.TrimSpace(p.Provider))
	if p.Provider != "minimal" {
		p.Provider = "cf"
	}
	p.Label = strings.TrimSpace(p.Label)
	if p.Label == "" {
		if p.Provider == "minimal" {
			p.Label = "极简探针"
		} else {
			p.Label = "CF 探针"
		}
	}
	p.URL = strings.TrimRight(strings.TrimSpace(p.URL), "/")
	p.PanelURL = strings.TrimSpace(p.PanelURL)
	return p
}

// Validate checks the normalized configuration.
func (p ProbeConfig) Validate() error {
	if len([]rune(p.Label)) > 40 {
		return fmt.Errorf("探针名称不能超过 40 个字符")
	}
	for name, raw := range map[string]string{"探针地址": p.URL, "监控后台地址": p.PanelURL} {
		if raw == "" {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return fmt.Errorf("%s必须是完整的 http(s) 地址", name)
		}
	}
	return nil
}

// JSON serializes the normalized configuration for the settings table.
func JSON(p ProbeConfig) string {
	raw, err := json.Marshal(p.Normalized())
	if err != nil {
		return "{}"
	}
	return string(raw)
}

package server

import (
	"net/http"

	"github.com/usxs/mote/internal/version"
)

// frontendRuntimeConfig is injected as assets/config.js. Mote serves the API,
// admin and media from the same origin, so no backend URL is exposed here.
type frontendRuntimeConfig struct {
	SiteName    string `json:"siteName"`
	Description string `json:"description"`
	Version     string `json:"version"`
	APITimeout  int    `json:"apiTimeout,omitempty"`
	SnapshotURL string `json:"snapshotUrl,omitempty"`
}

func (s *Server) frontendConfig(r *http.Request) frontendRuntimeConfig {
	cfg := s.configSnapshot()
	siteName := "Mote"
	description := ""
	if sc, err := s.siteSettings(); err == nil {
		if sc.Title != "" {
			siteName = sc.Title
		}
		description = sc.Description
	}
	if cfg.PendingSite != nil {
		if siteName == "Mote" && cfg.PendingSite.Name != "" {
			siteName = cfg.PendingSite.Name
		}
		if description == "" {
			description = cfg.PendingSite.Description
		}
	}
	return frontendRuntimeConfig{
		SiteName:    siteName,
		Description: description,
		Version:     version.Version,
		APITimeout:  8000,
		SnapshotURL: "/snapshot.json",
	}
}

package server

import (
	"context"
	"io/fs"
	"net/http"

	"github.com/usxs/mote/internal/server/themes"
	"github.com/usxs/mote/internal/theme"
)

func (s *Server) getThemeUpdates() *themes.UpdateCache {
	s.themeUpdatesOnce.Do(func() {
		if s.themeUpdates == nil {
			s.themeUpdates = themes.NewUpdateCache()
		}
	})
	return s.themeUpdates
}

// themeService builds a stateless themes service with narrow ports back into
// the server's live store, theme manager, GitHub test hooks and legacy hero
// fallback. A server can be constructed as a struct literal in tests, so
// every dependency is resolved lazily per call.
func (s *Server) themeService() *themes.Service {
	return themes.New(themes.Deps{
		DB:      s.db,
		Manager: func() *theme.Manager { return s.themes },
		APIBase: func() string { return s.themeAPIBase },
		HTTPClient: func() *http.Client {
			return s.themeHTTPClient
		},
		Updates: s.getThemeUpdates(),
		HeroEnabled: func() (bool, error) {
			sc, err := s.siteSettings()
			return sc.HeroEnabled, err
		},
	})
}

func (s *Server) usableTheme(id string) (theme.Theme, bool) {
	return s.themeService().UsableTheme(id)
}

func (s *Server) activeTheme() (theme.Theme, bool) {
	return s.themeService().ActiveTheme()
}

func (s *Server) activeThemeID() string {
	return s.themeService().ActiveThemeID()
}

func (s *Server) activeThemeDir() (string, bool) {
	return s.themeService().ActiveThemeDir()
}

func (s *Server) activeFrontendRoot() fs.FS {
	return s.themeService().ActiveFrontendRoot()
}

func (s *Server) activeThemeIsExternal() bool {
	return s.themeService().ActiveThemeIsExternal()
}

func (s *Server) handleAdminThemes(w http.ResponseWriter, r *http.Request) {
	s.themeService().HandleAdminThemes(w, r)
}

func (s *Server) handleAdminThemeActivate(w http.ResponseWriter, r *http.Request) {
	s.themeService().HandleAdminThemeActivate(w, r)
}

func (s *Server) handleAdminTheme(w http.ResponseWriter, r *http.Request) {
	s.themeService().HandleAdminTheme(w, r)
}

func (s *Server) handleAdminThemeInstall(w http.ResponseWriter, r *http.Request) {
	s.themeService().HandleAdminThemeInstall(w, r)
}

func (s *Server) handleAdminThemeInstallOfficial(w http.ResponseWriter, r *http.Request) {
	s.themeService().HandleAdminThemeInstallOfficial(w, r)
}

func (s *Server) handleAdminThemePreview(w http.ResponseWriter, r *http.Request) {
	s.themeService().HandleAdminThemePreview(w, r)
}

func (s *Server) themeGitHubBase() string {
	return s.themeService().ThemeGitHubBase()
}

func (s *Server) themeHTTP() *http.Client {
	return s.themeService().ThemeHTTP()
}

func (s *Server) handleAdminThemeUpdate(w http.ResponseWriter, r *http.Request) {
	s.themeService().HandleAdminThemeUpdate(w, r)
}

func (s *Server) handleAdminThemeUpdates(w http.ResponseWriter, r *http.Request) {
	s.themeService().HandleAdminThemeUpdates(w, r)
}

func (s *Server) handleAdminThemeUpdatesCheck(w http.ResponseWriter, r *http.Request) {
	s.themeService().HandleAdminThemeUpdatesCheck(w, r)
}

func (s *Server) fetchThemeRelease(ctx context.Context, t theme.Theme) ([]byte, string, error) {
	return s.themeService().FetchThemeRelease(ctx, t)
}

func (s *Server) writeThemeSettingsError(w http.ResponseWriter, err error) {
	s.themeService().WriteThemeSettingsError(w, err)
}

func (s *Server) handlePublicThemeSettings(w http.ResponseWriter, r *http.Request) {
	s.themeService().HandlePublicThemeSettings(w, r)
}

func (s *Server) handleAdminGetThemeSettings(w http.ResponseWriter, r *http.Request) {
	s.themeService().HandleAdminGetThemeSettings(w, r)
}

func (s *Server) handleAdminSaveThemeSettings(w http.ResponseWriter, r *http.Request) {
	s.themeService().HandleAdminSaveThemeSettings(w, r)
}

func (s *Server) themeSettingsPayload() (themeSettingsPayload, error) {
	return s.themeService().SettingsPayload()
}

func (s *Server) themeBooleanSetting(t theme.Theme, key string) (bool, bool) {
	return s.themeService().BooleanSetting(t, key)
}

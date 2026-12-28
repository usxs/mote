package server

import (
	"github.com/usxs/mote/internal/server/notifications"
)

// notificationsService lazily builds the isolated notification service with
// narrow ports back into the server's live store, site settings and lifecycle.
func (s *Server) notificationsService() *notifications.Service {
	s.svcMu.Lock()
	defer s.svcMu.Unlock()
	if s.notificationsSvc == nil {
		s.notificationsSvc = notifications.New(notifications.Deps{
			DB: s.db,
			SiteSettings: func() notifications.SiteConfig {
				sc, err := s.siteSettings()
				if err != nil {
					return notifications.SiteConfig{}
				}
				return notifications.SiteConfig{
					Title:       sc.Title,
					Description: sc.Description,
					Logo:        sc.Logo,
					Language:    sc.Language,
					SiteURL:     sc.SiteURL,
					Copyright:   sc.Copyright,
				}
			},
			Initialized: func() bool {
				return s.configSnapshot().Initialized
			},
		})
	}
	return s.notificationsSvc
}

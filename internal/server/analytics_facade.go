package server

import "github.com/usxs/mote/internal/server/analytics"

// analyticsService lazily constructs the isolated analytics service with
// narrow ports back into the server's live store and site settings. A server
// can be constructed as a struct literal in tests, so every dependency is
// resolved lazily per call.
func (s *Server) analyticsService() *analytics.Service {
	s.svcMu.Lock()
	defer s.svcMu.Unlock()
	if s.analyticsSvc == nil {
		s.analyticsSvc = analytics.New(analytics.Deps{
			DB: s.db,
			Settings: func() (analytics.StatsConfig, string, error) {
				sc, err := s.siteSettings()
				if err != nil {
					return analytics.StatsConfig{}, "", err
				}
				u := sc.Stats.Umami
				return analytics.StatsConfig{
					Umami: analytics.UmamiConfig{
						BaseURL:   u.BaseURL,
						WebsiteID: u.WebsiteID,
						Token:     u.Token,
						Username:  u.Username,
						Password:  u.Password,
					},
					UptimeKumaURL: sc.Stats.UptimeKumaURL,
				}, sc.Timezone, nil
			},
			UserAgent: monitorUserAgent,
		})
	}
	return s.analyticsSvc
}

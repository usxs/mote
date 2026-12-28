package server

import "github.com/usxs/mote/internal/server/captcha"

// captchaService lazily constructs the isolated CAPTCHA service. A server can
// be built as a struct literal in tests, so the accessor must work without
// New().
func (s *Server) captchaService() *captcha.Service {
	s.svcMu.Lock()
	defer s.svcMu.Unlock()
	if s.captchaSvc == nil {
		s.captchaSvc = captcha.New()
	}
	return s.captchaSvc
}

package server

import (
	"context"
	"net/http"

	"github.com/usxs/mote/internal/server/links"
)

// linksService builds a stateless links service with narrow ports back into the
// server's live store, rate limiter, captcha verification and notifications.
// A server can be constructed as a struct literal in tests, so every dep is
// resolved lazily per call and nil-checked.
func (s *Server) linksService() *links.Service {
	return links.New(links.Deps{
		DB: s.db,
		AllowSubmit: func(ip string) bool {
			if s.linkLimiter == nil {
				return true
			}
			return s.linkLimiter.allow("link:" + ip)
		},
		CaptchaMeta: func() links.CaptchaMeta {
			sc, _ := s.siteSettings()
			kind, sitekey := sc.captchaMeta()
			return links.CaptchaMeta{
				CaptchaEnabled: sc.CommentsCaptcha,
				CaptchaType:    kind,
				CaptchaSiteKey: sitekey,
			}
		},
		VerifyCaptcha: func(ctx context.Context, id, code, token string) (status int, errCode, message string) {
			sc, _ := s.siteSettings()
			return s.verifyPublicCaptcha(ctx, sc, captchaFields{
				CaptchaID:    id,
				CaptchaCode:  code,
				CaptchaToken: token,
			})
		},
		ClientIP:            clientIP,
		NotifyReview:        s.notifyLinkReview,
		DispatchReviewEvent: s.dispatchLinkReviewEvent,
	})
}

// Link handlers delegate to the isolated links service. The legacy method names
// are kept because server routing and tests refer to them.
func (s *Server) handlePublicLinks(w http.ResponseWriter, r *http.Request) {
	s.linksService().HandlePublicLinks(w, r)
}

func (s *Server) handlePublicLinkApply(w http.ResponseWriter, r *http.Request) {
	s.linksService().HandlePublicLinkApply(w, r)
}

func (s *Server) handleAdminLinks(w http.ResponseWriter, r *http.Request) {
	s.linksService().HandleAdminLinks(w, r)
}

func (s *Server) handleAdminLink(w http.ResponseWriter, r *http.Request) {
	s.linksService().HandleAdminLink(w, r)
}

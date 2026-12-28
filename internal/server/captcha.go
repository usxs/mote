package server

import (
	"context"
	"net/http"

	"github.com/usxs/mote/internal/server/captcha"
)

// captchaFields aliases the isolated CAPTCHA request fields so existing
// request structs in links/comments keep their JSON contract.
type captchaFields = captcha.Fields

func (sc SiteConfig) captchaConfig() captcha.Config {
	return captcha.Config{
		Enabled:   sc.CommentsCaptcha,
		Type:      sc.CommentsCaptchaType,
		SiteKey:   sc.TurnstileSiteKey,
		SecretKey: sc.TurnstileSecretKey,
	}
}

func activeCaptchaType(sc SiteConfig) string {
	return captcha.ActiveType(sc.captchaConfig())
}

func captchaMeta(sc SiteConfig) (kind, sitekey string) {
	return captcha.Meta(sc.captchaConfig())
}

func (sc SiteConfig) activeCaptchaType() string {
	return activeCaptchaType(sc)
}

func (sc SiteConfig) captchaMeta() (kind, sitekey string) {
	return captchaMeta(sc)
}

func (s *Server) newCaptcha(kind string) (id, question, answer string) {
	return s.captchaService().NewChallenge(kind)
}

func (s *Server) consumeCaptcha(id, answer string) bool {
	return s.captchaService().Consume(id, answer)
}

func (s *Server) verifyPublicCaptcha(ctx context.Context, sc SiteConfig, req captchaFields) (status int, code, message string) {
	return s.captchaService().VerifyPublic(ctx, sc.captchaConfig(), req)
}

func (s *Server) handlePublicCaptcha(w http.ResponseWriter, r *http.Request) {
	sc, err := s.siteSettings()
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.captchaService().HandlePublic(w, sc.captchaConfig())
}

func verifyTurnstileToken(ctx context.Context, secret, token string) (bool, error) {
	return captcha.New().VerifyTurnstileToken(ctx, secret, token)
}

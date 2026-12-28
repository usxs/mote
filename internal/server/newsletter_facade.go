package server

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/usxs/mote/internal/notify"
	"github.com/usxs/mote/internal/server/newsletter"
)

// newsletterDefaultDelay keeps the historical constant name used when
// constructing a Server.
const newsletterDefaultDelay = newsletter.DefaultDelay

// newsletterService builds a stateless newsletter service with narrow ports
// back into the server's live store, site settings, rate limiter, mail hook
// and worker lifecycle. A server can be constructed as a struct literal in
// tests, so every dependency is resolved lazily per call.
func (s *Server) newsletterService() *newsletter.Service {
	return newsletter.New(newsletter.Deps{
		DB:      s.db,
		BaseURL: s.newsletterBaseURL,
		English: s.newsletterEnglish,
		SiteTitle: func() string {
			return s.siteTitleOrMote()
		},
		SiteFormEnabled: func() bool {
			sc, err := s.siteSettings()
			return err == nil && sc.NewsletterFormEnabled
		},
		NotifyConfig: s.notifyConfig,
		SendMail:     s.sendNewsletterMail,
		Delay:        func() time.Duration { return s.newsletterDelay },
		AllowSubscribe: func(ip string) bool {
			if s.newsletterLimiter == nil {
				return true
			}
			return s.newsletterLimiter.allow("sub:" + ip)
		},
		BrandedEmail:  s.newsletterBrandedHTML,
		EnsureWorkers: s.ensureWorkers,
		Wake: func() {
			s.newsletterWorker.Wake()
		},
		ClientIP: clientIP,
		SecretMu: &s.newsletterSecretMu,
	})
}

// Public newsletter handlers.

func (s *Server) handleNewsletterSubscribe(w http.ResponseWriter, r *http.Request) {
	s.newsletterService().HandleNewsletterSubscribe(w, r)
}

func (s *Server) handleNewsletterConfirmLanding(w http.ResponseWriter, r *http.Request) {
	s.newsletterService().HandleNewsletterConfirmLanding(w, r)
}

func (s *Server) handleNewsletterConfirm(w http.ResponseWriter, r *http.Request) {
	s.newsletterService().HandleNewsletterConfirm(w, r)
}

func (s *Server) handleNewsletterUnsubscribePage(w http.ResponseWriter, r *http.Request) {
	s.newsletterService().HandleNewsletterUnsubscribePage(w, r)
}

// Admin newsletter handlers.

func (s *Server) handleAdminNewsletterSubscribers(w http.ResponseWriter, r *http.Request) {
	s.newsletterService().HandleAdminNewsletterSubscribers(w, r)
}

func (s *Server) handleAdminNewsletterStats(w http.ResponseWriter, r *http.Request) {
	s.newsletterService().HandleAdminNewsletterStats(w, r)
}

func (s *Server) handleAdminNewsletterExport(w http.ResponseWriter, r *http.Request) {
	s.newsletterService().HandleAdminNewsletterExport(w, r)
}

func (s *Server) handleAdminDeleteNewsletterSubscriber(w http.ResponseWriter, r *http.Request) {
	s.newsletterService().HandleAdminDeleteNewsletterSubscriber(w, r)
}

func (s *Server) handleAdminListNewsletterCampaigns(w http.ResponseWriter, r *http.Request) {
	s.newsletterService().HandleAdminListNewsletterCampaigns(w, r)
}

func (s *Server) handleAdminCreateNewsletterCampaign(w http.ResponseWriter, r *http.Request) {
	s.newsletterService().HandleAdminCreateNewsletterCampaign(w, r)
}

func (s *Server) handleAdminGetNewsletterCampaign(w http.ResponseWriter, r *http.Request) {
	s.newsletterService().HandleAdminGetNewsletterCampaign(w, r)
}

func (s *Server) handleAdminUpdateNewsletterCampaign(w http.ResponseWriter, r *http.Request) {
	s.newsletterService().HandleAdminUpdateNewsletterCampaign(w, r)
}

func (s *Server) handleAdminDeleteNewsletterCampaign(w http.ResponseWriter, r *http.Request) {
	s.newsletterService().HandleAdminDeleteNewsletterCampaign(w, r)
}

func (s *Server) handleAdminPreviewNewsletterCampaign(w http.ResponseWriter, r *http.Request) {
	s.newsletterService().HandleAdminPreviewNewsletterCampaign(w, r)
}

func (s *Server) handleAdminTestNewsletterCampaign(w http.ResponseWriter, r *http.Request) {
	s.newsletterService().HandleAdminTestNewsletterCampaign(w, r)
}

func (s *Server) handleAdminSendNewsletterCampaign(w http.ResponseWriter, r *http.Request) {
	s.newsletterService().HandleAdminSendNewsletterCampaign(w, r)
}

func (s *Server) handleAdminRetryNewsletterCampaign(w http.ResponseWriter, r *http.Request) {
	s.newsletterService().HandleAdminRetryNewsletterCampaign(w, r)
}

func (s *Server) handleAdminNewsletterCampaignDeliveries(w http.ResponseWriter, r *http.Request) {
	s.newsletterService().HandleAdminNewsletterCampaignDeliveries(w, r)
}

// Worker lifecycle and queue processing.

func (s *Server) wakeNewsletterWorker() {
	s.newsletterService().WakeWorker()
}

func (s *Server) processNewsletterQueue(ctx context.Context) {
	s.newsletterService().ProcessQueue(ctx)
}

// Shared helpers and historical facades referenced by server wiring and tests.

func (s *Server) newsletterSecret(ctx context.Context) (string, error) {
	return s.newsletterService().Secret(ctx)
}

func newsletterUnsubscribeToken(secret, email string) string {
	return newsletter.UnsubscribeToken(secret, email)
}

func newsletterPageHTML(lang, title, body string) string {
	return newsletter.PageHTML(lang, title, body)
}

func csvSafeCell(v string) string {
	return newsletter.CSVSafeCell(v)
}

func (s *Server) sendNewsletterMail(ctx context.Context, cfg notify.Config, msg notify.Message) error {
	if s.newsletterSendMail != nil {
		return s.newsletterSendMail(ctx, cfg, msg)
	}
	return cfg.SendMail(ctx, msg)
}

func (s *Server) siteTitleOrMote() string {
	if sc, err := s.siteSettings(); err == nil && strings.TrimSpace(sc.Title) != "" {
		return sc.Title
	}
	return "Mote"
}

func (s *Server) newsletterEnglish() bool {
	return s.notificationLanguage() == "en"
}

func (s *Server) nlText(zh, en string) string {
	if s.newsletterEnglish() {
		return en
	}
	return zh
}

func (s *Server) newsletterBaseURL() string {
	sc, err := s.siteSettings()
	if err != nil {
		return ""
	}
	return strings.TrimRight(strings.TrimSpace(sc.SiteURL), "/")
}

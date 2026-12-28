// Package newsletter owns double opt-in subscriptions, unsubscribe handling,
// campaign administration and background email delivery. It is an isolated
// leaf package: all runtime dependencies enter through narrow Deps callbacks
// wired by the parent server package.
package newsletter

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/usxs/mote/internal/notify"
	"github.com/usxs/mote/internal/server/httpx"
	"github.com/usxs/mote/internal/store"
)

const (
	confirmTTL    = 48 * time.Hour
	maxSubject    = 200
	maxContent    = 256 << 10
	maxEmail      = 254
	maxErrorRunes = 400

	// DefaultDelay is the pause between campaign deliveries.
	DefaultDelay = 300 * time.Millisecond
)

// Deps are the narrow ports the newsletter service needs from the server.
// DB is fetched dynamically so setup/restore swaps are picked up.
type Deps struct {
	DB              func() *store.Store
	BaseURL         func() string
	English         func() bool
	SiteTitle       func() string
	SiteFormEnabled func() bool
	NotifyConfig    func() notify.Config
	SendMail        func(ctx context.Context, cfg notify.Config, msg notify.Message) error
	Delay           func() time.Duration
	AllowSubscribe  func(ip string) bool
	BrandedEmail    func(english bool, subject, inner string) string
	EnsureWorkers   func()
	Wake            func()
	ClientIP        func(r *http.Request) string
	SecretMu        *sync.Mutex
}

// Service owns newsletter handlers, campaign delivery and token helpers.
type Service struct {
	deps     Deps
	secretMu *sync.Mutex
}

// New creates a newsletter service with the given ports.
func New(deps Deps) *Service {
	mu := deps.SecretMu
	if mu == nil {
		mu = &sync.Mutex{}
	}
	return &Service{deps: deps, secretMu: mu}
}

func (s *Service) db() *store.Store {
	if s.deps.DB == nil {
		return nil
	}
	return s.deps.DB()
}

func (s *Service) requireStore(w http.ResponseWriter) *store.Store {
	return httpx.RequireStore(w, s.db())
}

func (s *Service) baseURL() string {
	if s.deps.BaseURL == nil {
		return ""
	}
	return strings.TrimRight(strings.TrimSpace(s.deps.BaseURL()), "/")
}

func (s *Service) english() bool {
	return s.deps.English != nil && s.deps.English()
}

func (s *Service) text(zh, en string) string {
	if s.english() {
		return en
	}
	return zh
}

func (s *Service) siteTitle() string {
	if s.deps.SiteTitle != nil {
		if title := s.deps.SiteTitle(); strings.TrimSpace(title) != "" {
			return title
		}
	}
	return "Mote"
}

func (s *Service) siteFormEnabled() bool {
	return s.deps.SiteFormEnabled != nil && s.deps.SiteFormEnabled()
}

func (s *Service) notifyConfig() notify.Config {
	if s.deps.NotifyConfig == nil {
		return notify.Config{}.Normalized()
	}
	return s.deps.NotifyConfig()
}

func (s *Service) sendMail(ctx context.Context, cfg notify.Config, msg notify.Message) error {
	if s.deps.SendMail != nil {
		return s.deps.SendMail(ctx, cfg, msg)
	}
	return cfg.SendMail(ctx, msg)
}

func (s *Service) delay() time.Duration {
	if s.deps.Delay != nil {
		return s.deps.Delay()
	}
	return DefaultDelay
}

func (s *Service) allowSubscribe(ip string) bool {
	if s.deps.AllowSubscribe == nil {
		return true
	}
	return s.deps.AllowSubscribe(ip)
}

func (s *Service) brandedEmail(english bool, subject, inner string) string {
	if s.deps.BrandedEmail != nil {
		return s.deps.BrandedEmail(english, subject, inner)
	}
	return inner
}

func (s *Service) wakeWorker() {
	if s.deps.EnsureWorkers != nil {
		s.deps.EnsureWorkers()
	}
	if s.deps.Wake != nil {
		s.deps.Wake()
	}
}

func (s *Service) clientIP(r *http.Request) string {
	if s.deps.ClientIP != nil {
		return s.deps.ClientIP(r)
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func randomToken(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// Secret returns the persistent newsletter signing secret, generating and
// storing one on first use.
func (s *Service) Secret(ctx context.Context) (string, error) {
	st := s.db()
	if st == nil {
		return "", errors.New("database is not ready")
	}
	s.secretMu.Lock()
	defer s.secretMu.Unlock()
	if raw := strings.TrimSpace(st.Setting("newsletter.token_secret", "")); raw != "" {
		if decoded, err := base64.RawURLEncoding.DecodeString(raw); err == nil && len(decoded) >= 32 {
			return raw, nil
		}
	}
	secret, err := randomToken(32)
	if err != nil {
		return "", err
	}
	if err := st.SetSettings(ctx, map[string]string{"newsletter.token_secret": secret}); err != nil {
		return "", err
	}
	return secret, nil
}

// UnsubscribeToken derives the stable unsubscribe token for an email address.
func UnsubscribeToken(secret, email string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("unsubscribe:" + email))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func normalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" || len(email) > maxEmail || strings.ContainsAny(email, "\r\n\t ") {
		return "", errors.New("invalid email")
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || strings.ToLower(addr.Address) != email {
		return "", errors.New("invalid email")
	}
	at := strings.LastIndex(email, "@")
	if at <= 0 || at >= len(email)-1 {
		return "", errors.New("invalid email")
	}
	return email, nil
}

func cleanSubject(raw string) string {
	raw = strings.NewReplacer("\r", "", "\n", "").Replace(raw)
	return strings.TrimSpace(raw)
}

func sanitizeError(err error, cfg notify.Config) string {
	if err == nil {
		return ""
	}
	out := err.Error()
	for _, secret := range []string{cfg.SMTPPassword, cfg.SMTPUsername} {
		if strings.TrimSpace(secret) != "" {
			out = strings.ReplaceAll(out, secret, "***")
		}
	}
	out = strings.ReplaceAll(out, "\r", " ")
	out = strings.ReplaceAll(out, "\n", " ")
	if utf8.RuneCountInString(out) > maxErrorRunes {
		out = string([]rune(out)[:maxErrorRunes]) + "…"
	}
	return out
}

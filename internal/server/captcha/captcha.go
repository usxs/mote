// Package captcha owns CAPTCHA mode resolution, challenge generation and
// verification, and Cloudflare Turnstile site verification. Site configuration
// is passed in through Config so the package stays independent from the parent
// server package.
package captcha

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/usxs/mote/internal/server/httpx"
)

// DefaultTurnstileVerifyURL is Cloudflare's Turnstile siteverify endpoint.
const DefaultTurnstileVerifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

var defaultTurnstileHTTPClient = &http.Client{Timeout: 6 * time.Second}

// Config is the narrow slice of site settings CAPTCHA handling depends on.
type Config struct {
	Enabled   bool
	Type      string
	SiteKey   string
	SecretKey string
}

// Fields holds the CAPTCHA values submitted with a public form.
type Fields struct {
	CaptchaID    string `json:"captcha_id"`
	CaptchaCode  string `json:"captcha_answer"`
	CaptchaToken string `json:"captcha_token"`
}

type entry struct {
	answer  string
	expires time.Time
}

// Service owns live challenge state and the Turnstile HTTP seam.
type Service struct {
	mu         sync.Mutex
	entries    map[string]entry
	verifyURL  string
	httpClient *http.Client
}

// Option customizes a Service.
type Option func(*Service)

// WithTurnstileEndpoint overrides the siteverify endpoint and HTTP client.
// Tests use it to point at a local stub without mutating package globals.
func WithTurnstileEndpoint(endpoint string, client *http.Client) Option {
	return func(s *Service) {
		if endpoint != "" {
			s.verifyURL = endpoint
		}
		if client != nil {
			s.httpClient = client
		}
	}
}

// New creates a CAPTCHA service with the default Turnstile endpoint.
func New(opts ...Option) *Service {
	s := &Service{
		entries:    make(map[string]entry),
		verifyURL:  DefaultTurnstileVerifyURL,
		httpClient: defaultTurnstileHTTPClient,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s
}

func (s *Service) endpoint() string {
	if s.verifyURL != "" {
		return s.verifyURL
	}
	return DefaultTurnstileVerifyURL
}

func (s *Service) client() *http.Client {
	if s.httpClient != nil {
		return s.httpClient
	}
	return defaultTurnstileHTTPClient
}

// ActiveType resolves the CAPTCHA actually shown to visitors. Turnstile needs
// both keys; otherwise it falls back to the built-in math challenge so
// comments stay usable when keys are missing.
func ActiveType(cfg Config) string {
	if cfg.Type != "turnstile" {
		return cfg.Type
	}
	if cfg.SiteKey != "" && cfg.SecretKey != "" {
		return "turnstile"
	}
	return "math"
}

// Meta returns the active CAPTCHA kind and, for Turnstile, its public site key.
func Meta(cfg Config) (kind, sitekey string) {
	kind = ActiveType(cfg)
	if kind == "turnstile" {
		sitekey = cfg.SiteKey
	}
	return kind, sitekey
}

// NewChallenge creates and stores a fresh challenge for kind.
func (s *Service) NewChallenge(kind string) (id, question, answer string) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		buf = []byte(fmt.Sprintf("%d", time.Now().UnixNano()))
	}
	id = hex.EncodeToString(buf)
	randomInt := func(max int64) int64 {
		n, err := rand.Int(rand.Reader, big.NewInt(max))
		if err != nil {
			return time.Now().UnixNano() % max
		}
		return n.Int64()
	}
	switch kind {
	case "numeric":
		answer = fmt.Sprintf("%04d", randomInt(10000))
		question = "请输入验证码：" + answer
	case "alphanumeric":
		const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
		var b strings.Builder
		for i := 0; i < 4; i++ {
			b.WriteByte(alphabet[randomInt(int64(len(alphabet)))])
		}
		answer = b.String()
		question = "请输入验证码：" + answer
	default: // math, and a safe fallback when Turnstile keys are not configured
		a := randomInt(9) + 1
		b := randomInt(9) + 1
		answer = fmt.Sprintf("%d", a+b)
		question = fmt.Sprintf("%d + %d = ?", a, b)
	}
	s.mu.Lock()
	if s.entries == nil {
		s.entries = make(map[string]entry)
	}
	s.entries[id] = entry{answer: answer, expires: time.Now().Add(5 * time.Minute)}
	// Opportunistically evict expired challenges.
	for key, e := range s.entries {
		if time.Now().After(e.expires) {
			delete(s.entries, key)
		}
	}
	s.mu.Unlock()
	return id, question, answer
}

// Consume verifies and removes a one-time challenge.
func (s *Service) Consume(id, answer string) bool {
	id = strings.TrimSpace(id)
	answer = strings.TrimSpace(answer)
	if id == "" || answer == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.entries[id]
	if !ok || time.Now().After(e.expires) {
		delete(s.entries, id)
		return false
	}
	delete(s.entries, id)
	return strings.EqualFold(strings.TrimSpace(e.answer), answer)
}

type turnstileSiteverifyResponse struct {
	Success    bool     `json:"success"`
	ErrorCodes []string `json:"error-codes"`
}

// VerifyTurnstileToken checks a Turnstile response token against siteverify.
func (s *Service) VerifyTurnstileToken(ctx context.Context, secret, token string) (bool, error) {
	secret = strings.TrimSpace(secret)
	token = strings.TrimSpace(token)
	if secret == "" || token == "" || len(token) > 4096 {
		return false, nil
	}
	form := url.Values{"secret": {secret}, "response": {token}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint(), strings.NewReader(form.Encode()))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := s.client().Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return false, fmt.Errorf("turnstile siteverify returned HTTP %d", resp.StatusCode)
	}
	var out turnstileSiteverifyResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&out); err != nil {
		return false, err
	}
	return out.Success, nil
}

// VerifyPublic checks the submitted challenge for the currently active CAPTCHA
// mode. It returns an HTTP status and error code on failure, or status 0 when
// verification succeeds.
func (s *Service) VerifyPublic(ctx context.Context, cfg Config, req Fields) (status int, code, message string) {
	if ActiveType(cfg) == "turnstile" {
		ok, err := s.VerifyTurnstileToken(ctx, cfg.SecretKey, req.CaptchaToken)
		if err != nil {
			return http.StatusServiceUnavailable, "captcha_unavailable", "人机验证服务暂时不可用，请稍后再试"
		}
		if !ok {
			return http.StatusBadRequest, "invalid_captcha", "人机验证失败，请刷新后重试"
		}
		return 0, "", ""
	}
	if !s.Consume(req.CaptchaID, req.CaptchaCode) {
		return http.StatusBadRequest, "invalid_captcha", "验证码不正确或已过期，请刷新后重试"
	}
	return 0, "", ""
}

// HandlePublic implements GET /api/v1/captcha.
func (s *Service) HandlePublic(w http.ResponseWriter, cfg Config) {
	if !cfg.Enabled {
		httpx.WriteFail(w, http.StatusNotFound, "captcha_disabled", "验证码未启用")
		return
	}
	kind := ActiveType(cfg)
	if kind == "turnstile" {
		httpx.WriteOK(w, map[string]any{"type": "turnstile", "sitekey": cfg.SiteKey}, nil)
		return
	}
	id, question, _ := s.NewChallenge(kind)
	httpx.WriteOK(w, map[string]any{"id": id, "question": question, "type": kind}, nil)
}

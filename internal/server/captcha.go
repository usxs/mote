package server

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
)

type captchaEntry struct {
	answer  string
	expires time.Time
}

type captchaFields struct {
	CaptchaID    string `json:"captcha_id"`
	CaptchaCode  string `json:"captcha_answer"`
	CaptchaToken string `json:"captcha_token"`
}

var captchaMu sync.Mutex

// Cloudflare Turnstile siteverify endpoint. It is a variable so tests can
// replace it with a local stub without touching the real service.
var (
	turnstileVerifyURL  = "https://challenges.cloudflare.com/turnstile/v0/siteverify"
	turnstileHTTPClient = &http.Client{Timeout: 6 * time.Second}
)

// activeCaptchaType resolves the CAPTCHA actually shown to visitors. Turnstile
// needs both keys; otherwise it falls back to the built-in math challenge so
// comments stay usable when keys are missing.
func (sc SiteConfig) activeCaptchaType() string {
	if sc.CommentsCaptchaType != "turnstile" {
		return sc.CommentsCaptchaType
	}
	if sc.TurnstileSiteKey != "" && sc.TurnstileSecretKey != "" {
		return "turnstile"
	}
	return "math"
}

func (sc SiteConfig) captchaMeta() (kind, sitekey string) {
	kind = sc.activeCaptchaType()
	if kind == "turnstile" {
		sitekey = sc.TurnstileSiteKey
	}
	return kind, sitekey
}

func (s *Server) newCaptcha(kind string) (id, question, answer string) {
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
	if s.captchas == nil {
		s.captchas = make(map[string]captchaEntry)
	}
	captchaMu.Lock()
	s.captchas[id] = captchaEntry{answer: answer, expires: time.Now().Add(5 * time.Minute)}
	// Opportunistically evict expired challenges.
	for key, entry := range s.captchas {
		if time.Now().After(entry.expires) {
			delete(s.captchas, key)
		}
	}
	captchaMu.Unlock()
	return id, question, answer
}

func (s *Server) consumeCaptcha(id, answer string) bool {
	id = strings.TrimSpace(id)
	answer = strings.TrimSpace(answer)
	if id == "" || answer == "" {
		return false
	}
	captchaMu.Lock()
	defer captchaMu.Unlock()
	entry, ok := s.captchas[id]
	if !ok || time.Now().After(entry.expires) {
		delete(s.captchas, id)
		return false
	}
	delete(s.captchas, id)
	return strings.EqualFold(strings.TrimSpace(entry.answer), answer)
}

type turnstileSiteverifyResponse struct {
	Success    bool     `json:"success"`
	ErrorCodes []string `json:"error-codes"`
}

func verifyTurnstileToken(ctx context.Context, secret, token string) (bool, error) {
	secret = strings.TrimSpace(secret)
	token = strings.TrimSpace(token)
	if secret == "" || token == "" || len(token) > 4096 {
		return false, nil
	}
	form := url.Values{"secret": {secret}, "response": {token}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, turnstileVerifyURL, strings.NewReader(form.Encode()))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := turnstileHTTPClient.Do(req)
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

// verifyPublicCaptcha checks the submitted challenge for the currently active
// CAPTCHA mode. It returns an HTTP status and error code on failure, or
// status 0 when verification succeeds.
func (s *Server) verifyPublicCaptcha(ctx context.Context, sc SiteConfig, req captchaFields) (status int, code, message string) {
	if sc.activeCaptchaType() == "turnstile" {
		ok, err := verifyTurnstileToken(ctx, sc.TurnstileSecretKey, req.CaptchaToken)
		if err != nil {
			return http.StatusServiceUnavailable, "captcha_unavailable", "人机验证服务暂时不可用，请稍后再试"
		}
		if !ok {
			return http.StatusBadRequest, "invalid_captcha", "人机验证失败，请刷新后重试"
		}
		return 0, "", ""
	}
	if !s.consumeCaptcha(req.CaptchaID, req.CaptchaCode) {
		return http.StatusBadRequest, "invalid_captcha", "验证码不正确或已过期，请刷新后重试"
	}
	return 0, "", ""
}

func (s *Server) handlePublicCaptcha(w http.ResponseWriter, r *http.Request) {
	sc, err := s.siteSettings()
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if !sc.CommentsCaptcha {
		writeFail(w, http.StatusNotFound, "captcha_disabled", "验证码未启用")
		return
	}
	kind := sc.activeCaptchaType()
	if kind == "turnstile" {
		writeOK(w, map[string]any{"type": "turnstile", "sitekey": sc.TurnstileSiteKey}, nil)
		return
	}
	id, question, _ := s.newCaptcha(kind)
	writeOK(w, map[string]any{"id": id, "question": question, "type": kind}, nil)
}

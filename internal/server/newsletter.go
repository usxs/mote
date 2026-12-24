package server

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/usxs/mote/internal/markdown"
	"github.com/usxs/mote/internal/notify"
	"github.com/usxs/mote/internal/store"
)

const (
	newsletterConfirmTTL    = 48 * time.Hour
	newsletterMaxSubject    = 200
	newsletterMaxContent    = 256 << 10
	newsletterMaxEmail      = 254
	newsletterDefaultDelay  = 300 * time.Millisecond
	newsletterMaxErrorRunes = 400
)

var errNewsletterUnavailable = errors.New("newsletter mail is not configured")

// ---------------- tokens & secrets ----------------

func randomToken(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func (s *Server) newsletterSecret(ctx context.Context) (string, error) {
	st := s.db()
	if st == nil {
		return "", errors.New("database is not ready")
	}
	s.newsletterSecretMu.Lock()
	defer s.newsletterSecretMu.Unlock()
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

func newsletterUnsubscribeToken(secret, email string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("unsubscribe:" + email))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func normalizeNewsletterEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" || len(email) > newsletterMaxEmail || strings.ContainsAny(email, "\r\n\t ") {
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

// ---------------- language helpers ----------------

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

// ---------------- public subscription API ----------------

type newsletterSubscribeRequest struct {
	Email   string `json:"email"`
	Website string `json:"website"`
}

func (s *Server) handleNewsletterSubscribe(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	ip := clientIP(r)
	if s.newsletterLimiter != nil && !s.newsletterLimiter.allow("sub:"+ip) {
		writeFail(w, http.StatusTooManyRequests, "too_many_requests", s.nlText("请求过于频繁，请稍后再试", "Too many requests, please try again later"))
		return
	}
	var req newsletterSubscribeRequest
	if !decodeJSON(w, r, &req, 8<<10) {
		return
	}
	// Honeypot field filled by bots: return the same generic response.
	if strings.TrimSpace(req.Website) != "" {
		writeJSON(w, http.StatusAccepted, envelope{OK: true, Data: map[string]string{"message": s.nlText("如果该邮箱尚未订阅，请查收确认邮件", "If this address is not subscribed yet, please check your inbox")}})
		return
	}
	email, err := normalizeNewsletterEmail(req.Email)
	if err != nil {
		writeFail(w, http.StatusBadRequest, "invalid_email", s.nlText("请输入有效的邮箱地址", "Please enter a valid email address"))
		return
	}
	cfg := s.notifyConfig()
	if !notify.SMTPReady(cfg) {
		writeFail(w, http.StatusServiceUnavailable, "newsletter_unavailable", s.nlText("订阅功能暂时不可用", "Subscriptions are temporarily unavailable"))
		return
	}
	base := s.newsletterBaseURL()
	if base == "" {
		writeFail(w, http.StatusServiceUnavailable, "newsletter_unavailable", s.nlText("订阅功能暂时不可用", "Subscriptions are temporarily unavailable"))
		return
	}
	secret, err := s.newsletterSecret(r.Context())
	if err != nil {
		slog.Error("newsletter secret", "err", err)
		writeFail(w, http.StatusInternalServerError, "internal_error", "服务器处理失败")
		return
	}
	rawToken, err := randomToken(32)
	if err != nil {
		slog.Error("newsletter confirm token", "err", err)
		writeFail(w, http.StatusInternalServerError, "internal_error", "服务器处理失败")
		return
	}
	now := time.Now().UTC()
	unsubRaw := newsletterUnsubscribeToken(secret, email)
	source := "api"
	if sc, err := s.siteSettings(); err == nil && sc.NewsletterFormEnabled && r.Header.Get("X-Mote-Newsletter-Form") == "1" {
		source = "site_form"
	}
	// Touch/insert is throttled to one mail per address per 60 seconds and is
	// a no-op for already active subscribers, keeping the public response
	// identical across states.
	created, err := st.UpsertPendingSubscriber(r.Context(), email, hashToken(rawToken), hashToken(unsubRaw),
		now.Add(newsletterConfirmTTL).Unix(), now.Unix(), source, hashToken("ip:"+ip))
	if err != nil {
		slog.Error("newsletter subscribe", "err", err)
		writeFail(w, http.StatusInternalServerError, "internal_error", "服务器处理失败")
		return
	}
	if created {
		confirmURL := base + "/newsletter/confirm?token=" + url.QueryEscape(rawToken)
		subject := s.nlText("请确认订阅 ", "Confirm your subscription to ") + s.siteTitleOrMote()
		body := s.nlText("请点击下方按钮确认订阅，链接 48 小时内有效。如果这不是你本人的操作，请忽略此邮件。",
			"Click the button below to confirm your subscription. This link expires in 48 hours. If you did not request this, please ignore this email.")
		htmlBody := s.newsletterActionEmailHTML(s.newsletterEnglish(), subject, body, confirmURL, s.nlText("确认订阅", "Confirm subscription"))
		nctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		err := s.sendNewsletterMail(nctx, cfg, notify.Message{To: email, Subject: cleanNewsletterSubject(subject), HTML: htmlBody, Text: body + "\n\n" + confirmURL})
		cancel()
		if err != nil {
			slog.Warn("newsletter confirm email failed", "err", s.sanitizeNewsletterError(err, cfg))
		}
	}
	writeJSON(w, http.StatusAccepted, envelope{OK: true, Data: map[string]string{
		"message": s.nlText("如果该邮箱尚未订阅，请查收确认邮件", "If this address is not subscribed yet, please check your inbox"),
	}})
}

func (s *Server) siteTitleOrMote() string {
	if sc, err := s.siteSettings(); err == nil && strings.TrimSpace(sc.Title) != "" {
		return sc.Title
	}
	return "Mote"
}

func (s *Server) sendNewsletterMail(ctx context.Context, cfg notify.Config, msg notify.Message) error {
	if s.newsletterSendMail != nil {
		return s.newsletterSendMail(ctx, cfg, msg)
	}
	return cfg.SendMail(ctx, msg)
}

func (s *Server) sanitizeNewsletterError(err error, cfg notify.Config) string {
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
	if utf8.RuneCountInString(out) > newsletterMaxErrorRunes {
		out = string([]rune(out)[:newsletterMaxErrorRunes]) + "…"
	}
	return out
}

// ---------------- landing pages & confirmation ----------------

func wantsHTMLResponse(r *http.Request) bool {
	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if strings.HasPrefix(ct, "application/x-www-form-urlencoded") || strings.HasPrefix(ct, "multipart/form-data") {
		return true
	}
	return strings.Contains(strings.ToLower(r.Header.Get("Accept")), "text/html")
}

func newsletterPageHTML(lang, title, body string) string {
	if lang == "en" {
		return `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>` +
			html.EscapeString(title) + `</title><link rel="stylesheet" href="/assets/mote/fonts/fonts.css?v=1.0.6"><style>body{margin:0;background:#f6f6f4;color:#1f2328;font:16px/1.65 "Inter Variable","Noto Sans SC Variable",sans-serif;font-synthesis-weight:none}main{max-width:520px;margin:12vh auto;padding:32px;background:#fff;border:1px solid #e5e5e1;border-radius:8px}h1{margin:0 0 12px;font-family:"Smiley Sans","Inter Variable","Noto Sans SC Variable",sans-serif;font-size:21px;font-weight:400}p{margin:0 0 18px;color:#444}button{height:40px;padding:0 20px;border:1px solid #1f2328;border-radius:6px;background:#1f2328;color:#fff;font:inherit;font-size:15px;cursor:pointer}a{color:#1f2328}</style></head><body><main><h1>` +
			html.EscapeString(title) + `</h1>` + body + `</main></body></html>`
	}
	return `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>` +
		html.EscapeString(title) + `</title><link rel="stylesheet" href="/assets/mote/fonts/fonts.css?v=1.0.6"><style>body{margin:0;background:#f6f6f4;color:#1f2328;font:16px/1.65 "Inter Variable","Noto Sans SC Variable",sans-serif;font-synthesis-weight:none}main{max-width:520px;margin:12vh auto;padding:32px;background:#fff;border:1px solid #e5e5e1;border-radius:8px}h1{margin:0 0 12px;font-family:"Smiley Sans","Inter Variable","Noto Sans SC Variable",sans-serif;font-size:21px;font-weight:400}p{margin:0 0 18px;color:#444}button{height:40px;padding:0 20px;border:1px solid #1f2328;border-radius:6px;background:#1f2328;color:#fff;font:inherit;font-size:15px;cursor:pointer}a{color:#1f2328}</style></head><body><main><h1>` +
		html.EscapeString(title) + `</h1>` + body + `</main></body></html>`
}

func writeHTML(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

func (s *Server) renderNewsletterOutcome(w http.ResponseWriter, status int, title, message string) {
	lang := "zh-CN"
	if s.newsletterEnglish() {
		lang = "en"
	}
	back := `<p><a href="/">` + html.EscapeString(s.nlText("返回首页", "Back to home")) + `</a></p>`
	writeHTML(w, status, newsletterPageHTML(lang, title, `<p>`+html.EscapeString(message)+`</p>`+back))
}

func (s *Server) handleNewsletterConfirmLanding(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	lang := "zh-CN"
	if s.newsletterEnglish() {
		lang = "en"
	}
	token := strings.TrimSpace(r.URL.Query().Get("token"))
	if token == "" || len(token) > 256 {
		title := s.nlText("确认链接无效", "Invalid confirmation link")
		writeHTML(w, http.StatusBadRequest, newsletterPageHTML(lang, title, `<p>`+html.EscapeString(s.nlText("链接缺少确认令牌，请重新订阅。", "This link is missing its token. Please subscribe again."))+`</p>`))
		return
	}
	sub, err := st.FindSubscriberByConfirmHash(r.Context(), hashToken(token))
	if err != nil || sub.Status != "pending" {
		title := s.nlText("确认链接无效", "Invalid confirmation link")
		writeHTML(w, http.StatusBadRequest, newsletterPageHTML(lang, title, `<p>`+html.EscapeString(s.nlText("链接无效或已使用。如果已经确认，无需重复操作。", "This link is invalid or has already been used."))+`</p>`))
		return
	}
	if sub.ConfirmExpiresAt > 0 && sub.ConfirmExpiresAt < time.Now().Unix() {
		title := s.nlText("确认链接已过期", "Confirmation link expired")
		writeHTML(w, http.StatusGone, newsletterPageHTML(lang, title, `<p>`+html.EscapeString(s.nlText("链接已超过 48 小时，请返回网站重新订阅。", "This link is older than 48 hours. Please subscribe again."))+`</p>`))
		return
	}
	title := s.nlText("确认订阅", "Confirm subscription")
	body := `<p>` + html.EscapeString(s.nlText("请点击下方按钮完成订阅确认。", "Click the button below to confirm your subscription.")) + `</p>` +
		`<form method="post" action="/api/v1/newsletter/confirm">` +
		`<input type="hidden" name="token" value="` + html.EscapeString(token) + `">` +
		`<button type="submit">` + html.EscapeString(title) + `</button></form>`
	writeHTML(w, http.StatusOK, newsletterPageHTML(lang, title, body))
}

func readNewsletterToken(w http.ResponseWriter, r *http.Request, allowQuery bool) (string, bool) {
	if wantsHTMLResponse(r) {
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		if err := r.ParseForm(); err != nil {
			writeFail(w, http.StatusBadRequest, "invalid_request", "请求格式无效")
			return "", false
		}
		if tok := strings.TrimSpace(r.PostForm.Get("token")); tok != "" {
			return tok, true
		}
		if allowQuery {
			return strings.TrimSpace(r.URL.Query().Get("token")), true
		}
		return "", true
	}
	var req struct {
		Token string `json:"token"`
	}
	if !decodeJSON(w, r, &req, 8<<10) {
		return "", false
	}
	return strings.TrimSpace(req.Token), true
}

func (s *Server) handleNewsletterConfirm(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	htmlMode := wantsHTMLResponse(r)
	token, ok := readNewsletterToken(w, r, false)
	if !ok {
		return
	}
	if token == "" || len(token) > 256 {
		if htmlMode {
			s.renderNewsletterOutcome(w, http.StatusBadRequest, s.nlText("确认链接无效", "Invalid confirmation link"), s.nlText("链接无效或已使用。", "This link is invalid or has already been used."))
			return
		}
		writeFail(w, http.StatusBadRequest, "invalid_token", s.nlText("确认链接无效或已使用", "Invalid or already used confirmation token"))
		return
	}
	_, err := st.ConfirmSubscriber(r.Context(), hashToken(token), time.Now().UTC().Unix())
	if err != nil {
		if errors.Is(err, store.ErrTokenExpired) {
			if htmlMode {
				s.renderNewsletterOutcome(w, http.StatusGone, s.nlText("确认链接已过期", "Confirmation link expired"), s.nlText("链接已超过 48 小时，请返回网站重新订阅。", "This link is older than 48 hours. Please subscribe again."))
				return
			}
			writeFail(w, http.StatusGone, "token_expired", s.nlText("确认链接已过期", "Confirmation link expired"))
			return
		}
		if errors.Is(err, store.ErrInvalidState) || errors.Is(err, store.ErrNotFound) {
			if htmlMode {
				s.renderNewsletterOutcome(w, http.StatusBadRequest, s.nlText("确认链接无效", "Invalid confirmation link"), s.nlText("链接无效或已使用。", "This link is invalid or has already been used."))
				return
			}
			writeFail(w, http.StatusBadRequest, "invalid_token", s.nlText("确认链接无效或已使用", "Invalid or already used confirmation token"))
			return
		}
		writeStoreError(w, err)
		return
	}
	if htmlMode {
		s.renderNewsletterOutcome(w, http.StatusOK, s.nlText("订阅已确认", "Subscription confirmed"), s.nlText("你已经成功订阅后续更新。", "You are now subscribed to future updates."))
		return
	}
	writeOK(w, map[string]any{"confirmed": true}, nil)
}

func (s *Server) handleNewsletterUnsubscribePage(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	lang := "zh-CN"
	if s.newsletterEnglish() {
		lang = "en"
	}
	htmlMode := wantsHTMLResponse(r)
	if r.Method == http.MethodPost && !htmlMode && strings.Contains(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		token, ok := readNewsletterToken(w, r, true)
		if !ok {
			return
		}
		s.performNewsletterUnsubscribe(w, r, st, token, false)
		return
	}
	token := strings.TrimSpace(r.URL.Query().Get("token"))
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		_ = r.ParseForm()
		if tok := strings.TrimSpace(r.Form.Get("token")); tok != "" {
			token = tok
		}
		if token == "" || len(token) > 256 {
			title := s.nlText("退订链接无效", "Invalid unsubscribe link")
			writeHTML(w, http.StatusBadRequest, newsletterPageHTML(lang, title, `<p>`+html.EscapeString(s.nlText("链接缺少退订令牌。", "This link is missing its token."))+`</p>`))
			return
		}
		s.performNewsletterUnsubscribe(w, r, st, token, true)
		return
	}
	if token == "" || len(token) > 256 {
		title := s.nlText("退订链接无效", "Invalid unsubscribe link")
		writeHTML(w, http.StatusBadRequest, newsletterPageHTML(lang, title, `<p>`+html.EscapeString(s.nlText("链接缺少退订令牌。", "This link is missing its token."))+`</p>`))
		return
	}
	sub, err := st.FindSubscriberByUnsubHash(r.Context(), hashToken(token))
	if err != nil {
		title := s.nlText("退订链接无效", "Invalid unsubscribe link")
		writeHTML(w, http.StatusBadRequest, newsletterPageHTML(lang, title, `<p>`+html.EscapeString(s.nlText("链接无效，请检查邮件中的完整链接。", "This link is invalid. Please check the full link in your email."))+`</p>`))
		return
	}
	if sub.Status == "unsubscribed" {
		s.renderNewsletterOutcome(w, http.StatusOK, s.nlText("已退订", "Unsubscribed"), s.nlText("该邮箱已经退订，不会继续收到群发邮件。", "This address is already unsubscribed and will not receive future campaigns."))
		return
	}
	title := s.nlText("退订邮件", "Unsubscribe")
	body := `<p>` + html.EscapeString(s.nlText("确认后，该邮箱将不再收到群发邮件。", "After confirming, this address will no longer receive campaign emails.")) + `</p>` +
		`<form method="post" action="/newsletter/unsubscribe">` +
		`<input type="hidden" name="token" value="` + html.EscapeString(token) + `">` +
		`<button type="submit">` + html.EscapeString(s.nlText("确认退订", "Confirm unsubscribe")) + `</button></form>`
	writeHTML(w, http.StatusOK, newsletterPageHTML(lang, title, body))
}

func (s *Server) performNewsletterUnsubscribe(w http.ResponseWriter, r *http.Request, st *store.Store, token string, htmlMode bool) {
	if token == "" || len(token) > 256 {
		if htmlMode {
			s.renderNewsletterOutcome(w, http.StatusBadRequest, s.nlText("退订链接无效", "Invalid unsubscribe link"), s.nlText("链接缺少退订令牌。", "This link is missing its token."))
			return
		}
		writeFail(w, http.StatusBadRequest, "invalid_token", s.nlText("退订链接无效", "Invalid unsubscribe token"))
		return
	}
	if _, err := st.UnsubscribeSubscriberByHash(r.Context(), hashToken(token), time.Now().UTC().Unix()); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			if htmlMode {
				s.renderNewsletterOutcome(w, http.StatusBadRequest, s.nlText("退订链接无效", "Invalid unsubscribe link"), s.nlText("链接无效，请检查邮件中的完整链接。", "This link is invalid. Please check the full link in your email."))
				return
			}
			writeFail(w, http.StatusBadRequest, "invalid_token", s.nlText("退订链接无效", "Invalid unsubscribe token"))
			return
		}
		writeStoreError(w, err)
		return
	}
	if htmlMode {
		s.renderNewsletterOutcome(w, http.StatusOK, s.nlText("已退订", "Unsubscribed"), s.nlText("该邮箱已退订，不会继续收到群发邮件。", "This address has been unsubscribed and will not receive future campaigns."))
		return
	}
	writeOK(w, map[string]any{"unsubscribed": true}, nil)
}

// ---------------- email rendering ----------------

func cleanNewsletterSubject(raw string) string {
	raw = strings.NewReplacer("\r", "", "\n", "").Replace(raw)
	return strings.TrimSpace(raw)
}

// newsletterBrandedHTML wraps newsletter content in the same branded shell
// used by notification emails (site logo without a backing colour, site name,
// description and footer).
func (s *Server) newsletterBrandedHTML(english bool, subject, inner string) string {
	lang := "zh-CN"
	if english {
		lang = "en"
	}
	values := s.baseTemplateValues()
	if strings.TrimSpace(values["site_url"]) == "" {
		values["site_url"] = strings.TrimRight(s.newsletterBaseURL(), "/")
	}
	values["subject"] = subject
	values["newsletter_body_html"] = inner
	return renderTemplate(emailShellFor(lang, "{{newsletter_body_html}}"), values, true)
}

func (s *Server) newsletterActionEmailHTML(english bool, subject, body, actionURL, actionLabel string) string {
	accent := "#b0492d"
	inner := `<h1 style="margin:0 0 16px;font-size:24px;line-height:1.35;letter-spacing:-.02em;color:#2b2520">` + html.EscapeString(subject) + `</h1>` +
		`<p style="margin:0 0 22px;color:#6f6255;font-size:14px">` + html.EscapeString(body) + `</p>` +
		`<p style="margin:0 0 6px"><a href="` + html.EscapeString(actionURL) + `" style="display:inline-block;padding:11px 22px;border-radius:999px;background:` + accent + `;color:#fff8ef;text-decoration:none;font-size:14px;font-weight:600">` + html.EscapeString(actionLabel) + `</a></p>`
	return s.newsletterBrandedHTML(english, subject, inner)
}

func (s *Server) newsletterCampaignHTML(english bool, subject, contentMD, unsubscribeURL string) string {
	footerText := "你收到这封邮件是因为你订阅了本站的更新。"
	unsubLabel := "退订"
	if english {
		footerText = "You received this email because you subscribed to updates from this site."
		unsubLabel = "Unsubscribe"
	}
	inner := `<h1 style="margin:0 0 18px;font-size:24px;line-height:1.35;letter-spacing:-.02em;color:#2b2520">` + html.EscapeString(subject) + `</h1>` +
		`<div class="newsletter-content" style="font-size:15px;color:#4a4036">` + markdown.RenderSafe(contentMD) + `</div>` +
		`<div style="margin:28px 0 0;padding:16px 0 2px;border-top:1px solid #eee4d5;color:#9b8d7d;font-size:12px;line-height:1.7">` +
		footerText + ` <a href="` + html.EscapeString(unsubscribeURL) + `" style="color:#8a7c6c;text-decoration:underline">` + unsubLabel + `</a></div>`
	return s.newsletterBrandedHTML(english, subject, inner)
}

// ---------------- newsletter worker ----------------

func (s *Server) wakeNewsletterWorker() {
	if s.newsletterWake == nil {
		return
	}
	select {
	case s.newsletterWake <- struct{}{}:
	default:
	}
}

func (s *Server) startNewsletterWorker() {
	if s.db() == nil || !s.moduleEnabled("newsletter") {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.newsletterCancel = cancel
	s.newsletterWake = make(chan struct{}, 1)
	s.batch2WG.Add(1)
	go func() {
		defer s.batch2WG.Done()
		s.processNewsletterQueue(ctx)
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-s.newsletterWake:
			case <-ticker.C:
			}
			s.processNewsletterQueue(ctx)
		}
	}()
}

func (s *Server) stopNewsletterWorker() {
	if s.newsletterCancel != nil {
		s.newsletterCancel()
	}
}

func sleepContext(ctx context.Context, d time.Duration) {
	if d <= 0 {
		return
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

// processNewsletterQueue delivers pending campaign emails sequentially. It
// stops as soon as SMTP is unavailable or no pending deliveries remain, and is
// safe to call after a restart because pending rows are persisted.
func (s *Server) processNewsletterQueue(ctx context.Context) {
	st := s.db()
	if st == nil {
		return
	}
	for {
		if ctx.Err() != nil {
			return
		}
		cfg := s.notifyConfig()
		if !notify.SMTPReady(cfg) {
			return
		}
		ids, err := st.ResumeSendingCampaigns(ctx)
		if err != nil {
			slog.Warn("newsletter resume", "err", err)
			return
		}
		if len(ids) == 0 {
			return
		}
		progressed := false
		for _, id := range ids {
			if ctx.Err() != nil {
				return
			}
			if s.processNextNewsletterDelivery(ctx, st, cfg, id) {
				progressed = true
				sleepContext(ctx, s.newsletterDelay)
			}
		}
		if !progressed {
			return
		}
	}
}

func (s *Server) processNextNewsletterDelivery(ctx context.Context, st *store.Store, cfg notify.Config, campaignID int64) bool {
	pending, err := st.PendingDeliveries(ctx, campaignID, 1)
	if err != nil {
		slog.Warn("newsletter pending deliveries", "campaign_id", campaignID, "err", err)
		return false
	}
	if len(pending) == 0 {
		return false
	}
	delivery := pending[0]
	fail := func(msg string) bool {
		if err := st.MarkDeliveryFailed(ctx, delivery.ID, msg, time.Now().UTC().Unix()); err != nil {
			slog.Warn("newsletter mark failed", "delivery_id", delivery.ID, "err", err)
		}
		return true
	}
	campaign, err := st.GetCampaign(ctx, campaignID)
	if err != nil {
		return fail("活动记录不存在")
	}
	base := s.newsletterBaseURL()
	if base == "" {
		return fail("站点地址未配置，无法生成退订链接")
	}
	secret, err := s.newsletterSecret(ctx)
	if err != nil {
		return fail("无法生成退订链接")
	}
	subject := cleanNewsletterSubject(campaign.Subject)
	if subject == "" {
		return fail("邮件主题为空")
	}
	unsubRaw := newsletterUnsubscribeToken(secret, delivery.Email)
	unsubURL := base + "/newsletter/unsubscribe?token=" + url.QueryEscape(unsubRaw)
	english := s.newsletterEnglish()
	htmlBody := s.newsletterCampaignHTML(english, subject, campaign.ContentMD, unsubURL)
	textBody := campaign.ContentMD + "\n\n" + unsubURL
	msg := notify.Message{
		To: delivery.Email, Subject: subject, HTML: htmlBody, Text: textBody,
		Headers: map[string]string{
			"List-Unsubscribe":      "<" + unsubURL + ">",
			"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
		},
	}
	sctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	err = s.sendNewsletterMail(sctx, cfg, msg)
	cancel()
	now := time.Now().UTC().Unix()
	if err != nil {
		reason := s.sanitizeNewsletterError(err, cfg)
		if mErr := st.MarkDeliveryFailed(ctx, delivery.ID, reason, now); mErr != nil {
			slog.Warn("newsletter mark failed", "delivery_id", delivery.ID, "err", mErr)
		}
		return true
	}
	if err := st.MarkDeliverySent(ctx, delivery.ID, now); err != nil {
		slog.Warn("newsletter mark sent", "delivery_id", delivery.ID, "err", err)
	}
	return true
}

// ---------------- admin: subscribers ----------------

func newsletterPageMeta(page, limit, total int) map[string]any {
	totalPages := 0
	if limit > 0 && total > 0 {
		totalPages = (total + limit - 1) / limit
	}
	return map[string]any{"pagination": store.PageMeta{Page: page, Limit: limit, Total: total, TotalPages: totalPages}}
}

func (s *Server) handleAdminNewsletterSubscribers(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status != "" && status != "pending" && status != "active" && status != "unsubscribed" {
		s.badRequest(w, "订阅状态无效")
		return
	}
	page := queryInt(r, "page", 1, 1, 100000)
	limit := queryInt(r, "limit", 20, 1, 100)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	items, total, err := st.ListSubscribers(r.Context(), store.SubscriberFilter{Status: status, Query: q, Limit: limit, Offset: (page - 1) * limit})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, items, newsletterPageMeta(page, limit, total))
}

func (s *Server) handleAdminNewsletterStats(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	stats, err := st.SubscriberStats(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	cfg := s.notifyConfig()
	writeOK(w, map[string]any{
		"subscribers": stats,
		"smtp_ready":  notify.SMTPReady(cfg),
		"site_url":    s.newsletterBaseURL(),
	}, nil)
}

func csvSafeCell(v string) string {
	if v == "" {
		return v
	}
	switch v[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + v
	}
	return v
}

func (s *Server) handleAdminNewsletterExport(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="newsletter-subscribers.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"email", "status", "created_at", "confirmed_at", "unsubscribed_at", "source"})
	offset := 0
	const pageSize = 200
	for {
		if r.Context().Err() != nil {
			return
		}
		items, total, err := st.ListSubscribers(r.Context(), store.SubscriberFilter{Limit: pageSize, Offset: offset})
		if err != nil {
			break
		}
		for _, sub := range items {
			_ = cw.Write([]string{
				csvSafeCell(sub.Email), csvSafeCell(sub.Status),
				strconv.FormatInt(sub.CreatedAt, 10), strconv.FormatInt(sub.ConfirmedAt, 10),
				strconv.FormatInt(sub.UnsubscribedAt, 10), csvSafeCell(sub.Source),
			})
		}
		offset += len(items)
		if len(items) == 0 || offset >= total {
			break
		}
	}
	cw.Flush()
}

func (s *Server) handleAdminDeleteNewsletterSubscriber(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "订阅者 ID 无效")
		return
	}
	if err := st.DeleteSubscriber(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{"deleted": true}, nil)
}

// ---------------- admin: campaigns ----------------

type newsletterCampaignRequest struct {
	Subject   string `json:"subject"`
	ContentMD string `json:"content_md"`
}

func normalizeNewsletterCampaignInput(req newsletterCampaignRequest) (string, string, string) {
	subject := cleanNewsletterSubject(req.Subject)
	content := strings.ReplaceAll(req.ContentMD, "\r\n", "\n")
	if subject == "" {
		return "", "", "请填写邮件主题"
	}
	if utf8.RuneCountInString(subject) > newsletterMaxSubject {
		return "", "", "邮件主题不能超过 200 个字符"
	}
	if len(content) > newsletterMaxContent {
		return "", "", "邮件正文过长"
	}
	return subject, content, ""
}

func (s *Server) handleAdminListNewsletterCampaigns(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	page := queryInt(r, "page", 1, 1, 100000)
	limit := queryInt(r, "limit", 20, 1, 100)
	items, total, err := st.ListCampaigns(r.Context(), limit, (page-1)*limit)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, items, newsletterPageMeta(page, limit, total))
}

func (s *Server) handleAdminCreateNewsletterCampaign(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	var req newsletterCampaignRequest
	if !decodeJSON(w, r, &req, newsletterMaxContent+16<<10) {
		return
	}
	subject, content, msg := normalizeNewsletterCampaignInput(req)
	if msg != "" {
		s.badRequest(w, msg)
		return
	}
	campaign, err := st.CreateCampaign(r.Context(), subject, content, time.Now().UTC().Unix())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeCreated(w, campaign)
}

func (s *Server) handleAdminGetNewsletterCampaign(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "活动 ID 无效")
		return
	}
	campaign, err := st.GetCampaign(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, campaign, nil)
}

func (s *Server) handleAdminUpdateNewsletterCampaign(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "活动 ID 无效")
		return
	}
	var req newsletterCampaignRequest
	if !decodeJSON(w, r, &req, newsletterMaxContent+16<<10) {
		return
	}
	subject, content, msg := normalizeNewsletterCampaignInput(req)
	if msg != "" {
		s.badRequest(w, msg)
		return
	}
	campaign, err := st.UpdateCampaign(r.Context(), id, subject, content, time.Now().UTC().Unix())
	if err != nil {
		if errors.Is(err, store.ErrInvalidState) {
			writeFail(w, http.StatusConflict, "invalid_state", "只有草稿可以编辑")
			return
		}
		writeStoreError(w, err)
		return
	}
	writeOK(w, campaign, nil)
}

func (s *Server) handleAdminDeleteNewsletterCampaign(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "活动 ID 无效")
		return
	}
	if err := st.DeleteCampaign(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrInvalidState) {
			writeFail(w, http.StatusConflict, "invalid_state", "已开始发送的活动不能删除")
			return
		}
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{"deleted": true}, nil)
}

type newsletterPreviewRequest struct {
	Subject   *string `json:"subject"`
	ContentMD *string `json:"content_md"`
}

func (s *Server) handleAdminPreviewNewsletterCampaign(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "活动 ID 无效")
		return
	}
	campaign, err := st.GetCampaign(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	subject := campaign.Subject
	content := campaign.ContentMD
	body, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, newsletterMaxContent+16<<10))
	if len(strings.TrimSpace(string(body))) > 0 {
		var req newsletterPreviewRequest
		if err := json.Unmarshal(body, &req); err != nil {
			s.badRequest(w, "JSON 格式无效")
			return
		}
		if req.Subject != nil {
			subject = *req.Subject
		}
		if req.ContentMD != nil {
			content = *req.ContentMD
		}
	}
	subject = cleanNewsletterSubject(subject)
	if subject == "" {
		subject = s.nlText("（未填写主题）", "(No subject)")
	}
	base := s.newsletterBaseURL()
	sampleUnsub := base + "/newsletter/unsubscribe?token=preview"
	htmlBody := s.newsletterCampaignHTML(s.newsletterEnglish(), subject, content, sampleUnsub)
	writeOK(w, map[string]any{
		"subject":    subject,
		"html":       markdown.RenderSafe(content),
		"email_html": htmlBody,
	}, nil)
}

type newsletterTestRequest struct {
	Email string `json:"email"`
}

func (s *Server) handleAdminTestNewsletterCampaign(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "活动 ID 无效")
		return
	}
	campaign, err := st.GetCampaign(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	var req newsletterTestRequest
	if !decodeJSON(w, r, &req, 16<<10) {
		return
	}
	cfg := s.notifyConfig()
	if !notify.SMTPReady(cfg) {
		writeFail(w, http.StatusBadRequest, "smtp_not_configured", "请先在通知设置中配置 SMTP")
		return
	}
	to := strings.TrimSpace(req.Email)
	if to == "" {
		to = strings.TrimSpace(cfg.AdminEmail)
	}
	to, err = normalizeNewsletterEmail(to)
	if err != nil {
		s.badRequest(w, "请填写有效的测试收件邮箱")
		return
	}
	subject := cleanNewsletterSubject(campaign.Subject)
	if subject == "" {
		s.badRequest(w, "请先填写邮件主题")
		return
	}
	prefix := s.nlText("[测试] ", "[Test] ")
	base := s.newsletterBaseURL()
	if base == "" {
		base = "https://example.invalid"
	}
	htmlBody := s.newsletterCampaignHTML(s.newsletterEnglish(), subject, campaign.ContentMD, base+"/newsletter/unsubscribe")
	sctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	err = s.sendNewsletterMail(sctx, cfg, notify.Message{To: to, Subject: prefix + subject, HTML: htmlBody, Text: campaign.ContentMD})
	cancel()
	if err != nil {
		writeFail(w, http.StatusBadGateway, "send_failed", "测试邮件发送失败："+s.sanitizeNewsletterError(err, cfg))
		return
	}
	writeOK(w, map[string]any{"sent": true, "to": to}, nil)
}

func (s *Server) handleAdminSendNewsletterCampaign(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "活动 ID 无效")
		return
	}
	cfg := s.notifyConfig()
	if !notify.SMTPReady(cfg) {
		writeFail(w, http.StatusBadRequest, "smtp_not_configured", "请先在通知设置中配置 SMTP")
		return
	}
	if s.newsletterBaseURL() == "" {
		s.badRequest(w, "请先在站点设置中填写站点地址")
		return
	}
	if _, err := s.newsletterSecret(r.Context()); err != nil {
		writeFail(w, http.StatusInternalServerError, "internal_error", "服务器处理失败")
		return
	}
	campaign, err := st.StartCampaign(r.Context(), id, time.Now().UTC().Unix())
	if err != nil {
		if errors.Is(err, store.ErrInvalidState) {
			writeFail(w, http.StatusConflict, "invalid_state", "活动不是草稿或没有已确认的订阅者")
			return
		}
		writeStoreError(w, err)
		return
	}
	s.wakeNewsletterWorker()
	writeOK(w, campaign, nil)
}

func (s *Server) handleAdminRetryNewsletterCampaign(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "活动 ID 无效")
		return
	}
	cfg := s.notifyConfig()
	if !notify.SMTPReady(cfg) {
		writeFail(w, http.StatusBadRequest, "smtp_not_configured", "请先在通知设置中配置 SMTP")
		return
	}
	if s.newsletterBaseURL() == "" {
		s.badRequest(w, "请先在站点设置中填写站点地址")
		return
	}
	requeued, err := st.ResetFailedDeliveries(r.Context(), id, time.Now().UTC().Unix())
	if err != nil {
		if errors.Is(err, store.ErrInvalidState) {
			writeFail(w, http.StatusConflict, "invalid_state", "当前活动没有可重试的失败记录")
			return
		}
		writeStoreError(w, err)
		return
	}
	if requeued == 0 {
		writeFail(w, http.StatusConflict, "invalid_state", "当前活动没有可重试的失败记录")
		return
	}
	s.wakeNewsletterWorker()
	campaign, err := st.GetCampaign(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{"campaign": campaign, "requeued": requeued}, nil)
}

func (s *Server) handleAdminNewsletterCampaignDeliveries(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "活动 ID 无效")
		return
	}
	if _, err := st.GetCampaign(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status != "" && status != "pending" && status != "sent" && status != "failed" {
		s.badRequest(w, "投递状态无效")
		return
	}
	page := queryInt(r, "page", 1, 1, 100000)
	limit := queryInt(r, "limit", 20, 1, 100)
	items, total, err := st.CampaignDeliveries(r.Context(), id, status, limit, (page-1)*limit)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, items, newsletterPageMeta(page, limit, total))
}

var _ = fmt.Sprintf

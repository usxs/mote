package newsletter

import (
	"context"
	"errors"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/usxs/mote/internal/markdown"
	"github.com/usxs/mote/internal/notify"
	"github.com/usxs/mote/internal/server/httpx"
	"github.com/usxs/mote/internal/store"
)

// ---------------- public subscription API ----------------

type subscribeRequest struct {
	Email   string `json:"email"`
	Website string `json:"website"`
}

// HandleNewsletterSubscribe serves POST /api/v1/newsletter/subscribe.
func (s *Service) HandleNewsletterSubscribe(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	ip := s.clientIP(r)
	if !s.allowSubscribe(ip) {
		httpx.WriteFail(w, http.StatusTooManyRequests, "too_many_requests", s.text("请求过于频繁，请稍后再试", "Too many requests, please try again later"))
		return
	}
	var req subscribeRequest
	if !httpx.DecodeJSON(w, r, &req, 8<<10) {
		return
	}
	// Honeypot field filled by bots: return the same generic response.
	if strings.TrimSpace(req.Website) != "" {
		httpx.WriteJSON(w, http.StatusAccepted, httpx.Envelope{OK: true, Data: map[string]string{"message": s.text("如果该邮箱尚未订阅，请查收确认邮件", "If this address is not subscribed yet, please check your inbox")}})
		return
	}
	email, err := normalizeEmail(req.Email)
	if err != nil {
		httpx.WriteFail(w, http.StatusBadRequest, "invalid_email", s.text("请输入有效的邮箱地址", "Please enter a valid email address"))
		return
	}
	cfg := s.notifyConfig()
	if !notify.SMTPReady(cfg) {
		httpx.WriteFail(w, http.StatusServiceUnavailable, "newsletter_unavailable", s.text("订阅功能暂时不可用", "Subscriptions are temporarily unavailable"))
		return
	}
	base := s.baseURL()
	if base == "" {
		httpx.WriteFail(w, http.StatusServiceUnavailable, "newsletter_unavailable", s.text("订阅功能暂时不可用", "Subscriptions are temporarily unavailable"))
		return
	}
	secret, err := s.Secret(r.Context())
	if err != nil {
		slog.Error("newsletter secret", "err", err)
		httpx.WriteFail(w, http.StatusInternalServerError, "internal_error", "服务器处理失败")
		return
	}
	rawToken, err := randomToken(32)
	if err != nil {
		slog.Error("newsletter confirm token", "err", err)
		httpx.WriteFail(w, http.StatusInternalServerError, "internal_error", "服务器处理失败")
		return
	}
	now := time.Now().UTC()
	unsubRaw := UnsubscribeToken(secret, email)
	source := "api"
	if s.siteFormEnabled() && r.Header.Get("X-Mote-Newsletter-Form") == "1" {
		source = "site_form"
	}
	// Touch/insert is throttled to one mail per address per 60 seconds and is
	// a no-op for already active subscribers, keeping the public response
	// identical across states.
	created, err := st.UpsertPendingSubscriber(r.Context(), email, hashToken(rawToken), hashToken(unsubRaw),
		now.Add(confirmTTL).Unix(), now.Unix(), source, hashToken("ip:"+ip))
	if err != nil {
		slog.Error("newsletter subscribe", "err", err)
		httpx.WriteFail(w, http.StatusInternalServerError, "internal_error", "服务器处理失败")
		return
	}
	if created {
		confirmURL := base + "/newsletter/confirm?token=" + url.QueryEscape(rawToken)
		subject := s.text("请确认订阅 ", "Confirm your subscription to ") + s.siteTitle()
		body := s.text("请点击下方按钮确认订阅，链接 48 小时内有效。如果这不是你本人的操作，请忽略此邮件。",
			"Click the button below to confirm your subscription. This link expires in 48 hours. If you did not request this, please ignore this email.")
		htmlBody := s.actionEmailHTML(s.english(), subject, body, confirmURL, s.text("确认订阅", "Confirm subscription"))
		nctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		err := s.sendMail(nctx, cfg, notify.Message{To: email, Subject: cleanSubject(subject), HTML: htmlBody, Text: body + "\n\n" + confirmURL})
		cancel()
		if err != nil {
			slog.Warn("newsletter confirm email failed", "err", sanitizeError(err, cfg))
		}
	}
	httpx.WriteJSON(w, http.StatusAccepted, httpx.Envelope{OK: true, Data: map[string]string{
		"message": s.text("如果该邮箱尚未订阅，请查收确认邮件", "If this address is not subscribed yet, please check your inbox"),
	}})
}

// ---------------- landing pages & confirmation ----------------

func wantsHTMLResponse(r *http.Request) bool {
	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if strings.HasPrefix(ct, "application/x-www-form-urlencoded") || strings.HasPrefix(ct, "multipart/form-data") {
		return true
	}
	return strings.Contains(strings.ToLower(r.Header.Get("Accept")), "text/html")
}

// PageHTML renders the standalone confirmation/unsubscribe page.
func PageHTML(lang, title, body string) string {
	if lang == "en" {
		return `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>` +
			html.EscapeString(title) + `</title><link rel="stylesheet" href="/assets/mote/fonts/fonts.css?v=1.1.2"><style>body{margin:0;background:#f6f6f4;color:#1f2328;font:16px/1.65 "Inter Variable","Noto Sans SC Variable",sans-serif;font-synthesis-weight:none}main{max-width:520px;margin:12vh auto;padding:32px;background:#fff;border:1px solid #e5e5e1;border-radius:8px}h1{margin:0 0 12px;font-family:"Smiley Sans","Inter Variable","Noto Sans SC Variable",sans-serif;font-size:21px;font-weight:400}p{margin:0 0 18px;color:#444}button{height:40px;padding:0 20px;border:1px solid #1f2328;border-radius:6px;background:#1f2328;color:#fff;font:inherit;font-size:15px;cursor:pointer}a{color:#1f2328}</style></head><body><main><h1>` +
			html.EscapeString(title) + `</h1>` + body + `</main></body></html>`
	}
	return `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>` +
		html.EscapeString(title) + `</title><link rel="stylesheet" href="/assets/mote/fonts/fonts.css?v=1.1.2"><style>body{margin:0;background:#f6f6f4;color:#1f2328;font:16px/1.65 "Inter Variable","Noto Sans SC Variable",sans-serif;font-synthesis-weight:none}main{max-width:520px;margin:12vh auto;padding:32px;background:#fff;border:1px solid #e5e5e1;border-radius:8px}h1{margin:0 0 12px;font-family:"Smiley Sans","Inter Variable","Noto Sans SC Variable",sans-serif;font-size:21px;font-weight:400}p{margin:0 0 18px;color:#444}button{height:40px;padding:0 20px;border:1px solid #1f2328;border-radius:6px;background:#1f2328;color:#fff;font:inherit;font-size:15px;cursor:pointer}a{color:#1f2328}</style></head><body><main><h1>` +
		html.EscapeString(title) + `</h1>` + body + `</main></body></html>`
}

func writeHTML(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

func (s *Service) renderOutcome(w http.ResponseWriter, status int, title, message string) {
	lang := "zh-CN"
	if s.english() {
		lang = "en"
	}
	back := `<p><a href="/">` + html.EscapeString(s.text("返回首页", "Back to home")) + `</a></p>`
	writeHTML(w, status, PageHTML(lang, title, `<p>`+html.EscapeString(message)+`</p>`+back))
}

// HandleNewsletterConfirmLanding serves GET /newsletter/confirm.
func (s *Service) HandleNewsletterConfirmLanding(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	lang := "zh-CN"
	if s.english() {
		lang = "en"
	}
	token := strings.TrimSpace(r.URL.Query().Get("token"))
	if token == "" || len(token) > 256 {
		title := s.text("确认链接无效", "Invalid confirmation link")
		writeHTML(w, http.StatusBadRequest, PageHTML(lang, title, `<p>`+html.EscapeString(s.text("链接缺少确认令牌，请重新订阅。", "This link is missing its token. Please subscribe again."))+`</p>`))
		return
	}
	sub, err := st.FindSubscriberByConfirmHash(r.Context(), hashToken(token))
	if err != nil || sub.Status != "pending" {
		title := s.text("确认链接无效", "Invalid confirmation link")
		writeHTML(w, http.StatusBadRequest, PageHTML(lang, title, `<p>`+html.EscapeString(s.text("链接无效或已使用。如果已经确认，无需重复操作。", "This link is invalid or has already been used."))+`</p>`))
		return
	}
	if sub.ConfirmExpiresAt > 0 && sub.ConfirmExpiresAt < time.Now().Unix() {
		title := s.text("确认链接已过期", "Confirmation link expired")
		writeHTML(w, http.StatusGone, PageHTML(lang, title, `<p>`+html.EscapeString(s.text("链接已超过 48 小时，请返回网站重新订阅。", "This link is older than 48 hours. Please subscribe again."))+`</p>`))
		return
	}
	title := s.text("确认订阅", "Confirm subscription")
	body := `<p>` + html.EscapeString(s.text("请点击下方按钮完成订阅确认。", "Click the button below to confirm your subscription.")) + `</p>` +
		`<form method="post" action="/api/v1/newsletter/confirm">` +
		`<input type="hidden" name="token" value="` + html.EscapeString(token) + `">` +
		`<button type="submit">` + html.EscapeString(title) + `</button></form>`
	writeHTML(w, http.StatusOK, PageHTML(lang, title, body))
}

func readToken(w http.ResponseWriter, r *http.Request, allowQuery bool) (string, bool) {
	if wantsHTMLResponse(r) {
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		if err := r.ParseForm(); err != nil {
			httpx.WriteFail(w, http.StatusBadRequest, "invalid_request", "请求格式无效")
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
	if !httpx.DecodeJSON(w, r, &req, 8<<10) {
		return "", false
	}
	return strings.TrimSpace(req.Token), true
}

// HandleNewsletterConfirm serves POST /api/v1/newsletter/confirm.
func (s *Service) HandleNewsletterConfirm(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	htmlMode := wantsHTMLResponse(r)
	token, ok := readToken(w, r, false)
	if !ok {
		return
	}
	if token == "" || len(token) > 256 {
		if htmlMode {
			s.renderOutcome(w, http.StatusBadRequest, s.text("确认链接无效", "Invalid confirmation link"), s.text("链接无效或已使用。", "This link is invalid or has already been used."))
			return
		}
		httpx.WriteFail(w, http.StatusBadRequest, "invalid_token", s.text("确认链接无效或已使用", "Invalid or already used confirmation token"))
		return
	}
	_, err := st.ConfirmSubscriber(r.Context(), hashToken(token), time.Now().UTC().Unix())
	if err != nil {
		if errors.Is(err, store.ErrTokenExpired) {
			if htmlMode {
				s.renderOutcome(w, http.StatusGone, s.text("确认链接已过期", "Confirmation link expired"), s.text("链接已超过 48 小时，请返回网站重新订阅。", "This link is older than 48 hours. Please subscribe again."))
				return
			}
			httpx.WriteFail(w, http.StatusGone, "token_expired", s.text("确认链接已过期", "Confirmation link expired"))
			return
		}
		if errors.Is(err, store.ErrInvalidState) || errors.Is(err, store.ErrNotFound) {
			if htmlMode {
				s.renderOutcome(w, http.StatusBadRequest, s.text("确认链接无效", "Invalid confirmation link"), s.text("链接无效或已使用。", "This link is invalid or has already been used."))
				return
			}
			httpx.WriteFail(w, http.StatusBadRequest, "invalid_token", s.text("确认链接无效或已使用", "Invalid or already used confirmation token"))
			return
		}
		httpx.WriteStoreError(w, err)
		return
	}
	if htmlMode {
		s.renderOutcome(w, http.StatusOK, s.text("订阅已确认", "Subscription confirmed"), s.text("你已经成功订阅后续更新。", "You are now subscribed to future updates."))
		return
	}
	httpx.WriteOK(w, map[string]any{"confirmed": true}, nil)
}

// HandleNewsletterUnsubscribePage serves GET/POST /newsletter/unsubscribe.
func (s *Service) HandleNewsletterUnsubscribePage(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	lang := "zh-CN"
	if s.english() {
		lang = "en"
	}
	htmlMode := wantsHTMLResponse(r)
	if r.Method == http.MethodPost && !htmlMode && strings.Contains(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		token, ok := readToken(w, r, true)
		if !ok {
			return
		}
		s.performUnsubscribe(w, r, st, token, false)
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
			title := s.text("退订链接无效", "Invalid unsubscribe link")
			writeHTML(w, http.StatusBadRequest, PageHTML(lang, title, `<p>`+html.EscapeString(s.text("链接缺少退订令牌。", "This link is missing its token."))+`</p>`))
			return
		}
		s.performUnsubscribe(w, r, st, token, true)
		return
	}
	if token == "" || len(token) > 256 {
		title := s.text("退订链接无效", "Invalid unsubscribe link")
		writeHTML(w, http.StatusBadRequest, PageHTML(lang, title, `<p>`+html.EscapeString(s.text("链接缺少退订令牌。", "This link is missing its token."))+`</p>`))
		return
	}
	sub, err := st.FindSubscriberByUnsubHash(r.Context(), hashToken(token))
	if err != nil {
		title := s.text("退订链接无效", "Invalid unsubscribe link")
		writeHTML(w, http.StatusBadRequest, PageHTML(lang, title, `<p>`+html.EscapeString(s.text("链接无效，请检查邮件中的完整链接。", "This link is invalid. Please check the full link in your email."))+`</p>`))
		return
	}
	if sub.Status == "unsubscribed" {
		s.renderOutcome(w, http.StatusOK, s.text("已退订", "Unsubscribed"), s.text("该邮箱已经退订，不会继续收到群发邮件。", "This address is already unsubscribed and will not receive future campaigns."))
		return
	}
	title := s.text("退订邮件", "Unsubscribe")
	body := `<p>` + html.EscapeString(s.text("确认后，该邮箱将不再收到群发邮件。", "After confirming, this address will no longer receive campaign emails.")) + `</p>` +
		`<form method="post" action="/newsletter/unsubscribe">` +
		`<input type="hidden" name="token" value="` + html.EscapeString(token) + `">` +
		`<button type="submit">` + html.EscapeString(s.text("确认退订", "Confirm unsubscribe")) + `</button></form>`
	writeHTML(w, http.StatusOK, PageHTML(lang, title, body))
}

func (s *Service) performUnsubscribe(w http.ResponseWriter, r *http.Request, st *store.Store, token string, htmlMode bool) {
	if token == "" || len(token) > 256 {
		if htmlMode {
			s.renderOutcome(w, http.StatusBadRequest, s.text("退订链接无效", "Invalid unsubscribe link"), s.text("链接缺少退订令牌。", "This link is missing its token."))
			return
		}
		httpx.WriteFail(w, http.StatusBadRequest, "invalid_token", s.text("退订链接无效", "Invalid unsubscribe token"))
		return
	}
	if _, err := st.UnsubscribeSubscriberByHash(r.Context(), hashToken(token), time.Now().UTC().Unix()); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			if htmlMode {
				s.renderOutcome(w, http.StatusBadRequest, s.text("退订链接无效", "Invalid unsubscribe link"), s.text("链接无效，请检查邮件中的完整链接。", "This link is invalid. Please check the full link in your email."))
				return
			}
			httpx.WriteFail(w, http.StatusBadRequest, "invalid_token", s.text("退订链接无效", "Invalid unsubscribe token"))
			return
		}
		httpx.WriteStoreError(w, err)
		return
	}
	if htmlMode {
		s.renderOutcome(w, http.StatusOK, s.text("已退订", "Unsubscribed"), s.text("该邮箱已退订，不会继续收到群发邮件。", "This address has been unsubscribed and will not receive future campaigns."))
		return
	}
	httpx.WriteOK(w, map[string]any{"unsubscribed": true}, nil)
}

// ---------------- email rendering ----------------

func (s *Service) actionEmailHTML(english bool, subject, body, actionURL, actionLabel string) string {
	accent := "#b0492d"
	inner := `<h1 style="margin:0 0 16px;font-size:24px;line-height:1.35;letter-spacing:-.02em;color:#2b2520">` + html.EscapeString(subject) + `</h1>` +
		`<p style="margin:0 0 22px;color:#6f6255;font-size:14px">` + html.EscapeString(body) + `</p>` +
		`<p style="margin:0 0 6px"><a href="` + html.EscapeString(actionURL) + `" style="display:inline-block;padding:11px 22px;border-radius:999px;background:` + accent + `;color:#fff8ef;text-decoration:none;font-size:14px;font-weight:600">` + html.EscapeString(actionLabel) + `</a></p>`
	return s.brandedEmail(english, subject, inner)
}

func (s *Service) campaignHTML(english bool, subject, contentMD, unsubscribeURL string) string {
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
	return s.brandedEmail(english, subject, inner)
}

package server

import (
	"context"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/usxs/mote/internal/notify"
	"github.com/usxs/mote/internal/store"
)

func (s *Server) notifyConfig() notify.Config {
	st := s.db()
	if st == nil {
		return notify.Config{}.Normalized()
	}
	return notify.FromSettings(st.Setting)
}

func (s *Server) handleAdminGetNotify(w http.ResponseWriter, r *http.Request) {
	writeOK(w, s.notifyConfig().Public(), nil)
}

type notifyRequest struct {
	notify.Config
}

func (s *Server) handleAdminSaveNotify(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	current := s.notifyConfig()
	var req notifyRequest
	if !decodeJSON(w, r, &req, 64<<10) {
		return
	}
	cfg := req.Config.Normalized()
	if cfg.SMTPPassword == "" {
		cfg.SMTPPassword = current.SMTPPassword
	}
	if cfg.BarkDeviceKey == "" {
		cfg.BarkDeviceKey = current.BarkDeviceKey
	}
	if err := cfg.Validate(); err != nil {
		s.badRequest(w, err.Error())
		return
	}
	if err := st.SetSettings(r.Context(), cfg.Values()); err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, cfg.Public(), nil)
}

func (s *Server) handleAdminTestNotify(w http.ResponseWriter, r *http.Request) {
	cfg := s.notifyConfig()
	if !cfg.Enabled {
		s.badRequest(w, "请先启用通知并保存配置")
		return
	}
	if cfg.AdminEmail == "" && !cfg.BarkEnabled {
		s.badRequest(w, "请填写站长邮箱或启用 Bark")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	var sent []string
	if cfg.AdminEmail != "" && cfg.SMTPHost != "" {
		if err := cfg.SendMail(ctx, notify.Message{
			To:      cfg.AdminEmail,
			Subject: "Mote 通知测试",
			HTML:    `<p>这是一封来自 Mote 的测试邮件。</p><p>如果你收到它，SMTP 配置是正确的。</p>`,
		}); err != nil {
			s.badRequest(w, "邮件发送失败："+err.Error())
			return
		}
		sent = append(sent, "email")
	}
	if cfg.BarkEnabled {
		if err := cfg.SendBark(ctx, "Mote 通知测试", "Bark 推送配置正确。", ""); err != nil {
			s.badRequest(w, "Bark 推送失败："+err.Error())
			return
		}
		sent = append(sent, "bark")
	}
	if len(sent) == 0 {
		s.badRequest(w, "没有可用的通知通道")
		return
	}
	writeOK(w, map[string]any{"sent": sent}, nil)
}

// notifyNewComment informs the site owner about every new submission.
func (s *Server) notifyNewComment(comment *store.Comment, post *store.Post) {
	if comment == nil || post == nil {
		return
	}
	cfg := s.notifyConfig()
	if !cfg.Enabled {
		return
	}
	c := *comment
	url := s.postURL(post.Slug)
	subject := "新评论：" + post.Title
	heading := "新评论待处理"
	if c.Status == "approved" {
		heading = "新评论已发布"
	}
	body := s.commentHTML(heading, c.Name, c.Content, url, c.Status)
	barkBody := truncateRunes(c.Content, 120)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		if cfg.AdminEmail != "" {
			if err := cfg.SendMail(ctx, notify.Message{To: cfg.AdminEmail, Subject: subject, HTML: body}); err != nil {
				slog.Warn("send new-comment email failed", "error", err)
			}
		}
		if err := cfg.SendBark(ctx, "新评论 · "+c.Name, barkBody, url); err != nil {
			slog.Warn("send new-comment bark failed", "error", err)
		}
	}()
}

// notifyCommentApproved sends the author confirmation and, for a reply, tells
// the parent author. Both messages are deliberately best-effort.
func (s *Server) notifyCommentApproved(comment *store.Comment, post *store.Post) {
	if comment == nil || post == nil {
		return
	}
	cfg := s.notifyConfig()
	if !cfg.Enabled || cfg.SMTPHost == "" {
		return
	}
	c := *comment
	var parent *store.Comment
	if c.ParentID != nil {
		if p, err := s.db().GetComment(context.Background(), *c.ParentID); err == nil {
			parent = p
		}
	}
	url := s.postURL(post.Slug)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		if c.Email != "" {
			body := s.commentHTML("你的评论已通过审核", c.Name, c.Content, url, "approved")
			if err := cfg.SendMail(ctx, notify.Message{To: c.Email, Subject: "你的评论已通过审核 · " + post.Title, HTML: body}); err != nil {
				slog.Warn("send approval email failed", "error", err)
			}
		}
		if parent != nil && parent.Email != "" && !strings.EqualFold(parent.Email, c.Email) {
			body := s.commentHTML("有人回复了你的评论", c.Name, c.Content, url, "reply")
			if err := cfg.SendMail(ctx, notify.Message{To: parent.Email, Subject: "有人回复了你的评论 · " + post.Title, HTML: body}); err != nil {
				slog.Warn("send reply email failed", "error", err)
			}
		}
	}()
}

func (s *Server) postURL(slug string) string {
	sc, _ := s.siteSettings()
	base := strings.TrimRight(sc.FrontendURL, "/")
	if base == "" {
		base = strings.TrimRight(sc.BackendURL, "/")
	}
	if base == "" {
		return "/post/" + slug
	}
	return base + "/post/" + slug
}

func (s *Server) commentHTML(title, name, content, url, status string) string {
	sc, _ := s.siteSettings()
	siteName := strings.TrimSpace(sc.Title)
	if siteName == "" {
		siteName = "Mote"
	}
	accent := "#b0492d"
	tagline := strings.TrimSpace(sc.Description)
	if tagline == "" {
		tagline = "日常折腾记录"
	}
	pageURL := url
	logoURL := strings.TrimSpace(sc.Logo)
	if logoURL != "" && !strings.HasPrefix(logoURL, "http://") && !strings.HasPrefix(logoURL, "https://") {
		base := strings.TrimRight(sc.FrontendURL, "/")
		if base == "" {
			base = strings.TrimRight(sc.BackendURL, "/")
		}
		if base != "" {
			logoURL = base + "/" + strings.TrimLeft(logoURL, "/")
		}
	}
	avatar := fmt.Sprintf(`<span style="display:inline-flex;align-items:center;justify-content:center;width:44px;height:44px;border-radius:12px;background:%s;color:#fff8ef;font-size:22px;font-weight:700;text-decoration:none">%s</span>`,
		accent, html.EscapeString(initialRune(siteName)))
	if logoURL != "" {
		avatar = fmt.Sprintf(`<img src="%s" alt="%s" width="44" height="44" style="display:block;width:44px;height:44px;border-radius:12px;object-fit:cover;border:1px solid #eadfd0">`,
			html.EscapeString(logoURL), html.EscapeString(siteName))
	}
	statusLine := ""
	switch status {
	case "pending":
		statusLine = `<p style="margin:0 0 4px;color:#9a6a24;font-size:13px">状态：等待审核</p>`
	case "approved", "reply":
		statusLine = `<p style="margin:0 0 4px;color:#4d7c4a;font-size:13px">状态：已通过</p>`
	}
	copyright := strings.TrimSpace(sc.Copyright)
	if copyright == "" {
		copyright = "© " + time.Now().Format("2006") + " " + siteName
	}
	return fmt.Sprintf(`<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"></head>
<body style="margin:0;padding:32px 16px;background:#f4efe6;color:#2b2520;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI','PingFang SC','Hiragino Sans GB',sans-serif;line-height:1.7">
<table role="presentation" width="100%%" cellspacing="0" cellpadding="0" border="0"><tr><td align="center">
<table role="presentation" width="100%%" cellspacing="0" cellpadding="0" border="0" style="max-width:600px;background:#fffdf8;border:1px solid #e7ddcd;border-radius:18px;overflow:hidden;box-shadow:0 16px 40px rgba(72,52,32,.08)">
<tr><td style="padding:26px 30px 18px;border-bottom:1px solid #eee4d5">
<table role="presentation" cellspacing="0" cellpadding="0" border="0"><tr>
<td style="padding-right:12px">%s</td>
<td><a href="%s" style="color:#2b2520;text-decoration:none;font-size:17px;font-weight:700;letter-spacing:-.01em">%s</a>
<div style="color:#9b8d7d;font-size:12px;letter-spacing:.04em">%s</div></td>
</tr></table></td></tr>
<tr><td style="padding:28px 30px 10px">
<p style="margin:0 0 18px;color:%s;font-size:13px;font-weight:700;letter-spacing:.08em;text-transform:uppercase">%s</p>
<h1 style="margin:0 0 10px;font-size:23px;line-height:1.35;letter-spacing:-.02em">%s</h1>
%s
<p style="margin:0 0 4px;color:#8a7c6c;font-size:13px">来自 <strong style="color:#2b2520">%s</strong></p>
<blockquote style="margin:16px 0 0;padding:16px 18px;background:#f8f3e9;border-left:3px solid %s;border-radius:0 10px 10px 0;color:#4a4036;white-space:pre-wrap;font-size:14px">%s</blockquote>
</td></tr>
<tr><td style="padding:8px 30px 28px">
<a href="%s" style="display:inline-block;margin-top:14px;padding:11px 18px;border-radius:999px;background:%s;color:#fff8ef;text-decoration:none;font-size:13px;font-weight:600">查看文章与评论 →</a>
</td></tr>
<tr><td style="padding:18px 30px;background:#faf6ee;border-top:1px solid #eee4d5;color:#a29483;font-size:12px">
%s · <a href="%s" style="color:#8a7c6c;text-decoration:none">%s</a>
</td></tr>
</table>
<p style="margin:16px 0 0;color:#a29483;font-size:11px">此邮件由 %s 自动发送，请勿直接回复。</p>
</td></tr></table></body></html>`,
		avatar, html.EscapeString(pageURL), html.EscapeString(siteName), html.EscapeString(tagline),
		accent, html.EscapeString(statusLabel(status)),
		html.EscapeString(title), statusLine,
		html.EscapeString(name),
		accent, html.EscapeString(content),
		html.EscapeString(pageURL), accent,
		html.EscapeString(copyright), html.EscapeString(pageURL), html.EscapeString(siteName),
		html.EscapeString(siteName))
}

func statusLabel(status string) string {
	switch status {
	case "pending":
		return "评论通知"
	case "approved":
		return "评论已通过"
	case "reply":
		return "收到回复"
	default:
		return "评论通知"
	}
}

func initialRune(value string) string {
	for _, r := range value {
		return string(r)
	}
	return "M"
}

func truncateRunes(s string, limit int) string {
	runes := []rune(strings.TrimSpace(s))
	if len(runes) <= limit {
		return string(runes)
	}
	return string(runes[:limit]) + "…"
}

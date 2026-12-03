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
	body := commentHTML(heading, c.Name, c.Content, url, c.Status)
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
			body := commentHTML("你的评论已通过审核", c.Name, c.Content, url, "approved")
			if err := cfg.SendMail(ctx, notify.Message{To: c.Email, Subject: "你的评论已通过审核 · " + post.Title, HTML: body}); err != nil {
				slog.Warn("send approval email failed", "error", err)
			}
		}
		if parent != nil && parent.Email != "" && !strings.EqualFold(parent.Email, c.Email) {
			body := commentHTML("有人回复了你的评论", c.Name, c.Content, url, "reply")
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

func commentHTML(title, name, content, url, status string) string {
	statusLine := ""
	switch status {
	case "pending":
		statusLine = `<p style="color:#b45309">状态：等待审核</p>`
	case "approved", "reply":
		statusLine = `<p style="color:#15803d">状态：已通过</p>`
	}
	return fmt.Sprintf(`<div style="font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif;line-height:1.7;color:#1f2937;max-width:620px">
<h2 style="font-size:20px;margin:0 0 12px">%s</h2>
<p style="margin:0 0 8px"><strong>%s</strong></p>
<blockquote style="margin:12px 0;padding:12px 16px;background:#f3f4f6;border-left:3px solid #6366f1;white-space:pre-wrap">%s</blockquote>
%s
<p style="margin:16px 0 0"><a href="%s" style="color:#4f46e5">查看文章与评论</a></p>
<p style="margin:20px 0 0;color:#9ca3af;font-size:12px">此邮件由 Mote 自动发送，请勿直接回复。</p>
</div>`, html.EscapeString(title), html.EscapeString(name), html.EscapeString(content), statusLine, html.EscapeString(url))
}

func truncateRunes(s string, limit int) string {
	runes := []rune(strings.TrimSpace(s))
	if len(runes) <= limit {
		return string(runes)
	}
	return string(runes[:limit]) + "…"
}

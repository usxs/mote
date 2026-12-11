package server

import (
	"context"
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
	english := s.notificationLanguage() == "en"
	values := s.templateSampleValues()
	if english {
		values["comment_name"] = "Test visitor"
		values["recipient_name"] = "Test visitor"
		values["comment_content"] = "This is a notification test. If you received it, your templates and delivery settings are working."
		values["post_title"] = "Notification test"
	} else {
		values["comment_name"] = "测试访客"
		values["recipient_name"] = "测试访客"
		values["comment_content"] = "这是一条通知测试。如果你收到它，说明通知模板与发送配置都已生效。"
		values["post_title"] = "通知测试"
	}
	rendered := s.renderNotification(s.notificationTemplate(sceneCommentNew), values)
	subject := "【测试】" + rendered.Subject
	if english {
		subject = "[Test] " + rendered.Subject
	}
	var sent []string
	if cfg.AdminEmail != "" && cfg.SMTPHost != "" {
		if err := cfg.SendMail(ctx, notify.Message{
			To:      cfg.AdminEmail,
			Subject: subject,
			HTML:    rendered.HTML,
		}); err != nil {
			s.badRequest(w, "邮件发送失败："+err.Error())
			return
		}
		sent = append(sent, "email")
	}
	if cfg.BarkEnabled {
		barkTitle := "【测试】" + rendered.BarkTitle
		if english {
			barkTitle = "[Test] " + rendered.BarkTitle
		}
		if err := cfg.SendBarkWith(ctx, barkTitle, rendered.BarkBody, rendered.BarkGroup, rendered.BarkIcon, rendered.BarkSound, ""); err != nil {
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

func (s *Server) postURL(slug string) string {
	sc, _ := s.siteSettings()
	base := strings.TrimRight(sc.SiteURL, "/")
	if base == "" {
		return "/post/" + slug
	}
	return base + "/post/" + slug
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

func (s *Server) sendTemplateMail(cfg notify.Config, to, scene string, values map[string]string) {
	if !cfg.Enabled || cfg.SMTPHost == "" || strings.TrimSpace(to) == "" {
		return
	}
	rendered := s.renderNotification(s.notificationTemplate(scene), values)
	if rendered.Subject == "" || strings.TrimSpace(rendered.HTML) == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	if err := cfg.SendMail(ctx, notify.Message{To: to, Subject: rendered.Subject, HTML: rendered.HTML}); err != nil {
		slog.Warn("send notification email failed", "scene", scene, "error", err)
	}
}

// commentNotifyTarget is the article or moment a comment belongs to.
type commentNotifyTarget struct {
	Kind  string
	Title string
	URL   string
}

func commentNotifyAction(target commentNotifyTarget, english bool) string {
	if target.Kind == "moment" {
		if english {
			return "View the moment and comments"
		}
		return "查看瞬间与评论"
	}
	if english {
		return "Read the post and comment"
	}
	return "查看文章与评论"
}

// notifyNewComment informs the site owner about every new submission.
func (s *Server) notifyNewComment(comment *store.Comment, target commentNotifyTarget) {
	if comment == nil || target.URL == "" {
		return
	}
	cfg := s.notifyConfig()
	if !cfg.Enabled {
		return
	}
	c := *comment
	url := target.URL
	english := s.notificationLanguage() == "en"
	status := "新评论待审核"
	recipient := "站长"
	actionLabel := commentNotifyAction(target, english)
	if english {
		status = "New comment pending"
		recipient = "Site owner"
	}
	if c.Status == "approved" {
		status = "新评论已发布"
		if english {
			status = "New comment published"
		}
	}
	values := map[string]string{
		"comment_name":    c.Name,
		"recipient_name":  recipient,
		"comment_content": c.Content,
		"post_title":      target.Title,
		"post_url":        url,
		"action_url":      url,
		"action_label":    actionLabel,
		"status_label":    status,
	}
	rendered := s.renderNotification(s.notificationTemplate(sceneCommentNew), values)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		if cfg.AdminEmail != "" && cfg.SMTPHost != "" {
			if err := cfg.SendMail(ctx, notify.Message{To: cfg.AdminEmail, Subject: rendered.Subject, HTML: rendered.HTML}); err != nil {
				slog.Warn("send new-comment email failed", "error", err)
			}
		}
		if cfg.BarkEnabled && strings.TrimSpace(rendered.BarkTitle) != "" {
			if err := cfg.SendBarkWith(ctx, rendered.BarkTitle, rendered.BarkBody, url, rendered.BarkGroup, rendered.BarkIcon, rendered.BarkSound); err != nil {
				slog.Warn("send new-comment bark failed", "error", err)
			}
		}
	}()
}

// notifyCommentApproved sends the author confirmation and, for a reply, tells
// the parent author. Both messages are deliberately best-effort.
func (s *Server) notifyCommentApproved(comment *store.Comment, target commentNotifyTarget) {
	if comment == nil || target.URL == "" {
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
	url := target.URL
	english := s.notificationLanguage() == "en"
	actionLabel := commentNotifyAction(target, english)
	statusLabel := "评论已通过"
	replyLabel := "收到回复"
	if english {
		statusLabel = "Comment approved"
		replyLabel = "New reply"
	}
	base := map[string]string{
		"comment_name":    c.Name,
		"recipient_name":  c.Name,
		"comment_content": c.Content,
		"post_title":      target.Title,
		"post_url":        url,
		"action_url":      url,
		"action_label":    actionLabel,
		"status_label":    statusLabel,
	}
	go func() {
		if c.Email != "" {
			s.sendTemplateMail(cfg, c.Email, sceneCommentApproved, base)
		}
		if parent != nil && parent.Email != "" && !strings.EqualFold(parent.Email, c.Email) {
			values := map[string]string{}
			for k, v := range base {
				values[k] = v
			}
			values["recipient_name"] = parent.Name
			values["status_label"] = replyLabel
			s.sendTemplateMail(cfg, parent.Email, sceneCommentReply, values)
		}
	}()
}

// notifyLinkReview sends an approval or rejection email after an admin changes
// a link's status. Failures are logged and never block the admin request.
func (s *Server) notifyLinkReview(link *store.Link, previousStatus, status, reason string) {
	if link == nil || strings.TrimSpace(link.Email) == "" {
		return
	}
	if status == previousStatus || (status != "approved" && status != "rejected") {
		return
	}
	cfg := s.notifyConfig()
	if !cfg.Enabled || cfg.SMTPHost == "" {
		return
	}
	english := s.notificationLanguage() == "en"
	scene := sceneLinkApproved
	statusLabel := "已通过审核"
	actionLabel := "查看友链页面"
	if english {
		statusLabel = "Approved"
		actionLabel = "View the links page"
	}
	if status == "rejected" {
		scene = sceneLinkRejected
		statusLabel = "未通过审核"
		actionLabel = "了解友链规则"
		if english {
			statusLabel = "Not approved"
			actionLabel = "Read the link guidelines"
		}
		reason = strings.TrimSpace(reason)
		if reason == "" {
			reason = "感谢你的申请。本次暂未通过审核，欢迎在网站内容完善后再次提交。"
			if english {
				reason = "Thank you for your application. It was not approved this time; feel free to apply again once the site is more complete."
			}
		}
	}
	sc, _ := s.siteSettings()
	actionURL := strings.TrimRight(sc.SiteURL, "/") + "/links"
	values := map[string]string{
		"link_name":        link.Name,
		"link_url":         link.URL,
		"link_description": link.Description,
		"reason":           reason,
		"recipient_name":   link.Name,
		"action_url":       actionURL,
		"action_label":     actionLabel,
		"status_label":     statusLabel,
	}
	go s.sendTemplateMail(cfg, link.Email, scene, values)
}

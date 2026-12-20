package server

import (
	"regexp"
	"strings"

	"github.com/usxs/mote/internal/store"
)

var webhookURLUserInfo = regexp.MustCompile(`(?i)(https?://)([^/@\s]+)@`)

// sanitizeWebhookText strips URL userinfo and truncates free-form text before
// it is written to delivery logs or sent to remote endpoints.
func sanitizeWebhookText(value string, limit int) string {
	value = webhookURLUserInfo.ReplaceAllString(strings.TrimSpace(value), "${1}***@")
	if limit > 0 {
		value = textTruncate(value, limit)
	}
	return value
}

func (s *Server) eventPostData(p *store.Post, event string) map[string]any {
	return map[string]any{
		"id":         p.ID,
		"slug":       p.Slug,
		"title":      p.Title,
		"status":     p.Status,
		"url":        s.postURL(p.Slug),
		"event":      event,
		"deleted":    p.DeletedAt != 0,
		"hidden":     p.Hidden,
		"pinned":     p.Pinned,
		"updated_at": p.UpdatedAt,
	}
}

func (s *Server) eventPageData(p *store.Page) map[string]any {
	return map[string]any{
		"id":         p.ID,
		"slug":       p.Slug,
		"title":      p.Title,
		"status":     p.Status,
		"url":        s.newsletterBaseURL() + "/page/" + p.Slug,
		"deleted":    p.DeletedAt != 0,
		"hidden":     p.Hidden,
		"pinned":     p.Pinned,
		"updated_at": p.UpdatedAt,
	}
}

func (s *Server) eventMomentData(m *store.Moment) map[string]any {
	return map[string]any{
		"id":         m.ID,
		"content":    textTruncate(m.Content, 200),
		"status":     m.Status,
		"url":        s.momentURL(m.ID),
		"deleted":    m.DeletedAt != 0,
		"hidden":     m.Hidden,
		"pinned":     m.Pinned,
		"updated_at": m.UpdatedAt,
	}
}

// notifyPostChange emits publish/update webhooks and queues IndexNow for
// newly visible or updated public posts. A transition into published from
// draft uses post.published; edits to already-published posts use
// post.updated. Unpublishing an already-public post emits post.updated.
func (s *Server) notifyPostChange(previous, current *store.Post) {
	if current == nil || current.DeletedAt != 0 {
		return
	}
	if current.Status != "published" {
		if previous != nil && previous.Status == "published" {
			s.dispatchWebhook("post.updated", s.eventPostData(current, "post.updated"))
		}
		return
	}
	event := "post.updated"
	if previous == nil || previous.Status != "published" {
		event = "post.published"
	}
	s.dispatchWebhook(event, s.eventPostData(current, event))
	s.queuePostIndexNow(current)
}

func (s *Server) notifyPostDeleted(post *store.Post) {
	if post == nil {
		return
	}
	post.DeletedAt = 1
	s.dispatchWebhook("post.deleted", s.eventPostData(post, "post.deleted"))
}

func (s *Server) notifyPageChange(previous, current *store.Page) {
	if current == nil || current.DeletedAt != 0 {
		return
	}
	if current.Status != "published" {
		if previous != nil && previous.Status == "published" {
			s.dispatchWebhook("page.updated", s.eventPageData(current))
		}
		return
	}
	event := "page.updated"
	if previous == nil || previous.Status != "published" {
		event = "page.published"
	}
	s.dispatchWebhook(event, s.eventPageData(current))
	s.queuePageIndexNow(current)
}

func (s *Server) notifyPageDeleted(page *store.Page) {
	if page == nil {
		return
	}
	page.DeletedAt = 1
	s.dispatchWebhook("page.deleted", s.eventPageData(page))
}

func (s *Server) notifyMomentChange(previous, current *store.Moment) {
	if current == nil || current.DeletedAt != 0 {
		return
	}
	if current.Status != "published" {
		return
	}
	event := "moment.updated"
	if previous == nil || previous.Status != "published" {
		event = "moment.published"
	}
	s.dispatchWebhook(event, s.eventMomentData(current))
}

func (s *Server) notifyMomentDeleted(moment *store.Moment) {
	if moment == nil {
		return
	}
	moment.DeletedAt = 1
	s.dispatchWebhook("moment.deleted", s.eventMomentData(moment))
}

func (s *Server) dispatchCommentEvent(event string, comment *store.Comment, target commentNotifyTarget) {
	if comment == nil {
		return
	}
	s.dispatchWebhook(event, map[string]any{
		"id":             comment.ID,
		"target_type":    target.Kind,
		"target_title":   target.Title,
		"target_url":     target.URL,
		"author":         comment.Name,
		"content":        sanitizeWebhookText(comment.Content, 500),
		"status":         comment.Status,
		"is_owner_reply": comment.IsOwner,
		"parent_id":      comment.ParentID,
		"created_at":     comment.CreatedAt,
	})
}

func (s *Server) dispatchLinkReviewEvent(link *store.Link, status string) {
	if link == nil {
		return
	}
	s.dispatchWebhook("link."+status, map[string]any{
		"id":          link.ID,
		"name":        link.Name,
		"url":         link.URL,
		"description": link.Description,
		"status":      status,
	})
}

func (s *Server) dispatchBackupFailed(info map[string]any) {
	if info == nil {
		info = map[string]any{}
	}
	for key, value := range info {
		if text, ok := value.(string); ok {
			info[key] = sanitizeWebhookText(text, 500)
		}
	}
	s.dispatchWebhook("backup.failed", info)
}

func (s *Server) dispatchBackupRecovered(info map[string]any) {
	s.dispatchWebhook("backup.recovered", info)
}

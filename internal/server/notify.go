package server

import (
	"net/http"
	"strings"

	"github.com/usxs/mote/internal/notify"
	"github.com/usxs/mote/internal/server/notifications"
	"github.com/usxs/mote/internal/store"
)

// Notification settings, delivery and handlers delegate to the isolated
// notifications service. The server keeps these thin facades so existing call
// sites and route wiring stay stable.

func (s *Server) notifyConfig() notify.Config {
	return s.notificationsService().Config()
}

func (s *Server) handleAdminGetNotify(w http.ResponseWriter, r *http.Request) {
	s.notificationsService().HandleAdminGetNotify(w, r)
}

func (s *Server) handleAdminSaveNotify(w http.ResponseWriter, r *http.Request) {
	s.notificationsService().HandleAdminSaveNotify(w, r)
}

func (s *Server) handleAdminTestNotify(w http.ResponseWriter, r *http.Request) {
	s.notificationsService().HandleAdminTestNotify(w, r)
}

func (s *Server) postURL(slug string) string {
	sc, _ := s.siteSettings()
	base := strings.TrimRight(sc.SiteURL, "/")
	if base == "" {
		return "/post/" + slug
	}
	return base + "/post/" + slug
}

func truncateRunes(s string, limit int) string {
	runes := []rune(strings.TrimSpace(s))
	if len(runes) <= limit {
		return string(runes)
	}
	return string(runes[:limit]) + "…"
}

// commentNotifyTarget is the article or moment a comment belongs to.
type commentNotifyTarget = notifications.CommentTarget

// notifyNewComment informs the site owner about every new submission.
func (s *Server) notifyNewComment(comment *store.Comment, target commentNotifyTarget) {
	s.notificationsService().NotifyNewComment(comment, target)
}

// notifyCommentApproved sends the author confirmation and, for a reply, tells
// the parent author. Both messages are deliberately best-effort.
func (s *Server) notifyCommentApproved(comment *store.Comment, target commentNotifyTarget) {
	s.notificationsService().NotifyCommentApproved(comment, target)
}

// notifyLinkReview sends an approval or rejection email after an admin changes
// a link's status. Failures are logged and never block the admin request.
func (s *Server) notifyLinkReview(link *store.Link, previousStatus, status, reason string) {
	s.notificationsService().NotifyLinkReview(link, previousStatus, status, reason)
}

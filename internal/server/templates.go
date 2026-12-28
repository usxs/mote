package server

import (
	"context"
	"net/http"

	"github.com/usxs/mote/internal/server/notifications"
	"github.com/usxs/mote/internal/store"
)

// Notification template rendering and admin template handlers delegate to the
// isolated notifications service. The server keeps these thin facades for
// existing call sites and tests.

// Notification scenes are stable identifiers stored in the database.
const (
	sceneLinkApproved    = notifications.SceneLinkApproved
	sceneLinkRejected    = notifications.SceneLinkRejected
	sceneCommentNew      = notifications.SceneCommentNew
	sceneCommentApproved = notifications.SceneCommentApproved
	sceneCommentReply    = notifications.SceneCommentReply
)

var notificationScenes = notifications.Scenes

func (s *Server) notificationLanguage() string {
	return s.notificationsService().Language()
}

func (s *Server) ensureNotificationTemplates(ctx context.Context) {
	s.notificationsService().EnsureTemplates(ctx)
}

func renderTemplate(src string, values map[string]string, escapeHTML bool) string {
	return notifications.RenderTemplate(src, values, escapeHTML)
}

func emailShellFor(lang, content string) string {
	return notifications.EmailShellFor(lang, content)
}

func defaultEmailHTML(lang, scene string) string {
	return notifications.DefaultEmailHTML(lang, scene)
}

func emailBrandMarkHTML(letter string) string {
	return notifications.EmailBrandMarkHTML(letter)
}

func emailBrandLogoHTML(logoURL, siteName string) string {
	return notifications.EmailBrandLogoHTML(logoURL, siteName)
}

func defaultNotificationTemplates(lang string) []store.NotificationTemplate {
	return notifications.DefaultNotificationTemplates(lang)
}

func (s *Server) baseTemplateValues() map[string]string {
	return s.notificationsService().BaseTemplateValues()
}

func templateSampleValues(lang string) map[string]string {
	return notifications.TemplateSampleValues(lang)
}

func (s *Server) templateSampleValues() map[string]string {
	return s.notificationsService().TemplateSampleValues()
}

func mergeNotificationValues(base, values map[string]string) map[string]string {
	return notifications.MergeNotificationValues(base, values)
}

func (s *Server) handleAdminNotificationTemplates(w http.ResponseWriter, r *http.Request) {
	s.notificationsService().HandleAdminNotificationTemplates(w, r)
}

func (s *Server) handleAdminNotificationTemplate(w http.ResponseWriter, r *http.Request) {
	s.notificationsService().HandleAdminNotificationTemplate(w, r)
}

func (s *Server) handleAdminPreviewNotificationTemplate(w http.ResponseWriter, r *http.Request) {
	s.notificationsService().HandleAdminPreviewNotificationTemplate(w, r)
}

package server

import "net/http"

// Webhook HTTP handlers and delivery workers live in
// internal/server/webhooks. The server keeps only thin routing adapters and
// the event-dispatch facade used by other core features.

func (s *Server) handleAdminListWebhooks(w http.ResponseWriter, r *http.Request) {
	s.webhooksService().HandleList(w, r)
}

func (s *Server) handleAdminCreateWebhook(w http.ResponseWriter, r *http.Request) {
	s.webhooksService().HandleCreate(w, r)
}

func (s *Server) handleAdminUpdateWebhook(w http.ResponseWriter, r *http.Request) {
	s.webhooksService().HandleUpdate(w, r)
}

func (s *Server) handleAdminDeleteWebhook(w http.ResponseWriter, r *http.Request) {
	s.webhooksService().HandleDelete(w, r)
}

func (s *Server) handleAdminToggleWebhook(w http.ResponseWriter, r *http.Request) {
	s.webhooksService().HandleToggle(w, r)
}

func (s *Server) handleAdminTestWebhook(w http.ResponseWriter, r *http.Request) {
	s.webhooksService().HandleTest(w, r)
}

func (s *Server) handleAdminListWebhookDeliveries(w http.ResponseWriter, r *http.Request) {
	s.webhooksService().HandleDeliveries(w, r)
}

func (s *Server) handleAdminWebhookSettings(w http.ResponseWriter, r *http.Request) {
	s.webhooksService().HandleSettings(w, r)
}

func (s *Server) dispatchWebhook(event string, data map[string]any) {
	s.webhooksService().Dispatch(event, data)
}

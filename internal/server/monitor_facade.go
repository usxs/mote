package server

import (
	"context"
	"net/http"
)

// monitorUserAgent identifies monitor probes to external endpoints.
const monitorUserAgent = "Mote-Monitor/1.0 (+https://github.com/usxs/mote)"

// Monitor routing and worker entry points delegate to the isolated monitor
// service; the worker scheduler in workers.go keeps calling these names.
func (s *Server) runMonitorScheduler(ctx context.Context) {
	s.monitorService().Run(ctx)
}

func (s *Server) handleAdminMonitors(w http.ResponseWriter, r *http.Request) {
	s.monitorService().HandleAdminMonitors(w, r)
}

func (s *Server) handleAdminMonitor(w http.ResponseWriter, r *http.Request) {
	s.monitorService().HandleAdminMonitor(w, r)
}

func (s *Server) handleAdminMonitorCheck(w http.ResponseWriter, r *http.Request) {
	s.monitorService().HandleAdminMonitorCheck(w, r)
}

func (s *Server) handleAdminMonitorLogs(w http.ResponseWriter, r *http.Request) {
	s.monitorService().HandleAdminMonitorLogs(w, r)
}

func (s *Server) handlePublicMonitors(w http.ResponseWriter, r *http.Request) {
	s.monitorService().HandlePublicMonitors(w, r)
}

package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/usxs/mote/internal/store"
)

const (
	monitorTick      = 15 * time.Second
	monitorMaxBody   = 1 << 20
	monitorUserAgent = "Mote-Monitor/1.0 (+https://github.com/usxs/mote)"
)

// ---------------- Scheduler ----------------

// syncMonitorScheduler starts or stops the monitoring loop to match the module
// switch. It never leaves a previous goroutine running.
func (s *Server) syncMonitorScheduler() {
	s.monitorSyncMu.Lock()
	defer s.monitorSyncMu.Unlock()

	if cancel := s.monitorCancel; cancel != nil {
		cancel()
		s.monitorCancel = nil
		s.monitorWG.Wait()
	}
	if s.db() == nil || !s.moduleEnabled("monitor") {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.monitorCancel = cancel
	s.monitorWG.Add(1)
	go func() {
		defer s.monitorWG.Done()
		s.runMonitorScheduler(ctx)
	}()
}

func (s *Server) stopMonitorScheduler() {
	s.monitorSyncMu.Lock()
	cancel := s.monitorCancel
	s.monitorCancel = nil
	s.monitorSyncMu.Unlock()
	if cancel != nil {
		cancel()
		s.monitorWG.Wait()
	}
}

func (s *Server) runMonitorScheduler(ctx context.Context) {
	s.runDueMonitorChecks(ctx)
	ticker := time.NewTicker(monitorTick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.runDueMonitorChecks(ctx)
		}
	}
}

func (s *Server) runDueMonitorChecks(ctx context.Context) {
	st := s.db()
	if st == nil {
		return
	}
	monitors, err := st.EnabledMonitors(ctx)
	if err != nil {
		return
	}
	now := time.Now().Unix()
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for _, m := range monitors {
		interval := int64(m.IntervalSec)
		if interval < 30 {
			interval = 300
		}
		if m.LastCheckedAt > 0 && m.LastCheckedAt+interval > now {
			continue
		}
		m := m
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			if ctx.Err() != nil {
				return
			}
			_, _ = s.checkMonitor(ctx, m)
		}()
	}
	wg.Wait()
}

// ---------------- Check execution ----------------

func (s *Server) checkMonitor(ctx context.Context, m store.Monitor) (*store.Monitor, error) {
	timeout := time.Duration(m.TimeoutSec) * time.Second
	if timeout < time.Second {
		timeout = 10 * time.Second
	}
	if timeout > 60*time.Second {
		timeout = 60 * time.Second
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	statusCode := 0
	isUp := false
	var errMsg string
	started := time.Now()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, m.URL, nil)
	if err != nil {
		errMsg = truncateRunes(err.Error(), 500)
	} else {
		req.Header.Set("User-Agent", monitorUserAgent)
		req.Header.Set("Accept", "*/*")
		client := &http.Client{Timeout: timeout}
		resp, err := client.Do(req)
		if err != nil {
			errMsg = truncateRunes(err.Error(), 500)
		} else {
			statusCode = resp.StatusCode
			isUp = statusCode == http.StatusOK
			if !isUp {
				errMsg = fmt.Sprintf("HTTP %d", statusCode)
			}
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, monitorMaxBody))
			resp.Body.Close()
		}
	}
	latency := time.Since(started).Milliseconds()
	st := s.db()
	if st == nil {
		return nil, errors.New("store unavailable")
	}
	// Persist the result even when the caller's request or the previous
	// scheduler generation was canceled mid-flight.
	recordCtx, cancelRecord := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelRecord()
	updated, err := st.RecordMonitorResult(recordCtx, m.ID, statusCode, isUp, latency, errMsg)
	if err == nil && m.LastCheckedAt > 0 {
		event := ""
		switch {
		case m.IsUp && !isUp:
			event = "monitor.down"
		case !m.IsUp && isUp:
			event = "monitor.up"
		}
		if event != "" {
			s.dispatchWebhook(event, map[string]any{
				"id":          m.ID,
				"name":        m.Name,
				"url":         sanitizeWebhookText(m.URL, 500),
				"status_code": statusCode,
				"is_up":       isUp,
				"latency_ms":  latency,
				"error":       sanitizeWebhookText(errMsg, 500),
				"checked_at":  time.Now().Unix(),
			})
		}
	}
	return updated, err
}

// ---------------- Admin API ----------------

type monitorRequest struct {
	Name        string `json:"name"`
	URL         string `json:"url"`
	IntervalSec int    `json:"interval_sec"`
	TimeoutSec  int    `json:"timeout_sec"`
	Enabled     *bool  `json:"enabled"`
}

func (req monitorRequest) input(current *store.Monitor) (store.MonitorInput, error) {
	in := store.MonitorInput{
		Name:        strings.TrimSpace(req.Name),
		URL:         strings.TrimSpace(req.URL),
		IntervalSec: req.IntervalSec,
		TimeoutSec:  req.TimeoutSec,
	}
	if in.IntervalSec == 0 {
		in.IntervalSec = 300
	}
	if in.TimeoutSec == 0 {
		in.TimeoutSec = 10
	}
	if req.Enabled != nil {
		in.Enabled = *req.Enabled
	} else if current != nil {
		in.Enabled = current.Enabled
	} else {
		in.Enabled = true
	}
	if in.IntervalSec < 30 || in.IntervalSec > 86400 {
		return in, errors.New("检测间隔需在 30 到 86400 秒之间")
	}
	if in.TimeoutSec < 1 || in.TimeoutSec > 60 {
		return in, errors.New("超时时间需在 1 到 60 秒之间")
	}
	if in.Name == "" || len([]rune(in.Name)) > 80 {
		return in, errors.New("监测名称需为 1 到 80 个字符")
	}
	u, err := url.Parse(in.URL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return in, errors.New("监测地址必须是完整的 http(s) 地址")
	}
	if len(in.URL) > 500 {
		return in, errors.New("监测地址过长")
	}
	return in, nil
}

func (s *Server) handleAdminMonitors(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	switch r.Method {
	case http.MethodGet:
		monitors, err := st.ListMonitors(r.Context())
		if err != nil {
			writeStoreError(w, err)
			return
		}
		uptime7d, _ := st.MonitorUptime(r.Context(), time.Now().AddDate(0, 0, -7).Unix())
		writeOK(w, map[string]any{"monitors": monitors, "uptime": uptime7d}, nil)
	case http.MethodPost:
		var req monitorRequest
		if !decodeJSON(w, r, &req, 32<<10) {
			return
		}
		in, err := req.input(nil)
		if err != nil {
			s.badRequest(w, err.Error())
			return
		}
		m, err := st.CreateMonitor(r.Context(), in)
		if err != nil {
			writeStoreError(w, err)
			return
		}
		writeCreated(w, m)
	default:
		w.Header().Set("Allow", "GET, POST")
		writeFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
	}
}

func (s *Server) handleAdminMonitor(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "ID 无效")
		return
	}
	switch r.Method {
	case http.MethodPut:
		current, err := st.GetMonitor(r.Context(), id)
		if err != nil {
			writeStoreError(w, err)
			return
		}
		var req monitorRequest
		if !decodeJSON(w, r, &req, 32<<10) {
			return
		}
		in, err := req.input(current)
		if err != nil {
			s.badRequest(w, err.Error())
			return
		}
		updated, err := st.UpdateMonitor(r.Context(), id, in)
		if err != nil {
			writeStoreError(w, err)
			return
		}
		writeOK(w, updated, nil)
	case http.MethodDelete:
		if err := st.DeleteMonitor(r.Context(), id); err != nil {
			writeStoreError(w, err)
			return
		}
		writeOK(w, map[string]bool{"deleted": true}, nil)
	default:
		w.Header().Set("Allow", "PUT, DELETE")
		writeFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
	}
}

func (s *Server) handleAdminMonitorCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "ID 无效")
		return
	}
	m, err := st.GetMonitor(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	updated, err := s.checkMonitor(r.Context(), *m)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, updated, nil)
}

func (s *Server) handleAdminMonitorLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		writeFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "ID 无效")
		return
	}
	logs, err := st.ListMonitorLogs(r.Context(), id, queryInt(r, "limit", 100, 1, 500))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, logs, nil)
}

// ---------------- Probe settings ----------------

func (s *Server) handleAdminProbeSettings(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	switch r.Method {
	case http.MethodGet:
		sc, err := s.siteSettings()
		if err != nil {
			writeStoreError(w, err)
			return
		}
		writeOK(w, sc.Probe, nil)
	case http.MethodPut:
		var req ProbeConfig
		if !decodeJSON(w, r, &req, 16<<10) {
			return
		}
		req = req.normalized()
		if err := req.Validate(); err != nil {
			s.badRequest(w, err.Error())
			return
		}
		if err := st.SetSettings(r.Context(), map[string]string{"site.probe": probeSettingsJSON(req)}); err != nil {
			writeStoreError(w, err)
			return
		}
		s.probeMu.Lock()
		s.probeCache = nil
		s.probeMu.Unlock()
		writeOK(w, req, nil)
	default:
		w.Header().Set("Allow", "GET, PUT")
		writeFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
	}
}

// ---------------- Public read-only API ----------------

// handlePublicMonitors exposes the same decorated monitor rows the admin UI
// uses, but only for enabled monitors and without any write capability.
func (s *Server) handlePublicMonitors(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		writeFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	st := s.requireStore(w)
	if st == nil {
		return
	}
	all, err := st.ListMonitors(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	monitors := make([]store.Monitor, 0, len(all))
	for _, m := range all {
		if m.Enabled {
			monitors = append(monitors, m)
		}
	}
	writeOK(w, map[string]any{
		"monitors":   monitors,
		"updated_at": time.Now().Unix(),
	}, nil)
}

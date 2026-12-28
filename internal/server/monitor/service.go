package monitor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/usxs/mote/internal/safehttp"
	"github.com/usxs/mote/internal/server/httpx"
	"github.com/usxs/mote/internal/store"
)

const (
	monitorTick      = 15 * time.Second
	monitorMaxBody   = 1 << 20
	monitorUserAgent = "Mote-Monitor/1.0 (+https://github.com/usxs/mote)"
)

// Deps are the narrow ports the monitor service needs from the server.
type Deps struct {
	DB              func() *store.Store
	DispatchWebhook func(event string, data map[string]any)
}

// Service owns monitor scheduling, active checks, and HTTP handlers.
type Service struct {
	deps Deps
}

// New creates a monitor service.
func New(deps Deps) *Service { return &Service{deps: deps} }

func (s *Service) db() *store.Store {
	if s.deps.DB == nil {
		return nil
	}
	return s.deps.DB()
}

func (s *Service) requireStore(w http.ResponseWriter) *store.Store {
	return httpx.RequireStore(w, s.db())
}

var monitorURLUserInfo = regexp.MustCompile(`(?i)(https?://)([^/@\s]+)@`)

// sanitizeText strips URL userinfo and truncates free-form text before it is
// persisted in logs or sent to webhook subscribers.
func sanitizeText(value string, limit int) string {
	value = monitorURLUserInfo.ReplaceAllString(strings.TrimSpace(value), "${1}***@")
	if limit > 0 {
		runes := []rune(value)
		if len(runes) > limit {
			value = string(runes[:limit])
		}
	}
	return value
}

// ---------------- Scheduler ----------------

func (s *Service) Run(ctx context.Context) {
	s.runDueChecks(ctx)
	ticker := time.NewTicker(monitorTick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.runDueChecks(ctx)
		}
	}
}

func (s *Service) runDueChecks(ctx context.Context) {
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
			_, _ = s.Check(ctx, m)
		}()
	}
	wg.Wait()
}

// ---------------- Check execution ----------------

func (s *Service) Check(ctx context.Context, m store.Monitor) (*store.Monitor, error) {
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
		errMsg = sanitizeText(err.Error(), 500)
	} else {
		req.Header.Set("User-Agent", monitorUserAgent)
		req.Header.Set("Accept", "*/*")
		client := safehttp.NewClient(safehttp.Options{
			AllowHTTP:     true,
			AllowPrivate:  true,
			AllowLoopback: true,
			Timeout:       timeout,
			MaxRedirects:  3,
			MaxBytes:      monitorMaxBody + 1,
		})
		resp, err := client.Do(req)
		if err != nil {
			errMsg = sanitizeText(err.Error(), 500)
		} else {
			statusCode = resp.StatusCode
			isUp = statusCode >= 200 && statusCode < 300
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
			s.deps.DispatchWebhook(event, map[string]any{
				"id":          m.ID,
				"name":        m.Name,
				"url":         sanitizeText(m.URL, 500),
				"status_code": statusCode,
				"is_up":       isUp,
				"latency_ms":  latency,
				"error":       sanitizeText(errMsg, 500),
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

func (s *Service) HandleAdminMonitors(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	switch r.Method {
	case http.MethodGet:
		monitors, err := st.ListMonitors(r.Context())
		if err != nil {
			httpx.WriteStoreError(w, err)
			return
		}
		uptime7d, _ := st.MonitorUptime(r.Context(), time.Now().AddDate(0, 0, -7).Unix())
		httpx.WriteOK(w, map[string]any{"monitors": monitors, "uptime": uptime7d}, nil)
	case http.MethodPost:
		var req monitorRequest
		if !httpx.DecodeJSON(w, r, &req, 32<<10) {
			return
		}
		in, err := req.input(nil)
		if err != nil {
			httpx.BadRequest(w, err.Error())
			return
		}
		m, err := st.CreateMonitor(r.Context(), in)
		if err != nil {
			httpx.WriteStoreError(w, err)
			return
		}
		httpx.WriteCreated(w, m)
	default:
		w.Header().Set("Allow", "GET, POST")
		httpx.WriteFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
	}
}

func (s *Service) HandleAdminMonitor(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "ID 无效")
		return
	}
	switch r.Method {
	case http.MethodPut:
		current, err := st.GetMonitor(r.Context(), id)
		if err != nil {
			httpx.WriteStoreError(w, err)
			return
		}
		var req monitorRequest
		if !httpx.DecodeJSON(w, r, &req, 32<<10) {
			return
		}
		in, err := req.input(current)
		if err != nil {
			httpx.BadRequest(w, err.Error())
			return
		}
		updated, err := st.UpdateMonitor(r.Context(), id, in)
		if err != nil {
			httpx.WriteStoreError(w, err)
			return
		}
		httpx.WriteOK(w, updated, nil)
	case http.MethodDelete:
		if err := st.DeleteMonitor(r.Context(), id); err != nil {
			httpx.WriteStoreError(w, err)
			return
		}
		httpx.WriteOK(w, map[string]bool{"deleted": true}, nil)
	default:
		w.Header().Set("Allow", "PUT, DELETE")
		httpx.WriteFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
	}
}

func (s *Service) HandleAdminMonitorCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		httpx.WriteFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "ID 无效")
		return
	}
	m, err := st.GetMonitor(r.Context(), id)
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	updated, err := s.Check(r.Context(), *m)
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	httpx.WriteOK(w, updated, nil)
}

func (s *Service) HandleAdminMonitorLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		httpx.WriteFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "ID 无效")
		return
	}
	logs, err := st.ListMonitorLogs(r.Context(), id, httpx.QueryInt(r, "limit", 100, 1, 500))
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	httpx.WriteOK(w, logs, nil)
}

// ---------------- Public read-only API ----------------

// publicMonitor is the redacted projectable view returned by the public API.
// Target URLs, intervals, timeouts and internal timestamps stay admin-only.
type publicMonitor struct {
	ID            int64   `json:"id"`
	Name          string  `json:"name"`
	IsUp          bool    `json:"is_up"`
	LastStatus    int     `json:"last_status"`
	LastLatencyMS int64   `json:"last_latency_ms"`
	LastCheckedAt int64   `json:"last_checked_at"`
	Uptime24h     float64 `json:"uptime_24h"`
	Uptime7d      float64 `json:"uptime_7d"`
	Recent        []int   `json:"recent,omitempty"`
}

// HandlePublicMonitors exposes decorated monitor status for enabled monitors
// without target URLs or write capability.
func (s *Service) HandlePublicMonitors(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		httpx.WriteFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	st := s.requireStore(w)
	if st == nil {
		return
	}
	all, err := st.ListMonitors(r.Context())
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	monitors := make([]publicMonitor, 0, len(all))
	for _, m := range all {
		if !m.Enabled {
			continue
		}
		monitors = append(monitors, publicMonitor{
			ID:            m.ID,
			Name:          m.Name,
			IsUp:          m.IsUp,
			LastStatus:    m.LastStatus,
			LastLatencyMS: m.LastLatencyMS,
			LastCheckedAt: m.LastCheckedAt,
			Uptime24h:     m.Uptime24h,
			Uptime7d:      m.Uptime7d,
			Recent:        m.Recent,
		})
	}
	httpx.WriteOK(w, map[string]any{
		"monitors":   monitors,
		"updated_at": time.Now().Unix(),
	}, nil)
}

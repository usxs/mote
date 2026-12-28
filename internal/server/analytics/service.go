// Package analytics implements the optional server-side Umami dashboard proxy
// and local insights endpoints. It is an isolated leaf package: it depends only
// on the standard library, internal/server/httpx and internal/store.
package analytics

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/usxs/mote/internal/safehttp"
	"github.com/usxs/mote/internal/server/httpx"
	"github.com/usxs/mote/internal/store"
)

const (
	umamiCacheTTL = 5 * time.Minute
	umamiTimeout  = 12 * time.Second
	umamiBodyMax  = 2 << 20
	uptimeTimeout = 8 * time.Second
)

// UmamiConfig mirrors the Umami settings owned by the server's site config.
type UmamiConfig struct {
	BaseURL   string `json:"base_url"`
	WebsiteID string `json:"website_id"`
	Token     string `json:"token"`
	Username  string `json:"username"`
	Password  string `json:"password"`
}

// StatsConfig carries the external analytics/status integration settings.
type StatsConfig struct {
	Umami         UmamiConfig `json:"umami"`
	UptimeKumaURL string      `json:"uptime_kuma_url"`
}

// Deps are the narrow ports the analytics service needs from the server.
type Deps struct {
	DB        func() *store.Store
	Settings  func() (StatsConfig, string, error)
	UserAgent string
}

// Service owns the Umami cache/token state and outbound HTTP clients.
type Service struct {
	deps         Deps
	mu           sync.Mutex
	cache        *umamiCacheEntry
	token        *umamiTokenEntry
	client       *http.Client
	uptimeClient *http.Client
}

// New creates an analytics service with its own HTTP clients and cache state.
func New(deps Deps) *Service {
	return &Service{
		deps: deps,
		client: safehttp.NewClient(safehttp.Options{
			AllowHTTP:     true,
			AllowPrivate:  true,
			AllowLoopback: true,
			Timeout:       umamiTimeout,
			MaxRedirects:  3,
		}),
		uptimeClient: safehttp.NewClient(safehttp.Options{
			AllowHTTP:     true,
			AllowPrivate:  true,
			AllowLoopback: true,
			Timeout:       uptimeTimeout,
			MaxRedirects:  3,
		}),
	}
}

type umamiCacheEntry struct {
	key   string
	at    time.Time
	value umamiDashboard
}

type umamiTokenEntry struct {
	key     string
	token   string
	mode    string
	expires time.Time
}

type umamiRange struct {
	Pageviews   int64   `json:"pageviews"`
	Visitors    int64   `json:"visitors"`
	Visits      int64   `json:"visits"`
	Bounces     int64   `json:"bounces"`
	BounceRate  float64 `json:"bounce_rate"`
	AvgDuration float64 `json:"avg_duration"`
}

type umamiPoint struct {
	X string `json:"x"`
	Y int64  `json:"y"`
}

type umamiMetric struct {
	X string `json:"x"`
	Y int64  `json:"y"`
}

type umamiDashboard struct {
	Configured bool          `json:"configured"`
	Error      string        `json:"error,omitempty"`
	Stale      bool          `json:"stale,omitempty"`
	Today      umamiRange    `json:"today"`
	Week       umamiRange    `json:"week"`
	Month      umamiRange    `json:"month"`
	Online     int64         `json:"online"`
	Trend      []umamiPoint  `json:"trend"`
	Pages      []umamiMetric `json:"pages"`
	Referrers  []umamiMetric `json:"referrers"`
	UpdatedAt  int64         `json:"updated_at"`
}

type umamiStatsResponse struct {
	Pageviews int64 `json:"pageviews"`
	Visitors  int64 `json:"visitors"`
	Visits    int64 `json:"visits"`
	Bounces   int64 `json:"bounces"`
	TotalTime int64 `json:"totaltime"`
}

type umamiPageviewsResponse struct {
	Pageviews []umamiPoint `json:"pageviews"`
}

func umamiBaseURL(raw string) string {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	raw = strings.TrimSuffix(raw, "/api")
	return raw
}

// HandleAdminAnalytics serves GET /api/admin/analytics.
func (s *Service) HandleAdminAnalytics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		httpx.WriteFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	stats, timezone, err := s.loadSettings()
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	out := s.umamiDashboard(r.Context(), stats.Umami, timezone)
	httpx.WriteOK(w, out, nil)
}

func (s *Service) loadSettings() (StatsConfig, string, error) {
	if s.deps.Settings == nil {
		return StatsConfig{}, "", nil
	}
	return s.deps.Settings()
}

func (s *Service) umamiDashboard(ctx context.Context, cfg UmamiConfig, timezone string) umamiDashboard {
	if strings.TrimSpace(cfg.BaseURL) == "" || strings.TrimSpace(cfg.WebsiteID) == "" {
		return umamiDashboard{Configured: false, Error: "尚未配置 Umami Base URL 与 Website ID"}
	}
	key := umamiBaseURL(cfg.BaseURL) + "|" + cfg.WebsiteID + "|" + cfg.Token + "|" + cfg.Username
	s.mu.Lock()
	if entry := s.cache; entry != nil && entry.key == key && time.Since(entry.at) < umamiCacheTTL {
		value := entry.value
		s.mu.Unlock()
		return value
	}
	s.mu.Unlock()

	value, err := s.queryUmami(ctx, cfg, timezone)
	if err != nil {
		s.mu.Lock()
		stale := s.cache
		s.mu.Unlock()
		if stale != nil && stale.key == key {
			out := stale.value
			out.Stale = true
			out.Error = "Umami 请求失败，显示缓存数据：" + err.Error()
			return out
		}
		return umamiDashboard{Configured: true, Error: err.Error()}
	}
	value.Configured = true
	value.UpdatedAt = time.Now().Unix()
	s.mu.Lock()
	s.cache = &umamiCacheEntry{key: key, at: time.Now(), value: value}
	s.mu.Unlock()
	return value
}

func (s *Service) queryUmami(ctx context.Context, cfg UmamiConfig, timezone string) (umamiDashboard, error) {
	base := umamiBaseURL(cfg.BaseURL)
	if base == "" {
		return umamiDashboard{}, errors.New("Umami 地址为空")
	}
	loc := time.Local
	if strings.TrimSpace(timezone) != "" {
		if loaded, err := time.LoadLocation(timezone); err == nil {
			loc = loaded
		}
	}
	now := time.Now().In(loc)
	startToday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	startWeek := now.AddDate(0, 0, -6)
	startWeek = time.Date(startWeek.Year(), startWeek.Month(), startWeek.Day(), 0, 0, 0, 0, loc)
	startMonth := now.AddDate(0, 0, -29)
	startMonth = time.Date(startMonth.Year(), startMonth.Month(), startMonth.Day(), 0, 0, 0, 0, loc)

	type result struct {
		value any
		err   error
	}
	jobs := []func() (any, error){
		func() (any, error) { return s.umamiStats(ctx, cfg, startToday, now) },
		func() (any, error) { return s.umamiStats(ctx, cfg, startWeek, now) },
		func() (any, error) { return s.umamiStats(ctx, cfg, startMonth, now) },
		func() (any, error) { return s.umamiTrend(ctx, cfg, startMonth, now, timezone) },
		func() (any, error) { return s.umamiMetrics(ctx, cfg, startMonth, now, "path") },
		func() (any, error) { return s.umamiMetrics(ctx, cfg, startMonth, now, "referrer") },
		func() (any, error) { return s.umamiActive(ctx, cfg) },
	}
	results := make([]result, len(jobs))
	done := make(chan struct{}, len(jobs))
	for i, job := range jobs {
		go func(i int, job func() (any, error)) {
			value, err := job()
			results[i] = result{value: value, err: err}
			done <- struct{}{}
		}(i, job)
	}
	for range jobs {
		<-done
	}
	for _, res := range results {
		if res.err != nil {
			return umamiDashboard{}, fmt.Errorf("Umami 接口请求失败: %w", res.err)
		}
	}
	today := toUmamiRange(results[0].value.(umamiStatsResponse))
	week := toUmamiRange(results[1].value.(umamiStatsResponse))
	month := toUmamiRange(results[2].value.(umamiStatsResponse))
	return umamiDashboard{
		Today:     today,
		Week:      week,
		Month:     month,
		Online:    results[6].value.(int64),
		Trend:     results[3].value.([]umamiPoint),
		Pages:     results[4].value.([]umamiMetric),
		Referrers: results[5].value.([]umamiMetric),
	}, nil
}

func toUmamiRange(raw umamiStatsResponse) umamiRange {
	out := umamiRange{
		Pageviews: raw.Pageviews,
		Visitors:  raw.Visitors,
		Visits:    raw.Visits,
		Bounces:   raw.Bounces,
	}
	if raw.Visits > 0 {
		out.BounceRate = round2(float64(raw.Bounces) * 100 / float64(raw.Visits))
		out.AvgDuration = round2(float64(raw.TotalTime) / float64(raw.Visits))
	}
	return out
}

func round2(v float64) float64 {
	return float64(int64(v*100+0.5)) / 100
}

func (s *Service) umamiStats(ctx context.Context, cfg UmamiConfig, start, end time.Time) (umamiStatsResponse, error) {
	var out umamiStatsResponse
	query := url.Values{}
	query.Set("startAt", strconv.FormatInt(start.UnixMilli(), 10))
	query.Set("endAt", strconv.FormatInt(end.UnixMilli(), 10))
	err := s.umamiGet(ctx, cfg, "/api/websites/"+url.PathEscape(cfg.WebsiteID)+"/stats", query, &out)
	return out, err
}

func (s *Service) umamiTrend(ctx context.Context, cfg UmamiConfig, start, end time.Time, timezone string) ([]umamiPoint, error) {
	var out umamiPageviewsResponse
	query := url.Values{}
	query.Set("startAt", strconv.FormatInt(start.UnixMilli(), 10))
	query.Set("endAt", strconv.FormatInt(end.UnixMilli(), 10))
	query.Set("unit", "day")
	if strings.TrimSpace(timezone) != "" {
		query.Set("timezone", timezone)
	}
	err := s.umamiGet(ctx, cfg, "/api/websites/"+url.PathEscape(cfg.WebsiteID)+"/pageviews", query, &out)
	return out.Pageviews, err
}

func (s *Service) umamiMetrics(ctx context.Context, cfg UmamiConfig, start, end time.Time, kind string) ([]umamiMetric, error) {
	var out []umamiMetric
	query := url.Values{}
	query.Set("startAt", strconv.FormatInt(start.UnixMilli(), 10))
	query.Set("endAt", strconv.FormatInt(end.UnixMilli(), 10))
	query.Set("type", kind)
	query.Set("limit", "8")
	err := s.umamiGet(ctx, cfg, "/api/websites/"+url.PathEscape(cfg.WebsiteID)+"/metrics", query, &out)
	return out, err
}

func (s *Service) umamiActive(ctx context.Context, cfg UmamiConfig) (int64, error) {
	var out struct {
		Visitors int64 `json:"visitors"`
		Value    int64 `json:"value"`
	}
	err := s.umamiGet(ctx, cfg, "/api/websites/"+url.PathEscape(cfg.WebsiteID)+"/active", nil, &out)
	if out.Visitors == 0 {
		return out.Value, err
	}
	return out.Visitors, err
}

func (s *Service) umamiGet(ctx context.Context, cfg UmamiConfig, endpoint string, query url.Values, out any) error {
	token, mode, err := s.umamiCredential(ctx, cfg, false)
	if err != nil {
		return err
	}
	err = s.umamiDo(ctx, cfg, endpoint, query, token, mode, out)
	if err == nil {
		return nil
	}
	if !errors.Is(err, errUmamiUnauthorized) {
		return err
	}
	// A raw API key may need x-umami-api-key, a login token may have expired.
	if cfg.Token != "" && mode == "bearer" {
		if retryErr := s.umamiDo(ctx, cfg, endpoint, query, cfg.Token, "apikey", out); retryErr == nil {
			s.cacheUmamiToken(cfg, cfg.Token, "apikey", 12*time.Hour)
			return nil
		}
	}
	token, mode, err = s.umamiCredential(ctx, cfg, true)
	if err != nil {
		return err
	}
	return s.umamiDo(ctx, cfg, endpoint, query, token, mode, out)
}

var errUmamiUnauthorized = errors.New("umami unauthorized")

func (s *Service) umamiCredential(ctx context.Context, cfg UmamiConfig, forceLogin bool) (string, string, error) {
	base := umamiBaseURL(cfg.BaseURL)
	key := "login:" + base + "|" + cfg.Username
	if cfg.Token != "" {
		key = "raw:" + base + "|" + cfg.WebsiteID
	}
	s.mu.Lock()
	entry := s.token
	if entry != nil && !forceLogin && entry.key == key && time.Now().Before(entry.expires) {
		token, mode := entry.token, entry.mode
		s.mu.Unlock()
		return token, mode, nil
	}
	s.mu.Unlock()
	if cfg.Token != "" {
		mode := "bearer"
		s.mu.Lock()
		if entry := s.token; entry != nil && entry.key == key && entry.mode != "" {
			mode = entry.mode
		}
		s.mu.Unlock()
		return cfg.Token, mode, nil
	}
	if strings.TrimSpace(cfg.Username) == "" || cfg.Password == "" {
		return "", "", errors.New("Umami 未配置认证凭证")
	}
	body, _ := json.Marshal(map[string]string{"username": cfg.Username, "password": cfg.Password})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/auth/login", bytes.NewReader(body))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", s.deps.UserAgent)
	resp, err := s.client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, umamiBodyMax))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("登录返回 HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil || payload.Token == "" {
		return "", "", errors.New("Umami 登录响应缺少 token")
	}
	s.cacheUmamiToken(cfg, payload.Token, "bearer", 25*time.Minute)
	return payload.Token, "bearer", nil
}

func (s *Service) cacheUmamiToken(cfg UmamiConfig, token, mode string, ttl time.Duration) {
	key := "login:" + umamiBaseURL(cfg.BaseURL) + "|" + cfg.Username
	if cfg.Token != "" {
		key = "raw:" + umamiBaseURL(cfg.BaseURL) + "|" + cfg.WebsiteID
	}
	s.mu.Lock()
	s.token = &umamiTokenEntry{key: key, token: token, mode: mode, expires: time.Now().Add(ttl)}
	s.mu.Unlock()
}

func (s *Service) umamiDo(ctx context.Context, cfg UmamiConfig, endpoint string, query url.Values, token, mode string, out any) error {
	target := umamiBaseURL(cfg.BaseURL) + endpoint
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", s.deps.UserAgent)
	if mode == "apikey" {
		req.Header.Set("x-umami-api-key", token)
	} else {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, umamiBodyMax))
		return errUmamiUnauthorized
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, umamiBodyMax))
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, umamiBodyMax)).Decode(out)
}

// ---------------- Local insights and optional Uptime Kuma ----------------

// HandleAdminInsights serves GET /api/admin/insights.
func (s *Service) HandleAdminInsights(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		httpx.WriteFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	st := s.requireStore(w)
	if st == nil {
		return
	}
	insights, err := st.Insights(r.Context())
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	monitors, _ := st.ListMonitors(r.Context())
	stats, _, _ := s.loadSettings()
	httpx.WriteOK(w, map[string]any{
		"insights":    insights,
		"monitors":    monitors,
		"uptime_kuma": s.fetchUptimeKuma(r.Context(), stats.UptimeKumaURL),
	}, nil)
}

func (s *Service) requireStore(w http.ResponseWriter) *store.Store {
	var st *store.Store
	if s.deps.DB != nil {
		st = s.deps.DB()
	}
	return httpx.RequireStore(w, st)
}

type uptimeKumaPayload struct {
	Configured bool            `json:"configured"`
	URL        string          `json:"url,omitempty"`
	Data       json.RawMessage `json:"data,omitempty"`
	Error      string          `json:"error,omitempty"`
}

func (s *Service) fetchUptimeKuma(ctx context.Context, rawURL string) uptimeKumaPayload {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return uptimeKumaPayload{Configured: false}
	}
	out := uptimeKumaPayload{Configured: true, URL: rawURL}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", s.deps.UserAgent)
	resp, err := s.uptimeClient.Do(req)
	if err != nil {
		out.Error = "无法访问 Uptime Kuma：" + err.Error()
		return out
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		out.Error = fmt.Sprintf("Uptime Kuma 返回 HTTP %d", resp.StatusCode)
		return out
	}
	if !json.Valid(raw) {
		out.Error = "Uptime Kuma 返回的不是 JSON"
		return out
	}
	out.Data = json.RawMessage(raw)
	return out
}

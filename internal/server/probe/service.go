package probe

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/usxs/mote/internal/safehttp"
	"github.com/usxs/mote/internal/server/httpx"
	"github.com/usxs/mote/internal/server/sitecfg"
	"github.com/usxs/mote/internal/store"
)

// ProbeConfig aliases the pure configuration type in sitecfg.
type ProbeConfig = sitecfg.ProbeConfig

type ProbePing struct {
	Label string  `json:"label"`
	MS    float64 `json:"ms"`
}

// ProbeServer is the provider-neutral model consumed by the frontend.
type ProbeServer struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Region      string      `json:"region"`
	Group       string      `json:"group"`
	Online      bool        `json:"online"`
	CPU         float64     `json:"cpu"`
	Load        float64     `json:"load"`
	MemUsed     float64     `json:"memUsed"`
	MemTotal    float64     `json:"memTotal"`
	DiskUsed    float64     `json:"diskUsed"`
	DiskTotal   float64     `json:"diskTotal"`
	NetIn       float64     `json:"netIn"`
	NetOut      float64     `json:"netOut"`
	Pings       []ProbePing `json:"pings"`
	LastUpdated int64       `json:"lastUpdated"`
	Uptime      float64     `json:"uptime"`
}

type ProbeStats struct {
	Total   int `json:"total"`
	Online  int `json:"online"`
	Offline int `json:"offline"`
}

type probeResult struct {
	Enabled   bool          `json:"enabled"`
	Provider  string        `json:"provider"`
	Label     string        `json:"label"`
	PanelURL  string        `json:"panel_url,omitempty"`
	Servers   []ProbeServer `json:"servers"`
	Stats     ProbeStats    `json:"stats"`
	UpdatedAt int64         `json:"updated_at"`
	Error     string        `json:"error,omitempty"`
}

const (
	probeTimeout    = 8 * time.Second
	probeMaxBytes   = 2 << 20
	probeCacheTTL   = 20 * time.Second
	probeOfflineAge = 5 * time.Minute
)

type probeCacheEntry struct {
	key       string
	fetchedAt time.Time
	result    probeResult
}

// handlePublicProbe proxies the configured monitoring feed so browsers never
// hit the (often CORS-less) probe origin directly.
// Deps are the narrow ports probe needs from the composition root.
type Deps struct {
	DB   func() *store.Store
	Load func() (sitecfg.ProbeConfig, error)
	Save func(context.Context, sitecfg.ProbeConfig) error
}

// Service serves the public probe feed and its admin configuration.
type Service struct {
	deps  Deps
	mu    sync.Mutex
	cache *probeCacheEntry
}

// New creates a probe service.
func New(deps Deps) *Service { return &Service{deps: deps} }

// HandlePublic proxies the configured monitoring feed so browsers never hit
// the (often CORS-less) probe origin directly.
func (s *Service) HandlePublic(w http.ResponseWriter, r *http.Request) {
	sc, err := s.deps.Load()
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	probe := sc
	result := probeResult{
		Enabled:  probe.Enabled,
		Provider: probe.Provider,
		Label:    probe.Label,
		PanelURL: probe.PanelURL,
		Servers:  []ProbeServer{},
	}
	if !probe.Enabled {
		httpx.WriteOK(w, result, nil)
		return
	}
	if probe.URL == "" {
		result.Error = "未配置探针地址"
		httpx.WriteOK(w, result, nil)
		return
	}

	key := probe.Provider + "\x00" + probe.URL + "\x00" + probe.PanelURL
	s.mu.Lock()
	if s.cache != nil && s.cache.key == key && time.Since(s.cache.fetchedAt) < probeCacheTTL {
		cached := s.cache.result
		s.mu.Unlock()
		httpx.WriteOK(w, cached, nil)
		return
	}
	s.mu.Unlock()

	result, err = fetchProbe(r.Context(), probe)
	if err != nil {
		httpx.WriteFail(w, http.StatusBadGateway, "probe_unavailable", "暂时无法读取探针数据："+err.Error())
		return
	}
	s.mu.Lock()
	s.cache = &probeCacheEntry{key: key, fetchedAt: time.Now(), result: result}
	s.mu.Unlock()
	httpx.WriteOK(w, result, nil)
}

func fetchProbe(ctx context.Context, probe ProbeConfig) (probeResult, error) {
	probe = probe.Normalized()
	endpoint := probe.URL
	if probe.Provider == "minimal" {
		endpoint += "/api/nodes"
	} else {
		endpoint += "/api/servers"
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return probeResult{}, fmt.Errorf("探针地址无效")
	}
	req.Header.Set("User-Agent", "Mote-Probe/1.0")
	req.Header.Set("Accept", "application/json")
	client := safehttp.NewClient(safehttp.Options{
		AllowHTTP:     true,
		AllowPrivate:  true,
		AllowLoopback: true,
		Timeout:       probeTimeout,
		MaxRedirects:  3,
		MaxBytes:      probeMaxBytes + 1,
	})
	response, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return probeResult{}, fmt.Errorf("探针接口超时")
		}
		return probeResult{}, fmt.Errorf("无法连接探针接口")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return probeResult{}, fmt.Errorf("探针接口返回 HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, probeMaxBytes+1))
	if err != nil {
		return probeResult{}, fmt.Errorf("读取探针数据失败")
	}
	if len(body) > probeMaxBytes {
		return probeResult{}, fmt.Errorf("探针响应过大")
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return probeResult{}, fmt.Errorf("探针接口返回的不是 JSON")
	}

	var servers []ProbeServer
	if probe.Provider == "minimal" {
		nodes, ok := payload["nodes"].([]any)
		if !ok {
			return probeResult{}, fmt.Errorf("极简探针返回的数据缺少 nodes 数组")
		}
		servers = make([]ProbeServer, 0, len(nodes))
		for _, raw := range nodes {
			if node, ok := raw.(map[string]any); ok {
				servers = append(servers, minimalNodeToServer(node))
			}
		}
	} else {
		list, ok := payload["servers"].([]any)
		if !ok {
			return probeResult{}, fmt.Errorf("CF 探针返回的数据缺少 servers 数组")
		}
		servers = make([]ProbeServer, 0, len(list))
		for _, raw := range list {
			if server, ok := raw.(map[string]any); ok {
				servers = append(servers, cfServerToServer(server))
			}
		}
	}

	online := 0
	for _, server := range servers {
		if server.Online {
			online++
		}
	}
	return probeResult{
		Enabled:   true,
		Provider:  probe.Provider,
		Label:     probe.Label,
		PanelURL:  probe.PanelURL,
		Servers:   servers,
		Stats:     ProbeStats{Total: len(servers), Online: online, Offline: len(servers) - online},
		UpdatedAt: time.Now().Unix(),
	}, nil
}

func cfServerToServer(raw map[string]any) ProbeServer {
	lastUpdated := int64(probeNumber(raw["last_updated"]))
	online := false
	if value, exists := raw["is_online"]; exists && value != nil && value != "" {
		online = probeTruthy(value)
	} else if lastUpdated > 0 {
		age := time.Since(time.UnixMilli(lastUpdated))
		online = age >= -time.Minute && age <= probeOfflineAge
	}
	pings := make([]ProbePing, 0, 4)
	for _, item := range []struct {
		label string
		key   string
	}{{"电信", "ping_ct"}, {"联通", "ping_cu"}, {"移动", "ping_cm"}, {"BGP", "ping_bd"}} {
		if ms, ok := probeNumeric(raw[item.key]); ok && ms >= 0 {
			pings = append(pings, ProbePing{Label: item.label, MS: math.Round(ms)})
		}
	}
	return ProbeServer{
		ID:          probeString(raw["id"]),
		Name:        firstNonEmpty(probeString(raw["name"]), "未命名服务器"),
		Region:      firstNonEmpty(probeString(raw["region"]), probeString(raw["server_group"])),
		Group:       probeString(raw["server_group"]),
		Online:      online,
		CPU:         probeNumber(raw["cpu"]),
		MemUsed:     probeNumber(raw["ram_used"]),
		MemTotal:    probeNumber(raw["ram_total"]),
		DiskUsed:    probeNumber(raw["disk_used"]),
		DiskTotal:   probeNumber(raw["disk_total"]),
		NetIn:       probeNumber(raw["net_in_speed"]),
		NetOut:      probeNumber(raw["net_out_speed"]),
		Pings:       pings,
		LastUpdated: lastUpdated,
		Uptime:      probeNumber(raw["uptime"]),
	}
}

func minimalNodeToServer(raw map[string]any) ProbeServer {
	node := raw
	if nested, ok := raw["metrics"].(map[string]any); ok {
		node = nested
	}
	lastSeen := int64(probeNumber(raw["last_seen"]))
	var load float64
	if loads, ok := node["load"].([]any); ok && len(loads) > 0 {
		load = probeNumber(loads[0])
	}
	return ProbeServer{
		ID:          probeString(raw["id"]),
		Name:        firstNonEmpty(probeString(raw["name"]), "未命名服务器"),
		Region:      probeString(raw["country"]),
		Group:       probeString(raw["group"]),
		Online:      probeTruthy(raw["online"]),
		CPU:         probeNumber(node["cpu"]),
		Load:        load,
		MemUsed:     probeToMB(node["mem_used"]),
		MemTotal:    probeToMB(node["mem_total"]),
		DiskUsed:    probeToMB(node["disk_used"]),
		DiskTotal:   probeToMB(node["disk_total"]),
		NetIn:       probeNumber(node["net_rx"]),
		NetOut:      probeNumber(node["net_tx"]),
		Pings:       []ProbePing{},
		LastUpdated: lastSeen * 1000,
		Uptime:      probeNumber(node["uptime"]),
	}
}

// probeToMB mirrors the legacy adapter: values below 1 MiB are already MB,
// larger values are bytes.
func probeToMB(value any) float64 {
	n := probeNumber(value)
	if n <= 0 {
		return 0
	}
	if n < 1024*1024 {
		return math.Round(n)
	}
	return math.Round(n / (1024 * 1024))
}

func probeNumber(value any) float64 {
	n, _ := probeNumeric(value)
	return n
}

func probeNumeric(value any) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case json.Number:
		n, err := v.Float64()
		return n, err == nil
	case string:
		var n float64
		if _, err := fmt.Sscanf(strings.TrimSpace(v), "%f", &n); err == nil {
			return n, true
		}
	}
	return 0, false
}

func probeTruthy(value any) bool {
	switch v := value.(type) {
	case bool:
		return v
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "", "0", "false", "no", "off", "null":
			return false
		}
		return true
	case float64:
		return v != 0
	case nil:
		return false
	}
	return false
}

func probeString(value any) string {
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		if v == math.Trunc(v) {
			return fmt.Sprintf("%.0f", v)
		}
		return fmt.Sprintf("%v", v)
	case bool:
		return ""
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

// HandleAdminSettings reads or updates the probe section of site settings.
func (s *Service) HandleAdminSettings(w http.ResponseWriter, r *http.Request) {
	var st *store.Store
	if s.deps.DB != nil {
		st = s.deps.DB()
	}
	if httpx.RequireStore(w, st) == nil {
		return
	}
	switch r.Method {
	case http.MethodGet:
		sc, err := s.deps.Load()
		if err != nil {
			httpx.WriteStoreError(w, err)
			return
		}
		httpx.WriteOK(w, sc, nil)
	case http.MethodPut:
		var req ProbeConfig
		if !httpx.DecodeJSON(w, r, &req, 16<<10) {
			return
		}
		req = req.Normalized()
		if err := req.Validate(); err != nil {
			httpx.BadRequest(w, err.Error())
			return
		}
		if err := s.deps.Save(r.Context(), req); err != nil {
			httpx.WriteStoreError(w, err)
			return
		}
		s.mu.Lock()
		s.cache = nil
		s.mu.Unlock()
		httpx.WriteOK(w, req, nil)
	default:
		w.Header().Set("Allow", "GET, PUT")
		httpx.WriteFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
	}
}

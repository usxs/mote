// Package indexnow owns IndexNow key management, queueing and submission to the
// IndexNow endpoint. It is an isolated leaf package that depends only on the
// standard library, httpx, safehttp and store; the server injects narrow port
// callbacks.
package indexnow

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/usxs/mote/internal/safehttp"
	"github.com/usxs/mote/internal/server/httpx"
	"github.com/usxs/mote/internal/store"
)

const (
	// Endpoint is the IndexNow submission API endpoint.
	Endpoint   = "https://api.indexnow.org/indexnow"
	BatchLimit = 100
	Ticker     = 5 * time.Second
)

// Deps are the narrow ports the IndexNow service needs from the server.
// DB is fetched dynamically so setup/restore swaps are picked up.
type Deps struct {
	DB         func() *store.Store
	Gate       func() bool
	SiteURL    func() string
	Wake       func()
	HTTPClient func() *http.Client
}

// Service owns IndexNow administrative handlers, queueing hooks and batch
// submission.
type Service struct {
	deps Deps
}

// New creates an IndexNow service with the given ports.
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

func (s *Service) gate() bool {
	return s.deps.Gate != nil && s.deps.Gate()
}

func (s *Service) siteURL() string {
	if s.deps.SiteURL == nil {
		return ""
	}
	return s.deps.SiteURL()
}

func (s *Service) wake() {
	if s.deps.Wake != nil {
		s.deps.Wake()
	}
}

func (s *Service) client() *http.Client {
	if s.deps.HTTPClient != nil {
		if c := s.deps.HTTPClient(); c != nil {
			return c
		}
	}
	return safehttp.NewClient(safehttp.Options{
		AllowPrivate: false,
		AllowHTTP:    false,
		Timeout:      20 * time.Second,
		MaxRedirects: 2,
		MaxBytes:     1 << 20,
	})
}

// EnabledSetting reports whether IndexNow is enabled in site settings.
func EnabledSetting(st *store.Store) bool {
	return st != nil && strings.EqualFold(strings.TrimSpace(st.Setting("indexnow.enabled", "")), "true")
}

// ValidKey reports whether key is an acceptable IndexNow key.
func ValidKey(key string) bool {
	if len(key) < 8 || len(key) > 128 {
		return false
	}
	for _, r := range key {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

// GenerateKey creates a random URL-safe IndexNow key.
func GenerateKey() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// ValidateSiteURL requires a public http(s) origin. localhost,
// private/intranet addresses and single-label hosts are rejected with an
// explanatory error. Validation is purely syntactic: the site URL is only used
// as a public identifier in the IndexNow payload and never fetched, so it must
// not depend on outbound DNS being available at settings-save or worker time.
func ValidateSiteURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(strings.TrimRight(raw, "/"))
	if raw == "" {
		return nil, errors.New("请先在站点设置中填写公开可访问的站点地址（site URL）")
	}
	for _, r := range raw {
		if r <= 0x20 || r == 0x7f || r == '\\' {
			return nil, errors.New("站点地址必须是公网可访问的 http/https 地址，且不能是本机、内网或 localhost")
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.Host == "" || u.Hostname() == "" {
		return nil, errors.New("站点地址必须是公网可访问的 http/https 地址，且不能是本机、内网或 localhost")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, errors.New("站点地址必须使用 http 或 https")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, errors.New("站点地址不能包含认证信息、查询参数或片段")
	}
	if strings.Contains(u.Host, "%") || strings.HasSuffix(u.Host, ":") {
		return nil, errors.New("站点地址必须是公网可访问的 http/https 地址，且不能是本机、内网或 localhost")
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return nil, errors.New("站点地址必须是公网可访问的 http/https 地址，且不能是本机、内网或 localhost")
		}
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") ||
		host == "local" || strings.HasSuffix(host, ".local") ||
		host == "metadata" || host == "instance-data" || host == "metadata.goog" ||
		host == "metadata.google.internal" || host == "instance-data.ec2.internal" ||
		host == "ip6-localhost" || host == "ip6-loopback" {
		return nil, errors.New("localhost 不能用于 IndexNow，请填写公网可访问的站点地址")
	}
	if ip := net.ParseIP(host); ip != nil {
		if !safehttp.IsPublicIP(ip) {
			return nil, errors.New("站点地址必须是公网可访问的 http/https 地址，且不能是本机、内网或 localhost")
		}
	} else {
		if len(host) > 253 || !strings.Contains(host, ".") {
			return nil, errors.New("站点地址必须是公网可访问的 http/https 地址，且不能是本机、内网或 localhost")
		}
		for _, label := range strings.Split(host, ".") {
			if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
				return nil, errors.New("站点地址必须是公网可访问的 http/https 地址，且不能是本机、内网或 localhost")
			}
			for _, r := range label {
				if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
					continue
				}
				return nil, errors.New("站点地址必须是公网可访问的 http/https 地址，且不能是本机、内网或 localhost")
			}
		}
	}
	return u, nil
}

// KeyURL returns the public URL where the IndexNow key file is served.
func KeyURL(siteURL, key string) string {
	return siteURL + "/" + key + ".txt"
}

// HandleKeyFile serves /<key>.txt before any frontend fallback. It only
// responds while IndexNow is enabled and the key is valid.
func (s *Service) HandleKeyFile(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	st := s.db()
	if st == nil || !EnabledSetting(st) {
		return false
	}
	key := strings.TrimSpace(st.Setting("indexnow.key", ""))
	if !ValidKey(key) || r.URL.Path != "/"+key+".txt" || r.URL.RawQuery != "" {
		return false
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = io.WriteString(w, key)
	}
	return true
}

// Status builds the admin IndexNow settings payload.
func (s *Service) Status(ctx context.Context) (map[string]any, error) {
	st := s.db()
	if st == nil {
		return nil, errors.New("数据库尚未初始化")
	}
	key := strings.TrimSpace(st.Setting("indexnow.key", ""))
	siteURL := s.siteURL()
	payload := map[string]any{
		"enabled":  EnabledSetting(st),
		"key":      key,
		"site_url": siteURL,
		"key_file": "",
		"ready":    false,
	}
	if key != "" {
		payload["key_file"] = KeyURL(siteURL, key)
	}
	logs, _ := st.ListIndexNowLog(ctx, 50)
	if logs == nil {
		logs = []store.IndexNowLog{}
	}
	payload["log"] = logs
	enabled := EnabledSetting(st)
	if enabled {
		if _, err := ValidateSiteURL(siteURL); err != nil {
			payload["error"] = err.Error()
		} else if !ValidKey(key) {
			payload["error"] = "IndexNow Key 无效，请重新生成"
		} else {
			payload["ready"] = true
		}
	}
	return payload, nil
}

// HandleAdminGet returns the IndexNow status payload.
func (s *Service) HandleAdminGet(w http.ResponseWriter, r *http.Request) {
	if s.db() == nil {
		httpx.WriteFail(w, http.StatusServiceUnavailable, "not_initialized", "数据库尚未初始化")
		return
	}
	payload, err := s.Status(r.Context())
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	httpx.WriteOK(w, payload, nil)
}

// EnsureKey returns the configured IndexNow key, generating and persisting one
// when missing or invalid.
func (s *Service) EnsureKey(ctx context.Context) (string, error) {
	st := s.db()
	if st == nil {
		return "", errors.New("数据库尚未初始化")
	}
	key := strings.TrimSpace(st.Setting("indexnow.key", ""))
	if ValidKey(key) {
		return key, nil
	}
	key, err := GenerateKey()
	if err != nil {
		return "", err
	}
	if err := st.SetSettings(ctx, map[string]string{"indexnow.key": key}); err != nil {
		return "", err
	}
	return key, nil
}

// HandleAdminSave enables or disables IndexNow.
func (s *Service) HandleAdminSave(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if !httpx.DecodeJSON(w, r, &req, 4096) {
		return
	}
	if req.Enabled {
		siteURL := s.siteURL()
		if _, err := ValidateSiteURL(siteURL); err != nil {
			httpx.WriteFail(w, http.StatusBadRequest, "site_url_required", err.Error())
			return
		}
		if _, err := s.EnsureKey(r.Context()); err != nil {
			httpx.WriteStoreError(w, err)
			return
		}
	}
	if err := st.SetSettings(r.Context(), map[string]string{
		"indexnow.enabled": fmt.Sprintf("%t", req.Enabled),
	}); err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	if req.Enabled {
		s.wake()
	}
	payload, err := s.Status(r.Context())
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	httpx.WriteOK(w, payload, nil)
}

// HandleAdminRegenerateKey generates and saves a new IndexNow key.
func (s *Service) HandleAdminRegenerateKey(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	key, err := GenerateKey()
	if err != nil {
		httpx.WriteFail(w, http.StatusInternalServerError, "key_generation_failed", "生成 IndexNow Key 失败")
		return
	}
	if err := st.SetSettings(r.Context(), map[string]string{"indexnow.key": key}); err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	payload, err := s.Status(r.Context())
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	httpx.WriteOK(w, payload, nil)
}

// CollectPublicURLs lists the public site root plus published, visible posts
// and pages on the configured site origin.
func (s *Service) CollectPublicURLs(ctx context.Context, st *store.Store) ([]string, error) {
	siteURL := s.siteURL()
	if siteURL == "" {
		return nil, errors.New("站点地址为空")
	}
	if _, err := ValidateSiteURL(siteURL); err != nil {
		return nil, err
	}
	urls := []string{siteURL + "/"}
	seen := map[string]bool{urls[0]: true}
	add := func(raw string) {
		if raw != "" && !seen[raw] {
			seen[raw] = true
			urls = append(urls, raw)
		}
	}
	// Published posts, paginated because the store caps each page at 100.
	for page := 1; ; page++ {
		posts, meta, err := st.ListPosts(ctx, store.ListOptions{Page: page, Limit: 100}, true)
		if err != nil {
			return nil, err
		}
		for _, post := range posts {
			if post.Status == "published" && !post.Hidden && !post.Encrypted && post.DeletedAt == 0 {
				add(siteURL + "/post/" + url.PathEscape(post.Slug))
			}
		}
		if page >= meta.TotalPages || len(posts) == 0 {
			break
		}
	}
	pages, err := st.ListPages(ctx, true)
	if err != nil {
		return nil, err
	}
	for _, page := range pages {
		if page.Status == "published" && !page.Hidden && page.DeletedAt == 0 {
			add(siteURL + "/page/" + page.Slug)
		}
	}
	return urls, nil
}

// HandleAdminSubmit enqueues every public SEO URL for submission.
func (s *Service) HandleAdminSubmit(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	if !EnabledSetting(st) {
		httpx.WriteFail(w, http.StatusBadRequest, "indexnow_disabled", "请先开启 IndexNow")
		return
	}
	if _, err := ValidateSiteURL(s.siteURL()); err != nil {
		httpx.WriteFail(w, http.StatusBadRequest, "site_url_invalid", err.Error())
		return
	}
	key, err := s.EnsureKey(r.Context())
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	if !ValidKey(key) {
		httpx.WriteFail(w, http.StatusBadRequest, "invalid_key", "IndexNow Key 无效")
		return
	}
	urls, err := s.CollectPublicURLs(r.Context(), st)
	if err != nil {
		httpx.WriteFail(w, http.StatusBadRequest, "collect_urls_failed", "收集公开页面失败："+err.Error())
		return
	}
	queued, err := st.EnqueueIndexNow(r.Context(), urls, time.Now().Unix())
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	if queued > 0 {
		s.wake()
	}
	httpx.WriteOK(w, map[string]any{"queued": queued, "total": len(urls)}, nil)
}

// QueueURLs is the safe async hook used by content handlers. It only accepts
// absolute http(s) URLs on the configured public site origin.
func (s *Service) QueueURLs(ctx context.Context, rawURLs ...string) {
	st := s.db()
	if st == nil || !s.gate() || !EnabledSetting(st) {
		return
	}
	base := s.siteURL()
	if base == "" {
		return
	}
	parsedBase, err := ValidateSiteURL(base)
	if err != nil {
		return
	}
	var clean []string
	for _, raw := range rawURLs {
		u, err := url.Parse(strings.TrimSpace(raw))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || !strings.EqualFold(u.Host, parsedBase.Host) {
			continue
		}
		clean = append(clean, u.String())
	}
	if len(clean) == 0 {
		return
	}
	enqueueCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if n, err := st.EnqueueIndexNow(enqueueCtx, clean, time.Now().Unix()); err == nil && n > 0 {
		s.wake()
	}
}

// QueuePost queues a published, visible post for IndexNow.
func (s *Service) QueuePost(post *store.Post) {
	if post == nil || post.Status != "published" || post.Hidden || post.Encrypted || post.DeletedAt != 0 {
		return
	}
	base := s.siteURL()
	if base == "" {
		return
	}
	s.QueueURLs(context.Background(), base+"/post/"+url.PathEscape(post.Slug))
}

// QueuePage queues a published, visible page for IndexNow.
func (s *Service) QueuePage(page *store.Page) {
	if page == nil || page.Status != "published" || page.Hidden || page.DeletedAt != 0 {
		return
	}
	base := s.siteURL()
	if base == "" {
		return
	}
	s.QueueURLs(context.Background(), base+"/page/"+page.Slug)
}

// Backoff returns the retry delay after the given attempt count.
func Backoff(attempts int) time.Duration {
	switch {
	case attempts <= 1:
		return 30 * time.Second
	case attempts == 2:
		return 2 * time.Minute
	case attempts == 3:
		return 10 * time.Minute
	case attempts == 4:
		return time.Hour
	default:
		return 6 * time.Hour
	}
}

// Process submits due URLs to the IndexNow endpoint. It returns the number of
// queue entries processed and is safe to call from tests or the background
// worker.
func (s *Service) Process(ctx context.Context) int {
	st := s.db()
	if st == nil || !EnabledSetting(st) {
		return 0
	}
	key := strings.TrimSpace(st.Setting("indexnow.key", ""))
	siteURL := s.siteURL()
	if !ValidKey(key) || siteURL == "" {
		return 0
	}
	if _, err := ValidateSiteURL(siteURL); err != nil {
		return 0
	}
	baseURL, _ := url.Parse(siteURL)
	if baseURL == nil {
		return 0
	}
	now := time.Now().Unix()
	items, err := st.DueIndexNow(ctx, now, BatchLimit)
	if err != nil || len(items) == 0 {
		return 0
	}
	urls := make([]string, 0, len(items))
	for _, item := range items {
		urls = append(urls, item.URL)
	}
	payload := struct {
		Host        string   `json:"host"`
		Key         string   `json:"key"`
		KeyLocation string   `json:"keyLocation"`
		URLList     []string `json:"urlList"`
	}{
		Host:        baseURL.Hostname(),
		Key:         key,
		KeyLocation: KeyURL(siteURL, key),
		URLList:     urls,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return 0
	}
	runCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(runCtx, http.MethodPost, Endpoint, bytes.NewReader(body))
	if err != nil {
		return 0
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Mote-IndexNow/1.0")
	resp, err := s.client().Do(req)
	if err == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		_ = resp.Body.Close()
	}
	now = time.Now().Unix()
	if err != nil {
		msg := "IndexNow 请求失败"
		if errors.Is(err, context.DeadlineExceeded) {
			msg = "IndexNow 请求超时"
		}
		for _, item := range items {
			attempts := item.Attempts + 1
			next := now + int64(Backoff(attempts).Seconds())
			_ = st.MarkIndexNowFailure(ctx, item.URL, attempts, next, now, msg)
		}
		return len(items)
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		_ = st.MarkIndexNowSuccess(ctx, urls, now)
		return len(items)
	}
	msg := fmt.Sprintf("IndexNow 返回 HTTP %d", resp.StatusCode)
	for _, item := range items {
		attempts := item.Attempts + 1
		next := now + int64(Backoff(attempts).Seconds())
		_ = st.MarkIndexNowFailure(ctx, item.URL, attempts, next, now, msg)
	}
	return len(items)
}

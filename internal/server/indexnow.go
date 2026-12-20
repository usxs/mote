package server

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
	"github.com/usxs/mote/internal/store"
)

const (
	indexNowEndpoint   = "https://api.indexnow.org/indexnow"
	indexNowBatchLimit = 100
	indexNowTicker     = 5 * time.Second
)

func indexNowEnabledSetting(st *store.Store) bool {
	return st != nil && strings.EqualFold(strings.TrimSpace(st.Setting("indexnow.enabled", "")), "true")
}

func validIndexNowKey(key string) bool {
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

func generateIndexNowKey() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func (s *Server) indexNowSiteURL() string {
	if s.st == nil {
		return ""
	}
	raw := strings.TrimSpace(s.st.Setting("site.url", ""))
	if raw == "" {
		raw = strings.TrimSpace(s.st.Setting("site.frontend_url", ""))
	}
	return strings.TrimRight(raw, "/")
}

// validateIndexNowSiteURL requires a public http(s) origin. localhost,
// private/intranet addresses and single-label hosts are rejected with an
// explanatory error. Validation is purely syntactic: the site URL is only used
// as a public identifier in the IndexNow payload and never fetched, so it must
// not depend on outbound DNS being available at settings-save or worker time.
func validateIndexNowSiteURL(raw string) (*url.URL, error) {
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

func indexNowKeyURL(siteURL, key string) string {
	return siteURL + "/" + key + ".txt"
}

// handleIndexNowKeyFile serves /<key>.txt before any frontend fallback. It
// only responds while IndexNow is enabled and the key is valid.
func (s *Server) handleIndexNowKeyFile(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	st := s.st
	if st == nil || !indexNowEnabledSetting(st) {
		return false
	}
	key := strings.TrimSpace(st.Setting("indexnow.key", ""))
	if !validIndexNowKey(key) || r.URL.Path != "/"+key+".txt" || r.URL.RawQuery != "" {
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

func (s *Server) indexNowStatus(ctx context.Context) (map[string]any, error) {
	st := s.requireStoreValue()
	if st == nil {
		return nil, errors.New("数据库尚未初始化")
	}
	key := strings.TrimSpace(st.Setting("indexnow.key", ""))
	siteURL := s.indexNowSiteURL()
	payload := map[string]any{
		"enabled":  indexNowEnabledSetting(st),
		"key":      key,
		"site_url": siteURL,
		"key_file": "",
		"ready":    false,
	}
	if key != "" {
		payload["key_file"] = indexNowKeyURL(siteURL, key)
	}
	logs, _ := st.ListIndexNowLog(ctx, 50)
	if logs == nil {
		logs = []store.IndexNowLog{}
	}
	payload["log"] = logs
	enabled := indexNowEnabledSetting(st)
	if enabled {
		if _, err := validateIndexNowSiteURL(siteURL); err != nil {
			payload["error"] = err.Error()
		} else if !validIndexNowKey(key) {
			payload["error"] = "IndexNow Key 无效，请重新生成"
		} else {
			payload["ready"] = true
		}
	}
	return payload, nil
}

func (s *Server) requireStoreValue() *store.Store { return s.db() }

func (s *Server) handleAdminGetIndexNow(w http.ResponseWriter, r *http.Request) {
	if s.st == nil {
		writeFail(w, http.StatusServiceUnavailable, "not_initialized", "数据库尚未初始化")
		return
	}
	payload, err := s.indexNowStatus(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, payload, nil)
}

func (s *Server) ensureIndexNowKey(ctx context.Context) (string, error) {
	key := strings.TrimSpace(s.st.Setting("indexnow.key", ""))
	if validIndexNowKey(key) {
		return key, nil
	}
	key, err := generateIndexNowKey()
	if err != nil {
		return "", err
	}
	if err := s.st.SetSettings(ctx, map[string]string{"indexnow.key": key}); err != nil {
		return "", err
	}
	return key, nil
}

func (s *Server) handleAdminSaveIndexNow(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if !decodeJSON(w, r, &req, 4096) {
		return
	}
	if req.Enabled {
		siteURL := s.indexNowSiteURL()
		if _, err := validateIndexNowSiteURL(siteURL); err != nil {
			writeFail(w, http.StatusBadRequest, "site_url_required", err.Error())
			return
		}
		if _, err := s.ensureIndexNowKey(r.Context()); err != nil {
			writeStoreError(w, err)
			return
		}
	}
	if err := st.SetSettings(r.Context(), map[string]string{
		"indexnow.enabled": fmt.Sprintf("%t", req.Enabled),
	}); err != nil {
		writeStoreError(w, err)
		return
	}
	if req.Enabled {
		s.wakeIndexNow()
	}
	payload, err := s.indexNowStatus(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, payload, nil)
}

func (s *Server) handleAdminRegenerateIndexNowKey(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	key, err := generateIndexNowKey()
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "key_generation_failed", "生成 IndexNow Key 失败")
		return
	}
	if err := st.SetSettings(r.Context(), map[string]string{"indexnow.key": key}); err != nil {
		writeStoreError(w, err)
		return
	}
	payload, err := s.indexNowStatus(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, payload, nil)
}

func (s *Server) collectPublicSEOURLs(ctx context.Context, st *store.Store) ([]string, error) {
	siteURL := s.indexNowSiteURL()
	if siteURL == "" {
		return nil, errors.New("站点地址为空")
	}
	if _, err := validateIndexNowSiteURL(siteURL); err != nil {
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
			if post.Status == "published" && !post.Hidden && post.DeletedAt == 0 {
				add(siteURL + "/post/" + post.Slug)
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

func (s *Server) handleAdminSubmitIndexNow(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	if !indexNowEnabledSetting(st) {
		writeFail(w, http.StatusBadRequest, "indexnow_disabled", "请先开启 IndexNow")
		return
	}
	if _, err := validateIndexNowSiteURL(s.indexNowSiteURL()); err != nil {
		writeFail(w, http.StatusBadRequest, "site_url_invalid", err.Error())
		return
	}
	key, err := s.ensureIndexNowKey(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if !validIndexNowKey(key) {
		writeFail(w, http.StatusBadRequest, "invalid_key", "IndexNow Key 无效")
		return
	}
	urls, err := s.collectPublicSEOURLs(r.Context(), st)
	if err != nil {
		writeFail(w, http.StatusBadRequest, "collect_urls_failed", "收集公开页面失败："+err.Error())
		return
	}
	queued, err := st.EnqueueIndexNow(r.Context(), urls, time.Now().Unix())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if queued > 0 {
		s.wakeIndexNow()
	}
	writeOK(w, map[string]any{"queued": queued, "total": len(urls)}, nil)
}

// queueIndexNowURLs is the safe async hook used by content handlers. It only
// accepts absolute http(s) URLs on the configured public site origin.
func (s *Server) queueIndexNowURLs(ctx context.Context, rawURLs ...string) {
	if s.st == nil || !s.moduleEnabled("indexnow") || !indexNowEnabledSetting(s.st) {
		return
	}
	base := s.indexNowSiteURL()
	if base == "" {
		return
	}
	parsedBase, err := validateIndexNowSiteURL(base)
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
	if n, err := s.st.EnqueueIndexNow(enqueueCtx, clean, time.Now().Unix()); err == nil && n > 0 {
		s.wakeIndexNow()
	}
}

func (s *Server) queuePostIndexNow(post *store.Post) {
	if post == nil || post.Status != "published" || post.Hidden || post.DeletedAt != 0 {
		return
	}
	base := s.indexNowSiteURL()
	if base == "" {
		return
	}
	s.queueIndexNowURLs(context.Background(), base+"/post/"+post.Slug)
}

func (s *Server) queuePageIndexNow(page *store.Page) {
	if page == nil || page.Status != "published" || page.Hidden || page.DeletedAt != 0 {
		return
	}
	base := s.indexNowSiteURL()
	if base == "" {
		return
	}
	s.queueIndexNowURLs(context.Background(), base+"/page/"+page.Slug)
}

func (s *Server) wakeIndexNow() {
	if s.indexNowWake == nil {
		return
	}
	select {
	case s.indexNowWake <- struct{}{}:
	default:
	}
}

func (s *Server) indexNowClient() *http.Client {
	if s.indexNowHTTPClient != nil {
		return s.indexNowHTTPClient
	}
	return safehttp.NewClient(safehttp.Options{
		AllowPrivate: false,
		AllowHTTP:    false,
		Timeout:      20 * time.Second,
		MaxRedirects: 2,
		MaxBytes:     1 << 20,
	})
}

func indexNowBackoff(attempts int) time.Duration {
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

// processIndexNow submits due URLs to the IndexNow endpoint. It returns the
// number of queue entries processed and is safe to call from tests or the
// background worker.
func (s *Server) processIndexNow(ctx context.Context) int {
	st := s.st
	if st == nil || !indexNowEnabledSetting(st) {
		return 0
	}
	key := strings.TrimSpace(st.Setting("indexnow.key", ""))
	siteURL := s.indexNowSiteURL()
	if !validIndexNowKey(key) || siteURL == "" {
		return 0
	}
	if _, err := validateIndexNowSiteURL(siteURL); err != nil {
		return 0
	}
	baseURL, _ := url.Parse(siteURL)
	if baseURL == nil {
		return 0
	}
	now := time.Now().Unix()
	items, err := st.DueIndexNow(ctx, now, indexNowBatchLimit)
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
		KeyLocation: indexNowKeyURL(siteURL, key),
		URLList:     urls,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return 0
	}
	runCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(runCtx, http.MethodPost, indexNowEndpoint, bytes.NewReader(body))
	if err != nil {
		return 0
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Mote-IndexNow/1.0")
	resp, err := s.indexNowClient().Do(req)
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
			next := now + int64(indexNowBackoff(attempts).Seconds())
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
		next := now + int64(indexNowBackoff(attempts).Seconds())
		_ = st.MarkIndexNowFailure(ctx, item.URL, attempts, next, now, msg)
	}
	return len(items)
}

func (s *Server) startIndexNowWorker() {
	if s.st == nil || !s.moduleEnabled("indexnow") {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.indexNowCancel = cancel
	s.indexNowWake = make(chan struct{}, 1)
	s.batch2WG.Add(1)
	go func() {
		defer s.batch2WG.Done()
		_ = s.processIndexNow(ctx)
		ticker := time.NewTicker(indexNowTicker)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_ = s.processIndexNow(ctx)
			case <-s.indexNowWake:
				_ = s.processIndexNow(ctx)
			}
		}
	}()
}

func (s *Server) stopIndexNowWorker() {
	if s.indexNowCancel != nil {
		s.indexNowCancel()
	}
}

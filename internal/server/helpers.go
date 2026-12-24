package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/usxs/mote/internal/store"
	"github.com/usxs/mote/internal/version"
)

// ---------------- JSON plumbing ----------------

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type envelope struct {
	OK    bool      `json:"ok"`
	Data  any       `json:"data,omitempty"`
	Meta  any       `json:"meta,omitempty"`
	Error *apiError `json:"error,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(payload)
}

func writeOK(w http.ResponseWriter, data any, meta any) {
	writeJSON(w, http.StatusOK, envelope{OK: true, Data: data, Meta: meta})
}

func writeCreated(w http.ResponseWriter, data any) {
	writeJSON(w, http.StatusCreated, envelope{OK: true, Data: data})
}

func writeFail(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, envelope{OK: false, Error: &apiError{Code: code, Message: message}})
}

func writeStoreError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeFail(w, http.StatusNotFound, "not_found", "记录不存在")
		return
	}
	if errors.Is(err, store.ErrPasswordRequired) {
		writeFail(w, http.StatusBadRequest, "password_required", "请填写访问口令")
		return
	}
	if errors.Is(err, store.ErrWrongPassword) {
		writeFail(w, http.StatusForbidden, "wrong_password", "口令错误")
		return
	}
	writeFail(w, http.StatusInternalServerError, "internal_error", "服务器处理失败")
}

// decodeJSON reads a bounded, single JSON object into dst.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) bool {
	if maxBytes <= 0 {
		maxBytes = 1 << 20
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeFail(w, http.StatusRequestEntityTooLarge, "body_too_large", "请求体过大")
			return false
		}
		if errors.Is(err, io.EOF) {
			writeFail(w, http.StatusBadRequest, "invalid_json", "请求体为空")
			return false
		}
		writeFail(w, http.StatusBadRequest, "invalid_json", "JSON 格式无效: "+err.Error())
		return false
	}
	if dec.More() {
		writeFail(w, http.StatusBadRequest, "invalid_json", "请求体只能包含一个 JSON 对象")
		return false
	}
	return true
}

// decodeOptionalJSON behaves like decodeJSON but treats an empty body as an
// empty object, which suits optional request payloads.
func decodeOptionalJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) bool {
	if maxBytes <= 0 {
		maxBytes = 1 << 20
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return true
		}
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeFail(w, http.StatusRequestEntityTooLarge, "body_too_large", "请求体过大")
			return false
		}
		writeFail(w, http.StatusBadRequest, "invalid_json", "JSON 格式无效: "+err.Error())
		return false
	}
	if dec.More() {
		writeFail(w, http.StatusBadRequest, "invalid_json", "请求体只能包含一个 JSON 对象")
		return false
	}
	return true
}

func pathID(r *http.Request, name string) (int64, bool) {
	raw := r.PathValue(name)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func queryInt(r *http.Request, key string, def, min, max int) int {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	if n < min {
		n = min
	}
	if max > 0 && n > max {
		n = max
	}
	return n
}

func queryBool(r *http.Request, key string) bool {
	v := r.URL.Query().Get(key)
	return v == "1" || v == "true" || v == "yes"
}

// ---------------- URLs, IPs, cookies ----------------

// validHTTPURL allows absolute http(s) URLs or site-relative paths.
func validHTTPURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return true
	}
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
		return true
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func normalizeOrigin(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// forwardedTrusted reports whether forwarding headers (X-Forwarded-*) may be
// honored for this request: the direct peer must match MOTE_TRUSTED_PROXIES.
// Untrusted peers cannot influence scheme or host derivation.
func forwardedTrusted(r *http.Request) bool {
	trusted := trustedProxyPrefixes()
	if len(trusted) == 0 {
		return false
	}
	peer, ok := parseIP(r.RemoteAddr)
	if !ok {
		return false
	}
	return isTrustedProxy(peer, trusted)
}

func requestScheme(r *http.Request) string {
	if r.TLS != nil {
		return "https"
	}
	if forwardedTrusted(r) {
		if proto := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]); proto == "https" || proto == "http" {
			return proto
		}
	}
	if r.URL.Scheme == "https" {
		return "https"
	}
	return "http"
}

func requestBaseURL(r *http.Request) string {
	return requestScheme(r) + "://" + r.Host
}

// trustedProxyPrefixes parses MOTE_TRUSTED_PROXIES: a comma- or
// whitespace-separated list of IP addresses and CIDR prefixes. Forwarding
// headers are only honored when the direct peer matches this list.
func trustedProxyPrefixes() []netip.Prefix {
	raw := strings.TrimSpace(os.Getenv("MOTE_TRUSTED_PROXIES"))
	if raw == "" {
		return nil
	}
	var out []netip.Prefix
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == '\n'
	}) {
		if prefix, err := netip.ParsePrefix(part); err == nil {
			out = append(out, prefix)
			continue
		}
		if addr, ok := parseIP(part); ok {
			bits := 128
			if addr.Is4() {
				bits = 32
			}
			out = append(out, netip.PrefixFrom(addr, bits))
		}
	}
	return out
}

func parseIP(raw string) (netip.Addr, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return netip.Addr{}, false
	}
	if host, _, err := net.SplitHostPort(raw); err == nil {
		raw = host
	}
	addr, err := netip.ParseAddr(strings.Trim(raw, "[]"))
	if err != nil {
		return netip.Addr{}, false
	}
	if addr.Zone() != "" {
		addr = addr.WithZone("")
	}
	return addr.Unmap(), true
}

func isTrustedProxy(addr netip.Addr, trusted []netip.Prefix) bool {
	addr = addr.Unmap()
	for _, prefix := range trusted {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

func clientIP(r *http.Request) string {
	peer, ok := parseIP(r.RemoteAddr)
	if !ok {
		return strings.TrimSpace(r.RemoteAddr)
	}
	trusted := trustedProxyPrefixes()
	if len(trusted) == 0 || !isTrustedProxy(peer, trusted) {
		return peer.String()
	}
	// The direct peer is a trusted proxy. Walk X-Forwarded-For from right to
	// left, skipping trusted hops, so client-supplied entries on the left
	// cannot override the address appended by the proxy.
	if raw := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); raw != "" {
		hops := strings.Split(raw, ",")
		for i := len(hops) - 1; i >= 0; i-- {
			addr, ok := parseIP(hops[i])
			if !ok {
				continue
			}
			if isTrustedProxy(addr, trusted) {
				continue
			}
			return addr.String()
		}
	}
	if addr, ok := parseIP(r.Header.Get("X-Real-IP")); ok {
		return addr.String()
	}
	return peer.String()
}

// apiKeyDevice records what the client reports about itself. Mote mobile apps
// send a compact “model · system” value; older clients fall back to the User-Agent.
func apiKeyDevice(r *http.Request) string {
	raw := strings.TrimSpace(r.Header.Get("X-Mote-Device"))
	if raw == "" {
		raw = strings.TrimSpace(r.UserAgent())
	}
	if raw == "" {
		return ""
	}
	raw = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, raw)
	if runes := []rune(raw); len(runes) > 160 {
		raw = string(runes[:160])
	}
	return strings.TrimSpace(raw)
}

func isSecureRequest(r *http.Request) bool {
	if requestScheme(r) == "https" {
		return true
	}
	return false
}

func randomHex(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(buf)
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *Server) setSessionCookie(w http.ResponseWriter, r *http.Request, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   isSecureRequest(r),
		SameSite: http.SameSiteLaxMode,
		Expires:  expires,
		MaxAge:   int(time.Until(expires).Seconds()),
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   isSecureRequest(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
}

// ---------------- CORS ----------------

func (s *Server) corsOrigins() []string {
	out := []string{}
	seen := map[string]bool{}
	add := func(raw string) {
		origin := normalizeOrigin(raw)
		if origin == "" || seen[origin] {
			return
		}
		seen[origin] = true
		out = append(out, origin)
	}
	if sc, err := s.siteSettings(); err == nil {
		add(sc.SiteURL)
		for _, extra := range strings.Split(sc.CORSOrigins, ",") {
			add(extra)
		}
	}
	return out
}

func (s *Server) originAllowed(r *http.Request, origin string) bool {
	if origin == "" {
		return false
	}
	if sameOrigin(r, origin) {
		return true
	}
	for _, allowed := range s.corsOrigins() {
		if strings.EqualFold(allowed, origin) {
			return true
		}
	}
	return false
}

func sameOrigin(r *http.Request, origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	return strings.EqualFold(u.Host, r.Host) && (u.Scheme == "http" || u.Scheme == "https")
}

func (s *Server) applyCORS(w http.ResponseWriter, r *http.Request) bool {
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		return false
	}
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return false
	}
	allowed := s.originAllowed(r, origin)
	if allowed {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Add("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-API-Key, X-Setup-Token")
		w.Header().Set("Access-Control-Max-Age", "600")
	}
	if r.Method == http.MethodOptions {
		if allowed {
			w.WriteHeader(http.StatusNoContent)
		} else {
			w.WriteHeader(http.StatusForbidden)
		}
		return true
	}
	return false
}

// ---------------- Rate limiting ----------------

type rateEntry struct {
	tokens float64
	last   time.Time
}

type rateLimiter struct {
	mu      sync.Mutex
	entries map[string]*rateEntry
	perSec  float64
	burst   float64
}

func newRateLimiter(perMinute, burst float64) *rateLimiter {
	return &rateLimiter{
		entries: map[string]*rateEntry{},
		perSec:  perMinute / 60.0,
		burst:   burst,
	}
}

func (l *rateLimiter) allow(key string) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.entries) > 5000 {
		for k, e := range l.entries {
			if now.Sub(e.last) > 30*time.Minute {
				delete(l.entries, k)
			}
		}
	}
	e, ok := l.entries[key]
	if !ok {
		l.entries[key] = &rateEntry{tokens: l.burst - 1, last: now}
		return true
	}
	e.tokens += now.Sub(e.last).Seconds() * l.perSec
	if e.tokens > l.burst {
		e.tokens = l.burst
	}
	e.last = now
	if e.tokens < 1 {
		return false
	}
	e.tokens--
	return true
}

// ---------------- Auth context ----------------

type authKind string

const (
	authCookie authKind = "session"
	authAPIKey authKind = "api_key"
)

type authInfo struct {
	AdminID     int64
	Username    string
	Kind        authKind
	Scope       string
	SessionHash string
}

type authCtxKey struct{}

func withAuth(r *http.Request, info *authInfo) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), authCtxKey{}, info))
}

func authFrom(r *http.Request) *authInfo {
	info, _ := r.Context().Value(authCtxKey{}).(*authInfo)
	return info
}

// ---------------- Content types ----------------

func contentTypeFor(name string) string {
	if ct := mime.TypeByExtension(path.Ext(name)); ct != "" {
		return ct
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".woff2":
		return "font/woff2"
	case ".woff":
		return "font/woff"
	case ".ttf":
		return "font/ttf"
	case ".webmanifest":
		return "application/manifest+json"
	case ".md":
		return "text/markdown; charset=utf-8"
	}
	return "application/octet-stream"
}

func versionPayload() map[string]any {
	return map[string]any{
		"version":    version.Version,
		"commit":     version.Commit,
		"build_date": version.BuildDate,
		"display":    version.Display(),
		"repo":       "https://github.com/usxs/mote",
	}
}

func (s *Server) forbidden(w http.ResponseWriter, code string) {
	writeFail(w, http.StatusForbidden, code, "没有执行该操作的权限")
}

func (s *Server) badRequest(w http.ResponseWriter, message string) {
	writeFail(w, http.StatusBadRequest, "invalid_request", message)
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func int64String(v int64) string { return strconv.FormatInt(v, 10) }

func fmtErr(err error) string {
	if err == nil {
		return ""
	}
	return fmt.Sprintf("%v", err)
}

// blockedIP reports whether the request comes from an address on the site
// blacklist. Entries may be plain IPs or CIDR ranges, one per line.
func (s *Server) blockedIP(r *http.Request) bool {
	sc, err := s.siteSettings()
	if err != nil || strings.TrimSpace(sc.BlockedIPs) == "" {
		return false
	}
	raw := clientIP(r)
	addr, err := netip.ParseAddr(raw)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(sc.BlockedIPs, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if prefix, err := netip.ParsePrefix(line); err == nil {
			if prefix.Contains(addr) {
				return true
			}
			continue
		}
		if blocked, err := netip.ParseAddr(line); err == nil && blocked == addr {
			return true
		}
	}
	return false
}

// privateBlocks reports whether a public endpoint must be hidden while the
// site is in private mode. The site metadata endpoint stays available so the
// frontend can render a branded private notice.
func (s *Server) privateBlocks(path string) bool {
	if s.isAdminPath(path) || strings.HasPrefix(path, "/api/auth") || strings.HasPrefix(path, "/api/setup") {
		return false
	}
	sc, err := s.siteSettings()
	if err != nil || !sc.Private {
		return false
	}
	if path == "/api/v1/site" || path == "/api/v1/version" || path == "/healthz" || strings.HasPrefix(path, "/assets/") {
		return false
	}
	if strings.HasPrefix(path, "/api/v1/") || path == "/feed.xml" || path == "/rss.xml" || path == "/sitemap.xml" || strings.HasPrefix(path, "/media/") {
		return true
	}
	return false
}

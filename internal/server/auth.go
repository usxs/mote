package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/usxs/mote/internal/server/authn"
	"github.com/usxs/mote/internal/store"
)

const sessionTTL = 7 * 24 * time.Hour

// authenticate resolves either a browser session cookie or an API key.
func (s *Server) authenticate(r *http.Request) (*authInfo, error) {
	st := s.db()
	if st == nil {
		return nil, nil
	}
	// API keys take precedence and are the only credential allowed for machine
	// clients. They are never accepted from a cookie.
	token := ""
	if raw := strings.TrimSpace(r.Header.Get("X-API-Key")); raw != "" {
		token = raw
	} else if auth := strings.TrimSpace(r.Header.Get("Authorization")); auth != "" {
		if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
			token = strings.TrimSpace(auth[7:])
		}
	}
	if token != "" && strings.HasPrefix(token, "msk_") {
		key, err := st.APIKeyByHash(r.Context(), hashToken(token))
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
		if err == nil {
			st.TouchAPIKey(r.Context(), key.ID, clientIP(r), apiKeyDevice(r))
			return &authInfo{Kind: authAPIKey, Scope: key.Scope, Username: "API Key: " + key.Name}, nil
		}
		// An unknown/revoked key must not lock an otherwise valid browser
		// session out; fall through to cookie authentication.
	}

	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		return nil, nil
	}
	hash := hashToken(cookie.Value)
	sess, admin, err := st.SessionByTokenHash(r.Context(), hash)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	now := time.Now().Unix()
	if sess.ExpiresAt > 0 && sess.ExpiresAt < now {
		_ = st.DeleteSession(r.Context(), hash)
		return nil, nil
	}
	if now-sess.LastSeenAt > 120 {
		_ = st.TouchSession(r.Context(), hash)
	}
	return &authInfo{AdminID: admin.ID, Username: admin.Username, Kind: authCookie, Scope: "write", SessionHash: hash}, nil
}

// requireAuth wraps a handler with credential and (for writes) CSRF checks.
func (s *Server) requireAuth(next http.HandlerFunc, write bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		info, err := s.authenticate(r)
		if err != nil {
			writeFail(w, http.StatusInternalServerError, "auth_failed", "认证服务暂时不可用")
			return
		}
		if info == nil {
			writeFail(w, http.StatusUnauthorized, "unauthorized", "请先登录")
			return
		}
		if write {
			if info.Kind == authAPIKey && info.Scope != "write" {
				writeFail(w, http.StatusForbidden, "read_only_key", "该 API Key 只有只读权限")
				return
			}
			if info.Kind == authCookie && !s.csrfOK(r) {
				writeFail(w, http.StatusForbidden, "csrf", "跨站请求已被拒绝")
				return
			}
		}
		next(w, withAuth(r, info))
	}
}

func (s *Server) csrfOK(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
		return s.originAllowed(r, origin)
	}
	if referer := strings.TrimSpace(r.Header.Get("Referer")); referer != "" {
		u, err := httpURL(referer)
		if err != nil {
			return false
		}
		return s.originAllowed(r, u)
	}
	// Non-browser clients (curl, scripts) usually send neither header; the
	// session cookie itself cannot be forged cross-site without an Origin.
	return true
}

func httpURL(raw string) (string, error) {
	idx := strings.Index(raw, "://")
	if idx < 0 {
		return "", errors.New("not an absolute URL")
	}
	rest := raw[idx+3:]
	end := len(rest)
	for i, ch := range rest {
		if ch == '/' || ch == '?' || ch == '#' {
			end = i
			break
		}
	}
	if end == 0 {
		return "", errors.New("missing host")
	}
	return raw[:idx+3] + rest[:end], nil
}

// ---------------- Login / logout / me ----------------

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// dummyPasswordHash is compared when the username does not exist so failed
// logins always pay the same bcrypt cost and cannot be used to enumerate
// valid usernames via response timing.
var dummyPasswordHash = []byte("$2a$12$Kc796RZpiZioiFR0FthEYuXqC/ZIDTmLGgt.qUjRAW823G.qr8Vhe")

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.csrfOK(r) {
		writeFail(w, http.StatusForbidden, "csrf", "跨站请求已被拒绝")
		return
	}
	var req loginRequest
	if !decodeJSON(w, r, &req, 32<<10) {
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" || req.Password == "" {
		s.badRequest(w, "请输入用户名和密码")
		return
	}
	ip := clientIP(r)
	if !s.loginLimiter.allow("login:"+ip) || !s.loginLimiter.allow("login:"+ip+"|"+strings.ToLower(req.Username)) {
		writeFail(w, http.StatusTooManyRequests, "rate_limited", "尝试次数过多，请稍后再试")
		return
	}
	st := s.db()
	if st == nil {
		writeFail(w, http.StatusServiceUnavailable, "setup_required", "站点尚未初始化")
		return
	}
	admin, err := st.AdminByUsername(r.Context(), req.Username)
	hash := dummyPasswordHash
	if err == nil && admin != nil && admin.PasswordHash != "" {
		hash = []byte(admin.PasswordHash)
	}
	passwordOK := bcrypt.CompareHashAndPassword(hash, []byte(req.Password)) == nil
	if err != nil || admin == nil || !passwordOK {
		writeFail(w, http.StatusUnauthorized, "invalid_credentials", "用户名或密码错误")
		return
	}
	if admin.TOTPEnabled {
		challenge := s.challenges.put("mfa", admin.ID, nil, mfaChallengeTTL)
		passkeys, _ := st.CountWebAuthnCredentials(r.Context())
		writeOK(w, map[string]any{
			"mfa_required": true,
			"challenge":    challenge,
			"methods":      []string{"totp", "recovery_code"},
			"passkeys":     passkeys > 0,
		}, nil)
		return
	}
	expires, err := s.startSession(w, r, admin)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{
		"admin":      map[string]any{"id": admin.ID, "username": admin.Username},
		"modules":    s.modulesPayload(),
		"expires_at": expires,
		"demo":       s.demo,
	}, nil)
}

// startSession creates a browser session and sets the session cookie.
func (s *Server) startSession(w http.ResponseWriter, r *http.Request, admin *store.Admin) (int64, error) {
	st := s.db()
	if st == nil {
		return 0, errors.New("store unavailable")
	}
	now := time.Now()
	token := "mote_" + randomHex(32)
	expires := now.Add(sessionTTL)
	sess := &store.Session{
		TokenHash:  hashToken(token),
		AdminID:    admin.ID,
		Name:       sessionName(r.UserAgent()),
		IP:         clientIP(r),
		UserAgent:  strings.TrimSpace(textTruncate(r.UserAgent(), 180)),
		CreatedAt:  now.Unix(),
		LastSeenAt: now.Unix(),
		ExpiresAt:  expires.Unix(),
	}
	if err := st.PurgeExpiredSessions(r.Context()); err != nil {
		slog.Warn("purge expired sessions failed", "error", err)
	}
	if err := st.CreateSession(r.Context(), sess); err != nil {
		return 0, err
	}
	s.setSessionCookie(w, r, token, expires)
	return expires.Unix(), nil
}

type mfaLoginRequest struct {
	Challenge string `json:"challenge"`
	Code      string `json:"code"`
}

// handleMFALogin completes the second step of password login with a TOTP code
// or a one-time recovery code.
func (s *Server) handleMFALogin(w http.ResponseWriter, r *http.Request) {
	if !s.csrfOK(r) {
		writeFail(w, http.StatusForbidden, "csrf", "跨站请求已被拒绝")
		return
	}
	ip := clientIP(r)
	if !s.loginLimiter.allow("mfa:" + ip) {
		writeFail(w, http.StatusTooManyRequests, "rate_limited", "尝试次数过多，请稍后再试")
		return
	}
	var req mfaLoginRequest
	if !decodeJSON(w, r, &req, 8<<10) {
		return
	}
	challengeID := strings.TrimSpace(req.Challenge)
	entry, ok := s.challenges.get(challengeID, "mfa")
	if !ok {
		writeFail(w, http.StatusBadRequest, "challenge_expired", "登录验证已过期，请重新输入密码")
		return
	}
	st := s.db()
	if st == nil {
		writeFail(w, http.StatusServiceUnavailable, "setup_required", "站点尚未初始化")
		return
	}
	admin, err := st.AdminByID(r.Context(), entry.AdminID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	var usedRecovery bool
	var updated string
	verified, attempts, ok := s.challenges.Verify(challengeID, "mfa", mfaAttempts, func() bool {
		matched, recovery, next := s.challenges.verifySecondFactorReplaySafe(admin, req.Code)
		if matched {
			usedRecovery, updated = recovery, next
		}
		return matched
	})
	if verified == nil {
		writeFail(w, http.StatusBadRequest, "challenge_expired", "登录验证已过期，请重新输入密码")
		return
	}
	if !ok {
		remaining := mfaAttempts - attempts
		message := "验证码或恢复码不正确"
		if remaining > 0 {
			message += fmt.Sprintf("，还可尝试 %d 次", remaining)
		}
		writeFail(w, http.StatusUnauthorized, "invalid_code", message)
		return
	}
	if usedRecovery {
		consumed, matched, err := st.ConsumeAdminRecoveryHash(r.Context(), admin.ID, authn.HashRecoveryCode(req.Code))
		if err != nil {
			writeStoreError(w, err)
			return
		}
		if !matched {
			writeFail(w, http.StatusUnauthorized, "invalid_code", "验证码或恢复码不正确")
			return
		}
		updated = consumed
	}
	expires, err := s.startSession(w, r, admin)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	payload := map[string]any{
		"admin":      map[string]any{"id": admin.ID, "username": admin.Username},
		"modules":    s.modulesPayload(),
		"expires_at": expires,
		"method":     "totp",
		"demo":       s.demo,
	}
	if usedRecovery {
		payload["method"] = "recovery_code"
		payload["recovery_codes_remaining"] = len(parseRecoveryHashes(updated))
	}
	writeOK(w, payload, nil)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if !s.csrfOK(r) {
		writeFail(w, http.StatusForbidden, "csrf", "跨站请求已被拒绝")
		return
	}
	if st := s.db(); st != nil {
		if cookie, err := r.Cookie(sessionCookieName); err == nil && cookie.Value != "" {
			_ = st.DeleteSession(r.Context(), hashToken(cookie.Value))
		}
	}
	s.clearSessionCookie(w, r)
	writeOK(w, map[string]any{"logged_out": true}, nil)
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	info, err := s.authenticate(r)
	if err != nil || info == nil {
		writeOK(w, map[string]any{"authenticated": false, "demo": s.demo}, nil)
		return
	}
	payload := map[string]any{
		"authenticated": true,
		"kind":          string(info.Kind),
		"username":      info.Username,
		"scope":         info.Scope,
		"modules":       s.modulesPayload(),
		"demo":          s.demo,
	}
	if info.Kind == authCookie && info.AdminID > 0 {
		if st := s.db(); st != nil {
			if admin, err := st.AdminByID(r.Context(), info.AdminID); err == nil {
				payload["admin"] = map[string]any{"id": admin.ID, "username": admin.Username}
			}
		}
	}
	writeOK(w, payload, nil)
}

// ---------------- Password and sessions ----------------

type passwordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	info := authFrom(r)
	if info == nil || info.Kind != authCookie {
		writeFail(w, http.StatusForbidden, "session_required", "请在浏览器会话中修改密码")
		return
	}
	var req passwordRequest
	if !decodeJSON(w, r, &req, 32<<10) {
		return
	}
	if len([]rune(req.NewPassword)) < 8 || len(req.NewPassword) > 72 {
		s.badRequest(w, "新密码至少 8 个字符，且不能超过 72 字节（一个中文字符约占 3 字节）")
		return
	}
	st := s.db()
	if st == nil {
		writeFail(w, http.StatusServiceUnavailable, "setup_required", "站点尚未初始化")
		return
	}
	admin, err := st.AdminByID(r.Context(), info.AdminID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(req.CurrentPassword)) != nil {
		writeFail(w, http.StatusBadRequest, "wrong_password", "当前密码不正确")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), 12)
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "hash_failed", "生成密码哈希失败")
		return
	}
	if err := st.UpdateAdminPassword(r.Context(), admin.ID, string(hash)); err != nil {
		writeStoreError(w, err)
		return
	}
	_ = st.DeleteOtherSessions(r.Context(), admin.ID, info.SessionHash)
	writeOK(w, map[string]any{"changed": true}, nil)
}

type sessionView struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	IP         string `json:"ip"`
	UserAgent  string `json:"user_agent"`
	CreatedAt  int64  `json:"created_at"`
	LastSeenAt int64  `json:"last_seen_at"`
	ExpiresAt  int64  `json:"expires_at"`
	Current    bool   `json:"current"`
}

func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	info := authFrom(r)
	if info == nil || info.Kind != authCookie {
		writeFail(w, http.StatusForbidden, "session_required", "请使用浏览器会话查看登录设备")
		return
	}
	st := s.db()
	if st == nil {
		writeFail(w, http.StatusServiceUnavailable, "setup_required", "站点尚未初始化")
		return
	}
	sessions, err := st.ListSessions(r.Context(), info.AdminID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	out := make([]sessionView, 0, len(sessions))
	for _, sess := range sessions {
		id := sess.TokenHash
		if len(id) > 12 {
			id = id[:12]
		}
		out = append(out, sessionView{
			ID: id, Name: sess.Name, IP: sess.IP, UserAgent: sess.UserAgent,
			CreatedAt: sess.CreatedAt, LastSeenAt: sess.LastSeenAt, ExpiresAt: sess.ExpiresAt,
			Current: sess.TokenHash == info.SessionHash,
		})
	}
	writeOK(w, out, nil)
}

func (s *Server) handleDeleteSession(w http.ResponseWriter, r *http.Request) {
	info := authFrom(r)
	if info == nil || info.Kind != authCookie {
		writeFail(w, http.StatusForbidden, "session_required", "请使用浏览器会话管理登录设备")
		return
	}
	id := r.PathValue("id")
	if len(id) < 6 {
		s.badRequest(w, "会话标识无效")
		return
	}
	st := s.db()
	if st == nil {
		writeFail(w, http.StatusServiceUnavailable, "setup_required", "站点尚未初始化")
		return
	}
	sessions, err := st.ListSessions(r.Context(), info.AdminID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	for _, sess := range sessions {
		if strings.HasPrefix(sess.TokenHash, id) {
			if err := st.DeleteSession(r.Context(), sess.TokenHash); err != nil {
				writeStoreError(w, err)
				return
			}
			if sess.TokenHash == info.SessionHash {
				s.clearSessionCookie(w, r)
			}
			writeOK(w, map[string]any{"deleted": true}, nil)
			return
		}
	}
	writeFail(w, http.StatusNotFound, "not_found", "会话不存在")
}

// ---------------- API keys ----------------

type apiKeyRequest struct {
	Name  string `json:"name"`
	Scope string `json:"scope"`
}

func (s *Server) handleCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	info := authFrom(r)
	if info == nil || info.Kind != authCookie {
		writeFail(w, http.StatusForbidden, "session_required", "请在浏览器会话中创建 API Key")
		return
	}
	var req apiKeyRequest
	if !decodeJSON(w, r, &req, 16<<10) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len([]rune(req.Name)) > 60 {
		s.badRequest(w, "请填写 1-60 个字符的 Key 名称")
		return
	}
	req.Scope = strings.ToLower(strings.TrimSpace(req.Scope))
	if req.Scope == "" {
		req.Scope = "read"
	}
	if req.Scope != "read" && req.Scope != "write" {
		s.badRequest(w, "权限范围只能是 read 或 write")
		return
	}
	st := s.db()
	if st == nil {
		writeFail(w, http.StatusServiceUnavailable, "setup_required", "站点尚未初始化")
		return
	}
	token := "msk_" + randomHex(24)
	prefix := token
	if len(prefix) > 12 {
		prefix = prefix[:12]
	}
	key, err := st.CreateAPIKey(r.Context(), req.Name, prefix, hashToken(token), req.Scope, store.APIKeyKindAPI)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeCreated(w, map[string]any{
		"api_key": key,
		"key":     token,
		"notice":  "请立刻复制保存，此密钥只会显示一次。",
	})
}

func (s *Server) handleListAPIKeys(w http.ResponseWriter, r *http.Request) {
	st := s.db()
	if st == nil {
		writeFail(w, http.StatusServiceUnavailable, "setup_required", "站点尚未初始化")
		return
	}
	keys, err := st.ListAPIKeys(r.Context(), store.APIKeyKindAPI)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, keys, nil)
}

func (s *Server) handleDeleteAPIKey(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "API Key 标识无效")
		return
	}
	st := s.db()
	if st == nil {
		writeFail(w, http.StatusServiceUnavailable, "setup_required", "站点尚未初始化")
		return
	}
	if err := st.DeleteAPIKey(r.Context(), id, store.APIKeyKindAPI); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeFail(w, http.StatusNotFound, "not_found", "API Key 不存在")
			return
		}
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{"deleted": true}, nil)
}

// ---------------- Mobile app paired devices ----------------

func (s *Server) handleListMobileDevices(w http.ResponseWriter, r *http.Request) {
	st := s.db()
	if st == nil {
		writeFail(w, http.StatusServiceUnavailable, "setup_required", "站点尚未初始化")
		return
	}
	devices, err := st.ListAPIKeys(r.Context(), store.APIKeyKindApp)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if devices == nil {
		devices = []store.APIKey{}
	}
	writeOK(w, devices, nil)
}

func (s *Server) handleDeleteMobileDevice(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "设备标识无效")
		return
	}
	st := s.db()
	if st == nil {
		writeFail(w, http.StatusServiceUnavailable, "setup_required", "站点尚未初始化")
		return
	}
	if err := st.DeleteAPIKey(r.Context(), id, store.APIKeyKindApp); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeFail(w, http.StatusNotFound, "not_found", "绑定设备不存在")
			return
		}
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{"deleted": true}, nil)
}

// ---------------- Small helpers ----------------

func sessionName(userAgent string) string {
	ua := strings.ToLower(userAgent)
	switch {
	case strings.Contains(ua, "iphone"):
		return "iPhone 浏览器"
	case strings.Contains(ua, "ipad"):
		return "iPad 浏览器"
	case strings.Contains(ua, "android"):
		return "Android 浏览器"
	case strings.Contains(ua, "mac os"):
		return "Mac 浏览器"
	case strings.Contains(ua, "windows"):
		return "Windows 浏览器"
	case strings.Contains(ua, "linux"):
		return "Linux 浏览器"
	default:
		return "网页会话"
	}
}

func textTruncate(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n])
}

// contextWithAdmin is kept for middleware tests.
func contextWithAdmin(ctx context.Context, info *authInfo) context.Context {
	return context.WithValue(ctx, authCtxKey{}, info)
}

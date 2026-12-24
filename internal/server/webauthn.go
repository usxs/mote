package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/usxs/mote/internal/store"
)

const (
	passkeyChallengeTTL = 2 * time.Minute
	mfaChallengeTTL     = 5 * time.Minute
	mfaAttempts         = 5
)

// webauthnUser adapts a Mote administrator to the library's User interface.
type webauthnUser struct {
	admin *store.Admin
	creds []webauthn.Credential
}

func (u *webauthnUser) WebAuthnID() []byte {
	handle := sha256.Sum256([]byte("mote:admin:" + strconv.FormatInt(u.admin.ID, 10)))
	return handle[:16]
}

func (u *webauthnUser) WebAuthnName() string                       { return u.admin.Username }
func (u *webauthnUser) WebAuthnDisplayName() string                { return u.admin.Username }
func (u *webauthnUser) WebAuthnCredentials() []webauthn.Credential { return u.creds }

// loadWebAuthnUser loads an administrator and all of its passkeys.
func (s *Server) loadWebAuthnUser(ctx context.Context, adminID int64) (*webauthnUser, []store.WebAuthnCredential, error) {
	st := s.db()
	if st == nil {
		return nil, nil, errors.New("store unavailable")
	}
	admin, err := st.AdminByID(ctx, adminID)
	if err != nil {
		return nil, nil, err
	}
	records, err := st.ListWebAuthnCredentials(ctx, adminID)
	if err != nil {
		return nil, nil, err
	}
	user := &webauthnUser{admin: admin}
	for _, record := range records {
		var cred webauthn.Credential
		if err := json.Unmarshal([]byte(record.Data), &cred); err != nil {
			slog.Warn("skip invalid passkey record", "id", record.ID, "error", err)
			continue
		}
		user.creds = append(user.creds, cred)
	}
	return user, records, nil
}

// requestOrigin derives the browser origin, preferring the Origin header and
// falling back to reverse-proxy headers and configured site URLs.
func requestOrigin(r *http.Request) string {
	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
		if u, err := url.Parse(origin); err == nil && u.Host != "" && (u.Scheme == "http" || u.Scheme == "https") {
			return u.Scheme + "://" + u.Host
		}
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	host := r.Host
	if forwardedTrusted(r) {
		if proto := firstForwarded(r, "X-Forwarded-Proto"); proto != "" {
			scheme = strings.ToLower(proto)
		}
		if forwardedHost := firstForwarded(r, "X-Forwarded-Host"); forwardedHost != "" {
			host = forwardedHost
		}
	}
	if host == "" {
		return ""
	}
	return scheme + "://" + host
}

func firstForwarded(r *http.Request, header string) string {
	raw := strings.TrimSpace(r.Header.Get(header))
	if raw == "" {
		return ""
	}
	first := strings.TrimSpace(strings.Split(raw, ",")[0])
	if header == "X-Forwarded-Host" {
		if host := stripPort(first); host != "" {
			return host
		}
	}
	return first
}

func stripPort(host string) string {
	host = strings.TrimSpace(host)
	if strings.HasPrefix(host, "[") {
		if i := strings.Index(host, "]"); i > 0 {
			return host[1:i]
		}
	}
	if i := strings.LastIndex(host, ":"); i > 0 && strings.Count(host, ":") == 1 {
		return host[:i]
	}
	return host
}

// webauthnFor builds a relying-party instance for this request.
func (s *Server) webauthnFor(r *http.Request) (*webauthn.WebAuthn, error) {
	origin := requestOrigin(r)
	if origin == "" {
		return nil, errors.New("无法确定当前访问地址")
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return nil, errors.New("当前访问地址无效")
	}
	rpID := u.Hostname()
	origins := []string{origin}
	sc, _ := s.siteSettings()
	for _, raw := range []string{sc.SiteURL} {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		parsed, err := url.Parse(raw)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			continue
		}
		candidate := parsed.Scheme + "://" + parsed.Host
		host := parsed.Hostname()
		if host != rpID && !strings.HasSuffix(host, "."+rpID) {
			continue
		}
		origins = append(origins, candidate)
	}
	origins = uniqueStrings(origins)
	display := strings.TrimSpace(sc.Title)
	if display == "" {
		display = "Mote"
	}
	cfg := &webauthn.Config{
		RPID:                  rpID,
		RPDisplayName:         display,
		RPOrigins:             origins,
		AttestationPreference: protocol.PreferNoAttestation,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			UserVerification: protocol.VerificationPreferred,
			ResidentKey:      protocol.ResidentKeyRequirementRequired,
		},
		Timeouts: webauthn.TimeoutsConfig{
			Login:        webauthn.TimeoutConfig{Enforce: true, Timeout: 120 * time.Second, TimeoutUVD: 120 * time.Second},
			Registration: webauthn.TimeoutConfig{Enforce: true, Timeout: 120 * time.Second, TimeoutUVD: 120 * time.Second},
		},
	}
	wa, err := webauthn.New(cfg)
	if err != nil {
		return nil, fmt.Errorf("当前访问地址无法使用通行密钥：%w", err)
	}
	return wa, nil
}

func uniqueStrings(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, item := range in {
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	return out
}

func credentialIDString(raw []byte) string {
	return base64.RawURLEncoding.EncodeToString(raw)
}

func marshalCredential(cred *webauthn.Credential) (string, error) {
	b, err := json.Marshal(cred)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// syntheticCredentialRequest rebuilds a request body the WebAuthn library can
// parse from the raw credential JSON supplied by the browser.
func syntheticCredentialRequest(r *http.Request, raw json.RawMessage) (*http.Request, error) {
	if len(raw) == 0 {
		return nil, errors.New("缺少通行密钥响应")
	}
	req := r.Clone(r.Context())
	req.Body = io.NopCloser(bytes.NewReader(raw))
	req.ContentLength = int64(len(raw))
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

// ---------------- Passkey management (authenticated) ----------------

type passkeyRegisterBeginRequest struct {
	Name string `json:"name"`
}

func (s *Server) handlePasskeyRegisterBegin(w http.ResponseWriter, r *http.Request) {
	info := authFrom(r)
	if info == nil || info.Kind != authCookie {
		writeFail(w, http.StatusForbidden, "session_required", "请在浏览器会话中添加通行密钥")
		return
	}
	var req passkeyRegisterBeginRequest
	if !decodeOptionalJSON(w, r, &req, 8<<10) {
		return
	}
	name := strings.TrimSpace(req.Name)
	if len([]rune(name)) > 60 {
		s.badRequest(w, "通行密钥名称最多 60 个字符")
		return
	}
	if name == "" {
		name = "通行密钥 " + time.Now().Format("2006-01-02")
	}
	wa, err := s.webauthnFor(r)
	if err != nil {
		writeFail(w, http.StatusBadRequest, "webauthn_unavailable", err.Error())
		return
	}
	user, records, err := s.loadWebAuthnUser(r.Context(), info.AdminID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	options, session, err := wa.BeginRegistration(user,
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired))
	if err != nil {
		writeFail(w, http.StatusBadRequest, "webauthn_failed", "无法开始通行密钥注册："+err.Error())
		return
	}
	data, _ := json.Marshal(session)
	id := s.challenges.putWithName("passkey_register", info.AdminID, name, data, passkeyChallengeTTL)
	_ = records
	writeOK(w, map[string]any{
		"challenge_id": id,
		"options":      options,
		"name":         name,
	}, nil)
}

type passkeyFinishRequest struct {
	ChallengeID string          `json:"challenge_id"`
	Credential  json.RawMessage `json:"credential"`
}

func (s *Server) handlePasskeyRegisterFinish(w http.ResponseWriter, r *http.Request) {
	info := authFrom(r)
	if info == nil || info.Kind != authCookie {
		writeFail(w, http.StatusForbidden, "session_required", "请在浏览器会话中添加通行密钥")
		return
	}
	var req passkeyFinishRequest
	if !decodeJSON(w, r, &req, 1<<20) {
		return
	}
	entry, ok := s.challenges.get(req.ChallengeID, "passkey_register")
	if !ok || entry.AdminID != info.AdminID {
		writeFail(w, http.StatusBadRequest, "challenge_expired", "注册请求已过期，请重试")
		return
	}
	wa, err := s.webauthnFor(r)
	if err != nil {
		writeFail(w, http.StatusBadRequest, "webauthn_unavailable", err.Error())
		return
	}
	user, _, err := s.loadWebAuthnUser(r.Context(), info.AdminID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	var session webauthn.SessionData
	if err := json.Unmarshal(entry.Data, &session); err != nil {
		writeFail(w, http.StatusBadRequest, "challenge_invalid", "注册请求无效，请重试")
		return
	}
	parsed, err := syntheticCredentialRequest(r, req.Credential)
	if err != nil {
		s.badRequest(w, err.Error())
		return
	}
	cred, err := wa.FinishRegistration(user, session, parsed)
	if err != nil {
		_, _ = s.challenges.consume(req.ChallengeID, "passkey_register")
		writeFail(w, http.StatusBadRequest, "webauthn_failed", "通行密钥注册失败："+err.Error())
		return
	}
	name := entry.Name
	_, _ = s.challenges.consume(req.ChallengeID, "passkey_register")
	data, err := marshalCredential(cred)
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "webauthn_failed", "保存通行密钥失败")
		return
	}
	record := &store.WebAuthnCredential{
		AdminID:      info.AdminID,
		Name:         name,
		CredentialID: credentialIDString(cred.ID),
		Data:         data,
		SignCount:    int64(cred.Authenticator.SignCount),
	}
	st := s.db()
	id, err := st.CreateWebAuthnCredential(r.Context(), record)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	record.ID = id
	writeCreated(w, map[string]any{
		"passkey": map[string]any{
			"id": record.ID, "name": record.Name,
			"created_at": record.CreatedAt, "last_used_at": record.LastUsedAt,
		},
	})
}

func (s *Server) handlePasskeyList(w http.ResponseWriter, r *http.Request) {
	info := authFrom(r)
	if info == nil || info.Kind != authCookie {
		writeFail(w, http.StatusForbidden, "session_required", "请在浏览器会话中管理通行密钥")
		return
	}
	st := s.db()
	records, err := st.ListWebAuthnCredentials(r.Context(), info.AdminID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(records))
	for _, record := range records {
		out = append(out, map[string]any{
			"id": record.ID, "name": record.Name,
			"created_at": record.CreatedAt, "last_used_at": record.LastUsedAt,
		})
	}
	writeOK(w, out, nil)
}

type passkeyRenameRequest struct {
	Name string `json:"name"`
}

func (s *Server) handlePasskeyRename(w http.ResponseWriter, r *http.Request) {
	info := authFrom(r)
	if info == nil || info.Kind != authCookie {
		writeFail(w, http.StatusForbidden, "session_required", "请在浏览器会话中管理通行密钥")
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "通行密钥标识无效")
		return
	}
	var req passkeyRenameRequest
	if !decodeJSON(w, r, &req, 8<<10) {
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len([]rune(name)) > 60 {
		s.badRequest(w, "名称需为 1-60 个字符")
		return
	}
	st := s.db()
	if err := st.RenameWebAuthnCredential(r.Context(), info.AdminID, id, name); err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{"renamed": true}, nil)
}

func (s *Server) handlePasskeyDelete(w http.ResponseWriter, r *http.Request) {
	info := authFrom(r)
	if info == nil || info.Kind != authCookie {
		writeFail(w, http.StatusForbidden, "session_required", "请在浏览器会话中管理通行密钥")
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "通行密钥标识无效")
		return
	}
	st := s.db()
	if err := st.DeleteWebAuthnCredential(r.Context(), info.AdminID, id); err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{"deleted": true}, nil)
}

// ---------------- Passkey login (public) ----------------

func (s *Server) handlePasskeyAvailable(w http.ResponseWriter, r *http.Request) {
	st := s.db()
	count := 0
	if st != nil {
		n, err := st.CountWebAuthnCredentials(r.Context())
		if err == nil {
			count = n
		}
	}
	writeOK(w, map[string]any{"available": count > 0, "count": count}, nil)
}

type passkeyLoginBeginRequest struct {
	Username string `json:"username"`
}

func (s *Server) handlePasskeyLoginBegin(w http.ResponseWriter, r *http.Request) {
	if !s.csrfOK(r) {
		writeFail(w, http.StatusForbidden, "csrf", "跨站请求已被拒绝")
		return
	}
	var req passkeyLoginBeginRequest
	if !decodeOptionalJSON(w, r, &req, 8<<10) {
		return
	}
	ip := clientIP(r)
	if !s.loginLimiter.allow("passkey:" + ip) {
		writeFail(w, http.StatusTooManyRequests, "rate_limited", "尝试次数过多，请稍后再试")
		return
	}
	st := s.db()
	if st == nil {
		writeFail(w, http.StatusServiceUnavailable, "setup_required", "站点尚未初始化")
		return
	}
	wa, err := s.webauthnFor(r)
	if err != nil {
		writeFail(w, http.StatusBadRequest, "webauthn_unavailable", err.Error())
		return
	}
	username := strings.TrimSpace(req.Username)
	var (
		options *protocol.CredentialAssertion
		session *webauthn.SessionData
		adminID int64
	)
	if username != "" {
		admin, err := st.AdminByUsername(r.Context(), username)
		if err != nil {
			writeFail(w, http.StatusNotFound, "passkey_not_found", "该账号没有设置通行密钥")
			return
		}
		user, records, err := s.loadWebAuthnUser(r.Context(), admin.ID)
		if err != nil || len(records) == 0 {
			writeFail(w, http.StatusNotFound, "passkey_not_found", "该账号没有设置通行密钥")
			return
		}
		adminID = admin.ID
		options, session, err = wa.BeginLogin(user)
	} else {
		options, session, err = wa.BeginDiscoverableLogin()
	}
	if err != nil {
		writeFail(w, http.StatusBadRequest, "webauthn_failed", "无法开始通行密钥登录："+err.Error())
		return
	}
	data, _ := json.Marshal(session)
	id := s.challenges.put("passkey_login", adminID, data, passkeyChallengeTTL)
	writeOK(w, map[string]any{
		"challenge_id": id,
		"options":      options,
	}, nil)
}

func (s *Server) handlePasskeyLoginFinish(w http.ResponseWriter, r *http.Request) {
	if !s.csrfOK(r) {
		writeFail(w, http.StatusForbidden, "csrf", "跨站请求已被拒绝")
		return
	}
	ip := clientIP(r)
	if !s.loginLimiter.allow("passkey-finish:" + ip) {
		writeFail(w, http.StatusTooManyRequests, "rate_limited", "尝试次数过多，请稍后再试")
		return
	}
	var req passkeyFinishRequest
	if !decodeJSON(w, r, &req, 1<<20) {
		return
	}
	entry, ok := s.challenges.consume(req.ChallengeID, "passkey_login")
	if !ok {
		writeFail(w, http.StatusBadRequest, "challenge_expired", "登录请求已过期，请重试")
		return
	}
	st := s.db()
	if st == nil {
		writeFail(w, http.StatusServiceUnavailable, "setup_required", "站点尚未初始化")
		return
	}
	wa, err := s.webauthnFor(r)
	if err != nil {
		writeFail(w, http.StatusBadRequest, "webauthn_unavailable", err.Error())
		return
	}
	var session webauthn.SessionData
	if err := json.Unmarshal(entry.Data, &session); err != nil {
		writeFail(w, http.StatusBadRequest, "challenge_invalid", "登录请求无效，请重试")
		return
	}
	parsed, err := syntheticCredentialRequest(r, req.Credential)
	if err != nil {
		s.badRequest(w, err.Error())
		return
	}

	var (
		cred    *webauthn.Credential
		record  *store.WebAuthnCredential
		adminID int64
	)
	if entry.AdminID > 0 {
		user, _, err := s.loadWebAuthnUser(r.Context(), entry.AdminID)
		if err != nil {
			writeStoreError(w, err)
			return
		}
		cred, err = wa.FinishLogin(user, session, parsed)
		if err != nil {
			writeFail(w, http.StatusUnauthorized, "passkey_failed", "通行密钥验证失败")
			return
		}
		adminID = entry.AdminID
	} else {
		handler := func(rawID, userHandle []byte) (webauthn.User, error) {
			record, err = st.WebAuthnCredentialByCredentialID(r.Context(), credentialIDString(rawID))
			if err != nil {
				return nil, errors.New("credential not registered")
			}
			user, _, err := s.loadWebAuthnUser(r.Context(), record.AdminID)
			if err != nil {
				return nil, err
			}
			adminID = record.AdminID
			return user, nil
		}
		cred, err = wa.FinishDiscoverableLogin(handler, session, parsed)
		if err != nil {
			writeFail(w, http.StatusUnauthorized, "passkey_failed", "通行密钥验证失败")
			return
		}
	}
	if adminID == 0 {
		writeFail(w, http.StatusUnauthorized, "passkey_failed", "无法识别通行密钥")
		return
	}
	if record == nil {
		record, err = st.WebAuthnCredentialByCredentialID(r.Context(), credentialIDString(cred.ID))
		if err != nil {
			writeStoreError(w, err)
			return
		}
	}
	data, err := marshalCredential(cred)
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "passkey_failed", "更新通行密钥失败")
		return
	}
	if err := st.UpdateWebAuthnCredential(r.Context(), record.ID, data, int64(cred.Authenticator.SignCount)); err != nil {
		writeStoreError(w, err)
		return
	}
	admin, err := st.AdminByID(r.Context(), adminID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	expires, err := s.startSession(w, r, admin)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{
		"admin":      map[string]any{"id": admin.ID, "username": admin.Username},
		"expires_at": expires,
		"method":     "passkey",
		"demo":       s.demo,
	}, nil)
}

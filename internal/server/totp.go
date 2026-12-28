package server

import (
	"net/http"
	"strconv"
	"time"

	"github.com/usxs/mote/internal/store"
)

// ---------------- Handlers ----------------

func (s *Server) totpAdmin(w http.ResponseWriter, r *http.Request) *store.Admin {
	info := authFrom(r)
	if info == nil || info.Kind != authCookie {
		writeFail(w, http.StatusForbidden, "session_required", "请在浏览器会话中管理两步验证")
		return nil
	}
	st := s.db()
	if st == nil {
		writeFail(w, http.StatusServiceUnavailable, "setup_required", "站点尚未初始化")
		return nil
	}
	admin, err := st.AdminByID(r.Context(), info.AdminID)
	if err != nil {
		writeStoreError(w, err)
		return nil
	}
	return admin
}

func (s *Server) handleTOTPStatus(w http.ResponseWriter, r *http.Request) {
	admin := s.totpAdmin(w, r)
	if admin == nil {
		return
	}
	payload := map[string]any{
		"enabled":                  admin.TOTPEnabled,
		"pending":                  !admin.TOTPEnabled && admin.TOTPSecret != "",
		"recovery_codes_remaining": len(parseRecoveryHashes(admin.RecoveryCodes)),
	}
	if !admin.TOTPEnabled && admin.TOTPSecret != "" {
		sc, _ := s.siteSettings()
		payload["secret"] = admin.TOTPSecret
		payload["otpauth_url"] = otpauthURI(sc.Title, admin.Username, admin.TOTPSecret)
	}
	writeOK(w, payload, nil)
}

func (s *Server) handleTOTPSetup(w http.ResponseWriter, r *http.Request) {
	admin := s.totpAdmin(w, r)
	if admin == nil {
		return
	}
	if admin.TOTPEnabled {
		writeFail(w, http.StatusConflict, "totp_enabled", "两步验证已开启，请先关闭后再重新配置")
		return
	}
	secret, err := generateTOTPSecret()
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "totp_failed", "生成密钥失败")
		return
	}
	st := s.db()
	if err := st.UpdateAdminTOTP(r.Context(), admin.ID, secret, false, ""); err != nil {
		writeStoreError(w, err)
		return
	}
	sc, _ := s.siteSettings()
	uri := otpauthURI(sc.Title, admin.Username, secret)
	writeOK(w, map[string]any{
		"secret":      secret,
		"otpauth_url": uri,
		"qr_data_url": totpQRDataURL(uri),
		"issuer":      sc.Title,
		"account":     admin.Username,
	}, nil)
}

type totpCodeRequest struct {
	Code string `json:"code"`
}

func (s *Server) handleTOTPEnable(w http.ResponseWriter, r *http.Request) {
	admin := s.totpAdmin(w, r)
	if admin == nil {
		return
	}
	if admin.TOTPEnabled {
		writeFail(w, http.StatusConflict, "totp_enabled", "两步验证已开启")
		return
	}
	if admin.TOTPSecret == "" {
		writeFail(w, http.StatusBadRequest, "totp_not_setup", "请先生成两步验证密钥")
		return
	}
	var req totpCodeRequest
	if !decodeJSON(w, r, &req, 8<<10) {
		return
	}
	if !verifyTOTP(admin.TOTPSecret, req.Code, time.Now()) {
		writeFail(w, http.StatusBadRequest, "invalid_code", "验证码不正确，请检查手机上的动态码")
		return
	}
	codes, err := generateRecoveryCodes()
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "totp_failed", "生成恢复码失败")
		return
	}
	st := s.db()
	if err := st.UpdateAdminTOTP(r.Context(), admin.ID, admin.TOTPSecret, true, marshalRecoveryHashes(codes)); err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{
		"enabled":        true,
		"recovery_codes": codes,
		"notice":         "请立刻保存这些恢复码，它们只会显示一次。",
	}, nil)
}

// allowSensitiveTOTPAttempt throttles code checks for session-authenticated
// two-factor management so a stolen session cannot brute-force a 6-digit code.
func (s *Server) allowSensitiveTOTPAttempt(admin *store.Admin, r *http.Request) bool {
	if s.loginLimiter == nil || admin == nil {
		return true
	}
	adminKey := "totp-admin:" + strconv.FormatInt(admin.ID, 10)
	ipKey := "totp-ip:" + clientIP(r)
	return s.loginLimiter.allow(adminKey) && s.loginLimiter.allow(ipKey)
}

func (s *Server) handleTOTPDisable(w http.ResponseWriter, r *http.Request) {
	admin := s.totpAdmin(w, r)
	if admin == nil {
		return
	}
	if !admin.TOTPEnabled {
		writeFail(w, http.StatusBadRequest, "totp_disabled", "两步验证尚未开启")
		return
	}
	if !s.allowSensitiveTOTPAttempt(admin, r) {
		writeFail(w, http.StatusTooManyRequests, "rate_limited", "尝试次数过多，请稍后再试")
		return
	}
	var req totpCodeRequest
	if !decodeJSON(w, r, &req, 8<<10) {
		return
	}
	ok, usedRecovery, _ := verifyAdminSecondFactor(admin, req.Code)
	if !ok {
		writeFail(w, http.StatusBadRequest, "invalid_code", "验证码或恢复码不正确")
		return
	}
	st := s.db()
	if err := st.UpdateAdminTOTP(r.Context(), admin.ID, "", false, ""); err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{"enabled": false, "used_recovery_code": usedRecovery}, nil)
}

func (s *Server) handleTOTPRecoveryCodes(w http.ResponseWriter, r *http.Request) {
	admin := s.totpAdmin(w, r)
	if admin == nil {
		return
	}
	if !admin.TOTPEnabled {
		writeFail(w, http.StatusBadRequest, "totp_disabled", "两步验证尚未开启")
		return
	}
	if !s.allowSensitiveTOTPAttempt(admin, r) {
		writeFail(w, http.StatusTooManyRequests, "rate_limited", "尝试次数过多，请稍后再试")
		return
	}
	var req totpCodeRequest
	if !decodeJSON(w, r, &req, 8<<10) {
		return
	}
	if ok, _, _ := verifyAdminSecondFactor(admin, req.Code); !ok {
		writeFail(w, http.StatusBadRequest, "invalid_code", "验证码或恢复码不正确")
		return
	}
	codes, err := generateRecoveryCodes()
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "totp_failed", "生成恢复码失败")
		return
	}
	st := s.db()
	if err := st.UpdateAdminTOTP(r.Context(), admin.ID, admin.TOTPSecret, true, marshalRecoveryHashes(codes)); err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{
		"recovery_codes": codes,
		"notice":         "旧恢复码已全部失效，请保存新的恢复码。",
	}, nil)
}

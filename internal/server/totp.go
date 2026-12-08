package server

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"github.com/usxs/mote/internal/store"
)

const (
	totpPeriod      = 30 * time.Second
	totpDigits      = 6
	recoveryCodeLen = 10
	recoveryCount   = 10
)

var recoveryAlphabet = []byte("ABCDEFGHJKLMNPQRSTUVWXYZ23456789")

// generateTOTPSecret returns a 160-bit base32 secret without padding.
func generateTOTPSecret() (string, error) {
	buf := make([]byte, 20)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(buf), nil
}

// totpCode computes the RFC 6238 code for a counter value.
func totpCode(secret string, counter uint64) (string, error) {
	secret = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(secret), " ", ""))
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		return "", err
	}
	buf := make([]byte, 8)
	for i := 7; i >= 0; i-- {
		buf[i] = byte(counter & 0xff)
		counter >>= 8
	}
	mac := hmac.New(sha1.New, key)
	mac.Write(buf)
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := (uint32(sum[offset])&0x7f)<<24 |
		uint32(sum[offset+1])<<16 |
		uint32(sum[offset+2])<<8 |
		uint32(sum[offset+3])
	mod := uint32(1)
	for i := 0; i < totpDigits; i++ {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", totpDigits, value%mod), nil
}

// verifyTOTP accepts the current code and one period on either side to absorb
// small clock differences between the server and the authenticator.
func verifyTOTP(secret, code string, now time.Time) bool {
	code = normalizeNumericCode(code)
	if len(code) != totpDigits {
		return false
	}
	counter := uint64(now.Unix() / int64(totpPeriod/time.Second))
	for _, offset := range []int64{0, -1, 1} {
		c := counter
		if offset < 0 {
			if c == 0 {
				continue
			}
			c--
		} else {
			c += uint64(offset)
		}
		want, err := totpCode(secret, c)
		if err == nil && subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			return true
		}
	}
	return false
}

func normalizeNumericCode(code string) string {
	var b strings.Builder
	for _, r := range code {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// otpauthURI builds the standard provisioning URI for authenticator apps.
func otpauthURI(issuer, account, secret string) string {
	label := url.PathEscape(issuer) + ":" + url.PathEscape(account)
	q := url.Values{}
	q.Set("secret", secret)
	q.Set("issuer", issuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", fmt.Sprintf("%d", totpDigits))
	q.Set("period", fmt.Sprintf("%d", int(totpPeriod/time.Second)))
	return "otpauth://totp/" + label + "?" + q.Encode()
}

func qrDataURL(content string, size int) string {
	if size <= 0 {
		size = 240
	}
	png, err := qrcode.Encode(content, qrcode.Medium, size)
	if err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
}

func totpQRDataURL(uri string) string {
	return qrDataURL(uri, 240)
}

// ---------------- Recovery codes ----------------

func generateRecoveryCodes() ([]string, error) {
	out := make([]string, 0, recoveryCount)
	for i := 0; i < recoveryCount; i++ {
		raw := make([]byte, recoveryCodeLen)
		for j := range raw {
			n, err := rand.Int(rand.Reader, big.NewInt(int64(len(recoveryAlphabet))))
			if err != nil {
				return nil, err
			}
			raw[j] = recoveryAlphabet[n.Int64()]
		}
		code := string(raw)
		out = append(out, code[:4]+"-"+code[4:])
	}
	return out, nil
}

func normalizeRecoveryCode(code string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(strings.TrimSpace(code)) {
		if (r >= 'A' && r <= 'Z') || (r >= '2' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func hashRecoveryCode(code string) string {
	sum := sha256.Sum256([]byte(normalizeRecoveryCode(code)))
	return hex.EncodeToString(sum[:])
}

func parseRecoveryHashes(raw string) []string {
	var out []string
	_ = json.Unmarshal([]byte(strings.TrimSpace(raw)), &out)
	return out
}

func marshalRecoveryHashes(codes []string) string {
	hashes := make([]string, 0, len(codes))
	for _, code := range codes {
		hashes = append(hashes, hashRecoveryCode(code))
	}
	b, _ := json.Marshal(hashes)
	return string(b)
}

// consumeRecoveryCode verifies and removes one recovery code. It returns the
// remaining hashes as JSON and whether the code matched.
func consumeRecoveryCode(raw string, code string) (string, bool) {
	hashes := parseRecoveryHashes(raw)
	target := hashRecoveryCode(code)
	for i, h := range hashes {
		if subtle.ConstantTimeCompare([]byte(h), []byte(target)) == 1 {
			hashes = append(hashes[:i], hashes[i+1:]...)
			b, _ := json.Marshal(hashes)
			return string(b), true
		}
	}
	return raw, false
}

// verifyAdminSecondFactor accepts a TOTP code or a recovery code. When a
// recovery code is used it is consumed and the updated hash list returned.
func verifyAdminSecondFactor(admin *store.Admin, code string) (ok bool, usedRecovery bool, newRecovery string) {
	code = strings.TrimSpace(code)
	if code == "" || admin == nil {
		return false, false, ""
	}
	if len(normalizeNumericCode(code)) == totpDigits && admin.TOTPSecret != "" {
		if verifyTOTP(admin.TOTPSecret, code, time.Now()) {
			return true, false, admin.RecoveryCodes
		}
	}
	if updated, matched := consumeRecoveryCode(admin.RecoveryCodes, code); matched {
		return true, true, updated
	}
	return false, false, ""
}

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

func (s *Server) handleTOTPDisable(w http.ResponseWriter, r *http.Request) {
	admin := s.totpAdmin(w, r)
	if admin == nil {
		return
	}
	if !admin.TOTPEnabled {
		writeFail(w, http.StatusBadRequest, "totp_disabled", "两步验证尚未开启")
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

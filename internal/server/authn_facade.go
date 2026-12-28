package server

import (
	"time"

	"github.com/usxs/mote/internal/server/authn"
	"github.com/usxs/mote/internal/store"
)

// Thin compatibility shims over internal/server/authn. They keep historical
// unexported names and signatures for existing server handlers and tests.

func randomHex(n int) string { return authn.RandomHex(n) }

func hashToken(token string) string { return authn.HashToken(token) }

// ---------------- Rate limiting ----------------

type rateLimiter struct {
	*authn.RateLimiter
}

func newRateLimiter(perMinute, burst float64) *rateLimiter {
	return &rateLimiter{RateLimiter: authn.NewRateLimiter(perMinute, burst)}
}

func (l *rateLimiter) allow(key string) bool {
	return l.RateLimiter.Allow(key)
}

// ---------------- TOTP and recovery codes ----------------

const (
	totpPeriod      = authn.TOTPPeriod
	totpDigits      = authn.TOTPDigits
	recoveryCodeLen = authn.RecoveryCodeLen
	recoveryCount   = authn.RecoveryCount
)

func generateTOTPSecret() (string, error) { return authn.GenerateTOTPSecret() }

func totpCode(secret string, counter uint64) (string, error) {
	return authn.TOTPCode(secret, counter)
}

func verifyTOTP(secret, code string, now time.Time) bool {
	return authn.VerifyTOTP(secret, code, now)
}

func normalizeNumericCode(code string) string { return authn.NormalizeNumericCode(code) }

func otpauthURI(issuer, account, secret string) string {
	return authn.OTPAuthURI(issuer, account, secret)
}

func generateRecoveryCodes() ([]string, error) { return authn.GenerateRecoveryCodes() }

func normalizeRecoveryCode(code string) string { return authn.NormalizeRecoveryCode(code) }

func hashRecoveryCode(code string) string { return authn.HashRecoveryCode(code) }

func parseRecoveryHashes(raw string) []string { return authn.ParseRecoveryHashes(raw) }

func marshalRecoveryHashes(codes []string) string { return authn.MarshalRecoveryHashes(codes) }

func consumeRecoveryCode(raw string, code string) (string, bool) {
	return authn.ConsumeRecoveryCode(raw, code)
}

func verifyAdminSecondFactor(admin *store.Admin, code string) (ok bool, usedRecovery bool, newRecovery string) {
	return authn.VerifyAdminSecondFactor(admin, code)
}

// ---------------- QR ----------------

func qrDataURL(content string, size int) string { return authn.QRDataURL(content, size) }

func totpQRDataURL(uri string) string { return authn.TOTPQRDataURL(uri) }

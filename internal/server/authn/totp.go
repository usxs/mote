package authn

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/usxs/mote/internal/store"
)

const (
	// TOTPPeriod is the RFC 6238 time step.
	TOTPPeriod = 30 * time.Second
	// TOTPDigits is the number of decimal digits in an RFC 6238 code.
	TOTPDigits = 6
	// RecoveryCodeLen is the number of characters in one recovery code.
	RecoveryCodeLen = 10
	// RecoveryCount is the number of recovery codes issued at once.
	RecoveryCount = 10
)

var recoveryAlphabet = []byte("ABCDEFGHJKLMNPQRSTUVWXYZ23456789")

// GenerateTOTPSecret returns a 160-bit base32 secret without padding.
func GenerateTOTPSecret() (string, error) {
	buf := make([]byte, 20)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(buf), nil
}

// TOTPCode computes the RFC 6238 code for a counter value.
func TOTPCode(secret string, counter uint64) (string, error) {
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
	for i := 0; i < TOTPDigits; i++ {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", TOTPDigits, value%mod), nil
}

// VerifyTOTP accepts the current code and one period on either side to absorb
// small clock differences between the server and the authenticator.
func VerifyTOTP(secret, code string, now time.Time) bool {
	_, ok := VerifyTOTPStep(secret, code, now)
	return ok
}

// VerifyTOTPStep is like VerifyTOTP but also returns the matched time step so
// callers can reject replays of an already-used code.
func VerifyTOTPStep(secret, code string, now time.Time) (uint64, bool) {
	code = NormalizeNumericCode(code)
	if len(code) != TOTPDigits || secret == "" {
		return 0, false
	}
	counter := uint64(now.Unix() / int64(TOTPPeriod/time.Second))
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
		want, err := TOTPCode(secret, c)
		if err == nil && subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			return c, true
		}
	}
	return 0, false
}

// TOTPReplay tracks the highest accepted time step per administrator and
// secret. A code is accepted only once; a new secret resets the watermark.
type TOTPReplay struct {
	mu   sync.Mutex
	last map[int64]totpReplayMark
}

type totpReplayMark struct {
	secret string
	step   uint64
}

// NewTOTPReplay constructs an empty replay guard.
func NewTOTPReplay() *TOTPReplay {
	return &TOTPReplay{last: make(map[int64]totpReplayMark)}
}

// Accept consumes a verified (admin, secret, step) tuple. It reports false when
// the step was already used or is older than an earlier accepted step.
func (g *TOTPReplay) Accept(adminID int64, secret string, step uint64) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.last == nil {
		g.last = make(map[int64]totpReplayMark)
	}
	mark, ok := g.last[adminID]
	if ok && mark.secret == secret && step <= mark.step {
		return false
	}
	g.last[adminID] = totpReplayMark{secret: secret, step: step}
	return true
}

// NormalizeNumericCode keeps only decimal digits from code.
func NormalizeNumericCode(code string) string {
	var b strings.Builder
	for _, r := range code {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// OTPAuthURI builds the standard provisioning URI for authenticator apps.
func OTPAuthURI(issuer, account, secret string) string {
	label := url.PathEscape(issuer) + ":" + url.PathEscape(account)
	q := url.Values{}
	q.Set("secret", secret)
	q.Set("issuer", issuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", fmt.Sprintf("%d", TOTPDigits))
	q.Set("period", fmt.Sprintf("%d", int(TOTPPeriod/time.Second)))
	return "otpauth://totp/" + label + "?" + q.Encode()
}

// ---------------- Recovery codes ----------------

// GenerateRecoveryCodes returns RecoveryCount fresh one-time recovery codes in
// XXXX-XXXXXX form.
func GenerateRecoveryCodes() ([]string, error) {
	out := make([]string, 0, RecoveryCount)
	for i := 0; i < RecoveryCount; i++ {
		raw := make([]byte, RecoveryCodeLen)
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

// NormalizeRecoveryCode uppercases and strips separators from a recovery code.
func NormalizeRecoveryCode(code string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(strings.TrimSpace(code)) {
		if (r >= 'A' && r <= 'Z') || (r >= '2' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// HashRecoveryCode returns the hex SHA-256 hash of the normalized code.
func HashRecoveryCode(code string) string {
	sum := sha256.Sum256([]byte(NormalizeRecoveryCode(code)))
	return hex.EncodeToString(sum[:])
}

// ParseRecoveryHashes decodes the stored JSON hash list. Invalid JSON yields
// an empty list.
func ParseRecoveryHashes(raw string) []string {
	var out []string
	_ = json.Unmarshal([]byte(strings.TrimSpace(raw)), &out)
	return out
}

// MarshalRecoveryHashes hashes codes and encodes the hash list as JSON.
func MarshalRecoveryHashes(codes []string) string {
	hashes := make([]string, 0, len(codes))
	for _, code := range codes {
		hashes = append(hashes, HashRecoveryCode(code))
	}
	b, _ := json.Marshal(hashes)
	return string(b)
}

// ConsumeRecoveryCode verifies and removes one recovery code. It returns the
// remaining hashes as JSON and whether the code matched.
func ConsumeRecoveryCode(raw string, code string) (string, bool) {
	hashes := ParseRecoveryHashes(raw)
	target := HashRecoveryCode(code)
	for i, h := range hashes {
		if subtle.ConstantTimeCompare([]byte(h), []byte(target)) == 1 {
			hashes = append(hashes[:i], hashes[i+1:]...)
			b, _ := json.Marshal(hashes)
			return string(b), true
		}
	}
	return raw, false
}

// VerifyAdminSecondFactor accepts a TOTP code or a recovery code. When a
// recovery code is used it is consumed and the updated hash list returned.
func VerifyAdminSecondFactor(admin *store.Admin, code string) (ok bool, usedRecovery bool, newRecovery string) {
	code = strings.TrimSpace(code)
	if code == "" || admin == nil {
		return false, false, ""
	}
	if len(NormalizeNumericCode(code)) == TOTPDigits && admin.TOTPSecret != "" {
		if VerifyTOTP(admin.TOTPSecret, code, time.Now()) {
			return true, false, admin.RecoveryCodes
		}
	}
	if updated, matched := ConsumeRecoveryCode(admin.RecoveryCodes, code); matched {
		return true, true, updated
	}
	return false, false, ""
}

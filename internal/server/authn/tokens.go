// Package authn contains pure authentication primitives shared by the HTTP
// server and auth-focused feature code: random token generation, token hashing,
// rate limiting, in-memory challenges, TOTP and recovery codes, and QR helpers.
// It must not depend on the parent server package or runtime configuration.
package authn

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"time"
)

// RandomHex returns n random bytes encoded as lowercase hexadecimal. If the
// system random source fails it falls back to a time-derived value.
func RandomHex(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(buf)
}

// HashToken returns the lowercase hex SHA-256 digest of token.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

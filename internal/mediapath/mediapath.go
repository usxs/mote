// Package mediapath centralises media URL validation and disk resolution.
// Media files always use stable flat URLs (/media/<filename>) and live at the
// root of the uploads directory; groups are logical metadata on media rows.
package mediapath

import (
	"crypto/rand"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

const (
	// DefaultGroup is the reserved UUID value of the built-in default group.
	DefaultGroup = "default"
	prefix       = "/media/"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// ValidUUID reports whether s is a standard 8-4-4-4-12 hexadecimal UUID in
// lowercase form (callers normalize user input first).
func ValidUUID(s string) bool {
	return uuidPattern.MatchString(s)
}

// NormalizeUUID trims and lowercases a user-supplied UUID.
func NormalizeUUID(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

// NewUUID generates a standard UUID v4.
func NewUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate uuid: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func safeFilename(name string) bool {
	if name == "" || name == "." || name == ".." || strings.HasPrefix(name, ".") {
		return false
	}
	if strings.ContainsAny(name, `/\?#%`) {
		return false
	}
	if filepath.Base(name) != name || filepath.Clean(name) != name {
		return false
	}
	for _, r := range name {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

// URL builds a public media URL from a validated filename.
func URL(filename string) string {
	return prefix + filename
}

// Parse validates a root-relative media URL path and returns its filename.
// Only one flat path segment after /media/ is accepted, which also rejects
// directory listings and path traversal.
func Parse(raw string) (string, bool) {
	if !strings.HasPrefix(raw, prefix) {
		return "", false
	}
	name := strings.TrimPrefix(raw, prefix)
	if !safeFilename(name) {
		return "", false
	}
	return name, true
}

// Resolve maps a validated public media URL path to its absolute disk path.
func Resolve(uploads, raw string) (string, bool) {
	name, ok := Parse(raw)
	if !ok {
		return "", false
	}
	return filepath.Join(uploads, name), true
}

// Package textutil contains small shared text helpers used by the store and API.
package textutil

import (
	"html"
	"math"
	"regexp"
	"strings"
	"unicode"
)

var (
	tagRE      = regexp.MustCompile(`(?s)<[^>]*>`)
	spaceRE    = regexp.MustCompile(`[ \t\f\v]+`)
	blankLines = regexp.MustCompile(`\n{3,}`)
)

// Slugify converts a title into a URL-safe ASCII slug. CJK text is dropped,
// which is intentional: callers fall back to a generated unique slug and let
// the author override it in the admin UI.
func Slugify(s string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		case unicode.IsLetter(r) && r < 128:
			b.WriteRune(r)
			lastDash = false
		default:
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
		if b.Len() >= 80 {
			break
		}
	}
	out := strings.Trim(b.String(), "-")
	return out
}

// Initial returns the display initial for an icon-less item: the first
// character of the name (upper-cased for Latin letters), or a middle dot.
func Initial(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "·"
	}
	r := []rune(name)[0]
	if r >= 'a' && r <= 'z' {
		r -= 'a' - 'A'
	}
	if unicode.IsSpace(r) || unicode.IsControl(r) {
		return "·"
	}
	return string(r)
}

// TruncateRunes truncates by rune count and appends an ellipsis when cut.
func TruncateRunes(s string, n int) string {
	if n <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimSpace(string(r[:n])) + "…"
}

// PlainText strips HTML tags and unescapes entities.
func PlainText(s string) string {
	s = tagRE.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	s = spaceRE.ReplaceAllString(s, " ")
	s = blankLines.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

// Excerpt builds a short plain-text summary from rendered HTML.
func Excerpt(renderedHTML string, limit int) string {
	text := PlainText(renderedHTML)
	text = strings.Join(strings.Fields(text), " ")
	if limit <= 0 {
		limit = 160
	}
	return TruncateRunes(text, limit)
}

// ReadingMinutes estimates reading time for mixed Chinese/Latin text.
func ReadingMinutes(renderedHTML string) int {
	text := PlainText(renderedHTML)
	cjk, words := 0, 0
	inWord := false
	for _, r := range text {
		switch {
		case unicode.Is(unicode.Han, r), unicode.Is(unicode.Hiragana, r), unicode.Is(unicode.Katakana, r), unicode.Is(unicode.Hangul, r):
			cjk++
			inWord = false
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if !inWord {
				words++
				inWord = true
			}
		default:
			inWord = false
		}
	}
	minutes := float64(cjk)/400.0 + float64(words)/220.0
	if minutes < 1 {
		return 1
	}
	return int(math.Ceil(minutes))
}

// JoinURL joins a base URL and a path without duplicate slashes.
func JoinURL(base, path string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if path == "" {
		return base
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return base + path
}

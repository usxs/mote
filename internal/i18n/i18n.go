// Package i18n ships the runtime English dictionary used by the admin and
// public interfaces. The source strings live next to their UI code; keeping
// the dictionary in the binary means zero extra build steps and no CDN.
package i18n

import (
	_ "embed"
	"os"
	"strings"
)

//go:embed en.json
var englishJSON []byte

// English returns the complete English exact-string dictionary as JSON.
func English() []byte { return englishJSON }

// Normalize maps a language tag to one of the two supported UI languages.
// Chinese variants (zh, zh-CN, zh-TW, zh-HK) all share the Simplified UI.
func Normalize(tag string) string {
	tag = strings.ToLower(strings.TrimSpace(tag))
	if strings.HasPrefix(tag, "zh") {
		return "zh-CN"
	}
	return "en"
}

// DetectAcceptLanguage chooses the first supported language in an
// Accept-Language header. Unknown languages are treated as English, matching
// the product's two-language interface.
func DetectAcceptLanguage(header string) string {
	header = strings.TrimSpace(header)
	if header == "" {
		return ""
	}
	for _, part := range strings.Split(header, ",") {
		tag := strings.TrimSpace(strings.SplitN(part, ";", 2)[0])
		if tag == "" || strings.HasPrefix(tag, "*") {
			continue
		}
		return Normalize(tag)
	}
	return ""
}

// DetectEnvironment reads the server locale. It is only a fallback for clients
// that do not send Accept-Language (for example curl during initialization).
func DetectEnvironment() string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		value := strings.TrimSpace(os.Getenv(key))
		if value == "" || strings.EqualFold(value, "C") || strings.EqualFold(value, "POSIX") {
			continue
		}
		return Normalize(value)
	}
	return "en"
}

// DetectForSetup resolves the initial language for a setup request.
func DetectForSetup(acceptLanguage string) string {
	if lang := DetectAcceptLanguage(acceptLanguage); lang != "" {
		return lang
	}
	return DetectEnvironment()
}

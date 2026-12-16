package autobackup

import (
	"net/url"
	"regexp"
	"strings"
)

var (
	sensitiveQueryRe = regexp.MustCompile(`(?i)([?&](?:x-amz-signature|x-amz-credential|x-amz-security-token|signature|sig|token|access_token|password|secret|secret_key)=)[^&\s"'<>]+`)
	userInfoRe       = regexp.MustCompile(`(?i)(https?://)[^/\s@]+@`)
)

// RedactURL removes embedded credentials and sensitive query values.
func RedactURL(raw string) string {
	if raw == "" {
		return raw
	}
	if u, err := url.Parse(raw); err == nil && u.User != nil {
		u.User = nil
		raw = u.String()
	}
	raw = userInfoRe.ReplaceAllString(raw, "$1")
	raw = sensitiveQueryRe.ReplaceAllString(raw, "$1[redacted]")
	return raw
}

// SanitizeString strips credentials and signed URL query values from s.
func SanitizeString(s string, secrets ...string) string {
	s = RedactURL(s)
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		s = strings.ReplaceAll(s, secret, "[redacted]")
		s = strings.ReplaceAll(s, url.QueryEscape(secret), "[redacted]")
		s = strings.ReplaceAll(s, url.PathEscape(secret), "[redacted]")
	}
	return s
}

func sanitizeConfigError(err error, cfg Config) error {
	if err == nil {
		return nil
	}
	return &sanitizedError{msg: SanitizeString(err.Error(),
		cfg.Remote.WebDAV.Password,
		cfg.Remote.S3.SecretKey,
		cfg.Remote.S3.SessionToken,
		cfg.Remote.S3.AccessKey,
	)}
}

type sanitizedError struct{ msg string }

func (e *sanitizedError) Error() string { return e.msg }

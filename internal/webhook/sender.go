package webhook

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	defaultMaxAttempts      = 3
	defaultMaxResponseBytes = int64(512)
	defaultBaseDelay        = 500 * time.Millisecond
	defaultClientTimeout    = 15 * time.Second
	maxSnippetBytes         = int64(512)
)

// DeliveryResult summarizes one Send call.
type DeliveryResult struct {
	OK         bool
	StatusCode int
	DurationMS int64
	Attempts   int
	Error      string
}

// Sender delivers webhook notifications with bounded retries.
type Sender struct {
	Client           *http.Client
	Version          string
	MaxResponseBytes int64
	MaxAttempts      int
	BaseDelay        time.Duration
	Sleep            func(ctx context.Context, d time.Duration) error
}

// NewSender creates a Sender with production defaults.
func NewSender(client *http.Client, version string) *Sender {
	if client == nil {
		client = &http.Client{Timeout: defaultClientTimeout}
	}
	return &Sender{
		Client:           client,
		Version:          version,
		MaxResponseBytes: defaultMaxResponseBytes,
		MaxAttempts:      defaultMaxAttempts,
		BaseDelay:        defaultBaseDelay,
		Sleep:            sleepContext,
	}
}

// Send builds and delivers one event, retrying network failures, HTTP 5xx and
// HTTP 429 responses with exponential backoff. Other 4xx responses are not
// retried. Secrets, tokens and URLs are redacted from all returned errors.
func (s *Sender) Send(ctx context.Context, sub Subscription, event string, data any) (result DeliveryResult, err error) {
	start := time.Now()
	defer func() {
		result.DurationMS = time.Since(start).Milliseconds()
	}()
	if ctx == nil {
		ctx = context.Background()
	}
	if cerr := ctx.Err(); cerr != nil {
		result.Error = cerr.Error()
		return result, cerr
	}

	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: defaultClientTimeout}
	}
	maxAttempts := s.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = defaultMaxAttempts
	}
	maxResponse := s.MaxResponseBytes
	if maxResponse <= 0 {
		maxResponse = defaultMaxResponseBytes
	}
	snippetLimit := maxResponse
	if snippetLimit > maxSnippetBytes {
		snippetLimit = maxSnippetBytes
	}
	sleep := s.Sleep
	if sleep == nil {
		sleep = sleepContext
	}

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if cerr := ctx.Err(); cerr != nil {
			result.Error = cerr.Error()
			return result, cerr
		}

		timestamp := time.Now().Unix()
		method, endpoint, body, headers, berr := buildPayload(sub, event, timestamp, data, s.Version)
		if berr != nil {
			msg := sanitizeText(berr.Error(), sub)
			result.Error = msg
			return result, errors.New(msg)
		}
		result.Attempts = attempt

		req, rerr := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(body))
		if rerr != nil {
			msg := sanitizeText(rerr.Error(), sub)
			result.Error = msg
			return result, errors.New(msg)
		}
		for key, values := range headers {
			for _, value := range values {
				req.Header.Add(key, value)
			}
		}

		resp, derr := client.Do(req)
		retryable := false
		if derr != nil {
			if cerr := ctx.Err(); cerr != nil {
				result.Error = cerr.Error()
				return result, cerr
			}
			msg := sanitizeText(derr.Error(), sub)
			result.StatusCode = 0
			result.Error = msg
			retryable = true
		} else {
			result.StatusCode = resp.StatusCode
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
				_ = resp.Body.Close()
				result.OK = true
				result.Error = ""
				return result, nil
			}
			extra := len(sub.Secret)
			if len(sub.Token) > extra {
				extra = len(sub.Token)
			}
			if extra > int(maxSnippetBytes) {
				extra = int(maxSnippetBytes)
			}
			raw, _ := io.ReadAll(io.LimitReader(resp.Body, snippetLimit+int64(extra)))
			_ = resp.Body.Close()
			snippet := strings.TrimSpace(sanitizeText(string(raw), sub))
			snippet = truncateUTF8(snippet, int(snippetLimit))
			msg := fmt.Sprintf("webhook returned HTTP %d", resp.StatusCode)
			if snippet != "" {
				msg += ": " + snippet
			}
			result.Error = sanitizeText(msg, sub)
			retryable = resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
		}

		if !retryable || attempt == maxAttempts {
			return result, errors.New(result.Error)
		}
		delay := s.BaseDelay
		for i := 1; i < attempt; i++ {
			if delay > 0 {
				delay *= 2
			}
		}
		if serr := sleep(ctx, delay); serr != nil {
			if cerr := ctx.Err(); cerr != nil {
				result.Error = cerr.Error()
				return result, cerr
			}
			msg := sanitizeText(serr.Error(), sub)
			result.Error = msg
			return result, errors.New(msg)
		}
	}

	return result, errors.New(result.Error)
}

// SendTest sends a sample webhook.test event to the subscription.
func (s *Sender) SendTest(ctx context.Context, sub Subscription) (DeliveryResult, error) {
	version := ""
	if s != nil {
		version = s.Version
	}
	return s.Send(ctx, sub, "webhook.test", map[string]any{
		"message": "Mote webhook test notification",
		"version": version,
		"test":    true,
	})
}

func sleepContext(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

var (
	urlPattern            = regexp.MustCompile(`https?://[^\s"'<>]+`)
	botTokenPattern       = regexp.MustCompile(`bot\d+:[A-Za-z0-9_-]+`)
	queryPattern          = regexp.MustCompile(`\?[^\s"'<>]*`)
	sensitiveParamPattern = regexp.MustCompile(`(?i)\b(access_token|token|secret|sign|password)=([^&\s"'<>]+)`)
)

// sanitizeText removes configured secrets/tokens, credentials embedded in
// URLs, bot tokens and sensitive query parameters from error text.
func sanitizeText(text string, sub Subscription) string {
	if text == "" {
		return ""
	}
	out := text
	if raw := strings.TrimSpace(sub.URL); raw != "" {
		out = strings.ReplaceAll(out, raw, "[redacted-url]")
	}
	out = urlPattern.ReplaceAllString(out, "[redacted-url]")
	out = botTokenPattern.ReplaceAllString(out, "bot[REDACTED]")
	out = queryPattern.ReplaceAllString(out, "?[REDACTED]")

	for _, candidate := range []string{
		sub.Secret,
		sub.Token,
		strings.TrimSpace(sub.Secret),
		strings.TrimSpace(sub.Token),
	} {
		if candidate == "" {
			continue
		}
		variants := []string{
			candidate,
			url.QueryEscape(candidate),
			url.PathEscape(candidate),
		}
		for _, v := range variants {
			if v != "" {
				out = strings.ReplaceAll(out, v, "[REDACTED]")
			}
		}
	}
	out = sensitiveParamPattern.ReplaceAllString(out, "${1}=[REDACTED]")
	return out
}

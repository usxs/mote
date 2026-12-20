package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func testSender(client *http.Client) *Sender {
	s := NewSender(client, "1.2.3")
	s.BaseDelay = 10 * time.Millisecond
	s.Sleep = func(ctx context.Context, d time.Duration) error { return nil }
	return s
}

func TestSenderSuccessGeneric(t *testing.T) {
	var gotPath, gotMethod string
	var gotHeaders http.Header
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.RequestURI()
		gotMethod = r.Method
		gotHeaders = r.Header.Clone()
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	sub := Subscription{
		Platform: PlatformGeneric,
		URL:      srv.URL + "/hook?x=1",
		Secret:   "generic-secret",
	}
	sender := testSender(srv.Client())
	res, err := sender.Send(context.Background(), sub, "post.published", map[string]any{"id": 3})
	if err != nil {
		t.Fatalf("Send error: %v", err)
	}
	if !res.OK || res.StatusCode != 200 || res.Attempts != 1 || res.Error != "" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if res.DurationMS < 0 {
		t.Fatalf("DurationMS = %d", res.DurationMS)
	}
	if gotMethod != http.MethodPost || gotPath != "/hook?x=1" {
		t.Fatalf("request = %s %s", gotMethod, gotPath)
	}
	ts := gotHeaders.Get("X-Mote-Timestamp")
	if ts == "" || gotHeaders.Get("X-Mote-Event") != "post.published" {
		t.Fatalf("missing headers: %v", gotHeaders)
	}
	if gotHeaders.Get("X-Mote-Signature") != Sign("generic-secret", parseInt64(t, ts), gotBody) {
		t.Fatal("request signature does not match body")
	}
	if gotHeaders.Get("User-Agent") != "Mote/1.2.3" {
		t.Fatalf("User-Agent = %q", gotHeaders.Get("User-Agent"))
	}
}

func TestSenderNoRetryOn4xx(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`bad secret=top-secret-xyz token=tok123 https://evil.example/x?access_token=q`))
	}))
	defer srv.Close()

	slept := 0
	sender := testSender(srv.Client())
	sender.Sleep = func(ctx context.Context, d time.Duration) error {
		slept++
		return nil
	}
	sub := Subscription{
		Platform: PlatformGeneric,
		URL:      srv.URL + "/hook?access_token=q",
		Secret:   "top-secret-xyz",
	}
	res, err := sender.Send(context.Background(), sub, "post.published", map[string]any{"id": 1})
	if err == nil {
		t.Fatal("expected error")
	}
	if res.OK || res.Attempts != 1 || res.StatusCode != 400 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1", calls.Load())
	}
	if slept != 0 {
		t.Fatalf("slept %d times, want 0", slept)
	}
	if !strings.Contains(res.Error, "HTTP 400") || !strings.Contains(err.Error(), "HTTP 400") {
		t.Fatalf("error missing status: %q / %v", res.Error, err)
	}
	for _, leak := range []string{"top-secret-xyz", "tok123", "evil.example", "access_token=q", "https://"} {
		if strings.Contains(res.Error, leak) || strings.Contains(err.Error(), leak) {
			t.Fatalf("leaked %q in %q", leak, res.Error)
		}
	}
}

func TestSenderRetry5xxThenSuccess(t *testing.T) {
	var calls atomic.Int32
	var timestamps []string
	var sigErr error
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		body, _ := io.ReadAll(r.Body)
		ts := r.Header.Get("X-Mote-Timestamp")
		timestamps = append(timestamps, ts)
		if got := r.Header.Get("X-Mote-Signature"); got != Sign("retry-secret", parseInt64(t, ts), body) {
			sigErr = fmt.Errorf("bad signature on attempt %d", n)
		}
		if n < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("busy"))
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	var delays []time.Duration
	sender := testSender(srv.Client())
	sender.Sleep = func(ctx context.Context, d time.Duration) error {
		delays = append(delays, d)
		return nil
	}
	sub := Subscription{Platform: PlatformGeneric, URL: srv.URL, Secret: "retry-secret"}
	res, err := sender.Send(context.Background(), sub, "comment.created", map[string]any{"id": 1})
	if err != nil {
		t.Fatalf("Send error: %v", err)
	}
	if !res.OK || res.Attempts != 3 || res.StatusCode != 200 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if calls.Load() != 3 {
		t.Fatalf("calls = %d, want 3", calls.Load())
	}
	if sigErr != nil {
		t.Fatal(sigErr)
	}
	if len(delays) != 2 || delays[0] != 10*time.Millisecond || delays[1] != 20*time.Millisecond {
		t.Fatalf("delays = %v", delays)
	}
	if len(timestamps) != 3 {
		t.Fatalf("timestamps = %v", timestamps)
	}
}

func TestSenderRetry429ThenSuccess(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	sender := testSender(srv.Client())
	res, err := sender.Send(context.Background(), Subscription{Platform: PlatformGeneric, URL: srv.URL}, "e", nil)
	if err != nil {
		t.Fatalf("Send error: %v", err)
	}
	if !res.OK || res.Attempts != 2 || calls.Load() != 2 {
		t.Fatalf("result=%+v calls=%d", res, calls.Load())
	}
}

func TestSenderRetryExhausted(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("upstream down"))
	}))
	defer srv.Close()

	var delays []time.Duration
	sender := testSender(srv.Client())
	sender.MaxAttempts = 4
	sender.Sleep = func(ctx context.Context, d time.Duration) error {
		delays = append(delays, d)
		return nil
	}
	res, err := sender.Send(context.Background(), Subscription{Platform: PlatformGeneric, URL: srv.URL}, "e", nil)
	if err == nil {
		t.Fatal("expected error")
	}
	if res.OK || res.Attempts != 4 || res.StatusCode != 502 || calls.Load() != 4 {
		t.Fatalf("result=%+v calls=%d", res, calls.Load())
	}
	if len(delays) != 3 || delays[0] != 10*time.Millisecond || delays[1] != 20*time.Millisecond || delays[2] != 40*time.Millisecond {
		t.Fatalf("delays = %v", delays)
	}
	if !strings.Contains(res.Error, "HTTP 502") || !strings.Contains(res.Error, "upstream down") {
		t.Fatalf("error = %q", res.Error)
	}
}

func TestSenderDefaultMaxAttempts(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	sender := testSender(srv.Client())
	sender.MaxAttempts = 0 // falls back to 3
	res, err := sender.Send(context.Background(), Subscription{Platform: PlatformGeneric, URL: srv.URL}, "e", nil)
	if err == nil {
		t.Fatal("expected error")
	}
	if res.Attempts != 3 || calls.Load() != 3 {
		t.Fatalf("attempts=%d calls=%d", res.Attempts, calls.Load())
	}
}

func TestSenderNetworkErrorRedaction(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("Post %q: dial tcp: token=%s secret=%s bot123456:AAbbCCdd ?access_token=leakme&sign=leaksign", r.URL.String(), "tok-abc-999", "sec-xyz-888")
	})}
	sender := testSender(client)
	sub := Subscription{
		Platform: PlatformTelegram,
		Token:    "123456:AAbbCCdd",
		ChatID:   "42",
		Secret:   "sec-xyz-888",
		URL:      "https://proxy.example/send?access_token=leakme",
	}
	res, err := sender.Send(context.Background(), sub, "e", map[string]any{"a": 1})
	if err == nil {
		t.Fatal("expected error")
	}
	if res.OK || res.StatusCode != 0 || res.Attempts != 3 {
		t.Fatalf("unexpected result: %+v", res)
	}
	combined := res.Error + " | " + err.Error()
	for _, leak := range []string{"123456:AAbbCCdd", "AAbbCCdd", "sec-xyz-888", "tok-abc-999", "leakme", "leaksign", "api.telegram.org", "proxy.example", "https://"} {
		if strings.Contains(combined, leak) {
			t.Fatalf("leaked %q in %q", leak, combined)
		}
	}
	if !strings.Contains(res.Error, "[REDACTED]") {
		t.Fatalf("expected redaction marker in %q", res.Error)
	}
}

func TestSenderSnippetLimitAndUTF8(t *testing.T) {
	long := strings.Repeat("错", 400) // 1200 bytes
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("secret=topsecret " + long))
	}))
	defer srv.Close()

	sender := testSender(srv.Client())
	sender.MaxResponseBytes = 100
	res, err := sender.Send(context.Background(), Subscription{Platform: PlatformGeneric, URL: srv.URL, Secret: "topsecret"}, "e", nil)
	if err == nil {
		t.Fatal("expected error")
	}
	snippet := res.Error
	if idx := strings.Index(snippet, ": "); idx >= 0 {
		snippet = snippet[idx+2:]
	}
	if len(snippet) > 100 {
		t.Fatalf("snippet length = %d, want <= 100", len(snippet))
	}
	if !utf8.ValidString(snippet) {
		t.Fatal("snippet is not valid UTF-8")
	}
	if strings.Contains(res.Error, "topsecret") {
		t.Fatalf("secret leaked: %q", res.Error)
	}
}

func TestSenderSnippetHardCap512(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(strings.Repeat("x", 2000)))
	}))
	defer srv.Close()

	sender := testSender(srv.Client())
	sender.MaxResponseBytes = 4096 // still capped at 512 for snippets
	res, err := sender.Send(context.Background(), Subscription{Platform: PlatformGeneric, URL: srv.URL}, "e", nil)
	if err == nil {
		t.Fatal("expected error")
	}
	snippet := res.Error
	if idx := strings.Index(snippet, ": "); idx >= 0 {
		snippet = snippet[idx+2:]
	}
	if len(snippet) != 512 {
		t.Fatalf("snippet length = %d, want 512", len(snippet))
	}
}

func TestSenderContextCanceledBeforeSend(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	sender := testSender(srv.Client())
	res, err := sender.Send(ctx, Subscription{Platform: PlatformGeneric, URL: srv.URL}, "e", nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if res.OK || res.Attempts != 0 || calls.Load() != 0 {
		t.Fatalf("result=%+v calls=%d", res, calls.Load())
	}
}

func TestSenderContextCanceledDuringBackoff(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	sender := testSender(srv.Client())
	sender.Sleep = func(ctx context.Context, d time.Duration) error {
		cancel()
		return ctx.Err()
	}
	res, err := sender.Send(ctx, Subscription{Platform: PlatformGeneric, URL: srv.URL}, "e", nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if calls.Load() != 1 || res.Attempts != 1 || res.OK {
		t.Fatalf("result=%+v calls=%d", res, calls.Load())
	}
}

func TestSenderDefaultSleepHonorsContext(t *testing.T) {
	sender := NewSender(nil, "v")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := sender.Sleep(ctx, 5*time.Second)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want deadline exceeded", err)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("Sleep ignored context: %v", time.Since(start))
	}
}

func TestSendTest(t *testing.T) {
	var gotEvent string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotEvent = r.Header.Get("X-Mote-Event")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	sender := testSender(srv.Client())
	sub := Subscription{Platform: PlatformGeneric, URL: srv.URL, Secret: "s"}
	res, err := sender.SendTest(context.Background(), sub)
	if err != nil {
		t.Fatalf("SendTest error: %v", err)
	}
	if !res.OK {
		t.Fatalf("result = %+v", res)
	}
	if gotEvent != "webhook.test" {
		t.Fatalf("event = %q, want webhook.test", gotEvent)
	}
	var env struct {
		Event string         `json:"event"`
		Data  map[string]any `json:"data"`
	}
	if err := json.Unmarshal(gotBody, &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if env.Event != "webhook.test" || env.Data["message"] == nil || env.Data["version"] != "1.2.3" {
		t.Fatalf("unexpected test payload: %+v", env)
	}
}

func TestSenderTelegramUsesTokenEndpoint(t *testing.T) {
	var gotURL string
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		gotURL = r.URL.String()
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader("{}")),
			Header:     make(http.Header),
		}, nil
	})}
	sender := testSender(client)
	res, err := sender.Send(context.Background(), Subscription{Platform: PlatformTelegram, Token: "999:XYZ", ChatID: "7"}, "e", map[string]any{"x": 1})
	if err != nil || !res.OK {
		t.Fatalf("result=%+v err=%v", res, err)
	}
	if gotURL != "https://api.telegram.org/bot999:XYZ/sendMessage" {
		t.Fatalf("url = %q", gotURL)
	}
}

func parseInt64(t *testing.T, s string) int64 {
	t.Helper()
	var v int64
	if _, err := fmt.Sscanf(s, "%d", &v); err != nil {
		t.Fatalf("parse int %q: %v", s, err)
	}
	return v
}

package server

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/usxs/mote/internal/config"
	"github.com/usxs/mote/internal/store"
)

func newWebhookWorkerTestStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(config.Database{Driver: "sqlite"}, t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	return st
}

func newWebhookWorkerTestServer(t *testing.T, st *store.Store) *Server {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "uploads"), 0o755); err != nil {
		t.Fatal(err)
	}
	s := &Server{
		cfg:              &config.Config{DataDir: dir},
		st:               st,
		uploads:          filepath.Join(dir, "uploads"),
		webhookRetryBase: 15 * time.Millisecond,
	}
	ctx := context.Background()
	if err := st.SetSettings(ctx, map[string]string{
		"modules.webhooks":      "true",
		"webhook.allow_private": "true",
		"webhook.allow_http":    "true",
	}); err != nil {
		t.Fatalf("set settings: %v", err)
	}
	s.startWebhookWorkers()
	return s
}

// newPrivateWebhookTestServer starts a real HTTP server on a private
// (RFC 1918) address. The production SSRF filter intentionally blocks loopback
// even when the advanced allow-private switch is enabled, so httptest's default
// 127.0.0.1 listener cannot exercise the worker end to end.
func newPrivateWebhookTestServer(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	ifaces, err := net.Interfaces()
	if err != nil {
		t.Fatalf("list interfaces: %v", err)
	}
	for _, iface := range ifaces {
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			ip4 := ip.To4()
			if ip4 == nil || !isPrivateIPv4(ip4) {
				continue
			}
			ln, err := net.Listen("tcp4", net.JoinHostPort(ip4.String(), "0"))
			if err != nil {
				continue
			}
			ts := httptest.NewUnstartedServer(handler)
			ts.Listener = ln
			ts.Start()
			return ts
		}
	}
	t.Skip("no private IPv4 interface available for webhook worker test")
	return nil
}

func isPrivateIPv4(ip net.IP) bool {
	return ip[0] == 10 ||
		(ip[0] == 172 && ip[1] >= 16 && ip[1] <= 31) ||
		(ip[0] == 192 && ip[1] == 168) ||
		(ip[0] == 100 && ip[1] >= 64 && ip[1] <= 127)
}

func waitWebhookCondition(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for webhook worker")
}

func TestWebhookWorkerRetriesAndSignsPersistedJob(t *testing.T) {
	st := newWebhookWorkerTestStore(t)
	defer st.Close()

	var attempts atomic.Int32
	var mu sync.Mutex
	var bodies [][]byte
	var headers []http.Header
	ts := newPrivateWebhookTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, body)
		headers = append(headers, r.Header.Clone())
		mu.Unlock()
		if n == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, "temporary upstream failure")
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	s := newWebhookWorkerTestServer(t, st)
	defer func() {
		s.stopWebhookWorkers()
	}()

	ctx := context.Background()
	sub, err := st.CreateWebhook(ctx, store.WebhookInput{
		Name: "retry target", Platform: "generic", URL: ts.URL,
		Secret: "top-secret-value", Events: []string{"post.published"}, Enabled: true,
	})
	if err != nil {
		t.Fatalf("create webhook: %v", err)
	}
	s.dispatchWebhook("post.published", map[string]any{"id": 7, "title": "Hello"})
	waitWebhookCondition(t, 3*time.Second, func() bool {
		deliveries, err := st.ListWebhookDeliveries(ctx, sub.ID, 10)
		return err == nil && len(deliveries) == 1 && attempts.Load() == 2
	})
	deliveries, err := st.ListWebhookDeliveries(ctx, sub.ID, 10)
	if err != nil || len(deliveries) != 1 {
		t.Fatalf("deliveries = %+v, %v", deliveries, err)
	}
	d := deliveries[0]
	if !d.OK || d.StatusCode != http.StatusOK || d.Attempts != 2 || d.Event != "post.published" {
		t.Fatalf("unexpected delivery record: %+v", d)
	}
	waitWebhookCondition(t, 2*time.Second, func() bool {
		var jobs int
		_ = st.DB().QueryRow(`SELECT COUNT(*) FROM webhook_jobs`).Scan(&jobs)
		return jobs == 0
	})

	mu.Lock()
	defer mu.Unlock()
	if len(bodies) != 2 {
		t.Fatalf("request count = %d, want 2", len(bodies))
	}
	var envelope struct {
		Event     string         `json:"event"`
		Timestamp int64          `json:"timestamp"`
		Data      map[string]any `json:"data"`
	}
	if err := json.Unmarshal(bodies[1], &envelope); err != nil {
		t.Fatalf("decode webhook body: %v body=%s", err, bodies[1])
	}
	if envelope.Event != "post.published" || envelope.Timestamp == 0 || envelope.Data["title"] != "Hello" {
		t.Fatalf("unexpected envelope: %+v", envelope)
	}
	h := headers[1]
	tsHeader := h.Get("X-Mote-Timestamp")
	if tsHeader == "" || h.Get("X-Mote-Event") != "post.published" || h.Get("User-Agent") == "" {
		t.Fatalf("missing headers: %v", h)
	}
	mac := hmac.New(sha256.New, []byte("top-secret-value"))
	mac.Write([]byte(tsHeader + "."))
	mac.Write(bodies[1])
	want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if h.Get("X-Mote-Signature") != want {
		t.Fatalf("signature = %q, want %q", h.Get("X-Mote-Signature"), want)
	}
}

func TestWebhookWorkerRecoversLockedJobAfterRestart(t *testing.T) {
	st := newWebhookWorkerTestStore(t)
	defer st.Close()
	ctx := context.Background()

	received := make(chan struct{}, 1)
	ts := newPrivateWebhookTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case received <- struct{}{}:
		default:
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	sub, err := st.CreateWebhook(ctx, store.WebhookInput{
		Name: "restart target", Platform: "generic", URL: ts.URL,
		Events: []string{"post.published"}, Enabled: true,
	})
	if err != nil {
		t.Fatalf("create webhook: %v", err)
	}
	now := time.Now().Unix()
	id, err := st.EnqueueWebhookJob(ctx, sub.ID, "post.published", `{"id":9}`, now-10)
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	job, err := st.ClaimDueWebhookJob(ctx, now, 120)
	if err != nil || job == nil {
		t.Fatalf("claim initial = %+v, %v", job, err)
	}
	if err := st.RetryWebhookJob(ctx, id, 1, now-5, "previous attempt failed"); err != nil {
		t.Fatalf("schedule retry: %v", err)
	}
	// Simulate the previous process crashing while holding the retry lease.
	if _, err := st.DB().Exec(`UPDATE webhook_jobs SET locked_until = ? WHERE id = ?`, now+120, id); err != nil {
		t.Fatalf("lock job: %v", err)
	}

	s := newWebhookWorkerTestServer(t, st)
	defer s.stopWebhookWorkers()
	select {
	case <-received:
	case <-time.After(3 * time.Second):
		t.Fatal("restarted worker did not recover locked job")
	}
	waitWebhookCondition(t, 2*time.Second, func() bool {
		deliveries, err := st.ListWebhookDeliveries(ctx, sub.ID, 10)
		return err == nil && len(deliveries) == 1
	})
	deliveries, _ := st.ListWebhookDeliveries(ctx, sub.ID, 10)
	if len(deliveries) != 1 || !deliveries[0].OK || deliveries[0].Attempts != 2 {
		t.Fatalf("unexpected recovered delivery: %+v", deliveries)
	}
}

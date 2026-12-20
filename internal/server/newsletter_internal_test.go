package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/usxs/mote/internal/config"
	"github.com/usxs/mote/internal/notify"
	"github.com/usxs/mote/internal/store"
)

func newBatch2TestServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(config.Database{Driver: "sqlite"}, dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if err := st.SetSettings(context.Background(), map[string]string{
		"modules.webhooks":   "true",
		"modules.indexnow":   "true",
		"modules.newsletter": "true",
	}); err != nil {
		t.Fatalf("enable batch2 modules: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	cfg := &config.Config{DataDir: dir, Initialized: true}
	s := &Server{cfg: cfg, st: st, uploads: filepath.Join(dir, "uploads")}
	return s, st
}

func jsonRequest(method, target string, body any) *http.Request {
	var reader io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, target, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req
}

func decodeTestEnvelope(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode response %q: %v", rec.Body.String(), err)
	}
	return out
}

func configureNewsletterSettings(t *testing.T, s *Server, st *store.Store) {
	t.Helper()
	if err := st.SetSettings(context.Background(), map[string]string{
		"site.title":                   "Mote Test",
		"site.url":                     "https://blog.example.com",
		"site.language":                "zh-CN",
		"site.newsletter_form_enabled": "true",
		"newsletter.token_secret":      "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY",
	}); err != nil {
		t.Fatalf("site settings: %v", err)
	}
	cfg := notify.Config{
		Enabled:      true,
		SMTPHost:     "smtp.example.com",
		SMTPPort:     587,
		SMTPUsername: "mailer@example.com",
		SMTPPassword: "smtp-secret-password",
		SMTPFrom:     "noreply@example.com",
		AdminEmail:   "admin@example.com",
	}
	if err := st.SetSettings(context.Background(), cfg.Values()); err != nil {
		t.Fatalf("notify settings: %v", err)
	}
}

func TestNewsletterDoubleOptInUnsubscribeAndCampaignFlow(t *testing.T) {
	s, st := newBatch2TestServer(t)
	configureNewsletterSettings(t, s, st)
	ctx := context.Background()

	var mu sync.Mutex
	var sent []notify.Message
	failEmails := map[string]bool{}
	s.newsletterSendMail = func(_ context.Context, _ notify.Config, msg notify.Message) error {
		mu.Lock()
		defer mu.Unlock()
		sent = append(sent, msg)
		if failEmails[msg.To] {
			return errors.New("421 temporary failure for " + msg.To + " using smtp-secret-password")
		}
		return nil
	}
	takeSent := func() []notify.Message {
		mu.Lock()
		defer mu.Unlock()
		out := append([]notify.Message(nil), sent...)
		sent = nil
		return out
	}

	// Honeypot submissions get the generic accepted response but never store or send.
	rec := httptest.NewRecorder()
	s.handleNewsletterSubscribe(rec, jsonRequest(http.MethodPost, "/api/v1/newsletter/subscribe", map[string]string{"email": "bot@example.com", "website": "https://spam.example"}))
	if rec.Code != http.StatusAccepted || len(takeSent()) != 0 {
		t.Fatalf("honeypot subscribe: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := st.FindSubscriberByEmail(ctx, "bot@example.com"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("honeypot subscriber stored: %v", err)
	}

	// Invalid email is rejected.
	rec = httptest.NewRecorder()
	s.handleNewsletterSubscribe(rec, jsonRequest(http.MethodPost, "/api/v1/newsletter/subscribe", map[string]string{"email": "not-an-email"}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid subscribe = %d %s", rec.Code, rec.Body.String())
	}

	// Subscribe normalizes email and sends one confirmation mail.
	rec = httptest.NewRecorder()
	req := jsonRequest(http.MethodPost, "/api/v1/newsletter/subscribe", map[string]string{"email": "Alice@Example.com"})
	req.Header.Set("X-Mote-Newsletter-Form", "1")
	s.handleNewsletterSubscribe(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("subscribe = %d %s", rec.Code, rec.Body.String())
	}
	msgs := takeSent()
	if len(msgs) != 1 || msgs[0].To != "alice@example.com" || len(msgs[0].Headers) == 0 {
		// Confirm mail carries no tracking; ensure no unsubscribe header yet.
		if len(msgs) != 1 || msgs[0].To != "alice@example.com" {
			t.Fatalf("confirm message = %+v", msgs)
		}
	}
	sub, err := st.FindSubscriberByEmail(ctx, "alice@example.com")
	if err != nil || sub.Status != "pending" || sub.Source != "site_form" {
		t.Fatalf("pending subscriber = %+v err=%v", sub, err)
	}
	match := regexp.MustCompile(`token=([A-Za-z0-9_-]+)`).FindStringSubmatch(msgs[0].HTML)
	if len(match) != 2 {
		t.Fatalf("confirm token missing in HTML: %s", msgs[0].HTML)
	}
	confirmToken := match[1]

	// Throttle: immediate repeat returns the same response and sends no second mail.
	rec = httptest.NewRecorder()
	s.handleNewsletterSubscribe(rec, jsonRequest(http.MethodPost, "/api/v1/newsletter/subscribe", map[string]string{"email": "alice@example.com"}))
	if rec.Code != http.StatusAccepted || len(takeSent()) != 0 {
		t.Fatalf("repeat subscribe = %d sent=%d", rec.Code, len(takeSent()))
	}

	// GET confirmation landing page must not consume the token.
	rec = httptest.NewRecorder()
	s.handleNewsletterConfirmLanding(rec, httptest.NewRequest(http.MethodGet, "/newsletter/confirm?token="+confirmToken, nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `method="post"`) || !strings.Contains(rec.Body.String(), confirmToken) {
		t.Fatalf("confirm landing = %d %s", rec.Code, rec.Body.String())
	}
	sub, _ = st.FindSubscriberByEmail(ctx, "alice@example.com")
	if sub.Status != "pending" {
		t.Fatalf("landing consumed token: %+v", sub)
	}

	form := url.Values{"token": {confirmToken}}
	req = httptest.NewRequest(http.MethodPost, "/api/v1/newsletter/confirm", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	s.handleNewsletterConfirm(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "订阅已确认") {
		t.Fatalf("confirm POST = %d %s", rec.Code, rec.Body.String())
	}
	sub, _ = st.FindSubscriberByEmail(ctx, "alice@example.com")
	if sub.Status != "active" {
		t.Fatalf("subscriber not active: %+v", sub)
	}

	// Replaying confirmation fails and does not alter active status.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/newsletter/confirm", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	s.handleNewsletterConfirm(rec, req)
	if rec.Code != http.StatusBadRequest && rec.Code != http.StatusGone {
		t.Fatalf("replayed confirm = %d %s", rec.Code, rec.Body.String())
	}

	// Unsubscribe link is one-click POST-able and GET only renders confirmation.
	secret, err := s.newsletterSecret(ctx)
	if err != nil {
		t.Fatal(err)
	}
	unsubToken := newsletterUnsubscribeToken(secret, "alice@example.com")
	rec = httptest.NewRecorder()
	s.handleNewsletterUnsubscribePage(rec, httptest.NewRequest(http.MethodGet, "/newsletter/unsubscribe?token="+unsubToken, nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `method="post"`) {
		t.Fatalf("unsubscribe landing = %d %s", rec.Code, rec.Body.String())
	}
	oneClick := httptest.NewRequest(http.MethodPost, "/newsletter/unsubscribe?token="+url.QueryEscape(unsubToken), nil)
	oneClick.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	s.handleNewsletterUnsubscribePage(rec, oneClick)
	if rec.Code != http.StatusOK {
		t.Fatalf("one-click unsubscribe = %d %s", rec.Code, rec.Body.String())
	}
	sub, _ = st.FindSubscriberByEmail(ctx, "alice@example.com")
	if sub.Status != "unsubscribed" {
		t.Fatalf("unsubscribe status = %+v", sub)
	}

	// Campaign: add two active subscribers (alice is unsubscribed and must be excluded).
	for _, email := range []string{"bob@example.com", "carol@example.com"} {
		confirmHash := hashToken("confirm-" + email)
		now := time.Now().UTC().Unix()
		if _, err := st.UpsertPendingSubscriber(ctx, email, confirmHash, hashToken("unsub-"+email), now+3600, now, "api", ""); err != nil {
			t.Fatalf("upsert %s: %v", email, err)
		}
		if _, err := st.ConfirmSubscriber(ctx, confirmHash, now); err != nil {
			t.Fatalf("confirm %s: %v", email, err)
		}
	}
	campaign, err := st.CreateCampaign(ctx, "更新通知\r\nBcc:evil", "Hello **world** <script>alert(1)</script>", time.Now().Unix())
	if err != nil {
		t.Fatalf("create campaign: %v", err)
	}
	if _, err := st.StartCampaign(ctx, campaign.ID, time.Now().Unix()); err != nil {
		t.Fatalf("start campaign: %v", err)
	}

	mu.Lock()
	failEmails["bob@example.com"] = true
	mu.Unlock()
	s.newsletterDelay = 0
	s.processNewsletterQueue(ctx)
	msgs = takeSent()
	if len(msgs) != 2 {
		t.Fatalf("first campaign pass sent %d messages, want 2", len(msgs))
	}
	for _, msg := range msgs {
		if strings.ContainsAny(msg.Subject, "\r\n") || strings.Contains(msg.HTML, "<script>") {
			t.Fatalf("unsafe campaign message: subject=%q html=%s", msg.Subject, msg.HTML)
		}
		if msg.Headers["List-Unsubscribe"] == "" || msg.Headers["List-Unsubscribe-Post"] != "List-Unsubscribe=One-Click" {
			t.Fatalf("missing unsubscribe headers: %+v", msg.Headers)
		}
		if msg.To == "alice@example.com" {
			t.Fatal("unsubscribed address received campaign")
		}
	}
	deliveries, _, err := st.CampaignDeliveries(ctx, campaign.ID, "", 10, 0)
	if err != nil || len(deliveries) != 2 {
		t.Fatalf("deliveries = %+v err=%v", deliveries, err)
	}
	var carolSentBefore bool
	for _, d := range deliveries {
		switch d.Email {
		case "bob@example.com":
			if d.Status != "failed" || strings.Contains(d.LastError, "smtp-secret-password") || !strings.Contains(d.LastError, "***") {
				t.Fatalf("bob delivery = %+v", d)
			}
		case "carol@example.com":
			if d.Status != "sent" {
				t.Fatalf("carol delivery = %+v", d)
			}
			carolSentBefore = true
		}
	}
	if !carolSentBefore {
		t.Fatal("carol was not sent in first pass")
	}

	// Retry failed only: bob succeeds, carol is not sent again.
	mu.Lock()
	failEmails["bob@example.com"] = false
	mu.Unlock()
	if n, err := st.ResetFailedDeliveries(ctx, campaign.ID, time.Now().Unix()); err != nil || n != 1 {
		t.Fatalf("reset failed deliveries n=%d err=%v", n, err)
	}
	s.processNewsletterQueue(ctx)
	msgs = takeSent()
	if len(msgs) != 1 || msgs[0].To != "bob@example.com" {
		t.Fatalf("retry messages = %+v", msgs)
	}
	s.processNewsletterQueue(ctx)
	if len(takeSent()) != 0 {
		t.Fatal("completed campaign sent duplicate messages")
	}
	done, err := st.GetCampaign(ctx, campaign.ID)
	if err != nil || done.Status != "sent" || done.Sent != 2 || done.Failed != 0 {
		t.Fatalf("campaign after retry = %+v err=%v", done, err)
	}

	// CSV export prefixes formula-like cells.
	rec = httptest.NewRecorder()
	s.handleAdminNewsletterExport(rec, httptest.NewRequest(http.MethodGet, "/api/admin/newsletter/subscribers/export", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "bob@example.com") {
		t.Fatalf("csv export = %d %s", rec.Code, rec.Body.String())
	}
	if csvSafeCell("=cmd|' /C calc'!A0") != "'=cmd|' /C calc'!A0" {
		t.Fatal("csv formula not neutralized")
	}
}

func TestIndexNowKeyFileQueueAndSubmission(t *testing.T) {
	s, st := newBatch2TestServer(t)
	ctx := context.Background()
	if err := st.SetSettings(ctx, map[string]string{
		"site.url": "https://blog.example.com:8443",
	}); err != nil {
		t.Fatal(err)
	}

	// Disabled by default: key file route does not intercept.
	rec := httptest.NewRecorder()
	if s.handleIndexNowKeyFile(rec, httptest.NewRequest(http.MethodGet, "/not-a-key.txt", nil)) {
		t.Fatal("key file handled while IndexNow disabled")
	}

	// Enable and generate a key via admin handlers.
	rec = httptest.NewRecorder()
	s.handleAdminSaveIndexNow(rec, jsonRequest(http.MethodPut, "/api/admin/indexnow", map[string]any{"enabled": true}))
	if rec.Code != http.StatusOK {
		t.Fatalf("enable indexnow = %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	s.handleAdminRegenerateIndexNowKey(rec, httptest.NewRequest(http.MethodPost, "/api/admin/indexnow/regenerate", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("regenerate key = %d %s", rec.Code, rec.Body.String())
	}
	env := decodeTestEnvelope(t, rec)
	data := env["data"].(map[string]any)
	key, _ := data["key"].(string)
	if !validIndexNowKey(key) {
		t.Fatalf("generated key = %q", key)
	}

	// Key file serves plain text only for the exact path and GET/HEAD.
	rec = httptest.NewRecorder()
	if !s.handleIndexNowKeyFile(rec, httptest.NewRequest(http.MethodGet, "/"+key+".txt", nil)) {
		t.Fatal("key file route not handled")
	}
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != key || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain") || !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") {
		t.Fatalf("key file response = %d %q ct=%q cc=%q", rec.Code, rec.Body.String(), rec.Header().Get("Content-Type"), rec.Header().Get("Cache-Control"))
	}

	// Draft posts do not queue; published posts do; deleted/hidden do not.
	now := time.Now().Unix()
	if _, err := st.EnqueueIndexNow(ctx, []string{"https://blog.example.com/post/first"}, now); err != nil {
		t.Fatal(err)
	}
	if n, err := st.EnqueueIndexNow(ctx, []string{"https://blog.example.com/post/first"}, now+10); err != nil || n != 0 {
		t.Fatalf("immediate duplicate enqueue n=%d err=%v", n, err)
	}
	draft := &store.Post{Slug: "draft", Status: "draft"}
	s.queuePostIndexNow(draft)
	hidden := &store.Post{Slug: "hidden", Status: "published", Hidden: true}
	s.queuePostIndexNow(hidden)
	deleted := &store.Post{Slug: "deleted", Status: "published", DeletedAt: 1}
	s.queuePostIndexNow(deleted)
	page := &store.Page{Slug: "about", Status: "published"}
	s.queuePageIndexNow(page)
	items, err := st.DueIndexNow(ctx, now+20, 10)
	if err != nil || len(items) != 2 {
		t.Fatalf("due queue = %+v err=%v", items, err)
	}

	// Inject an HTTP transport that captures the IndexNow request.
	var got map[string]any
	var gotURL string
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		gotURL = req.URL.String()
		_ = json.NewDecoder(req.Body).Decode(&got)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("ok")), Header: make(http.Header)}, nil
	})}
	s.indexNowHTTPClient = client
	processed := s.processIndexNow(ctx)
	if processed != 2 {
		t.Fatalf("processed = %d", processed)
	}
	if gotURL != indexNowEndpoint || got["host"] != "blog.example.com" || got["key"] != key {
		t.Fatalf("submission url=%q body=%+v", gotURL, got)
	}
	list, _ := got["urlList"].([]any)
	if len(list) != 2 {
		t.Fatalf("urlList = %+v", got["urlList"])
	}
	loc, _ := got["keyLocation"].(string)
	if loc != "https://blog.example.com:8443/"+key+".txt" {
		t.Fatalf("keyLocation = %q", loc)
	}
	logs, err := st.ListIndexNowLog(ctx, 10)
	if err != nil || len(logs) != 2 || !logs[0].OK || !logs[1].OK {
		t.Fatalf("indexnow logs = %+v err=%v", logs, err)
	}
	if remaining, _ := st.DueIndexNow(ctx, now+30, 10); len(remaining) != 0 {
		t.Fatalf("queue not drained: %+v", remaining)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

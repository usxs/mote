package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/usxs/mote/internal/store"
)

func TestActiveCaptchaTypeAndMeta(t *testing.T) {
	mathCfg := defaultSiteConfig().normalized()
	mathCfg.CommentsCaptchaType = "turnstile"
	if got := mathCfg.activeCaptchaType(); got != "math" {
		t.Fatalf("turnstile without keys activeCaptchaType() = %q, want math", got)
	}
	if kind, sitekey := mathCfg.captchaMeta(); kind != "math" || sitekey != "" {
		t.Fatalf("turnstile without keys captchaMeta() = %q/%q", kind, sitekey)
	}

	partial := mathCfg
	partial.TurnstileSiteKey = "site-key"
	if got := partial.activeCaptchaType(); got != "math" {
		t.Fatalf("turnstile with only site key = %q, want math", got)
	}

	full := mathCfg
	full.TurnstileSiteKey = "0x4AAAAAAtest-sitekey"
	full.TurnstileSecretKey = "test-secret"
	if got := full.activeCaptchaType(); got != "turnstile" {
		t.Fatalf("configured turnstile activeCaptchaType() = %q, want turnstile", got)
	}
	if kind, sitekey := full.captchaMeta(); kind != "turnstile" || sitekey != "0x4AAAAAAtest-sitekey" {
		t.Fatalf("configured turnstile captchaMeta() = %q/%q", kind, sitekey)
	}

	other := full
	other.CommentsCaptchaType = "numeric"
	if kind, sitekey := other.captchaMeta(); kind != "numeric" || sitekey != "" {
		t.Fatalf("numeric captchaMeta() = %q/%q", kind, sitekey)
	}
}

func TestTurnstileSettingsValidation(t *testing.T) {
	valid := defaultSiteConfig().normalized()
	valid.CommentsCaptchaType = "turnstile"
	if err := valid.Validate(); err == nil || !strings.Contains(err.Error(), "Site Key") {
		t.Fatalf("turnstile without keys Validate() = %v, want missing keys error", err)
	}

	valid.TurnstileSiteKey = "0x4AAAAAAtest-sitekey"
	valid.TurnstileSecretKey = "0x4AAAAAAtest_secret-key"
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid turnstile settings Validate() = %v", err)
	}

	badSite := valid
	badSite.TurnstileSiteKey = "bad key!"
	if err := badSite.Validate(); err == nil || !strings.Contains(err.Error(), "Site Key") {
		t.Fatalf("invalid site key Validate() = %v, want format error", err)
	}
	badSecret := valid
	badSecret.TurnstileSecretKey = "bad<secret>"
	if err := badSecret.Validate(); err == nil || !strings.Contains(err.Error(), "Secret Key") {
		t.Fatalf("invalid secret key Validate() = %v, want format error", err)
	}
	tooLong := valid
	tooLong.TurnstileSecretKey = strings.Repeat("a", 201)
	if err := tooLong.Validate(); err == nil || !strings.Contains(err.Error(), "200") {
		t.Fatalf("oversized secret key Validate() = %v, want length error", err)
	}
}

func TestVerifyTurnstileToken(t *testing.T) {
	oldURL, oldClient := turnstileVerifyURL, turnstileHTTPClient
	t.Cleanup(func() {
		turnstileVerifyURL, turnstileHTTPClient = oldURL, oldClient
	})

	var gotSecret, gotResponse, gotMethod string
	requests := 0
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		gotMethod = r.Method
		if err := r.ParseForm(); err != nil {
			t.Errorf("ParseForm: %v", err)
		}
		gotSecret = r.PostForm.Get("secret")
		gotResponse = r.PostForm.Get("response")
		w.Header().Set("Content-Type", "application/json")
		switch gotResponse {
		case "pass":
			_, _ = w.Write([]byte(`{"success":true}`))
		case "fail":
			_, _ = w.Write([]byte(`{"success":false,"error-codes":["invalid-input-response"]}`))
		case "bad-json":
			_, _ = w.Write([]byte(`not json`))
		default:
			http.Error(w, "upstream down", http.StatusBadGateway)
		}
	}))
	defer stub.Close()
	turnstileVerifyURL = stub.URL
	turnstileHTTPClient = stub.Client()

	if ok, err := verifyTurnstileToken(context.Background(), "secret-key", "pass"); err != nil || !ok {
		t.Fatalf("pass token = %v, %v; want true, nil", ok, err)
	}
	if gotMethod != http.MethodPost || gotSecret != "secret-key" || gotResponse != "pass" {
		t.Fatalf("siteverify request method=%q secret=%q response=%q", gotMethod, gotSecret, gotResponse)
	}
	if ok, err := verifyTurnstileToken(context.Background(), "secret-key", "fail"); err != nil || ok {
		t.Fatalf("fail token = %v, %v; want false, nil", ok, err)
	}
	if ok, err := verifyTurnstileToken(context.Background(), "secret-key", "bad-json"); err == nil || ok {
		t.Fatalf("bad JSON token = %v, %v; want false, error", ok, err)
	}
	if ok, err := verifyTurnstileToken(context.Background(), "secret-key", "server-error"); err == nil || ok {
		t.Fatalf("HTTP 502 token = %v, %v; want false, error", ok, err)
	}

	before := requests
	for _, token := range []string{"", "  ", strings.Repeat("x", 4097)} {
		if ok, err := verifyTurnstileToken(context.Background(), "secret-key", token); err != nil || ok {
			t.Fatalf("token len %d = %v, %v; want false, nil without request", len(token), ok, err)
		}
	}
	if ok, err := verifyTurnstileToken(context.Background(), "", "pass"); err != nil || ok {
		t.Fatalf("empty secret = %v, %v; want false, nil", ok, err)
	}
	if requests != before {
		t.Fatalf("invalid input made %d upstream request(s), want 0", requests-before)
	}
}

func TestVerifyTurnstileTokenRejectsOversizedResponse(t *testing.T) {
	oldURL, oldClient := turnstileVerifyURL, turnstileHTTPClient
	t.Cleanup(func() {
		turnstileVerifyURL, turnstileHTTPClient = oldURL, oldClient
	})
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success":     true,
			"error-codes": []string{strings.Repeat("a", 70<<10)},
		})
	}))
	defer stub.Close()
	turnstileVerifyURL = stub.URL
	turnstileHTTPClient = stub.Client()
	if ok, err := verifyTurnstileToken(context.Background(), "secret-key", "pass"); err == nil {
		t.Fatalf("oversized response = %v, %v; want decode error", ok, err)
	}
}

func TestPublicCommentsTurnstileFlow(t *testing.T) {
	oldURL, oldClient := turnstileVerifyURL, turnstileHTTPClient
	t.Cleanup(func() {
		turnstileVerifyURL, turnstileHTTPClient = oldURL, oldClient
	})
	var seenSecret, seenToken string
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		seenSecret = r.PostForm.Get("secret")
		seenToken = r.PostForm.Get("response")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer stub.Close()
	turnstileVerifyURL = stub.URL
	turnstileHTTPClient = stub.Client()

	s, st := newBatch2TestServer(t)
	ctx := context.Background()
	// Site settings required by the public site payload.
	if err := st.SetSettings(ctx, map[string]string{
		"site.title":                 "Mote Test",
		"site.url":                   "https://blog.example.com",
		"site.comments_enabled":      "true",
		"site.comments_captcha":      "true",
		"site.comments_captcha_type": "turnstile",
		"site.turnstile_site_key":    "0x4AAAAAAtest-sitekey",
		"site.turnstile_secret_key":  "test-turnstile-secret",
	}); err != nil {
		t.Fatalf("set settings: %v", err)
	}
	allow := true
	if _, err := st.CreatePost(ctx, store.PostInput{
		Slug: "hello-turnstile", Title: "Hello Turnstile", Content: "Body",
		Status: "published", AllowComments: &allow,
	}); err != nil {
		t.Fatalf("create post: %v", err)
	}

	// List endpoint exposes the public site key (never the secret) and active type.
	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/posts/hello-turnstile/comments", nil)
	getReq.SetPathValue("slug", "hello-turnstile")
	getRec := httptest.NewRecorder()
	s.handlePublicComments(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("list comments: %d %s", getRec.Code, getRec.Body.String())
	}
	body := getRec.Body.String()
	for _, want := range []string{`"captcha_enabled":true`, `"captcha_type":"turnstile"`, `"captcha_sitekey":"0x4AAAAAAtest-sitekey"`} {
		if !strings.Contains(body, want) {
			t.Errorf("list meta missing %s: %s", want, body)
		}
	}
	if strings.Contains(body, "test-turnstile-secret") {
		t.Fatalf("list response leaked the Turnstile secret: %s", body)
	}

	// Empty token is rejected locally without calling Cloudflare.
	postComment := func(token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/posts/hello-turnstile/comments",
			strings.NewReader(`{"name":"Alice","content":"hello turnstile","captcha_token":"`+token+`"}`))
		req.Header.Set("Content-Type", "application/json")
		req.SetPathValue("slug", "hello-turnstile")
		rec := httptest.NewRecorder()
		s.handlePublicCommentCreate(rec, req)
		return rec
	}
	if rec := postComment(""); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid_captcha") {
		t.Fatalf("empty token comment: %d %s", rec.Code, rec.Body.String())
	}
	if seenToken != "" {
		t.Fatalf("empty token reached siteverify with %q", seenToken)
	}

	if rec := postComment("valid-token"); rec.Code != http.StatusCreated {
		t.Fatalf("valid token comment: %d %s", rec.Code, rec.Body.String())
	}
	if seenSecret != "test-turnstile-secret" || seenToken != "valid-token" {
		t.Fatalf("siteverify saw secret=%q token=%q", seenSecret, seenToken)
	}

	// Without both keys the active mode falls back to math so comments stay usable.
	if err := st.SetSettings(ctx, map[string]string{"site.turnstile_secret_key": ""}); err != nil {
		t.Fatalf("clear secret: %v", err)
	}
	getRec = httptest.NewRecorder()
	s.handlePublicComments(getRec, getReq)
	body = getRec.Body.String()
	if !strings.Contains(body, `"captcha_type":"math"`) || strings.Contains(body, `"captcha_sitekey"`) {
		t.Fatalf("fallback list meta = %s", body)
	}
}

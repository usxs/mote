package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSignExact(t *testing.T) {
	body := []byte(`{"hello":"世界"}`)
	got := Sign("my-secret", 1700000000, body)
	want := "sha256=161328e15048533edae7a162531eaaa0552fa977aba37335faef51e863291874"
	if got != want {
		t.Fatalf("Sign = %q, want %q", got, want)
	}
}

func TestSignEmptySecret(t *testing.T) {
	body := []byte(`{"a":1}`)
	mac := hmac.New(sha256.New, []byte(""))
	mac.Write([]byte("42."))
	mac.Write(body)
	want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if got := Sign("", 42, body); got != want {
		t.Fatalf("Sign with empty secret = %q, want %q", got, want)
	}
}

func TestBuildPayloadGeneric(t *testing.T) {
	sub := Subscription{
		Platform: PlatformGeneric,
		URL:      "https://example.com/hook?token=keep",
		Secret:   "generic-secret",
	}
	data := map[string]any{"post_id": float64(7), "title": "hello"}
	method, body, headers, err := BuildPayload(sub, "post.published", 1700000000, data, "1.2.3")
	if err != nil {
		t.Fatalf("BuildPayload error: %v", err)
	}
	if method != http.MethodPost {
		t.Fatalf("method = %q, want POST", method)
	}
	if got := headers.Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q", got)
	}
	if got := headers.Get("User-Agent"); got != "Mote/1.2.3" {
		t.Fatalf("User-Agent = %q", got)
	}
	if got := headers.Get("X-Mote-Event"); got != "post.published" {
		t.Fatalf("X-Mote-Event = %q", got)
	}
	if got := headers.Get("X-Mote-Timestamp"); got != "1700000000" {
		t.Fatalf("X-Mote-Timestamp = %q", got)
	}
	if got, want := headers.Get("X-Mote-Signature"), Sign("generic-secret", 1700000000, body); got != want {
		t.Fatalf("X-Mote-Signature = %q, want %q", got, want)
	}

	var decoded struct {
		Event     string         `json:"event"`
		Timestamp int64          `json:"timestamp"`
		Data      map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if decoded.Event != "post.published" || decoded.Timestamp != 1700000000 {
		t.Fatalf("unexpected body envelope: %+v", decoded)
	}
	if decoded.Data["title"] != "hello" || decoded.Data["post_id"] != float64(7) {
		t.Fatalf("unexpected data: %+v", decoded.Data)
	}
}

func TestBuildPayloadGenericEmptySecretStillSigns(t *testing.T) {
	sub := Subscription{Platform: PlatformGeneric, URL: "https://example.com/hook"}
	_, body, headers, err := BuildPayload(sub, "test", 123, nil, "v1")
	if err != nil {
		t.Fatalf("BuildPayload error: %v", err)
	}
	if got, want := headers.Get("X-Mote-Signature"), Sign("", 123, body); got != want {
		t.Fatalf("signature = %q, want %q", got, want)
	}
}

func TestBuildPayloadGenericErrors(t *testing.T) {
	if _, _, _, err := BuildPayload(Subscription{Platform: PlatformGeneric}, "e", 1, nil, "v"); err == nil {
		t.Fatal("expected error for empty URL")
	}
	sub := Subscription{Platform: PlatformGeneric, URL: "ftp://example.com/hook"}
	if _, _, _, err := BuildPayload(sub, "e", 1, nil, "v"); err == nil {
		t.Fatal("expected error for non-http URL")
	}
	sub = Subscription{Platform: PlatformGeneric, URL: "https://example.com/hook"}
	if _, _, _, err := BuildPayload(sub, "e", 1, make(chan int), "v"); err == nil {
		t.Fatal("expected error for unmarshalable data")
	}
}

func TestBuildPayloadWeCom(t *testing.T) {
	sub := Subscription{Platform: PlatformWeCom, URL: "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=k"}
	method, body, headers, err := BuildPayload(sub, "comment.created", 1700000000, map[string]any{"id": 5}, "2.0.0")
	if err != nil {
		t.Fatalf("BuildPayload error: %v", err)
	}
	if method != http.MethodPost {
		t.Fatalf("method = %q", method)
	}
	if headers.Get("Content-Type") != "application/json" {
		t.Fatalf("Content-Type = %q", headers.Get("Content-Type"))
	}
	var decoded struct {
		MsgType  string `json:"msgtype"`
		Markdown struct {
			Content string `json:"content"`
		} `json:"markdown"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if decoded.MsgType != "markdown" {
		t.Fatalf("msgtype = %q", decoded.MsgType)
	}
	if !strings.Contains(decoded.Markdown.Content, "comment.created") || !strings.Contains(decoded.Markdown.Content, `"id": 5`) {
		t.Fatalf("unexpected markdown content: %q", decoded.Markdown.Content)
	}

	// Large multi-byte content must be cut on a rune boundary within 4096 bytes.
	longSub := sub
	longSub.Platform = PlatformWeCom
	_, raw, _, err := BuildPayload(longSub, "comment.created", 1, map[string]any{"text": strings.Repeat("你好世界", 1000)}, "2.0.0")
	if err != nil {
		t.Fatalf("BuildPayload long error: %v", err)
	}
	var long struct {
		Markdown struct {
			Content string `json:"content"`
		} `json:"markdown"`
	}
	if err := json.Unmarshal(raw, &long); err != nil {
		t.Fatalf("decode long body: %v", err)
	}
	if len(long.Markdown.Content) > 4096 {
		t.Fatalf("content length = %d, want <= 4096", len(long.Markdown.Content))
	}
	if !utf8.ValidString(long.Markdown.Content) {
		t.Fatal("truncated content is not valid UTF-8")
	}
	if len(long.Markdown.Content) < 4090 {
		t.Fatalf("content was truncated too aggressively: %d", len(long.Markdown.Content))
	}
}

func TestBuildPayloadDingTalk(t *testing.T) {
	sub := Subscription{
		Platform: PlatformDingTalk,
		URL:      "https://oapi.dingtalk.com/robot/send?access_token=access123",
		Secret:   "ding-secret",
		Keyword:  "mote",
	}
	method, endpoint, body, _, err := buildPayload(sub, "post.updated", 1700000000, map[string]any{"id": 9}, "3.0.0")
	if err != nil {
		t.Fatalf("buildPayload error: %v", err)
	}
	if method != http.MethodPost {
		t.Fatalf("method = %q", method)
	}
	var decoded struct {
		MsgType  string `json:"msgtype"`
		Markdown struct {
			Title string `json:"title"`
			Text  string `json:"text"`
		} `json:"markdown"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if decoded.MsgType != "markdown" || decoded.Markdown.Title != "post.updated" {
		t.Fatalf("unexpected payload: %+v", decoded)
	}
	if !strings.HasPrefix(decoded.Markdown.Text, "mote\n") {
		t.Fatalf("keyword not prepended: %q", decoded.Markdown.Text[:min(30, len(decoded.Markdown.Text))])
	}
	if !strings.Contains(decoded.Markdown.Text, "post.updated") || !strings.Contains(decoded.Markdown.Text, `"id": 9`) {
		t.Fatalf("unexpected markdown text: %q", decoded.Markdown.Text)
	}

	u, err := url.Parse(endpoint)
	if err != nil {
		t.Fatalf("parse endpoint: %v", err)
	}
	q := u.Query()
	if q.Get("access_token") != "access123" {
		t.Fatalf("access_token = %q", q.Get("access_token"))
	}
	if q.Get("timestamp") != "1700000000000" {
		t.Fatalf("timestamp = %q", q.Get("timestamp"))
	}
	wantSign := "nqq88ibHb0KGsDlurqi82ts6x3l4frnYUqJn0JfHX9o="
	if q.Get("sign") != wantSign {
		t.Fatalf("sign = %q, want %q", q.Get("sign"), wantSign)
	}
	if !strings.Contains(u.RawQuery, "sign=") {
		t.Fatalf("raw query missing sign: %q", u.RawQuery)
	}

	// Without a secret the URL is untouched.
	noSecret := sub
	noSecret.Secret = ""
	_, ep, _, _, err := buildPayload(noSecret, "post.updated", 1700000000, nil, "3.0.0")
	if err != nil {
		t.Fatalf("buildPayload no secret error: %v", err)
	}
	if ep != sub.URL {
		t.Fatalf("endpoint = %q, want unchanged %q", ep, sub.URL)
	}

	// Without a keyword nothing is prepended and truncation stays UTF-8 safe.
	noKeyword := sub
	noKeyword.Keyword = ""
	_, _, raw, _, err := buildPayload(noKeyword, "e", 1, map[string]any{"text": strings.Repeat("测试", 2000)}, "3.0.0")
	if err != nil {
		t.Fatalf("buildPayload long error: %v", err)
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("decode long body: %v", err)
	}
	if len(decoded.Markdown.Text) > 4096 || !utf8.ValidString(decoded.Markdown.Text) {
		t.Fatalf("invalid truncation: len=%d valid=%v", len(decoded.Markdown.Text), utf8.ValidString(decoded.Markdown.Text))
	}
	if strings.HasPrefix(decoded.Markdown.Text, "mote\n") {
		t.Fatal("keyword unexpectedly prepended")
	}
}

func TestBuildPayloadFeishu(t *testing.T) {
	sub := Subscription{
		Platform: PlatformFeishu,
		URL:      "https://open.feishu.cn/open-apis/bot/v2/hook/abc",
		Secret:   "my-secret",
	}
	method, body, headers, err := BuildPayload(sub, "comment.created", 1700000000, map[string]any{"id": 3}, "1.0.0")
	if err != nil {
		t.Fatalf("BuildPayload error: %v", err)
	}
	if method != http.MethodPost || headers.Get("Content-Type") != "application/json" {
		t.Fatalf("method=%q content-type=%q", method, headers.Get("Content-Type"))
	}
	var decoded struct {
		MsgType string `json:"msg_type"`
		Content struct {
			Text string `json:"text"`
		} `json:"content"`
		Timestamp string `json:"timestamp"`
		Sign      string `json:"sign"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if decoded.MsgType != "text" {
		t.Fatalf("msg_type = %q", decoded.MsgType)
	}
	if !strings.Contains(decoded.Content.Text, "comment.created") || !strings.Contains(decoded.Content.Text, `"id": 3`) {
		t.Fatalf("unexpected text: %q", decoded.Content.Text)
	}
	if decoded.Timestamp != "1700000000" {
		t.Fatalf("timestamp = %q", decoded.Timestamp)
	}
	wantSign := "I3DorsRQAITp7wWwxm5u7O9Ca8T+zLwkNSN7C16z0yQ="
	if decoded.Sign != wantSign {
		t.Fatalf("sign = %q, want %q", decoded.Sign, wantSign)
	}

	// Without a secret there is no timestamp/sign field.
	noSecret := sub
	noSecret.Secret = ""
	_, raw, _, err := BuildPayload(noSecret, "e", 1700000000, map[string]any{"id": 3}, "1.0.0")
	if err != nil {
		t.Fatalf("BuildPayload no secret error: %v", err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatalf("decode no-secret body: %v", err)
	}
	if _, ok := fields["timestamp"]; ok {
		t.Fatal("timestamp present without secret")
	}
	if _, ok := fields["sign"]; ok {
		t.Fatal("sign present without secret")
	}

	// Truncation is UTF-8 safe and within 4096 bytes.
	_, raw, _, err = BuildPayload(sub, "e", 1, map[string]any{"text": strings.Repeat("飞书", 3000)}, "1.0.0")
	if err != nil {
		t.Fatalf("BuildPayload long error: %v", err)
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("decode long body: %v", err)
	}
	if len(decoded.Content.Text) > 4096 || !utf8.ValidString(decoded.Content.Text) {
		t.Fatalf("invalid truncation: len=%d valid=%v", len(decoded.Content.Text), utf8.ValidString(decoded.Content.Text))
	}
}

func TestBuildPayloadTelegram(t *testing.T) {
	sub := Subscription{
		Platform: PlatformTelegram,
		Token:    "12345:ABCdef",
		ChatID:   "-100123",
		URL:      "https://ignored.example/hook",
	}
	method, endpoint, body, headers, err := buildPayload(sub, "comment.created", 1700000000, map[string]any{"id": 1}, "1.0.0")
	if err != nil {
		t.Fatalf("buildPayload error: %v", err)
	}
	if method != http.MethodPost || headers.Get("Content-Type") != "application/json" {
		t.Fatalf("method=%q content-type=%q", method, headers.Get("Content-Type"))
	}
	if endpoint != "https://api.telegram.org/bot12345:ABCdef/sendMessage" {
		t.Fatalf("endpoint = %q", endpoint)
	}
	var decoded struct {
		ChatID                string `json:"chat_id"`
		Text                  string `json:"text"`
		DisableWebPagePreview bool   `json:"disable_web_page_preview"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if decoded.ChatID != "-100123" || !decoded.DisableWebPagePreview {
		t.Fatalf("unexpected body: %+v", decoded)
	}
	if !strings.Contains(decoded.Text, "comment.created") || !strings.Contains(decoded.Text, `"id": 1`) {
		t.Fatalf("unexpected text: %q", decoded.Text)
	}

	// UTF-8 safe truncation at 4096 bytes.
	_, _, longBody, _, err := buildPayload(sub, "e", 1, map[string]any{"text": strings.Repeat("消息", 3000)}, "1.0.0")
	if err != nil {
		t.Fatalf("buildPayload long error: %v", err)
	}
	if err := json.Unmarshal(longBody, &decoded); err != nil {
		t.Fatalf("decode long body: %v", err)
	}
	if len(decoded.Text) > 4096 || !utf8.ValidString(decoded.Text) {
		t.Fatalf("invalid truncation: len=%d valid=%v", len(decoded.Text), utf8.ValidString(decoded.Text))
	}

	// URL fallback when Token is empty.
	fallback := sub
	fallback.Token = ""
	fallback.URL = "https://tg-proxy.example/sendMessage"
	_, ep, _, _, err := buildPayload(fallback, "e", 1, nil, "1.0.0")
	if err != nil {
		t.Fatalf("fallback error: %v", err)
	}
	if ep != "https://tg-proxy.example/sendMessage" {
		t.Fatalf("fallback endpoint = %q", ep)
	}
	if _, _, _, _, err := buildPayload(fallback, "e", 1, map[string]any{"x": 1}, "1.0.0"); err != nil {
		t.Fatalf("fallback payload error: %v", err)
	}

	// Required fields.
	noChat := sub
	noChat.ChatID = ""
	if _, _, _, _, err := buildPayload(noChat, "e", 1, nil, "1.0.0"); err == nil {
		t.Fatal("expected error for missing chat id")
	}
	noToken := sub
	noToken.Token = ""
	noToken.URL = ""
	if _, _, _, _, err := buildPayload(noToken, "e", 1, nil, "1.0.0"); err == nil {
		t.Fatal("expected error for missing token")
	}
}

func TestBuildPayloadUnsupportedPlatformAndMissingURL(t *testing.T) {
	if _, _, _, err := BuildPayload(Subscription{Platform: "carrier-pigeon", URL: "https://example.com"}, "e", 1, nil, "v"); err == nil {
		t.Fatal("expected error for unknown platform")
	}
	for _, p := range []Platform{PlatformWeCom, PlatformDingTalk, PlatformFeishu} {
		if _, _, _, err := BuildPayload(Subscription{Platform: p}, "e", 1, nil, "v"); err == nil {
			t.Fatalf("expected error for missing URL on %s", p)
		}
	}
}

func TestMarkdownText(t *testing.T) {
	text := markdownText("comment.created", map[string]any{"id": 42, "author": "alice"})
	if !strings.Contains(text, "comment.created") {
		t.Fatalf("missing event: %q", text)
	}
	if !strings.Contains(text, "\"id\": 42") || !strings.Contains(text, "\"author\": \"alice\"") {
		t.Fatalf("missing pretty JSON: %q", text)
	}
}

func TestTruncateUTF8(t *testing.T) {
	s := strings.Repeat("你", 10) // 30 bytes
	got := truncateUTF8(s, 10)
	if len(got) > 10 || !utf8.ValidString(got) {
		t.Fatalf("bad truncation: len=%d valid=%v", len(got), utf8.ValidString(got))
	}
	if got != strings.Repeat("你", 3) {
		t.Fatalf("got %q", got)
	}
	if truncateUTF8("abc", 0) != "" || truncateUTF8("abc", 3) != "abc" {
		t.Fatal("unexpected boundary behavior")
	}
}

func TestDingTalkSignatureEscaping(t *testing.T) {
	// Sign may contain '+' or '/', which url.Values.Encode escapes.
	sub := Subscription{
		Platform: PlatformDingTalk,
		URL:      "https://example.com/robot/send",
		Secret:   "ding-secret",
	}
	_, endpoint, _, _, err := buildPayload(sub, "e", 1700000000, nil, "v")
	if err != nil {
		t.Fatalf("buildPayload error: %v", err)
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		t.Fatalf("parse endpoint: %v", err)
	}
	ts, _ := strconv.ParseInt(u.Query().Get("timestamp"), 10, 64)
	mac := hmac.New(sha256.New, []byte("ding-secret"))
	mac.Write([]byte(strconv.FormatInt(ts, 10) + "\nding-secret"))
	want := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	if u.Query().Get("sign") != want {
		t.Fatalf("sign mismatch: %q vs %q", u.Query().Get("sign"), want)
	}
}

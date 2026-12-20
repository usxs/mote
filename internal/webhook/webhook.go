// Package webhook builds and delivers outbound webhook notifications for
// generic endpoints and popular chat platforms.
package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Platform identifies a webhook provider.
type Platform string

const (
	PlatformGeneric  Platform = "generic"
	PlatformWeCom    Platform = "wecom"
	PlatformDingTalk Platform = "dingtalk"
	PlatformFeishu   Platform = "feishu"
	PlatformTelegram Platform = "telegram"
)

// Subscription describes a configured outbound webhook.
type Subscription struct {
	ID       int64
	Name     string
	Platform Platform
	URL      string
	Secret   string
	Token    string
	ChatID   string
	Keyword  string
	Events   []string
	Enabled  bool
}

const maxMessageBytes = 4096

// Sign computes the generic webhook signature:
// "sha256=" + hex(HMAC-SHA256(secret, "<timestamp>." + body)).
func Sign(secret string, timestamp int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.", timestamp)
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// BuildPayload renders the HTTP method, body and headers for a subscription
// and event. The endpoint URL is resolved by the sender (DingTalk appends
// signing query parameters and Telegram derives its endpoint from Token/ChatID).
func BuildPayload(sub Subscription, event string, timestamp int64, data any, appVersion string) (method string, body []byte, headers http.Header, err error) {
	method, _, body, headers, err = buildPayload(sub, event, timestamp, data, appVersion)
	return method, body, headers, err
}

func buildPayload(sub Subscription, event string, timestamp int64, data any, appVersion string) (method, endpoint string, body []byte, headers http.Header, err error) {
	defer func() {
		if err != nil {
			method, endpoint, body, headers = "", "", nil, nil
		}
	}()

	switch sub.Platform {
	case PlatformGeneric:
		endpoint, err = requireEndpoint(sub.URL)
		if err != nil {
			return "", "", nil, nil, err
		}
		raw, merr := json.Marshal(struct {
			Event     string `json:"event"`
			Timestamp int64  `json:"timestamp"`
			Data      any    `json:"data"`
		}{Event: event, Timestamp: timestamp, Data: data})
		if merr != nil {
			err = fmt.Errorf("encode generic webhook payload: %w", merr)
			return "", "", nil, nil, err
		}
		headers = baseHeaders(appVersion)
		headers.Set("X-Mote-Event", event)
		headers.Set("X-Mote-Timestamp", strconv.FormatInt(timestamp, 10))
		headers.Set("X-Mote-Signature", Sign(sub.Secret, timestamp, raw))
		return http.MethodPost, endpoint, raw, headers, nil

	case PlatformWeCom:
		endpoint, err = requireEndpoint(sub.URL)
		if err != nil {
			return "", "", nil, nil, err
		}
		raw, merr := json.Marshal(struct {
			MsgType  string `json:"msgtype"`
			Markdown struct {
				Content string `json:"content"`
			} `json:"markdown"`
		}{
			MsgType: "markdown",
			Markdown: struct {
				Content string `json:"content"`
			}{Content: truncateUTF8(markdownText(event, data), maxMessageBytes)},
		})
		if merr != nil {
			err = fmt.Errorf("encode wecom webhook payload: %w", merr)
			return "", "", nil, nil, err
		}
		return http.MethodPost, endpoint, raw, baseHeaders(appVersion), nil

	case PlatformDingTalk:
		endpoint, err = requireEndpoint(sub.URL)
		if err != nil {
			return "", "", nil, nil, err
		}
		text := markdownText(event, data)
		if kw := strings.TrimSpace(sub.Keyword); kw != "" {
			text = kw + "\n" + text
		}
		text = truncateUTF8(text, maxMessageBytes)
		title := event
		if title == "" {
			title = "Mote"
		}
		raw, merr := json.Marshal(struct {
			MsgType  string `json:"msgtype"`
			Markdown struct {
				Title string `json:"title"`
				Text  string `json:"text"`
			} `json:"markdown"`
		}{
			MsgType: "markdown",
			Markdown: struct {
				Title string `json:"title"`
				Text  string `json:"text"`
			}{Title: title, Text: text},
		})
		if merr != nil {
			err = fmt.Errorf("encode dingtalk webhook payload: %w", merr)
			return "", "", nil, nil, err
		}
		if sub.Secret != "" {
			endpoint, err = withDingTalkSignature(endpoint, sub.Secret, timestamp)
			if err != nil {
				return "", "", nil, nil, err
			}
		}
		return http.MethodPost, endpoint, raw, baseHeaders(appVersion), nil

	case PlatformFeishu:
		endpoint, err = requireEndpoint(sub.URL)
		if err != nil {
			return "", "", nil, nil, err
		}
		payload := struct {
			MsgType string `json:"msg_type"`
			Content struct {
				Text string `json:"text"`
			} `json:"content"`
			Timestamp string `json:"timestamp,omitempty"`
			Sign      string `json:"sign,omitempty"`
		}{MsgType: "text"}
		payload.Content.Text = truncateUTF8(markdownText(event, data), maxMessageBytes)
		if sub.Secret != "" {
			ts := strconv.FormatInt(timestamp, 10)
			payload.Timestamp = ts
			payload.Sign = feishuSign(sub.Secret, ts)
		}
		raw, merr := json.Marshal(payload)
		if merr != nil {
			err = fmt.Errorf("encode feishu webhook payload: %w", merr)
			return "", "", nil, nil, err
		}
		return http.MethodPost, endpoint, raw, baseHeaders(appVersion), nil

	case PlatformTelegram:
		chatID := strings.TrimSpace(sub.ChatID)
		if chatID == "" {
			err = errors.New("telegram chat id is required")
			return "", "", nil, nil, err
		}
		token := strings.TrimSpace(sub.Token)
		switch {
		case token != "":
			endpoint = "https://api.telegram.org/bot" + token + "/sendMessage"
		case strings.TrimSpace(sub.URL) != "":
			endpoint, err = requireEndpoint(sub.URL)
			if err != nil {
				return "", "", nil, nil, err
			}
		default:
			err = errors.New("telegram bot token is required")
			return "", "", nil, nil, err
		}
		if _, perr := parseEndpoint(endpoint); perr != nil {
			err = errors.New("invalid telegram endpoint")
			return "", "", nil, nil, err
		}
		payload := struct {
			ChatID                string `json:"chat_id"`
			Text                  string `json:"text"`
			DisableWebPagePreview bool   `json:"disable_web_page_preview"`
		}{
			ChatID:                chatID,
			Text:                  truncateUTF8(markdownText(event, data), maxMessageBytes),
			DisableWebPagePreview: true,
		}
		raw, merr := json.Marshal(payload)
		if merr != nil {
			err = fmt.Errorf("encode telegram payload: %w", merr)
			return "", "", nil, nil, err
		}
		return http.MethodPost, endpoint, raw, baseHeaders(appVersion), nil

	default:
		err = fmt.Errorf("unsupported webhook platform %q", sub.Platform)
		return "", "", nil, nil, err
	}
}

func baseHeaders(appVersion string) http.Header {
	h := make(http.Header)
	h.Set("Content-Type", "application/json")
	h.Set("User-Agent", "Mote/"+appVersion)
	return h
}

func parseEndpoint(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("webhook url is required")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("invalid webhook url")
	}
	return u, nil
}

func requireEndpoint(raw string) (string, error) {
	u, err := parseEndpoint(raw)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

func withDingTalkSignature(endpoint, secret string, timestamp int64) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", errors.New("invalid webhook url")
	}
	tsMillis := timestamp * 1000
	q := u.Query()
	q.Set("timestamp", strconv.FormatInt(tsMillis, 10))
	q.Set("sign", dingTalkSign(secret, tsMillis))
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func dingTalkSign(secret string, tsMillis int64) string {
	stringToSign := fmt.Sprintf("%d\n%s", tsMillis, secret)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(stringToSign))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func feishuSign(secret, timestamp string) string {
	stringToSign := timestamp + "\n" + secret
	mac := hmac.New(sha256.New, []byte(stringToSign))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func markdownText(event string, data any) string {
	var b strings.Builder
	title := event
	if title == "" {
		title = "event"
	}
	b.WriteString("### ")
	b.WriteString(title)
	b.WriteString("\n\n")
	if raw, err := json.MarshalIndent(data, "", "  "); err == nil {
		b.WriteString("```json\n")
		b.Write(raw)
		b.WriteString("\n```")
	} else {
		b.WriteString(fmt.Sprintf("%v", data))
	}
	return b.String()
}

// truncateUTF8 cuts s to at most maxBytes without splitting a UTF-8 rune.
func truncateUTF8(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	n := maxBytes
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

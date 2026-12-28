package notify

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"strings"
	"time"

	"github.com/usxs/mote/internal/safehttp"
)

// Message is a single HTML notification email.
type Message struct {
	To      string
	Subject string
	HTML    string
	Text    string
	// Headers carries optional extra headers such as List-Unsubscribe. Header
	// names and values are sanitized against CRLF injection.
	Headers map[string]string
}

// SendMail delivers one message using implicit TLS (usually 465) or STARTTLS
// (usually 587). Authentication is optional to support local relays.
func (c Config) SendMail(ctx context.Context, msg Message) error {
	c = c.Normalized()
	if !c.Enabled || c.SMTPHost == "" {
		return nil
	}
	to := strings.TrimSpace(msg.To)
	if to == "" {
		return errors.New("notification recipient is empty")
	}
	from := c.SMTPFrom
	if from == "" {
		from = c.SMTPUsername
	}
	if from == "" {
		return errors.New("SMTP sender is empty")
	}
	fromAddr := from
	if parsed, err := mailAddress(from); err == nil {
		fromAddr = parsed
	}
	toAddr := to
	if parsed, err := mailAddress(to); err == nil {
		toAddr = parsed
	}

	var (
		conn net.Conn
		err  error
	)
	addr := net.JoinHostPort(c.SMTPHost, fmt.Sprint(c.SMTPPort))
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	if c.SMTPTLS == "tls" {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, &tls.Config{
			ServerName: c.SMTPHost,
			MinVersion: tls.VersionTLS12,
		})
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("smtp dial: %w", err)
	}
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	client, err := smtp.NewClient(conn, c.SMTPHost)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("smtp hello: %w", err)
	}
	defer client.Close()

	if c.SMTPTLS == "starttls" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return errors.New("SMTP server does not advertise STARTTLS")
		}
		if err := client.StartTLS(&tls.Config{
			ServerName: c.SMTPHost,
			MinVersion: tls.VersionTLS12,
		}); err != nil {
			return fmt.Errorf("smtp starttls: %w", err)
		}
	}
	if c.SMTPUsername != "" || c.SMTPPassword != "" {
		auth := chooseAuth(c.SMTPUsername, c.SMTPPassword, c.SMTPHost, client)
		if auth != nil {
			if err := client.Auth(auth); err != nil {
				return fmt.Errorf("smtp auth: %w", err)
			}
		}
	}
	if err := client.Mail(fromAddr); err != nil {
		return fmt.Errorf("smtp mail from: %w", err)
	}
	if err := client.Rcpt(toAddr); err != nil {
		return fmt.Errorf("smtp rcpt to: %w", err)
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	if _, err := w.Write(buildMessage(fromAddr, toAddr, msg)); err != nil {
		_ = w.Close()
		return fmt.Errorf("smtp write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp close data: %w", err)
	}
	_ = client.Quit()
	return nil
}

func buildMessage(from, to string, msg Message) []byte {
	subject := mime.BEncoding.Encode("UTF-8", msg.Subject)
	text := msg.Text
	if text == "" {
		text = stripTags(msg.HTML)
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\n", from)
	fmt.Fprintf(&b, "To: %s\r\n", to)
	fmt.Fprintf(&b, "Subject: %s\r\n", subject)
	for name, value := range msg.Headers {
		name = sanitizeHeader(name)
		value = sanitizeHeader(value)
		if name == "" || value == "" {
			continue
		}
		switch strings.ToLower(name) {
		case "from", "to", "subject", "mime-version", "content-type", "content-transfer-encoding":
			continue
		}
		fmt.Fprintf(&b, "%s: %s\r\n", name, value)
	}
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
	b.WriteString("Content-Transfer-Encoding: base64\r\n")
	b.WriteString("\r\n")
	body := base64.StdEncoding.EncodeToString([]byte(msg.HTML))
	for len(body) > 76 {
		b.WriteString(body[:76])
		b.WriteString("\r\n")
		body = body[76:]
	}
	b.WriteString(body)
	b.WriteString("\r\n")
	return b.Bytes()
}

func sanitizeHeader(s string) string {
	s = strings.TrimSpace(s)
	return strings.NewReplacer("\r", "", "\n", "", "\x00", "").Replace(s)
}

// SMTPReady reports whether outgoing mail has enough configuration to be
// delivered. Callers such as the newsletter sender must check this instead of
// relying on SendMail's no-op behavior when disabled.
func SMTPReady(cfg Config) bool {
	cfg = cfg.Normalized()
	return cfg.Enabled && cfg.SMTPHost != "" && cfg.SMTPFrom != ""
}

func mailAddress(s string) (string, error) {
	parsed, err := mail.ParseAddress(s)
	if err != nil {
		return "", err
	}
	return parsed.Address, nil
}

func chooseAuth(username, password, host string, client *smtp.Client) smtp.Auth {
	if username == "" && password == "" {
		return nil
	}
	if ok, mechanisms := client.Extension("AUTH"); ok {
		for _, m := range strings.Fields(strings.ToUpper(mechanisms)) {
			if m == "LOGIN" {
				return &loginAuth{username: username, password: password}
			}
		}
	}
	return smtp.PlainAuth("", username, password, host)
}

// loginAuth implements the widely deployed AUTH LOGIN mechanism, which Go's
// standard library does not provide.
type loginAuth struct {
	username string
	password string
}

func (a *loginAuth) Start(*smtp.ServerInfo) (string, []byte, error) {
	return "LOGIN", nil, nil
}

func (a *loginAuth) Next(fromServer []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	prompt := strings.ToLower(string(fromServer))
	switch {
	case strings.Contains(prompt, "username"):
		return []byte(a.username), nil
	case strings.Contains(prompt, "password"):
		return []byte(a.password), nil
	default:
		return nil, fmt.Errorf("unexpected SMTP LOGIN prompt %q", fromServer)
	}
}

// BarkMessage is the payload accepted by Bark's /push endpoint.
type BarkMessage struct {
	DeviceKey string `json:"device_key"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	Group     string `json:"group,omitempty"`
	Level     string `json:"level,omitempty"`
	URL       string `json:"url,omitempty"`
	Icon      string `json:"icon,omitempty"`
	Sound     string `json:"sound,omitempty"`
	IsArchive int    `json:"isArchive,omitempty"`
}

// SendBark pushes a notification through a Bark-compatible server.
func (c Config) SendBark(ctx context.Context, title, body, url string) error {
	return c.SendBarkWith(ctx, title, body, url, "", "", "")
}

// SendBarkWith pushes a notification with optional per-message parameters. An
// empty group falls back to the configured default group.
func (c Config) SendBarkWith(ctx context.Context, title, body, url, group, icon, sound string) error {
	c = c.Normalized()
	if !c.Enabled || !c.BarkEnabled || c.BarkDeviceKey == "" {
		return nil
	}
	if strings.TrimSpace(group) == "" {
		group = c.BarkGroup
	}
	payload := BarkMessage{
		DeviceKey: c.BarkDeviceKey,
		Title:     title,
		Body:      body,
		Group:     group,
		Level:     "active",
		URL:       url,
		Icon:      strings.TrimSpace(icon),
		Sound:     strings.TrimSpace(sound),
		IsArchive: 1,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	endpoint := strings.TrimRight(c.BarkServer, "/") + "/push"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	client := safehttp.NewClient(safehttp.Options{
		AllowHTTP:     true,
		AllowPrivate:  true,
		AllowLoopback: true,
		Timeout:       12 * time.Second,
		MaxRedirects:  3,
		MaxBytes:      4 << 10,
	})
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("bark returned HTTP %d", resp.StatusCode)
	}
	return nil
}

func stripTags(s string) string {
	var b strings.Builder
	inTag := false
	for _, r := range s {
		switch r {
		case '<':
			inTag = true
		case '>':
			inTag = false
		default:
			if !inTag {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

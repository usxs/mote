// Package notify sends comment notifications over SMTP and Bark.
package notify

import (
	"errors"
	"net/mail"
	"strconv"
	"strings"
)

const (
	keyEnabled       = "notify.enabled"
	keySMTPHost      = "notify.smtp_host"
	keySMTPPort      = "notify.smtp_port"
	keySMTPUsername  = "notify.smtp_username"
	keySMTPPassword  = "notify.smtp_password"
	keySMTPFrom      = "notify.smtp_from"
	keySMTPTLS       = "notify.smtp_tls"
	keyAdminEmail    = "notify.admin_email"
	keyBarkEnabled   = "notify.bark_enabled"
	keyBarkServer    = "notify.bark_server"
	keyBarkDeviceKey = "notify.bark_device_key"
	keyBarkGroup     = "notify.bark_group"
)

// Config is the persistent notification configuration. Password and
// BarkDeviceKey are secrets and are never returned by the admin API.
type Config struct {
	Enabled            bool   `json:"enabled"`
	SMTPHost           string `json:"smtp_host"`
	SMTPPort           int    `json:"smtp_port"`
	SMTPUsername       string `json:"smtp_username"`
	SMTPPassword       string `json:"smtp_password,omitempty"`
	SMTPFrom           string `json:"smtp_from"`
	SMTPTLS            string `json:"smtp_tls"` // tls | starttls | none
	AdminEmail         string `json:"admin_email"`
	BarkEnabled        bool   `json:"bark_enabled"`
	BarkServer         string `json:"bark_server"`
	BarkDeviceKey      string `json:"bark_device_key,omitempty"`
	BarkGroup          string `json:"bark_group"`
	PasswordSet        bool   `json:"password_set,omitempty"`
	BarkKeySet         bool   `json:"bark_key_set,omitempty"`
	ClearSMTPPassword  bool   `json:"clear_smtp_password,omitempty"`
	ClearBarkDeviceKey bool   `json:"clear_bark_device_key,omitempty"`
}

// FromSettings reads notify.* keys. The getter is Store.Setting.
func FromSettings(get func(key, fallback string) string) Config {
	port, _ := strconv.Atoi(get(keySMTPPort, ""))
	c := Config{
		Enabled:       boolValue(get(keyEnabled, "")),
		SMTPHost:      strings.TrimSpace(get(keySMTPHost, "")),
		SMTPPort:      port,
		SMTPUsername:  strings.TrimSpace(get(keySMTPUsername, "")),
		SMTPPassword:  get(keySMTPPassword, ""),
		SMTPFrom:      strings.TrimSpace(get(keySMTPFrom, "")),
		SMTPTLS:       strings.ToLower(strings.TrimSpace(get(keySMTPTLS, ""))),
		AdminEmail:    strings.TrimSpace(get(keyAdminEmail, "")),
		BarkEnabled:   boolValue(get(keyBarkEnabled, "")),
		BarkServer:    strings.TrimSpace(get(keyBarkServer, "")),
		BarkDeviceKey: strings.TrimSpace(get(keyBarkDeviceKey, "")),
		BarkGroup:     strings.TrimSpace(get(keyBarkGroup, "")),
	}
	return c.Normalized()
}

// Normalized applies safe defaults and trims user input.
func (c Config) Normalized() Config {
	c.SMTPHost = strings.TrimSpace(c.SMTPHost)
	c.SMTPUsername = strings.TrimSpace(c.SMTPUsername)
	c.SMTPPassword = strings.TrimSpace(c.SMTPPassword)
	c.SMTPFrom = strings.TrimSpace(c.SMTPFrom)
	c.SMTPTLS = strings.ToLower(strings.TrimSpace(c.SMTPTLS))
	c.AdminEmail = strings.TrimSpace(c.AdminEmail)
	c.BarkServer = strings.TrimRight(strings.TrimSpace(c.BarkServer), "/")
	c.BarkDeviceKey = strings.TrimSpace(c.BarkDeviceKey)
	c.BarkGroup = strings.TrimSpace(c.BarkGroup)
	if c.SMTPPort == 0 {
		c.SMTPPort = 587
	}
	if c.SMTPTLS == "" {
		c.SMTPTLS = "starttls"
	}
	if c.SMTPFrom == "" && c.SMTPHost != "" {
		c.SMTPFrom = c.SMTPUsername
	}
	if c.BarkServer == "" {
		c.BarkServer = "https://api.day.app"
	}
	c.PasswordSet = c.SMTPPassword != ""
	c.BarkKeySet = c.BarkDeviceKey != ""
	return c
}

// Validate checks only enabled channels, so a disabled form can be saved
// incrementally.
func (c Config) Validate() error {
	if !c.Enabled {
		return nil
	}
	if c.SMTPHost == "" && !c.BarkEnabled {
		return errors.New("启用通知后至少需要配置 SMTP 或 Bark")
	}
	if c.SMTPHost != "" {
		if c.SMTPPort < 1 || c.SMTPPort > 65535 {
			return errors.New("SMTP 端口无效")
		}
		switch c.SMTPTLS {
		case "tls", "starttls", "none":
		default:
			return errors.New("SMTP 加密方式必须是 tls、starttls 或 none")
		}
		if c.SMTPFrom == "" {
			c.SMTPFrom = c.SMTPUsername
		}
		if _, err := mail.ParseAddress(c.SMTPFrom); err != nil {
			return errors.New("发件人邮箱格式不正确")
		}
	}
	if c.AdminEmail != "" {
		if _, err := mail.ParseAddress(c.AdminEmail); err != nil {
			return errors.New("站长邮箱格式不正确")
		}
	}
	if c.BarkEnabled && c.BarkDeviceKey == "" {
		return errors.New("启用 Bark 后需要填写 Device Key")
	}
	return nil
}

// Values serializes the configuration for Store.SetSettings.
func (c Config) Values() map[string]string {
	c = c.Normalized()
	return map[string]string{
		keyEnabled:       strconv.FormatBool(c.Enabled),
		keySMTPHost:      c.SMTPHost,
		keySMTPPort:      strconv.Itoa(c.SMTPPort),
		keySMTPUsername:  c.SMTPUsername,
		keySMTPPassword:  c.SMTPPassword,
		keySMTPFrom:      c.SMTPFrom,
		keySMTPTLS:       c.SMTPTLS,
		keyAdminEmail:    c.AdminEmail,
		keyBarkEnabled:   strconv.FormatBool(c.BarkEnabled),
		keyBarkServer:    c.BarkServer,
		keyBarkDeviceKey: c.BarkDeviceKey,
		keyBarkGroup:     c.BarkGroup,
	}
}

// Public removes secrets before the config is sent to the browser.
func (c Config) Public() Config {
	c.PasswordSet = c.SMTPPassword != ""
	c.BarkKeySet = c.BarkDeviceKey != ""
	c.ClearSMTPPassword = false
	c.ClearBarkDeviceKey = false
	c.SMTPPassword = ""
	c.BarkDeviceKey = ""
	return c
}

func boolValue(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

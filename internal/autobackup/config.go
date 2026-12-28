// Package autobackup implements scheduled local backups, optional uploads to
// WebDAV or S3-compatible storage, retention and failure notification.
package autobackup

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

const (
	ConfigKey = "backup.auto.config"
	StateKey  = "backup.auto.state"

	FrequencyInterval = "interval"
	FrequencyDaily    = "daily"
	FrequencyWeekly   = "weekly"

	RemoteOff    = "off"
	RemoteWebDAV = "webdav"
	RemoteS3     = "s3"

	DefaultTimezone       = "Asia/Shanghai"
	DefaultWebDAVDir      = "/mote-backups"
	DefaultS3Region       = "us-east-1"
	DefaultS3Prefix       = "mote-backups/"
	DefaultKeep           = 7
	DefaultIntervalHours  = 24
	DefaultDailyTime      = "03:00"
	DefaultWeeklyDay      = 7 // Sunday
	DefaultWeeklyTime     = "03:00"
	MinIntervalHours      = 1
	MaxIntervalHours      = 168
	MaxKeep               = 100
	connectionTestTimeout = 20 * time.Second
)

// Config is the persisted automatic backup configuration. Secrets live only in
// this persisted form; Public strips them for API responses.
type Config struct {
	Enabled         bool         `json:"enabled"`
	Frequency       string       `json:"frequency"`
	IntervalHours   int          `json:"interval_hours"`
	DailyTime       string       `json:"daily_time"`
	WeeklyDay       int          `json:"weekly_day"`
	WeeklyTime      string       `json:"weekly_time"`
	Keep            int          `json:"keep"`
	Remote          RemoteConfig `json:"remote"`
	NotifyOnFailure bool         `json:"notify_on_failure"`
}

type RemoteConfig struct {
	Type   string       `json:"type"`
	WebDAV WebDAVConfig `json:"webdav"`
	S3     S3Config     `json:"s3"`
}

type WebDAVConfig struct {
	URL           string `json:"url"`
	Directory     string `json:"directory"`
	Username      string `json:"username"`
	Password      string `json:"password,omitempty"`
	PasswordSet   bool   `json:"password_set,omitempty"`
	ClearPassword bool   `json:"clear_password,omitempty"`
}

type S3Config struct {
	Endpoint          string `json:"endpoint"`
	Region            string `json:"region"`
	Bucket            string `json:"bucket"`
	Prefix            string `json:"prefix"`
	AccessKey         string `json:"access_key"`
	SecretKey         string `json:"secret_key,omitempty"`
	SecretKeySet      bool   `json:"secret_key_set,omitempty"`
	ClearSecretKey    bool   `json:"clear_secret_key,omitempty"`
	SessionToken      string `json:"session_token,omitempty"`
	SessionTokenSet   bool   `json:"session_token_set,omitempty"`
	ClearSessionToken bool   `json:"clear_session_token,omitempty"`
	PathStyle         *bool  `json:"path_style"`
}

func boolPtr(v bool) *bool { return &v }

// DefaultConfig returns the documented defaults.
func DefaultConfig() Config {
	return Config{
		Enabled:         false,
		Frequency:       FrequencyInterval,
		IntervalHours:   DefaultIntervalHours,
		DailyTime:       DefaultDailyTime,
		WeeklyDay:       DefaultWeeklyDay,
		WeeklyTime:      DefaultWeeklyTime,
		Keep:            DefaultKeep,
		NotifyOnFailure: false,
		Remote: RemoteConfig{
			Type: RemoteOff,
			WebDAV: WebDAVConfig{
				Directory: DefaultWebDAVDir,
			},
			S3: S3Config{
				Region:    DefaultS3Region,
				Prefix:    DefaultS3Prefix,
				PathStyle: boolPtr(true),
			},
		},
	}
}

// ParseConfig decodes stored JSON over the defaults and falls back to the
// defaults when the stored value is corrupt. Callers that need to report the
// corruption should use ParseConfigStrict.
func ParseConfig(raw string) Config {
	cfg, _ := ParseConfigStrict(raw)
	return cfg
}

// ParseConfigStrict decodes stored JSON over the defaults and reports a corrupt
// stored configuration instead of silently treating it as defaults.
func ParseConfigStrict(raw string) (Config, error) {
	cfg := DefaultConfig()
	if strings.TrimSpace(raw) != "" {
		if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
			return DefaultConfig(), fmt.Errorf("自动备份配置格式错误：%w", err)
		}
	}
	fillDefaults(&cfg)
	return cfg, nil
}

func fillDefaults(cfg *Config) {
	if cfg.Frequency == "" {
		cfg.Frequency = FrequencyInterval
	}
	if cfg.IntervalHours == 0 {
		cfg.IntervalHours = DefaultIntervalHours
	}
	if cfg.DailyTime == "" {
		cfg.DailyTime = DefaultDailyTime
	}
	if cfg.WeeklyDay == 0 {
		cfg.WeeklyDay = DefaultWeeklyDay
	}
	if cfg.WeeklyTime == "" {
		cfg.WeeklyTime = DefaultWeeklyTime
	}
	if cfg.Remote.Type == "" {
		cfg.Remote.Type = RemoteOff
	}
	if strings.TrimSpace(cfg.Remote.WebDAV.Directory) == "" {
		cfg.Remote.WebDAV.Directory = DefaultWebDAVDir
	}
	if cfg.Remote.S3.Region == "" {
		cfg.Remote.S3.Region = DefaultS3Region
	}
	if cfg.Remote.S3.Prefix == "" {
		cfg.Remote.S3.Prefix = DefaultS3Prefix
	}
	if cfg.Remote.S3.PathStyle == nil {
		cfg.Remote.S3.PathStyle = boolPtr(true)
	}
}

// Public returns a copy with all secrets removed and set flags populated.
func (c Config) Public() Config {
	out := c
	out.Remote.WebDAV.Password = ""
	out.Remote.WebDAV.PasswordSet = c.Remote.WebDAV.Password != ""
	out.Remote.WebDAV.ClearPassword = false
	out.Remote.S3.SecretKey = ""
	out.Remote.S3.SecretKeySet = c.Remote.S3.SecretKey != ""
	out.Remote.S3.ClearSecretKey = false
	out.Remote.S3.SessionToken = ""
	out.Remote.S3.SessionTokenSet = c.Remote.S3.SessionToken != ""
	out.Remote.S3.ClearSessionToken = false
	return out
}

func (s S3Config) UsePathStyle() bool {
	return s.PathStyle == nil || *s.PathStyle
}

func (c Config) S3PathStyle() bool {
	return c.Remote.S3.UsePathStyle()
}

// NormalizeConfig validates in and carries over stored secrets when the
// incoming secret fields are left empty.
func NormalizeConfig(in, current Config) (Config, error) {
	cfg := in
	cfg.Frequency = strings.TrimSpace(cfg.Frequency)
	cfg.DailyTime = strings.TrimSpace(cfg.DailyTime)
	cfg.WeeklyTime = strings.TrimSpace(cfg.WeeklyTime)
	cfg.Remote.Type = strings.ToLower(strings.TrimSpace(cfg.Remote.Type))
	if cfg.Frequency == "" {
		cfg.Frequency = FrequencyInterval
	}
	if cfg.Remote.Type == "" {
		cfg.Remote.Type = RemoteOff
	}
	if cfg.Keep < 0 || cfg.Keep > MaxKeep {
		return Config{}, fmt.Errorf("保留份数必须在 0 到 %d 之间（0 表示不自动清理）", MaxKeep)
	}
	switch cfg.Frequency {
	case FrequencyInterval:
		if cfg.IntervalHours < MinIntervalHours || cfg.IntervalHours > MaxIntervalHours {
			return Config{}, fmt.Errorf("间隔小时数必须在 %d 到 %d 之间", MinIntervalHours, MaxIntervalHours)
		}
	case FrequencyDaily:
		if _, _, err := parseClock(cfg.DailyTime); err != nil {
			return Config{}, fmt.Errorf("每日备份时间无效：%v", err)
		}
	case FrequencyWeekly:
		if cfg.WeeklyDay < 1 || cfg.WeeklyDay > 7 {
			return Config{}, errors.New("每周备份的星期必须在周一到周日之间")
		}
		if _, _, err := parseClock(cfg.WeeklyTime); err != nil {
			return Config{}, fmt.Errorf("每周备份时间无效：%v", err)
		}
	default:
		return Config{}, errors.New("备份频率无效")
	}

	// WebDAV fields are always normalized so switching back preserves them.
	cfg.Remote.WebDAV.URL = strings.TrimSpace(cfg.Remote.WebDAV.URL)
	cfg.Remote.WebDAV.Directory = strings.TrimSpace(cfg.Remote.WebDAV.Directory)
	cfg.Remote.WebDAV.Username = strings.TrimSpace(cfg.Remote.WebDAV.Username)
	if cfg.Remote.WebDAV.Directory == "" {
		cfg.Remote.WebDAV.Directory = DefaultWebDAVDir
	}
	dir, err := normalizeWebDAVDir(cfg.Remote.WebDAV.Directory)
	if err != nil {
		return Config{}, err
	}
	cfg.Remote.WebDAV.Directory = dir
	if cfg.Remote.WebDAV.ClearPassword {
		cfg.Remote.WebDAV.Password = ""
	} else if cfg.Remote.WebDAV.Password == "" {
		cfg.Remote.WebDAV.Password = current.Remote.WebDAV.Password
	}
	cfg.Remote.WebDAV.ClearPassword = false
	cfg.Remote.WebDAV.PasswordSet = false

	// S3 fields.
	cfg.Remote.S3.Endpoint = strings.TrimRight(strings.TrimSpace(cfg.Remote.S3.Endpoint), "/")
	cfg.Remote.S3.Region = strings.TrimSpace(cfg.Remote.S3.Region)
	if cfg.Remote.S3.Region == "" {
		cfg.Remote.S3.Region = DefaultS3Region
	}
	cfg.Remote.S3.Bucket = strings.TrimSpace(cfg.Remote.S3.Bucket)
	cfg.Remote.S3.Prefix = strings.TrimSpace(cfg.Remote.S3.Prefix)
	if cfg.Remote.S3.Prefix == "" {
		cfg.Remote.S3.Prefix = DefaultS3Prefix
	}
	prefix, err := normalizeS3Prefix(cfg.Remote.S3.Prefix)
	if err != nil {
		return Config{}, err
	}
	cfg.Remote.S3.Prefix = prefix
	cfg.Remote.S3.AccessKey = strings.TrimSpace(cfg.Remote.S3.AccessKey)
	if cfg.Remote.S3.ClearSecretKey {
		cfg.Remote.S3.SecretKey = ""
	} else if cfg.Remote.S3.SecretKey == "" {
		cfg.Remote.S3.SecretKey = current.Remote.S3.SecretKey
	}
	if cfg.Remote.S3.ClearSessionToken {
		cfg.Remote.S3.SessionToken = ""
	} else if cfg.Remote.S3.SessionToken == "" {
		cfg.Remote.S3.SessionToken = current.Remote.S3.SessionToken
	}
	cfg.Remote.S3.ClearSecretKey = false
	cfg.Remote.S3.ClearSessionToken = false
	cfg.Remote.S3.SecretKeySet = false
	cfg.Remote.S3.SessionTokenSet = false
	if cfg.Remote.S3.PathStyle == nil {
		cfg.Remote.S3.PathStyle = boolPtr(true)
	}

	switch cfg.Remote.Type {
	case RemoteOff:
		// Inactive remote fields are retained but not required.
	case RemoteWebDAV:
		u, err := validateHTTPURL(cfg.Remote.WebDAV.URL)
		if err != nil {
			return Config{}, fmt.Errorf("WebDAV 地址无效：%v", err)
		}
		cfg.Remote.WebDAV.URL = strings.TrimRight(u.String(), "/")
	case RemoteS3:
		u, err := validateHTTPURL(cfg.Remote.S3.Endpoint)
		if err != nil {
			return Config{}, fmt.Errorf("S3 Endpoint 无效：%v", err)
		}
		cfg.Remote.S3.Endpoint = strings.TrimRight(u.String(), "/")
		if err := validateBucket(cfg.Remote.S3.Bucket); err != nil {
			return Config{}, err
		}
		if strings.ContainsAny(cfg.Remote.S3.Region, " \t\r\n/\\") {
			return Config{}, errors.New("S3 Region 无效")
		}
		if cfg.Remote.S3.AccessKey == "" {
			return Config{}, errors.New("请填写 S3 Access Key")
		}
		if cfg.Remote.S3.SecretKey == "" {
			return Config{}, errors.New("请填写 S3 Secret Key")
		}
	default:
		return Config{}, errors.New("远程存储类型无效")
	}
	return cfg, nil
}

func validateHTTPURL(raw string) (*url.URL, error) {
	if raw == "" {
		return nil, errors.New("不能为空")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, errors.New("格式不正确")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, errors.New("仅支持 http:// 或 https:// 地址")
	}
	if u.Host == "" {
		return nil, errors.New("缺少主机名")
	}
	if u.User != nil {
		return nil, errors.New("地址中不能包含用户名或密码")
	}
	return u, nil
}

func normalizeWebDAVDir(raw string) (string, error) {
	if raw == "" {
		return DefaultWebDAVDir, nil
	}
	if strings.ContainsAny(raw, "\\?#\r\n\t") {
		return "", errors.New("WebDAV 远程目录包含非法字符")
	}
	for _, seg := range strings.Split(raw, "/") {
		if seg == ".." {
			return "", errors.New("WebDAV 远程目录不能包含 ..")
		}
	}
	if !strings.HasPrefix(raw, "/") {
		return "", errors.New("WebDAV 远程目录必须是以 / 开头的绝对路径")
	}
	clean := path.Clean(raw)
	if clean == "." {
		clean = "/"
	}
	return clean, nil
}

func normalizeS3Prefix(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return DefaultS3Prefix, nil
	}
	if strings.ContainsAny(raw, "\\\r\n\t") {
		return "", errors.New("S3 前缀包含非法字符")
	}
	trimmed := strings.TrimLeft(raw, "/")
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == ".." {
			return "", errors.New("S3 前缀不能包含 ..")
		}
	}
	clean := path.Clean("/" + trimmed)
	clean = strings.TrimPrefix(clean, "/")
	if clean == "" || clean == "." {
		return DefaultS3Prefix, nil
	}
	return clean + "/", nil
}

func validateBucket(bucket string) error {
	if bucket == "" {
		return errors.New("请填写 S3 Bucket")
	}
	if len(bucket) > 255 || strings.Contains(bucket, "..") || strings.ContainsAny(bucket, "/\\ \t\r\n") || strings.HasPrefix(bucket, ".") || strings.HasSuffix(bucket, ".") {
		return errors.New("S3 Bucket 名称无效")
	}
	return nil
}

func parseClock(raw string) (int, int, error) {
	parts := strings.Split(raw, ":")
	if len(parts) != 2 || len(parts[0]) < 1 || len(parts[0]) > 2 || len(parts[1]) != 2 {
		return 0, 0, errors.New("请使用 HH:MM 格式")
	}
	for _, r := range parts[0] + parts[1] {
		if r < '0' || r > '9' {
			return 0, 0, errors.New("请使用 HH:MM 格式")
		}
	}
	h, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, errors.New("请使用 HH:MM 格式")
	}
	m, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, errors.New("请使用 HH:MM 格式")
	}
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, errors.New("时间超出范围")
	}
	return h, m, nil
}

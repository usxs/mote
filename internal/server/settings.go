package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/usxs/mote/internal/backup"
	"github.com/usxs/mote/internal/config"
	"github.com/usxs/mote/internal/i18n"
	"github.com/usxs/mote/internal/store"
	"github.com/usxs/mote/internal/version"
)

// SiteConfig is the public personality of the instance.
type SiteConfig struct {
	Title           string `json:"title"`
	Description     string `json:"description"`
	Logo            string `json:"logo"`
	Favicon         string `json:"favicon"`
	Language        string `json:"language"`
	Private         bool   `json:"private"`
	SiteURL         string `json:"site_url"`
	Footer          string `json:"footer"`
	Copyright       string `json:"copyright"`
	ICP             string `json:"icp"`
	Analytics       string `json:"analytics"`
	CORSOrigins     string `json:"cors_origins,omitempty"`
	CommentsEnabled bool   `json:"comments_enabled"`
	// MomentsCommentsEnabled is independent of CommentsEnabled: it alone decides
	// whether moments show a comment button and accept new moment comments.
	MomentsCommentsEnabled bool        `json:"moments_comments_enabled"`
	CommentsModeration     bool        `json:"comments_moderation"`
	CommentsCaptcha        bool        `json:"comments_captcha"`
	CommentsCaptchaType    string      `json:"comments_captcha_type"`
	TurnstileSiteKey       string      `json:"turnstile_site_key"`
	TurnstileSecretKey     string      `json:"turnstile_secret_key"`
	OwnerNickname          string      `json:"owner_nickname"`
	BlockedNicknames       string      `json:"blocked_nicknames"`
	CommentMinSeconds      int         `json:"comment_min_seconds"`
	CommentKeywords        string      `json:"comment_keywords"`
	CommentMaxLinks        int         `json:"comment_max_links"`
	CommentRateLimit       int         `json:"comment_rate_limit"`
	CommentRateBurst       int         `json:"comment_rate_burst"`
	LinkCheckEnabled       bool        `json:"link_check_enabled"`
	LinkCheckExternal      bool        `json:"link_check_external"`
	LinkCheckIntervalHours int         `json:"link_check_interval_hours"`
	PostsPerPage           int         `json:"posts_per_page"`
	ArchivePerPage         int         `json:"archive_per_page"`
	CategoryPerPage        int         `json:"category_per_page"`
	TagPerPage             int         `json:"tag_per_page"`
	RecycleRetentionDays   int         `json:"recycle_retention_days"`
	SlugStrategy           string      `json:"slug_strategy"`
	DefaultCover           bool        `json:"default_cover"`
	HeroEnabled            bool        `json:"hero_enabled"`
	NewsletterFormEnabled  bool        `json:"newsletter_form_enabled"`
	Timezone               string      `json:"timezone"`
	BlockedIPs             string      `json:"blocked_ips"`
	Probe                  ProbeConfig `json:"probe"`
	SEO                    SEOConfig   `json:"seo"`
	Stats                  StatsConfig `json:"stats"`
}

// StatsConfig holds optional external analytics/status integrations. Secrets are
// stripped from the public site payload.
type StatsConfig struct {
	Umami         UmamiConfig `json:"umami"`
	UptimeKumaURL string      `json:"uptime_kuma_url"`
}

// UmamiConfig points the server-side statistics proxy at a Umami instance.
type UmamiConfig struct {
	BaseURL   string `json:"base_url"`
	WebsiteID string `json:"website_id"`
	Token     string `json:"token"`
	Username  string `json:"username"`
	Password  string `json:"password"`
}

// SEOConfig stores the site-wide search engine and social sharing defaults.
// Per-post values still win; these only fill the gaps.
type SEOConfig struct {
	DefaultTitle       string `json:"default_title"`
	DefaultDescription string `json:"default_description"`
	ShareImage         string `json:"share_image"`
	CanonicalURL       string `json:"canonical_url"`
	AllowIndexing      bool   `json:"allow_indexing"`
	GoogleVerification string `json:"google_verification"`
	BingVerification   string `json:"bing_verification"`
}

func defaultSEOConfig() SEOConfig {
	return SEOConfig{AllowIndexing: true}
}

// decodeSEOConfig overlays a stored payload on the defaults. Unmarshalling
// directly into a zero-value struct would turn a missing allow_indexing field
// into false, silently de-indexing an existing site.
func decodeSEOConfig(raw string, base SEOConfig) SEOConfig {
	if strings.TrimSpace(raw) == "" {
		return base
	}
	decoded := base
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		return base
	}
	return decoded
}

func defaultSiteConfig() SiteConfig {
	return SiteConfig{
		Title:                  "Mote",
		Description:            "一个轻量、开放、AI 友好的博客与导航系统",
		CommentsEnabled:        true,
		MomentsCommentsEnabled: true,
		CommentsModeration:     true,
		CommentsCaptcha:        false,
		CommentsCaptchaType:    "math",
		OwnerNickname:          "站长",
		CommentMinSeconds:      2,
		CommentMaxLinks:        2,
		CommentRateLimit:       20,
		CommentRateBurst:       5,
		LinkCheckEnabled:       true,
		LinkCheckIntervalHours: 24,
		PostsPerPage:           10,
		ArchivePerPage:         30,
		CategoryPerPage:        10,
		TagPerPage:             10,
		RecycleRetentionDays:   30,
		SlugStrategy:           "title",
		HeroEnabled:            true,
		Language:               "zh-CN",
		Timezone:               "Asia/Shanghai",
		Probe:                  ProbeConfig{Provider: "cf", Label: "CF 探针"},
		SEO:                    defaultSEOConfig(),
	}
}

func (s *Server) siteSettings() (SiteConfig, error) {
	sc := defaultSiteConfig()
	cfg := s.configSnapshot()
	// During the wizard the pending setup values are the only source; once the
	// instance is initialized the database settings are authoritative so that
	// later edits in the admin console are not shadowed by stale wizard data.
	if !cfg.Initialized && cfg.PendingSite != nil {
		if cfg.PendingSite.Name != "" {
			sc.Title = cfg.PendingSite.Name
		}
		if cfg.PendingSite.Description != "" {
			sc.Description = cfg.PendingSite.Description
		}
		sc.Logo = cfg.PendingSite.Logo
		sc.SiteURL = cfg.PendingSite.SiteURL
		if cfg.PendingSite.Language != "" {
			sc.Language = i18n.Normalize(cfg.PendingSite.Language)
		}
	}
	st := s.db()
	if st == nil {
		return sc, nil
	}
	sc.Title = st.Setting("site.title", sc.Title)
	sc.Description = st.Setting("site.description", sc.Description)
	sc.Logo = st.Setting("site.logo", sc.Logo)
	sc.Favicon = st.Setting("site.favicon", sc.Favicon)
	sc.Language = st.Setting("site.language", sc.Language)
	sc.Private = boolSetting(st, "site.private", sc.Private)
	// site.url is the single-domain origin. Fall back to the legacy frontend_url
	// key so existing databases keep working without a manual migration.
	if siteURL := strings.TrimSpace(st.Setting("site.url", "")); siteURL != "" {
		sc.SiteURL = siteURL
	} else {
		sc.SiteURL = st.Setting("site.frontend_url", sc.SiteURL)
	}
	sc.Footer = st.Setting("site.footer", sc.Footer)
	sc.Copyright = st.Setting("site.copyright", sc.Copyright)
	sc.ICP = st.Setting("site.icp", sc.ICP)
	sc.Analytics = st.Setting("site.analytics", sc.Analytics)
	sc.CORSOrigins = st.Setting("site.cors_origins", sc.CORSOrigins)
	sc.CommentsEnabled = boolSetting(st, "site.comments_enabled", sc.CommentsEnabled)
	sc.MomentsCommentsEnabled = boolSetting(st, "site.moments_comments_enabled", sc.MomentsCommentsEnabled)
	sc.CommentsModeration = boolSetting(st, "site.comments_moderation", sc.CommentsModeration)
	sc.CommentsCaptcha = boolSetting(st, "site.comments_captcha", sc.CommentsCaptcha)
	sc.CommentsCaptchaType = st.Setting("site.comments_captcha_type", sc.CommentsCaptchaType)
	sc.TurnstileSiteKey = st.Setting("site.turnstile_site_key", sc.TurnstileSiteKey)
	sc.TurnstileSecretKey = st.Setting("site.turnstile_secret_key", sc.TurnstileSecretKey)
	sc.OwnerNickname = st.Setting("site.owner_nickname", sc.OwnerNickname)
	sc.BlockedNicknames = st.Setting("site.blocked_nicknames", sc.BlockedNicknames)
	sc.CommentKeywords = st.Setting("site.comment_keywords", sc.CommentKeywords)
	sc.LinkCheckEnabled = boolSetting(st, "site.link_check_enabled", sc.LinkCheckEnabled)
	sc.LinkCheckExternal = boolSetting(st, "site.link_check_external", sc.LinkCheckExternal)
	for key, dst := range map[string]*int{
		"site.comment_min_seconds":       &sc.CommentMinSeconds,
		"site.comment_max_links":         &sc.CommentMaxLinks,
		"site.comment_rate_limit":        &sc.CommentRateLimit,
		"site.comment_rate_burst":        &sc.CommentRateBurst,
		"site.link_check_interval_hours": &sc.LinkCheckIntervalHours,
	} {
		if n, err := strconv.Atoi(st.Setting(key, "")); err == nil {
			*dst = n
		}
	}
	sc.SlugStrategy = st.Setting("site.slug_strategy", sc.SlugStrategy)
	sc.DefaultCover = boolSetting(st, "site.default_cover", sc.DefaultCover)
	sc.HeroEnabled = boolSetting(st, "site.hero_enabled", sc.HeroEnabled)
	sc.NewsletterFormEnabled = boolSetting(st, "site.newsletter_form_enabled", sc.NewsletterFormEnabled)
	sc.BlockedIPs = st.Setting("site.blocked_ips", sc.BlockedIPs)
	for key, dst := range map[string]*int{
		"site.posts_per_page":    &sc.PostsPerPage,
		"site.archive_per_page":  &sc.ArchivePerPage,
		"site.category_per_page": &sc.CategoryPerPage,
		"site.tag_per_page":      &sc.TagPerPage,
	} {
		if n, err := strconv.Atoi(st.Setting(key, "")); err == nil && n > 0 {
			*dst = n
		}
	}
	if n, err := strconv.Atoi(st.Setting("site.recycle_retention_days", "")); err == nil && n >= 0 {
		sc.RecycleRetentionDays = n
	}
	sc.Timezone = st.Setting("site.timezone", sc.Timezone)
	if raw := st.Setting("site.probe", ""); raw != "" {
		var probe ProbeConfig
		if err := json.Unmarshal([]byte(raw), &probe); err == nil {
			sc.Probe = probe
		}
	}
	if raw := st.Setting("site.seo", ""); raw != "" {
		sc.SEO = decodeSEOConfig(raw, sc.SEO)
	}
	if raw := st.Setting("site.stats", ""); raw != "" {
		var stats StatsConfig
		if err := json.Unmarshal([]byte(raw), &stats); err == nil {
			sc.Stats = stats
		}
	}
	return sc.normalized(), nil
}

func (sc SiteConfig) normalized() SiteConfig {
	sc.Title = strings.TrimSpace(sc.Title)
	sc.Description = strings.TrimSpace(sc.Description)
	sc.Logo = strings.TrimSpace(sc.Logo)
	sc.Favicon = strings.TrimSpace(sc.Favicon)
	sc.Language = strings.TrimSpace(sc.Language)
	sc.Footer = strings.TrimSpace(sc.Footer)
	sc.Copyright = strings.TrimSpace(sc.Copyright)
	sc.ICP = strings.TrimSpace(sc.ICP)
	sc.Analytics = strings.TrimSpace(sc.Analytics)
	sc.CORSOrigins = strings.TrimSpace(sc.CORSOrigins)
	sc.SiteURL = strings.TrimRight(strings.TrimSpace(sc.SiteURL), "/")
	sc.Probe = sc.Probe.normalized()
	sc.SEO = sc.SEO.normalized()
	sc.Stats.Umami = sc.Stats.Umami.normalized()
	sc.Stats.UptimeKumaURL = strings.TrimRight(strings.TrimSpace(sc.Stats.UptimeKumaURL), "/")
	sc.BlockedIPs = strings.TrimSpace(sc.BlockedIPs)
	sc.TurnstileSiteKey = strings.TrimSpace(sc.TurnstileSiteKey)
	sc.TurnstileSecretKey = strings.TrimSpace(sc.TurnstileSecretKey)
	sc.OwnerNickname = strings.TrimSpace(sc.OwnerNickname)
	if sc.OwnerNickname == "" {
		sc.OwnerNickname = "站长"
	}
	sc.BlockedNicknames = strings.TrimSpace(sc.BlockedNicknames)
	sc.CommentKeywords = strings.TrimSpace(sc.CommentKeywords)
	if sc.CommentMinSeconds < 0 {
		sc.CommentMinSeconds = 0
	}
	if sc.CommentMinSeconds > 60 {
		sc.CommentMinSeconds = 60
	}
	if sc.CommentMaxLinks < 0 {
		sc.CommentMaxLinks = 0
	}
	if sc.CommentMaxLinks > 20 {
		sc.CommentMaxLinks = 20
	}
	if sc.CommentRateLimit < 1 {
		sc.CommentRateLimit = 20
	}
	if sc.CommentRateLimit > 600 {
		sc.CommentRateLimit = 600
	}
	if sc.CommentRateBurst < 1 {
		sc.CommentRateBurst = 5
	}
	if sc.CommentRateBurst > 100 {
		sc.CommentRateBurst = 100
	}
	if sc.LinkCheckIntervalHours < 1 {
		sc.LinkCheckIntervalHours = 24
	}
	if sc.LinkCheckIntervalHours > 168 {
		sc.LinkCheckIntervalHours = 168
	}
	if sc.Language == "" {
		sc.Language = "zh-CN"
	}
	switch sc.SlugStrategy {
	case "title", "date", "random":
	default:
		sc.SlugStrategy = "title"
	}
	switch sc.CommentsCaptchaType {
	case "numeric", "alphanumeric", "math", "turnstile":
	default:
		sc.CommentsCaptchaType = "math"
	}
	sc.Timezone = strings.TrimSpace(sc.Timezone)
	if sc.Timezone == "" {
		sc.Timezone = "Asia/Shanghai"
	}
	if sc.RecycleRetentionDays < 0 {
		sc.RecycleRetentionDays = 30
	}
	if sc.RecycleRetentionDays > 3650 {
		sc.RecycleRetentionDays = 3650
	}
	if sc.PostsPerPage < 1 {
		sc.PostsPerPage = 10
	}
	if sc.PostsPerPage > 50 {
		sc.PostsPerPage = 50
	}
	for _, dst := range []*int{&sc.ArchivePerPage, &sc.CategoryPerPage, &sc.TagPerPage} {
		if *dst < 1 {
			*dst = 10
		}
		if *dst > 100 {
			*dst = 100
		}
	}
	if sc.Title == "" {
		sc.Title = "Mote"
	}
	return sc
}

func (u UmamiConfig) normalized() UmamiConfig {
	u.BaseURL = strings.TrimRight(strings.TrimSpace(u.BaseURL), "/")
	u.WebsiteID = strings.TrimSpace(u.WebsiteID)
	u.Token = strings.TrimSpace(u.Token)
	u.Username = strings.TrimSpace(u.Username)
	// Keep the password verbatim apart from accidental surrounding whitespace.
	u.Password = strings.TrimSpace(u.Password)
	return u
}

func (sc SiteConfig) Validate() error {
	if sc.CommentsCaptchaType == "turnstile" && (sc.TurnstileSiteKey == "" || sc.TurnstileSecretKey == "") {
		return fmt.Errorf("Cloudflare Turnstile 需同时填写 Site Key 与 Secret Key")
	}
	for _, item := range []struct{ name, token string }{
		{"Turnstile Site Key", sc.TurnstileSiteKey},
		{"Turnstile Secret Key", sc.TurnstileSecretKey},
	} {
		if item.token == "" {
			continue
		}
		if len(item.token) > 200 {
			return fmt.Errorf("%s不能超过 200 个字符", item.name)
		}
		for _, r := range item.token {
			ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_'
			if !ok {
				return fmt.Errorf("%s只能包含字母、数字、下划线和短横线", item.name)
			}
		}
	}
	if u := sc.Stats.Umami; u.BaseURL != "" || u.WebsiteID != "" || u.Token != "" || u.Username != "" || u.Password != "" {
		if u.BaseURL == "" || u.WebsiteID == "" {
			return fmt.Errorf("Umami 统计需同时填写 Base URL 与 Website ID")
		}
		parsed, err := url.Parse(u.BaseURL)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return fmt.Errorf("Umami Base URL 必须是完整的 http(s) 地址")
		}
		if len(u.Token) > 500 || len(u.Username) > 120 || len(u.Password) > 200 {
			return fmt.Errorf("Umami 认证信息过长")
		}
	}
	if sc.Stats.UptimeKumaURL != "" {
		parsed, err := url.Parse(sc.Stats.UptimeKumaURL)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return fmt.Errorf("Uptime Kuma 状态页必须是完整的 http(s) 地址")
		}
	}
	return sc.validateLegacy()
}

func (sc SiteConfig) validateLegacy() error {
	if len([]rune(sc.Title)) == 0 {
		return fmt.Errorf("网站名不能为空")
	}
	if len([]rune(sc.Title)) > 80 {
		return fmt.Errorf("网站名不能超过 80 个字符")
	}
	if len([]rune(sc.Description)) > 500 {
		return fmt.Errorf("网站简介不能超过 500 个字符")
	}
	for name, raw := range map[string]string{
		"站点域名": sc.SiteURL,
		"Logo": sc.Logo,
	} {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if name == "Logo" {
			if !validHTTPURL(raw) {
				return fmt.Errorf("Logo 必须是 http(s) URL 或站内路径")
			}
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return fmt.Errorf("%s 必须是完整的 http(s) 地址", name)
		}
		if u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
			return fmt.Errorf("%s 只能填写协议、域名和端口，不能包含路径、账号、查询参数或锚点", name)
		}
	}
	if sc.Timezone != "" {
		if _, err := time.LoadLocation(sc.Timezone); err != nil {
			return fmt.Errorf("时区无效: %s", sc.Timezone)
		}
	}
	if sc.PostsPerPage < 1 || sc.PostsPerPage > 50 {
		return fmt.Errorf("每页文章数必须在 1 到 50 之间")
	}
	for name, raw := range map[string]string{"Favicon": sc.Favicon} {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if !validHTTPURL(raw) {
			return fmt.Errorf("%s 必须是 http(s) URL 或站内路径", name)
		}
	}
	if sc.Language != "zh-CN" && sc.Language != "en" {
		return fmt.Errorf("首选语言无效")
	}
	switch sc.SlugStrategy {
	case "title", "date", "random":
	default:
		return fmt.Errorf("别名生成策略无效")
	}
	switch sc.CommentsCaptchaType {
	case "numeric", "alphanumeric", "math", "turnstile":
	default:
		return fmt.Errorf("验证码类型无效")
	}
	if n := len([]rune(sc.OwnerNickname)); n < 1 || n > 40 {
		return fmt.Errorf("站长昵称长度需在 1 到 40 个字符之间")
	}
	if len([]rune(sc.BlockedNicknames)) > 2000 {
		return fmt.Errorf("额外屏蔽昵称不能超过 2000 个字符")
	}
	if sc.CommentMinSeconds < 0 || sc.CommentMinSeconds > 60 {
		return fmt.Errorf("评论最短填写时间需在 0 到 60 秒之间")
	}
	if sc.CommentMaxLinks < 0 || sc.CommentMaxLinks > 20 {
		return fmt.Errorf("评论最多链接数需在 0 到 20 之间")
	}
	if sc.CommentRateLimit < 1 || sc.CommentRateLimit > 600 || sc.CommentRateBurst < 1 || sc.CommentRateBurst > 100 {
		return fmt.Errorf("评论频率限制超出允许范围")
	}
	if len([]rune(sc.CommentKeywords)) > 4000 {
		return fmt.Errorf("评论敏感词不能超过 4000 个字符")
	}
	if sc.LinkCheckIntervalHours < 1 || sc.LinkCheckIntervalHours > 168 {
		return fmt.Errorf("链接检查间隔需在 1 到 168 小时之间")
	}
	for _, dst := range []int{sc.ArchivePerPage, sc.CategoryPerPage, sc.TagPerPage} {
		if dst < 1 || dst > 100 {
			return fmt.Errorf("列表每页条数必须在 1 到 100 之间")
		}
	}
	if err := sc.Probe.Validate(); err != nil {
		return err
	}
	if err := sc.SEO.Validate(); err != nil {
		return err
	}
	for _, raw := range strings.Split(sc.CORSOrigins, ",") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if normalizeOrigin(raw) == "" {
			return fmt.Errorf("跨域来源无效: %s", raw)
		}
	}
	return nil
}

func siteSettingsMap(sc SiteConfig) map[string]string {
	sc = sc.normalized()
	return map[string]string{
		"site.title":                     sc.Title,
		"site.description":               sc.Description,
		"site.logo":                      sc.Logo,
		"site.favicon":                   sc.Favicon,
		"site.language":                  sc.Language,
		"site.private":                   boolString(sc.Private),
		"site.url":                       sc.SiteURL,
		"site.footer":                    sc.Footer,
		"site.copyright":                 sc.Copyright,
		"site.icp":                       sc.ICP,
		"site.analytics":                 sc.Analytics,
		"site.cors_origins":              sc.CORSOrigins,
		"site.comments_enabled":          boolString(sc.CommentsEnabled),
		"site.moments_comments_enabled":  boolString(sc.MomentsCommentsEnabled),
		"site.comments_moderation":       boolString(sc.CommentsModeration),
		"site.comments_captcha":          boolString(sc.CommentsCaptcha),
		"site.comments_captcha_type":     sc.CommentsCaptchaType,
		"site.turnstile_site_key":        sc.TurnstileSiteKey,
		"site.turnstile_secret_key":      sc.TurnstileSecretKey,
		"site.owner_nickname":            sc.OwnerNickname,
		"site.blocked_nicknames":         sc.BlockedNicknames,
		"site.comment_keywords":          sc.CommentKeywords,
		"site.comment_min_seconds":       strconv.Itoa(sc.CommentMinSeconds),
		"site.comment_max_links":         strconv.Itoa(sc.CommentMaxLinks),
		"site.comment_rate_limit":        strconv.Itoa(sc.CommentRateLimit),
		"site.comment_rate_burst":        strconv.Itoa(sc.CommentRateBurst),
		"site.link_check_enabled":        boolString(sc.LinkCheckEnabled),
		"site.link_check_external":       boolString(sc.LinkCheckExternal),
		"site.link_check_interval_hours": strconv.Itoa(sc.LinkCheckIntervalHours),
		"site.posts_per_page":            strconv.Itoa(sc.PostsPerPage),
		"site.archive_per_page":          strconv.Itoa(sc.ArchivePerPage),
		"site.category_per_page":         strconv.Itoa(sc.CategoryPerPage),
		"site.tag_per_page":              strconv.Itoa(sc.TagPerPage),
		"site.recycle_retention_days":    strconv.Itoa(sc.RecycleRetentionDays),
		"site.slug_strategy":             sc.SlugStrategy,
		"site.default_cover":             boolString(sc.DefaultCover),
		"site.hero_enabled":              boolString(sc.HeroEnabled),
		"site.newsletter_form_enabled":   boolString(sc.NewsletterFormEnabled),
		"site.blocked_ips":               sc.BlockedIPs,
		"site.timezone":                  sc.Timezone,
		"site.probe":                     probeSettingsJSON(sc.Probe),
		"site.seo":                       seoSettingsJSON(sc.SEO),
		"site.stats":                     statsSettingsJSON(sc.Stats),
	}
}

func statsSettingsJSON(stats StatsConfig) string {
	raw, err := json.Marshal(stats)
	if err != nil {
		return "{}"
	}
	return string(raw)
}

func (seo SEOConfig) normalized() SEOConfig {
	seo.DefaultTitle = strings.TrimSpace(seo.DefaultTitle)
	seo.DefaultDescription = strings.TrimSpace(seo.DefaultDescription)
	seo.ShareImage = strings.TrimSpace(seo.ShareImage)
	seo.CanonicalURL = strings.TrimRight(strings.TrimSpace(seo.CanonicalURL), "/")
	seo.GoogleVerification = strings.TrimSpace(seo.GoogleVerification)
	seo.BingVerification = strings.TrimSpace(seo.BingVerification)
	return seo
}

func (seo SEOConfig) Validate() error {
	if len([]rune(seo.DefaultTitle)) > 120 {
		return fmt.Errorf("SEO 默认标题不能超过 120 个字符")
	}
	if len([]rune(seo.DefaultDescription)) > 300 {
		return fmt.Errorf("SEO 默认描述不能超过 300 个字符")
	}
	if seo.CanonicalURL != "" {
		u, err := url.Parse(seo.CanonicalURL)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return fmt.Errorf("Canonical 域名必须是完整的 http(s) 地址")
		}
	}
	if seo.ShareImage != "" && !validHTTPURL(seo.ShareImage) {
		return fmt.Errorf("默认分享图必须是 http(s) URL 或站内路径")
	}
	for name, token := range map[string]string{
		"Google 站点验证码": seo.GoogleVerification,
		"Bing 站点验证码":   seo.BingVerification,
	} {
		if token == "" {
			continue
		}
		if len(token) > 200 {
			return fmt.Errorf("%s不能超过 200 个字符", name)
		}
		for _, r := range token {
			ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_'
			if !ok {
				return fmt.Errorf("%s只能包含字母、数字、下划线和短横线", name)
			}
		}
	}
	return nil
}

func seoSettingsJSON(seo SEOConfig) string {
	raw, err := json.Marshal(seo.normalized())
	if err != nil {
		return "{}"
	}
	return string(raw)
}

func probeSettingsJSON(probe ProbeConfig) string {
	probe = probe.normalized()
	raw, err := json.Marshal(probe)
	if err != nil {
		return "{}"
	}
	return string(raw)
}

func (s *Server) saveSiteSettings(ctx context.Context, sc SiteConfig) error {
	sc = sc.normalized()
	if err := sc.Validate(); err != nil {
		return err
	}
	st := s.db()
	if st == nil {
		return fmt.Errorf("数据库尚未初始化")
	}
	previous, _ := s.siteSettings()
	if err := st.SetSettings(ctx, siteSettingsMap(sc)); err != nil {
		return err
	}
	if previous.OwnerNickname != sc.OwnerNickname {
		_ = st.RenameOwnerReplies(ctx, sc.OwnerNickname)
	}
	// Keep the bootstrap record in sync so the setup status view and generated
	// frontend bundles never point at an old domain.
	pending := config.SiteSetup{
		Name:        sc.Title,
		Description: sc.Description,
		Logo:        sc.Logo,
		SiteURL:     sc.SiteURL,
		Language:    sc.Language,
	}
	_ = s.updateConfig(func(cfg *config.Config) { cfg.PendingSite = &pending })
	return nil
}

func siteSetupToSiteConfig(site config.SiteSetup) SiteConfig {
	sc := defaultSiteConfig()
	sc.Title = site.Name
	if site.Description != "" {
		sc.Description = site.Description
	}
	sc.Logo = site.Logo
	sc.SiteURL = site.SiteURL
	if site.Language != "" {
		sc.Language = i18n.Normalize(site.Language)
	}
	return sc.normalized()
}

func boolString(v bool) string {
	if v {
		return "1"
	}
	return "0"
}

func boolSetting(st *store.Store, key string, fallback bool) bool {
	raw := strings.TrimSpace(st.Setting(key, ""))
	if raw == "" {
		return fallback
	}
	return raw == "1" || strings.EqualFold(raw, "true") || strings.EqualFold(raw, "yes")
}

// settingsPayload is returned by both the admin settings screen and, partly,
// by the public site endpoint.
type settingsPayload struct {
	Site   SiteConfig `json:"site"`
	System systemInfo `json:"system"`
}

type systemInfo struct {
	Version          string `json:"version"`
	Commit           string `json:"commit"`
	BuildDate        string `json:"build_date"`
	GoVersion        string `json:"go_version"`
	Database         string `json:"database"`
	DatabaseSummary  any    `json:"database_summary"`
	DataDir          string `json:"data_dir"`
	FrontendBuiltin  bool   `json:"frontend_builtin"`
	Repo             string `json:"repo"`
	UpdateEnabled    bool   `json:"update_enabled"`
	RestorePending   bool   `json:"restore_pending"`
	RestorePendingAt int64  `json:"restore_pending_at,omitempty"`
	ServerTime       int64  `json:"server_time"`
	Timezone         string `json:"timezone"`
}

func (s *Server) systemInfo() systemInfo {
	cfg := s.configSnapshot()
	info := systemInfo{
		Version:         version.Version,
		Commit:          version.Commit,
		BuildDate:       version.BuildDate,
		GoVersion:       runtime.Version(),
		Database:        cfg.Database.Driver,
		DatabaseSummary: cfg.DBSummary(),
		DataDir:         cfg.DataDir,
		FrontendBuiltin: s.frontend != nil,
		Repo:            "https://github.com/usxs/mote",
		UpdateEnabled:   s.updater.Enabled(),
		ServerTime:      time.Now().Unix(),
	}
	if sc, err := s.siteSettings(); err == nil {
		info.Timezone = sc.Timezone
	}
	if pending, err := backup.Pending(cfg.DataDir); err == nil && pending != nil {
		info.RestorePending = true
		info.RestorePendingAt = pending.CreatedAt.Unix()
	}
	return info
}

// handleAdminGetSettings returns the full editable configuration.
func (s *Server) handleAdminGetSettings(w http.ResponseWriter, r *http.Request) {
	sc, err := s.siteSettings()
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, settingsPayload{Site: sc, System: s.systemInfo()}, nil)
}

type settingsRequest struct {
	Site SiteConfig `json:"site"`
}

// handleAdminSaveSettings persists the site configuration.
func (s *Server) handleAdminSaveSettings(w http.ResponseWriter, r *http.Request) {
	var req settingsRequest
	if !decodeJSON(w, r, &req, 256<<10) {
		return
	}
	sc := req.Site.normalized()
	if err := s.saveSiteSettings(r.Context(), sc); err != nil {
		s.badRequest(w, err.Error())
		return
	}
	writeOK(w, settingsPayload{Site: sc, System: s.systemInfo()}, nil)
}

// recycleRetentionDays returns the configured recycle-bin retention period in
// days; zero disables automatic purging.
func (s *Server) recycleRetentionDays() int {
	sc, err := s.siteSettings()
	if err != nil || sc.RecycleRetentionDays < 0 {
		return 30
	}
	return sc.RecycleRetentionDays
}

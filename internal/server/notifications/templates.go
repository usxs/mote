package notifications

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/usxs/mote/internal/store"
)

// Notification scenes are stable identifiers stored in the database.
const (
	SceneLinkApproved    = "link_approved"
	SceneLinkRejected    = "link_rejected"
	SceneCommentNew      = "comment_new"
	SceneCommentApproved = "comment_approved"
	SceneCommentReply    = "comment_reply"
)

type Scene struct {
	Scene         string   `json:"scene"`
	Name          string   `json:"name"`
	NameEN        string   `json:"name_en"`
	Description   string   `json:"description"`
	DescriptionEN string   `json:"description_en"`
	Variables     []string `json:"variables"`
}

var sceneBaseVariables = []string{
	"site_name", "site_url", "site_description", "site_logo_html", "year", "copyright",
}

func sceneVariables(specific ...string) []string {
	vars := make([]string, 0, len(sceneBaseVariables)+len(specific))
	vars = append(vars, sceneBaseVariables...)
	return append(vars, specific...)
}

var Scenes = []Scene{
	{SceneLinkApproved, "友链审核通过", "Link approved", "友链通过审核后发送给站长邮箱。", "Sent to the site owner after a link is approved.", sceneVariables(
		"link_name", "link_url", "link_description", "recipient_name", "action_url", "action_label", "status_label", "subject",
	)},
	{SceneLinkRejected, "友链审核拒绝", "Link rejected", "友链未通过审核后发送给站长邮箱，可附带原因。", "Sent after a link is rejected, with an optional reason.", sceneVariables(
		"link_name", "link_url", "link_description", "reason", "recipient_name", "action_url", "action_label", "status_label", "subject",
	)},
	{SceneCommentNew, "新评论通知", "New comment", "有新评论时通知站长，支持邮件与 Bark。", "Notifies the site owner about a new comment by email or Bark.", sceneVariables(
		"comment_name", "comment_content", "recipient_name", "post_title", "post_url", "action_url", "action_label", "status_label", "subject",
	)},
	{SceneCommentApproved, "评论审核通过", "Comment approved", "评论审核通过后通知评论者。", "Notifies the comment author after approval.", sceneVariables(
		"comment_name", "comment_content", "recipient_name", "post_title", "post_url", "action_url", "action_label", "status_label", "subject",
	)},
	{SceneCommentReply, "评论收到回复", "Comment reply", "评论收到回复后通知被回复者。", "Notifies the parent comment author about a reply.", sceneVariables(
		"comment_name", "comment_content", "recipient_name", "post_title", "post_url", "action_url", "action_label", "status_label", "subject",
	)},
}

func sceneDefinition(scene string) Scene {
	for _, def := range Scenes {
		if def.Scene == scene {
			return def
		}
	}
	return Scene{Scene: scene}
}

func emailShell(content string) string {
	return EmailShellFor("zh-CN", content)
}

func EmailShellFor(lang, content string) string {
	footer := "此邮件由 {{site_name}} 自动发送，请勿直接回复。"
	if strings.HasPrefix(lang, "en") {
		footer = "This message was sent automatically by {{site_name}}. Please do not reply."
	}
	return `<!doctype html>
<html lang="` + lang + `">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{subject}}</title>
<link rel="stylesheet" href="{{site_url}}/assets/mote/fonts/fonts.css?v=1.1.1"></head>
<body style="margin:0;padding:32px 14px;background:#f4efe6;color:#2b2520;font-family:'Inter Variable','Noto Sans SC Variable',sans-serif;font-synthesis-weight:none;line-height:1.7;-webkit-text-size-adjust:100%">
<table role="presentation" width="100%" cellspacing="0" cellpadding="0" border="0" style="border-collapse:collapse"><tr><td align="center">
<table role="presentation" width="100%" cellspacing="0" cellpadding="0" border="0" style="width:100%;max-width:600px;background:#fffdf8;border:1px solid #e7ddcd;border-radius:18px;overflow:hidden">
<tr><td style="padding:26px 30px 18px;border-bottom:1px solid #eee4d5">
<table role="presentation" cellspacing="0" cellpadding="0" border="0" style="border-collapse:collapse"><tr>
<td style="padding-right:12px;vertical-align:middle">{{site_logo_html}}</td>
<td style="vertical-align:middle"><a href="{{site_url}}" style="color:#2b2520;text-decoration:none;font-family:'Smiley Sans','Inter Variable','Noto Sans SC Variable',sans-serif;font-size:17px;font-weight:400;letter-spacing:-.01em">{{site_name}}</a><div style="color:#9b8d7d;font-size:12px;letter-spacing:.03em">{{site_description}}</div></td>
</tr></table></td></tr>
<tr><td style="padding:28px 30px 8px">` + content + `</td></tr>
<tr><td style="padding:18px 30px;background:#faf6ee;border-top:1px solid #eee4d5;color:#a29483;font-size:12px">{{copyright}} · <a href="{{site_url}}" style="color:#8a7c6c;text-decoration:none">{{site_name}}</a></td></tr>
</table>
<p style="margin:16px 0 0;color:#a29483;font-size:11px">` + footer + `</p>
</td></tr></table></body></html>`
}

func isEnglishLang(lang string) bool {
	return strings.HasPrefix(lang, "en")
}

const (
	emailEyebrow          = `<p style="margin:0 0 16px;color:#b0492d;font-size:12px;font-weight:700;letter-spacing:.12em;text-transform:uppercase">{{status_label}}</p>`
	emailHeadingOpen      = `<h1 style="margin:0 0 12px;font-family:'Smiley Sans','Inter Variable','Noto Sans SC Variable',sans-serif;font-weight:400;font-size:24px;line-height:1.35;letter-spacing:-.02em">`
	emailParagraphOpen    = `<p style="margin:0;color:#6f6255;font-size:14px">`
	emailParagraphGapOpen = `<p style="margin:10px 0 0;color:#6f6255;font-size:14px">`
	emailButton           = `<p style="margin:22px 0 4px"><a href="{{action_url}}" style="display:inline-block;padding:11px 20px;border-radius:999px;background:#b0492d;color:#fff8ef;text-decoration:none;font-size:13px;font-weight:600">{{action_label}} →</a></p>`
	emailCardOpen         = `<table role="presentation" width="100%" cellspacing="0" cellpadding="0" border="0" style="margin:18px 0 0;border-collapse:collapse;background:#f8f3e9;border:1px solid #eee2d1;border-radius:12px"><tr><td style="padding:16px 18px">`
	emailCardClose        = `</td></tr></table>`
	emailLabelStyle       = `style="color:#9b8d7d;font-size:12px;padding:3px 12px 3px 0;white-space:nowrap;vertical-align:top"`
	emailValueStyle       = `style="color:#4a4036;font-size:14px;padding:3px 0;word-break:break-word"`
	emailQuoteOpen        = `<blockquote style="margin:16px 0 0;padding:16px 18px;background:#f8f3e9;border-left:3px solid #b0492d;border-radius:0 10px 10px 0;color:#4a4036;white-space:pre-wrap;font-size:14px">`
	emailFallbackHeading  = `<h1 style="margin:0 0 12px;font-family:'Smiley Sans','Inter Variable','Noto Sans SC Variable',sans-serif;font-weight:400;font-size:24px">{{subject}}</h1><p style="margin:0;color:#6f6255;font-size:14px">{{site_description}}</p>`
)

type emailSceneCopy struct {
	title      string
	greeting   string
	message    string
	lead       string
	thirdLabel string
	thirdValue string
}

type defaultTemplateCopy struct {
	subject   string
	barkTitle string
	barkBody  string
	email     emailSceneCopy
}

type defaultLanguageCopy struct {
	shellLang string
	siteLabel string
	urlLabel  string
	templates map[string]defaultTemplateCopy
}

func defaultCopy(subject, barkTitle, barkBody string, email emailSceneCopy) defaultTemplateCopy {
	return defaultTemplateCopy{subject: subject, barkTitle: barkTitle, barkBody: barkBody, email: email}
}

var defaultLanguageCopies = map[string]defaultLanguageCopy{
	"zh-CN": {shellLang: "zh-CN", siteLabel: "网站", urlLabel: "地址", templates: map[string]defaultTemplateCopy{
		SceneLinkApproved:    defaultCopy("友链审核通过 · {{site_name}}", "友链已通过 · {{link_name}}", "{{link_name}} 已加入 {{site_name}} 的友链。", emailSceneCopy{title: "友链审核已通过", greeting: "你好，{{link_name}}：", message: "你提交的友链已通过审核，现已展示在 {{site_name}}。感谢你的信任与支持。", thirdLabel: "描述", thirdValue: "{{link_description}}"}),
		SceneLinkRejected:    defaultCopy("友链审核未通过 · {{site_name}}", "友链未通过 · {{link_name}}", "{{link_name}} 的友链申请未通过：{{reason}}", emailSceneCopy{title: "友链审核未通过", greeting: "你好，{{link_name}}：", message: "感谢你申请与 {{site_name}} 交换友链。本次申请暂未通过审核，期待未来有机会再次合作。", thirdLabel: "说明", thirdValue: "{{reason}}"}),
		SceneCommentNew:      defaultCopy("新评论：{{post_title}}", "新评论 · {{comment_name}}", "{{comment_content}}", emailSceneCopy{title: "收到一条新评论", lead: `<strong style="color:#2b2520">{{comment_name}}</strong> 在《{{post_title}}》中留言：`}),
		SceneCommentApproved: defaultCopy("你的评论已通过审核 · {{post_title}}", "评论已通过 · {{post_title}}", "{{comment_name}}，你在《{{post_title}}》下的评论已通过审核。", emailSceneCopy{title: "你的评论已通过审核", greeting: "你好，{{recipient_name}}：", message: "你在《{{post_title}}》下的评论已经通过审核并公开显示。"}),
		SceneCommentReply:    defaultCopy("有人回复了你的评论 · {{post_title}}", "收到回复 · {{post_title}}", "{{comment_content}}", emailSceneCopy{title: "有人回复了你的评论", greeting: "你好，{{recipient_name}}：", message: "在《{{post_title}}》中，有一条新回复："}),
	}},
	"en": {shellLang: "en", siteLabel: "Site", urlLabel: "URL", templates: map[string]defaultTemplateCopy{
		SceneLinkApproved:    defaultCopy("Link approved · {{site_name}}", "Link approved · {{link_name}}", "{{link_name}} is now listed on {{site_name}}.", emailSceneCopy{title: "Link approved", greeting: "Hi {{link_name}},", message: "Your link has been approved and is now listed on {{site_name}}. Thank you for your trust and support.", thirdLabel: "Description", thirdValue: "{{link_description}}"}),
		SceneLinkRejected:    defaultCopy("Link not approved · {{site_name}}", "Link not approved · {{link_name}}", "{{link_name}}'s link application was not approved: {{reason}}", emailSceneCopy{title: "Link not approved", greeting: "Hi {{link_name}},", message: "Thank you for applying to exchange links with {{site_name}}. This application was not approved this time. We hope to have another chance in the future.", thirdLabel: "Details", thirdValue: "{{reason}}"}),
		SceneCommentNew:      defaultCopy("New comment: {{post_title}}", "New comment · {{comment_name}}", "{{comment_content}}", emailSceneCopy{title: "New comment received", lead: `<strong style="color:#2b2520">{{comment_name}}</strong> commented on “{{post_title}}”:`}),
		SceneCommentApproved: defaultCopy("Your comment is approved · {{post_title}}", "Comment approved · {{post_title}}", "{{comment_name}}, your comment on “{{post_title}}” has been approved.", emailSceneCopy{title: "Your comment is approved", greeting: "Hi {{recipient_name}},", message: "Your comment on “{{post_title}}” has been approved and is now public."}),
		SceneCommentReply:    defaultCopy("Someone replied to your comment · {{post_title}}", "New reply · {{post_title}}", "{{comment_content}}", emailSceneCopy{title: "Someone replied to your comment", greeting: "Hi {{recipient_name}},", message: "There is a new reply in “{{post_title}}”:"}),
	}},
}

func defaultLanguageCopyFor(lang string) defaultLanguageCopy {
	if isEnglishLang(lang) {
		return defaultLanguageCopies["en"]
	}
	return defaultLanguageCopies["zh-CN"]
}

func linkCard(siteLabel, urlLabel, thirdLabel, thirdValue string) string {
	row := func(label, value string) string {
		return `<tr><td ` + emailLabelStyle + `>` + label + `</td><td ` + emailValueStyle + `>` + value + `</td></tr>`
	}
	return emailCardOpen + "\n" +
		`<table role="presentation" width="100%" cellspacing="0" cellpadding="0" border="0" style="border-collapse:collapse">` + "\n" +
		row(siteLabel, `<strong>{{link_name}}</strong>`) + "\n" +
		row(urlLabel, `<a href="{{link_url}}" style="color:#b0492d;text-decoration:none">{{link_url}}</a>`) + "\n" +
		row(thirdLabel, thirdValue) + "\n" + `</table>` + emailCardClose
}

func renderDefaultEmail(copy defaultLanguageCopy, scene emailSceneCopy) string {
	body := emailEyebrow + "\n" + emailHeadingOpen + scene.title + "</h1>\n"
	if scene.lead != "" {
		body += emailParagraphOpen + scene.lead + "</p>"
	} else {
		body += emailParagraphOpen + scene.greeting + "</p>\n" + emailParagraphGapOpen + scene.message + "</p>"
	}
	if scene.thirdValue != "" {
		body += linkCard(copy.siteLabel, copy.urlLabel, scene.thirdLabel, scene.thirdValue)
	} else {
		body += "\n" + emailQuoteOpen + "{{comment_content}}</blockquote>"
	}
	return EmailShellFor(copy.shellLang, body+emailButton)
}

func DefaultEmailHTML(lang, scene string) string {
	copy := defaultLanguageCopyFor(lang)
	if tpl, ok := copy.templates[scene]; ok {
		return renderDefaultEmail(copy, tpl.email)
	}
	return EmailShellFor(copy.shellLang, emailEyebrow+emailFallbackHeading)
}

func DefaultNotificationTemplates(lang string) []store.NotificationTemplate {
	copy := defaultLanguageCopyFor(lang)
	out := make([]store.NotificationTemplate, 0, len(Scenes))
	for _, def := range Scenes {
		tpl := copy.templates[def.Scene]
		out = append(out, store.NotificationTemplate{
			Scene:     def.Scene,
			Subject:   tpl.subject,
			HTML:      renderDefaultEmail(copy, tpl.email),
			BarkTitle: tpl.barkTitle,
			BarkBody:  tpl.barkBody,
			BarkGroup: "{{site_name}}",
		})
	}
	return out
}

// notificationLanguage returns the site's configured language, falling back
// to Chinese while the instance is still being set up.
func (s *Service) Language() string {
	sc := s.siteConfig()
	if strings.HasPrefix(strings.ToLower(sc.Language), "en") {
		return "en"
	}
	return "zh-CN"
}

func (s *Service) EnsureTemplates(ctx context.Context) {
	st := s.db()
	if st == nil {
		return
	}
	// New installs only know their language after the setup wizard. Seeding
	// before that would permanently store Chinese defaults for an English site.
	if !s.initialized() {
		return
	}
	s.upgradeNotificationTemplateBranding(ctx)
	for _, tpl := range DefaultNotificationTemplates(s.Language()) {
		if _, err := st.GetNotificationTemplate(ctx, tpl.Scene); err == nil {
			continue
		} else if !errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err := st.SaveNotificationTemplate(ctx, tpl); err != nil {
			continue
		}
	}
}

// upgradeNotificationTemplateBranding updates the old built-in Bark titles
// that used the product name instead of the site name. Only exact legacy
// defaults are touched, so custom templates are left alone.
func (s *Service) upgradeNotificationTemplateBranding(ctx context.Context) {
	st := s.db()
	if st == nil {
		return
	}
	templates, err := st.ListNotificationTemplates(ctx)
	if err != nil {
		return
	}
	for _, tpl := range templates {
		title := strings.TrimSpace(tpl.BarkTitle)
		switch title {
		case "{{site_name}} 通知", "Mote 通知", "Mote 网站通知":
			tpl.BarkTitle = "{{site_name}} 网站通知"
		case "{{site_name}} notification", "Mote notification", "Mote site notification":
			tpl.BarkTitle = "{{site_name}} site notification"
		default:
			continue
		}
		_ = st.SaveNotificationTemplate(ctx, tpl)
	}
}

var templateVariablePattern = regexp.MustCompile(`\{\{\s*([a-z0-9_]+)\s*\}\}`)

// renderTemplate replaces {{variable}} placeholders. Email values are escaped
// unless the variable explicitly carries pre-built HTML.
func RenderTemplate(src string, values map[string]string, escapeHTML bool) string {
	return templateVariablePattern.ReplaceAllStringFunc(src, func(match string) string {
		key := strings.TrimSpace(match[2 : len(match)-2])
		value := values[key]
		if escapeHTML && !strings.HasSuffix(key, "_html") {
			return html.EscapeString(value)
		}
		return value
	})
}

// emailBrandMarkHTML renders the fallback letter mark with a table cell
// instead of flexbox. Email clients (notably Gmail for non-Google accounts,
// Outlook and Yahoo) drop or ignore inline-flex, which previously left the
// letter pinned to the left edge of the brand block.
func EmailBrandMarkHTML(letter string) string {
	return fmt.Sprintf(`<table role="presentation" cellspacing="0" cellpadding="0" border="0" style="border-collapse:collapse"><tr><td width="44" height="44" align="center" valign="middle" bgcolor="#b0492d" style="width:44px;height:44px;border-radius:12px;background:#b0492d;color:#fff8ef;font-family:'Smiley Sans','Inter Variable','Noto Sans SC Variable',sans-serif;font-size:22px;font-weight:400;line-height:44px;text-align:center">%s</td></tr></table>`,
		html.EscapeString(letter))
}

// emailBrandLogoHTML renders the uploaded logo directly, matching the public
// site branding. No brand-coloured backing cell is added, because a backing
// colour close to the logo would make the mark hard to see.
func EmailBrandLogoHTML(logoURL, siteName string) string {
	return fmt.Sprintf(`<table role="presentation" cellspacing="0" cellpadding="0" border="0" style="border-collapse:collapse"><tr><td width="44" height="44" align="center" valign="middle" style="width:44px;height:44px;border-radius:12px;overflow:hidden;line-height:0"><img src="%s" alt="%s" width="44" height="44" style="display:block;width:44px;height:44px;border:0;border-radius:12px;object-fit:cover;outline:none;text-decoration:none"></td></tr></table>`,
		html.EscapeString(logoURL), html.EscapeString(initialRune(siteName)))
}

func (s *Service) BaseTemplateValues() map[string]string {
	sc := s.siteConfig()
	siteName := strings.TrimSpace(sc.Title)
	if siteName == "" {
		siteName = "Mote"
	}
	desc := strings.TrimSpace(sc.Description)
	if desc == "" {
		desc = "日常折腾记录"
	}
	siteURL := strings.TrimRight(sc.SiteURL, "/")
	logoURL := strings.TrimSpace(sc.Logo)
	if logoURL != "" && !strings.HasPrefix(logoURL, "http://") && !strings.HasPrefix(logoURL, "https://") {
		if siteURL != "" {
			logoURL = siteURL + "/" + strings.TrimLeft(logoURL, "/")
		}
	}
	logoHTML := EmailBrandMarkHTML(initialRune(siteName))
	if logoURL != "" {
		logoHTML = EmailBrandLogoHTML(logoURL, siteName)
	}
	copyright := strings.TrimSpace(sc.Copyright)
	if copyright == "" {
		copyright = "© " + time.Now().Format("2006") + " " + siteName
	}
	return map[string]string{
		"site_name":        siteName,
		"site_url":         siteURL,
		"site_description": desc,
		"site_logo":        logoURL,
		"site_logo_html":   logoHTML,
		"year":             time.Now().Format("2006"),
		"copyright":        copyright,
	}
}

func TemplateSampleValues(lang string) map[string]string {
	year := time.Now().Format("2006")
	values := map[string]string{
		"site_name": "Mote", "site_url": "https://example.com",
		"site_logo_html": EmailBrandMarkHTML("M"),
		"year":           year, "copyright": "© " + year + " Mote",
		"link_url": "https://camellia.example", "post_url": "https://example.com/post/quiet-life",
		"action_url": "https://example.com/links",
	}
	if isEnglishLang(lang) {
		values["site_description"] = "A quiet corner of the web"
		values["link_name"] = "Your Site Name"
		values["link_description"] = "A quiet space for writing."
		values["reason"] = "The site was not consistently reachable. Feel free to apply again once it is stable."
		values["comment_name"] = "Lin"
		values["recipient_name"] = "Lin"
		values["comment_content"] = "This post answered a question I have had for a long time. Thanks for sharing!"
		values["post_title"] = "A life of my own"
		values["action_label"] = "View details"
		values["status_label"] = "Mote site notification"
		values["subject"] = "A message from Mote"
		return values
	}
	values["site_description"] = "日常折腾记录"
	values["link_name"] = "您的网站名"
	values["link_description"] = "一个安静的写作空间。"
	values["reason"] = "站点暂未稳定访问，欢迎稳定后再次申请。"
	values["comment_name"] = "小林"
	values["recipient_name"] = "小林"
	values["comment_content"] = "这篇文章解决了我一直以来的困惑，感谢分享！"
	values["post_title"] = "把生活过成自己的样子"
	values["action_label"] = "查看详情"
	values["status_label"] = "Mote 网站通知"
	values["subject"] = "来自 Mote 的一封邮件"
	return values
}

func (s *Service) TemplateSampleValues() map[string]string {
	lang := s.Language()
	values := TemplateSampleValues(lang)
	// Preview and test messages must always carry the live site's identity,
	// never the built-in sample brand.
	for key, value := range s.BaseTemplateValues() {
		values[key] = value
	}
	name := values["site_name"]
	if strings.HasPrefix(lang, "en") {
		values["status_label"] = name + " site notification"
		values["subject"] = "A message from " + name
	} else {
		values["status_label"] = name + " 网站通知"
		values["subject"] = "来自 " + name + " 的一封邮件"
	}
	return values
}

type notificationRender struct {
	Subject   string
	HTML      string
	BarkTitle string
	BarkBody  string
	BarkGroup string
	BarkIcon  string
	BarkSound string
}

func MergeNotificationValues(base, values map[string]string) map[string]string {
	merged := make(map[string]string, len(base)+len(values))
	for key, value := range base {
		merged[key] = value
	}
	for key, value := range values {
		// Site identity always comes from the live site settings. This keeps
		// previews, test messages, and real notifications on the same brand.
		switch key {
		case "site_name", "site_url", "site_description", "site_logo", "site_logo_html", "year", "copyright":
			continue
		}
		merged[key] = value
	}
	return merged
}

func (s *Service) renderNotification(tpl store.NotificationTemplate, values map[string]string) notificationRender {
	merged := MergeNotificationValues(s.BaseTemplateValues(), values)
	subject := strings.TrimSpace(RenderTemplate(tpl.Subject, merged, false))
	merged["subject"] = subject
	body := RenderTemplate(tpl.HTML, merged, true)
	return notificationRender{
		Subject:   subject,
		HTML:      body,
		BarkTitle: RenderTemplate(tpl.BarkTitle, merged, false),
		BarkBody:  RenderTemplate(tpl.BarkBody, merged, false),
		BarkGroup: RenderTemplate(tpl.BarkGroup, merged, false),
		BarkIcon:  RenderTemplate(tpl.BarkIcon, merged, false),
		BarkSound: RenderTemplate(tpl.BarkSound, merged, false),
	}
}

func (s *Service) notificationTemplate(scene string) store.NotificationTemplate {
	st := s.db()
	if st != nil {
		if tpl, err := st.GetNotificationTemplate(context.Background(), scene); err == nil {
			return *tpl
		}
	}
	for _, tpl := range DefaultNotificationTemplates(s.Language()) {
		if tpl.Scene == scene {
			return tpl
		}
	}
	return store.NotificationTemplate{Scene: scene}
}

// ---------------- Admin API ----------------

func (s *Service) HandleAdminNotificationTemplates(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		writeFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	s.EnsureTemplates(r.Context())
	templates, err := st.ListNotificationTemplates(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	defaults := map[string]store.NotificationTemplate{}
	for _, tpl := range DefaultNotificationTemplates(s.Language()) {
		defaults[tpl.Scene] = tpl
	}
	writeOK(w, map[string]any{
		"templates": templates,
		"scenes":    Scenes,
		"defaults":  defaults,
		"variables": templatePlaceholderHelp(),
	}, nil)
}

type notificationTemplateRequest struct {
	Subject   string `json:"subject"`
	HTML      string `json:"html"`
	BarkTitle string `json:"bark_title"`
	BarkBody  string `json:"bark_body"`
	BarkGroup string `json:"bark_group"`
	BarkIcon  string `json:"bark_icon"`
	BarkSound string `json:"bark_sound"`
}

func (req notificationTemplateRequest) template(scene string) store.NotificationTemplate {
	return store.NotificationTemplate{
		Scene: scene, Subject: strings.TrimSpace(req.Subject), HTML: req.HTML,
		BarkTitle: strings.TrimSpace(req.BarkTitle), BarkBody: req.BarkBody,
		BarkGroup: strings.TrimSpace(req.BarkGroup), BarkIcon: strings.TrimSpace(req.BarkIcon),
		BarkSound: strings.TrimSpace(req.BarkSound),
	}
}

func validNotificationScene(scene string) bool {
	for _, def := range Scenes {
		if def.Scene == scene {
			return true
		}
	}
	return false
}

func (s *Service) HandleAdminNotificationTemplate(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	scene := strings.TrimSpace(r.PathValue("scene"))
	if !validNotificationScene(scene) {
		writeFail(w, http.StatusNotFound, "not_found", "通知场景不存在")
		return
	}
	switch r.Method {
	case http.MethodPut:
		var req notificationTemplateRequest
		if !decodeJSON(w, r, &req, 512<<10) {
			return
		}
		tpl := req.template(scene)
		if tpl.Subject == "" {
			s.badRequest(w, "邮件主题不能为空")
			return
		}
		if strings.TrimSpace(tpl.HTML) == "" {
			s.badRequest(w, "邮件正文不能为空")
			return
		}
		if len([]rune(tpl.Subject)) > 200 {
			s.badRequest(w, "邮件主题不能超过 200 个字符")
			return
		}
		if len(tpl.HTML) > 200<<10 {
			s.badRequest(w, "邮件正文过大")
			return
		}
		if err := st.SaveNotificationTemplate(r.Context(), tpl); err != nil {
			writeStoreError(w, err)
			return
		}
		writeOK(w, tpl, nil)
	case http.MethodPost:
		// Reset to the built-in template for this scene.
		var reset store.NotificationTemplate
		for _, tpl := range DefaultNotificationTemplates(s.Language()) {
			if tpl.Scene == scene {
				reset = tpl
			}
		}
		if err := st.SaveNotificationTemplate(r.Context(), reset); err != nil {
			writeStoreError(w, err)
			return
		}
		writeOK(w, reset, nil)
	default:
		w.Header().Set("Allow", "PUT, POST")
		writeFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
	}
}

func (s *Service) HandleAdminPreviewNotificationTemplate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	var req notificationTemplateRequest
	if !decodeJSON(w, r, &req, 512<<10) {
		return
	}
	scene := strings.TrimSpace(r.URL.Query().Get("scene"))
	if !validNotificationScene(scene) {
		scene = SceneCommentNew
	}
	tpl := req.template(scene)
	rendered := s.renderNotification(tpl, s.TemplateSampleValues())
	writeOK(w, map[string]any{
		"subject":    rendered.Subject,
		"html":       rendered.HTML,
		"bark_title": rendered.BarkTitle,
		"bark_body":  rendered.BarkBody,
		"bark_group": rendered.BarkGroup,
		"bark_icon":  rendered.BarkIcon,
		"bark_sound": rendered.BarkSound,
	}, nil)
}

func templatePlaceholderHelp() map[string]string {
	return map[string]string{
		"site_name":        "站点名称",
		"site_url":         "站点首页地址",
		"site_description": "站点副标题 / 描述",
		"site_logo_html":   "站点 Logo 或名称首字色块（安全 HTML，不转义）",
		"year":             "当前年份",
		"copyright":        "页脚版权文字",
		"link_name":        "友链网站名称",
		"link_url":         "友链网站地址",
		"link_description": "友链描述",
		"reason":           "审核拒绝原因（可自定义，未填写时使用默认说明）",
		"comment_name":     "评论者昵称",
		"recipient_name":   "收件人昵称",
		"comment_content":  "评论内容",
		"post_title":       "文章标题",
		"post_url":         "文章地址",
		"action_url":       "按钮跳转地址",
		"action_label":     "按钮文案",
		"status_label":     "状态标签文案",
		"subject":          "渲染后的邮件主题",
	}
}

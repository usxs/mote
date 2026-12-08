package server

import (
	"strings"
	"testing"
)

func TestRenderTemplateEscapesValuesExceptHTML(t *testing.T) {
	got := renderTemplate(`<p>{{name}}</p>{{body_html}}`, map[string]string{
		"name":      `<script>alert(1)</script>`,
		"body_html": `<strong>safe markup</strong>`,
	}, true)
	if strings.Contains(got, "<script>") {
		t.Fatalf("expected escaped text, got %q", got)
	}
	if !strings.Contains(got, "&lt;script&gt;") {
		t.Fatalf("expected escaped script tag, got %q", got)
	}
	if !strings.Contains(got, `<strong>safe markup</strong>`) {
		t.Fatalf("expected raw html value, got %q", got)
	}
}

func TestDefaultNotificationTemplatesFollowLanguage(t *testing.T) {
	en := defaultNotificationTemplates("en")
	zh := defaultNotificationTemplates("zh-CN")
	if len(en) != len(notificationScenes) || len(zh) != len(notificationScenes) {
		t.Fatalf("unexpected template counts: en=%d zh=%d", len(en), len(zh))
	}
	enByScene := make(map[string]string, len(en))
	for _, tpl := range en {
		enByScene[tpl.Scene] = tpl.Subject + "\n" + tpl.HTML
	}
	if !strings.Contains(enByScene[sceneLinkApproved], "Link approved") ||
		!strings.Contains(enByScene[sceneLinkApproved], "Hi {{link_name}}") {
		t.Fatalf("english link approval template not found: %q", enByScene[sceneLinkApproved])
	}
	if strings.Contains(enByScene[sceneLinkApproved], "友链") {
		t.Fatalf("english template should not contain Chinese copy")
	}
	for scene, body := range enByScene {
		if strings.Contains(body, "此邮件由") {
			t.Fatalf("english template %s contains Chinese footer", scene)
		}
	}
	if !strings.Contains(zh[0].Subject, "友链") {
		t.Fatalf("expected Chinese default subject, got %q", zh[0].Subject)
	}
}

func TestTemplateSampleValuesFollowLanguage(t *testing.T) {
	en := templateSampleValues("en")
	zh := templateSampleValues("zh-CN")
	if en["link_name"] == zh["link_name"] {
		t.Fatalf("expected language-specific sample link, both %q", en["link_name"])
	}
	if en["action_label"] != "View details" {
		t.Fatalf("unexpected english action label %q", en["action_label"])
	}
	if zh["action_label"] != "查看详情" {
		t.Fatalf("unexpected chinese action label %q", zh["action_label"])
	}
}

func TestMergeNotificationValuesKeepsLiveSiteBrand(t *testing.T) {
	base := map[string]string{
		"site_name":      "StarSpace",
		"site_url":       "https://www.starspace.cc",
		"site_logo_html": `<img src="logo.png">`,
		"copyright":      "© 2026 StarSpace",
		"year":           "2026",
	}
	values := map[string]string{
		"site_name":      "Mote",
		"site_url":       "https://example.com",
		"site_logo_html": "M",
		"copyright":      "© 2026 Mote",
		"year":           "1999",
		"status_label":   "StarSpace 网站通知",
	}
	merged := mergeNotificationValues(base, values)
	if merged["site_name"] != "StarSpace" || merged["site_url"] != "https://www.starspace.cc" {
		t.Fatalf("site identity was overridden: %#v", merged)
	}
	if merged["site_logo_html"] != `<img src="logo.png">` || merged["copyright"] != "© 2026 StarSpace" || merged["year"] != "2026" {
		t.Fatalf("site branding was overridden: %#v", merged)
	}
	if merged["status_label"] != "StarSpace 网站通知" {
		t.Fatalf("scene value was lost: %#v", merged)
	}
}

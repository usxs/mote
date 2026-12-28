package notifications

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/usxs/mote/internal/store"
)

func notificationTestValues() map[string]string {
	return map[string]string{
		"site_name":        `Mote & "Friends" <Site>`,
		"site_url":         "https://example.com",
		"site_description": "A quiet <corner> & notes",
		"site_logo_html":   `<b>M</b>`,
		"year":             "2026",
		"copyright":        "© 2026 Mote",
		"link_name":        `Camellia & "Co"`,
		"link_url":         "https://camellia.example/?a=1&b=2",
		"link_description": "A <quiet> space & writing",
		"reason":           "Not reachable & stable",
		"comment_name":     `Lin "L"`,
		"recipient_name":   "Lin & Co",
		"comment_content":  "Thanks <3 & see you",
		"post_title":       `A "life" & own`,
		"post_url":         "https://example.com/post/quiet-life",
		"action_url":       "https://example.com/links?a=1&b=2",
		"action_label":     "View <details> & more",
		"status_label":     "Mote & site",
		"subject":          "A message & notice",
	}
}

func notificationTestHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestDefaultNotificationTemplatesRenderStable(t *testing.T) {
	values := notificationTestValues()
	cases := []struct {
		lang, scene, subject, barkTitle, barkBody, barkGroup, htmlHash string
	}{
		{"en", SceneLinkApproved, `Link approved · Mote & "Friends" <Site>`, `Link approved · Camellia & "Co"`, `Camellia & "Co" is now listed on Mote & "Friends" <Site>.`, `Mote & "Friends" <Site>`, "e7eb0df403017c1305e4105225f80649226f10473999920bb2ab260b0971a654"},
		{"en", SceneLinkRejected, `Link not approved · Mote & "Friends" <Site>`, `Link not approved · Camellia & "Co"`, `Camellia & "Co"'s link application was not approved: Not reachable & stable`, `Mote & "Friends" <Site>`, "13ebe13d609f1dc93bcfde21b97981118df4c06b931daf615488485aba0aef02"},
		{"en", SceneCommentNew, `New comment: A "life" & own`, `New comment · Lin "L"`, "Thanks <3 & see you", `Mote & "Friends" <Site>`, "503564df174201e6a08a590815f630a53bd5779d8d550b4ebc49a63032f92a50"},
		{"en", SceneCommentApproved, `Your comment is approved · A "life" & own`, `Comment approved · A "life" & own`, `Lin "L", your comment on “A "life" & own” has been approved.`, `Mote & "Friends" <Site>`, "52329e3bd73c22850351a254cf905e1a317714c3046e84dd51add4c1a2abfe18"},
		{"en", SceneCommentReply, `Someone replied to your comment · A "life" & own`, `New reply · A "life" & own`, "Thanks <3 & see you", `Mote & "Friends" <Site>`, "ac3262b8de16b9c23fbe0c3f8c43de412e54903ac853557e2414fdb2f2ff9c02"},
		{"zh-CN", SceneLinkApproved, `友链审核通过 · Mote & "Friends" <Site>`, `友链已通过 · Camellia & "Co"`, `Camellia & "Co" 已加入 Mote & "Friends" <Site> 的友链。`, `Mote & "Friends" <Site>`, "bf2e1ca15e5971ead3ed48a6a39260269ab46af87d266240c8fe1314611fb273"},
		{"zh-CN", SceneLinkRejected, `友链审核未通过 · Mote & "Friends" <Site>`, `友链未通过 · Camellia & "Co"`, `Camellia & "Co" 的友链申请未通过：Not reachable & stable`, `Mote & "Friends" <Site>`, "8116cc92d04b1f2c9d7096a82d6f8f898441d5a26737e1b6c413a72c4fd63215"},
		{"zh-CN", SceneCommentNew, `新评论：A "life" & own`, `新评论 · Lin "L"`, "Thanks <3 & see you", `Mote & "Friends" <Site>`, "af38b6202a879d8c28b6e5aff46479d5a0dabe2a17032b41f83a3951d6be785b"},
		{"zh-CN", SceneCommentApproved, `你的评论已通过审核 · A "life" & own`, `评论已通过 · A "life" & own`, `Lin "L"，你在《A "life" & own》下的评论已通过审核。`, `Mote & "Friends" <Site>`, "b6c16f1df9b1e3f20f7c32af97858545220a1547750603e0add6ad1fbd159368"},
		{"zh-CN", SceneCommentReply, `有人回复了你的评论 · A "life" & own`, `收到回复 · A "life" & own`, "Thanks <3 & see you", `Mote & "Friends" <Site>`, "4c66574081df53a5a71396ef831a3ea1b054cbf8aff9e432a7194a8e3d2bad9c"},
	}
	for _, tc := range cases {
		t.Run(tc.lang+"/"+tc.scene, func(t *testing.T) {
			tpl := notificationTemplateForTest(t, tc.lang, tc.scene)
			assertEqual(t, "Subject", RenderTemplate(tpl.Subject, values, false), tc.subject)
			assertEqual(t, "BarkTitle", RenderTemplate(tpl.BarkTitle, values, false), tc.barkTitle)
			assertEqual(t, "BarkBody", RenderTemplate(tpl.BarkBody, values, false), tc.barkBody)
			assertEqual(t, "BarkGroup", RenderTemplate(tpl.BarkGroup, values, false), tc.barkGroup)
			assertEqual(t, "BarkIcon", RenderTemplate(tpl.BarkIcon, values, false), "")
			assertEqual(t, "BarkSound", RenderTemplate(tpl.BarkSound, values, false), "")
			html := RenderTemplate(tpl.HTML, values, true)
			assertEqual(t, "HTML sha256", notificationTestHash(html), tc.htmlHash)
			assertEqual(t, "DefaultEmailHTML", DefaultEmailHTML(tc.lang, tc.scene), tpl.HTML)
			if !strings.HasPrefix(html, "<!doctype html>\n") {
				t.Fatalf("HTML missing doctype prefix")
			}
			if !strings.Contains(html, "Mote &amp; &#34;Friends&#34; &lt;Site&gt;") {
				t.Fatalf("HTML does not use escaped site name")
			}
		})
	}
}

func notificationTemplateForTest(t *testing.T, lang, scene string) store.NotificationTemplate {
	t.Helper()
	for _, tpl := range DefaultNotificationTemplates(lang) {
		if tpl.Scene == scene {
			return tpl
		}
	}
	t.Fatalf("template for %s/%s not found", lang, scene)
	return store.NotificationTemplate{}
}

func assertEqual(t *testing.T, name, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("%s mismatch:\n got: %q\nwant: %q", name, got, want)
	}
}

func TestDefaultNotificationTemplatesOrderAndCoverage(t *testing.T) {
	if len(Scenes) != 5 {
		t.Fatalf("unexpected scene count: %d", len(Scenes))
	}
	for _, lang := range []string{"zh-CN", "en"} {
		templates := DefaultNotificationTemplates(lang)
		if len(templates) != len(Scenes) {
			t.Fatalf("%s: got %d templates, want %d", lang, len(templates), len(Scenes))
		}
		for i, tpl := range templates {
			if tpl.Scene != Scenes[i].Scene {
				t.Fatalf("%s: template[%d].Scene = %q, want %q", lang, i, tpl.Scene, Scenes[i].Scene)
			}
			if tpl.Subject == "" || tpl.HTML == "" || tpl.BarkTitle == "" || tpl.BarkBody == "" || tpl.BarkGroup != "{{site_name}}" {
				t.Fatalf("%s/%s: template fields not populated: %+v", lang, tpl.Scene, tpl)
			}
		}
	}
}

func TestRenderTemplateEscapingAndFallback(t *testing.T) {
	vals := map[string]string{"link_name": `A & B <C> "D" 'E'`, "site_logo_html": `<b>H</b>`, "site_name": "Mote"}
	assertEqual(t, "escaped",
		RenderTemplate(`Hi {{link_name}} / {{ link_name }} / {{site_logo_html}} / {{unknown}}`, vals, true),
		`Hi A &amp; B &lt;C&gt; &#34;D&#34; &#39;E&#39; / A &amp; B &lt;C&gt; &#34;D&#34; &#39;E&#39; / <b>H</b> / `)
	assertEqual(t, "unescaped",
		RenderTemplate(`Hi {{link_name}} / {{site_logo_html}} / {{unknown}}`, vals, false),
		`Hi A & B <C> "D" 'E' / <b>H</b> / `)
	assertEqual(t, "special", RenderTemplate(`{{link_name}}`, notificationTestValues(), true), `Camellia &amp; &#34;Co&#34;`)

	for lang, marker := range map[string]string{"zh-CN": `<html lang="zh-CN">`, "en": `<html lang="en">`} {
		fallback := RenderTemplate(DefaultEmailHTML(lang, "unknown_scene"), notificationTestValues(), true)
		if !strings.Contains(fallback, marker) {
			t.Fatalf("%s fallback missing %q", lang, marker)
		}
		if !strings.Contains(fallback, "A message &amp; notice") {
			t.Fatalf("%s fallback missing title", lang)
		}
		if strings.Contains(fallback, "unknown_scene") {
			t.Fatalf("%s fallback leaked scene id", lang)
		}
	}
}

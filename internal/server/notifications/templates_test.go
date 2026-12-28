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
		{"en", SceneLinkApproved, `Link approved · Mote & "Friends" <Site>`, `Link approved · Camellia & "Co"`, `Camellia & "Co" is now listed on Mote & "Friends" <Site>.`, `Mote & "Friends" <Site>`, "5aa4e65578cdefcdf2c8e5f94ff0401e0241ffc5fc4a93c0c1deedb47fb7e8ca"},
		{"en", SceneLinkRejected, `Link not approved · Mote & "Friends" <Site>`, `Link not approved · Camellia & "Co"`, `Camellia & "Co"'s link application was not approved: Not reachable & stable`, `Mote & "Friends" <Site>`, "077cd52056256a48aa038cf723051f633b881186da4ecfa0608031096b4017a5"},
		{"en", SceneCommentNew, `New comment: A "life" & own`, `New comment · Lin "L"`, "Thanks <3 & see you", `Mote & "Friends" <Site>`, "1a4e7e5a2a80b37afd4810f339187647b8688c1651e075e421266a57f8b871aa"},
		{"en", SceneCommentApproved, `Your comment is approved · A "life" & own`, `Comment approved · A "life" & own`, `Lin "L", your comment on “A "life" & own” has been approved.`, `Mote & "Friends" <Site>`, "415490feedb001ae9ed44f5ce66bf80af4ac44dc3e9393d3224ece99c2f5bb42"},
		{"en", SceneCommentReply, `Someone replied to your comment · A "life" & own`, `New reply · A "life" & own`, "Thanks <3 & see you", `Mote & "Friends" <Site>`, "61b38a745c53642e04bd17d08f458531c7061cb33c77e3f5a39243e4a9fd50d6"},
		{"zh-CN", SceneLinkApproved, `友链审核通过 · Mote & "Friends" <Site>`, `友链已通过 · Camellia & "Co"`, `Camellia & "Co" 已加入 Mote & "Friends" <Site> 的友链。`, `Mote & "Friends" <Site>`, "de8fe31b5d1918e1b683525ed325a44e6c489b2508fbe3fd72510c592d84977a"},
		{"zh-CN", SceneLinkRejected, `友链审核未通过 · Mote & "Friends" <Site>`, `友链未通过 · Camellia & "Co"`, `Camellia & "Co" 的友链申请未通过：Not reachable & stable`, `Mote & "Friends" <Site>`, "c7d6909718785febed6fbf54c21c6eaf36aa779109a7378e56a2a2ef4fb888e3"},
		{"zh-CN", SceneCommentNew, `新评论：A "life" & own`, `新评论 · Lin "L"`, "Thanks <3 & see you", `Mote & "Friends" <Site>`, "d7f2c231a479593cdd7d3ca2b2cee4af3985702252688e704d5db658f2af4630"},
		{"zh-CN", SceneCommentApproved, `你的评论已通过审核 · A "life" & own`, `评论已通过 · A "life" & own`, `Lin "L"，你在《A "life" & own》下的评论已通过审核。`, `Mote & "Friends" <Site>`, "0bde5db232bca9a30383d028e992e301b6b868d56843e97f2b87f53959c64f43"},
		{"zh-CN", SceneCommentReply, `有人回复了你的评论 · A "life" & own`, `收到回复 · A "life" & own`, "Thanks <3 & see you", `Mote & "Friends" <Site>`, "e19ed99927250a4488dabf0fd7b5fe40807dbea41b9b5082b1acdf96a506de8c"},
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

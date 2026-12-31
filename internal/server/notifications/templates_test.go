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
		{"en", SceneLinkApproved, `Link approved · Mote & "Friends" <Site>`, `Link approved · Camellia & "Co"`, `Camellia & "Co" is now listed on Mote & "Friends" <Site>.`, `Mote & "Friends" <Site>`, "8cae743308079ce1d48c770f8fe581aa5198f767921e6961406e71cd2a75898f"},
		{"en", SceneLinkRejected, `Link not approved · Mote & "Friends" <Site>`, `Link not approved · Camellia & "Co"`, `Camellia & "Co"'s link application was not approved: Not reachable & stable`, `Mote & "Friends" <Site>`, "bd29711a212f57db5fc55af399a26ad7b43b1867f313c72e55675514debe6a94"},
		{"en", SceneCommentNew, `New comment: A "life" & own`, `New comment · Lin "L"`, "Thanks <3 & see you", `Mote & "Friends" <Site>`, "297cc589f3ed2c4c96c54a79503995b105fdc3037bcdbf0715e375f8050c82aa"},
		{"en", SceneCommentApproved, `Your comment is approved · A "life" & own`, `Comment approved · A "life" & own`, `Lin "L", your comment on “A "life" & own” has been approved.`, `Mote & "Friends" <Site>`, "66fccd793947ae131f9efba84263c4ca1cbed1d77829652a6712efc9de13fd19"},
		{"en", SceneCommentReply, `Someone replied to your comment · A "life" & own`, `New reply · A "life" & own`, "Thanks <3 & see you", `Mote & "Friends" <Site>`, "4d0a2d069deb858d26a43dcb2d7cd710bc22585e2e19627c39d72def23731724"},
		{"zh-CN", SceneLinkApproved, `友链审核通过 · Mote & "Friends" <Site>`, `友链已通过 · Camellia & "Co"`, `Camellia & "Co" 已加入 Mote & "Friends" <Site> 的友链。`, `Mote & "Friends" <Site>`, "72a133be6fd90e46ff630f58e6db717da4d7f562121bf9025c40c098c8a1f22a"},
		{"zh-CN", SceneLinkRejected, `友链审核未通过 · Mote & "Friends" <Site>`, `友链未通过 · Camellia & "Co"`, `Camellia & "Co" 的友链申请未通过：Not reachable & stable`, `Mote & "Friends" <Site>`, "5a060264a914376a1ffc0e9f0f7c62d15672fbe3eafeb8f42314c9cde859d4c7"},
		{"zh-CN", SceneCommentNew, `新评论：A "life" & own`, `新评论 · Lin "L"`, "Thanks <3 & see you", `Mote & "Friends" <Site>`, "0c83d281da6acd7f4e51bb9f2b01b07a2d3da82caea28bb353293d56de0a14b7"},
		{"zh-CN", SceneCommentApproved, `你的评论已通过审核 · A "life" & own`, `评论已通过 · A "life" & own`, `Lin "L"，你在《A "life" & own》下的评论已通过审核。`, `Mote & "Friends" <Site>`, "82cb744c33aad6e0db9d39b2dc9105698808ee3de310dd592eb83770699c7c7d"},
		{"zh-CN", SceneCommentReply, `有人回复了你的评论 · A "life" & own`, `收到回复 · A "life" & own`, "Thanks <3 & see you", `Mote & "Friends" <Site>`, "3a45ee1c7362cbfada39a9cf28358347321c73fdb5af4f2e4500b98e4e93cc05"},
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

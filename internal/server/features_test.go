package server_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/usxs/mote/internal/store"
)

func updateSettings(t *testing.T, c *client, origin string, updates map[string]any) map[string]any {
	t.Helper()
	code, resp, raw := c.call(http.MethodGet, "/api/admin/settings", "", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("get settings: %d %s %s", code, resp.Error, raw)
	}
	var settings struct {
		Site map[string]any `json:"site"`
	}
	if err := json.Unmarshal(resp.Data, &settings); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	for k, v := range updates {
		settings.Site[k] = v
	}
	code, resp, raw = c.call(http.MethodPut, "/api/admin/settings", origin, map[string]any{"site": settings.Site})
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("save settings: %d %s %s", code, resp.Error, raw)
	}
	return settings.Site
}

func TestPostRevisionsTopicsAndRelated(t *testing.T) {
	_, c := configuredInstance(t)
	origin := "http://blog.example.com"

	// Create topic through admin API.
	code, resp, raw := c.call(http.MethodPost, "/api/admin/topics", origin, map[string]any{
		"name": "Go 专题", "slug": "golang", "description": "Go 文章合集", "sort": 1,
	})
	if code != http.StatusCreated || !resp.OK {
		t.Fatalf("create topic: %d %s %s", code, resp.Error, raw)
	}
	var topic store.Topic
	if err := json.Unmarshal(resp.Data, &topic); err != nil || topic.ID == 0 || topic.Slug != "golang" {
		t.Fatalf("decode topic: %v %+v", err, topic)
	}

	// Create a manually related target, an auto-related target, and the main post.
	createPost := func(body map[string]any) store.Post {
		t.Helper()
		code, resp, raw := c.call(http.MethodPost, "/api/admin/posts", origin, body)
		if code != http.StatusCreated || !resp.OK {
			t.Fatalf("create post %v: %d %s %s", body["slug"], code, resp.Error, raw)
		}
		var p store.Post
		if err := json.Unmarshal(resp.Data, &p); err != nil {
			t.Fatalf("decode post: %v %s", err, raw)
		}
		return p
	}
	manual := createPost(map[string]any{"title": "手动相关", "slug": "manual-related", "content": "manual body", "status": "published"})
	_ = createPost(map[string]any{"title": "自动相关", "slug": "auto-related", "content": "auto body", "status": "published", "tags": []string{"shared"}})
	main := createPost(map[string]any{
		"title": "主文章", "slug": "main-post", "content": "first version", "status": "published",
		"tags": []string{"shared"}, "topic_ids": []int64{topic.ID}, "related_ids": []int64{manual.ID},
	})
	if len(main.Topics) != 1 || main.Topics[0].Slug != "golang" {
		t.Fatalf("created post topics = %+v", main.Topics)
	}
	if len(main.RelatedIDs) != 1 || main.RelatedIDs[0] != manual.ID {
		t.Fatalf("created post related ids = %+v", main.RelatedIDs)
	}

	// Public topic API + SSR topic page + post page topic/related sections.
	code, resp, raw = c.call(http.MethodGet, "/api/v1/topics/golang", "", nil)
	if code != http.StatusOK || !resp.OK || !strings.Contains(string(resp.Data), "主文章") {
		t.Fatalf("public topic: %d %s %s", code, resp.Error, raw)
	}
	code, _, body := c.call(http.MethodGet, "/topic/golang", "", nil)
	if code != http.StatusOK || !strings.Contains(string(body), "主文章") || !strings.Contains(string(body), "/topic/golang") {
		t.Fatalf("SSR topic page status=%d", code)
	}
	code, _, body = c.call(http.MethodGet, "/post/main-post", "", nil)
	if code != http.StatusOK || !strings.Contains(string(body), `href="/topic/golang"`) || !strings.Contains(string(body), "手动相关") {
		t.Fatalf("SSR post page missing topic or related section: status=%d", code)
	}

	// Related API prefers manual related; after clearing manual it falls back to shared tag.
	code, resp, raw = c.call(http.MethodGet, "/api/v1/posts/main-post/related", "", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("related manual: %d %s %s", code, resp.Error, raw)
	}
	var related []store.Post
	_ = json.Unmarshal(resp.Data, &related)
	if len(related) == 0 || related[0].Slug != "manual-related" {
		t.Fatalf("manual related first = %+v", related)
	}
	code, resp, raw = c.call(http.MethodPut, "/api/admin/posts/"+jsonInt(main.ID), origin, map[string]any{
		"title": "主文章 v2", "slug": "main-post", "content": "second version", "status": "published",
		"tags": []string{"shared"}, "topic_ids": []int64{topic.ID}, "related_ids": []int64{},
	})
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("update post: %d %s %s", code, resp.Error, raw)
	}
	code, resp, raw = c.call(http.MethodGet, "/api/v1/posts/main-post/related", "", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("related auto: %d %s %s", code, resp.Error, raw)
	}
	related = nil
	_ = json.Unmarshal(resp.Data, &related)
	foundAuto := false
	for _, p := range related {
		if p.Slug == "auto-related" {
			foundAuto = true
		}
	}
	if !foundAuto {
		t.Fatalf("shared-tag related did not include auto-related: %+v", related)
	}

	// Revisions: two versions exist, list is newest first, restoring the older restores content.
	code, resp, raw = c.call(http.MethodGet, "/api/admin/posts/"+jsonInt(main.ID)+"/revisions", "", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("list revisions: %d %s %s", code, resp.Error, raw)
	}
	var revs []store.ContentRevision
	if err := json.Unmarshal(resp.Data, &revs); err != nil {
		t.Fatalf("decode revisions: %v", err)
	}
	if len(revs) != 2 {
		t.Fatalf("revision count = %d, want 2: %+v", len(revs), revs)
	}
	if strings.Contains(string(resp.Data), "first version") {
		t.Fatal("revision list should not include full content payload")
	}
	code, resp, raw = c.call(http.MethodGet, "/api/admin/revisions/"+jsonInt(revs[1].ID), "", nil)
	if code != http.StatusOK || !strings.Contains(string(resp.Data), "first version") {
		t.Fatalf("revision detail: %d %s %s", code, resp.Error, raw)
	}
	code, resp, raw = c.call(http.MethodPost, "/api/admin/revisions/"+jsonInt(revs[1].ID)+"/restore", origin, nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("restore revision: %d %s %s", code, resp.Error, raw)
	}
	var restored struct {
		Restored bool       `json:"restored"`
		Post     store.Post `json:"post"`
	}
	if err := json.Unmarshal(resp.Data, &restored); err != nil || !restored.Restored || restored.Post.Content != "first version" {
		t.Fatalf("restored payload: %v %+v", err, restored)
	}
	code, resp, raw = c.call(http.MethodGet, "/api/v1/posts/main-post", "", nil)
	if code != http.StatusOK || !strings.Contains(string(resp.Data), "first version") {
		t.Fatalf("public post after restore: %d %s %s", code, resp.Error, raw)
	}
}

func TestPageRevisionRestore(t *testing.T) {
	_, c := configuredInstance(t)
	origin := "http://blog.example.com"
	code, resp, raw := c.call(http.MethodPost, "/api/admin/pages", origin, map[string]any{
		"title": "About Page", "slug": "about-rev", "content": "page v1", "status": "published",
	})
	if code != http.StatusCreated || !resp.OK {
		t.Fatalf("create page: %d %s %s", code, resp.Error, raw)
	}
	var page store.Page
	_ = json.Unmarshal(resp.Data, &page)
	code, resp, raw = c.call(http.MethodPut, "/api/admin/pages/"+jsonInt(page.ID), origin, map[string]any{
		"title": "About Page", "slug": "about-rev", "content": "page v2", "status": "published",
	})
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("update page: %d %s %s", code, resp.Error, raw)
	}
	code, resp, raw = c.call(http.MethodGet, "/api/admin/pages/"+jsonInt(page.ID)+"/revisions", "", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("page revisions: %d %s %s", code, resp.Error, raw)
	}
	var revs []store.ContentRevision
	_ = json.Unmarshal(resp.Data, &revs)
	if len(revs) != 2 {
		t.Fatalf("page revision count = %d, want 2", len(revs))
	}
	code, resp, raw = c.call(http.MethodPost, "/api/admin/revisions/"+jsonInt(revs[1].ID)+"/restore", origin, nil)
	if code != http.StatusOK || !resp.OK || !strings.Contains(string(resp.Data), "page v1") {
		t.Fatalf("restore page: %d %s %s", code, resp.Error, raw)
	}
}

func TestMediaAltUpdate(t *testing.T) {
	_, c := configuredInstance(t)
	code, resp, media := uploadTestMedia(t, c, 0)
	if code != http.StatusCreated || !resp.OK {
		t.Fatalf("upload media: %d %+v", code, resp.Error)
	}
	path := "/api/admin/media/" + jsonInt(media.ID) + "/alt"
	code, resp, raw := c.call(http.MethodPatch, path, "http://blog.example.com", map[string]any{"alt": "  一张测试图片  "})
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("patch alt: %d %s %s", code, resp.Error, raw)
	}
	var updated struct {
		Alt string `json:"alt"`
	}
	_ = json.Unmarshal(resp.Data, &updated)
	if updated.Alt != "一张测试图片" {
		t.Fatalf("alt = %q, want trimmed", updated.Alt)
	}
	code, resp, _ = c.call(http.MethodPatch, path, "http://blog.example.com", map[string]any{"alt": strings.Repeat("长", 201)})
	if code != http.StatusBadRequest || resp.Error.Code != "alt_too_long" {
		t.Fatalf("long alt: %d %+v", code, resp.Error)
	}
	code, _, raw = c.call(http.MethodGet, "/api/admin/media", "", nil)
	if code != http.StatusOK || !strings.Contains(string(raw), `"alt":"一张测试图片"`) {
		t.Fatalf("media list missing alt: %d %s", code, raw)
	}
}

func TestLinkChecksRunAndSettings(t *testing.T) {
	_, c := configuredInstance(t)
	origin := "http://blog.example.com"
	code, resp, raw := c.call(http.MethodPost, "/api/admin/posts", origin, map[string]any{
		"title": "Links", "slug": "links-post", "status": "published",
		"content": "ok [hello](/post/hello-mote) broken [bad](/post/no-such-xyz) ext [x](https://example.com/x)",
	})
	if code != http.StatusCreated || !resp.OK {
		t.Fatalf("create link post: %d %s %s", code, resp.Error, raw)
	}
	code, resp, raw = c.call(http.MethodPost, "/api/admin/link-checks/run", origin, nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("run link checks: %d %s %s", code, resp.Error, raw)
	}
	var meta struct {
		Total  int `json:"total"`
		Broken int `json:"broken"`
	}
	_ = json.Unmarshal(resp.Meta, &meta)
	if meta.Total != 2 || meta.Broken != 1 {
		t.Fatalf("run meta = %+v, want total=2 broken=1 (external disabled)", meta)
	}
	var results []store.LinkCheckResult
	_ = json.Unmarshal(resp.Data, &results)
	brokenSeen := false
	for _, r := range results {
		if r.URL == "/post/no-such-xyz" {
			if r.Status != "broken" || r.StatusCode != 404 {
				t.Fatalf("broken result = %+v", r)
			}
			brokenSeen = true
		}
		if r.URL == "https://example.com/x" {
			t.Fatal("external link should be skipped when link_check_external is false")
		}
	}
	if !brokenSeen {
		t.Fatalf("missing broken result: %+v", results)
	}

	code, resp, raw = c.call(http.MethodGet, "/api/admin/link-checks", "", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("list link checks: %d %s %s", code, resp.Error, raw)
	}
	// Enabled by default and last_run recorded.
	if !strings.Contains(string(resp.Meta), `"enabled":true`) || !strings.Contains(string(resp.Meta), `"last_run"`) {
		t.Fatalf("link-checks meta = %s", resp.Meta)
	}

	// Persist link check and comment anti-spam settings.
	code, resp, raw = c.call(http.MethodGet, "/api/admin/settings", "", nil)
	if code != http.StatusOK {
		t.Fatalf("get settings: %d %s", code, raw)
	}
	var settings struct {
		Site map[string]any `json:"site"`
	}
	_ = json.Unmarshal(resp.Data, &settings)
	settings.Site["link_check_external"] = true
	settings.Site["link_check_interval_hours"] = 6
	settings.Site["comment_min_seconds"] = 3
	settings.Site["comment_max_links"] = 1
	settings.Site["comment_keywords"] = "买粉\nre:badword[0-9]+"
	settings.Site["comment_rate_limit"] = 100
	settings.Site["comment_rate_burst"] = 20
	code, resp, raw = c.call(http.MethodPut, "/api/admin/settings", origin, map[string]any{"site": settings.Site})
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("save settings: %d %s %s", code, resp.Error, raw)
	}
	code, resp, raw = c.call(http.MethodGet, "/api/admin/settings", "", nil)
	_ = json.Unmarshal(resp.Data, &settings)
	if settings.Site["link_check_external"] != true || settings.Site["link_check_interval_hours"] != float64(6) ||
		settings.Site["comment_min_seconds"] != float64(3) || settings.Site["comment_max_links"] != float64(1) ||
		settings.Site["comment_keywords"] != "买粉\nre:badword[0-9]+" {
		t.Fatalf("settings not persisted: %v", settings.Site)
	}
}

func TestCommentAntiSpam(t *testing.T) {
	_, c := configuredInstance(t)
	origin := "http://blog.example.com"
	path := "/api/v1/posts/hello-mote/comments"
	old := int64(1700000000)
	updateSettings(t, c, origin, map[string]any{
		"comments_enabled": true, "comments_moderation": true,
		"comment_min_seconds": 3, "comment_max_links": 1,
		"comment_keywords":   "买粉\nre:badword[0-9]+",
		"comment_rate_limit": 100,
		"comment_rate_burst": 20,
	})

	// Too fast (started_at supplied) -> 429.
	code, resp, raw := c.call(http.MethodPost, path, origin, map[string]any{
		"name": "Alice", "content": "a normal comment", "started_at": time.Now().Unix(),
	})
	if code != http.StatusTooManyRequests || resp.Error.Code != "rate_limited" {
		t.Fatalf("too fast: %d %+v %s", code, resp.Error, raw)
	}
	// Too many links -> 400.
	code, resp, raw = c.call(http.MethodPost, path, origin, map[string]any{
		"name": "Alice", "content": "links https://a.example https://b.example", "started_at": old,
	})
	if code != http.StatusBadRequest || resp.Error.Code != "too_many_links" {
		t.Fatalf("too many links: %d %+v %s", code, resp.Error, raw)
	}
	// Keyword and regex keyword -> 400.
	for _, text := range []string{"我要买粉", "this is badword42 text"} {
		code, resp, raw = c.call(http.MethodPost, path, origin, map[string]any{
			"name": "Alice", "content": text, "started_at": old,
		})
		if code != http.StatusBadRequest || resp.Error.Code != "blocked_content" {
			t.Fatalf("keyword %q: %d %+v %s", text, code, resp.Error, raw)
		}
	}
	// Honeypot field -> fake pending without storing (same response as moderation).
	code, resp, raw = c.call(http.MethodPost, path, origin, map[string]any{
		"name": "Bot", "content": "spam", "website": "http://spam.example", "started_at": old,
	})
	if code != http.StatusCreated || !resp.OK {
		t.Fatalf("honeypot: %d %+v %s", code, resp.Error, raw)
	}
	// Normal comment passes and is stored as pending; appears in admin list.
	code, resp, raw = c.call(http.MethodPost, path, origin, map[string]any{
		"name": "Alice", "content": "a valid comment", "started_at": old,
	})
	if code != http.StatusCreated || !resp.OK {
		t.Fatalf("valid comment: %d %+v %s", code, resp.Error, raw)
	}
	code, resp, raw = c.call(http.MethodGet, "/api/admin/comments", "", nil)
	if code != http.StatusOK || !strings.Contains(string(raw), "a valid comment") {
		t.Fatalf("valid comment missing from admin list: %d %s", code, raw)
	}
}

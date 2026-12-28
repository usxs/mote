package store_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/usxs/mote/internal/markdown"
	"github.com/usxs/mote/internal/store"
)

func newTestStore(t *testing.T) *store.Store {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(store.Options{Driver: "sqlite", DataDir: dir, RenderMarkdown: markdown.Render})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestSQLiteMigrationAndSettings(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	if st.Dialect() != "sqlite" {
		t.Fatalf("dialect = %q", st.Dialect())
	}
	if err := st.Ping(ctx); err != nil {
		t.Fatalf("ping: %v", err)
	}
	if err := st.SetSettings(ctx, map[string]string{"site.title": "Mote", "site.posts_per_page": "10"}); err != nil {
		t.Fatalf("set settings: %v", err)
	}
	if got := st.Setting("site.title", ""); got != "Mote" {
		t.Fatalf("title = %q", got)
	}
}

func TestAdminAndSession(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	n, err := st.CountAdmins(ctx)
	if err != nil || n != 0 {
		t.Fatalf("count admins = %d, %v", n, err)
	}
	admin, err := st.CreateAdmin(ctx, "tester", "$2a$12$abcdefghijklmnopqrstuv")
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}
	if admin.Username != "tester" {
		t.Fatalf("username = %q", admin.Username)
	}
	got, err := st.AdminByUsername(ctx, "tester")
	if err != nil || got.ID != admin.ID {
		t.Fatalf("admin by username: %v", err)
	}
	if _, err := st.AdminByUsername(ctx, "missing"); err != store.ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	sess := &store.Session{TokenHash: "hash-1", AdminID: admin.ID, ExpiresAt: 4102444800}
	if err := st.CreateSession(ctx, sess); err != nil {
		t.Fatalf("create session: %v", err)
	}
	_, sessAdmin, err := st.SessionByTokenHash(ctx, "hash-1")
	if err != nil || sessAdmin.ID != admin.ID {
		t.Fatalf("session lookup: %v", err)
	}
	list, err := st.ListSessions(ctx, admin.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("list sessions: %v %d", err, len(list))
	}
	if err := st.DeleteOtherSessions(ctx, admin.ID, "hash-1"); err != nil {
		t.Fatalf("delete others: %v", err)
	}
	expired := &store.Session{TokenHash: "hash-expired", AdminID: admin.ID, ExpiresAt: 1}
	if err := st.CreateSession(ctx, expired); err != nil {
		t.Fatalf("create expired session: %v", err)
	}
	if err := st.PurgeExpiredSessions(ctx); err != nil {
		t.Fatalf("purge expired sessions: %v", err)
	}
	if err := st.CreateSession(ctx, expired); err != nil {
		t.Fatalf("expired session was not purged: %v", err)
	}
	if list, err := st.ListSessions(ctx, admin.ID); err != nil || len(list) != 1 || list[0].TokenHash != "hash-1" {
		t.Fatalf("list sessions after purge: %v %+v", err, list)
	}
}

func TestPostLifecycle(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	cat, err := st.CreateCategory(ctx, "技术", "tech", "tech posts", 1)
	if err != nil {
		t.Fatalf("create category: %v", err)
	}
	post, err := st.CreatePost(ctx, store.PostInput{
		Slug:        "hello-mote",
		Title:       "Hello Mote",
		Excerpt:     "intro",
		Content:     "# Hello\n\nMote is **fast**.",
		CategoryID:  &cat.ID,
		Tags:        []string{"Go", "Mote", "go"},
		Status:      "published",
		Pinned:      true,
		PublishedAt: 1700000000,
	})
	if err != nil {
		t.Fatalf("create post: %v", err)
	}
	if post.ContentHTML == "" || post.ReadingMinutes < 1 {
		t.Fatalf("rendered post missing html/minutes: %+v", post)
	}
	if len(post.Tags) != 2 {
		t.Fatalf("tags = %v", post.Tags)
	}
	list, meta, err := st.ListPosts(ctx, store.ListOptions{Page: 1, Limit: 10}, true)
	if err != nil || meta.Total != 1 || len(list) != 1 {
		t.Fatalf("list posts: %v %+v %d", err, meta, len(list))
	}
	if list[0].ContentHTML != "" {
		t.Fatalf("default list should omit content_html, got %q", list[0].ContentHTML)
	}
	full, _, err := st.ListPosts(ctx, store.ListOptions{Page: 1, Limit: 10, WithContent: true}, true)
	if err != nil || len(full) != 1 || !strings.Contains(full[0].ContentHTML, "<strong>fast</strong>") {
		t.Fatalf("list with content: %v %+v", err, full)
	}
	// Drafts must never leak to the public.
	if _, err := st.CreatePost(ctx, store.PostInput{Title: "Draft", Content: "secret", Status: "draft"}); err != nil {
		t.Fatalf("create draft: %v", err)
	}
	if _, _, err := st.ListPosts(ctx, store.ListOptions{Page: 1, Limit: 10}, true); err != nil {
		t.Fatalf("list: %v", err)
	}
	if list, _, _ := st.ListPosts(ctx, store.ListOptions{Page: 1, Limit: 10}, true); len(list) != 1 {
		t.Fatalf("public list leaked drafts: %d", len(list))
	}
	if _, err := st.GetPost(ctx, "draft", true); err != store.ErrNotFound {
		t.Fatalf("public GetPost(draft) = %v", err)
	}
	updated, err := st.UpdatePost(ctx, post.ID, store.PostInput{
		Title: "Hello Mote 2", Content: "updated", Status: "published", PublishedAt: 1700000000,
		Tags: []string{"Go"},
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Title != "Hello Mote 2" || len(updated.Tags) != 1 {
		t.Fatalf("updated = %+v", updated)
	}
	st.IncrementPostViews(ctx, post.ID)
	got, _ := st.GetPost(ctx, "hello-mote", true)
	if got.Views != 1 {
		t.Fatalf("views = %d", got.Views)
	}
	if err := st.DeletePost(ctx, post.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
}

func TestNavSeedAndOrder(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	if err := st.SeedNavDefaults(ctx); err != nil {
		t.Fatalf("seed: %v", err)
	}
	groups, err := st.ListNavGroups(ctx)
	if err != nil || len(groups) != 1 || len(groups[0].Items) != 3 {
		t.Fatalf("groups: %v %+v", err, groups)
	}
	g, err := st.CreateNavGroup(ctx, "工具", "tools", "daily tools", true)
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	item, err := st.CreateNavItem(ctx, store.NavItemInput{GroupID: g.ID, Name: "Example", URL: "https://example.com", Icon: "", Description: "demo"})
	if err != nil {
		t.Fatalf("create item: %v", err)
	}
	if err := st.ReorderNav(ctx, store.NavReorder{GroupIDs: []int64{g.ID, groups[0].ID}}); err != nil {
		t.Fatalf("reorder: %v", err)
	}
	groups, _ = st.ListNavGroups(ctx)
	if groups[0].Slug != "tools" {
		t.Fatalf("reorder failed: %+v", groups)
	}
	collapsed := false
	if _, err := st.UpdateNavGroup(ctx, g.ID, "工具2", "tools", "", &collapsed, nil); err != nil {
		t.Fatalf("update group: %v", err)
	}
	if err := st.DeleteNavItem(ctx, item.ID); err != nil {
		t.Fatalf("delete item: %v", err)
	}
	if err := st.DeleteNavGroup(ctx, g.ID); err != nil {
		t.Fatalf("delete group: %v", err)
	}
}

func TestMomentsPagesCommentsMedia(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	m, err := st.CreateMoment(ctx, store.MomentInput{Content: "first moment", Images: []string{"https://img.example/a.png"}, Status: "published"})
	if err != nil || m.ContentHTML == "" {
		t.Fatalf("moment: %v %+v", err, m)
	}
	if list, _ := st.ListMoments(ctx, true); len(list) != 1 {
		t.Fatalf("moments = %d", len(list))
	}
	p, err := st.CreatePage(ctx, store.PageInput{Title: "About", Slug: "about", Content: "about us", Status: "published"})
	if err != nil {
		t.Fatalf("page: %v", err)
	}
	if _, err := st.GetPage(ctx, p.Slug, true); err != nil {
		t.Fatalf("get page: %v", err)
	}
	post, err := st.CreatePost(ctx, store.PostInput{Title: "Commented", Content: "body", Status: "published", AllowComments: boolPtr(true)})
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	c, err := st.CreateComment(ctx, post.ID, store.CommentInput{Name: "Alice", Email: "alice@example.com", Content: "nice post"}, "127.0.0.1", "test")
	if err != nil {
		t.Fatalf("comment: %v", err)
	}
	if c.Status != "pending" {
		t.Fatalf("status = %q", c.Status)
	}
	if list, _ := st.ListPostComments(ctx, post.ID); len(list) != 0 {
		t.Fatalf("pending comment leaked")
	}
	if err := st.UpdateCommentStatus(ctx, c.ID, "approved"); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if list, _ := st.ListPostComments(ctx, post.ID); len(list) != 1 {
		t.Fatalf("approved comments = %d", len(list))
	}
	media := &store.Media{Path: "/media/x.png", Filename: "x.png", Size: 12, MIME: "image/png", Width: 1, Height: 1}
	if err := st.CreateMedia(ctx, media); err != nil {
		t.Fatalf("media: %v", err)
	}
	if list, _, err := st.ListMedia(ctx, "x", 1, 10); err != nil || len(list) != 1 {
		t.Fatalf("list media: %v %d", err, len(list))
	}
	if err := st.DeleteMedia(ctx, media.ID); err != nil {
		t.Fatalf("delete media: %v", err)
	}
}

func boolPtr(v bool) *bool { return &v }

func TestSearchArchiveAndStats(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	if _, err := st.CreatePost(ctx, store.PostInput{Title: "Cloudflare Tunnel", Content: "expose home server safely", Status: "published"}); err != nil {
		t.Fatalf("post: %v", err)
	}
	results, err := st.Search(ctx, "cloudflare", 10)
	if err != nil || len(results) == 0 {
		t.Fatalf("search: %v %v", err, results)
	}
	if results[0].Type != "post" {
		t.Fatalf("search type = %q", results[0].Type)
	}
	buckets, err := st.Archive(ctx)
	if err != nil || len(buckets) != 1 {
		t.Fatalf("archive: %v %+v", err, buckets)
	}
	stats, err := st.Stats(ctx)
	if err != nil || stats.Posts != 1 {
		t.Fatalf("stats: %v %+v", err, stats)
	}
}

func TestAPIKeyKindMigrationClearsLegacyCredentials(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.Open(store.Options{Driver: "sqlite", DataDir: dir, RenderMarkdown: markdown.Render})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if _, err := st.CreateAPIKey(ctx, "legacy", "msk_legacy", "hash-legacy", "read", ""); err != nil {
		t.Fatalf("create default-kind key: %v", err)
	}
	if _, err := st.CreateAPIKey(ctx, "App · old", "msk_old", "hash-old", "write", store.APIKeyKindApp); err != nil {
		t.Fatalf("create app key: %v", err)
	}
	apiKeys, err := st.ListAPIKeys(ctx, store.APIKeyKindAPI)
	if err != nil || len(apiKeys) != 1 || apiKeys[0].Kind != store.APIKeyKindAPI {
		t.Fatalf("api keys before downgrade = %+v, %v", apiKeys, err)
	}
	appKeys, err := st.ListAPIKeys(ctx, store.APIKeyKindApp)
	if err != nil || len(appKeys) != 1 || appKeys[0].Kind != store.APIKeyKindApp || appKeys[0].Name != "App · old" {
		t.Fatalf("app keys before downgrade = %+v, %v", appKeys, err)
	}
	if err := st.DeleteAPIKey(ctx, appKeys[0].ID, store.APIKeyKindAPI); err != store.ErrNotFound {
		t.Fatalf("cross-kind delete = %v, want ErrNotFound", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	// Simulate a pre-v9 database: no kind column, migration 9 not recorded,
	// and legacy credentials still present.
	raw, err := sql.Open("sqlite", "file:"+filepath.Join(dir, "mote.db"))
	if err != nil {
		t.Fatalf("open raw sqlite: %v", err)
	}
	if _, err := raw.ExecContext(ctx, `ALTER TABLE api_keys DROP COLUMN kind`); err != nil {
		t.Fatalf("drop kind column: %v", err)
	}
	if _, err := raw.ExecContext(ctx, `DELETE FROM schema_migrations WHERE version >= 9`); err != nil {
		t.Fatalf("unrecord migration 9: %v", err)
	}
	if err := raw.Close(); err != nil {
		t.Fatalf("close raw sqlite: %v", err)
	}

	st, err = store.Open(store.Options{Driver: "sqlite", DataDir: dir, RenderMarkdown: markdown.Render})
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer st.Close()
	for _, kind := range []string{store.APIKeyKindAPI, store.APIKeyKindApp} {
		keys, err := st.ListAPIKeys(ctx, kind)
		if err != nil {
			t.Fatalf("list %s after migration: %v", kind, err)
		}
		if len(keys) != 0 {
			t.Fatalf("%s keys survived v9 migration: %+v", kind, keys)
		}
	}
	created, err := st.CreateAPIKey(ctx, "fresh", "msk_fresh", "hash-fresh", "write", store.APIKeyKindApp)
	if err != nil || created.Kind != store.APIKeyKindApp {
		t.Fatalf("create app key after migration = %+v, %v", created, err)
	}
}

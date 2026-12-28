package store_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/usxs/mote/internal/markdown"
	"github.com/usxs/mote/internal/store"
)

func searchDocCount(t *testing.T, st *store.Store, kind string, refID int64) int {
	t.Helper()
	var n int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM search_docs WHERE kind = ? AND ref_id = ?`, kind, refID).Scan(&n); err != nil {
		t.Fatalf("count search_docs: %v", err)
	}
	return n
}

func searchDocField(t *testing.T, st *store.Store, kind string, refID int64, col string) string {
	t.Helper()
	if col != "title" && col != "body" && col != "excerpt" && col != "group_name" {
		t.Fatalf("unsupported search_docs column %q", col)
	}
	var value string
	err := st.DB().QueryRow(`SELECT `+col+` FROM search_docs WHERE kind = ? AND ref_id = ?`, kind, refID).Scan(&value)
	if err == sql.ErrNoRows {
		return ""
	}
	if err != nil {
		t.Fatalf("read search_docs.%s: %v", col, err)
	}
	return value
}

func ftsMatchCount(t *testing.T, st *store.Store, term string) int {
	t.Helper()
	var n int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM search_fts WHERE search_fts MATCH ?`, `"`+term+`"`).Scan(&n); err != nil {
		t.Fatalf("query search_fts %q: %v", term, err)
	}
	return n
}

func TestIncrementalSearchIndexPostLifecycle(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)

	post, err := st.CreatePost(ctx, store.PostInput{
		Slug:    "search-sync-post",
		Title:   "Zebrafish Guide",
		Content: "An incremental zebrafish story",
		Status:  "published",
	})
	if err != nil {
		t.Fatalf("create post: %v", err)
	}
	if searchDocCount(t, st, "post", post.ID) != 1 {
		t.Fatal("published post was not indexed")
	}
	if body := searchDocField(t, st, "post", post.ID, "body"); !strings.Contains(body, "zebrafish") {
		t.Fatalf("post body not indexed: %q", body)
	}
	if ftsMatchCount(t, st, "zebrafish") != 1 {
		t.Fatal("FTS trigger did not index new post")
	}

	updated, err := st.UpdatePost(ctx, post.ID, store.PostInput{
		Slug:    "search-sync-post",
		Title:   "Octopus Guide",
		Content: "Now an octopus story",
		Status:  "published",
	})
	if err != nil {
		t.Fatalf("update post: %v", err)
	}
	if updated.ID != post.ID {
		t.Fatalf("updated id = %d", updated.ID)
	}
	if body := searchDocField(t, st, "post", post.ID, "body"); !strings.Contains(body, "octopus") || strings.Contains(body, "zebrafish") {
		t.Fatalf("post body was not updated incrementally: %q", body)
	}
	if ftsMatchCount(t, st, "octopus") != 1 || ftsMatchCount(t, st, "zebrafish") != 0 {
		t.Fatal("FTS update trigger left stale post content")
	}

	// Moving to draft removes the document instead of leaving a stale hit.
	if _, err := st.UpdatePost(ctx, post.ID, store.PostInput{
		Slug: "search-sync-post", Title: "Octopus Guide", Content: "Now an octopus story", Status: "draft",
	}); err != nil {
		t.Fatalf("draft post: %v", err)
	}
	if searchDocCount(t, st, "post", post.ID) != 0 || ftsMatchCount(t, st, "octopus") != 0 {
		t.Fatal("draft post stayed in the search index")
	}

	if _, err := st.UpdatePost(ctx, post.ID, store.PostInput{
		Slug: "search-sync-post", Title: "Octopus Guide", Content: "Now an octopus story", Status: "published",
	}); err != nil {
		t.Fatalf("republish post: %v", err)
	}
	if err := st.DeletePost(ctx, post.ID); err != nil {
		t.Fatalf("delete post: %v", err)
	}
	if searchDocCount(t, st, "post", post.ID) != 0 || ftsMatchCount(t, st, "octopus") != 0 {
		t.Fatal("deleted post stayed in the search index")
	}
}

func TestIncrementalSearchIndexPagesMomentsAndNav(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)

	page, err := st.CreatePage(ctx, store.PageInput{
		Title: "Pelican Page", Slug: "pelican", Content: "pelican page body", Status: "published",
	})
	if err != nil {
		t.Fatalf("create page: %v", err)
	}
	if searchDocCount(t, st, "page", page.ID) != 1 || ftsMatchCount(t, st, "pelican") != 1 {
		t.Fatal("published page was not indexed incrementally")
	}
	if _, err := st.UpdatePage(ctx, page.ID, store.PageInput{
		Title: "Flamingo Page", Slug: "flamingo", Content: "flamingo page body", Status: "published",
	}); err != nil {
		t.Fatalf("update page: %v", err)
	}
	if ftsMatchCount(t, st, "flamingo") != 1 || ftsMatchCount(t, st, "pelican") != 0 {
		t.Fatal("page update did not refresh the FTS index")
	}
	if err := st.DeletePage(ctx, page.ID); err != nil {
		t.Fatalf("delete page: %v", err)
	}
	if searchDocCount(t, st, "page", page.ID) != 0 || ftsMatchCount(t, st, "flamingo") != 0 {
		t.Fatal("deleted page stayed in the search index")
	}

	moment, err := st.CreateMoment(ctx, store.MomentInput{Content: "wolverine moment", Status: "published"})
	if err != nil {
		t.Fatalf("create moment: %v", err)
	}
	if searchDocCount(t, st, "moment", moment.ID) != 1 || ftsMatchCount(t, st, "wolverine") != 1 {
		t.Fatal("published moment was not indexed incrementally")
	}
	if _, err := st.UpdateMoment(ctx, moment.ID, store.MomentInput{Content: "badger moment", Status: "published"}); err != nil {
		t.Fatalf("update moment: %v", err)
	}
	if ftsMatchCount(t, st, "badger") != 1 || ftsMatchCount(t, st, "wolverine") != 0 {
		t.Fatal("moment update did not refresh the FTS index")
	}
	if _, err := st.UpdateMoment(ctx, moment.ID, store.MomentInput{Content: "badger moment", Status: "draft"}); err != nil {
		t.Fatalf("draft moment: %v", err)
	}
	if searchDocCount(t, st, "moment", moment.ID) != 0 || ftsMatchCount(t, st, "badger") != 0 {
		t.Fatal("draft moment stayed in the search index")
	}
	if err := st.DeleteMoment(ctx, moment.ID); err != nil {
		t.Fatalf("delete moment: %v", err)
	}

	group, err := st.CreateNavGroup(ctx, "First Group", "first-group", "first", false)
	if err != nil {
		t.Fatalf("create nav group: %v", err)
	}
	item, err := st.CreateNavItem(ctx, store.NavItemInput{
		GroupID: group.ID, Name: "Narwhal", URL: "https://example.com/narwhal", Description: "sea unicorn",
	})
	if err != nil {
		t.Fatalf("create nav item: %v", err)
	}
	if searchDocCount(t, st, "nav", item.ID) != 1 {
		t.Fatal("nav item was not indexed incrementally")
	}
	if groupName := searchDocField(t, st, "nav", item.ID, "group_name"); groupName != "First Group" {
		t.Fatalf("nav group_name = %q", groupName)
	}
	if ftsMatchCount(t, st, "Narwhal") != 1 {
		t.Fatal("new nav item missing from FTS")
	}

	// Renaming the group refreshes documents for every item in it.
	if _, err := st.UpdateNavGroup(ctx, group.ID, "Renamed Group", "first-group", "first", nil, nil); err != nil {
		t.Fatalf("rename nav group: %v", err)
	}
	if groupName := searchDocField(t, st, "nav", item.ID, "group_name"); groupName != "Renamed Group" {
		t.Fatalf("renamed nav group_name = %q", groupName)
	}
	if body := searchDocField(t, st, "nav", item.ID, "body"); !strings.Contains(body, "Renamed Group") {
		t.Fatalf("renamed group not reflected in nav body: %q", body)
	}
	if ftsMatchCount(t, st, "Renamed") != 1 {
		t.Fatal("renamed group not refreshed in FTS")
	}

	if _, err := st.UpdateNavItem(ctx, item.ID, store.NavItemInput{
		Name: "Orca", URL: "https://example.com/orca", Description: "black and white",
	}); err != nil {
		t.Fatalf("update nav item: %v", err)
	}
	if searchDocField(t, st, "nav", item.ID, "title") != "Orca" || ftsMatchCount(t, st, "Orca") != 1 {
		t.Fatal("nav item update did not refresh search")
	}
	if err := st.ReorderNav(ctx, store.NavReorder{GroupIDs: []int64{group.ID}, ItemIDs: []int64{item.ID}}); err != nil {
		t.Fatalf("reorder nav: %v", err)
	}
	if searchDocCount(t, st, "nav", item.ID) != 1 {
		t.Fatal("reordering nav dropped its search document")
	}

	second, err := st.CreateNavItem(ctx, store.NavItemInput{
		GroupID: group.ID, Name: "Second", URL: "https://example.com/second", Description: "second item",
	})
	if err != nil {
		t.Fatalf("create second nav item: %v", err)
	}
	if err := st.DeleteNavGroup(ctx, group.ID); err != nil {
		t.Fatalf("delete nav group: %v", err)
	}
	if searchDocCount(t, st, "nav", item.ID) != 0 || searchDocCount(t, st, "nav", second.ID) != 0 {
		t.Fatal("deleting a nav group left item documents behind")
	}
	if ftsMatchCount(t, st, "Orca") != 0 || ftsMatchCount(t, st, "Second") != 0 {
		t.Fatal("deleting a nav group left FTS entries behind")
	}

	otherGroup, err := st.CreateNavGroup(ctx, "Other Group", "other-group", "", false)
	if err != nil {
		t.Fatalf("create other nav group: %v", err)
	}
	other, err := st.CreateNavItem(ctx, store.NavItemInput{
		GroupID: otherGroup.ID, Name: "Single", URL: "https://example.com/single",
	})
	if err != nil {
		t.Fatalf("create single nav item: %v", err)
	}
	if err := st.DeleteNavItem(ctx, other.ID); err != nil {
		t.Fatalf("delete nav item: %v", err)
	}
	if searchDocCount(t, st, "nav", other.ID) != 0 || ftsMatchCount(t, st, "Single") != 0 {
		t.Fatal("deleted nav item stayed in search")
	}
}

func TestSearchMigrationV11InstallsIncrementalTriggers(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.Open(store.Options{Driver: "sqlite", DataDir: dir, RenderMarkdown: markdown.Render})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	post, err := st.CreatePost(ctx, store.PostInput{
		Slug: "migration-v11", Title: "Old Trigger Snapshot", Content: "original quokka body", Status: "published",
	})
	if err != nil {
		t.Fatalf("create post: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	// Simulate a pre-v11 database without the maintenance triggers.
	raw, err := sql.Open("sqlite", "file:"+filepath.Join(dir, "mote.db"))
	if err != nil {
		t.Fatalf("open raw sqlite: %v", err)
	}
	for _, stmt := range []string{
		`DROP TRIGGER IF EXISTS search_docs_ai`,
		`DROP TRIGGER IF EXISTS search_docs_ad`,
		`DROP TRIGGER IF EXISTS search_docs_au`,
		`DELETE FROM schema_migrations WHERE version >= 11`,
	} {
		if _, err := raw.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("downgrade v11 (%s): %v", stmt, err)
		}
	}
	if err := raw.Close(); err != nil {
		t.Fatalf("close raw sqlite: %v", err)
	}

	st, err = store.Open(store.Options{Driver: "sqlite", DataDir: dir, RenderMarkdown: markdown.Render})
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer st.Close()
	var version int
	if err := st.DB().QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&version); err != nil || version < 16 {
		t.Fatalf("migration version = %d, err = %v", version, err)
	}
	var triggerCount int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'trigger' AND name IN ('search_docs_ai', 'search_docs_ad', 'search_docs_au')`).Scan(&triggerCount); err != nil || triggerCount != 3 {
		t.Fatalf("trigger count = %d, err = %v", triggerCount, err)
	}
	if _, err := st.UpdatePost(ctx, post.ID, store.PostInput{
		Slug: "migration-v11", Title: "New Trigger Snapshot", Content: "updated bilby body", Status: "published",
	}); err != nil {
		t.Fatalf("update post after migration: %v", err)
	}
	if ftsMatchCount(t, st, "bilby") != 1 || ftsMatchCount(t, st, "quokka") != 0 {
		t.Fatal("reinstalled triggers did not maintain FTS after migration")
	}
}

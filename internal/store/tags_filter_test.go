package store_test

import (
	"context"
	"testing"

	"github.com/usxs/mote/internal/store"
)

func TestListPostsRequiresAllSelectedTags(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)

	cat, err := st.CreateCategory(ctx, "技术", "tech", "", 1)
	if err != nil {
		t.Fatalf("create category: %v", err)
	}
	mk := func(slug string, tags []string, categoryID *int64) {
		t.Helper()
		if _, err := st.CreatePost(ctx, store.PostInput{
			Slug: slug, Title: slug, Content: "body", Tags: tags,
			CategoryID: categoryID, Status: "published", PublishedAt: 1700000000,
		}); err != nil {
			t.Fatalf("create %s: %v", slug, err)
		}
	}
	mk("both", []string{"Go", "Web"}, &cat.ID)
	mk("go-only", []string{"Go"}, &cat.ID)
	mk("web-only", []string{"Web"}, nil)

	list, meta, err := st.ListPosts(ctx, store.ListOptions{Page: 1, Limit: 10, Tags: []string{"go", "web"}}, true)
	if err != nil {
		t.Fatalf("list both tags: %v", err)
	}
	if meta.Total != 1 || len(list) != 1 || list[0].Slug != "both" {
		t.Fatalf("both tags result = total %d, %+v", meta.Total, list)
	}

	list, _, err = st.ListPosts(ctx, store.ListOptions{Page: 1, Limit: 10, Category: "tech", Tags: []string{"go", "web"}}, true)
	if err != nil || len(list) != 1 || list[0].Slug != "both" {
		t.Fatalf("category + tags result = %v, %+v", err, list)
	}
	list, _, err = st.ListPosts(ctx, store.ListOptions{Page: 1, Limit: 10, Category: "tech", Tags: []string{"web"}}, true)
	if err != nil || len(list) != 1 || list[0].Slug != "both" {
		t.Fatalf("category + one matching tag result = %v, %+v", err, list)
	}
}

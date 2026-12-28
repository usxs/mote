package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/usxs/mote/internal/store"
)

func TestListTagsCountsAndOrdering(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)

	now := time.Now().Unix()
	if _, err := st.CreateTag(ctx, "Empty", "empty"); err != nil {
		t.Fatalf("create empty tag: %v", err)
	}
	create := func(slug string, in store.PostInput) *store.Post {
		t.Helper()
		in.Slug = slug
		in.Title = slug
		in.Content = "body"
		if in.Status == "" {
			in.Status = "published"
		}
		if in.PublishedAt == 0 {
			in.PublishedAt = now - 1000
		}
		p, err := st.CreatePost(ctx, in)
		if err != nil {
			t.Fatalf("create %s: %v", slug, err)
		}
		return p
	}

	create("pub-go", store.PostInput{Tags: []string{"Go", "Web", "Beta"}})
	create("pub-encrypted", store.PostInput{
		Tags: []string{"Go", "Alpha"}, Encrypted: true, EncPassword: "secret",
	})
	create("pub-pinned", store.PostInput{Tags: []string{"Go", "Pinned"}, Pinned: true})
	create("draft", store.PostInput{Tags: []string{"Go", "Draft"}, Status: "draft"})
	create("hidden", store.PostInput{Tags: []string{"Go", "Hidden"}, Hidden: true})
	create("future", store.PostInput{Tags: []string{"Go", "Future"}, PublishedAt: now + 3600})
	deleted := create("deleted", store.PostInput{Tags: []string{"Go", "Deleted"}})
	if err := st.DeletePost(ctx, deleted.ID); err != nil {
		t.Fatalf("soft delete: %v", err)
	}

	type tagCount struct {
		name  string
		count int
	}
	got := func(public bool) []tagCount {
		t.Helper()
		tags, err := st.ListTags(ctx, public)
		if err != nil {
			t.Fatalf("ListTags(public=%v): %v", public, err)
		}
		out := make([]tagCount, 0, len(tags))
		for _, tag := range tags {
			out = append(out, tagCount{name: tag.Name, count: tag.PostCount})
		}
		return out
	}

	// Public ListTags has always excluded tags with zero published posts (the
	// original WHERE on the LEFT-JOINed posts table made the join inner).
	publicWant := []tagCount{
		{"Go", 3},
		{"Alpha", 1}, {"Beta", 1}, {"Pinned", 1}, {"Web", 1},
	}
	adminWant := []tagCount{
		{"Go", 6},
		{"Alpha", 1}, {"Beta", 1}, {"Draft", 1}, {"Future", 1}, {"Hidden", 1}, {"Pinned", 1}, {"Web", 1},
		{"Deleted", 0}, {"Empty", 0},
	}

	for _, tc := range []struct {
		name   string
		public bool
		want   []tagCount
	}{
		{"public", true, publicWant},
		{"admin", false, adminWant},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gotTags := got(tc.public)
			if len(gotTags) != len(tc.want) {
				t.Fatalf("got %d tags %+v, want %d %+v", len(gotTags), gotTags, len(tc.want), tc.want)
			}
			for i := range tc.want {
				if gotTags[i] != tc.want[i] {
					t.Errorf("tag[%d] = %+v, want %+v (all=%+v)", i, gotTags[i], tc.want[i], gotTags)
				}
			}
		})
	}
}

package store_test

import (
	"context"
	"testing"

	"github.com/usxs/mote/internal/store"
)

func TestSearchFindsChineseSubstring(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	post, err := st.CreatePost(ctx, store.PostInput{
		Title:   "一次轻量搜索实验",
		Content: "Mote 使用 SQLite FTS5 建立全文索引。",
		Status:  "published",
	})
	if err != nil {
		t.Fatalf("create post: %v", err)
	}
	if post.Status != "published" {
		t.Fatalf("status = %q", post.Status)
	}
	results, err := st.Search(ctx, "搜索实验", 10)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected a search result")
	}
	if results[0].Type != "post" || results[0].Slug != post.Slug {
		t.Fatalf("unexpected result: %#v", results[0])
	}

	// Short queries fall back to LIKE and must still work.
	short, err := st.Search(ctx, "实验", 10)
	if err != nil {
		t.Fatalf("short search: %v", err)
	}
	if len(short) == 0 {
		t.Fatal("expected short search result")
	}
}

func TestMediaVariantsRoundTrip(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	m := &store.Media{
		Path: "/media/abc-640.webp", Filename: "photo.jpg", MIME: "image/webp",
		Size: 1234, Width: 640, Height: 480,
		Variants: []store.MediaVariant{
			{Width: 320, Height: 240, Path: "/media/abc-320.webp", Size: 400},
			{Width: 640, Height: 480, Path: "/media/abc-640.webp", Size: 1234},
		},
		Thumbnail: "/media/abc-320.webp",
	}
	if err := st.CreateMedia(ctx, m); err != nil {
		t.Fatalf("create media: %v", err)
	}
	got, err := st.GetMedia(ctx, m.ID)
	if err != nil {
		t.Fatalf("get media: %v", err)
	}
	if len(got.Variants) != 2 || got.Thumbnail != "/media/abc-320.webp" {
		t.Fatalf("variants = %#v thumbnail = %q", got.Variants, got.Thumbnail)
	}
}

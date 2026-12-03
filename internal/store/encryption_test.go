package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/usxs/mote/internal/store"
)

func TestEncryptedPostLifecycle(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	post, err := st.CreatePost(ctx, store.PostInput{
		Slug:        "private-note",
		Title:       "一封私密的信",
		Content:     "这是一段只应该出现在密文里的正文。",
		Status:      "published",
		Encrypted:   true,
		EncPassword: "open-sesame",
		EncHint:     "一句暗号",
	})
	if err != nil {
		t.Fatalf("create encrypted post: %v", err)
	}
	if !post.Encrypted || !post.Locked || post.ContentHTML != "" {
		t.Fatalf("encrypted post leaked html: %#v", post)
	}
	if post.Excerpt != "一句暗号" {
		t.Fatalf("excerpt = %q", post.Excerpt)
	}

	public, err := st.GetPost(ctx, "private-note", true)
	if err != nil {
		t.Fatalf("public get: %v", err)
	}
	if !public.Locked || public.Content != "" || public.ContentHTML != "" {
		t.Fatalf("public encrypted post leaked body: %#v", public)
	}
	plain, err := public.Decrypt("open-sesame")
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if plain != "这是一段只应该出现在密文里的正文。" {
		t.Fatalf("plaintext = %q", plain)
	}
	if _, err := public.Decrypt("wrong"); !errors.Is(err, store.ErrWrongPassword) {
		t.Fatalf("wrong password error = %v", err)
	}

	// Metadata-only edits must keep the ciphertext intact.
	updated, err := st.UpdatePost(ctx, post.ID, store.PostInput{
		Title:     "一封改过标题的信",
		Status:    "published",
		Encrypted: true,
	})
	if err != nil {
		t.Fatalf("metadata update: %v", err)
	}
	if updated.ID != post.ID || updated.Title != "一封改过标题的信" {
		t.Fatalf("updated post = %#v", updated)
	}
	stillPlain, err := updated.Decrypt("open-sesame")
	if err != nil || stillPlain != "这是一段只应该出现在密文里的正文。" {
		t.Fatalf("decrypt after metadata update = %q, %v", stillPlain, err)
	}

	// Turning encryption off requires the password and restores the body.
	clear, err := st.UpdatePost(ctx, post.ID, store.PostInput{
		Title:       "一封公开的信",
		Status:      "published",
		Encrypted:   false,
		EncPassword: "open-sesame",
	})
	if err != nil {
		t.Fatalf("disable encryption: %v", err)
	}
	if clear.Encrypted || clear.Content == "" || clear.ContentHTML == "" {
		t.Fatalf("decrypted post = %#v", clear)
	}
	if _, err := st.UpdatePost(ctx, post.ID, store.PostInput{
		Title: "一封公开的信", Status: "published", Encrypted: true,
	}); !errors.Is(err, store.ErrPasswordRequired) {
		t.Fatalf("encrypt without password error = %v", err)
	}
}

func TestHiddenPostIsExcludedFromPublicAndSearch(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	hidden, err := st.CreatePost(ctx, store.PostInput{
		Slug:    "hidden-draft",
		Title:   "隐藏的松树实验",
		Content: "公开列表不应该出现这段内容。",
		Status:  "published",
		Hidden:  true,
	})
	if err != nil {
		t.Fatalf("create hidden post: %v", err)
	}
	if _, err := st.GetPost(ctx, hidden.Slug, true); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("public hidden get error = %v", err)
	}
	if got, err := st.GetPost(ctx, hidden.Slug, false); err != nil || got.ID != hidden.ID {
		t.Fatalf("admin hidden get = %#v, %v", got, err)
	}
	items, _, err := st.ListPosts(ctx, store.ListOptions{Limit: 10}, true)
	if err != nil {
		t.Fatalf("list public posts: %v", err)
	}
	for _, item := range items {
		if item.ID == hidden.ID {
			t.Fatal("hidden post appeared in public list")
		}
	}
	results, err := st.Search(ctx, "隐藏的松树实验", 10)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	for _, result := range results {
		if result.Slug == hidden.Slug {
			t.Fatal("hidden post appeared in search")
		}
	}
}

package server

import (
	"strings"
	"testing"

	"github.com/usxs/mote/internal/store"
)

func TestDefaultCoverPathDeterministic(t *testing.T) {
	cases := []struct {
		post store.Post
		want string
	}{
		{post: store.Post{ID: 1}, want: "/assets/covers/cover-2.svg"},
		{post: store.Post{ID: 2}, want: "/assets/covers/cover-3.svg"},
		{post: store.Post{ID: 3}, want: "/assets/covers/cover-1.svg"},
	}
	for _, tc := range cases {
		if got := defaultCoverPath(tc.post); got != tc.want {
			t.Fatalf("defaultCoverPath(%+v) = %q, want %q", tc.post, got, tc.want)
		}
	}

	slugOnly := store.Post{Slug: "hello-world"}
	first := defaultCoverPath(slugOnly)
	if second := defaultCoverPath(slugOnly); first != second {
		t.Fatalf("slug fallback is not deterministic: %q != %q", first, second)
	}
	if !strings.HasPrefix(first, "/assets/covers/cover-") {
		t.Fatalf("slug fallback returned unexpected path: %q", first)
	}
}

func TestApplyDefaultCoverPrecedence(t *testing.T) {
	post := store.Post{ID: 1}
	applyDefaultCover(&post, SiteConfig{DefaultCover: true})
	if post.Cover != "/assets/covers/cover-2.svg" {
		t.Fatalf("empty cover was not filled: %q", post.Cover)
	}

	custom := store.Post{ID: 1, Cover: "https://example.com/custom.webp"}
	applyDefaultCover(&custom, SiteConfig{DefaultCover: true})
	if custom.Cover != "https://example.com/custom.webp" {
		t.Fatalf("custom cover was overwritten: %q", custom.Cover)
	}

	disabled := store.Post{ID: 1}
	applyDefaultCover(&disabled, SiteConfig{DefaultCover: false})
	if disabled.Cover != "" {
		t.Fatalf("disabled option changed an empty cover: %q", disabled.Cover)
	}
}

func TestSiteSettingsMapIncludesDefaultCover(t *testing.T) {
	settings := siteSettingsMap(SiteConfig{DefaultCover: true})
	if got := settings["site.default_cover"]; got != "1" {
		t.Fatalf("site.default_cover = %q, want 1", got)
	}
}

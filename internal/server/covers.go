package server

import (
	"fmt"
	"strings"

	"github.com/usxs/mote/internal/store"
)

const defaultCoverCount = 3

// defaultCoverPath picks one of the embedded preset covers deterministically.
// A post keeps the same preset across requests without storing anything extra.
func defaultCoverPath(post store.Post) string {
	id := post.ID
	if id <= 0 {
		var hash uint32
		for _, r := range post.Slug {
			hash = hash*31 + uint32(r)
		}
		id = int64(hash)
	}
	index := id % int64(defaultCoverCount)
	if index < 0 {
		index = -index
	}
	return fmt.Sprintf("/assets/covers/cover-%d.svg", index+1)
}

// applyDefaultCover fills an empty cover when the site option is enabled.
// A custom cover always wins, and disabling the option never clears it.
func applyDefaultCover(post *store.Post, sc SiteConfig) {
	if post == nil || !sc.DefaultCover || strings.TrimSpace(post.Cover) != "" {
		return
	}
	post.Cover = defaultCoverPath(*post)
}

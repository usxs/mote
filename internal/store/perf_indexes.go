package store

import (
	"context"
	"fmt"
	"strings"
)

// migrateV17 adds composite indexes for the public and admin post lists.
//
// Both queries filter deleted_at = 0 and order by pinned DESC followed by a
// timestamp/id pair. Matching those prefixes lets SQLite/MySQL return rows in
// index order without a temporary B-tree sort, while also covering the
// matching COUNT(*) queries. For the public list the index additionally
// covers the published_at range used by tag counts and public pagination.
//
// NOTE: registration in Migrate's migrations slice (internal/store/store.go)
// is intentionally left to the caller because that file is shared with other
// in-flight work. Append `s.migrateV17` immediately after `s.migrateV16`.
func (s *Store) migrateV17(ctx context.Context) error {
	if s.dialect == "mysql" {
		for _, stmt := range []string{
			`CREATE INDEX idx_posts_public_list ON posts (deleted_at, status, hidden, pinned, published_at, id)`,
			`CREATE INDEX idx_posts_admin_list ON posts (deleted_at, pinned, updated_at, id)`,
		} {
			if _, err := s.db.ExecContext(ctx, stmt); err != nil &&
				!strings.Contains(strings.ToLower(err.Error()), "duplicate key name") {
				return fmt.Errorf("migrate v17 index: %w", err)
			}
		}
		return nil
	}
	for _, stmt := range []string{
		`CREATE INDEX IF NOT EXISTS idx_posts_public_list ON posts (deleted_at, status, hidden, pinned, published_at, id)`,
		`CREATE INDEX IF NOT EXISTS idx_posts_admin_list ON posts (deleted_at, pinned, updated_at, id)`,
	} {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migrate v17 index: %w", err)
		}
	}
	// Without statistics SQLite's planner prefers idx_posts_status plus a
	// temporary sort for the public list. Analyze only the affected tables so
	// the new composite indexes are selected deterministically.
	for _, table := range []string{"posts", "post_tags", "tags"} {
		if _, err := s.db.ExecContext(ctx, `ANALYZE `+table); err != nil {
			return fmt.Errorf("migrate v17 analyze %s: %w", table, err)
		}
	}
	return nil
}

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// SlugTaken reports whether any row of the requested content kind already uses
// slug. Recycled (soft-deleted) rows are included so imports never collide with
// slugs that are still reserved in the database. kind must be "post" or "page".
func (s *Store) SlugTaken(ctx context.Context, kind, slug string) (bool, error) {
	var table string
	switch kind {
	case "post":
		table = "posts"
	case "page":
		table = "pages"
	default:
		return false, fmt.Errorf("store: invalid slug kind %q", kind)
	}
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM `+table+` WHERE slug = ? LIMIT 1`, slug).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

package store

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/usxs/mote/internal/textutil"
)

// Search uses SQLite FTS5 when available. Queries shorter than one trigram
// (three runes) and MySQL fall back to the portable LIKE implementation.
func (s *Store) Search(ctx context.Context, query string, limit int) ([]SearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return []SearchResult{}, nil
	}
	if limit < 1 || limit > 50 {
		limit = 5
	}
	if s.fts && !s.searchStale.Load() && utf8.RuneCountInString(query) >= 3 {
		items, err := s.searchIndexed(ctx, query, limit)
		if err == nil && len(items) > 0 {
			return items, nil
		}
		// An FTS syntax/availability problem, or a zero-hit trigram tokenizer
		// fallback, must not take the public search endpoint down. The LIKE
		// path also covers deployments whose SQLite lacks trigram support.
	}
	return s.searchLike(ctx, query, limit)
}

func (s *Store) searchIndexed(ctx context.Context, query string, limit int) ([]SearchResult, error) {
	// Treat the whole input as one phrase. Doubling embedded quotes keeps the
	// expression valid without letting visitors inject FTS operators.
	phrase := `"` + strings.ReplaceAll(query, `"`, `""`) + `"`
	rows, err := s.db.QueryContext(ctx, `
		SELECT d.kind, d.title, d.slug, d.url, d.excerpt, d.group_name, d.published_at
		FROM search_fts f
		JOIN search_docs d ON d.id = f.rowid
		WHERE search_fts MATCH ?
			AND (d.published_at = 0 OR d.published_at <= ?)
		ORDER BY bm25(search_fts), d.published_at DESC
		LIMIT ?`, phrase, time.Now().Unix(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SearchResult{}
	for rows.Next() {
		var (
			item      SearchResult
			slug      sql.NullString
			groupName sql.NullString
		)
		if err := rows.Scan(&item.Type, &item.Title, &slug, &item.URL, &item.Excerpt, &groupName, &item.CreatedAt); err != nil {
			return nil, err
		}
		item.Slug = slug.String
		item.Group = groupName.String
		out = append(out, item)
	}
	return out, rows.Err()
}

// RebuildSearch performs a full rebuild of the derived search_docs table and
// the external-content FTS index. Normal writes update only the affected
// search_docs rows (see search_sync.go), and the SQLite FTS triggers keep
// search_fts in sync; this full path remains for startup repair and imports.
func (s *Store) RebuildSearch(ctx context.Context) error {
	if !s.fts {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM search_docs`); err != nil {
		return err
	}
	insert := func(kind string, refID int64, slug, title, body, excerpt, url, group string, publishedAt int64) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO search_docs (kind, ref_id, slug, title, body, excerpt, url, group_name, published_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			kind, refID, slug, title, body, excerpt, url, group, publishedAt)
		return err
	}

	postRows, err := tx.QueryContext(ctx, `
		SELECT id, slug, title, excerpt, content, published_at
		FROM posts WHERE deleted_at = 0 AND status = 'published' AND hidden = 0 AND encrypted = 0`)
	if err != nil {
		return err
	}
	for postRows.Next() {
		var (
			id, publishedAt int64
			slug, title     string
			excerpt, body   string
		)
		if err := postRows.Scan(&id, &slug, &title, &excerpt, &body, &publishedAt); err != nil {
			postRows.Close()
			return err
		}
		if err := insert("post", id, slug, title, excerpt+"\n"+body, excerpt, "/post/"+slug, "", publishedAt); err != nil {
			postRows.Close()
			return err
		}
	}
	if err := postRows.Err(); err != nil {
		postRows.Close()
		return err
	}
	postRows.Close()

	pageRows, err := tx.QueryContext(ctx, `
		SELECT id, slug, title, content, updated_at FROM pages WHERE deleted_at = 0 AND status = 'published' AND hidden = 0`)
	if err != nil {
		return err
	}
	for pageRows.Next() {
		var (
			id, updatedAt int64
			slug, title   string
			body          string
		)
		if err := pageRows.Scan(&id, &slug, &title, &body, &updatedAt); err != nil {
			pageRows.Close()
			return err
		}
		if err := insert("page", id, slug, title, body, textutil.Excerpt(body, 160), "/page/"+slug, "", updatedAt); err != nil {
			pageRows.Close()
			return err
		}
	}
	if err := pageRows.Err(); err != nil {
		pageRows.Close()
		return err
	}
	pageRows.Close()

	momentRows, err := tx.QueryContext(ctx, `
		SELECT id, content, created_at FROM moments WHERE deleted_at = 0 AND status = 'published' AND hidden = 0`)
	if err != nil {
		return err
	}
	for momentRows.Next() {
		var (
			id, createdAt int64
			body          string
		)
		if err := momentRows.Scan(&id, &body, &createdAt); err != nil {
			momentRows.Close()
			return err
		}
		if err := insert("moment", id, strconv.FormatInt(id, 10), "瞬间", body,
			textutil.Excerpt(body, 160), "/moments", "", createdAt); err != nil {
			momentRows.Close()
			return err
		}
	}
	if err := momentRows.Err(); err != nil {
		momentRows.Close()
		return err
	}
	momentRows.Close()

	navRows, err := tx.QueryContext(ctx, `
		SELECT i.id, i.name, i.url, i.description, g.name
		FROM nav_items i JOIN nav_groups g ON g.id = i.group_id`)
	if err != nil {
		return err
	}
	for navRows.Next() {
		var (
			id        int64
			name, url string
			desc      string
			group     string
		)
		if err := navRows.Scan(&id, &name, &url, &desc, &group); err != nil {
			navRows.Close()
			return err
		}
		body := strings.Join([]string{name, desc, url, group}, "\n")
		if err := insert("nav", id, "", name, body, desc, url, group, 0); err != nil {
			navRows.Close()
			return err
		}
	}
	if err := navRows.Err(); err != nil {
		navRows.Close()
		return err
	}
	navRows.Close()

	if _, err := tx.ExecContext(ctx, `INSERT INTO search_fts(search_fts) VALUES('rebuild')`); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "no such table") {
			s.fts = false
			return nil
		}
		return fmt.Errorf("rebuild search index: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.searchStale.Store(false)
	return nil
}

// RebuildSearchBestEffort is the startup/import repair entry point. Ordinary
// content mutations refresh their own search_docs rows and do not call this.
func (s *Store) RebuildSearchBestEffort(ctx context.Context) {
	_ = s.RebuildSearch(ctx)
}

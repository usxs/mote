package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/usxs/mote/internal/textutil"
)

type searchDocument struct {
	Kind        string
	RefID       int64
	Slug        string
	Title       string
	Body        string
	Excerpt     string
	URL         string
	GroupName   string
	PublishedAt int64
}

// syncSearchDocumentBestEffort refreshes one derived search document after a
// mutation. Search freshness matters, but an index error must not reject the
// content write that already succeeded.
func (s *Store) syncSearchDocumentBestEffort(ctx context.Context, kind string, refID int64) {
	if !s.fts {
		return
	}
	// The surrounding write has already committed; finish the index refresh
	// even if the request is canceled while the response is being sent.
	syncCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-syncCtx.Done():
				s.searchStale.Store(true)
				return
			case <-time.After(time.Duration(attempt*50) * time.Millisecond):
			}
		}
		if lastErr = s.syncSearchDocument(syncCtx, kind, refID); lastErr == nil {
			return
		}
	}
	// Keep serving correct results from the portable LIKE path instead of a
	// stale FTS index until a full rebuild succeeds.
	s.searchStale.Store(true)
}

func (s *Store) syncSearchDocument(ctx context.Context, kind string, refID int64) error {
	if !s.fts {
		return nil
	}
	doc, err := s.loadSearchDocument(ctx, kind, refID)
	if err != nil {
		return err
	}
	if doc == nil {
		_, err = s.db.ExecContext(ctx, `DELETE FROM search_docs WHERE kind = ? AND ref_id = ?`, kind, refID)
		return err
	}
	query := `
		INSERT INTO search_docs (kind, ref_id, slug, title, body, excerpt, url, group_name, published_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(kind, ref_id) DO UPDATE SET
			slug = excluded.slug,
			title = excluded.title,
			body = excluded.body,
			excerpt = excluded.excerpt,
			url = excluded.url,
			group_name = excluded.group_name,
			published_at = excluded.published_at`
	if s.dialect == "mysql" {
		query = `
			INSERT INTO search_docs (kind, ref_id, slug, title, body, excerpt, url, group_name, published_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON DUPLICATE KEY UPDATE
				slug = VALUES(slug),
				title = VALUES(title),
				body = VALUES(body),
				excerpt = VALUES(excerpt),
				url = VALUES(url),
				group_name = VALUES(group_name),
				published_at = VALUES(published_at)`
	}
	_, err = s.db.ExecContext(ctx, query,
		doc.Kind, doc.RefID, doc.Slug, doc.Title, doc.Body, doc.Excerpt, doc.URL, doc.GroupName, doc.PublishedAt)
	return err
}

func (s *Store) loadSearchDocument(ctx context.Context, kind string, refID int64) (*searchDocument, error) {
	switch kind {
	case "post":
		var slug, title, excerpt, content, status string
		var hidden, encrypted int
		var publishedAt int64
		err := s.db.QueryRowContext(ctx, `
			SELECT slug, title, excerpt, content, status, hidden, encrypted, published_at
			FROM posts WHERE id = ? AND deleted_at = 0`, refID).
			Scan(&slug, &title, &excerpt, &content, &status, &hidden, &encrypted, &publishedAt)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if status != "published" || hidden != 0 || encrypted != 0 {
			return nil, nil
		}
		return &searchDocument{
			Kind: kind, RefID: refID, Slug: slug, Title: title,
			Body: excerpt + "\n" + content, Excerpt: excerpt,
			URL: "/post/" + slug, PublishedAt: publishedAt,
		}, nil
	case "page":
		var slug, title, content, status string
		var hidden int
		var updatedAt int64
		err := s.db.QueryRowContext(ctx, `
			SELECT slug, title, content, status, hidden, updated_at FROM pages WHERE id = ? AND deleted_at = 0`, refID).
			Scan(&slug, &title, &content, &status, &hidden, &updatedAt)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if status != "published" || hidden != 0 {
			return nil, nil
		}
		return &searchDocument{
			Kind: kind, RefID: refID, Slug: slug, Title: title,
			Body: content, Excerpt: textutil.Excerpt(content, 160),
			URL: "/page/" + slug, PublishedAt: updatedAt,
		}, nil
	case "moment":
		var content, status string
		var hidden int
		var createdAt int64
		err := s.db.QueryRowContext(ctx, `
			SELECT content, status, hidden, created_at FROM moments WHERE id = ? AND deleted_at = 0`, refID).
			Scan(&content, &status, &hidden, &createdAt)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if status != "published" || hidden != 0 {
			return nil, nil
		}
		return &searchDocument{
			Kind: kind, RefID: refID, Slug: strconv.FormatInt(refID, 10),
			Title: "瞬间", Body: content, Excerpt: textutil.Excerpt(content, 160),
			URL: "/moments", PublishedAt: createdAt,
		}, nil
	case "nav":
		var name, url, description, groupName string
		err := s.db.QueryRowContext(ctx, `
			SELECT i.name, i.url, i.description, g.name
			FROM nav_items i JOIN nav_groups g ON g.id = i.group_id
			WHERE i.id = ?`, refID).
			Scan(&name, &url, &description, &groupName)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		body := strings.Join([]string{name, description, url, groupName}, "\n")
		return &searchDocument{
			Kind: kind, RefID: refID, Title: name, Body: body,
			Excerpt: description, URL: url, GroupName: groupName,
		}, nil
	default:
		return nil, nil
	}
}

// syncNavGroupSearchBestEffort refreshes every item document in a group after
// the group changes (the group name is indexed with each item).
func (s *Store) syncNavGroupSearchBestEffort(ctx context.Context, groupID int64) {
	if !s.fts {
		return
	}
	syncCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	for _, id := range s.navItemIDsForSearch(syncCtx, groupID) {
		_ = s.syncSearchDocument(syncCtx, "nav", id)
	}
}

func (s *Store) navItemIDsForSearch(ctx context.Context, groupID int64) []int64 {
	if !s.fts {
		return nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM nav_items WHERE group_id = ?`, groupID)
	if err != nil {
		return nil
	}
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	_ = rows.Close()
	return ids
}

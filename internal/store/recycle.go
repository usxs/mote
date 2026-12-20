package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Recycle-bin helpers shared by posts, pages and moments.

type BulkResult struct {
	Applied []int64 `json:"applied"`
	Skipped []int64 `json:"skipped"`
}

func contentKindMeta(kind string) (table, searchKind string, err error) {
	switch kind {
	case "post", "posts":
		return "posts", "post", nil
	case "page", "pages":
		return "pages", "page", nil
	case "moment", "moments":
		return "moments", "moment", nil
	default:
		return "", "", fmt.Errorf("unknown content kind")
	}
}

func (s *Store) softDeleteContent(ctx context.Context, table string, id int64) error {
	now := time.Now().Unix()
	res, err := s.db.ExecContext(ctx, `UPDATE `+table+` SET deleted_at = ?, updated_at = ? WHERE id = ? AND deleted_at = 0`, now, now, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	_, searchKind, _ := contentKindMeta(table)
	s.syncSearchDocumentBestEffort(ctx, searchKind, id)
	return nil
}

func (s *Store) restoreContent(ctx context.Context, table string, id int64) error {
	res, err := s.db.ExecContext(ctx, `UPDATE `+table+` SET deleted_at = 0, updated_at = ? WHERE id = ? AND deleted_at > 0`, time.Now().Unix(), id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		var count int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table+` WHERE id = ? AND deleted_at > 0`, id).Scan(&count); err != nil {
			return err
		}
		if count == 0 {
			return ErrNotFound
		}
	}
	_, searchKind, _ := contentKindMeta(table)
	s.syncSearchDocumentBestEffort(ctx, searchKind, id)
	return nil
}

func (s *Store) purgeContent(ctx context.Context, table string, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM `+table+` WHERE id = ? AND deleted_at > 0`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	_, searchKind, _ := contentKindMeta(table)
	s.syncSearchDocumentBestEffort(ctx, searchKind, id)
	return nil
}

// RestorePost restores a soft-deleted post.
func (s *Store) RestorePost(ctx context.Context, id int64) error {
	return s.restoreContent(ctx, "posts", id)
}

// PurgePost permanently deletes a post from the recycle bin.
func (s *Store) PurgePost(ctx context.Context, id int64) error {
	return s.purgeContent(ctx, "posts", id)
}

// RestorePage restores a soft-deleted page.
func (s *Store) RestorePage(ctx context.Context, id int64) error {
	return s.restoreContent(ctx, "pages", id)
}

// PurgePage permanently deletes a page from the recycle bin.
func (s *Store) PurgePage(ctx context.Context, id int64) error {
	return s.purgeContent(ctx, "pages", id)
}

// RestoreMoment restores a soft-deleted moment.
func (s *Store) RestoreMoment(ctx context.Context, id int64) error {
	return s.restoreContent(ctx, "moments", id)
}

// PurgeMoment permanently deletes a moment from the recycle bin.
func (s *Store) PurgeMoment(ctx context.Context, id int64) error {
	return s.purgeContent(ctx, "moments", id)
}

// ListDeletedPosts returns posts currently in the recycle bin.
func (s *Store) ListDeletedPosts(ctx context.Context, opt ListOptions) ([]Post, PageMeta, error) {
	opt.DeletedOnly = true
	return s.ListPosts(ctx, opt, false)
}

// BulkContentAction applies one action to up to 100 ids in a single transaction.
// Rows that do not exist or are already in the requested state are skipped.
func (s *Store) BulkContentAction(ctx context.Context, kind string, ids []int64, action string) (BulkResult, error) {
	res := BulkResult{Applied: []int64{}, Skipped: []int64{}}
	table, searchKind, err := contentKindMeta(kind)
	if err != nil {
		return res, err
	}
	if len(ids) == 0 {
		return res, errors.New("empty ids")
	}
	if len(ids) > 100 {
		return res, errors.New("too many ids")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer func() { _ = tx.Rollback() }()
	now := time.Now().Unix()
	seen := map[int64]bool{}
	for _, id := range ids {
		if id <= 0 || seen[id] {
			res.Skipped = append(res.Skipped, id)
			continue
		}
		seen[id] = true
		var deleted int64
		var pinned, hidden int
		err := tx.QueryRowContext(ctx, `SELECT deleted_at, pinned, hidden FROM `+table+` WHERE id = ?`, id).
			Scan(&deleted, &pinned, &hidden)
		if errors.Is(err, sql.ErrNoRows) {
			res.Skipped = append(res.Skipped, id)
			continue
		}
		if err != nil {
			return BulkResult{}, err
		}
		var ok bool
		switch action {
		case "delete":
			if deleted == 0 {
				_, err = tx.ExecContext(ctx, `UPDATE `+table+` SET deleted_at = ?, updated_at = ? WHERE id = ?`, now, now, id)
				ok = err == nil
			}
		case "restore":
			if deleted > 0 {
				_, err = tx.ExecContext(ctx, `UPDATE `+table+` SET deleted_at = 0, updated_at = ? WHERE id = ?`, now, id)
				ok = err == nil
			}
		case "purge":
			if deleted > 0 {
				_, err = tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE id = ?`, id)
				ok = err == nil
			}
		case "pin":
			if deleted == 0 && pinned == 0 {
				_, err = tx.ExecContext(ctx, `UPDATE `+table+` SET pinned = 1, updated_at = ? WHERE id = ?`, now, id)
				ok = err == nil
			}
		case "unpin":
			if deleted == 0 && pinned != 0 {
				_, err = tx.ExecContext(ctx, `UPDATE `+table+` SET pinned = 0, updated_at = ? WHERE id = ?`, now, id)
				ok = err == nil
			}
		case "hide":
			if deleted == 0 && hidden == 0 {
				_, err = tx.ExecContext(ctx, `UPDATE `+table+` SET hidden = 1, updated_at = ? WHERE id = ?`, now, id)
				ok = err == nil
			}
		case "show":
			if deleted == 0 && hidden != 0 {
				_, err = tx.ExecContext(ctx, `UPDATE `+table+` SET hidden = 0, updated_at = ? WHERE id = ?`, now, id)
				ok = err == nil
			}
		default:
			return BulkResult{}, fmt.Errorf("unknown action")
		}
		if err != nil {
			return BulkResult{}, err
		}
		if ok {
			res.Applied = append(res.Applied, id)
		} else {
			res.Skipped = append(res.Skipped, id)
		}
	}
	if err := tx.Commit(); err != nil {
		return BulkResult{}, err
	}
	for _, id := range res.Applied {
		s.syncSearchDocumentBestEffort(ctx, searchKind, id)
	}
	return res, nil
}

// PurgeExpiredRecycle permanently removes soft-deleted content older than cutoff.
func (s *Store) PurgeExpiredRecycle(ctx context.Context, cutoff int64) (int64, error) {
	if cutoff <= 0 {
		return 0, nil
	}
	var total int64
	for _, meta := range []struct{ table, kind string }{{"posts", "post"}, {"pages", "page"}, {"moments", "moment"}} {
		rows, err := s.db.QueryContext(ctx, `SELECT id FROM `+meta.table+` WHERE deleted_at > 0 AND deleted_at < ?`, cutoff)
		if err != nil {
			return total, err
		}
		var ids []int64
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return total, err
			}
			ids = append(ids, id)
		}
		rows.Close()
		for _, id := range ids {
			res, err := s.db.ExecContext(ctx, `DELETE FROM `+meta.table+` WHERE id = ? AND deleted_at > 0 AND deleted_at < ?`, id, cutoff)
			if err != nil {
				return total, err
			}
			if n, _ := res.RowsAffected(); n > 0 {
				total += n
				s.syncSearchDocumentBestEffort(ctx, meta.kind, id)
			}
		}
	}
	return total, nil
}

// RecycleItem is one row in the unified recycle-bin listing.
type RecycleItem struct {
	Kind      string `json:"kind"`
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	Slug      string `json:"slug"`
	Status    string `json:"status"`
	DeletedAt int64  `json:"deleted_at"`
	UpdatedAt int64  `json:"updated_at"`
}

// ContentTarget identifies one content row for mixed-kind bulk operations.
type ContentTarget struct {
	Kind string `json:"kind"`
	ID   int64  `json:"id"`
}

// BulkTargetResult reports applied and skipped mixed-kind targets.
type BulkTargetResult struct {
	Applied []ContentTarget `json:"applied"`
	Skipped []ContentTarget `json:"skipped"`
}

// ListRecycle returns soft-deleted posts, pages and moments ordered by most
// recently deleted first. kind may be empty (all kinds), post, page or moment.
func (s *Store) ListRecycle(ctx context.Context, kind, query string, page, limit int) ([]RecycleItem, PageMeta, error) {
	if kind != "" {
		table, _, err := contentKindMeta(kind)
		if err != nil {
			return nil, PageMeta{}, err
		}
		if table == "posts" {
			kind = "post"
		} else if table == "pages" {
			kind = "page"
		} else {
			kind = "moment"
		}
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	query = strings.TrimSpace(query)
	union := `SELECT 'post' AS kind, id, title, slug, status, deleted_at, updated_at FROM posts WHERE deleted_at > 0
UNION ALL SELECT 'page' AS kind, id, title, slug, status, deleted_at, updated_at FROM pages WHERE deleted_at > 0
UNION ALL SELECT 'moment' AS kind, id, substr(content, 1, 120) AS title, '' AS slug, status, deleted_at, updated_at FROM moments WHERE deleted_at > 0`
	where := []string{"1=1"}
	args := []any{}
	if kind != "" {
		where = append(where, "kind = ?")
		args = append(args, kind)
	}
	if query != "" {
		like := "%" + recycleLikeEscape(strings.ToLower(query)) + "%"
		where = append(where, `(LOWER(title) LIKE ? ESCAPE '\' OR LOWER(slug) LIKE ? ESCAPE '\')`)
		args = append(args, like, like)
	}
	whereSQL := strings.Join(where, " AND ")
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM (`+union+`) t WHERE `+whereSQL, args...).Scan(&total); err != nil {
		return nil, PageMeta{}, err
	}
	offset := (page - 1) * limit
	rows, err := s.db.QueryContext(ctx, `SELECT kind, id, title, slug, status, deleted_at, updated_at FROM (`+union+`) t WHERE `+whereSQL+` ORDER BY deleted_at DESC, id DESC LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, PageMeta{}, err
	}
	defer rows.Close()
	items := []RecycleItem{}
	for rows.Next() {
		var it RecycleItem
		if err := rows.Scan(&it.Kind, &it.ID, &it.Title, &it.Slug, &it.Status, &it.DeletedAt, &it.UpdatedAt); err != nil {
			return nil, PageMeta{}, err
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, PageMeta{}, err
	}
	meta := PageMeta{Page: page, Limit: limit, Total: int(total)}
	meta.TotalPages = (int(total) + limit - 1) / limit
	if meta.TotalPages < 1 {
		meta.TotalPages = 1
	}
	return items, meta, nil
}

// BulkTargetAction applies one action to up to 100 mixed-kind content rows in
// a single transaction. Invalid/duplicate/missing targets are reported as
// skipped instead of aborting the batch.
func (s *Store) BulkTargetAction(ctx context.Context, targets []ContentTarget, action string) (BulkTargetResult, error) {
	res := BulkTargetResult{Applied: []ContentTarget{}, Skipped: []ContentTarget{}}
	if len(targets) == 0 {
		return res, errors.New("empty targets")
	}
	if len(targets) > 100 {
		return res, errors.New("too many targets")
	}
	switch action {
	case "delete", "restore", "purge", "pin", "unpin", "hide", "show":
	default:
		return res, fmt.Errorf("unknown action")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer func() { _ = tx.Rollback() }()
	now := time.Now().Unix()
	seen := map[string]bool{}
	for _, target := range targets {
		table, searchKind, err := contentKindMeta(target.Kind)
		normalized := ContentTarget{Kind: searchKind, ID: target.ID}
		if err != nil || target.ID <= 0 {
			res.Skipped = append(res.Skipped, normalized)
			continue
		}
		key := searchKind + ":" + fmt.Sprint(target.ID)
		if seen[key] {
			res.Skipped = append(res.Skipped, normalized)
			continue
		}
		seen[key] = true
		var deleted int64
		var pinned, hidden int
		err = tx.QueryRowContext(ctx, `SELECT deleted_at, pinned, hidden FROM `+table+` WHERE id = ?`, target.ID).
			Scan(&deleted, &pinned, &hidden)
		if errors.Is(err, sql.ErrNoRows) {
			res.Skipped = append(res.Skipped, normalized)
			continue
		}
		if err != nil {
			return BulkTargetResult{}, err
		}
		var ok bool
		switch action {
		case "delete":
			if deleted == 0 {
				_, err = tx.ExecContext(ctx, `UPDATE `+table+` SET deleted_at = ?, updated_at = ? WHERE id = ?`, now, now, target.ID)
				ok = err == nil
			}
		case "restore":
			if deleted > 0 {
				_, err = tx.ExecContext(ctx, `UPDATE `+table+` SET deleted_at = 0, updated_at = ? WHERE id = ?`, now, target.ID)
				ok = err == nil
			}
		case "purge":
			if deleted > 0 {
				_, err = tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE id = ?`, target.ID)
				ok = err == nil
			}
		case "pin":
			if deleted == 0 && pinned == 0 {
				_, err = tx.ExecContext(ctx, `UPDATE `+table+` SET pinned = 1, updated_at = ? WHERE id = ?`, now, target.ID)
				ok = err == nil
			}
		case "unpin":
			if deleted == 0 && pinned != 0 {
				_, err = tx.ExecContext(ctx, `UPDATE `+table+` SET pinned = 0, updated_at = ? WHERE id = ?`, now, target.ID)
				ok = err == nil
			}
		case "hide":
			if deleted == 0 && hidden == 0 {
				_, err = tx.ExecContext(ctx, `UPDATE `+table+` SET hidden = 1, updated_at = ? WHERE id = ?`, now, target.ID)
				ok = err == nil
			}
		case "show":
			if deleted == 0 && hidden != 0 {
				_, err = tx.ExecContext(ctx, `UPDATE `+table+` SET hidden = 0, updated_at = ? WHERE id = ?`, now, target.ID)
				ok = err == nil
			}
		}
		if err != nil {
			return BulkTargetResult{}, err
		}
		if ok {
			res.Applied = append(res.Applied, normalized)
		} else {
			res.Skipped = append(res.Skipped, normalized)
		}
	}
	if err := tx.Commit(); err != nil {
		return BulkTargetResult{}, err
	}
	for _, t := range res.Applied {
		s.syncSearchDocumentBestEffort(ctx, t.Kind, t.ID)
	}
	return res, nil
}

func recycleLikeEscape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

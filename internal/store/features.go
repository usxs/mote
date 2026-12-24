package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// migrateV16 drops the retired topics feature tables.
func (s *Store) migrateV16(ctx context.Context) error {
	for _, table := range []string{"post_topics", "topics"} {
		if _, err := s.db.ExecContext(ctx, `DROP TABLE IF EXISTS `+table); err != nil {
			return fmt.Errorf("drop %s: %w", table, err)
		}
	}
	return nil
}

// migrateV15 drops the retired related-posts join table.
func (s *Store) migrateV15(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `DROP TABLE IF EXISTS post_related`); err != nil {
		return fmt.Errorf("drop post_related: %w", err)
	}
	return nil
}

// migrateV14 adds revisions, media alt text and link check results.
func (s *Store) migrateV14(ctx context.Context) error {
	tables := []string{
		`CREATE TABLE IF NOT EXISTS content_revisions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			target_type VARCHAR(16) NOT NULL,
			target_id BIGINT NOT NULL,
			title TEXT NOT NULL DEFAULT '',
			payload TEXT NOT NULL,
			created_at BIGINT NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS link_checks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			target_type VARCHAR(16) NOT NULL DEFAULT 'internal',
			url TEXT NOT NULL,
			status VARCHAR(16) NOT NULL DEFAULT 'broken',
			status_code INTEGER NOT NULL DEFAULT 0,
			error TEXT NOT NULL DEFAULT '',
			checked_at BIGINT NOT NULL DEFAULT 0
		)`,
	}
	indexes := []string{
		`CREATE INDEX IF NOT EXISTS idx_revisions_target ON content_revisions (target_type, target_id, id DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_link_checks_status ON link_checks (status, checked_at)`,
	}
	if s.dialect == "mysql" {
		ns, err := s.db.ExecContext(ctx, `SELECT 1`)
		_ = ns
		_ = err
		tables = []string{
			`CREATE TABLE IF NOT EXISTS content_revisions (
				id BIGINT PRIMARY KEY AUTO_INCREMENT,
				target_type VARCHAR(16) NOT NULL,
				target_id BIGINT NOT NULL,
				title TEXT NOT NULL,
				payload LONGTEXT NOT NULL,
				created_at BIGINT NOT NULL DEFAULT 0,
				KEY idx_revisions_target (target_type, target_id, id)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
			`CREATE TABLE IF NOT EXISTS link_checks (
				id BIGINT PRIMARY KEY AUTO_INCREMENT,
				target_type VARCHAR(16) NOT NULL DEFAULT 'internal',
				url VARCHAR(2000) NOT NULL,
				status VARCHAR(16) NOT NULL DEFAULT 'broken',
				status_code INT NOT NULL DEFAULT 0,
				error TEXT NOT NULL,
				checked_at BIGINT NOT NULL DEFAULT 0,
				KEY idx_link_checks_status (status, checked_at)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		}
		indexes = nil
	}
	for _, stmt := range tables {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migrate v14: %w", err)
		}
	}
	for _, stmt := range indexes {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migrate v14 index: %w", err)
		}
	}
	if _, err := s.db.ExecContext(ctx, `ALTER TABLE media ADD COLUMN alt VARCHAR(500) NOT NULL DEFAULT ''`); err != nil &&
		!strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
		return fmt.Errorf("add media.alt: %w", err)
	}
	return nil
}

// ---------------- Revisions ----------------

// SaveRevision stores a snapshot and keeps at most 30 revisions per target.
// Identical consecutive snapshots are ignored.
func (s *Store) SaveRevision(ctx context.Context, targetType string, targetID int64, title, payload string) error {
	if targetType != "post" && targetType != "page" {
		return errors.New("invalid revision target")
	}
	var latest string
	err := s.db.QueryRowContext(ctx,
		`SELECT payload FROM content_revisions WHERE target_type = ? AND target_id = ? ORDER BY id DESC LIMIT 1`,
		targetType, targetID).Scan(&latest)
	if err == nil && latest == payload {
		return nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO content_revisions (target_type, target_id, title, payload, created_at) VALUES (?, ?, ?, ?, ?)`,
		targetType, targetID, title, payload, time.Now().Unix()); err != nil {
		return err
	}
	_, _ = s.db.ExecContext(ctx, `DELETE FROM content_revisions WHERE target_type = ? AND target_id = ? AND id NOT IN (
		SELECT id FROM (SELECT id FROM content_revisions WHERE target_type = ? AND target_id = ? ORDER BY id DESC LIMIT 30) keep
	)`, targetType, targetID, targetType, targetID)
	return nil
}

func (s *Store) ListRevisions(ctx context.Context, targetType string, targetID int64) ([]ContentRevision, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, target_type, target_id, title, created_at FROM content_revisions WHERE target_type = ? AND target_id = ? ORDER BY id DESC LIMIT 30`,
		targetType, targetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ContentRevision{}
	for rows.Next() {
		var r ContentRevision
		if err := rows.Scan(&r.ID, &r.TargetType, &r.TargetID, &r.Title, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) GetRevision(ctx context.Context, id int64) (*ContentRevision, error) {
	var r ContentRevision
	err := s.db.QueryRowContext(ctx,
		`SELECT id, target_type, target_id, title, payload, created_at FROM content_revisions WHERE id = ?`, id).
		Scan(&r.ID, &r.TargetType, &r.TargetID, &r.Title, &r.Payload, &r.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// UpdateMediaAlt updates a media item's alternative text.
func (s *Store) UpdateMediaAlt(ctx context.Context, id int64, alt string) (*Media, error) {
	alt = strings.TrimSpace(alt)
	if len([]rune(alt)) > 200 {
		alt = string([]rune(alt)[:200])
	}
	res, err := s.db.ExecContext(ctx, `UPDATE media SET alt = ? WHERE id = ?`, alt, id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	return s.GetMedia(ctx, id)
}

// ---------------- Link checks ----------------

func (s *Store) ReplaceLinkChecks(ctx context.Context, results []LinkCheckResult) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM link_checks`); err != nil {
		return err
	}
	now := time.Now().Unix()
	for _, r := range results {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO link_checks (target_type, url, status, status_code, error, checked_at) VALUES (?, ?, ?, ?, ?, ?)`,
			r.TargetType, r.URL, r.Status, r.StatusCode, r.Error, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ListLinkChecks(ctx context.Context) ([]LinkCheckResult, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, target_type, url, status, status_code, error, checked_at FROM link_checks ORDER BY status ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LinkCheckResult{}
	for rows.Next() {
		var r LinkCheckResult
		if err := rows.Scan(&r.ID, &r.TargetType, &r.URL, &r.Status, &r.StatusCode, &r.Error, &r.CheckedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SnapshotPostRevision creates the JSON payload stored for a post snapshot.
func SnapshotPostRevision(p *Post) string {
	payload := map[string]any{
		"title":          p.Title,
		"excerpt":        p.Excerpt,
		"content":        p.Content,
		"cover":          p.Cover,
		"category_id":    p.CategoryID,
		"tags":           tagNames(p.Tags),
		"status":         p.Status,
		"allow_comments": p.AllowComments,
		"pinned":         p.Pinned,
		"hidden":         p.Hidden,
		"enc_hint":       p.EncHint,
	}
	raw, _ := json.Marshal(payload)
	return string(raw)
}

func tagNames(tags []Tag) []string {
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		out = append(out, t.Name)
	}
	return out
}

// SnapshotPageRevision creates the JSON payload stored for a page snapshot.
func SnapshotPageRevision(p *Page) string {
	payload := map[string]any{"title": p.Title, "content": p.Content, "status": p.Status, "pinned": p.Pinned, "hidden": p.Hidden}
	raw, _ := json.Marshal(payload)
	return string(raw)
}

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/usxs/mote/internal/mediapath"
)

const defaultMediaGroupName = "默认分组"

var (
	ErrMediaGroupNameRequired = errors.New("media group name is required")
	ErrMediaGroupNameTooLong  = errors.New("media group name is too long")
	ErrMediaGroupNameExists   = errors.New("media group name already exists")
	ErrMediaGroupUUIDExists   = errors.New("media group uuid already exists")
	ErrMediaGroupDefault      = errors.New("default media group cannot be deleted")
	ErrMediaGroupNotEmpty     = errors.New("media group is not empty")
)

// migrateV10 adds logical media groups and assigns existing media rows to the
// default group. Media URLs and files stay flat, so no files or references in
// posts/settings need rewriting.
func (s *Store) migrateV10(ctx context.Context) error {
	var statements []string
	if s.dialect == "mysql" {
		statements = []string{
			`CREATE TABLE IF NOT EXISTS media_groups (
				id BIGINT PRIMARY KEY AUTO_INCREMENT,
				name VARCHAR(191) NOT NULL,
				uuid VARCHAR(64) NOT NULL UNIQUE,
				is_default TINYINT NOT NULL DEFAULT 0,
				created_at BIGINT NOT NULL DEFAULT 0,
				updated_at BIGINT NOT NULL DEFAULT 0
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		}
	} else {
		statements = []string{
			`CREATE TABLE IF NOT EXISTS media_groups (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				name TEXT NOT NULL,
				uuid TEXT NOT NULL UNIQUE,
				is_default INTEGER NOT NULL DEFAULT 0,
				created_at INTEGER NOT NULL DEFAULT 0,
				updated_at INTEGER NOT NULL DEFAULT 0
			)`,
			`CREATE INDEX IF NOT EXISTS idx_media_groups_default ON media_groups (is_default)`,
		}
	}
	for _, stmt := range statements {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migrate v10: %w", err)
		}
	}
	column := "INTEGER NOT NULL DEFAULT 0"
	if s.dialect == "mysql" {
		column = "BIGINT NOT NULL DEFAULT 0"
	}
	if _, err := s.db.ExecContext(ctx, `ALTER TABLE media ADD COLUMN group_id `+column); err != nil &&
		!strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
		return fmt.Errorf("add media.group_id: %w", err)
	}
	if s.dialect == "mysql" {
		if _, err := s.db.ExecContext(ctx, `ALTER TABLE media ADD INDEX idx_media_group (group_id)`); err != nil &&
			!strings.Contains(strings.ToLower(err.Error()), "duplicate key name") {
			return fmt.Errorf("index media.group_id: %w", err)
		}
	} else if _, err := s.db.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_media_group ON media (group_id)`); err != nil {
		return fmt.Errorf("index media.group_id: %w", err)
	}

	defaultID, err := s.ensureDefaultMediaGroup(ctx)
	if err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE media SET group_id = ? WHERE group_id = 0 OR group_id IS NULL`, defaultID); err != nil {
		return fmt.Errorf("assign default media group: %w", err)
	}
	return nil
}

func (s *Store) ensureDefaultMediaGroup(ctx context.Context) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx,
		`SELECT id FROM media_groups WHERE is_default = 1 OR uuid = ? ORDER BY is_default DESC, id ASC LIMIT 1`,
		mediapath.DefaultGroup).Scan(&id)
	if err == nil {
		if _, err := s.db.ExecContext(ctx,
			`UPDATE media_groups SET is_default = 1, uuid = ? WHERE id = ?`, mediapath.DefaultGroup, id); err != nil {
			return 0, fmt.Errorf("normalize default media group: %w", err)
		}
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("find default media group: %w", err)
	}
	now := time.Now().Unix()
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO media_groups (name, uuid, is_default, created_at, updated_at)
		VALUES (?, ?, 1, ?, ?)`, defaultMediaGroupName, mediapath.DefaultGroup, now, now)
	if err != nil {
		return 0, fmt.Errorf("create default media group: %w", err)
	}
	id, err = res.LastInsertId()
	if err != nil {
		return 0, err
	}
	return id, nil
}

func normalizeMediaGroupName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", ErrMediaGroupNameRequired
	}
	if len([]rune(name)) > 80 {
		return "", ErrMediaGroupNameTooLong
	}
	return name, nil
}

const mediaGroupColumns = `g.id, g.name, g.uuid, g.is_default, g.created_at, g.updated_at,
	(SELECT COUNT(*) FROM media m WHERE m.group_id = g.id) AS media_count`

func scanMediaGroup(sc rowScanner) (*MediaGroup, error) {
	var g MediaGroup
	var isDefault int
	if err := sc.Scan(&g.ID, &g.Name, &g.UUID, &isDefault, &g.CreatedAt, &g.UpdatedAt, &g.Count); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	g.IsDefault = isDefault != 0
	return &g, nil
}

// ListMediaGroups returns groups with media counts; the default group first.
func (s *Store) ListMediaGroups(ctx context.Context) ([]MediaGroup, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+mediaGroupColumns+`
		FROM media_groups g ORDER BY g.is_default DESC, g.id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MediaGroup{}
	for rows.Next() {
		g, err := scanMediaGroup(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *g)
	}
	return out, rows.Err()
}

// GetMediaGroup returns one group with its media count.
func (s *Store) GetMediaGroup(ctx context.Context, id int64) (*MediaGroup, error) {
	return scanMediaGroup(s.db.QueryRowContext(ctx, `SELECT `+mediaGroupColumns+`
		FROM media_groups g WHERE g.id = ?`, id))
}

// GetMediaGroupByUUID returns one group by its UUID.
func (s *Store) GetMediaGroupByUUID(ctx context.Context, uuid string) (*MediaGroup, error) {
	return scanMediaGroup(s.db.QueryRowContext(ctx, `SELECT `+mediaGroupColumns+`
		FROM media_groups g WHERE g.uuid = ?`, uuid))
}

// DefaultMediaGroup returns the built-in default group.
func (s *Store) DefaultMediaGroup(ctx context.Context) (*MediaGroup, error) {
	return scanMediaGroup(s.db.QueryRowContext(ctx, `SELECT `+mediaGroupColumns+`
		FROM media_groups g WHERE g.is_default = 1 ORDER BY g.id ASC LIMIT 1`))
}

func (s *Store) mediaGroupNameTaken(ctx context.Context, name string, excludeID int64) (bool, error) {
	var count int64
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM media_groups WHERE LOWER(name) = LOWER(?) AND id <> ?`, name, excludeID).Scan(&count)
	return count > 0, err
}

// CreateMediaGroup creates a custom group. Callers validate name and UUID
// format; uniqueness is enforced here as well.
func (s *Store) CreateMediaGroup(ctx context.Context, name, uuid string) (*MediaGroup, error) {
	name, err := normalizeMediaGroupName(name)
	if err != nil {
		return nil, err
	}
	uuid = mediapath.NormalizeUUID(uuid)
	if uuid == mediapath.DefaultGroup || !mediapath.ValidUUID(uuid) {
		return nil, errors.New("invalid media group uuid")
	}
	taken, err := s.mediaGroupNameTaken(ctx, name, 0)
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, ErrMediaGroupNameExists
	}
	var count int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM media_groups WHERE uuid = ?`, uuid).Scan(&count); err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, ErrMediaGroupUUIDExists
	}
	now := time.Now().Unix()
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO media_groups (name, uuid, is_default, created_at, updated_at)
		VALUES (?, ?, 0, ?, ?)`, name, uuid, now, now)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return s.GetMediaGroup(ctx, id)
}

// UpdateMediaGroupName renames a group (UUID and default status never change).
func (s *Store) UpdateMediaGroupName(ctx context.Context, id int64, rawName string) (*MediaGroup, error) {
	name, err := normalizeMediaGroupName(rawName)
	if err != nil {
		return nil, err
	}
	current, err := s.GetMediaGroup(ctx, id)
	if err != nil {
		return nil, err
	}
	taken, err := s.mediaGroupNameTaken(ctx, name, id)
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, ErrMediaGroupNameExists
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE media_groups SET name = ?, updated_at = ? WHERE id = ?`, name, time.Now().Unix(), current.ID); err != nil {
		return nil, err
	}
	return s.GetMediaGroup(ctx, id)
}

// DeleteMediaGroup deletes an empty custom group. Default/non-empty groups
// are rejected without touching media rows or files.
func (s *Store) DeleteMediaGroup(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var isDefault int
	var count int64
	err = tx.QueryRowContext(ctx, `
		SELECT g.is_default, (SELECT COUNT(*) FROM media m WHERE m.group_id = g.id)
		FROM media_groups g WHERE g.id = ?`, id).Scan(&isDefault, &count)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if isDefault != 0 || id == 0 {
		return ErrMediaGroupDefault
	}
	if count > 0 {
		return ErrMediaGroupNotEmpty
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM media_groups WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// MoveMediaToGroup changes group membership for the given media rows in one
// transaction. Paths, variants and disk files are untouched.
func (s *Store) MoveMediaToGroup(ctx context.Context, ids []int64, groupID int64) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM media_groups WHERE id = ?`, groupID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrNotFound
		}
		return 0, err
	}
	seen := make(map[int64]bool, len(ids))
	unique := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id > 0 && !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	var total int64
	const chunk = 400
	for start := 0; start < len(unique); start += chunk {
		end := start + chunk
		if end > len(unique) {
			end = len(unique)
		}
		part := unique[start:end]
		placeholders := make([]string, len(part))
		args := make([]any, 0, len(part)+1)
		args = append(args, groupID)
		for i, id := range part {
			placeholders[i] = "?"
			args = append(args, id)
		}
		res, err := tx.ExecContext(ctx,
			`UPDATE media SET group_id = ? WHERE id IN (`+strings.Join(placeholders, ",")+`)`, args...)
		if err != nil {
			return 0, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return 0, err
		}
		total += n
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return total, nil
}

package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// ErrDuplicateLink marks a URL that has already been submitted.
var ErrDuplicateLink = errors.New("link url already exists")

const linkStatuses = "pending,approved,rejected"

func scanLink(sc rowScanner, public bool) (*Link, error) {
	var l Link
	var err error
	if public {
		err = sc.Scan(&l.ID, &l.Name, &l.URL, &l.Icon, &l.Description, &l.SortOrder, &l.CreatedAt)
	} else {
		err = sc.Scan(&l.ID, &l.Name, &l.URL, &l.Icon, &l.Email, &l.Description, &l.Status, &l.SortOrder, &l.CreatedAt, &l.UpdatedAt)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &l, err
}

// PublicLinks returns approved links without owner email addresses.
func (s *Store) PublicLinks(ctx context.Context) ([]PublicLink, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, url, icon, description, sort_order, created_at
		FROM links WHERE status = 'approved'
		ORDER BY sort_order DESC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PublicLink{}
	for rows.Next() {
		var l PublicLink
		if err := rows.Scan(&l.ID, &l.Name, &l.URL, &l.Icon, &l.Description, &l.SortOrder, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// ListLinks returns links for the admin console, optionally filtered by status.
func (s *Store) ListLinks(ctx context.Context, status string) ([]Link, error) {
	query := `SELECT id, name, url, icon, email, description, status, sort_order, created_at, updated_at FROM links`
	args := []any{}
	status = strings.ToLower(strings.TrimSpace(status))
	if status != "" && strings.Contains(","+linkStatuses+",", ","+status+",") {
		query += ` WHERE status = ?`
		args = append(args, status)
	}
	query += ` ORDER BY sort_order DESC, id ASC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Link{}
	for rows.Next() {
		l, err := scanLink(rows, false)
		if err != nil {
			return nil, err
		}
		out = append(out, *l)
	}
	return out, rows.Err()
}

// LinkCounts returns the number of links in each moderation state.
func (s *Store) LinkCounts(ctx context.Context) (map[string]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT status, COUNT(*) FROM links GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{"pending": 0, "approved": 0, "rejected": 0}
	for rows.Next() {
		var status string
		var count int64
		if err := rows.Scan(&status, &count); err != nil {
			return nil, err
		}
		out[status] = count
	}
	return out, rows.Err()
}

// GetLink returns one link by id.
func (s *Store) GetLink(ctx context.Context, id int64) (*Link, error) {
	return scanLink(s.db.QueryRowContext(ctx, `
		SELECT id, name, url, icon, email, description, status, sort_order, created_at, updated_at
		FROM links WHERE id = ?`, id), false)
}

func (s *Store) linkURLTaken(ctx context.Context, raw string, excludeID int64) (bool, error) {
	var count int64
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM links WHERE LOWER(url) = LOWER(?) AND id <> ?`,
		strings.TrimSpace(raw), excludeID).Scan(&count)
	return count > 0, err
}

// CreateLink inserts a link. Blank status defaults to approved for admin-created
// entries; public applications pass pending explicitly.
func (s *Store) CreateLink(ctx context.Context, in LinkInput) (*Link, error) {
	taken, err := s.linkURLTaken(ctx, in.URL, 0)
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, ErrDuplicateLink
	}
	now := time.Now().Unix()
	status := normalizeStatus(in.Status, "approved", "pending", "rejected")
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO links (name, url, icon, email, description, status, sort_order, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		strings.TrimSpace(in.Name), strings.TrimSpace(in.URL), strings.TrimSpace(in.Icon),
		strings.TrimSpace(in.Email), strings.TrimSpace(in.Description), status, in.SortOrder, now, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetLink(ctx, id)
}

// UpdateLink replaces the editable fields of a link.
func (s *Store) UpdateLink(ctx context.Context, id int64, in LinkInput) (*Link, error) {
	current, err := s.GetLink(ctx, id)
	if err != nil {
		return nil, err
	}
	taken, err := s.linkURLTaken(ctx, in.URL, id)
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, ErrDuplicateLink
	}
	status := current.Status
	if strings.TrimSpace(in.Status) != "" {
		status = normalizeStatus(in.Status, current.Status, "pending", "approved", "rejected")
	}
	_, err = s.db.ExecContext(ctx, `
		UPDATE links SET name = ?, url = ?, icon = ?, email = ?, description = ?, status = ?, sort_order = ?, updated_at = ?
		WHERE id = ?`,
		strings.TrimSpace(in.Name), strings.TrimSpace(in.URL), strings.TrimSpace(in.Icon),
		strings.TrimSpace(in.Email), strings.TrimSpace(in.Description), status, in.SortOrder, time.Now().Unix(), id)
	if err != nil {
		return nil, err
	}
	return s.GetLink(ctx, id)
}

// DeleteLink removes a link.
func (s *Store) DeleteLink(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM links WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

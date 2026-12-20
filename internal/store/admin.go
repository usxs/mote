package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("not found")

// CountAdmins returns the number of administrator accounts.
func (s *Store) CountAdmins(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM admins`).Scan(&n)
	return n, err
}

// CreateAdmin inserts the first (or an additional) administrator.
func (s *Store) CreateAdmin(ctx context.Context, username, passwordHash string) (*Admin, error) {
	now := time.Now().Unix()
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO admins (username, password_hash, created_at, updated_at) VALUES (?, ?, ?, ?)`,
		username, passwordHash, now, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &Admin{ID: id, Username: username, PasswordHash: passwordHash, CreatedAt: now, UpdatedAt: now}, nil
}

// AdminByUsername looks up an administrator by username.
func (s *Store) AdminByUsername(ctx context.Context, username string) (*Admin, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, username, password_hash, totp_secret, totp_enabled, recovery_codes, created_at, updated_at FROM admins WHERE username = ?`, username)
	return scanAdmin(row)
}

// AdminByID looks up an administrator by numeric id.
func (s *Store) AdminByID(ctx context.Context, id int64) (*Admin, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, username, password_hash, totp_secret, totp_enabled, recovery_codes, created_at, updated_at FROM admins WHERE id = ?`, id)
	return scanAdmin(row)
}

func scanAdmin(row *sql.Row) (*Admin, error) {
	var a Admin
	err := row.Scan(&a.ID, &a.Username, &a.PasswordHash, &a.TOTPSecret, &a.TOTPEnabled, &a.RecoveryCodes, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// UpdateAdminPassword replaces the password hash.
func (s *Store) UpdateAdminPassword(ctx context.Context, id int64, hash string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE admins SET password_hash = ?, updated_at = ? WHERE id = ?`, hash, time.Now().Unix(), id)
	return err
}

// UpdateAdminUsername renames an administrator.
func (s *Store) UpdateAdminUsername(ctx context.Context, id int64, username string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE admins SET username = ?, updated_at = ? WHERE id = ?`, username, time.Now().Unix(), id)
	return err
}

// AdminAccount is a credential-safe account listing used by the CLI.
type AdminAccount struct {
	ID          int64
	Username    string
	TOTPEnabled bool
	CreatedAt   int64
}

// ListAdmins returns every administrator without password or secret fields.
func (s *Store) ListAdmins(ctx context.Context) ([]AdminAccount, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, username, totp_enabled, created_at FROM admins ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AdminAccount
	for rows.Next() {
		var a AdminAccount
		if err := rows.Scan(&a.ID, &a.Username, &a.TOTPEnabled, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// DeleteSessionsForAdmin revokes every session belonging to an administrator.
func (s *Store) DeleteSessionsForAdmin(ctx context.Context, adminID int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE admin_id = ?`, adminID)
	return err
}

// CreateSession stores a hashed session token.
func (s *Store) CreateSession(ctx context.Context, sess *Session) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (token_hash, admin_id, name, ip, user_agent, created_at, last_seen_at, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		sess.TokenHash, sess.AdminID, sess.Name, sess.IP, sess.UserAgent,
		sess.CreatedAt, sess.LastSeenAt, sess.ExpiresAt)
	return err
}

// SessionByTokenHash returns the session and its admin when the token is valid.
func (s *Store) SessionByTokenHash(ctx context.Context, hash string) (*Session, *Admin, error) {
	var (
		sess Session
		a    Admin
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT s.token_hash, s.admin_id, s.name, s.ip, s.user_agent, s.created_at, s.last_seen_at, s.expires_at,
		       a.id, a.username, a.password_hash, a.totp_secret, a.totp_enabled, a.recovery_codes, a.created_at, a.updated_at
		FROM sessions s JOIN admins a ON a.id = s.admin_id
		WHERE s.token_hash = ? AND s.expires_at > ?`, hash, time.Now().Unix()).
		Scan(&sess.TokenHash, &sess.AdminID, &sess.Name, &sess.IP, &sess.UserAgent,
			&sess.CreatedAt, &sess.LastSeenAt, &sess.ExpiresAt,
			&a.ID, &a.Username, &a.PasswordHash, &a.TOTPSecret, &a.TOTPEnabled, &a.RecoveryCodes, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	return &sess, &a, nil
}

// TouchSession records activity without extending expiry.
func (s *Store) TouchSession(ctx context.Context, hash string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE sessions SET last_seen_at = ? WHERE token_hash = ?`, time.Now().Unix(), hash)
	return err
}

// DeleteSession revokes one session.
func (s *Store) DeleteSession(ctx context.Context, hash string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hash)
	return err
}

// DeleteOtherSessions revokes every session for an admin except keepHash.
func (s *Store) DeleteOtherSessions(ctx context.Context, adminID int64, keepHash string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE admin_id = ? AND token_hash <> ?`, adminID, keepHash)
	return err
}

// ListSessions returns active sessions for the account page.
func (s *Store) ListSessions(ctx context.Context, adminID int64) ([]Session, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT token_hash, admin_id, name, ip, user_agent, created_at, last_seen_at, expires_at
		FROM sessions WHERE admin_id = ? AND expires_at > ? ORDER BY last_seen_at DESC`,
		adminID, time.Now().Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Session
	for rows.Next() {
		var sess Session
		if err := rows.Scan(&sess.TokenHash, &sess.AdminID, &sess.Name, &sess.IP, &sess.UserAgent,
			&sess.CreatedAt, &sess.LastSeenAt, &sess.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, sess)
	}
	return out, rows.Err()
}

// PurgeExpiredSessions removes stale sessions.
func (s *Store) PurgeExpiredSessions(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, time.Now().Unix())
	return err
}

// CreateAPIKey stores a hashed machine credential. An empty kind defaults to
// an ordinary admin API key.
func (s *Store) CreateAPIKey(ctx context.Context, name, prefix, hash, scope, kind string) (*APIKey, error) {
	if kind == "" {
		kind = APIKeyKindAPI
	}
	now := time.Now().Unix()
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO api_keys (name, prefix, key_hash, scope, kind, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		name, prefix, hash, scope, kind, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &APIKey{ID: id, Name: name, Prefix: prefix, KeyHash: hash, Scope: scope, Kind: kind, CreatedAt: now}, nil
}

// APIKeyByHash resolves a bearer key.
func (s *Store) APIKeyByHash(ctx context.Context, hash string) (*APIKey, error) {
	var k APIKey
	err := s.db.QueryRowContext(ctx,
		`SELECT id, name, prefix, key_hash, scope, kind, created_at, last_used_at, last_used_ip, last_used_device
		 FROM api_keys WHERE key_hash = ?`, hash).
		Scan(&k.ID, &k.Name, &k.Prefix, &k.KeyHash, &k.Scope, &k.Kind, &k.CreatedAt, &k.LastUsedAt, &k.LastUsedIP, &k.LastUsedDevice)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &k, nil
}

// ListAPIKeys returns keys of one kind without their hashes.
func (s *Store) ListAPIKeys(ctx context.Context, kind string) ([]APIKey, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, prefix, scope, kind, created_at, last_used_at, last_used_ip, last_used_device
		 FROM api_keys WHERE kind = ? ORDER BY id DESC`, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []APIKey
	for rows.Next() {
		var k APIKey
		if err := rows.Scan(&k.ID, &k.Name, &k.Prefix, &k.Scope, &k.Kind, &k.CreatedAt, &k.LastUsedAt, &k.LastUsedIP, &k.LastUsedDevice); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// DeleteAPIKey revokes a key of the given kind. Deleting the wrong kind leaves
// other credentials untouched and reports ErrNotFound.
func (s *Store) DeleteAPIKey(ctx context.Context, id int64, kind string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM api_keys WHERE id = ? AND kind = ?`, id, kind)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// TouchAPIKey records the latest use, source IP and device description.
func (s *Store) TouchAPIKey(ctx context.Context, id int64, ip, device string) {
	_, _ = s.db.ExecContext(ctx,
		`UPDATE api_keys SET last_used_at = ?, last_used_ip = ?, last_used_device = ? WHERE id = ?`,
		time.Now().Unix(), ip, device, id)
}

// Stats returns dashboard counters in one call.
func (s *Store) Stats(ctx context.Context) (Stats, error) {
	var st Stats
	counts := []struct {
		query string
		dst   *int64
	}{
		{`SELECT COUNT(*) FROM posts WHERE deleted_at = 0 AND status = 'published'`, &st.Posts},
		{`SELECT COUNT(*) FROM posts WHERE deleted_at = 0 AND status = 'draft'`, &st.Drafts},
		{`SELECT COUNT(*) FROM moments WHERE deleted_at = 0`, &st.Moments},
		{`SELECT COUNT(*) FROM pages WHERE deleted_at = 0`, &st.Pages},
		{`SELECT COUNT(*) FROM categories`, &st.Categories},
		{`SELECT COUNT(*) FROM tags`, &st.Tags},
		{`SELECT COUNT(*) FROM nav_groups`, &st.NavGroups},
		{`SELECT COUNT(*) FROM nav_items`, &st.NavItems},
		{`SELECT COUNT(*) FROM comments WHERE status = 'pending'`, &st.CommentsPending},
		{`SELECT COUNT(*) FROM comments`, &st.Comments},
		{`SELECT COUNT(*) FROM media`, &st.Media},
	}
	for _, c := range counts {
		if err := s.db.QueryRowContext(ctx, c.query).Scan(c.dst); err != nil {
			return st, fmt.Errorf("stats: %w", err)
		}
	}
	return st, nil
}

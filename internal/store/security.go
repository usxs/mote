package store

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// UpdateAdminTOTP stores the current TOTP secret, its enabled flag and the
// JSON array of hashed recovery codes.
func (s *Store) UpdateAdminTOTP(ctx context.Context, id int64, secret string, enabled bool, recoveryCodes string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE admins SET totp_secret = ?, totp_enabled = ?, recovery_codes = ?, updated_at = ? WHERE id = ?`,
		secret, enabled, recoveryCodes, time.Now().Unix(), id)
	return err
}

// ConsumeAdminRecoveryHash atomically removes one hashed recovery code using a
// compare-and-swap on the stored JSON list. It prevents two concurrent logins
// from spending the same code or overwriting each other's removal.
func (s *Store) ConsumeAdminRecoveryHash(ctx context.Context, id int64, targetHash string) (string, bool, error) {
	for attempt := 0; attempt < 8; attempt++ {
		var current string
		err := s.db.QueryRowContext(ctx, `SELECT recovery_codes FROM admins WHERE id = ?`, id).Scan(&current)
		if errors.Is(err, sql.ErrNoRows) {
			return "", false, ErrNotFound
		}
		if err != nil {
			return "", false, err
		}
		var hashes []string
		if json.Unmarshal([]byte(current), &hashes) != nil {
			return current, false, nil
		}
		match := -1
		for i, h := range hashes {
			if subtle.ConstantTimeCompare([]byte(h), []byte(targetHash)) == 1 {
				match = i
				break
			}
		}
		if match < 0 {
			return current, false, nil
		}
		hashes = append(hashes[:match], hashes[match+1:]...)
		next, err := json.Marshal(hashes)
		if err != nil {
			return "", false, err
		}
		res, err := s.db.ExecContext(ctx,
			`UPDATE admins SET recovery_codes = ?, updated_at = ? WHERE id = ? AND recovery_codes = ?`,
			string(next), time.Now().Unix(), id, current)
		if err != nil {
			return "", false, err
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return "", false, err
		}
		if affected > 0 {
			return string(next), true, nil
		}
	}
	return "", false, errors.New("store: recovery code update conflict")
}

// CreateWebAuthnCredential inserts a passkey and returns its numeric id.
func (s *Store) CreateWebAuthnCredential(ctx context.Context, c *WebAuthnCredential) (int64, error) {
	now := time.Now().Unix()
	if c.CreatedAt == 0 {
		c.CreatedAt = now
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO webauthn_credentials (admin_id, name, credential_id, data, sign_count, created_at, last_used_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		c.AdminID, c.Name, c.CredentialID, c.Data, c.SignCount, c.CreatedAt, c.LastUsedAt)
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	return id, nil
}

// ListWebAuthnCredentials returns every passkey for an administrator.
func (s *Store) ListWebAuthnCredentials(ctx context.Context, adminID int64) ([]WebAuthnCredential, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, admin_id, name, credential_id, data, sign_count, created_at, last_used_at
		FROM webauthn_credentials WHERE admin_id = ? ORDER BY id`, adminID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WebAuthnCredential
	for rows.Next() {
		var c WebAuthnCredential
		if err := rows.Scan(&c.ID, &c.AdminID, &c.Name, &c.CredentialID, &c.Data,
			&c.SignCount, &c.CreatedAt, &c.LastUsedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// WebAuthnCredentialByCredentialID resolves a passkey by its base64url id.
func (s *Store) WebAuthnCredentialByCredentialID(ctx context.Context, credentialID string) (*WebAuthnCredential, error) {
	var c WebAuthnCredential
	err := s.db.QueryRowContext(ctx, `
		SELECT id, admin_id, name, credential_id, data, sign_count, created_at, last_used_at
		FROM webauthn_credentials WHERE credential_id = ?`, credentialID).
		Scan(&c.ID, &c.AdminID, &c.Name, &c.CredentialID, &c.Data, &c.SignCount, &c.CreatedAt, &c.LastUsedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// CountWebAuthnCredentials returns how many passkeys exist across the
// installation. Mote is single-administrator, so this is the passkey count.
func (s *Store) CountWebAuthnCredentials(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM webauthn_credentials`).Scan(&n)
	return n, err
}

// UpdateWebAuthnCredential persists a refreshed credential record and sign
// counter after a successful assertion.
func (s *Store) UpdateWebAuthnCredential(ctx context.Context, id int64, data string, signCount int64) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE webauthn_credentials SET data = ?, sign_count = ?, last_used_at = ? WHERE id = ?`,
		data, signCount, time.Now().Unix(), id)
	return err
}

// RenameWebAuthnCredential updates the human-readable passkey label.
func (s *Store) RenameWebAuthnCredential(ctx context.Context, adminID, id int64, name string) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE webauthn_credentials SET name = ? WHERE id = ? AND admin_id = ?`, name, id, adminID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var one int
		err := s.db.QueryRowContext(ctx, `SELECT 1 FROM webauthn_credentials WHERE id = ? AND admin_id = ?`, id, adminID).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	return nil
}

// DeleteWebAuthnCredential removes one passkey owned by adminID.
func (s *Store) DeleteWebAuthnCredential(ctx context.Context, adminID, id int64) error {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM webauthn_credentials WHERE id = ? AND admin_id = ?`, id, adminID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// AdminForWebAuthn loads the admin by id and fails when it has no passkeys.
func (s *Store) AdminForWebAuthn(ctx context.Context, adminID int64) (*Admin, []WebAuthnCredential, error) {
	admin, err := s.AdminByID(ctx, adminID)
	if err != nil {
		return nil, nil, err
	}
	creds, err := s.ListWebAuthnCredentials(ctx, adminID)
	if err != nil {
		return nil, nil, err
	}
	if len(creds) == 0 {
		return admin, nil, fmt.Errorf("no credentials")
	}
	return admin, creds, nil
}

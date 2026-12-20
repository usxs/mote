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

// WebhookSubscription is an outbound notification target configured by an
// administrator. Secret and Token are never exposed over JSON APIs.
type WebhookSubscription struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	Platform  string   `json:"platform"`
	URL       string   `json:"url"`
	Secret    string   `json:"-"`
	Token     string   `json:"-"`
	ChatID    string   `json:"chat_id"`
	Keyword   string   `json:"keyword"`
	Events    []string `json:"events"`
	Enabled   bool     `json:"enabled"`
	CreatedAt int64    `json:"created_at"`
	UpdatedAt int64    `json:"updated_at"`
}

// WebhookInput is the writable shape accepted when creating or updating a
// webhook subscription. Empty Secret/Token on update keeps the stored value.
type WebhookInput struct {
	Name     string
	Platform string
	URL      string
	Secret   string
	Token    string
	ChatID   string
	Keyword  string
	Events   []string
	Enabled  bool
}

// WebhookDelivery records one attempt to deliver an event to a webhook.
type WebhookDelivery struct {
	ID             int64  `json:"id"`
	SubscriptionID int64  `json:"subscription_id"`
	Event          string `json:"event"`
	OK             bool   `json:"ok"`
	StatusCode     int    `json:"status_code"`
	DurationMS     int    `json:"duration_ms"`
	Attempts       int    `json:"attempts"`
	Error          string `json:"error"`
	CreatedAt      int64  `json:"created_at"`
}

const webhookColumns = `id, name, platform, url, secret, token, chat_id, keyword, events, enabled, created_at, updated_at`

func normalizeWebhookEvents(events []string) []string {
	if events == nil {
		return []string{}
	}
	out := make([]string, len(events))
	copy(out, events)
	return out
}

func encodeWebhookEvents(events []string) (string, error) {
	b, err := json.Marshal(normalizeWebhookEvents(events))
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func decodeWebhookEvents(raw string) []string {
	var events []string
	if err := json.Unmarshal([]byte(raw), &events); err != nil || events == nil {
		return []string{}
	}
	return events
}

func scanWebhook(scanner interface{ Scan(...any) error }) (*WebhookSubscription, error) {
	var w WebhookSubscription
	var eventsJSON string
	var enabled int
	err := scanner.Scan(&w.ID, &w.Name, &w.Platform, &w.URL, &w.Secret, &w.Token,
		&w.ChatID, &w.Keyword, &eventsJSON, &enabled, &w.CreatedAt, &w.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	w.Enabled = enabled != 0
	w.Events = decodeWebhookEvents(eventsJSON)
	return &w, nil
}

// CreateWebhook inserts a webhook subscription and returns it.
func (s *Store) CreateWebhook(ctx context.Context, in WebhookInput) (*WebhookSubscription, error) {
	eventsJSON, err := encodeWebhookEvents(in.Events)
	if err != nil {
		return nil, fmt.Errorf("encode webhook events: %w", err)
	}
	now := time.Now().Unix()
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO webhook_subscriptions
		(name, platform, url, secret, token, chat_id, keyword, events, enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		strings.TrimSpace(in.Name), strings.TrimSpace(in.Platform), strings.TrimSpace(in.URL),
		in.Secret, in.Token, strings.TrimSpace(in.ChatID), strings.TrimSpace(in.Keyword),
		eventsJSON, boolInt(in.Enabled), now, now)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return s.GetWebhook(ctx, id)
}

// UpdateWebhook edits a webhook subscription. An empty Secret or Token keeps
// the stored credential; Telegram URLs may be empty.
func (s *Store) UpdateWebhook(ctx context.Context, id int64, in WebhookInput) (*WebhookSubscription, error) {
	existing, err := s.GetWebhook(ctx, id)
	if err != nil {
		return nil, err
	}
	secret := in.Secret
	if secret == "" {
		secret = existing.Secret
	}
	token := in.Token
	if token == "" {
		token = existing.Token
	}
	eventsJSON, err := encodeWebhookEvents(in.Events)
	if err != nil {
		return nil, fmt.Errorf("encode webhook events: %w", err)
	}
	now := time.Now().Unix()
	_, err = s.db.ExecContext(ctx, `
		UPDATE webhook_subscriptions SET
			name = ?, platform = ?, url = ?, secret = ?, token = ?,
			chat_id = ?, keyword = ?, events = ?, enabled = ?, updated_at = ?
		WHERE id = ?`,
		strings.TrimSpace(in.Name), strings.TrimSpace(in.Platform), strings.TrimSpace(in.URL),
		secret, token, strings.TrimSpace(in.ChatID), strings.TrimSpace(in.Keyword),
		eventsJSON, boolInt(in.Enabled), now, id)
	if err != nil {
		return nil, err
	}
	return s.GetWebhook(ctx, id)
}

// GetWebhook returns one webhook subscription by id.
func (s *Store) GetWebhook(ctx context.Context, id int64) (*WebhookSubscription, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+webhookColumns+` FROM webhook_subscriptions WHERE id = ?`, id)
	return scanWebhook(row)
}

// ListWebhooks returns all webhook subscriptions ordered by id.
func (s *Store) ListWebhooks(ctx context.Context) ([]WebhookSubscription, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+webhookColumns+` FROM webhook_subscriptions ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WebhookSubscription{}
	for rows.Next() {
		w, err := scanWebhook(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *w)
	}
	return out, rows.Err()
}

// DeleteWebhook removes a webhook subscription and any pending delivery jobs.
func (s *Store) DeleteWebhook(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `DELETE FROM webhook_subscriptions WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM webhook_jobs WHERE subscription_id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// SetWebhookEnabled toggles a webhook subscription.
func (s *Store) SetWebhookEnabled(ctx context.Context, id int64, enabled bool) (*WebhookSubscription, error) {
	if _, err := s.GetWebhook(ctx, id); err != nil {
		return nil, err
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE webhook_subscriptions SET enabled = ?, updated_at = ? WHERE id = ?`,
		boolInt(enabled), time.Now().Unix(), id); err != nil {
		return nil, err
	}
	return s.GetWebhook(ctx, id)
}

// RecordWebhookDelivery stores a delivery attempt and prunes the history to
// the newest 1000 rows overall.
func (s *Store) RecordWebhookDelivery(ctx context.Context, subscriptionID int64, event string, ok bool, statusCode, durationMS, attempts int, errMsg string) error {
	errMsg = truncateRunes(errMsg, 500)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	now := time.Now().Unix()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO webhook_deliveries
		(subscription_id, event, ok, status_code, duration_ms, attempts, error, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		subscriptionID, event, boolInt(ok), statusCode, durationMS, attempts, errMsg, now); err != nil {
		return err
	}
	var cutoff int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM webhook_deliveries ORDER BY id DESC LIMIT 1 OFFSET 1000`).Scan(&cutoff)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil {
		if _, err := tx.ExecContext(ctx, `DELETE FROM webhook_deliveries WHERE id <= ?`, cutoff); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ListWebhookDeliveries returns deliveries newest first. A subscriptionID of 0
// lists deliveries for every subscription.
func (s *Store) ListWebhookDeliveries(ctx context.Context, subscriptionID int64, limit int) ([]WebhookDelivery, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	query := `SELECT id, subscription_id, event, ok, status_code, duration_ms, attempts, error, created_at
		FROM webhook_deliveries`
	args := []any{}
	if subscriptionID != 0 {
		query += ` WHERE subscription_id = ?`
		args = append(args, subscriptionID)
	}
	query += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WebhookDelivery{}
	for rows.Next() {
		var d WebhookDelivery
		var ok int
		if err := rows.Scan(&d.ID, &d.SubscriptionID, &d.Event, &ok, &d.StatusCode,
			&d.DurationMS, &d.Attempts, &d.Error, &d.CreatedAt); err != nil {
			return nil, err
		}
		d.OK = ok != 0
		out = append(out, d)
	}
	return out, rows.Err()
}

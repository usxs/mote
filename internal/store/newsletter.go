package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// ErrInvalidState is returned when an operation is not allowed for the
// resource's current lifecycle state.
var ErrInvalidState = errors.New("invalid state")

// ErrTokenExpired is returned when a newsletter confirmation token has
// passed its expiry time.
var ErrTokenExpired = errors.New("token expired")

// Subscriber is a newsletter subscriber record. Token hashes are never
// exposed over JSON APIs.
type Subscriber struct {
	ID                   int64  `json:"id"`
	Email                string `json:"email"`
	Status               string `json:"status"`
	CreatedAt            int64  `json:"created_at"`
	UpdatedAt            int64  `json:"updated_at"`
	ConfirmedAt          int64  `json:"confirmed_at"`
	UnsubscribedAt       int64  `json:"unsubscribed_at"`
	Source               string `json:"source"`
	ConfirmTokenHash     string `json:"-"`
	UnsubscribeTokenHash string `json:"-"`
	ConfirmExpiresAt     int64  `json:"-"`
}

// SubscriberFilter filters and paginates subscriber listings.
type SubscriberFilter struct {
	Status string
	Query  string
	Limit  int
	Offset int
}

// SubscriberStats summarizes subscriber counts by state.
type SubscriberStats struct {
	Pending      int `json:"pending"`
	Active       int `json:"active"`
	Unsubscribed int `json:"unsubscribed"`
	Total        int `json:"total"`
}

// NewsletterCampaign is a newsletter draft or send.
type NewsletterCampaign struct {
	ID         int64  `json:"id"`
	Subject    string `json:"subject"`
	ContentMD  string `json:"content_md"`
	Status     string `json:"status"`
	CreatedAt  int64  `json:"created_at"`
	UpdatedAt  int64  `json:"updated_at"`
	StartedAt  int64  `json:"started_at"`
	FinishedAt int64  `json:"finished_at"`
	Total      int    `json:"total"`
	Pending    int    `json:"pending"`
	Sent       int    `json:"sent"`
	Failed     int    `json:"failed"`
}

// NewsletterDelivery is one campaign delivery to a subscriber.
type NewsletterDelivery struct {
	ID           int64  `json:"id"`
	CampaignID   int64  `json:"campaign_id"`
	SubscriberID int64  `json:"subscriber_id"`
	Email        string `json:"email"`
	Status       string `json:"status"`
	Attempts     int    `json:"attempts"`
	LastError    string `json:"last_error"`
	CreatedAt    int64  `json:"created_at"`
	UpdatedAt    int64  `json:"updated_at"`
	SentAt       int64  `json:"sent_at"`
}

const subscriberColumns = `id, email, status, created_at, updated_at, confirmed_at, unsubscribed_at, source, confirm_token_hash, unsubscribe_token_hash, confirm_expires_at`

type rowQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func scanSubscriber(scanner interface{ Scan(...any) error }) (*Subscriber, error) {
	var sub Subscriber
	err := scanner.Scan(&sub.ID, &sub.Email, &sub.Status, &sub.CreatedAt, &sub.UpdatedAt,
		&sub.ConfirmedAt, &sub.UnsubscribedAt, &sub.Source,
		&sub.ConfirmTokenHash, &sub.UnsubscribeTokenHash, &sub.ConfirmExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &sub, nil
}

func querySubscriberWhere(ctx context.Context, q rowQuerier, where string, args ...any) (*Subscriber, error) {
	row := q.QueryRowContext(ctx, `SELECT `+subscriberColumns+` FROM newsletter_subscribers WHERE `+where, args...)
	return scanSubscriber(row)
}

// UpsertPendingSubscriber creates or refreshes a pending subscription. It
// returns false without changes for active subscribers or when an existing
// subscriber was touched less than 60 seconds ago.
func (s *Store) UpsertPendingSubscriber(ctx context.Context, email, confirmHash, unsubHash string, expiresAt, now int64, source, ipHash string) (bool, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	var id int64
	var status string
	var updatedAt int64
	err = tx.QueryRowContext(ctx, `SELECT id, status, updated_at FROM newsletter_subscribers WHERE email = ?`, email).
		Scan(&id, &status, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO newsletter_subscribers
			(email, status, confirm_token_hash, unsubscribe_token_hash, confirm_expires_at,
			 created_at, updated_at, confirmed_at, unsubscribed_at, source, ip_hash)
			VALUES (?, 'pending', ?, ?, ?, ?, ?, 0, 0, ?, ?)`,
			email, confirmHash, unsubHash, expiresAt, now, now, source, ipHash); err != nil {
			return false, err
		}
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if status == "active" {
		return false, nil
	}
	if now-updatedAt < 60 {
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE newsletter_subscribers SET
			status = 'pending',
			confirm_token_hash = ?,
			unsubscribe_token_hash = ?,
			confirm_expires_at = ?,
			source = ?,
			ip_hash = ?,
			unsubscribed_at = 0,
			updated_at = ?
		WHERE id = ?`,
		confirmHash, unsubHash, expiresAt, source, ipHash, now, id); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// FindSubscriberByEmail looks up a subscriber by normalized email.
func (s *Store) FindSubscriberByEmail(ctx context.Context, email string) (*Subscriber, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	return querySubscriberWhere(ctx, s.db, `email = ?`, email)
}

// FindSubscriberByConfirmHash looks up a subscriber by confirmation token hash.
func (s *Store) FindSubscriberByConfirmHash(ctx context.Context, hash string) (*Subscriber, error) {
	hash = strings.TrimSpace(hash)
	if hash == "" {
		return nil, ErrNotFound
	}
	return querySubscriberWhere(ctx, s.db, `confirm_token_hash = ?`, hash)
}

// FindSubscriberByUnsubHash looks up a subscriber by unsubscribe token hash.
func (s *Store) FindSubscriberByUnsubHash(ctx context.Context, hash string) (*Subscriber, error) {
	hash = strings.TrimSpace(hash)
	if hash == "" {
		return nil, ErrNotFound
	}
	return querySubscriberWhere(ctx, s.db, `unsubscribe_token_hash = ?`, hash)
}

// ConfirmSubscriber activates a pending subscriber using its confirmation
// token hash.
func (s *Store) ConfirmSubscriber(ctx context.Context, confirmHash string, now int64) (*Subscriber, error) {
	confirmHash = strings.TrimSpace(confirmHash)
	if confirmHash == "" {
		return nil, ErrInvalidState
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	sub, err := querySubscriberWhere(ctx, tx, `confirm_token_hash = ?`, confirmHash)
	if err != nil {
		return nil, err
	}
	if sub.Status != "pending" || sub.ConfirmTokenHash == "" {
		return nil, ErrInvalidState
	}
	if sub.ConfirmExpiresAt > 0 && sub.ConfirmExpiresAt < now {
		return nil, ErrTokenExpired
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE newsletter_subscribers SET
			status = 'active',
			confirmed_at = ?,
			confirm_token_hash = '',
			confirm_expires_at = 0,
			updated_at = ?,
			unsubscribed_at = 0
		WHERE id = ?`, now, now, sub.ID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	sub.Status = "active"
	sub.ConfirmedAt = now
	sub.ConfirmTokenHash = ""
	sub.ConfirmExpiresAt = 0
	sub.UpdatedAt = now
	sub.UnsubscribedAt = 0
	return sub, nil
}

// UnsubscribeSubscriberByHash marks the subscriber identified by its
// unsubscribe token hash as unsubscribed. Repeating the call is idempotent.
func (s *Store) UnsubscribeSubscriberByHash(ctx context.Context, hashedToken string, now int64) (*Subscriber, error) {
	hashedToken = strings.TrimSpace(hashedToken)
	if hashedToken == "" {
		return nil, ErrNotFound
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	sub, err := querySubscriberWhere(ctx, tx, `unsubscribe_token_hash = ?`, hashedToken)
	if err != nil {
		return nil, err
	}
	if sub.Status == "unsubscribed" {
		return sub, nil
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE newsletter_subscribers SET status = 'unsubscribed', unsubscribed_at = ?, updated_at = ?
		WHERE id = ?`, now, now, sub.ID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	sub.Status = "unsubscribed"
	sub.UnsubscribedAt = now
	sub.UpdatedAt = now
	return sub, nil
}

// DeleteSubscriber removes a subscriber record.
func (s *Store) DeleteSubscriber(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM newsletter_subscribers WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ListSubscribers returns filtered subscribers newest first along with the
// total number of matching rows.
func (s *Store) ListSubscribers(ctx context.Context, f SubscriberFilter) ([]Subscriber, int, error) {
	limit := f.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}
	where := "1=1"
	args := []any{}
	if status := strings.TrimSpace(f.Status); status != "" {
		where += " AND status = ?"
		args = append(args, status)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		where += " AND LOWER(email) LIKE ?"
		args = append(args, "%"+strings.ToLower(q)+"%")
	}
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM newsletter_subscribers WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+subscriberColumns+` FROM newsletter_subscribers WHERE `+where+
		` ORDER BY id DESC LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Subscriber{}
	for rows.Next() {
		sub, err := scanSubscriber(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *sub)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// SubscriberStats counts subscribers by status.
func (s *Store) SubscriberStats(ctx context.Context) (SubscriberStats, error) {
	var stats SubscriberStats
	rows, err := s.db.QueryContext(ctx, `SELECT status, COUNT(*) FROM newsletter_subscribers GROUP BY status`)
	if err != nil {
		return stats, err
	}
	defer rows.Close()
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return stats, err
		}
		stats.Total += count
		switch status {
		case "pending":
			stats.Pending = count
		case "active":
			stats.Active = count
		case "unsubscribed":
			stats.Unsubscribed = count
		}
	}
	if err := rows.Err(); err != nil {
		return stats, err
	}
	return stats, nil
}

// ListActiveSubscribers returns every active subscriber ordered by id.
func (s *Store) ListActiveSubscribers(ctx context.Context) ([]Subscriber, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+subscriberColumns+` FROM newsletter_subscribers
		WHERE status = 'active' ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Subscriber{}
	for rows.Next() {
		sub, err := scanSubscriber(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *sub)
	}
	return out, rows.Err()
}

// SetSubscriberUnsubscribeHash updates a subscriber's unsubscribe token hash.
func (s *Store) SetSubscriberUnsubscribeHash(ctx context.Context, id int64, hash string) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE newsletter_subscribers SET unsubscribe_token_hash = ?, updated_at = ? WHERE id = ?`,
		hash, time.Now().Unix(), id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM newsletter_subscribers WHERE id = ?`, id).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		return ErrNotFound
	}
	return nil
}

const campaignSelect = `SELECT c.id, c.subject, c.content_md, c.status, c.created_at, c.updated_at,
	c.started_at, c.finished_at,
	(SELECT COUNT(*) FROM newsletter_deliveries d WHERE d.campaign_id = c.id),
	(SELECT COUNT(*) FROM newsletter_deliveries d WHERE d.campaign_id = c.id AND d.status = 'pending'),
	(SELECT COUNT(*) FROM newsletter_deliveries d WHERE d.campaign_id = c.id AND d.status = 'sent'),
	(SELECT COUNT(*) FROM newsletter_deliveries d WHERE d.campaign_id = c.id AND d.status = 'failed')
	FROM newsletter_campaigns c`

func scanCampaign(scanner interface{ Scan(...any) error }) (*NewsletterCampaign, error) {
	var c NewsletterCampaign
	err := scanner.Scan(&c.ID, &c.Subject, &c.ContentMD, &c.Status, &c.CreatedAt, &c.UpdatedAt,
		&c.StartedAt, &c.FinishedAt, &c.Total, &c.Pending, &c.Sent, &c.Failed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// CreateCampaign creates a draft newsletter campaign.
func (s *Store) CreateCampaign(ctx context.Context, subject, contentMD string, now int64) (*NewsletterCampaign, error) {
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO newsletter_campaigns
		(subject, content_md, status, created_at, updated_at, started_at, finished_at)
		VALUES (?, ?, 'draft', ?, ?, 0, 0)`, subject, contentMD, now, now)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return s.GetCampaign(ctx, id)
}

// UpdateCampaign edits a draft campaign.
func (s *Store) UpdateCampaign(ctx context.Context, id int64, subject, contentMD string, now int64) (*NewsletterCampaign, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var status string
	err = tx.QueryRowContext(ctx, `SELECT status FROM newsletter_campaigns WHERE id = ?`, id).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if status != "draft" {
		return nil, ErrInvalidState
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE newsletter_campaigns SET subject = ?, content_md = ?, updated_at = ? WHERE id = ?`,
		subject, contentMD, now, id); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetCampaign(ctx, id)
}

// GetCampaign returns a campaign including delivery counts.
func (s *Store) GetCampaign(ctx context.Context, id int64) (*NewsletterCampaign, error) {
	row := s.db.QueryRowContext(ctx, campaignSelect+` WHERE c.id = ?`, id)
	return scanCampaign(row)
}

// ListCampaigns returns campaigns newest first with delivery counts.
func (s *Store) ListCampaigns(ctx context.Context, limit, offset int) ([]NewsletterCampaign, int, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM newsletter_campaigns`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx, campaignSelect+` ORDER BY c.id DESC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []NewsletterCampaign{}
	for rows.Next() {
		c, err := scanCampaign(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *c)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// DeleteCampaign removes a non-sending campaign and its delivery rows.
func (s *Store) DeleteCampaign(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var status string
	err = tx.QueryRowContext(ctx, `SELECT status FROM newsletter_campaigns WHERE id = ?`, id).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if status != "draft" {
		return ErrInvalidState
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM newsletter_deliveries WHERE campaign_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM newsletter_campaigns WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// StartCampaign snapshots active subscribers into pending deliveries and
// moves a draft campaign into the sending state.
func (s *Store) StartCampaign(ctx context.Context, id int64, now int64) (*NewsletterCampaign, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var status string
	err = tx.QueryRowContext(ctx, `SELECT status FROM newsletter_campaigns WHERE id = ?`, id).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if status != "draft" {
		return nil, ErrInvalidState
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, email FROM newsletter_subscribers WHERE status = 'active' ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	type recipient struct {
		id    int64
		email string
	}
	var recipients []recipient
	for rows.Next() {
		var r recipient
		if err := rows.Scan(&r.id, &r.email); err != nil {
			rows.Close()
			return nil, err
		}
		recipients = append(recipients, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if len(recipients) == 0 {
		return nil, ErrInvalidState
	}
	for _, r := range recipients {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO newsletter_deliveries
			(campaign_id, subscriber_id, email, status, attempts, last_error, created_at, updated_at, sent_at)
			VALUES (?, ?, ?, 'pending', 0, '', ?, ?, 0)`, id, r.id, r.email, now, now); err != nil {
			return nil, err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE newsletter_campaigns SET status = 'sending', started_at = ?, finished_at = 0, updated_at = ?
		WHERE id = ?`, now, now, id); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetCampaign(ctx, id)
}

// ResumeSendingCampaigns lists ids of campaigns left in the sending state.
func (s *Store) ResumeSendingCampaigns(ctx context.Context) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM newsletter_campaigns WHERE status = 'sending' ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// PendingDeliveries returns pending deliveries for a campaign in id order.
func (s *Store) PendingDeliveries(ctx context.Context, campaignID int64, limit int) ([]NewsletterDelivery, error) {
	if limit <= 0 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, campaign_id, subscriber_id, email, status, attempts, last_error, created_at, updated_at, sent_at
		FROM newsletter_deliveries
		WHERE campaign_id = ? AND status = 'pending' ORDER BY id ASC LIMIT ?`, campaignID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NewsletterDelivery{}
	for rows.Next() {
		var d NewsletterDelivery
		if err := rows.Scan(&d.ID, &d.CampaignID, &d.SubscriberID, &d.Email, &d.Status,
			&d.Attempts, &d.LastError, &d.CreatedAt, &d.UpdatedAt, &d.SentAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// refreshCampaignTx marks a sending campaign sent once no pending deliveries
// remain.
func (s *Store) refreshCampaignTx(ctx context.Context, tx *sql.Tx, campaignID, now int64) error {
	var status string
	err := tx.QueryRowContext(ctx, `SELECT status FROM newsletter_campaigns WHERE id = ?`, campaignID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if status != "sending" {
		return nil
	}
	var pending int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM newsletter_deliveries WHERE campaign_id = ? AND status = 'pending'`, campaignID).Scan(&pending); err != nil {
		return err
	}
	if pending > 0 {
		return nil
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE newsletter_campaigns SET status = 'sent', finished_at = ?, updated_at = ?
		WHERE id = ? AND status = 'sending'`, now, now, campaignID)
	return err
}

// MarkDeliverySent records a successful delivery and refreshes its campaign.
func (s *Store) MarkDeliverySent(ctx context.Context, deliveryID, now int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var campaignID int64
	err = tx.QueryRowContext(ctx, `SELECT campaign_id FROM newsletter_deliveries WHERE id = ?`, deliveryID).Scan(&campaignID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE newsletter_deliveries SET
			status = 'sent', attempts = attempts + 1, last_error = '', sent_at = ?, updated_at = ?
		WHERE id = ?`, now, now, deliveryID); err != nil {
		return err
	}
	if err := s.refreshCampaignTx(ctx, tx, campaignID, now); err != nil {
		return err
	}
	return tx.Commit()
}

// MarkDeliveryFailed records a failed delivery and refreshes its campaign.
func (s *Store) MarkDeliveryFailed(ctx context.Context, deliveryID int64, errMsg string, now int64) error {
	errMsg = truncateRunes(errMsg, 500)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var campaignID int64
	err = tx.QueryRowContext(ctx, `SELECT campaign_id FROM newsletter_deliveries WHERE id = ?`, deliveryID).Scan(&campaignID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE newsletter_deliveries SET
			status = 'failed', attempts = attempts + 1, last_error = ?, updated_at = ?
		WHERE id = ?`, errMsg, now, deliveryID); err != nil {
		return err
	}
	if err := s.refreshCampaignTx(ctx, tx, campaignID, now); err != nil {
		return err
	}
	return tx.Commit()
}

// ResetFailedDeliveries returns failed deliveries to pending so they can be
// retried, moving the campaign back into sending when rows changed.
func (s *Store) ResetFailedDeliveries(ctx context.Context, campaignID, now int64) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM newsletter_campaigns WHERE id = ?`, campaignID).Scan(&count); err != nil {
		return 0, err
	}
	if count == 0 {
		return 0, ErrNotFound
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE newsletter_deliveries SET status = 'pending', attempts = 0, last_error = '', updated_at = ?
		WHERE campaign_id = ? AND status = 'failed'`, now, campaignID)
	if err != nil {
		return 0, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	n := int(affected)
	if n > 0 {
		if _, err := tx.ExecContext(ctx, `
			UPDATE newsletter_campaigns SET status = 'sending', finished_at = 0, updated_at = ?
			WHERE id = ?`, now, campaignID); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return n, nil
}

// CampaignDeliveries lists deliveries for a campaign with an optional status
// filter.
func (s *Store) CampaignDeliveries(ctx context.Context, campaignID int64, status string, limit, offset int) ([]NewsletterDelivery, int, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}
	where := "campaign_id = ?"
	args := []any{campaignID}
	if st := strings.TrimSpace(status); st != "" {
		where += " AND status = ?"
		args = append(args, st)
	}
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM newsletter_deliveries WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, campaign_id, subscriber_id, email, status, attempts, last_error, created_at, updated_at, sent_at
		FROM newsletter_deliveries WHERE `+where+` ORDER BY id ASC LIMIT ? OFFSET ?`,
		append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []NewsletterDelivery{}
	for rows.Next() {
		var d NewsletterDelivery
		if err := rows.Scan(&d.ID, &d.CampaignID, &d.SubscriberID, &d.Email, &d.Status,
			&d.Attempts, &d.LastError, &d.CreatedAt, &d.UpdatedAt, &d.SentAt); err != nil {
			return nil, 0, err
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

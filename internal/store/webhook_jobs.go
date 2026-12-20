package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// WebhookJob is a persisted outbound delivery task. The worker claims a row
// with a short lease so concurrent workers never deliver the same task.
type WebhookJob struct {
	ID             int64
	SubscriptionID int64
	Event          string
	Payload        string
	Attempts       int
	NextAttemptAt  int64
	LockedUntil    int64
	LastError      string
	CreatedAt      int64
	UpdatedAt      int64
}

const webhookJobColumns = `id, subscription_id, event, payload, attempts, next_attempt_at, locked_until, last_error, created_at, updated_at`

func scanWebhookJob(scanner interface{ Scan(...any) error }) (*WebhookJob, error) {
	var j WebhookJob
	err := scanner.Scan(&j.ID, &j.SubscriptionID, &j.Event, &j.Payload, &j.Attempts,
		&j.NextAttemptAt, &j.LockedUntil, &j.LastError, &j.CreatedAt, &j.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &j, nil
}

// EnqueueWebhookJob stores a new delivery task. Payload is the JSON-encoded
// event data object (without subscriptions' secrets).
func (s *Store) EnqueueWebhookJob(ctx context.Context, subscriptionID int64, event, payload string, now int64) (int64, error) {
	if now == 0 {
		now = time.Now().Unix()
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO webhook_jobs
		(subscription_id, event, payload, attempts, next_attempt_at, locked_until, last_error, created_at, updated_at)
		VALUES (?, ?, ?, 0, ?, 0, '', ?, ?)`,
		subscriptionID, event, payload, now, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ClaimDueWebhookJob atomically leases the next due task for leaseSeconds.
// It returns (nil, nil) when no task is currently due.
func (s *Store) ClaimDueWebhookJob(ctx context.Context, now, leaseSeconds int64) (*WebhookJob, error) {
	if leaseSeconds <= 0 {
		leaseSeconds = 120
	}
	for tries := 0; tries < 8; tries++ {
		row := s.db.QueryRowContext(ctx, `SELECT `+webhookJobColumns+`
			FROM webhook_jobs
			WHERE next_attempt_at <= ? AND (locked_until = 0 OR locked_until <= ?)
			ORDER BY next_attempt_at ASC, id ASC LIMIT 1`, now, now)
		job, err := scanWebhookJob(row)
		if err != nil || job == nil {
			return job, err
		}
		lockedUntil := now + leaseSeconds
		res, err := s.db.ExecContext(ctx, `UPDATE webhook_jobs
			SET locked_until = ?, updated_at = ?
			WHERE id = ? AND (locked_until = 0 OR locked_until <= ?)`,
			lockedUntil, now, job.ID, now)
		if err != nil {
			return nil, err
		}
		if n, err := res.RowsAffected(); err == nil && n == 1 {
			job.LockedUntil = lockedUntil
			job.UpdatedAt = now
			return job, nil
		}
	}
	return nil, nil
}

// ReleaseWebhookJob clears a lease without consuming an attempt so the task
// can be retried immediately (for example after an orderly shutdown).
func (s *Store) ReleaseWebhookJob(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE webhook_jobs SET locked_until = 0, updated_at = ? WHERE id = ?`, time.Now().Unix(), id)
	return err
}

// RetryWebhookJob reschedules a task after a retryable failure.
func (s *Store) RetryWebhookJob(ctx context.Context, id int64, attempts int, nextAttemptAt int64, errMsg string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE webhook_jobs
		SET attempts = ?, next_attempt_at = ?, locked_until = 0, last_error = ?, updated_at = ?
		WHERE id = ?`, attempts, nextAttemptAt, truncateRunes(errMsg, 500), time.Now().Unix(), id)
	return err
}

// CompleteWebhookJob removes a finished task after its final delivery record
// has been written.
func (s *Store) CompleteWebhookJob(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM webhook_jobs WHERE id = ?`, id)
	return err
}

// ResetWebhookJobLocks releases leases left behind by a previous process.
func (s *Store) ResetWebhookJobLocks(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE webhook_jobs SET locked_until = 0, updated_at = ? WHERE locked_until <> 0`, time.Now().Unix())
	return err
}

// DeleteWebhookJobsForSubscription removes queued tasks for a deleted target.
func (s *Store) DeleteWebhookJobsForSubscription(ctx context.Context, subscriptionID int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM webhook_jobs WHERE subscription_id = ?`, subscriptionID)
	return err
}

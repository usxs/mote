package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// IndexNowQueueItem is a URL waiting to be submitted to IndexNow.
type IndexNowQueueItem struct {
	ID            int64  `json:"id"`
	URL           string `json:"url"`
	Attempts      int    `json:"attempts"`
	NextAttemptAt int64  `json:"next_attempt_at"`
	LastError     string `json:"last_error"`
	CreatedAt     int64  `json:"created_at"`
	UpdatedAt     int64  `json:"updated_at"`
}

// IndexNowLog is the most recent submission result for a URL.
type IndexNowLog struct {
	URL         string `json:"url"`
	SubmittedAt int64  `json:"submitted_at"`
	OK          bool   `json:"ok"`
	Error       string `json:"error"`
}

func indexNowHash(url string) string {
	sum := sha256.Sum256([]byte(url))
	return hex.EncodeToString(sum[:])
}

func (s *Store) upsertIndexNowLog(ctx context.Context, exec sqlExecer, url, hash string, ok bool, submittedAt int64, errMsg string) error {
	query := `
		INSERT INTO indexnow_log (url, url_hash, submitted_at, ok, error)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(url_hash) DO UPDATE SET
			url = excluded.url,
			submitted_at = excluded.submitted_at,
			ok = excluded.ok,
			error = excluded.error`
	if s.dialect == "mysql" {
		query = `
			INSERT INTO indexnow_log (url, url_hash, submitted_at, ok, error)
			VALUES (?, ?, ?, ?, ?)
			ON DUPLICATE KEY UPDATE
				url = VALUES(url),
				submitted_at = VALUES(submitted_at),
				ok = VALUES(ok),
				error = VALUES(error)`
	}
	_, err := exec.ExecContext(ctx, query, url, hash, submittedAt, boolInt(ok), errMsg)
	return err
}

// EnqueueIndexNow adds URLs to the submission queue, skipping duplicates,
// already queued URLs, and URLs that succeeded within the last 300 seconds.
func (s *Store) EnqueueIndexNow(ctx context.Context, urls []string, now int64) (int, error) {
	seen := map[string]bool{}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	inserted := 0
	for _, raw := range urls {
		url := strings.TrimSpace(raw)
		if url == "" {
			continue
		}
		hash := indexNowHash(url)
		if seen[hash] {
			continue
		}
		seen[hash] = true
		var recent int
		if err := tx.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM indexnow_log
			WHERE url_hash = ? AND ok = 1 AND submitted_at >= ?`, hash, now-300).Scan(&recent); err != nil {
			return 0, err
		}
		if recent > 0 {
			continue
		}
		var queued int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM indexnow_queue WHERE url_hash = ?`, hash).Scan(&queued); err != nil {
			return 0, err
		}
		if queued > 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO indexnow_queue (url, url_hash, attempts, next_attempt_at, last_error, created_at, updated_at)
			VALUES (?, ?, 0, ?, '', ?, ?)`, url, hash, now, now, now); err != nil {
			return 0, err
		}
		inserted++
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return inserted, nil
}

// DueIndexNow returns queue items whose next attempt time has arrived.
func (s *Store) DueIndexNow(ctx context.Context, now int64, limit int) ([]IndexNowQueueItem, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 100 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, url, attempts, next_attempt_at, last_error, created_at, updated_at
		FROM indexnow_queue WHERE next_attempt_at <= ? ORDER BY id ASC LIMIT ?`, now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []IndexNowQueueItem{}
	for rows.Next() {
		var it IndexNowQueueItem
		if err := rows.Scan(&it.ID, &it.URL, &it.Attempts, &it.NextAttemptAt, &it.LastError, &it.CreatedAt, &it.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// MarkIndexNowSuccess removes URLs from the queue and records successful
// submissions in a single transaction.
func (s *Store) MarkIndexNowSuccess(ctx context.Context, urls []string, now int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, raw := range urls {
		url := strings.TrimSpace(raw)
		if url == "" {
			continue
		}
		hash := indexNowHash(url)
		if _, err := tx.ExecContext(ctx, `DELETE FROM indexnow_queue WHERE url_hash = ?`, hash); err != nil {
			return err
		}
		if err := s.upsertIndexNowLog(ctx, tx, url, hash, true, now, ""); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// MarkIndexNowFailure updates the queue retry state and records a failed
// submission log entry.
func (s *Store) MarkIndexNowFailure(ctx context.Context, url string, attempts int, nextAttemptAt, now int64, errMsg string) error {
	url = strings.TrimSpace(url)
	errMsg = truncateRunes(errMsg, 500)
	hash := indexNowHash(url)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `
		UPDATE indexnow_queue
		SET attempts = ?, next_attempt_at = ?, last_error = ?, updated_at = ?
		WHERE url_hash = ?`, attempts, nextAttemptAt, errMsg, now, hash); err != nil {
		return err
	}
	if err := s.upsertIndexNowLog(ctx, tx, url, hash, false, now, errMsg); err != nil {
		return err
	}
	return tx.Commit()
}

// ListIndexNowLog returns the newest IndexNow submission log entries.
func (s *Store) ListIndexNowLog(ctx context.Context, limit int) ([]IndexNowLog, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT url, submitted_at, ok, error
		FROM indexnow_log ORDER BY submitted_at DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []IndexNowLog{}
	for rows.Next() {
		var l IndexNowLog
		var ok int
		if err := rows.Scan(&l.URL, &l.SubmittedAt, &ok, &l.Error); err != nil {
			return nil, err
		}
		l.OK = ok != 0
		out = append(out, l)
	}
	return out, rows.Err()
}

// RetryIndexNowFailed re-enqueues failed URLs that are not already queued.
func (s *Store) RetryIndexNowFailed(ctx context.Context, now int64) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, `SELECT url FROM indexnow_log WHERE ok = 0 ORDER BY submitted_at ASC, id ASC`)
	if err != nil {
		return 0, err
	}
	var urls []string
	for rows.Next() {
		var url string
		if err := rows.Scan(&url); err != nil {
			rows.Close()
			return 0, err
		}
		urls = append(urls, url)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	inserted := 0
	for _, url := range urls {
		hash := indexNowHash(url)
		var queued int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM indexnow_queue WHERE url_hash = ?`, hash).Scan(&queued); err != nil {
			return 0, fmt.Errorf("check indexnow queue: %w", err)
		}
		if queued > 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO indexnow_queue (url, url_hash, attempts, next_attempt_at, last_error, created_at, updated_at)
			VALUES (?, ?, 0, ?, '', ?, ?)`, url, hash, now, now, now); err != nil {
			return 0, err
		}
		inserted++
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return inserted, nil
}

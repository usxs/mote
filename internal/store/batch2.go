package store

import (
	"context"
	"database/sql"
	"fmt"
	"unicode/utf8"
)

// migrateV13 adds webhook, newsletter and IndexNow persistence tables.
func (s *Store) migrateV13(ctx context.Context) error {
	var statements []string
	if s.dialect == "mysql" {
		statements = []string{
			`CREATE TABLE IF NOT EXISTS webhook_subscriptions (
				id BIGINT PRIMARY KEY AUTO_INCREMENT,
				name VARCHAR(191) NOT NULL,
				platform VARCHAR(32) NOT NULL,
				url VARCHAR(500) NOT NULL DEFAULT '',
				secret VARCHAR(500) NOT NULL DEFAULT '',
				token VARCHAR(500) NOT NULL DEFAULT '',
				chat_id VARCHAR(191) NOT NULL DEFAULT '',
				keyword VARCHAR(191) NOT NULL DEFAULT '',
				events TEXT NOT NULL,
				enabled TINYINT NOT NULL DEFAULT 1,
				created_at BIGINT NOT NULL DEFAULT 0,
				updated_at BIGINT NOT NULL DEFAULT 0
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
			`CREATE TABLE IF NOT EXISTS webhook_deliveries (
				id BIGINT PRIMARY KEY AUTO_INCREMENT,
				subscription_id BIGINT NOT NULL,
				event VARCHAR(64) NOT NULL,
				ok TINYINT NOT NULL,
				status_code INT NOT NULL DEFAULT 0,
				duration_ms INT NOT NULL DEFAULT 0,
				attempts INT NOT NULL DEFAULT 0,
				error TEXT NOT NULL,
				created_at BIGINT NOT NULL DEFAULT 0,
				INDEX idx_webhook_deliveries_subscription (subscription_id, id)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
			`CREATE TABLE IF NOT EXISTS webhook_jobs (
				id BIGINT PRIMARY KEY AUTO_INCREMENT,
				subscription_id BIGINT NOT NULL,
				event VARCHAR(64) NOT NULL,
				payload LONGTEXT NOT NULL,
				attempts INT NOT NULL DEFAULT 0,
				next_attempt_at BIGINT NOT NULL DEFAULT 0,
				locked_until BIGINT NOT NULL DEFAULT 0,
				last_error TEXT NOT NULL,
				created_at BIGINT NOT NULL DEFAULT 0,
				updated_at BIGINT NOT NULL DEFAULT 0,
				INDEX idx_webhook_jobs_due (next_attempt_at, id),
				INDEX idx_webhook_jobs_subscription (subscription_id)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
			`CREATE TABLE IF NOT EXISTS newsletter_subscribers (
				id BIGINT PRIMARY KEY AUTO_INCREMENT,
				email VARCHAR(320) NOT NULL,
				status VARCHAR(32) NOT NULL DEFAULT 'pending',
				confirm_token_hash VARCHAR(128) NOT NULL DEFAULT '',
				unsubscribe_token_hash VARCHAR(128) NOT NULL DEFAULT '',
				confirm_expires_at BIGINT NOT NULL DEFAULT 0,
				created_at BIGINT NOT NULL DEFAULT 0,
				updated_at BIGINT NOT NULL DEFAULT 0,
				confirmed_at BIGINT NOT NULL DEFAULT 0,
				unsubscribed_at BIGINT NOT NULL DEFAULT 0,
				source VARCHAR(191) NOT NULL DEFAULT '',
				ip_hash VARCHAR(128) NOT NULL DEFAULT '',
				UNIQUE KEY uk_newsletter_subscribers_email (email),
				INDEX idx_newsletter_subscribers_status (status),
				INDEX idx_newsletter_subscribers_confirm_token (confirm_token_hash),
				INDEX idx_newsletter_subscribers_unsubscribe_token (unsubscribe_token_hash)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
			`CREATE TABLE IF NOT EXISTS newsletter_campaigns (
				id BIGINT PRIMARY KEY AUTO_INCREMENT,
				subject VARCHAR(500) NOT NULL,
				content_md MEDIUMTEXT NOT NULL,
				status VARCHAR(32) NOT NULL DEFAULT 'draft',
				created_at BIGINT NOT NULL DEFAULT 0,
				updated_at BIGINT NOT NULL DEFAULT 0,
				started_at BIGINT NOT NULL DEFAULT 0,
				finished_at BIGINT NOT NULL DEFAULT 0
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
			`CREATE TABLE IF NOT EXISTS newsletter_deliveries (
				id BIGINT PRIMARY KEY AUTO_INCREMENT,
				campaign_id BIGINT NOT NULL,
				subscriber_id BIGINT NOT NULL,
				email VARCHAR(320) NOT NULL,
				status VARCHAR(32) NOT NULL DEFAULT 'pending',
				attempts INT NOT NULL DEFAULT 0,
				last_error TEXT NOT NULL,
				created_at BIGINT NOT NULL DEFAULT 0,
				updated_at BIGINT NOT NULL DEFAULT 0,
				sent_at BIGINT NOT NULL DEFAULT 0,
				UNIQUE KEY uk_newsletter_deliveries_campaign_email (campaign_id, email)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
			`CREATE TABLE IF NOT EXISTS indexnow_queue (
				id BIGINT PRIMARY KEY AUTO_INCREMENT,
				url TEXT NOT NULL,
				url_hash VARCHAR(64) NOT NULL,
				attempts INT NOT NULL DEFAULT 0,
				next_attempt_at BIGINT NOT NULL DEFAULT 0,
				last_error TEXT NOT NULL,
				created_at BIGINT NOT NULL DEFAULT 0,
				updated_at BIGINT NOT NULL DEFAULT 0,
				UNIQUE KEY uk_indexnow_queue_url_hash (url_hash),
				INDEX idx_indexnow_queue_next (next_attempt_at, id)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
			`CREATE TABLE IF NOT EXISTS indexnow_log (
				id BIGINT PRIMARY KEY AUTO_INCREMENT,
				url TEXT NOT NULL,
				url_hash VARCHAR(64) NOT NULL,
				submitted_at BIGINT NOT NULL DEFAULT 0,
				ok TINYINT NOT NULL,
				error TEXT NOT NULL,
				UNIQUE KEY uk_indexnow_log_url_hash (url_hash),
				INDEX idx_indexnow_log_submitted (submitted_at)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		}
	} else {
		statements = []string{
			`CREATE TABLE IF NOT EXISTS webhook_subscriptions (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				name TEXT NOT NULL,
				platform TEXT NOT NULL,
				url TEXT NOT NULL DEFAULT '',
				secret TEXT NOT NULL DEFAULT '',
				token TEXT NOT NULL DEFAULT '',
				chat_id TEXT NOT NULL DEFAULT '',
				keyword TEXT NOT NULL DEFAULT '',
				events TEXT NOT NULL DEFAULT '[]',
				enabled INTEGER NOT NULL DEFAULT 1,
				created_at INTEGER NOT NULL,
				updated_at INTEGER NOT NULL
			)`,
			`CREATE TABLE IF NOT EXISTS webhook_deliveries (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				subscription_id INTEGER NOT NULL,
				event TEXT NOT NULL,
				ok INTEGER NOT NULL,
				status_code INTEGER NOT NULL DEFAULT 0,
				duration_ms INTEGER NOT NULL DEFAULT 0,
				attempts INTEGER NOT NULL DEFAULT 0,
				error TEXT NOT NULL DEFAULT '',
				created_at INTEGER NOT NULL
			)`,
			`CREATE INDEX IF NOT EXISTS idx_webhook_deliveries_subscription ON webhook_deliveries (subscription_id, id)`,
			`CREATE TABLE IF NOT EXISTS webhook_jobs (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				subscription_id INTEGER NOT NULL,
				event TEXT NOT NULL,
				payload TEXT NOT NULL DEFAULT '',
				attempts INTEGER NOT NULL DEFAULT 0,
				next_attempt_at INTEGER NOT NULL DEFAULT 0,
				locked_until INTEGER NOT NULL DEFAULT 0,
				last_error TEXT NOT NULL DEFAULT '',
				created_at INTEGER NOT NULL,
				updated_at INTEGER NOT NULL
			)`,
			`CREATE INDEX IF NOT EXISTS idx_webhook_jobs_due ON webhook_jobs (next_attempt_at, id)`,
			`CREATE INDEX IF NOT EXISTS idx_webhook_jobs_subscription ON webhook_jobs (subscription_id)`,
			`CREATE TABLE IF NOT EXISTS newsletter_subscribers (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				email TEXT NOT NULL UNIQUE,
				status TEXT NOT NULL DEFAULT 'pending',
				confirm_token_hash TEXT NOT NULL DEFAULT '',
				unsubscribe_token_hash TEXT NOT NULL DEFAULT '',
				confirm_expires_at INTEGER NOT NULL DEFAULT 0,
				created_at INTEGER NOT NULL,
				updated_at INTEGER NOT NULL,
				confirmed_at INTEGER NOT NULL DEFAULT 0,
				unsubscribed_at INTEGER NOT NULL DEFAULT 0,
				source TEXT NOT NULL DEFAULT '',
				ip_hash TEXT NOT NULL DEFAULT ''
			)`,
			`CREATE INDEX IF NOT EXISTS idx_newsletter_subscribers_status ON newsletter_subscribers (status)`,
			`CREATE INDEX IF NOT EXISTS idx_newsletter_subscribers_confirm_token ON newsletter_subscribers (confirm_token_hash)`,
			`CREATE INDEX IF NOT EXISTS idx_newsletter_subscribers_unsubscribe_token ON newsletter_subscribers (unsubscribe_token_hash)`,
			`CREATE TABLE IF NOT EXISTS newsletter_campaigns (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				subject TEXT NOT NULL,
				content_md TEXT NOT NULL DEFAULT '',
				status TEXT NOT NULL DEFAULT 'draft',
				created_at INTEGER NOT NULL,
				updated_at INTEGER NOT NULL,
				started_at INTEGER NOT NULL DEFAULT 0,
				finished_at INTEGER NOT NULL DEFAULT 0
			)`,
			`CREATE TABLE IF NOT EXISTS newsletter_deliveries (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				campaign_id INTEGER NOT NULL,
				subscriber_id INTEGER NOT NULL,
				email TEXT NOT NULL,
				status TEXT NOT NULL DEFAULT 'pending',
				attempts INTEGER NOT NULL DEFAULT 0,
				last_error TEXT NOT NULL DEFAULT '',
				created_at INTEGER NOT NULL,
				updated_at INTEGER NOT NULL,
				sent_at INTEGER NOT NULL DEFAULT 0,
				UNIQUE(campaign_id, email)
			)`,
			`CREATE TABLE IF NOT EXISTS indexnow_queue (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				url TEXT NOT NULL,
				url_hash TEXT NOT NULL UNIQUE,
				attempts INTEGER NOT NULL DEFAULT 0,
				next_attempt_at INTEGER NOT NULL DEFAULT 0,
				last_error TEXT NOT NULL DEFAULT '',
				created_at INTEGER NOT NULL,
				updated_at INTEGER NOT NULL
			)`,
			`CREATE INDEX IF NOT EXISTS idx_indexnow_queue_next ON indexnow_queue (next_attempt_at, id)`,
			`CREATE TABLE IF NOT EXISTS indexnow_log (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				url TEXT NOT NULL,
				url_hash TEXT NOT NULL UNIQUE,
				submitted_at INTEGER NOT NULL,
				ok INTEGER NOT NULL,
				error TEXT NOT NULL DEFAULT ''
			)`,
			`CREATE INDEX IF NOT EXISTS idx_indexnow_log_submitted ON indexnow_log (submitted_at)`,
		}
	}
	for _, stmt := range statements {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migrate v13: %w", err)
		}
	}
	return nil
}

// sqlExecer is satisfied by both *sql.DB and *sql.Tx.
type sqlExecer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

// sqlQueryer is satisfied by both *sql.DB and *sql.Tx.
type sqlQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// truncateRunes cuts s to at most max Unicode code points.
func truncateRunes(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

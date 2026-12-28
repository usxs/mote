package store

import (
	"context"
	"database/sql"
	"fmt"
	"unicode/utf8"
)

// migrateV13 adds webhook, newsletter and IndexNow persistence tables.
func (s *Store) migrateV13(ctx context.Context) error {
	tables := []ddlTable{
		{
			name: "webhook_subscriptions",
			columns: []ddlColumn{
				{"id INTEGER PRIMARY KEY AUTOINCREMENT", "id BIGINT PRIMARY KEY AUTO_INCREMENT"},
				{"name TEXT NOT NULL", "name VARCHAR(191) NOT NULL"},
				{"platform TEXT NOT NULL", "platform VARCHAR(32) NOT NULL"},
				{"url TEXT NOT NULL DEFAULT ''", "url VARCHAR(500) NOT NULL DEFAULT ''"},
				{"secret TEXT NOT NULL DEFAULT ''", "secret VARCHAR(500) NOT NULL DEFAULT ''"},
				{"token TEXT NOT NULL DEFAULT ''", "token VARCHAR(500) NOT NULL DEFAULT ''"},
				{"chat_id TEXT NOT NULL DEFAULT ''", "chat_id VARCHAR(191) NOT NULL DEFAULT ''"},
				{"keyword TEXT NOT NULL DEFAULT ''", "keyword VARCHAR(191) NOT NULL DEFAULT ''"},
				{"events TEXT NOT NULL DEFAULT '[]'", "events TEXT NOT NULL"},
				{"enabled INTEGER NOT NULL DEFAULT 1", "enabled TINYINT NOT NULL DEFAULT 1"},
				{"created_at INTEGER NOT NULL", "created_at BIGINT NOT NULL DEFAULT 0"},
				{"updated_at INTEGER NOT NULL", "updated_at BIGINT NOT NULL DEFAULT 0"},
			},
		},
		{
			name: "webhook_deliveries",
			columns: []ddlColumn{
				{"id INTEGER PRIMARY KEY AUTOINCREMENT", "id BIGINT PRIMARY KEY AUTO_INCREMENT"},
				{"subscription_id INTEGER NOT NULL", "subscription_id BIGINT NOT NULL"},
				{"event TEXT NOT NULL", "event VARCHAR(64) NOT NULL"},
				{"ok INTEGER NOT NULL", "ok TINYINT NOT NULL"},
				{"status_code INTEGER NOT NULL DEFAULT 0", "status_code INT NOT NULL DEFAULT 0"},
				{"duration_ms INTEGER NOT NULL DEFAULT 0", "duration_ms INT NOT NULL DEFAULT 0"},
				{"attempts INTEGER NOT NULL DEFAULT 0", "attempts INT NOT NULL DEFAULT 0"},
				{"error TEXT NOT NULL DEFAULT ''", "error TEXT NOT NULL"},
				{"created_at INTEGER NOT NULL", "created_at BIGINT NOT NULL DEFAULT 0"},
			},
			mysqlExtra:    []string{"INDEX idx_webhook_deliveries_subscription (subscription_id, id)"},
			sqliteIndexes: []string{"CREATE INDEX IF NOT EXISTS idx_webhook_deliveries_subscription ON webhook_deliveries (subscription_id, id)"},
		},
		{
			name: "webhook_jobs",
			columns: []ddlColumn{
				{"id INTEGER PRIMARY KEY AUTOINCREMENT", "id BIGINT PRIMARY KEY AUTO_INCREMENT"},
				{"subscription_id INTEGER NOT NULL", "subscription_id BIGINT NOT NULL"},
				{"event TEXT NOT NULL", "event VARCHAR(64) NOT NULL"},
				{"payload TEXT NOT NULL DEFAULT ''", "payload LONGTEXT NOT NULL"},
				{"attempts INTEGER NOT NULL DEFAULT 0", "attempts INT NOT NULL DEFAULT 0"},
				{"next_attempt_at INTEGER NOT NULL DEFAULT 0", "next_attempt_at BIGINT NOT NULL DEFAULT 0"},
				{"locked_until INTEGER NOT NULL DEFAULT 0", "locked_until BIGINT NOT NULL DEFAULT 0"},
				{"last_error TEXT NOT NULL DEFAULT ''", "last_error TEXT NOT NULL"},
				{"created_at INTEGER NOT NULL", "created_at BIGINT NOT NULL DEFAULT 0"},
				{"updated_at INTEGER NOT NULL", "updated_at BIGINT NOT NULL DEFAULT 0"},
			},
			mysqlExtra: []string{
				"INDEX idx_webhook_jobs_due (next_attempt_at, id)",
				"INDEX idx_webhook_jobs_subscription (subscription_id)",
			},
			sqliteIndexes: []string{
				"CREATE INDEX IF NOT EXISTS idx_webhook_jobs_due ON webhook_jobs (next_attempt_at, id)",
				"CREATE INDEX IF NOT EXISTS idx_webhook_jobs_subscription ON webhook_jobs (subscription_id)",
			},
		},
		{
			name: "newsletter_subscribers",
			columns: []ddlColumn{
				{"id INTEGER PRIMARY KEY AUTOINCREMENT", "id BIGINT PRIMARY KEY AUTO_INCREMENT"},
				{"email TEXT NOT NULL UNIQUE", "email VARCHAR(320) NOT NULL"},
				{"status TEXT NOT NULL DEFAULT 'pending'", "status VARCHAR(32) NOT NULL DEFAULT 'pending'"},
				{"confirm_token_hash TEXT NOT NULL DEFAULT ''", "confirm_token_hash VARCHAR(128) NOT NULL DEFAULT ''"},
				{"unsubscribe_token_hash TEXT NOT NULL DEFAULT ''", "unsubscribe_token_hash VARCHAR(128) NOT NULL DEFAULT ''"},
				{"confirm_expires_at INTEGER NOT NULL DEFAULT 0", "confirm_expires_at BIGINT NOT NULL DEFAULT 0"},
				{"created_at INTEGER NOT NULL", "created_at BIGINT NOT NULL DEFAULT 0"},
				{"updated_at INTEGER NOT NULL", "updated_at BIGINT NOT NULL DEFAULT 0"},
				{"confirmed_at INTEGER NOT NULL DEFAULT 0", "confirmed_at BIGINT NOT NULL DEFAULT 0"},
				{"unsubscribed_at INTEGER NOT NULL DEFAULT 0", "unsubscribed_at BIGINT NOT NULL DEFAULT 0"},
				{"source TEXT NOT NULL DEFAULT ''", "source VARCHAR(191) NOT NULL DEFAULT ''"},
				{"ip_hash TEXT NOT NULL DEFAULT ''", "ip_hash VARCHAR(128) NOT NULL DEFAULT ''"},
			},
			mysqlExtra: []string{
				"UNIQUE KEY uk_newsletter_subscribers_email (email)",
				"INDEX idx_newsletter_subscribers_status (status)",
				"INDEX idx_newsletter_subscribers_confirm_token (confirm_token_hash)",
				"INDEX idx_newsletter_subscribers_unsubscribe_token (unsubscribe_token_hash)",
			},
			sqliteIndexes: []string{
				"CREATE INDEX IF NOT EXISTS idx_newsletter_subscribers_status ON newsletter_subscribers (status)",
				"CREATE INDEX IF NOT EXISTS idx_newsletter_subscribers_confirm_token ON newsletter_subscribers (confirm_token_hash)",
				"CREATE INDEX IF NOT EXISTS idx_newsletter_subscribers_unsubscribe_token ON newsletter_subscribers (unsubscribe_token_hash)",
			},
		},
		{
			name: "newsletter_campaigns",
			columns: []ddlColumn{
				{"id INTEGER PRIMARY KEY AUTOINCREMENT", "id BIGINT PRIMARY KEY AUTO_INCREMENT"},
				{"subject TEXT NOT NULL", "subject VARCHAR(500) NOT NULL"},
				{"content_md TEXT NOT NULL DEFAULT ''", "content_md MEDIUMTEXT NOT NULL"},
				{"status TEXT NOT NULL DEFAULT 'draft'", "status VARCHAR(32) NOT NULL DEFAULT 'draft'"},
				{"created_at INTEGER NOT NULL", "created_at BIGINT NOT NULL DEFAULT 0"},
				{"updated_at INTEGER NOT NULL", "updated_at BIGINT NOT NULL DEFAULT 0"},
				{"started_at INTEGER NOT NULL DEFAULT 0", "started_at BIGINT NOT NULL DEFAULT 0"},
				{"finished_at INTEGER NOT NULL DEFAULT 0", "finished_at BIGINT NOT NULL DEFAULT 0"},
			},
		},
		{
			name: "newsletter_deliveries",
			columns: []ddlColumn{
				{"id INTEGER PRIMARY KEY AUTOINCREMENT", "id BIGINT PRIMARY KEY AUTO_INCREMENT"},
				{"campaign_id INTEGER NOT NULL", "campaign_id BIGINT NOT NULL"},
				{"subscriber_id INTEGER NOT NULL", "subscriber_id BIGINT NOT NULL"},
				{"email TEXT NOT NULL", "email VARCHAR(320) NOT NULL"},
				{"status TEXT NOT NULL DEFAULT 'pending'", "status VARCHAR(32) NOT NULL DEFAULT 'pending'"},
				{"attempts INTEGER NOT NULL DEFAULT 0", "attempts INT NOT NULL DEFAULT 0"},
				{"last_error TEXT NOT NULL DEFAULT ''", "last_error TEXT NOT NULL"},
				{"created_at INTEGER NOT NULL", "created_at BIGINT NOT NULL DEFAULT 0"},
				{"updated_at INTEGER NOT NULL", "updated_at BIGINT NOT NULL DEFAULT 0"},
				{"sent_at INTEGER NOT NULL DEFAULT 0", "sent_at BIGINT NOT NULL DEFAULT 0"},
			},
			sqliteExtra: []string{"UNIQUE(campaign_id, email)"},
			mysqlExtra:  []string{"UNIQUE KEY uk_newsletter_deliveries_campaign_email (campaign_id, email)"},
		},
		{
			name: "indexnow_queue",
			columns: []ddlColumn{
				{"id INTEGER PRIMARY KEY AUTOINCREMENT", "id BIGINT PRIMARY KEY AUTO_INCREMENT"},
				{"url TEXT NOT NULL", "url TEXT NOT NULL"},
				{"url_hash TEXT NOT NULL UNIQUE", "url_hash VARCHAR(64) NOT NULL"},
				{"attempts INTEGER NOT NULL DEFAULT 0", "attempts INT NOT NULL DEFAULT 0"},
				{"next_attempt_at INTEGER NOT NULL DEFAULT 0", "next_attempt_at BIGINT NOT NULL DEFAULT 0"},
				{"last_error TEXT NOT NULL DEFAULT ''", "last_error TEXT NOT NULL"},
				{"created_at INTEGER NOT NULL", "created_at BIGINT NOT NULL DEFAULT 0"},
				{"updated_at INTEGER NOT NULL", "updated_at BIGINT NOT NULL DEFAULT 0"},
			},
			mysqlExtra: []string{
				"UNIQUE KEY uk_indexnow_queue_url_hash (url_hash)",
				"INDEX idx_indexnow_queue_next (next_attempt_at, id)",
			},
			sqliteIndexes: []string{"CREATE INDEX IF NOT EXISTS idx_indexnow_queue_next ON indexnow_queue (next_attempt_at, id)"},
		},
		{
			name: "indexnow_log",
			columns: []ddlColumn{
				{"id INTEGER PRIMARY KEY AUTOINCREMENT", "id BIGINT PRIMARY KEY AUTO_INCREMENT"},
				{"url TEXT NOT NULL", "url TEXT NOT NULL"},
				{"url_hash TEXT NOT NULL UNIQUE", "url_hash VARCHAR(64) NOT NULL"},
				{"submitted_at INTEGER NOT NULL", "submitted_at BIGINT NOT NULL DEFAULT 0"},
				{"ok INTEGER NOT NULL", "ok TINYINT NOT NULL"},
				{"error TEXT NOT NULL DEFAULT ''", "error TEXT NOT NULL"},
			},
			mysqlExtra: []string{
				"UNIQUE KEY uk_indexnow_log_url_hash (url_hash)",
				"INDEX idx_indexnow_log_submitted (submitted_at)",
			},
			sqliteIndexes: []string{"CREATE INDEX IF NOT EXISTS idx_indexnow_log_submitted ON indexnow_log (submitted_at)"},
		},
	}
	for _, stmt := range renderDDL(s.dialect, "\t\t\t\t", "\t\t\t\t", tables) {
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

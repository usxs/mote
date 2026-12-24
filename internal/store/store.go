// Package store is Mote's persistence layer. It speaks both SQLite (the
// default, via the pure-Go modernc driver) and MySQL, using portable SQL and a
// small dialect switch only where the two engines genuinely differ.
package store

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/go-sql-driver/mysql"
	_ "github.com/go-sql-driver/mysql"
	_ "modernc.org/sqlite"

	"github.com/usxs/mote/internal/config"
)

// Store wraps a SQL database and caches site settings for hot paths.
type Store struct {
	db      *sql.DB
	dialect string // "sqlite" or "mysql"
	fts     bool   // SQLite FTS5 search index is available

	settingsMu sync.RWMutex
	settings   map[string]string
}

// Open connects to the configured database, checks connectivity and applies
// migrations. It is safe to call repeatedly with different configs; the caller
// owns the returned store and must Close it.
func Open(cfg config.Database, dataDir string) (*Store, error) {
	driver := strings.ToLower(strings.TrimSpace(cfg.Driver))
	if driver == "" {
		driver = "sqlite"
	}
	var (
		db  *sql.DB
		err error
	)
	switch driver {
	case "sqlite":
		dsn := strings.TrimSpace(cfg.DSN)
		var u *url.URL
		if dsn == "" {
			u = &url.URL{Scheme: "file", Path: filepath.Join(dataDir, "mote.db")}
		} else if strings.HasPrefix(dsn, "file:") {
			u, err = url.Parse(dsn)
			if err != nil {
				return nil, fmt.Errorf("parse sqlite dsn: %w", err)
			}
		} else {
			u = &url.URL{Scheme: "file", Path: dsn}
		}
		q := u.Query()
		if q.Get("_pragma") == "" {
			q.Add("_pragma", "busy_timeout(5000)")
			q.Add("_pragma", "journal_mode(WAL)")
			q.Add("_pragma", "foreign_keys(1)")
			q.Add("_pragma", "synchronous(NORMAL)")
		}
		u.RawQuery = q.Encode()
		db, err = sql.Open("sqlite", u.String())
		if err != nil {
			return nil, fmt.Errorf("open sqlite: %w", err)
		}
		db.SetMaxOpenConns(4)
		db.SetMaxIdleConns(4)
		db.SetConnMaxLifetime(0)
	case "mysql":
		raw := strings.TrimSpace(cfg.DSN)
		if raw == "" {
			return nil, fmt.Errorf("mysql dsn is empty")
		}
		mc, err := mysql.ParseDSN(raw)
		if err != nil {
			return nil, fmt.Errorf("parse mysql dsn: %w", err)
		}
		if mc.Params == nil {
			mc.Params = map[string]string{}
		}
		if _, ok := mc.Params["charset"]; !ok {
			mc.Params["charset"] = "utf8mb4"
		}
		if mc.Collation == "" {
			mc.Collation = "utf8mb4_unicode_ci"
		}
		mc.ParseTime = false
		db, err = sql.Open("mysql", mc.FormatDSN())
		if err != nil {
			return nil, fmt.Errorf("open mysql: %w", err)
		}
		db.SetMaxOpenConns(20)
		db.SetMaxIdleConns(10)
		db.SetConnMaxLifetime(5 * time.Minute)
	default:
		return nil, fmt.Errorf("unsupported database driver %q", driver)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("connect %s: %w", driver, err)
	}

	s := &Store{db: db, dialect: driver, settings: map[string]string{}}
	if err := s.Migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	// migrateV2 creates the FTS index and only runs when upgrading an older
	// schema. Detect the table for databases that are already migrated, so
	// search keeps refreshing after a restart.
	if s.dialect == "sqlite" {
		var fts int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'search_fts'`).Scan(&fts); err == nil && fts > 0 {
			s.fts = true
		}
	}
	if err := s.LoadSettings(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	s.RebuildSearchBestEffort(ctx)
	return s, nil
}

// Close closes the underlying database.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// DB exposes the raw connection for health checks and tests.
func (s *Store) DB() *sql.DB { return s.db }

// Dialect returns "sqlite" or "mysql".
func (s *Store) Dialect() string { return s.dialect }

// Ping verifies the database is reachable.
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

// Migrate creates the schema when needed and records the migration version.
func (s *Store) Migrate(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		applied_at BIGINT NOT NULL
	)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}
	var current int
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&current); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	schema := schemaSQLite
	if s.dialect == "mysql" {
		schema = schemaMySQL
	}
	if current < 1 {
		for _, stmt := range splitStatements(schema) {
			if _, err := s.db.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("apply schema: %w\nstatement: %s", err, firstLine(stmt))
			}
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (1, ?)`, time.Now().Unix()); err != nil {
			return fmt.Errorf("record schema version: %w", err)
		}
		current = 1
	}
	if current < 2 {
		if err := s.migrateV2(ctx); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (2, ?)`, time.Now().Unix()); err != nil {
			return fmt.Errorf("record schema version 2: %w", err)
		}
		current = 2
	}
	if current < 3 {
		if err := s.migrateV3(ctx); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (3, ?)`, time.Now().Unix()); err != nil {
			return fmt.Errorf("record schema version 3: %w", err)
		}
		current = 3
	}
	if current < 4 {
		if err := s.migrateV4(ctx); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (4, ?)`, time.Now().Unix()); err != nil {
			return fmt.Errorf("record schema version 4: %w", err)
		}
		current = 4
	}
	if current < 5 {
		if err := s.migrateV5(ctx); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (5, ?)`, time.Now().Unix()); err != nil {
			return fmt.Errorf("record schema version 5: %w", err)
		}
		current = 5
	}
	if current < 6 {
		if err := s.migrateV6(ctx); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (6, ?)`, time.Now().Unix()); err != nil {
			return fmt.Errorf("record schema version 6: %w", err)
		}
	}
	if current < 7 {
		if err := s.migrateV7(ctx); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (7, ?)`, time.Now().Unix()); err != nil {
			return fmt.Errorf("record schema version 7: %w", err)
		}
	}
	if current < 8 {
		if err := s.migrateV8(ctx); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (8, ?)`, time.Now().Unix()); err != nil {
			return fmt.Errorf("record schema version 8: %w", err)
		}
	}
	if current < 9 {
		if err := s.migrateV9(ctx); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (9, ?)`, time.Now().Unix()); err != nil {
			return fmt.Errorf("record schema version 9: %w", err)
		}
	}
	if current < 10 {
		if err := s.migrateV10(ctx); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (10, ?)`, time.Now().Unix()); err != nil {
			return fmt.Errorf("record schema version 10: %w", err)
		}
	}
	if current < 11 {
		if err := s.migrateV11(ctx); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (11, ?)`, time.Now().Unix()); err != nil {
			return fmt.Errorf("record schema version 11: %w", err)
		}
		current = 11
	}
	if current < 12 {
		if err := s.migrateV12(ctx); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (12, ?)`, time.Now().Unix()); err != nil {
			return fmt.Errorf("record schema version 12: %w", err)
		}
		current = 12
	}
	if current < 13 {
		if err := s.migrateV13(ctx); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (13, ?)`, time.Now().Unix()); err != nil {
			return fmt.Errorf("record schema version 13: %w", err)
		}
		current = 13
	}
	if current < 14 {
		if err := s.migrateV14(ctx); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (14, ?)`, time.Now().Unix()); err != nil {
			return fmt.Errorf("record schema version 14: %w", err)
		}
		current = 14
	}
	if current < 15 {
		if err := s.migrateV15(ctx); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (15, ?)`, time.Now().Unix()); err != nil {
			return fmt.Errorf("record schema version 15: %w", err)
		}
	}
	if current < 16 {
		if err := s.migrateV16(ctx); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (16, ?)`, time.Now().Unix()); err != nil {
			return fmt.Errorf("record schema version 16: %w", err)
		}
	}
	return nil
}

// migrateV12 adds recycle-bin columns, page/moment visibility and redirects.
func (s *Store) migrateV12(ctx context.Context) error {
	columns := []struct {
		table string
		name  string
		typ   string
	}{
		{"posts", "deleted_at", "BIGINT NOT NULL DEFAULT 0"},
		{"pages", "pinned", "TINYINT NOT NULL DEFAULT 0"},
		{"pages", "hidden", "TINYINT NOT NULL DEFAULT 0"},
		{"pages", "deleted_at", "BIGINT NOT NULL DEFAULT 0"},
		{"moments", "pinned", "TINYINT NOT NULL DEFAULT 0"},
		{"moments", "hidden", "TINYINT NOT NULL DEFAULT 0"},
		{"moments", "deleted_at", "BIGINT NOT NULL DEFAULT 0"},
	}
	for _, col := range columns {
		_, err := s.db.ExecContext(ctx, `ALTER TABLE `+col.table+` ADD COLUMN `+col.name+` `+col.typ)
		if err != nil && !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return fmt.Errorf("add %s.%s: %w", col.table, col.name, err)
		}
	}
	table := `CREATE TABLE IF NOT EXISTS redirects (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		source TEXT NOT NULL UNIQUE,
		target TEXT NOT NULL,
		auto INTEGER NOT NULL DEFAULT 0,
		hits INTEGER NOT NULL DEFAULT 0,
		last_hit_at INTEGER NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL DEFAULT 0,
		updated_at INTEGER NOT NULL DEFAULT 0
	)`
	if s.dialect == "mysql" {
		table = `CREATE TABLE IF NOT EXISTS redirects (
			id BIGINT PRIMARY KEY AUTO_INCREMENT,
			source VARCHAR(500) NOT NULL,
			target VARCHAR(500) NOT NULL,
			auto TINYINT NOT NULL DEFAULT 0,
			hits BIGINT NOT NULL DEFAULT 0,
			last_hit_at BIGINT NOT NULL DEFAULT 0,
			created_at BIGINT NOT NULL DEFAULT 0,
			updated_at BIGINT NOT NULL DEFAULT 0,
			UNIQUE KEY uk_redirects_source (source)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`
	}
	if _, err := s.db.ExecContext(ctx, table); err != nil {
		return fmt.Errorf("create redirects: %w", err)
	}
	return nil
}

// migrateV11 adds triggers that keep the external-content FTS index in sync
// whenever a single search_docs row is inserted, updated or deleted.
func (s *Store) migrateV11(ctx context.Context) error {
	if s.dialect != "sqlite" {
		return nil
	}
	var tables int
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM sqlite_master
		WHERE type = 'table' AND name IN ('search_docs', 'search_fts')`).Scan(&tables); err != nil {
		return fmt.Errorf("check search tables: %w", err)
	}
	if tables < 2 {
		return nil
	}
	statements := []string{
		`DROP TRIGGER IF EXISTS search_docs_ai`,
		`DROP TRIGGER IF EXISTS search_docs_ad`,
		`DROP TRIGGER IF EXISTS search_docs_au`,
		`CREATE TRIGGER search_docs_ai AFTER INSERT ON search_docs BEGIN
			INSERT INTO search_fts(rowid, title, body) VALUES (new.id, new.title, new.body);
		END`,
		`CREATE TRIGGER search_docs_ad AFTER DELETE ON search_docs BEGIN
			INSERT INTO search_fts(search_fts, rowid, title, body)
			VALUES ('delete', old.id, old.title, old.body);
		END`,
		`CREATE TRIGGER search_docs_au AFTER UPDATE ON search_docs BEGIN
			INSERT INTO search_fts(search_fts, rowid, title, body)
			VALUES ('delete', old.id, old.title, old.body);
			INSERT INTO search_fts(rowid, title, body) VALUES (new.id, new.title, new.body);
		END`,
		// Existing databases may have a stale index; rebuild once when the
		// triggers are first installed.
		`INSERT INTO search_fts(search_fts) VALUES ('rebuild')`,
	}
	for _, stmt := range statements {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migrate search triggers: %w", err)
		}
	}
	return nil
}

// migrateV7 records the source IP and device description of the latest API
// key use so the admin UI can show paired mobile devices.
func (s *Store) migrateV7(ctx context.Context) error {
	ipType := "TEXT NOT NULL DEFAULT ''"
	deviceType := "TEXT NOT NULL DEFAULT ''"
	if s.dialect == "mysql" {
		ipType = "VARCHAR(64) NOT NULL DEFAULT ''"
		deviceType = "VARCHAR(191) NOT NULL DEFAULT ''"
	}
	columns := []struct {
		name string
		typ  string
	}{
		{"last_used_ip", ipType},
		{"last_used_device", deviceType},
	}
	for _, col := range columns {
		_, err := s.db.ExecContext(ctx, `ALTER TABLE api_keys ADD COLUMN `+col.name+` `+col.typ)
		if err != nil && !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return fmt.Errorf("add api_keys.%s: %w", col.name, err)
		}
	}
	return nil
}

// migrateV9 separates ordinary API keys from mobile app pairing credentials.
// Legacy rows predate the kind column, so they are cleared and must be
// re-issued under the explicit api/app contract.
func (s *Store) migrateV9(ctx context.Context) error {
	kindType := "TEXT NOT NULL DEFAULT 'api'"
	if s.dialect == "mysql" {
		kindType = "VARCHAR(16) NOT NULL DEFAULT 'api'"
	}
	if _, err := s.db.ExecContext(ctx, `ALTER TABLE api_keys ADD COLUMN kind `+kindType); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return fmt.Errorf("add api_keys.kind: %w", err)
		}
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM api_keys`); err != nil {
		return fmt.Errorf("clear legacy api keys: %w", err)
	}
	return nil
}

// migrateV8 lets comments target moments, records whether a reply came from
// the site owner, and adds anonymous moment likes.
func (s *Store) migrateV8(ctx context.Context) error {
	if s.dialect == "mysql" {
		return s.migrateV8MySQL(ctx)
	}
	return s.migrateV8SQLite(ctx)
}

func (s *Store) migrateV8MySQL(ctx context.Context) error {
	columns := []string{
		`ALTER TABLE comments MODIFY COLUMN post_id BIGINT NULL`,
		`ALTER TABLE comments ADD COLUMN moment_id BIGINT NULL`,
		`ALTER TABLE comments ADD COLUMN is_owner TINYINT NOT NULL DEFAULT 0`,
	}
	for _, stmt := range columns {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			msg := strings.ToLower(err.Error())
			if strings.Contains(msg, "duplicate column") || strings.Contains(msg, "duplicate key name") {
				continue
			}
			return fmt.Errorf("migrate v8 comments: %w", err)
		}
	}
	extras := []string{
		`ALTER TABLE comments ADD INDEX idx_comments_moment (moment_id, status, created_at)`,
		`ALTER TABLE comments ADD INDEX idx_comments_parent (parent_id, created_at)`,
		`ALTER TABLE comments ADD CONSTRAINT fk_comments_moment FOREIGN KEY (moment_id) REFERENCES moments(id) ON DELETE CASCADE`,
	}
	for _, stmt := range extras {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			msg := strings.ToLower(err.Error())
			if strings.Contains(msg, "duplicate key name") || strings.Contains(msg, "duplicate foreign key") || strings.Contains(msg, "Duplicate") {
				continue
			}
			return fmt.Errorf("migrate v8 comments index: %w", err)
		}
	}
	_, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS moment_likes (
		id BIGINT PRIMARY KEY AUTO_INCREMENT,
		moment_id BIGINT NOT NULL,
		visitor_hash VARCHAR(64) NOT NULL,
		created_at BIGINT NOT NULL DEFAULT 0,
		UNIQUE KEY uk_moment_likes (moment_id, visitor_hash),
		KEY idx_moment_likes_moment (moment_id),
		CONSTRAINT fk_moment_likes_moment FOREIGN KEY (moment_id) REFERENCES moments(id) ON DELETE CASCADE
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`)
	if err != nil {
		return fmt.Errorf("create moment_likes: %w", err)
	}
	return nil
}

func (s *Store) migrateV8SQLite(ctx context.Context) error {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
		return fmt.Errorf("disable foreign keys: %w", err)
	}
	defer func() { _, _ = conn.ExecContext(context.Background(), `PRAGMA foreign_keys = ON`) }()

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	hasMoment, hasOwner := false, false
	rows, err := tx.QueryContext(ctx, `PRAGMA table_info(comments)`)
	if err != nil {
		return fmt.Errorf("inspect comments: %w", err)
	}
	for rows.Next() {
		var (
			cid, notNull, pk int
			name, typ        string
			dflt             sql.NullString
		)
		if err := rows.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		if name == "moment_id" {
			hasMoment = true
		}
		if name == "is_owner" {
			hasOwner = true
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	if !hasMoment || !hasOwner {
		statements := []string{
			`CREATE TABLE comments_v8 (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				post_id INTEGER,
				moment_id INTEGER,
				parent_id INTEGER,
				name TEXT NOT NULL,
				email TEXT NOT NULL DEFAULT '',
				content TEXT NOT NULL,
				status TEXT NOT NULL DEFAULT 'pending',
				is_owner INTEGER NOT NULL DEFAULT 0,
				ip TEXT NOT NULL DEFAULT '',
				user_agent TEXT NOT NULL DEFAULT '',
				created_at INTEGER NOT NULL DEFAULT 0,
				FOREIGN KEY (post_id) REFERENCES posts(id) ON DELETE CASCADE,
				FOREIGN KEY (moment_id) REFERENCES moments(id) ON DELETE CASCADE,
				FOREIGN KEY (parent_id) REFERENCES comments(id) ON DELETE CASCADE
			)`,
			`INSERT INTO comments_v8 (id, post_id, moment_id, parent_id, name, email, content, status, is_owner, ip, user_agent, created_at)
				SELECT id, post_id, NULL, parent_id, name, email, content, status, 0, ip, user_agent, created_at FROM comments`,
			`DROP TABLE comments`,
			`ALTER TABLE comments_v8 RENAME TO comments`,
			`CREATE INDEX idx_comments_post ON comments (post_id, status, created_at)`,
			`CREATE INDEX idx_comments_status ON comments (status, created_at)`,
			`CREATE INDEX idx_comments_moment ON comments (moment_id, status, created_at)`,
			`CREATE INDEX idx_comments_parent ON comments (parent_id, created_at)`,
		}
		for _, stmt := range statements {
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("migrate v8 comments: %w", err)
			}
		}
	}

	statements := []string{
		`CREATE TABLE IF NOT EXISTS moment_likes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			moment_id INTEGER NOT NULL,
			visitor_hash TEXT NOT NULL,
			created_at INTEGER NOT NULL DEFAULT 0,
			UNIQUE (moment_id, visitor_hash),
			FOREIGN KEY (moment_id) REFERENCES moments(id) ON DELETE CASCADE
		)`,
		`CREATE INDEX IF NOT EXISTS idx_moment_likes_moment ON moment_likes (moment_id)`,
	}
	for _, stmt := range statements {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migrate v8 moment_likes: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return nil
}

// migrateV6 adds editable notification templates for email and Bark.
func (s *Store) migrateV6(ctx context.Context) error {
	table := `CREATE TABLE IF NOT EXISTS notification_templates (
		scene TEXT PRIMARY KEY,
		subject TEXT NOT NULL DEFAULT '',
		html TEXT NOT NULL DEFAULT '',
		bark_title TEXT NOT NULL DEFAULT '',
		bark_body TEXT NOT NULL DEFAULT '',
		bark_group TEXT NOT NULL DEFAULT '',
		bark_icon TEXT NOT NULL DEFAULT '',
		bark_sound TEXT NOT NULL DEFAULT '',
		updated_at INTEGER NOT NULL DEFAULT 0
	)`
	if s.dialect == "mysql" {
		table = `CREATE TABLE IF NOT EXISTS notification_templates (
			scene VARCHAR(80) PRIMARY KEY,
			subject TEXT NULL,
			html LONGTEXT NULL,
			bark_title TEXT NULL,
			bark_body TEXT NULL,
			bark_group VARCHAR(191) NOT NULL DEFAULT '',
			bark_icon VARCHAR(500) NOT NULL DEFAULT '',
			bark_sound VARCHAR(191) NOT NULL DEFAULT '',
			updated_at BIGINT NOT NULL DEFAULT 0
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`
	}
	if _, err := s.db.ExecContext(ctx, table); err != nil {
		return fmt.Errorf("create notification_templates: %w", err)
	}
	return nil
}

// migrateV5 adds the link exchange and site monitor modules.
func (s *Store) migrateV5(ctx context.Context) error {
	var statements []string
	if s.dialect == "mysql" {
		statements = []string{
			`CREATE TABLE IF NOT EXISTS links (
				id BIGINT PRIMARY KEY AUTO_INCREMENT,
				name VARCHAR(191) NOT NULL,
				url VARCHAR(500) NOT NULL UNIQUE,
				icon VARCHAR(500) NULL,
				email VARCHAR(191) NULL,
				description TEXT NULL,
				status VARCHAR(20) NOT NULL DEFAULT 'pending',
				sort_order BIGINT NOT NULL DEFAULT 0,
				created_at BIGINT NOT NULL DEFAULT 0,
				updated_at BIGINT NOT NULL DEFAULT 0,
				INDEX idx_links_status (status, sort_order)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
			`CREATE TABLE IF NOT EXISTS monitors (
				id BIGINT PRIMARY KEY AUTO_INCREMENT,
				name VARCHAR(191) NOT NULL,
				url VARCHAR(500) NOT NULL,
				interval_sec BIGINT NOT NULL DEFAULT 300,
				timeout_sec BIGINT NOT NULL DEFAULT 10,
				enabled TINYINT NOT NULL DEFAULT 1,
				last_status BIGINT NOT NULL DEFAULT 0,
				is_up TINYINT NOT NULL DEFAULT 0,
				last_latency_ms BIGINT NOT NULL DEFAULT 0,
				last_checked_at BIGINT NOT NULL DEFAULT 0,
				created_at BIGINT NOT NULL DEFAULT 0,
				updated_at BIGINT NOT NULL DEFAULT 0,
				INDEX idx_monitors_enabled (enabled)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
			`CREATE TABLE IF NOT EXISTS monitor_logs (
				id BIGINT PRIMARY KEY AUTO_INCREMENT,
				monitor_id BIGINT NOT NULL,
				status_code BIGINT NOT NULL DEFAULT 0,
				is_up TINYINT NOT NULL DEFAULT 0,
				latency_ms BIGINT NOT NULL DEFAULT 0,
				error_msg TEXT NULL,
				checked_at BIGINT NOT NULL DEFAULT 0,
				INDEX idx_monitor_logs_monitor (monitor_id, checked_at),
				INDEX idx_monitor_logs_checked (checked_at),
				CONSTRAINT fk_monitor_logs_monitor FOREIGN KEY (monitor_id) REFERENCES monitors(id) ON DELETE CASCADE
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		}
	} else {
		statements = []string{
			`CREATE TABLE IF NOT EXISTS links (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				name TEXT NOT NULL,
				url TEXT NOT NULL UNIQUE,
				icon TEXT NOT NULL DEFAULT '',
				email TEXT NOT NULL DEFAULT '',
				description TEXT NOT NULL DEFAULT '',
				status TEXT NOT NULL DEFAULT 'pending',
				sort_order INTEGER NOT NULL DEFAULT 0,
				created_at INTEGER NOT NULL DEFAULT 0,
				updated_at INTEGER NOT NULL DEFAULT 0
			)`,
			`CREATE INDEX IF NOT EXISTS idx_links_status ON links (status, sort_order)`,
			`CREATE TABLE IF NOT EXISTS monitors (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				name TEXT NOT NULL,
				url TEXT NOT NULL,
				interval_sec INTEGER NOT NULL DEFAULT 300,
				timeout_sec INTEGER NOT NULL DEFAULT 10,
				enabled INTEGER NOT NULL DEFAULT 1,
				last_status INTEGER NOT NULL DEFAULT 0,
				is_up INTEGER NOT NULL DEFAULT 0,
				last_latency_ms INTEGER NOT NULL DEFAULT 0,
				last_checked_at INTEGER NOT NULL DEFAULT 0,
				created_at INTEGER NOT NULL DEFAULT 0,
				updated_at INTEGER NOT NULL DEFAULT 0
			)`,
			`CREATE INDEX IF NOT EXISTS idx_monitors_enabled ON monitors (enabled)`,
			`CREATE TABLE IF NOT EXISTS monitor_logs (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				monitor_id INTEGER NOT NULL,
				status_code INTEGER NOT NULL DEFAULT 0,
				is_up INTEGER NOT NULL DEFAULT 0,
				latency_ms INTEGER NOT NULL DEFAULT 0,
				error_msg TEXT NOT NULL DEFAULT '',
				checked_at INTEGER NOT NULL DEFAULT 0,
				FOREIGN KEY (monitor_id) REFERENCES monitors(id) ON DELETE CASCADE
			)`,
			`CREATE INDEX IF NOT EXISTS idx_monitor_logs_monitor ON monitor_logs (monitor_id, checked_at)`,
			`CREATE INDEX IF NOT EXISTS idx_monitor_logs_checked ON monitor_logs (checked_at)`,
		}
	}
	for _, stmt := range statements {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migrate v5: %w\nstatement: %s", err, firstLine(stmt))
		}
	}
	return nil
}

// migrateV4 adds two-step verification (TOTP + recovery codes) and WebAuthn
// passkey storage.
func (s *Store) migrateV4(ctx context.Context) error {
	text := "TEXT NOT NULL DEFAULT ''"
	flag := "INTEGER NOT NULL DEFAULT 0"
	if s.dialect == "mysql" {
		text = "TEXT NULL"
		flag = "TINYINT NOT NULL DEFAULT 0"
	}
	columns := []struct {
		name string
		typ  string
	}{
		{"totp_secret", text},
		{"totp_enabled", flag},
		{"recovery_codes", text},
	}
	for _, col := range columns {
		_, err := s.db.ExecContext(ctx, `ALTER TABLE admins ADD COLUMN `+col.name+` `+col.typ)
		if err != nil && !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return fmt.Errorf("add admins.%s: %w", col.name, err)
		}
	}
	table := `CREATE TABLE IF NOT EXISTS webauthn_credentials (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		admin_id INTEGER NOT NULL,
		name TEXT NOT NULL DEFAULT '',
		credential_id TEXT NOT NULL UNIQUE,
		data TEXT NOT NULL DEFAULT '',
		sign_count INTEGER NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL DEFAULT 0,
		last_used_at INTEGER NOT NULL DEFAULT 0
	)`
	if s.dialect == "mysql" {
		table = `CREATE TABLE IF NOT EXISTS webauthn_credentials (
			id BIGINT PRIMARY KEY AUTO_INCREMENT,
			admin_id BIGINT NOT NULL,
			name VARCHAR(191) NOT NULL DEFAULT '',
			credential_id VARCHAR(255) NOT NULL UNIQUE,
			data LONGTEXT NULL,
			sign_count BIGINT NOT NULL DEFAULT 0,
			created_at BIGINT NOT NULL DEFAULT 0,
			last_used_at BIGINT NOT NULL DEFAULT 0,
			INDEX idx_webauthn_admin (admin_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`
	}
	if _, err := s.db.ExecContext(ctx, table); err != nil {
		return fmt.Errorf("create webauthn_credentials: %w", err)
	}
	return nil
}

// migrateV3 adds visibility and password-protected post columns.
func (s *Store) migrateV3(ctx context.Context) error {
	text := "TEXT NOT NULL DEFAULT ''"
	flag := "INTEGER NOT NULL DEFAULT 0"
	if s.dialect == "mysql" {
		text = "TEXT NULL"
		flag = "TINYINT NOT NULL DEFAULT 0"
	}
	columns := []struct {
		name string
		typ  string
	}{
		{"hidden", flag},
		{"encrypted", flag},
		{"enc_hint", text},
		{"enc_salt", text},
		{"enc_iv", text},
		{"enc_tag", text},
		{"enc_data", text},
	}
	for _, col := range columns {
		_, err := s.db.ExecContext(ctx, `ALTER TABLE posts ADD COLUMN `+col.name+` `+col.typ)
		if err != nil && !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return fmt.Errorf("add posts.%s: %w", col.name, err)
		}
	}
	return nil
}

// migrateV2 adds responsive media metadata and the SQLite full-text index.
// FTS5 is optional: if the SQLite build lacks it (or trigram tokenization), the
// feature degrades to the original LIKE search instead of failing startup.
func (s *Store) migrateV2(ctx context.Context) error {
	column := "TEXT NOT NULL DEFAULT '[]'"
	if s.dialect == "mysql" {
		column = "LONGTEXT NULL"
	}
	if _, err := s.db.ExecContext(ctx, `ALTER TABLE media ADD COLUMN variants `+column); err != nil {
		// A fresh schema may already contain the column in a future release.
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return fmt.Errorf("add media.variants: %w", err)
		}
	}
	if s.dialect != "sqlite" {
		return nil
	}
	if _, err := s.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS search_docs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			kind TEXT NOT NULL,
			ref_id INTEGER NOT NULL,
			slug TEXT NOT NULL DEFAULT '',
			title TEXT NOT NULL DEFAULT '',
			body TEXT NOT NULL DEFAULT '',
			excerpt TEXT NOT NULL DEFAULT '',
			url TEXT NOT NULL DEFAULT '',
			group_name TEXT NOT NULL DEFAULT '',
			published_at INTEGER NOT NULL DEFAULT 0,
			UNIQUE (kind, ref_id)
		)`); err != nil {
		return fmt.Errorf("create search_docs: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `
		CREATE VIRTUAL TABLE IF NOT EXISTS search_fts USING fts5(
			title, body,
			content='search_docs', content_rowid='id',
			tokenize='trigram'
		)`); err != nil {
		// unicode61 still handles word-based queries; Chinese substring search
		// then falls back to LIKE for short queries.
		if _, fallbackErr := s.db.ExecContext(ctx, `
			CREATE VIRTUAL TABLE IF NOT EXISTS search_fts USING fts5(
				title, body,
				content='search_docs', content_rowid='id',
				tokenize='unicode61'
			)`); fallbackErr != nil {
			return fmt.Errorf("create search_fts: %w", fallbackErr)
		}
	}
	s.fts = true
	return nil
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func splitStatements(s string) []string {
	parts := strings.Split(s, ";")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// LoadSettings refreshes the in-memory settings cache.
func (s *Store) LoadSettings(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT k, v FROM settings`)
	if err != nil {
		return fmt.Errorf("load settings: %w", err)
	}
	defer rows.Close()
	next := make(map[string]string, 32)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return err
		}
		next[k] = v
	}
	if err := rows.Err(); err != nil {
		return err
	}
	s.settingsMu.Lock()
	s.settings = next
	s.settingsMu.Unlock()
	return nil
}

// Setting returns a cached setting or the fallback.
func (s *Store) Setting(key, fallback string) string {
	s.settingsMu.RLock()
	defer s.settingsMu.RUnlock()
	if v, ok := s.settings[key]; ok && v != "" {
		return v
	}
	return fallback
}

// Settings returns a copy of the cached settings.
func (s *Store) Settings() map[string]string {
	s.settingsMu.RLock()
	defer s.settingsMu.RUnlock()
	out := make(map[string]string, len(s.settings))
	for k, v := range s.settings {
		out[k] = v
	}
	return out
}

// SetSettings upserts a batch of settings inside one transaction and refreshes
// the cache.
func (s *Store) SetSettings(ctx context.Context, values map[string]string) error {
	if len(values) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	query := `INSERT INTO settings (k, v) VALUES (?, ?) ON CONFLICT(k) DO UPDATE SET v = excluded.v`
	if s.dialect == "mysql" {
		query = `INSERT INTO settings (k, v) VALUES (?, ?) ON DUPLICATE KEY UPDATE v = VALUES(v)`
	}
	for k, v := range values {
		if _, err := tx.ExecContext(ctx, query, k, v); err != nil {
			return fmt.Errorf("save setting %s: %w", k, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.LoadSettings(ctx)
}

const schemaSQLite = `
CREATE TABLE IF NOT EXISTS admins (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  username TEXT NOT NULL UNIQUE,
  password_hash TEXT NOT NULL,
  totp_secret TEXT NOT NULL DEFAULT '',
  totp_enabled INTEGER NOT NULL DEFAULT 0,
  recovery_codes TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS sessions (
  token_hash TEXT PRIMARY KEY,
  admin_id INTEGER NOT NULL,
  name TEXT NOT NULL DEFAULT '',
  ip TEXT NOT NULL DEFAULT '',
  user_agent TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL DEFAULT 0,
  last_seen_at INTEGER NOT NULL DEFAULT 0,
  expires_at INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS api_keys (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL DEFAULT '',
  prefix TEXT NOT NULL DEFAULT '',
  key_hash TEXT NOT NULL UNIQUE,
  scope TEXT NOT NULL DEFAULT 'read',
  kind TEXT NOT NULL DEFAULT 'api',
  created_at INTEGER NOT NULL DEFAULT 0,
  last_used_at INTEGER NOT NULL DEFAULT 0,
  last_used_ip TEXT NOT NULL DEFAULT '',
  last_used_device TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS settings (
  k TEXT PRIMARY KEY,
  v TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS categories (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  slug TEXT NOT NULL UNIQUE,
  description TEXT NOT NULL DEFAULT '',
  sort INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS tags (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  slug TEXT NOT NULL UNIQUE,
  created_at INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS posts (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  slug TEXT NOT NULL UNIQUE,
  title TEXT NOT NULL DEFAULT '',
  excerpt TEXT NOT NULL DEFAULT '',
  content TEXT NOT NULL DEFAULT '',
  content_html TEXT NOT NULL DEFAULT '',
  cover TEXT NOT NULL DEFAULT '',
  category_id INTEGER,
  status TEXT NOT NULL DEFAULT 'draft',
  pinned INTEGER NOT NULL DEFAULT 0,
  allow_comments INTEGER NOT NULL DEFAULT 1,
  views INTEGER NOT NULL DEFAULT 0,
  published_at INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL DEFAULT 0,
  FOREIGN KEY (category_id) REFERENCES categories(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_posts_status ON posts (status, published_at);
CREATE INDEX IF NOT EXISTS idx_posts_category ON posts (category_id);

CREATE TABLE IF NOT EXISTS post_tags (
  post_id INTEGER NOT NULL,
  tag_id INTEGER NOT NULL,
  PRIMARY KEY (post_id, tag_id),
  FOREIGN KEY (post_id) REFERENCES posts(id) ON DELETE CASCADE,
  FOREIGN KEY (tag_id) REFERENCES tags(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_post_tags_tag ON post_tags (tag_id);

CREATE TABLE IF NOT EXISTS moments (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  content TEXT NOT NULL DEFAULT '',
  content_html TEXT NOT NULL DEFAULT '',
  images TEXT NOT NULL DEFAULT '[]',
  status TEXT NOT NULL DEFAULT 'published',
  created_at INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_moments_status ON moments (status, created_at);

CREATE TABLE IF NOT EXISTS pages (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  slug TEXT NOT NULL UNIQUE,
  title TEXT NOT NULL DEFAULT '',
  content TEXT NOT NULL DEFAULT '',
  content_html TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'published',
  created_at INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS nav_groups (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  slug TEXT NOT NULL UNIQUE,
  description TEXT NOT NULL DEFAULT '',
  sort INTEGER NOT NULL DEFAULT 0,
  collapsed INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS nav_items (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  group_id INTEGER NOT NULL,
  name TEXT NOT NULL,
  url TEXT NOT NULL,
  icon TEXT NOT NULL DEFAULT '',
  description TEXT NOT NULL DEFAULT '',
  sort INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL DEFAULT 0,
  FOREIGN KEY (group_id) REFERENCES nav_groups(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_nav_items_group ON nav_items (group_id, sort);

CREATE TABLE IF NOT EXISTS comments (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  post_id INTEGER NOT NULL,
  parent_id INTEGER,
  name TEXT NOT NULL,
  email TEXT NOT NULL DEFAULT '',
  content TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'pending',
  ip TEXT NOT NULL DEFAULT '',
  user_agent TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL DEFAULT 0,
  FOREIGN KEY (post_id) REFERENCES posts(id) ON DELETE CASCADE,
  FOREIGN KEY (parent_id) REFERENCES comments(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_comments_post ON comments (post_id, status, created_at);
CREATE INDEX IF NOT EXISTS idx_comments_status ON comments (status, created_at);

CREATE TABLE IF NOT EXISTS media (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  path TEXT NOT NULL UNIQUE,
  filename TEXT NOT NULL DEFAULT '',
  mime TEXT NOT NULL DEFAULT '',
  size INTEGER NOT NULL DEFAULT 0,
  width INTEGER NOT NULL DEFAULT 0,
  height INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL DEFAULT 0
);
`

const schemaMySQL = `
CREATE TABLE IF NOT EXISTS admins (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  username VARCHAR(191) NOT NULL UNIQUE,
  password_hash VARCHAR(255) NOT NULL,
  totp_secret TEXT NULL,
  totp_enabled TINYINT NOT NULL DEFAULT 0,
  recovery_codes TEXT NULL,
  created_at BIGINT NOT NULL DEFAULT 0,
  updated_at BIGINT NOT NULL DEFAULT 0
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS sessions (
  token_hash VARCHAR(64) PRIMARY KEY,
  admin_id BIGINT NOT NULL,
  name VARCHAR(191) NOT NULL DEFAULT '',
  ip VARCHAR(64) NOT NULL DEFAULT '',
  user_agent VARCHAR(500) NOT NULL DEFAULT '',
  created_at BIGINT NOT NULL DEFAULT 0,
  last_seen_at BIGINT NOT NULL DEFAULT 0,
  expires_at BIGINT NOT NULL DEFAULT 0
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS api_keys (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  name VARCHAR(191) NOT NULL DEFAULT '',
  prefix VARCHAR(32) NOT NULL DEFAULT '',
  key_hash VARCHAR(64) NOT NULL UNIQUE,
  scope VARCHAR(16) NOT NULL DEFAULT 'read',
  kind VARCHAR(16) NOT NULL DEFAULT 'api',
  created_at BIGINT NOT NULL DEFAULT 0,
  last_used_at BIGINT NOT NULL DEFAULT 0,
  last_used_ip VARCHAR(64) NOT NULL DEFAULT '',
  last_used_device VARCHAR(191) NOT NULL DEFAULT ''
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS settings (
  k VARCHAR(191) PRIMARY KEY,
  v LONGTEXT NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS categories (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  name VARCHAR(191) NOT NULL,
  slug VARCHAR(191) NOT NULL UNIQUE,
  description TEXT NOT NULL,
  sort INT NOT NULL DEFAULT 0,
  created_at BIGINT NOT NULL DEFAULT 0,
  updated_at BIGINT NOT NULL DEFAULT 0
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS tags (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  name VARCHAR(191) NOT NULL,
  slug VARCHAR(191) NOT NULL UNIQUE,
  created_at BIGINT NOT NULL DEFAULT 0
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS posts (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  slug VARCHAR(191) NOT NULL UNIQUE,
  title VARCHAR(255) NOT NULL DEFAULT '',
  excerpt TEXT NOT NULL,
  content LONGTEXT NOT NULL,
  content_html LONGTEXT NOT NULL,
  cover VARCHAR(500) NOT NULL DEFAULT '',
  category_id BIGINT NULL,
  status VARCHAR(16) NOT NULL DEFAULT 'draft',
  pinned TINYINT NOT NULL DEFAULT 0,
  allow_comments TINYINT NOT NULL DEFAULT 1,
  views BIGINT NOT NULL DEFAULT 0,
  published_at BIGINT NOT NULL DEFAULT 0,
  created_at BIGINT NOT NULL DEFAULT 0,
  updated_at BIGINT NOT NULL DEFAULT 0,
  KEY idx_posts_status (status, published_at),
  KEY idx_posts_category (category_id),
  CONSTRAINT fk_posts_category FOREIGN KEY (category_id) REFERENCES categories(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS post_tags (
  post_id BIGINT NOT NULL,
  tag_id BIGINT NOT NULL,
  PRIMARY KEY (post_id, tag_id),
  KEY idx_post_tags_tag (tag_id),
  CONSTRAINT fk_pt_post FOREIGN KEY (post_id) REFERENCES posts(id) ON DELETE CASCADE,
  CONSTRAINT fk_pt_tag FOREIGN KEY (tag_id) REFERENCES tags(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS moments (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  content LONGTEXT NOT NULL,
  content_html LONGTEXT NOT NULL,
  images TEXT NOT NULL,
  status VARCHAR(16) NOT NULL DEFAULT 'published',
  created_at BIGINT NOT NULL DEFAULT 0,
  updated_at BIGINT NOT NULL DEFAULT 0,
  KEY idx_moments_status (status, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS pages (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  slug VARCHAR(191) NOT NULL UNIQUE,
  title VARCHAR(255) NOT NULL DEFAULT '',
  content LONGTEXT NOT NULL,
  content_html LONGTEXT NOT NULL,
  status VARCHAR(16) NOT NULL DEFAULT 'published',
  created_at BIGINT NOT NULL DEFAULT 0,
  updated_at BIGINT NOT NULL DEFAULT 0
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS nav_groups (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  name VARCHAR(191) NOT NULL,
  slug VARCHAR(191) NOT NULL UNIQUE,
  description TEXT NOT NULL,
  sort INT NOT NULL DEFAULT 0,
  collapsed TINYINT NOT NULL DEFAULT 0,
  created_at BIGINT NOT NULL DEFAULT 0,
  updated_at BIGINT NOT NULL DEFAULT 0
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS nav_items (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  group_id BIGINT NOT NULL,
  name VARCHAR(191) NOT NULL,
  url VARCHAR(500) NOT NULL,
  icon VARCHAR(500) NOT NULL DEFAULT '',
  description TEXT NOT NULL,
  sort INT NOT NULL DEFAULT 0,
  created_at BIGINT NOT NULL DEFAULT 0,
  updated_at BIGINT NOT NULL DEFAULT 0,
  KEY idx_nav_items_group (group_id, sort),
  CONSTRAINT fk_nav_group FOREIGN KEY (group_id) REFERENCES nav_groups(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS comments (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  post_id BIGINT NOT NULL,
  parent_id BIGINT NULL,
  name VARCHAR(100) NOT NULL,
  email VARCHAR(191) NOT NULL DEFAULT '',
  content TEXT NOT NULL,
  status VARCHAR(16) NOT NULL DEFAULT 'pending',
  ip VARCHAR(64) NOT NULL DEFAULT '',
  user_agent VARCHAR(500) NOT NULL DEFAULT '',
  created_at BIGINT NOT NULL DEFAULT 0,
  KEY idx_comments_post (post_id, status, created_at),
  KEY idx_comments_status (status, created_at),
  CONSTRAINT fk_comments_post FOREIGN KEY (post_id) REFERENCES posts(id) ON DELETE CASCADE,
  CONSTRAINT fk_comments_parent FOREIGN KEY (parent_id) REFERENCES comments(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS media (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  path VARCHAR(255) NOT NULL UNIQUE,
  filename VARCHAR(255) NOT NULL DEFAULT '',
  mime VARCHAR(100) NOT NULL DEFAULT '',
  size BIGINT NOT NULL DEFAULT 0,
  width INT NOT NULL DEFAULT 0,
  height INT NOT NULL DEFAULT 0,
  created_at BIGINT NOT NULL DEFAULT 0
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
`

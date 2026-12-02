package server

import (
	"strings"
	"testing"

	mysqldriver "github.com/go-sql-driver/mysql"
)

func TestSetupDatabaseRequestNormalize(t *testing.T) {
	t.Run("sqlite default", func(t *testing.T) {
		db, err := (setupDatabaseRequest{}).normalize()
		if err != nil {
			t.Fatal(err)
		}
		if db.Driver != "sqlite" || db.DSN != "" {
			t.Fatalf("got %+v", db)
		}
	})

	t.Run("mysql fields", func(t *testing.T) {
		db, err := (setupDatabaseRequest{
			Driver:   "MySQL",
			Host:     "db.internal",
			Port:     3307,
			Database: "mote",
			Username: "mote",
			Password: "p@ss/word",
		}).normalize()
		if err != nil {
			t.Fatal(err)
		}
		if db.Driver != "mysql" {
			t.Fatalf("driver = %q", db.Driver)
		}
		cfg, err := mysqldriver.ParseDSN(db.DSN)
		if err != nil {
			t.Fatalf("parse dsn: %v", err)
		}
		if cfg.Addr != "db.internal:3307" || cfg.DBName != "mote" || cfg.User != "mote" || cfg.Passwd != "p@ss/word" {
			t.Fatalf("parsed = %+v", cfg)
		}
		if !strings.Contains(db.DSN, "charset=utf8mb4") || !strings.Contains(db.DSN, "collation=utf8mb4_unicode_ci") {
			t.Fatalf("dsn = %s", db.DSN)
		}
		if cfg.ParseTime || cfg.Timeout == 0 || cfg.ReadTimeout == 0 || cfg.WriteTimeout == 0 {
			t.Fatalf("timeouts/parse time not configured: %+v", cfg)
		}
	})

	t.Run("mysql requires database", func(t *testing.T) {
		_, err := (setupDatabaseRequest{Driver: "mysql"}).normalize()
		if err == nil || !strings.Contains(err.Error(), "数据库名") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("unsupported driver", func(t *testing.T) {
		if _, err := (setupDatabaseRequest{Driver: "postgres"}).normalize(); err == nil {
			t.Fatal("expected error")
		}
	})
}

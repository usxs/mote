package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/usxs/mote/internal/markdown"
	"github.com/usxs/mote/internal/store"
)

func testEnv(dataDir string) Env {
	return Env{
		DataDir:    dataDir,
		UploadsDir: filepath.Join(dataDir, "uploads"),
		SQLiteFile: filepath.Join(dataDir, "mote.db"),
		Database:   Database{Driver: "sqlite"},
	}
}

func openTestStore(env Env) (*store.Store, error) {
	return store.Open(store.Options{
		Driver:         env.Database.Driver,
		DSN:            env.Database.DSN,
		DataDir:        env.DataDir,
		RenderMarkdown: markdown.Render,
	})
}

func TestSQLiteBackupRestore(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	cfg := testEnv(dataDir)
	st, err := openTestStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := st.CreateAdmin(ctx, "alice", "hash-before")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cfg.UploadsDir, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg.UploadsDir, "hello.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg.UploadsDir, "nested", "image.bin"), []byte{0, 1, 2}, 0o644); err != nil {
		t.Fatal(err)
	}

	var archive bytes.Buffer
	info, err := Create(ctx, cfg, st.DB(), "test-version", &archive)
	if err != nil {
		t.Fatal(err)
	}
	if info.Database != "sqlite" || info.Bytes == 0 {
		t.Fatalf("unexpected backup info: %+v", info)
	}

	// Change the live data after taking the backup.
	if err := st.UpdateAdminPassword(ctx, admin.ID, "hash-after"); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(cfg.UploadsDir); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfg.UploadsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg.UploadsDir, "changed.txt"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	archivePath := filepath.Join(dataDir, "backup.zip")
	if err := os.WriteFile(archivePath, archive.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	state, err := Stage(ctx, cfg, archivePath)
	if err != nil {
		t.Fatal(err)
	}
	if state.Database != "sqlite" || state.AppVersion != "test-version" || state.CreatedAt.IsZero() {
		t.Fatalf("unexpected restore state: %+v", state)
	}
	// A second failed upload must not destroy the pending valid restore.
	if _, err := Stage(ctx, cfg, writeBadZip(t, dataDir)); err == nil {
		t.Fatal("expected invalid archive to be rejected")
	}
	if pending, err := Pending(dataDir); err != nil || pending == nil {
		t.Fatalf("pending restore lost after rejected upload: %v %v", pending, err)
	}
	result, err := ApplyPending(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if result.PreRestoreDir == "" {
		t.Fatal("missing pre-restore directory")
	}
	if _, err := os.Stat(filepath.Join(result.PreRestoreDir, "uploads", "changed.txt")); err != nil {
		t.Fatalf("previous uploads not preserved: %v", err)
	}
	if pending, err := Pending(dataDir); err != nil || pending != nil {
		t.Fatalf("pending marker not cleared: %v %v", pending, err)
	}

	st, err = openTestStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	restored, err := st.AdminByID(ctx, admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	if restored.PasswordHash != "hash-before" {
		t.Fatalf("database was not restored: got %q", restored.PasswordHash)
	}
	if data, err := os.ReadFile(filepath.Join(cfg.UploadsDir, "hello.txt")); err != nil || string(data) != "hello" {
		t.Fatalf("restored upload missing: %q %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(cfg.UploadsDir, "changed.txt")); !os.IsNotExist(err) {
		t.Fatalf("live uploads leaked into restore: %v", err)
	}
}

func writeBadZip(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "bad.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	entry, err := zw.Create("../evil.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte("nope")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestForEachSQLStatementKeepsVersionComments(t *testing.T) {
	input := "CREATE TABLE `t` (\n  `id` int\n) /*!50100 PARTITION BY HASH (`id`) PARTITIONS 4 */;\n-- a comment\nINSERT INTO `t` VALUES (1);\n"
	var statements []string
	err := forEachSQLStatement(strings.NewReader(input), func(stmt string) error {
		statements = append(statements, stmt)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(statements) != 2 {
		t.Fatalf("got %d statements: %q", len(statements), statements)
	}
	if !strings.Contains(statements[0], "/*!50100 PARTITION BY HASH") {
		t.Fatalf("version comment was dropped: %q", statements[0])
	}
	if strings.Contains(statements[1], "a comment") {
		t.Fatalf("ordinary comment leaked into statement: %q", statements[1])
	}
}

func TestForEachSQLStatementCommentBoundaries(t *testing.T) {
	input := "--\nINSERT INTO `t` VALUES (1);\nSELECT 3 -  1;\n/* note */ SELECT 2;"
	var statements []string
	err := forEachSQLStatement(strings.NewReader(input), func(stmt string) error {
		statements = append(statements, stmt)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(statements) != 3 {
		t.Fatalf("got %d statements: %q", len(statements), statements)
	}
	if statements[0] != "INSERT INTO `t` VALUES (1)" {
		t.Fatalf("comment at start swallowed statement: %q", statements[0])
	}
	if statements[1] != "SELECT 3 -  1" {
		t.Fatalf("subtraction was parsed as a comment: %q", statements[1])
	}
	if statements[2] != "SELECT 2" {
		t.Fatalf("block comment handling changed the statement: %q", statements[2])
	}
}

func TestStageReplacesPendingRestore(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	cfg := testEnv(dataDir)
	st, err := openTestStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateAdmin(ctx, "alice", "hash"); err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	if _, err := Create(ctx, cfg, st.DB(), "test-version", &archive); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(dataDir, "backup.zip")
	if err := os.WriteFile(archivePath, archive.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	first, err := Stage(ctx, cfg, archivePath)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Stage(ctx, cfg, archivePath)
	if err != nil {
		t.Fatal(err)
	}
	if first.Stage == second.Stage {
		t.Fatalf("stage directory was reused: %q", first.Stage)
	}
	pending, err := Pending(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if pending == nil || pending.Stage != second.Stage {
		t.Fatalf("marker does not point at the new stage: %+v", pending)
	}
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	stages := 0
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), stageName+"-") {
			stages++
		}
	}
	if stages != 1 {
		t.Fatalf("stale stage directories were not cleaned up: %d", stages)
	}
}

func TestStageRejectsCorruptSQLite(t *testing.T) {
	cfg := testEnv(t.TempDir())
	manifest, err := json.Marshal(Manifest{
		Format:    Format,
		Version:   Version,
		Database:  "sqlite",
		CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	zw := zip.NewWriter(&archive)
	mw, err := zw.Create("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mw.Write(manifest); err != nil {
		t.Fatal(err)
	}
	dbw, err := zw.Create("db/mote.db")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dbw.Write([]byte("SQLite format 3\x00")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(cfg.DataDir, "corrupt.zip")
	if err := os.WriteFile(archivePath, archive.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Stage(context.Background(), cfg, archivePath); err == nil || !strings.Contains(err.Error(), "SQLite") {
		t.Fatalf("corrupt SQLite backup was not rejected: %v", err)
	}
	if pending, err := Pending(cfg.DataDir); err != nil || pending != nil {
		t.Fatalf("corrupt upload left a pending restore: %+v %v", pending, err)
	}
}

func TestStageRejectsPathTraversal(t *testing.T) {
	cfg := testEnv(t.TempDir())
	if _, err := Stage(context.Background(), cfg, writeBadZip(t, cfg.DataDir)); err == nil {
		t.Fatal("expected path traversal to be rejected")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(cfg.DataDir), "evil.txt")); !os.IsNotExist(err) {
		t.Fatalf("path traversal wrote outside data dir: %v", err)
	}
}

func TestValidateMySQLDumpRequiresCompletionAndCoreTables(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	valid := "-- Mote MySQL backup\nCREATE TABLE `admins` (id int);\nCREATE TABLE `settings` (k varchar(10));\n-- Mote MySQL backup complete\n"
	if err := validateMySQLDump(write("valid.sql", valid)); err != nil {
		t.Fatalf("valid dump rejected: %v", err)
	}
	cases := map[string]string{
		"header-only.sql":  "-- Mote MySQL backup\n",
		"truncated.sql":    "-- Mote MySQL backup\nCREATE TABLE `admins` (id int);\n",
		"missing-core.sql": "-- Mote MySQL backup\nCREATE TABLE `admins` (id int);\n-- Mote MySQL backup complete\n",
		"fake.sql":         "CREATE TABLE `admins` (id int);\nCREATE TABLE `settings` (k varchar(10));\n",
	}
	for name, content := range cases {
		if err := validateMySQLDump(write(name, content)); err == nil {
			t.Fatalf("invalid dump %s was accepted", name)
		}
	}
}

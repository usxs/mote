package store_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/usxs/mote/internal/markdown"
	"github.com/usxs/mote/internal/store"
)

func TestMediaGroupMigrationFromPreV10Database(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.Open(store.Options{Driver: "sqlite", DataDir: dir, RenderMarkdown: markdown.Render})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	media := &store.Media{Path: "/media/old.webp", Filename: "old.png", MIME: "image/webp", Size: 3}
	if err := st.CreateMedia(ctx, media); err != nil {
		t.Fatalf("create media: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	// Simulate a pre-v10 database: grouped tables absent, media has no
	// group_id column, and migration 10 is not recorded.
	raw, err := sql.Open("sqlite", "file:"+filepath.Join(dir, "mote.db"))
	if err != nil {
		t.Fatalf("open raw sqlite: %v", err)
	}
	for _, stmt := range []string{
		`DROP INDEX IF EXISTS idx_media_group`,
		`ALTER TABLE media DROP COLUMN group_id`,
		`DROP TABLE IF EXISTS media_groups`,
		`DELETE FROM schema_migrations WHERE version >= 10`,
	} {
		if _, err := raw.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("downgrade schema (%s): %v", stmt, err)
		}
	}
	if err := raw.Close(); err != nil {
		t.Fatalf("close raw sqlite: %v", err)
	}

	st, err = store.Open(store.Options{Driver: "sqlite", DataDir: dir, RenderMarkdown: markdown.Render})
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer st.Close()

	groups, err := st.ListMediaGroups(ctx)
	if err != nil || len(groups) != 1 || !groups[0].IsDefault || groups[0].UUID != "default" || groups[0].Count != 1 {
		t.Fatalf("migrated groups = %+v, %v", groups, err)
	}
	got, err := st.GetMedia(ctx, media.ID)
	if err != nil {
		t.Fatalf("get migrated media: %v", err)
	}
	if got.GroupID != groups[0].ID || got.GroupUUID != "default" || got.Path != "/media/old.webp" {
		t.Fatalf("migrated media = %+v", got)
	}
	if _, err := st.CreateMediaGroup(ctx, "新分组", "123e4567-e89b-42d3-a456-426614174002"); err != nil {
		t.Fatalf("create group after migration: %v", err)
	}
}

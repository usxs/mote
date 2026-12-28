package store

import (
	"context"
	"strings"
	"testing"

	"github.com/usxs/mote/internal/markdown"
)

func TestMigrateV17PostListIndexesAndPlans(t *testing.T) {
	ctx := context.Background()
	st, err := Open(Options{Driver: "sqlite", DataDir: t.TempDir(), RenderMarkdown: markdown.Render})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	// Re-running must be safe (IF NOT EXISTS + duplicate key handling).
	for i := 0; i < 2; i++ {
		if err := st.migrateV17(ctx); err != nil {
			t.Fatalf("migrateV17 run %d: %v", i+1, err)
		}
	}

	checkPlan := func(name, query string, args ...any) {
		t.Helper()
		rows, err := st.db.QueryContext(ctx, "EXPLAIN QUERY PLAN "+query, args...)
		if err != nil {
			t.Fatalf("%s plan: %v", name, err)
		}
		defer rows.Close()
		var parts []string
		for rows.Next() {
			var id, parent, notused int
			var detail string
			if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
				t.Fatalf("%s plan scan: %v", name, err)
			}
			parts = append(parts, detail)
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("%s plan rows: %v", name, err)
		}
		plan := strings.Join(parts, " | ")
		if !strings.Contains(plan, name) {
			t.Fatalf("%s not used in plan: %s", name, plan)
		}
		if strings.Contains(plan, "TEMP B-TREE") {
			t.Fatalf("%s still requires TEMP B-TREE: %s", name, plan)
		}
	}

	checkPlan("idx_posts_public_list",
		`SELECT p.id FROM posts p
		 WHERE p.deleted_at = 0 AND p.status = 'published' AND p.published_at <= ? AND p.hidden = 0
		 ORDER BY p.pinned DESC, p.published_at DESC, p.id DESC LIMIT 10`, 9999999999)
	checkPlan("idx_posts_admin_list",
		`SELECT p.id FROM posts p
		 WHERE p.deleted_at = 0
		 ORDER BY p.pinned DESC, p.updated_at DESC, p.id DESC LIMIT 20`)
}

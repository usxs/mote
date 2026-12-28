package store_test

import (
	"context"
	"testing"

	"github.com/usxs/mote/internal/markdown"
	"github.com/usxs/mote/internal/store"
)

func TestWebhookJobsLeaseRetryAndCleanup(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(store.Options{Driver: "sqlite", DataDir: t.TempDir(), RenderMarkdown: markdown.Render})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	sub, err := st.CreateWebhook(ctx, store.WebhookInput{Name: "jobs", Platform: "generic", URL: "https://example.com/hook", Events: []string{"post.published"}, Enabled: true})
	if err != nil {
		t.Fatalf("create webhook: %v", err)
	}
	id, err := st.EnqueueWebhookJob(ctx, sub.ID, "post.published", `{"id":1}`, 100)
	if err != nil || id == 0 {
		t.Fatalf("enqueue job = %d, %v", id, err)
	}
	// Future job is not due yet.
	if job, err := st.ClaimDueWebhookJob(ctx, 50, 30); err != nil || job != nil {
		t.Fatalf("claim future job = %+v, %v", job, err)
	}
	job, err := st.ClaimDueWebhookJob(ctx, 100, 30)
	if err != nil || job == nil || job.ID != id || job.Attempts != 0 || job.LockedUntil != 130 {
		t.Fatalf("claim due job = %+v, %v", job, err)
	}
	// Leased job cannot be claimed concurrently before the lease expires.
	if second, err := st.ClaimDueWebhookJob(ctx, 110, 30); err != nil || second != nil {
		t.Fatalf("claim leased job = %+v, %v", second, err)
	}
	// Releasing clears the lease immediately.
	if err := st.ReleaseWebhookJob(ctx, id); err != nil {
		t.Fatalf("release: %v", err)
	}
	job, err = st.ClaimDueWebhookJob(ctx, 110, 30)
	if err != nil || job == nil || job.ID != id {
		t.Fatalf("reclaim released job = %+v, %v", job, err)
	}
	// Retry schedules the next attempt and stores the attempt count.
	if err := st.RetryWebhookJob(ctx, id, 1, 500, "temporary failure"); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if job, err := st.ClaimDueWebhookJob(ctx, 499, 30); err != nil || job != nil {
		t.Fatalf("claim before retry due = %+v, %v", job, err)
	}
	job, err = st.ClaimDueWebhookJob(ctx, 500, 30)
	if err != nil || job == nil || job.Attempts != 1 || job.LastError != "temporary failure" {
		t.Fatalf("claim retried job = %+v, %v", job, err)
	}
	// Simulate a crashed process holding a lease; startup reset releases it.
	if err := st.ResetWebhookJobLocks(ctx); err != nil {
		t.Fatalf("reset locks: %v", err)
	}
	job, err = st.ClaimDueWebhookJob(ctx, 500, 30)
	if err != nil || job == nil || job.ID != id {
		t.Fatalf("claim after reset = %+v, %v", job, err)
	}
	if err := st.CompleteWebhookJob(ctx, id); err != nil {
		t.Fatalf("complete: %v", err)
	}
	if job, err := st.ClaimDueWebhookJob(ctx, 1000, 30); err != nil || job != nil {
		t.Fatalf("claim completed job = %+v, %v", job, err)
	}

	// Deleting a subscription removes pending jobs for it.
	if _, err := st.EnqueueWebhookJob(ctx, sub.ID, "post.published", `{"id":2}`, 1000); err != nil {
		t.Fatalf("enqueue second: %v", err)
	}
	if err := st.DeleteWebhook(ctx, sub.ID); err != nil {
		t.Fatalf("delete webhook: %v", err)
	}
	if job, err := st.ClaimDueWebhookJob(ctx, 1000, 30); err != nil || job != nil {
		t.Fatalf("claim after delete webhook = %+v, %v", job, err)
	}
}

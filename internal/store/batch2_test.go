package store_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	_ "modernc.org/sqlite"

	"github.com/usxs/mote/internal/markdown"
	"github.com/usxs/mote/internal/store"
)

func TestMigrationV13CreatesTablesAndIsIdempotent(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.Open(store.Options{Driver: "sqlite", DataDir: dir, RenderMarkdown: markdown.Render})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	var version int
	if err := st.DB().QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&version); err != nil || version < 16 {
		t.Fatalf("migration version = %d, err = %v", version, err)
	}
	tables := []string{
		"webhook_subscriptions", "webhook_deliveries", "webhook_jobs",
		"newsletter_subscribers", "newsletter_campaigns", "newsletter_deliveries",
		"indexnow_queue", "indexnow_log",
	}
	for _, table := range tables {
		var count int
		if err := st.DB().QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&count); err != nil || count != 1 {
			t.Fatalf("table %s missing: count=%d err=%v", table, count, err)
		}
	}
	if err := st.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	// Simulate a v12 database by dropping v13 tables and unrecording v13.
	raw, err := sql.Open("sqlite", "file:"+filepath.Join(dir, "mote.db"))
	if err != nil {
		t.Fatalf("open raw sqlite: %v", err)
	}
	for _, table := range tables {
		if _, err := raw.ExecContext(ctx, `DROP TABLE `+table); err != nil {
			t.Fatalf("drop %s: %v", table, err)
		}
	}
	if _, err := raw.ExecContext(ctx, `DELETE FROM schema_migrations WHERE version >= 13`); err != nil {
		t.Fatalf("unrecord v13: %v", err)
	}
	if err := raw.Close(); err != nil {
		t.Fatalf("close raw sqlite: %v", err)
	}

	st, err = store.Open(store.Options{Driver: "sqlite", DataDir: dir, RenderMarkdown: markdown.Render})
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer st.Close()
	if err := st.DB().QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&version); err != nil || version < 16 {
		t.Fatalf("migration version after upgrade = %d, err = %v", version, err)
	}
	for _, table := range tables {
		var count int
		if err := st.DB().QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&count); err != nil || count != 1 {
			t.Fatalf("table %s missing after upgrade: count=%d err=%v", table, count, err)
		}
	}
}

func TestWebhookLifecycle(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)

	sub, err := st.CreateWebhook(ctx, store.WebhookInput{
		Name:     " ops ",
		Platform: "telegram",
		URL:      "",
		Secret:   "secret-1",
		Token:    "token-1",
		ChatID:   " 12345 ",
		Keyword:  " alert ",
		Events:   []string{"post.published", "comment.created"},
		Enabled:  true,
	})
	if err != nil {
		t.Fatalf("create webhook: %v", err)
	}
	if sub.ID == 0 || sub.Name != "ops" || sub.Platform != "telegram" || sub.URL != "" ||
		sub.Secret != "secret-1" || sub.Token != "token-1" || sub.ChatID != "12345" || sub.Keyword != "alert" {
		t.Fatalf("unexpected webhook: %+v", sub)
	}
	if len(sub.Events) != 2 || sub.Events[0] != "post.published" || sub.Events[1] != "comment.created" {
		t.Fatalf("events = %#v", sub.Events)
	}
	if !sub.Enabled || sub.CreatedAt <= 0 || sub.UpdatedAt <= 0 {
		t.Fatalf("enabled/timestamps = %+v", sub)
	}

	empty, err := st.CreateWebhook(ctx, store.WebhookInput{Name: "empty", Platform: "webhook", URL: "https://example.com/hook"})
	if err != nil {
		t.Fatalf("create empty events webhook: %v", err)
	}
	if empty.Events == nil || len(empty.Events) != 0 {
		t.Fatalf("nil/empty events not normalized: %#v", empty.Events)
	}
	rawJSON, err := json.Marshal(empty)
	if err != nil {
		t.Fatalf("marshal webhook: %v", err)
	}
	if !strings.Contains(string(rawJSON), `"events":[]`) {
		t.Fatalf("events encoded as %s", rawJSON)
	}

	// Empty secret/token keeps the stored credentials; Telegram URL stays empty.
	updated, err := st.UpdateWebhook(ctx, sub.ID, store.WebhookInput{
		Name:     "ops2",
		Platform: "telegram",
		URL:      "",
		ChatID:   "999",
		Keyword:  "",
		Events:   []string{"post.updated"},
		Enabled:  false,
	})
	if err != nil {
		t.Fatalf("update webhook: %v", err)
	}
	if updated.Secret != "secret-1" || updated.Token != "token-1" {
		t.Fatalf("credentials were not preserved: %+v", updated)
	}
	if updated.Enabled || updated.URL != "" || len(updated.Events) != 1 || updated.Events[0] != "post.updated" {
		t.Fatalf("updated fields wrong: %+v", updated)
	}

	updated, err = st.UpdateWebhook(ctx, sub.ID, store.WebhookInput{
		Name:     "ops3",
		Platform: "webhook",
		URL:      "https://example.com/hook",
		Secret:   "secret-2",
		Token:    "token-2",
		Events:   nil,
		Enabled:  true,
	})
	if err != nil {
		t.Fatalf("update webhook credentials: %v", err)
	}
	if updated.Secret != "secret-2" || updated.Token != "token-2" || updated.URL != "https://example.com/hook" ||
		updated.Events == nil || len(updated.Events) != 0 || !updated.Enabled {
		t.Fatalf("second update wrong: %+v", updated)
	}
	if _, err := st.UpdateWebhook(ctx, 99999, store.WebhookInput{Name: "x"}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("update missing = %v, want ErrNotFound", err)
	}

	hidden, err := json.Marshal(updated)
	if err != nil {
		t.Fatalf("marshal updated: %v", err)
	}
	if strings.Contains(string(hidden), "secret-2") || strings.Contains(string(hidden), "token-2") ||
		strings.Contains(string(hidden), `"secret"`) || strings.Contains(string(hidden), `"token"`) {
		t.Fatalf("credentials leaked into JSON: %s", hidden)
	}

	list, err := st.ListWebhooks(ctx)
	if err != nil || len(list) != 2 || list[0].ID != sub.ID || list[1].ID != empty.ID {
		t.Fatalf("list webhooks = %+v, %v", list, err)
	}
	for _, w := range list {
		if w.Events == nil {
			t.Fatalf("listed webhook has nil events: %+v", w)
		}
	}

	toggled, err := st.SetWebhookEnabled(ctx, sub.ID, false)
	if err != nil || toggled.Enabled {
		t.Fatalf("disable webhook = %+v, %v", toggled, err)
	}
	toggled, err = st.SetWebhookEnabled(ctx, sub.ID, true)
	if err != nil || !toggled.Enabled {
		t.Fatalf("enable webhook = %+v, %v", toggled, err)
	}
	if _, err := st.SetWebhookEnabled(ctx, 99999, true); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("enable missing = %v, want ErrNotFound", err)
	}
	if _, err := st.GetWebhook(ctx, 99999); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("get missing = %v, want ErrNotFound", err)
	}

	if err := st.DeleteWebhook(ctx, sub.ID); err != nil {
		t.Fatalf("delete webhook: %v", err)
	}
	if err := st.DeleteWebhook(ctx, sub.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("delete missing webhook = %v, want ErrNotFound", err)
	}
	if _, err := st.GetWebhook(ctx, sub.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("deleted webhook still present")
	}
}

func TestWebhookDeliveriesPruneAndList(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	sub, err := st.CreateWebhook(ctx, store.WebhookInput{Name: "deliveries", Platform: "webhook", URL: "https://example.com"})
	if err != nil {
		t.Fatalf("create webhook: %v", err)
	}

	for i := 0; i < 1005; i++ {
		errMsg := fmt.Sprintf("attempt-%d", i)
		if err := st.RecordWebhookDelivery(ctx, sub.ID, "post.published", i%2 == 0, 200+i%5, i, 1+i%3, errMsg); err != nil {
			t.Fatalf("record delivery %d: %v", i, err)
		}
	}
	var count int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM webhook_deliveries`).Scan(&count); err != nil || count != 1000 {
		t.Fatalf("delivery count = %d, err = %v, want 1000", count, err)
	}

	latest, err := st.ListWebhookDeliveries(ctx, sub.ID, 0)
	if err != nil || len(latest) != 50 {
		t.Fatalf("default list len = %d, err = %v, want 50", len(latest), err)
	}
	if latest[0].Error != "attempt-1004" || latest[49].Error != "attempt-955" {
		t.Fatalf("newest-first order wrong: first=%q last=%q", latest[0].Error, latest[49].Error)
	}
	if !latest[0].OK || latest[0].SubscriptionID != sub.ID || latest[0].Attempts != 3 || latest[0].StatusCode != 204 || latest[0].DurationMS != 1004 {
		t.Fatalf("delivery fields wrong: %+v", latest[0])
	}
	if latest[1].OK {
		t.Fatalf("odd delivery should have ok=false: %+v", latest[1])
	}

	clamped, err := st.ListWebhookDeliveries(ctx, 0, 9999)
	if err != nil || len(clamped) != 200 {
		t.Fatalf("max limit list len = %d, err = %v, want 200", len(clamped), err)
	}
	other, err := st.ListWebhookDeliveries(ctx, 99999, 10)
	if err != nil || other == nil || len(other) != 0 {
		t.Fatalf("missing subscription deliveries = %#v, %v", other, err)
	}

	// Errors are truncated to 500 characters (runes) without splitting UTF-8.
	if err := st.RecordWebhookDelivery(ctx, sub.ID, "post.published", true, 204, 7, 2, strings.Repeat("错", 510)); err != nil {
		t.Fatalf("record long error: %v", err)
	}
	last, err := st.ListWebhookDeliveries(ctx, sub.ID, 1)
	if err != nil || len(last) != 1 {
		t.Fatalf("latest delivery = %+v, %v", last, err)
	}
	if utf8.RuneCountInString(last[0].Error) != 500 || !utf8.ValidString(last[0].Error) {
		t.Fatalf("error rune count = %d valid=%v", utf8.RuneCountInString(last[0].Error), utf8.ValidString(last[0].Error))
	}
	if last[0].StatusCode != 204 || last[0].DurationMS != 7 || last[0].Attempts != 2 || !last[0].OK {
		t.Fatalf("latest delivery fields = %+v", last[0])
	}
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM webhook_deliveries`).Scan(&count); err != nil || count != 1000 {
		t.Fatalf("delivery count after prune = %d, err = %v", count, err)
	}
}

func TestIndexNowQueueAndLog(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	now := int64(1000)

	n, err := st.EnqueueIndexNow(ctx, []string{"https://a.test/1", "https://a.test/1", "https://b.test/2", "", "  "}, now)
	if err != nil || n != 2 {
		t.Fatalf("enqueue = %d, %v, want 2", n, err)
	}
	n, err = st.EnqueueIndexNow(ctx, []string{"https://a.test/1"}, now)
	if err != nil || n != 0 {
		t.Fatalf("duplicate enqueue = %d, %v, want 0", n, err)
	}

	due, err := st.DueIndexNow(ctx, now, 0)
	if err != nil || len(due) != 2 || due[0].URL != "https://a.test/1" || due[1].URL != "https://b.test/2" {
		t.Fatalf("due at now = %+v, %v", due, err)
	}
	if due[0].Attempts != 0 || due[0].NextAttemptAt != now || due[0].CreatedAt != now || due[0].UpdatedAt != now {
		t.Fatalf("due item fields = %+v", due[0])
	}
	if early, err := st.DueIndexNow(ctx, now-1, 100); err != nil || len(early) != 0 {
		t.Fatalf("due early = %+v, %v", early, err)
	}

	if err := st.MarkIndexNowFailure(ctx, "https://a.test/1", 1, now+60, now+1, strings.Repeat("错", 600)); err != nil {
		t.Fatalf("mark failure: %v", err)
	}
	due, err = st.DueIndexNow(ctx, now+1, 0)
	if err != nil || len(due) != 1 || due[0].URL != "https://b.test/2" {
		t.Fatalf("due after failure = %+v, %v", due, err)
	}
	due, err = st.DueIndexNow(ctx, now+60, 0)
	if err != nil || len(due) != 2 || due[0].URL != "https://a.test/1" || due[0].Attempts != 1 ||
		due[0].NextAttemptAt != now+60 || due[0].UpdatedAt != now+1 ||
		utf8.RuneCountInString(due[0].LastError) != 500 || due[1].URL != "https://b.test/2" {
		t.Fatalf("due retry = %+v, %v", due, err)
	}

	// A queued item is left untouched by another enqueue.
	n, err = st.EnqueueIndexNow(ctx, []string{"https://a.test/1"}, now+60)
	if err != nil || n != 0 {
		t.Fatalf("enqueue queued = %d, %v", n, err)
	}
	due, err = st.DueIndexNow(ctx, now+60, 0)
	if err != nil || len(due) != 2 || due[0].Attempts != 1 || due[0].NextAttemptAt != now+60 || due[0].UpdatedAt != now+1 {
		t.Fatalf("queued item was modified: %+v, %v", due, err)
	}

	if err := st.MarkIndexNowSuccess(ctx, []string{"https://b.test/2"}, now+5); err != nil {
		t.Fatalf("mark success: %v", err)
	}
	logs, err := st.ListIndexNowLog(ctx, 0)
	if err != nil || len(logs) != 2 {
		t.Fatalf("logs = %+v, %v", logs, err)
	}
	if logs[0].URL != "https://b.test/2" || !logs[0].OK || logs[0].SubmittedAt != now+5 || logs[0].Error != "" {
		t.Fatalf("newest log = %+v", logs[0])
	}
	if logs[1].URL != "https://a.test/1" || logs[1].OK || utf8.RuneCountInString(logs[1].Error) != 500 {
		t.Fatalf("failure log = %+v", logs[1])
	}

	// Recent success (within 300s) suppresses re-enqueue; after 300s it allows it.
	if n, err := st.EnqueueIndexNow(ctx, []string{"https://b.test/2"}, now+305); err != nil || n != 0 {
		t.Fatalf("recent success enqueue = %d, %v, want 0", n, err)
	}
	if n, err := st.EnqueueIndexNow(ctx, []string{"https://b.test/2"}, now+306); err != nil || n != 1 {
		t.Fatalf("stale success enqueue = %d, %v, want 1", n, err)
	}

	// A failed log without a queue row can be re-enqueued once.
	if err := st.MarkIndexNowFailure(ctx, "https://c.test/3", 1, now+2, now+2, "nope"); err != nil {
		t.Fatalf("mark c failure: %v", err)
	}
	if n, err := st.RetryIndexNowFailed(ctx, now+500); err != nil || n != 1 {
		t.Fatalf("retry failed = %d, %v, want 1", n, err)
	}
	if n, err := st.RetryIndexNowFailed(ctx, now+500); err != nil || n != 0 {
		t.Fatalf("second retry failed = %d, %v, want 0", n, err)
	}
	due, err = st.DueIndexNow(ctx, now+500, 999)
	if err != nil || len(due) != 3 {
		t.Fatalf("due after retry = %+v, %v", due, err)
	}
	limited, err := st.DueIndexNow(ctx, now+500, 2)
	if err != nil || len(limited) != 2 || limited[0].URL != "https://a.test/1" || limited[1].URL != "https://b.test/2" {
		t.Fatalf("limited due = %+v, %v", limited, err)
	}
	// Failures do not require an existing queue row and update it when present.
	if err := st.MarkIndexNowFailure(ctx, "https://a.test/1", 2, now+700, now+600, "later"); err != nil {
		t.Fatalf("mark a second failure: %v", err)
	}
	due, err = st.DueIndexNow(ctx, now+500, 100)
	if err != nil || len(due) != 2 || due[0].URL != "https://b.test/2" || due[1].URL != "https://c.test/3" {
		t.Fatalf("due after a backoff = %+v, %v", due, err)
	}

	if err := st.MarkIndexNowSuccess(ctx, []string{"https://a.test/1", "https://b.test/2", "https://c.test/3"}, now+800); err != nil {
		t.Fatalf("mark all success: %v", err)
	}
	if due, err := st.DueIndexNow(ctx, now+1000, 100); err != nil || len(due) != 0 {
		t.Fatalf("queue after success = %+v, %v", due, err)
	}
	newest, err := st.ListIndexNowLog(ctx, 1)
	if err != nil || len(newest) != 1 || newest[0].URL != "https://c.test/3" || !newest[0].OK {
		t.Fatalf("newest log limit = %+v, %v", newest, err)
	}
	if many, err := st.ListIndexNowLog(ctx, 999); err != nil || len(many) != 3 {
		t.Fatalf("log limit clamp = %d, %v, want 3", len(many), err)
	}
}

func TestNewsletterSubscribers(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	t0 := int64(10000)

	ok, err := st.UpsertPendingSubscriber(ctx, "Alice@Example.com", "ch1", "uh1", t0+3600, t0, "footer", "ip1")
	if err != nil || !ok {
		t.Fatalf("upsert new = %v, %v", ok, err)
	}
	alice, err := st.FindSubscriberByEmail(ctx, "alice@example.com")
	if err != nil {
		t.Fatalf("find alice: %v", err)
	}
	if alice.Email != "alice@example.com" || alice.Status != "pending" || alice.ConfirmTokenHash != "ch1" ||
		alice.UnsubscribeTokenHash != "uh1" || alice.ConfirmExpiresAt != t0+3600 ||
		alice.Source != "footer" || alice.CreatedAt != t0 || alice.UpdatedAt != t0 ||
		alice.ConfirmedAt != 0 || alice.UnsubscribedAt != 0 {
		t.Fatalf("alice = %+v", alice)
	}
	if _, err := st.FindSubscriberByConfirmHash(ctx, "ch1"); err != nil {
		t.Fatalf("find by confirm hash: %v", err)
	}
	if _, err := st.FindSubscriberByUnsubHash(ctx, "uh1"); err != nil {
		t.Fatalf("find by unsub hash: %v", err)
	}
	for _, call := range []func() error{
		func() error { _, err := st.FindSubscriberByEmail(ctx, "missing@example.com"); return err },
		func() error { _, err := st.FindSubscriberByConfirmHash(ctx, "missing"); return err },
		func() error { _, err := st.FindSubscriberByConfirmHash(ctx, " "); return err },
		func() error { _, err := st.FindSubscriberByUnsubHash(ctx, "missing"); return err },
		func() error { _, err := st.FindSubscriberByUnsubHash(ctx, ""); return err },
	} {
		if err := call(); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("missing lookup = %v, want ErrNotFound", err)
		}
	}

	// Throttle pending refresh for 60 seconds.
	ok, err = st.UpsertPendingSubscriber(ctx, "alice@example.com", "ch2", "uh2", t0+7200, t0+30, "popup", "ip2")
	if err != nil || ok {
		t.Fatalf("throttled upsert = %v, %v, want false, nil", ok, err)
	}
	alice, _ = st.FindSubscriberByEmail(ctx, "alice@example.com")
	if alice.ConfirmTokenHash != "ch1" || alice.UpdatedAt != t0 {
		t.Fatalf("throttled upsert changed subscriber: %+v", alice)
	}
	ok, err = st.UpsertPendingSubscriber(ctx, "alice@example.com", "ch2", "uh2", t0+7200, t0+60, "popup", "ip2")
	if err != nil || !ok {
		t.Fatalf("refresh pending = %v, %v, want true, nil", ok, err)
	}
	alice, _ = st.FindSubscriberByEmail(ctx, "alice@example.com")
	if alice.ConfirmTokenHash != "ch2" || alice.UnsubscribeTokenHash != "uh2" || alice.ConfirmExpiresAt != t0+7200 ||
		alice.Source != "popup" || alice.UpdatedAt != t0+60 || alice.Status != "pending" || alice.UnsubscribedAt != 0 {
		t.Fatalf("refreshed alice = %+v", alice)
	}

	// Empty token and expiry handling.
	if _, err := st.ConfirmSubscriber(ctx, "", t0+70); !errors.Is(err, store.ErrInvalidState) {
		t.Fatalf("confirm empty hash = %v, want ErrInvalidState", err)
	}
	if _, err := st.ConfirmSubscriber(ctx, "missing", t0+70); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("confirm missing hash = %v, want ErrNotFound", err)
	}
	if ok, err := st.UpsertPendingSubscriber(ctx, "bob@example.com", "chb", "uhb", t0+100, t0, "form", "ipb"); err != nil || !ok {
		t.Fatalf("upsert bob = %v, %v", ok, err)
	}
	if _, err := st.ConfirmSubscriber(ctx, "chb", t0+101); !errors.Is(err, store.ErrTokenExpired) {
		t.Fatalf("confirm expired = %v, want ErrTokenExpired", err)
	}
	bob, err := st.ConfirmSubscriber(ctx, "chb", t0+100)
	if err != nil || bob.Status != "active" || bob.ConfirmedAt != t0+100 || bob.ConfirmTokenHash != "" ||
		bob.ConfirmExpiresAt != 0 || bob.UpdatedAt != t0+100 || bob.UnsubscribedAt != 0 {
		t.Fatalf("confirm bob boundary = %+v, %v", bob, err)
	}

	confirmed, err := st.ConfirmSubscriber(ctx, "ch2", t0+70)
	if err != nil || confirmed.Status != "active" || confirmed.ConfirmedAt != t0+70 ||
		confirmed.ConfirmTokenHash != "" || confirmed.ConfirmExpiresAt != 0 || confirmed.UpdatedAt != t0+70 {
		t.Fatalf("confirm alice = %+v, %v", confirmed, err)
	}
	if _, err := st.ConfirmSubscriber(ctx, "ch2", t0+71); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("confirm reused token = %v, want ErrNotFound", err)
	}
	if ok, err := st.UpsertPendingSubscriber(ctx, "alice@example.com", "ch3", "uh3", t0+9000, t0+200, "form", "ip3"); err != nil || ok {
		t.Fatalf("upsert active = %v, %v, want false, nil", ok, err)
	}
	alice, _ = st.FindSubscriberByEmail(ctx, "alice@example.com")
	if alice.Status != "active" || alice.ConfirmTokenHash != "" || alice.UnsubscribeTokenHash != "uh2" {
		t.Fatalf("active upsert changed subscriber: %+v", alice)
	}

	if _, err := st.UnsubscribeSubscriberByHash(ctx, "", t0+300); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unsubscribe empty token = %v, want ErrNotFound", err)
	}
	if _, err := st.UnsubscribeSubscriberByHash(ctx, "missing", t0+300); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unsubscribe missing = %v, want ErrNotFound", err)
	}
	unsub, err := st.UnsubscribeSubscriberByHash(ctx, "uh2", t0+300)
	if err != nil || unsub.Status != "unsubscribed" || unsub.UnsubscribedAt != t0+300 || unsub.UpdatedAt != t0+300 ||
		unsub.UnsubscribeTokenHash != "uh2" {
		t.Fatalf("unsubscribe alice = %+v, %v", unsub, err)
	}
	again, err := st.UnsubscribeSubscriberByHash(ctx, "uh2", t0+400)
	if err != nil || again.Status != "unsubscribed" || again.UnsubscribedAt != t0+300 || again.UpdatedAt != t0+300 {
		t.Fatalf("idempotent unsubscribe = %+v, %v", again, err)
	}

	// Pending subscriber unsubscribed directly cannot later confirm.
	if ok, err := st.UpsertPendingSubscriber(ctx, "frank@example.com", "chf", "uhf", t0+9000, t0, "form", ""); err != nil || !ok {
		t.Fatalf("upsert frank = %v, %v", ok, err)
	}
	if _, err := st.UnsubscribeSubscriberByHash(ctx, "uhf", t0+310); err != nil {
		t.Fatalf("unsubscribe pending frank: %v", err)
	}
	if _, err := st.ConfirmSubscriber(ctx, "chf", t0+311); !errors.Is(err, store.ErrInvalidState) {
		t.Fatalf("confirm unsubscribed = %v, want ErrInvalidState", err)
	}
	frank, err := st.FindSubscriberByEmail(ctx, "frank@example.com")
	if err != nil {
		t.Fatalf("find frank: %v", err)
	}
	if err := st.DeleteSubscriber(ctx, frank.ID); err != nil {
		t.Fatalf("delete frank: %v", err)
	}
	if err := st.DeleteSubscriber(ctx, frank.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("delete missing subscriber = %v, want ErrNotFound", err)
	}

	// Refresh an unsubscribed subscriber after throttle window.
	if ok, err := st.UpsertPendingSubscriber(ctx, "alice@example.com", "ch3", "uh3", t0+9000, t0+330, "form", "ip3"); err != nil || ok {
		t.Fatalf("throttled resubscribe = %v, %v, want false, nil", ok, err)
	}
	if ok, err := st.UpsertPendingSubscriber(ctx, "alice@example.com", "ch3", "uh3", t0+9000, t0+360, "form", "ip3"); err != nil || !ok {
		t.Fatalf("resubscribe = %v, %v, want true, nil", ok, err)
	}
	alice, _ = st.FindSubscriberByEmail(ctx, "alice@example.com")
	if alice.Status != "pending" || alice.UnsubscribeTokenHash != "uh3" || alice.UnsubscribedAt != 0 ||
		alice.UpdatedAt != t0+360 || alice.ConfirmTokenHash != "ch3" || alice.ConfirmExpiresAt != t0+9000 ||
		alice.Source != "form" {
		t.Fatalf("resubscribed alice = %+v", alice)
	}

	if err := st.SetSubscriberUnsubscribeHash(ctx, alice.ID, "uh4"); err != nil {
		t.Fatalf("set unsub hash: %v", err)
	}
	if _, err := st.FindSubscriberByUnsubHash(ctx, "uh4"); err != nil {
		t.Fatalf("find by new unsub hash: %v", err)
	}
	if _, err := st.FindSubscriberByUnsubHash(ctx, "uh3"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("old unsub hash still resolves: %v", err)
	}
	if err := st.SetSubscriberUnsubscribeHash(ctx, 99999, "nope"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("set unsub hash missing = %v, want ErrNotFound", err)
	}

	// More subscribers for listing and stats.
	if ok, err := st.UpsertPendingSubscriber(ctx, "carol@other.test", "chc", "uhc", t0+9999, t0+400, "form", ""); err != nil || !ok {
		t.Fatalf("upsert carol = %v, %v", ok, err)
	}
	if _, err := st.ConfirmSubscriber(ctx, "chc", t0+401); err != nil {
		t.Fatalf("confirm carol: %v", err)
	}
	if ok, err := st.UpsertPendingSubscriber(ctx, "dave@example.com", "chd", "uhd", t0+9999, t0+402, "form", ""); err != nil || !ok {
		t.Fatalf("upsert dave = %v, %v", ok, err)
	}
	if ok, err := st.UpsertPendingSubscriber(ctx, "eve@other.test", "che", "uhe", t0+9999, t0+403, "form", ""); err != nil || !ok {
		t.Fatalf("upsert eve = %v, %v", ok, err)
	}
	if _, err := st.ConfirmSubscriber(ctx, "che", t0+404); err != nil {
		t.Fatalf("confirm eve: %v", err)
	}
	if _, err := st.UnsubscribeSubscriberByHash(ctx, "uhe", t0+405); err != nil {
		t.Fatalf("unsubscribe eve: %v", err)
	}

	stats, err := st.SubscriberStats(ctx)
	if err != nil || stats != (store.SubscriberStats{Pending: 2, Active: 2, Unsubscribed: 1, Total: 5}) {
		t.Fatalf("stats = %+v, %v", stats, err)
	}
	active, err := st.ListActiveSubscribers(ctx)
	if err != nil || len(active) != 2 || active[0].Email != "bob@example.com" || active[1].Email != "carol@other.test" {
		t.Fatalf("active subscribers = %+v, %v", active, err)
	}
	if active == nil {
		t.Fatal("active subscribers slice is nil")
	}

	all, total, err := st.ListSubscribers(ctx, store.SubscriberFilter{})
	if err != nil || total != 5 || len(all) != 5 {
		t.Fatalf("list all = len %d total %d err %v", len(all), total, err)
	}
	if all[0].Email != "eve@other.test" || all[4].Email != "alice@example.com" {
		t.Fatalf("list order = %q ... %q", all[0].Email, all[4].Email)
	}
	pending, total, err := st.ListSubscribers(ctx, store.SubscriberFilter{Status: "pending"})
	if err != nil || total != 2 || len(pending) != 2 || pending[0].Email != "dave@example.com" || pending[1].Email != "alice@example.com" {
		t.Fatalf("pending filter = %+v, total %d, %v", pending, total, err)
	}
	other, total, err := st.ListSubscribers(ctx, store.SubscriberFilter{Query: "OTHER"})
	if err != nil || total != 2 || len(other) != 2 || other[0].Email != "eve@other.test" || other[1].Email != "carol@other.test" {
		t.Fatalf("query filter = %+v, total %d, %v", other, total, err)
	}
	combo, total, err := st.ListSubscribers(ctx, store.SubscriberFilter{Status: "pending", Query: "example"})
	if err != nil || total != 2 || len(combo) != 2 || combo[0].Email != "dave@example.com" || combo[1].Email != "alice@example.com" {
		t.Fatalf("combined filter = %+v, total %d, %v", combo, total, err)
	}
	page, total, err := st.ListSubscribers(ctx, store.SubscriberFilter{Limit: 2, Offset: 1})
	if err != nil || total != 5 || len(page) != 2 || page[0].Email != "dave@example.com" || page[1].Email != "carol@other.test" {
		t.Fatalf("paged list = %+v, total %d, %v", page, total, err)
	}
	negative, total, err := st.ListSubscribers(ctx, store.SubscriberFilter{Limit: -5, Offset: -10})
	if err != nil || total != 5 || len(negative) != 5 {
		t.Fatalf("negative paging = len %d total %d err %v", len(negative), total, err)
	}

	dave, err := st.FindSubscriberByEmail(ctx, "dave@example.com")
	if err != nil {
		t.Fatalf("find dave: %v", err)
	}
	if err := st.DeleteSubscriber(ctx, dave.ID); err != nil {
		t.Fatalf("delete dave: %v", err)
	}
	stats, err = st.SubscriberStats(ctx)
	if err != nil || stats != (store.SubscriberStats{Pending: 1, Active: 2, Unsubscribed: 1, Total: 4}) {
		t.Fatalf("stats after delete = %+v, %v", stats, err)
	}
}

func TestNewsletterCampaigns(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	now := int64(20000)

	c, err := st.CreateCampaign(ctx, "Hello", "# Body", now)
	if err != nil {
		t.Fatalf("create campaign: %v", err)
	}
	if c.Status != "draft" || c.Subject != "Hello" || c.ContentMD != "# Body" ||
		c.CreatedAt != now || c.UpdatedAt != now || c.StartedAt != 0 || c.FinishedAt != 0 ||
		c.Total != 0 || c.Pending != 0 || c.Sent != 0 || c.Failed != 0 {
		t.Fatalf("created campaign = %+v", c)
	}
	if _, err := st.StartCampaign(ctx, c.ID, now+1); !errors.Is(err, store.ErrInvalidState) {
		t.Fatalf("start without subscribers = %v, want ErrInvalidState", err)
	}
	got, err := st.GetCampaign(ctx, c.ID)
	if err != nil || got.Status != "draft" || got.StartedAt != 0 {
		t.Fatalf("campaign changed after failed start: %+v, %v", got, err)
	}
	updated, err := st.UpdateCampaign(ctx, c.ID, "Hello 2", "# Body 2", now+2)
	if err != nil || updated.Subject != "Hello 2" || updated.ContentMD != "# Body 2" || updated.UpdatedAt != now+2 {
		t.Fatalf("update campaign = %+v, %v", updated, err)
	}
	if _, err := st.UpdateCampaign(ctx, 99999, "x", "y", now); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("update missing campaign = %v, want ErrNotFound", err)
	}
	if _, err := st.GetCampaign(ctx, 99999); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("get missing campaign = %v, want ErrNotFound", err)
	}
	if err := st.DeleteCampaign(ctx, 99999); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("delete missing campaign = %v, want ErrNotFound", err)
	}
	if _, err := st.StartCampaign(ctx, 99999, now); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("start missing campaign = %v, want ErrNotFound", err)
	}
	if _, err := st.ResetFailedDeliveries(ctx, 99999, now); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("reset missing campaign = %v, want ErrNotFound", err)
	}

	// Create three active subscribers and one pending subscriber.
	for i, email := range []string{"one@example.com", "two@example.com", "three@example.com"} {
		at := now + int64(10+i)
		ch := fmt.Sprintf("confirm-%d", i)
		uh := fmt.Sprintf("unsub-%d", i)
		if ok, err := st.UpsertPendingSubscriber(ctx, email, ch, uh, now+9999, at, "", ""); err != nil || !ok {
			t.Fatalf("upsert %s = %v, %v", email, ok, err)
		}
		if _, err := st.ConfirmSubscriber(ctx, ch, at+1); err != nil {
			t.Fatalf("confirm %s: %v", email, err)
		}
	}
	if ok, err := st.UpsertPendingSubscriber(ctx, "pending@example.com", "confirm-p", "unsub-p", now+9999, now+20, "", ""); err != nil || !ok {
		t.Fatalf("upsert pending = %v, %v", ok, err)
	}

	started, err := st.StartCampaign(ctx, c.ID, now+100)
	if err != nil {
		t.Fatalf("start campaign: %v", err)
	}
	if started.Status != "sending" || started.StartedAt != now+100 || started.FinishedAt != 0 ||
		started.Total != 3 || started.Pending != 3 || started.Sent != 0 || started.Failed != 0 ||
		started.UpdatedAt != now+100 {
		t.Fatalf("started campaign = %+v", started)
	}
	if _, err := st.StartCampaign(ctx, c.ID, now+101); !errors.Is(err, store.ErrInvalidState) {
		t.Fatalf("start already started = %v, want ErrInvalidState", err)
	}
	if _, err := st.UpdateCampaign(ctx, c.ID, "nope", "nope", now+101); !errors.Is(err, store.ErrInvalidState) {
		t.Fatalf("update non-draft = %v, want ErrInvalidState", err)
	}
	if err := st.DeleteCampaign(ctx, c.ID); !errors.Is(err, store.ErrInvalidState) {
		t.Fatalf("delete sending campaign = %v, want ErrInvalidState", err)
	}
	ids, err := st.ResumeSendingCampaigns(ctx)
	if err != nil || len(ids) != 1 || ids[0] != c.ID {
		t.Fatalf("resume sending = %v, %v", ids, err)
	}

	pending, err := st.PendingDeliveries(ctx, c.ID, 0)
	if err != nil || len(pending) != 3 {
		t.Fatalf("pending deliveries = %+v, %v", pending, err)
	}
	for i, d := range pending {
		wantEmail := []string{"one@example.com", "two@example.com", "three@example.com"}[i]
		if d.Email != wantEmail || d.Status != "pending" || d.Attempts != 0 || d.LastError != "" ||
			d.SentAt != 0 || d.CampaignID != c.ID || d.CreatedAt != now+100 || d.UpdatedAt != now+100 || d.SubscriberID == 0 {
			t.Fatalf("pending delivery %d = %+v", i, d)
		}
	}
	limitedPending, err := st.PendingDeliveries(ctx, c.ID, 2)
	if err != nil || len(limitedPending) != 2 || limitedPending[0].ID != pending[0].ID || limitedPending[1].ID != pending[1].ID {
		t.Fatalf("limited pending = %+v, %v", limitedPending, err)
	}

	deliveries, total, err := st.CampaignDeliveries(ctx, c.ID, "", 0, 0)
	if err != nil || total != 3 || len(deliveries) != 3 {
		t.Fatalf("campaign deliveries = %+v, total %d, %v", deliveries, total, err)
	}
	pendingOnly, total, err := st.CampaignDeliveries(ctx, c.ID, "pending", 0, 0)
	if err != nil || total != 3 || len(pendingOnly) != 3 {
		t.Fatalf("campaign pending deliveries = %+v, total %d, %v", pendingOnly, total, err)
	}
	paged, total, err := st.CampaignDeliveries(ctx, c.ID, "", 2, 1)
	if err != nil || total != 3 || len(paged) != 2 || paged[0].ID != pending[1].ID || paged[1].ID != pending[2].ID {
		t.Fatalf("paged campaign deliveries = %+v, total %d, %v", paged, total, err)
	}
	if none, total, err := st.CampaignDeliveries(ctx, 99999, "", 10, 0); err != nil || total != 0 || none == nil || len(none) != 0 {
		t.Fatalf("missing campaign deliveries = %#v, total %d, %v", none, total, err)
	}

	if err := st.MarkDeliverySent(ctx, pending[0].ID, now+200); err != nil {
		t.Fatalf("mark sent: %v", err)
	}
	got, _ = st.GetCampaign(ctx, c.ID)
	if got.Status != "sending" || got.Sent != 1 || got.Pending != 2 || got.Failed != 0 || got.FinishedAt != 0 {
		t.Fatalf("campaign after first sent = %+v", got)
	}
	sentList, total, err := st.CampaignDeliveries(ctx, c.ID, "sent", 0, 0)
	if err != nil || total != 1 || len(sentList) != 1 || sentList[0].ID != pending[0].ID ||
		sentList[0].Status != "sent" || sentList[0].Attempts != 1 || sentList[0].SentAt != now+200 ||
		sentList[0].UpdatedAt != now+200 || sentList[0].LastError != "" {
		t.Fatalf("sent delivery = %+v, total %d, %v", sentList, total, err)
	}

	if err := st.MarkDeliveryFailed(ctx, pending[1].ID, strings.Repeat("错", 600), now+210); err != nil {
		t.Fatalf("mark failed: %v", err)
	}
	got, _ = st.GetCampaign(ctx, c.ID)
	if got.Status != "sending" || got.Sent != 1 || got.Pending != 1 || got.Failed != 1 {
		t.Fatalf("campaign after first failure = %+v", got)
	}
	failedList, total, err := st.CampaignDeliveries(ctx, c.ID, "failed", 0, 0)
	if err != nil || total != 1 || len(failedList) != 1 || failedList[0].Status != "failed" ||
		failedList[0].Attempts != 1 || failedList[0].SentAt != 0 || failedList[0].UpdatedAt != now+210 ||
		utf8.RuneCountInString(failedList[0].LastError) != 500 {
		t.Fatalf("failed delivery = %+v, total %d, %v", failedList, total, err)
	}

	// Finishing the last pending delivery marks the campaign sent even with failures.
	if err := st.MarkDeliveryFailed(ctx, pending[2].ID, "boom", now+220); err != nil {
		t.Fatalf("mark second failed: %v", err)
	}
	got, _ = st.GetCampaign(ctx, c.ID)
	if got.Status != "sent" || got.FinishedAt != now+220 || got.UpdatedAt != now+220 ||
		got.Total != 3 || got.Pending != 0 || got.Sent != 1 || got.Failed != 2 {
		t.Fatalf("campaign after last failure = %+v", got)
	}
	if ids, err := st.ResumeSendingCampaigns(ctx); err != nil || len(ids) != 0 {
		t.Fatalf("resume after finish = %v, %v", ids, err)
	}

	if n, err := st.ResetFailedDeliveries(ctx, c.ID, now+300); err != nil || n != 2 {
		t.Fatalf("reset failed = %d, %v, want 2", n, err)
	}
	got, _ = st.GetCampaign(ctx, c.ID)
	if got.Status != "sending" || got.FinishedAt != 0 || got.UpdatedAt != now+300 ||
		got.Pending != 2 || got.Sent != 1 || got.Failed != 0 {
		t.Fatalf("campaign after reset = %+v", got)
	}
	retried, total, err := st.CampaignDeliveries(ctx, c.ID, "pending", 0, 0)
	if err != nil || total != 2 || len(retried) != 2 {
		t.Fatalf("pending after reset = %+v, total %d, %v", retried, total, err)
	}
	for _, d := range retried {
		if d.Status != "pending" || d.Attempts != 0 || d.LastError != "" || d.UpdatedAt != now+300 || d.SentAt != 0 {
			t.Fatalf("reset delivery = %+v", d)
		}
	}
	if n, err := st.ResetFailedDeliveries(ctx, c.ID, now+301); err != nil || n != 0 {
		t.Fatalf("reset with no failures = %d, %v, want 0", n, err)
	}
	got, _ = st.GetCampaign(ctx, c.ID)
	if got.Status != "sending" || got.Pending != 2 {
		t.Fatalf("campaign changed after no-op reset = %+v", got)
	}

	if err := st.MarkDeliveryFailed(ctx, retried[0].ID, "again", now+310); err != nil {
		t.Fatalf("refail: %v", err)
	}
	if err := st.MarkDeliverySent(ctx, retried[1].ID, now+320); err != nil {
		t.Fatalf("resend remaining: %v", err)
	}
	got, _ = st.GetCampaign(ctx, c.ID)
	if got.Status != "sent" || got.FinishedAt != now+320 || got.Sent != 2 || got.Failed != 1 || got.Pending != 0 {
		t.Fatalf("campaign after retry finish = %+v", got)
	}
	if err := st.MarkDeliverySent(ctx, 99999, now); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("mark missing delivery sent = %v, want ErrNotFound", err)
	}
	if err := st.MarkDeliveryFailed(ctx, 99999, "x", now); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("mark missing delivery failed = %v, want ErrNotFound", err)
	}

	if err := st.DeleteCampaign(ctx, c.ID); !errors.Is(err, store.ErrInvalidState) {
		t.Fatalf("delete sent campaign = %v, want ErrInvalidState", err)
	}
	if _, err := st.GetCampaign(ctx, c.ID); err != nil {
		t.Fatalf("sent campaign should remain: %v", err)
	}
	if leftovers, total, err := st.CampaignDeliveries(ctx, c.ID, "", 10, 0); err != nil || total != 3 || len(leftovers) != 3 {
		t.Fatalf("sent campaign deliveries = %+v, total %d, %v", leftovers, total, err)
	}
	if err := st.DeleteCampaign(ctx, 999999); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("delete missing campaign = %v, want ErrNotFound", err)
	}

	c1, err := st.CreateCampaign(ctx, "One", "one", now+400)
	if err != nil {
		t.Fatalf("create c1: %v", err)
	}
	c2, err := st.CreateCampaign(ctx, "Two", "two", now+401)
	if err != nil {
		t.Fatalf("create c2: %v", err)
	}
	if _, err := st.StartCampaign(ctx, c1.ID, now+410); err != nil {
		t.Fatalf("start c1: %v", err)
	}
	campaigns, total, err := st.ListCampaigns(ctx, 0, 0)
	if err != nil || total != 3 || len(campaigns) != 3 || campaigns[0].ID != c2.ID || campaigns[1].ID != c1.ID {
		t.Fatalf("list campaigns = %+v, total %d, %v", campaigns, total, err)
	}
	if campaigns[0].Total != 0 || campaigns[0].Status != "draft" ||
		campaigns[1].Status != "sending" || campaigns[1].Total != 3 || campaigns[1].Pending != 3 {
		t.Fatalf("campaign list counts = %+v", campaigns)
	}
	secondPage, total, err := st.ListCampaigns(ctx, 1, 1)
	if err != nil || total != 3 || len(secondPage) != 1 || secondPage[0].ID != c1.ID {
		t.Fatalf("paged campaigns = %+v, total %d, %v", secondPage, total, err)
	}
	ids, err = st.ResumeSendingCampaigns(ctx)
	if err != nil || len(ids) != 1 || ids[0] != c1.ID {
		t.Fatalf("resume with c1 = %v, %v", ids, err)
	}
	if err := st.DeleteCampaign(ctx, c2.ID); err != nil {
		t.Fatalf("delete draft campaign: %v", err)
	}
}

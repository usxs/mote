package update

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func newTestChecker(t *testing.T, current string, handler http.HandlerFunc) (*Checker, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	checker := New("usxs/mote", current, "")
	checker.apiBase = srv.URL
	checker.client = srv.Client()
	t.Cleanup(srv.Close)
	return checker, srv
}

func releaseHandler(tag string, status int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/usxs/mote/releases/latest" {
			http.NotFound(w, r)
			return
		}
		if status != http.StatusOK {
			http.Error(w, "error", status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"tag_name":%q,"html_url":"https://github.com/usxs/mote/releases/tag/%s","published_at":"2026-12-01T00:00:00Z","draft":false,"prerelease":false}`, tag, tag)
	}
}

func TestRefreshSameCoreDevelopmentIsNotUpdate(t *testing.T) {
	checker, _ := newTestChecker(t, "0.4.6-29-gf9b962b", releaseHandler("v0.4.6", http.StatusOK))
	state := checker.Refresh(context.Background())
	if state.Error != "" {
		t.Fatalf("unexpected error: %s", state.Error)
	}
	if state.HasUpdate {
		t.Fatal("development build of v0.4.6 must not be reported as outdated")
	}
	if state.Relation != "development" || state.CurrentBase != "0.4.6" || state.Channel != "development" {
		t.Fatalf("unexpected state: %+v", state)
	}
	if state.Latest != "0.4.6" || state.ReleaseURL == "" || state.ReleasedAt == "" {
		t.Fatalf("release metadata missing: %+v", state)
	}
}

func TestRefreshNewerRelease(t *testing.T) {
	checker, _ := newTestChecker(t, "0.4.6", releaseHandler("0.4.7", http.StatusOK))
	state := checker.Refresh(context.Background())
	if !state.HasUpdate || state.Relation != "update_available" {
		t.Fatalf("expected update, got %+v", state)
	}
	if state.Latest != "0.4.7" {
		t.Fatalf("latest = %q", state.Latest)
	}
}

func TestRefreshOlderReleaseIsAhead(t *testing.T) {
	checker, _ := newTestChecker(t, "0.4.9-dev", releaseHandler("v0.4.6", http.StatusOK))
	state := checker.Refresh(context.Background())
	if state.HasUpdate || state.Relation != "ahead" {
		t.Fatalf("expected ahead, got %+v", state)
	}
	if state.Latest != "0.4.6" || state.CurrentBase != "0.4.9" {
		t.Fatalf("unexpected versions: %+v", state)
	}
}

func TestRefreshSameReleaseIsCurrent(t *testing.T) {
	checker, _ := newTestChecker(t, "v0.4.6", releaseHandler("v0.4.6", http.StatusOK))
	state := checker.Refresh(context.Background())
	if state.HasUpdate || state.Relation != "up_to_date" {
		t.Fatalf("expected up to date, got %+v", state)
	}
}

func TestRefreshPrereleaseToStableIsUpdate(t *testing.T) {
	checker, _ := newTestChecker(t, "0.4.6-rc.1", releaseHandler("v0.4.6", http.StatusOK))
	state := checker.Refresh(context.Background())
	if !state.HasUpdate || state.Relation != "update_available" {
		t.Fatalf("expected stable release to update rc, got %+v", state)
	}
}

func TestRefreshNoRelease(t *testing.T) {
	checker, _ := newTestChecker(t, "0.4.6", releaseHandler("", http.StatusNotFound))
	state := checker.Refresh(context.Background())
	if state.Error != "" || state.HasUpdate || state.Relation != "no_release" {
		t.Fatalf("unexpected no-release state: %+v", state)
	}
}

func TestRefreshErrorNeverReportsUpdate(t *testing.T) {
	cases := []struct {
		name   string
		status int
	}{
		{"rate limit", http.StatusTooManyRequests},
		{"forbidden", http.StatusForbidden},
		{"server error", http.StatusInternalServerError},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			checker, _ := newTestChecker(t, "0.4.0", releaseHandler("v0.4.6", c.status))
			state := checker.Refresh(context.Background())
			if state.Error == "" || state.HasUpdate {
				t.Fatalf("expected error without update, got %+v", state)
			}
		})
	}
}

func TestRefreshInvalidRemoteVersion(t *testing.T) {
	for _, tag := range []string{"latest", "v0.5", "0.5.0.1", "release-0.5.0", "v0.5.0-beta.1"} {
		t.Run(tag, func(t *testing.T) {
			checker, _ := newTestChecker(t, "0.4.0", releaseHandler(tag, http.StatusOK))
			state := checker.Refresh(context.Background())
			if state.Error == "" || state.HasUpdate {
				t.Fatalf("invalid tag %q should not produce update: %+v", tag, state)
			}
		})
	}
}

func TestRefreshTimeout(t *testing.T) {
	checker, _ := newTestChecker(t, "0.4.0", func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	})
	checker.client.Timeout = 20 * time.Millisecond
	state := checker.Refresh(context.Background())
	if state.Error == "" || state.HasUpdate {
		t.Fatalf("timeout should fail without update: %+v", state)
	}
}

func TestStateCachesResult(t *testing.T) {
	var requests atomic.Int32
	checker, _ := newTestChecker(t, "0.4.6", func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		releaseHandler("v0.4.6", http.StatusOK)(w, r)
	})
	first := checker.State(context.Background())
	second := checker.State(context.Background())
	if requests.Load() != 1 {
		t.Fatalf("expected one API call, got %d", requests.Load())
	}
	if first.CheckedAt != second.CheckedAt {
		t.Fatal("cached state was replaced")
	}
	checker.mu.Lock()
	checker.expiresAt = time.Now().Add(-time.Second)
	checker.mu.Unlock()
	checker.State(context.Background())
	if requests.Load() != 2 {
		t.Fatalf("expected refresh after expiry, got %d calls", requests.Load())
	}
}

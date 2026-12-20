package server

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/usxs/mote/internal/config"
	"github.com/usxs/mote/internal/store"
)

func TestBatch2ModulesDefaultOffAndToggle(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(config.Database{Driver: "sqlite"}, dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	s := &Server{cfg: &config.Config{DataDir: dir, Initialized: true}, st: st, uploads: filepath.Join(dir, "uploads")}
	defer s.Close()

	defaults := defaultModules()
	for _, id := range []string{"webhooks", "indexnow", "newsletter"} {
		if defaults[id] {
			t.Fatalf("%s should default to disabled", id)
		}
		if s.moduleEnabled(id) {
			t.Fatalf("%s enabled on a fresh store", id)
		}
	}
	if !s.moduleEnabled("links") || !s.moduleEnabled("stats") {
		t.Fatal("existing modules should remain enabled by default")
	}

	rec := httptest.NewRecorder()
	s.handleAdminModules(rec, jsonRequest(http.MethodPut, "/api/admin/modules", map[string]any{
		"modules": map[string]bool{"webhooks": true, "indexnow": true, "newsletter": true},
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("enable modules status = %d: %s", rec.Code, rec.Body.String())
	}
	for _, id := range []string{"webhooks", "indexnow", "newsletter"} {
		if !s.moduleEnabled(id) {
			t.Fatalf("%s not enabled after PUT", id)
		}
	}
}

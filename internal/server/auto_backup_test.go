package server_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/usxs/mote/internal/autobackup"
)

type fakeDAV struct {
	mu       sync.Mutex
	user     string
	pass     string
	files    map[string][]byte
	requests []string
}

func newFakeDAV(t *testing.T, user, pass string) (*fakeDAV, *httptest.Server) {
	t.Helper()
	d := &fakeDAV{user: user, pass: pass, files: map[string][]byte{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != d.user || p != d.pass {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		d.mu.Lock()
		defer d.mu.Unlock()
		d.requests = append(d.requests, r.Method+" "+r.URL.Path)
		switch r.Method {
		case "MKCOL":
			w.WriteHeader(http.StatusCreated)
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			d.files[r.URL.Path] = body
			w.WriteHeader(http.StatusCreated)
		case http.MethodDelete:
			delete(d.files, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		case "MOVE":
			dest, err := url.Parse(r.Header.Get("Destination"))
			if err != nil || dest.Path == "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			data, exists := d.files[r.URL.Path]
			if !exists {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			d.files[dest.Path] = data
			delete(d.files, r.URL.Path)
			w.WriteHeader(http.StatusCreated)
		case http.MethodHead:
			data, exists := d.files[r.URL.Path]
			if !exists {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
			w.WriteHeader(http.StatusOK)
		case "PROPFIND":
			dir := path.Clean(r.URL.Path)
			prefix := strings.TrimRight(dir, "/") + "/"
			var b strings.Builder
			b.WriteString(`<?xml version="1.0" encoding="utf-8"?><d:multistatus xmlns:d="DAV:">`)
			fmt.Fprintf(&b, `<d:response><d:href>%s/</d:href><d:propstat><d:prop><d:resourcetype><d:collection/></d:resourcetype></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`, prefix)
			var names []string
			for name := range d.files {
				if path.Dir(name) == dir {
					names = append(names, name)
				}
			}
			sort.Strings(names)
			for _, name := range names {
				fmt.Fprintf(&b, `<d:response><d:href>%s</d:href><d:propstat><d:prop><d:resourcetype/><d:getcontentlength>%d</d:getcontentlength></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`, name, len(d.files[name]))
			}
			b.WriteString(`</d:multistatus>`)
			w.Header().Set("Content-Type", "application/xml; charset=utf-8")
			w.WriteHeader(207)
			_, _ = io.WriteString(w, b.String())
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(srv.Close)
	return d, srv
}

type autoBackupData struct {
	Config   autobackup.Config     `json:"config"`
	State    autobackup.StateView  `json:"state"`
	Running  bool                  `json:"running"`
	Phase    string                `json:"phase"`
	Timezone string                `json:"timezone"`
	Files    []autobackup.FileInfo `json:"files"`
}

func decodeAutoBackup(t *testing.T, resp response) autoBackupData {
	t.Helper()
	if !resp.OK {
		t.Fatalf("auto backup response not ok: %+v", resp.Error)
	}
	var data autoBackupData
	if err := json.Unmarshal(resp.Data, &data); err != nil {
		t.Fatalf("decode auto backup: %v (%s)", err, resp.Data)
	}
	return data
}

func waitAutoBackup(t *testing.T, c *client, cond func(autoBackupData) bool) autoBackupData {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var last autoBackupData
	for time.Now().Before(deadline) {
		code, resp, _ := c.call(http.MethodGet, "/api/admin/auto-backup", "", nil)
		if code != http.StatusOK || !resp.OK {
			t.Fatalf("poll auto backup: %d %+v", code, resp.Error)
		}
		last = decodeAutoBackup(t, resp)
		if last.State.LastBackupResult == "failed" {
			t.Fatalf("backup failed: %+v", last.State)
		}
		if cond(last) {
			return last
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for auto backup state: %+v", last.State)
	return last
}

func TestAutoBackupAPIWorkflow(t *testing.T) {
	srv := newTestServer(t)
	c := setupAdminSession(t, srv)
	dav, davSrv := newFakeDAV(t, "alice", "dav-secret-pass")

	// Unauthenticated access is rejected.
	anon := &client{t: t, srv: srv}
	if code, _, _ := anon.call(http.MethodGet, "/api/admin/auto-backup", "", nil); code != http.StatusUnauthorized {
		t.Fatalf("anonymous GET = %d, want 401", code)
	}
	if code, _, _ := anon.call(http.MethodPost, "/api/admin/auto-backup/run", "http://blog.example.com", map[string]any{}); code != http.StatusUnauthorized {
		t.Fatalf("anonymous POST run = %d, want 401", code)
	}

	// Defaults are returned without starting a schedule.
	code, resp, raw := c.call(http.MethodGet, "/api/admin/auto-backup", "", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("GET auto backup: %d %+v", code, resp.Error)
	}
	data := decodeAutoBackup(t, resp)
	if data.Config.Keep != autobackup.DefaultKeep || data.Config.Frequency != autobackup.FrequencyInterval || data.Config.Remote.Type != autobackup.RemoteOff {
		t.Fatalf("default config = %+v", data.Config)
	}
	if data.State.NextRunAt != 0 || len(data.Files) != 0 || data.Running {
		t.Fatalf("default state = %+v files=%v", data.State, data.Files)
	}
	if strings.Contains(string(raw), `"password"`) || strings.Contains(string(raw), `"secret_key"`) {
		t.Fatalf("default payload leaked secret field: %s", raw)
	}

	cfg := autobackup.DefaultConfig()
	cfg.Enabled = true
	cfg.Frequency = autobackup.FrequencyInterval
	cfg.IntervalHours = 2
	cfg.Keep = 2
	cfg.Remote.Type = autobackup.RemoteWebDAV
	cfg.Remote.WebDAV.URL = davSrv.URL + "/root"
	cfg.Remote.WebDAV.Directory = "/mote-backups"
	cfg.Remote.WebDAV.Username = "alice"
	cfg.Remote.WebDAV.Password = "dav-secret-pass"

	now := time.Now().Unix()
	code, resp, raw = c.call(http.MethodPut, "/api/admin/auto-backup", "http://blog.example.com", cfg)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("PUT auto backup: %d %+v", code, resp.Error)
	}
	if strings.Contains(string(raw), "dav-secret-pass") {
		t.Fatalf("PUT response leaked webdav password: %s", raw)
	}
	data = decodeAutoBackup(t, resp)
	if data.Config.Keep != 2 || data.Config.Frequency != autobackup.FrequencyInterval || data.Config.IntervalHours != 2 {
		t.Fatalf("saved config = %+v", data.Config)
	}
	if data.Config.Remote.WebDAV.Password != "" || !data.Config.Remote.WebDAV.PasswordSet {
		t.Fatalf("saved webdav secret not masked: %+v", data.Config.Remote.WebDAV)
	}
	if data.State.NextRunAt < now+int64((2*time.Hour).Seconds())-5 || data.State.NextRunAt > now+int64((2*time.Hour).Seconds())+10 {
		t.Fatalf("next run = %d, want about now+2h", data.State.NextRunAt)
	}
	savedNext := data.State.NextRunAt

	// Test connection uses the stored password when the form leaves it blank.
	form := cfg
	form.Remote.WebDAV.Password = ""
	code, resp, raw = c.call(http.MethodPost, "/api/admin/auto-backup/test", "http://blog.example.com", form)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("POST test: %d %+v raw=%s", code, resp.Error, raw)
	}
	dav.mu.Lock()
	if len(dav.files) != 0 {
		dav.mu.Unlock()
		t.Fatalf("connection test left probe files: %+v", dav.files)
	}
	joined := strings.Join(dav.requests, "\n")
	dav.mu.Unlock()
	if !strings.Contains(joined, "MKCOL ") || !strings.Contains(joined, "PUT ") || !strings.Contains(joined, "DELETE ") {
		t.Fatalf("connection test did not create/upload/clean probe: %s", joined)
	}

	// Wrong form password fails cleanly, is redacted, and is not persisted.
	badForm := form
	badForm.Remote.WebDAV.Password = "wrong-secret-abc"
	code, resp, raw = c.call(http.MethodPost, "/api/admin/auto-backup/test", "http://blog.example.com", badForm)
	if code != http.StatusBadRequest || resp.Error == nil || resp.Error.Code != "connection_failed" {
		t.Fatalf("bad test connection: %d %+v", code, resp.Error)
	}
	if strings.Contains(string(raw), "wrong-secret-abc") || strings.Contains(string(raw), "dav-secret-pass") {
		t.Fatalf("test error leaked password: %s", raw)
	}
	_, resp, _ = c.call(http.MethodGet, "/api/admin/auto-backup", "", nil)
	if got := decodeAutoBackup(t, resp); got.Config.Remote.WebDAV.URL != cfg.Remote.WebDAV.URL || !got.Config.Remote.WebDAV.PasswordSet {
		t.Fatalf("test connection mutated saved config: %+v", got.Config.Remote)
	}

	// Manual run creates, uploads, prunes and keeps the schedule unchanged.
	code, resp, _ = c.call(http.MethodPost, "/api/admin/auto-backup/run", "http://blog.example.com", map[string]any{})
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("POST run: %d %+v", code, resp.Error)
	}
	data = waitAutoBackup(t, c, func(d autoBackupData) bool {
		return d.State.LastBackupResult == "success" && d.State.LastUploadResult == "success" && !d.Running
	})
	if reversed := data.State.NextRunAt; reversed != savedNext {
		t.Fatalf("manual run changed schedule: %d -> %d", savedNext, reversed)
	}
	if len(data.Files) != 1 || !strings.HasPrefix(data.Files[0].Name, "mote-backup-") {
		t.Fatalf("files after run = %+v", data.Files)
	}
	name := data.Files[0].Name
	if data.State.LastBackupFile != name || data.State.LastUploadRemote != autobackup.RemoteWebDAV || data.State.LastError != "" || data.State.CleanupWarning != "" {
		t.Fatalf("state after run = %+v", data.State)
	}
	dav.mu.Lock()
	remoteData, ok := dav.files["/root/mote-backups/"+name]
	remoteCount := len(dav.files)
	dav.mu.Unlock()
	if !ok || len(remoteData) < 2 || string(remoteData[:2]) != "PK" || remoteCount != 1 {
		t.Fatalf("remote backup missing or invalid: count=%d ok=%v size=%d", remoteCount, ok, len(remoteData))
	}

	// Download existing file, reject invalid and missing names.
	code, resp, raw = c.call(http.MethodGet, "/api/admin/auto-backup/files/"+url.PathEscape(name), "", nil)
	if code != http.StatusOK || len(raw) < 2 || string(raw[:2]) != "PK" {
		t.Fatalf("download backup: %d len=%d", code, len(raw))
	}
	if ct := c.lastHeader("Content-Type"); ct != "application/zip" {
		t.Fatalf("download content-type = %q", ct)
	}
	if cd := c.lastHeader("Content-Disposition"); !strings.Contains(cd, name) || !strings.HasPrefix(cd, "attachment;") {
		t.Fatalf("download disposition = %q", cd)
	}
	if cc := c.lastHeader("Cache-Control"); cc != "no-store" {
		t.Fatalf("download cache-control = %q", cc)
	}
	if code, resp, _ := c.call(http.MethodGet, "/api/admin/auto-backup/files/notes.txt", "", nil); code != http.StatusBadRequest || resp.Error == nil || resp.Error.Code != "invalid_name" {
		t.Fatalf("invalid download name: %d %+v", code, resp.Error)
	}
	if code, resp, _ := c.call(http.MethodGet, "/api/admin/auto-backup/files/mote-backup-20990101-000000Z.zip", "", nil); code != http.StatusNotFound || resp.Error == nil || resp.Error.Code != "not_found" {
		t.Fatalf("missing download: %d %+v", code, resp.Error)
	}

	// Delete local file and verify it is gone.
	code, resp, _ = c.call(http.MethodDelete, "/api/admin/auto-backup/files/"+url.PathEscape(name), "http://blog.example.com", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("delete backup: %d %+v", code, resp.Error)
	}
	if data := decodeAutoBackup(t, resp); len(data.Files) != 0 {
		t.Fatalf("files after delete = %+v", data.Files)
	}
	if code, resp, _ := c.call(http.MethodGet, "/api/admin/auto-backup/files/"+url.PathEscape(name), "", nil); code != http.StatusNotFound || resp.Error == nil || resp.Error.Code != "not_found" {
		t.Fatalf("deleted download: %d %+v", code, resp.Error)
	}
	if code, resp, _ := c.call(http.MethodDelete, "/api/admin/auto-backup/files/"+url.PathEscape(name), "http://blog.example.com", nil); code != http.StatusNotFound || resp.Error == nil || resp.Error.Code != "not_found" {
		t.Fatalf("delete missing: %d %+v", code, resp.Error)
	}

	// Invalid config is rejected without changing saved values.
	bad := autobackup.DefaultConfig()
	bad.Keep = 101
	if code, resp, _ := c.call(http.MethodPut, "/api/admin/auto-backup", "http://blog.example.com", bad); code != http.StatusBadRequest || resp.Error == nil {
		t.Fatalf("invalid config save: %d %+v", code, resp.Error)
	}
	_, resp, _ = c.call(http.MethodGet, "/api/admin/auto-backup", "", nil)
	if got := decodeAutoBackup(t, resp); got.Config.Keep != 2 || got.Config.Remote.WebDAV.URL != cfg.Remote.WebDAV.URL {
		t.Fatalf("invalid save mutated config: %+v", got.Config)
	}
}

func TestAutoBackupTestConnectionOffRemote(t *testing.T) {
	srv := newTestServer(t)
	c := setupAdminSession(t, srv)
	off := autobackup.DefaultConfig()
	code, resp, raw := c.call(http.MethodPost, "/api/admin/auto-backup/test", "http://blog.example.com", off)
	if code != http.StatusBadRequest || resp.Error == nil || resp.Error.Code != "connection_failed" {
		t.Fatalf("off remote test: %d %+v", code, resp.Error)
	}
	if !strings.Contains(string(raw), "远程存储") {
		t.Fatalf("unexpected off remote error: %s", raw)
	}
}

func TestAutoBackupDemoRestricted(t *testing.T) {
	srv := newTestServerWithDemo(t, "", true)
	c := &client{t: t, srv: srv}
	initializeTestSite(t, c)

	// Demo visitors may read the schedule, but the payload hides remote
	// credentials and local backup names.
	code, resp, raw := c.call(http.MethodGet, "/api/admin/auto-backup", "", nil)
	if code != http.StatusOK || !resp.OK {
		t.Fatalf("GET auto backup = %d %+v, want 200", code, resp.Error)
	}
	data := decodeAutoBackup(t, resp)
	if data.Config.Remote.Type != autobackup.RemoteOff || len(data.Files) != 0 {
		t.Fatalf("demo payload = %+v files=%v, want remote off and no files", data.Config, data.Files)
	}
	if strings.Contains(string(raw), `"password"`) || strings.Contains(string(raw), `"secret_key"`) {
		t.Fatalf("demo payload leaked secret field: %s", raw)
	}

	for _, tc := range []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodPut, "/api/admin/auto-backup", map[string]any{}},
		{http.MethodPost, "/api/admin/auto-backup/test", map[string]any{}},
		{http.MethodPost, "/api/admin/auto-backup/run", map[string]any{}},
		{http.MethodGet, "/api/admin/auto-backup/files/mote-backup-20261216-030405Z.zip", nil},
		{http.MethodDelete, "/api/admin/auto-backup/files/mote-backup-20261216-030405Z.zip", nil},
	} {
		code, resp, _ := c.call(tc.method, tc.path, "http://blog.example.com", tc.body)
		if code != http.StatusForbidden || resp.Error == nil || resp.Error.Code != "demo_restricted" {
			t.Errorf("%s %s = %d %+v, want demo_restricted", tc.method, tc.path, code, resp.Error)
		}
	}
}

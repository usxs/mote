package autobackup

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

type fakeDAV struct {
	mu        sync.Mutex
	files     map[string][]byte
	dirs      map[string]bool
	allowMove bool
	user      string
	pass      string
}

func newFakeDAV(t *testing.T, prefix, user, pass string) (*fakeDAV, *httptest.Server) {
	t.Helper()
	f := &fakeDAV{files: map[string][]byte{}, dirs: map[string]bool{"/": true}, allowMove: true, user: user, pass: pass}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if f.user != "" || f.pass != "" {
			u, p, ok := r.BasicAuth()
			if !ok || u != f.user || p != f.pass {
				w.Header().Set("WWW-Authenticate", `Basic realm="dav"`)
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
		}
		if !strings.HasPrefix(r.URL.Path, prefix) {
			http.NotFound(w, r)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		switch r.Method {
		case "MKCOL":
			if f.dirs[r.URL.Path] {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			f.dirs[r.URL.Path] = true
			w.WriteHeader(http.StatusCreated)
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			f.files[r.URL.Path] = body
			w.WriteHeader(http.StatusCreated)
		case http.MethodHead:
			data, ok := f.files[r.URL.Path]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Length", fmt.Sprint(len(data)))
			w.WriteHeader(http.StatusOK)
		case http.MethodDelete:
			if _, ok := f.files[r.URL.Path]; !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			delete(f.files, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		case "MOVE":
			if !f.allowMove {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			dest, err := url.Parse(r.Header.Get("Destination"))
			if err != nil {
				http.Error(w, "bad destination", http.StatusBadRequest)
				return
			}
			data, ok := f.files[r.URL.Path]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			delete(f.files, r.URL.Path)
			f.files[dest.Path] = data
			w.WriteHeader(http.StatusCreated)
		case "PROPFIND":
			dir := path.Clean(r.URL.Path)
			var b strings.Builder
			b.WriteString(`<?xml version="1.0" encoding="utf-8"?><D:multistatus xmlns:D="DAV:">`)
			fmt.Fprintf(&b, `<D:response><D:href>%s/</D:href><D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>`, dir)
			var names []string
			for name := range f.files {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				data := f.files[name]
				fmt.Fprintf(&b, `<D:response><D:href>%s</D:href><D:propstat><D:prop><D:resourcetype/><D:getcontentlength>%d</D:getcontentlength></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>`, name, len(data))
			}
			b.WriteString(`</D:multistatus>`)
			w.Header().Set("Content-Type", "application/xml; charset=utf-8")
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = io.WriteString(w, b.String())
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(srv.Close)
	return f, srv
}

func TestWebDAVUploadMoveFallbackAndTest(t *testing.T) {
	dav, srv := newFakeDAV(t, "/dav", "alice", "dav-pass-123")
	dir := t.TempDir()
	name := "mote-backup-20261216-030405Z.zip"
	local := filepath.Join(dir, name)
	payload := []byte("zip-payload")
	writeFile(t, local, string(payload))

	remote, err := NewWebDAVRemote(WebDAVConfig{URL: srv.URL + "/dav", Directory: "/mote-backups", Username: "alice", Password: "dav-pass-123"})
	if err != nil {
		t.Fatal(err)
	}
	if err := remote.Upload(context.Background(), local, name); err != nil {
		t.Fatalf("upload with MOVE: %v", err)
	}
	dav.mu.Lock()
	if string(dav.files["/dav/mote-backups/"+name]) != string(payload) {
		dav.mu.Unlock()
		t.Fatalf("final file missing or wrong: %+v", dav.files)
	}
	for p := range dav.files {
		if strings.Contains(p, ".uploading") {
			dav.mu.Unlock()
			t.Fatalf("temp file left behind: %s", p)
		}
	}
	dav.mu.Unlock()

	// MOVE unsupported: fallback to DELETE temp + direct final PUT.
	dav.mu.Lock()
	dav.allowMove = false
	dav.files = map[string][]byte{}
	dav.mu.Unlock()
	name2 := "mote-backup-20261216-030406Z.zip"
	local2 := filepath.Join(dir, name2)
	writeFile(t, local2, "fallback-payload")
	if err := remote.Upload(context.Background(), local2, name2); err != nil {
		t.Fatalf("upload fallback: %v", err)
	}
	dav.mu.Lock()
	if string(dav.files["/dav/mote-backups/"+name2]) != "fallback-payload" {
		dav.mu.Unlock()
		t.Fatalf("fallback final file missing: %+v", dav.files)
	}
	for p := range dav.files {
		if strings.Contains(p, ".uploading") {
			dav.mu.Unlock()
			t.Fatalf("fallback temp file left behind: %s", p)
		}
	}
	dav.mu.Unlock()

	// Connection test creates nested directories, writes and removes a probe.
	probeRemote, err := NewWebDAVRemote(WebDAVConfig{URL: srv.URL + "/dav", Directory: "/nested/mote", Username: "alice", Password: "dav-pass-123"})
	if err != nil {
		t.Fatal(err)
	}
	if err := probeRemote.Test(context.Background()); err != nil {
		t.Fatalf("Test: %v", err)
	}
	dav.mu.Lock()
	if !dav.dirs["/dav/nested"] || !dav.dirs["/dav/nested/mote"] {
		dav.mu.Unlock()
		t.Fatalf("directories not created: %+v", dav.dirs)
	}
	for p := range dav.files {
		if strings.HasPrefix(p, "/dav/nested/mote/") {
			dav.mu.Unlock()
			t.Fatalf("probe not cleaned: %s", p)
		}
	}
	dav.mu.Unlock()

	if err := remote.Upload(context.Background(), local, "../escape.zip"); err == nil {
		t.Fatal("expected invalid name rejection")
	}
}

func TestWebDAVAuthFailureDoesNotLeakPassword(t *testing.T) {
	_, srv := newFakeDAV(t, "/dav", "alice", "correct-secret-pass")
	dir := t.TempDir()
	local := filepath.Join(dir, "mote-backup-20261216-030405Z.zip")
	writeFile(t, local, "x")
	remote, err := NewWebDAVRemote(WebDAVConfig{URL: srv.URL + "/dav", Username: "alice", Password: "wrong-secret-pass"})
	if err != nil {
		t.Fatal(err)
	}
	err = remote.Upload(context.Background(), local, "mote-backup-20261216-030405Z.zip")
	if err == nil || !strings.Contains(err.Error(), "认证失败或没有权限") {
		t.Fatalf("expected auth error, got %v", err)
	}
	if strings.Contains(err.Error(), "wrong-secret-pass") {
		t.Fatalf("password leaked: %v", err)
	}
	if err := remote.Test(context.Background()); err == nil || !strings.Contains(err.Error(), "认证失败或没有权限") {
		t.Fatalf("Test auth error = %v", err)
	}
}

func TestWebDAVCrossOriginRedirectKeepsAuth(t *testing.T) {
	var targetHits atomic.Int32
	var targetAuth atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetHits.Add(1)
		if r.Header.Get("Authorization") != "" {
			targetAuth.Store(true)
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer target.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+r.URL.Path, http.StatusFound)
	}))
	defer source.Close()

	dir := t.TempDir()
	name := "mote-backup-20261216-030405Z.zip"
	local := filepath.Join(dir, name)
	writeFile(t, local, "payload")
	remote, err := NewWebDAVRemote(WebDAVConfig{URL: source.URL, Username: "alice", Password: "secret-pass"})
	if err != nil {
		t.Fatal(err)
	}
	if err := remote.Upload(context.Background(), local, name); err == nil {
		t.Fatal("cross-origin redirect should not be followed successfully")
	}
	if targetHits.Load() != 0 {
		t.Fatalf("auth request was forwarded to another origin (%d hits)", targetHits.Load())
	}
	if targetAuth.Load() {
		t.Fatal("Authorization forwarded cross-origin")
	}
}

func TestWebDAVListAndPruneManagedOnly(t *testing.T) {
	dav, srv := newFakeDAV(t, "/dav", "", "")
	dav.mu.Lock()
	for _, name := range []string{
		"mote-backup-20261216-030405Z.zip",
		"mote-backup-20261215-030405Z.zip",
		"mote-backup-20261214-030405Z.zip",
	} {
		dav.files["/dav/mote-backups/"+name] = []byte(name)
	}
	dav.files["/dav/mote-backups/notes.txt"] = []byte("keep")
	dav.files["/dav/mote-backups/sub/mote-backup-20261213-030405Z.zip"] = []byte("nested keep")
	dav.mu.Unlock()

	remote, err := NewWebDAVRemote(WebDAVConfig{URL: srv.URL + "/dav", Directory: "/mote-backups"})
	if err != nil {
		t.Fatal(err)
	}
	names, err := remote.ListBackups(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 3 {
		t.Fatalf("listed = %v, want 3 managed direct files", names)
	}
	for _, n := range names {
		if !ManagedName(n) {
			t.Fatalf("unmanaged name listed: %s", n)
		}
	}
	if warn := PruneRemote(context.Background(), remote, 1); warn != "" {
		t.Fatalf("prune warning: %s", warn)
	}
	dav.mu.Lock()
	defer dav.mu.Unlock()
	if _, ok := dav.files["/dav/mote-backups/mote-backup-20261216-030405Z.zip"]; !ok {
		t.Fatal("newest backup was deleted")
	}
	if _, ok := dav.files["/dav/mote-backups/mote-backup-20261215-030405Z.zip"]; ok {
		t.Fatal("second newest was not pruned")
	}
	if _, ok := dav.files["/dav/mote-backups/notes.txt"]; !ok {
		t.Fatal("unmanaged file was deleted")
	}
	if _, ok := dav.files["/dav/mote-backups/sub/mote-backup-20261213-030405Z.zip"]; !ok {
		t.Fatal("nested file was deleted")
	}
	if err := remote.DeleteBackup(context.Background(), "notes.txt"); err == nil {
		t.Fatal("DeleteBackup accepted unmanaged name")
	}
}

type fakeS3Part struct {
	number int
	data   []byte
}

type fakeS3 struct {
	mu           sync.Mutex
	files        map[string][]byte
	uploads      map[string]map[int][]byte
	methods      []string
	deny         bool
	failPart     int
	aborts       int
	completeCnt  int
	createCnt    int
	errorMessage string
}

func newFakeS3(t *testing.T, bucket string) (*fakeS3, *httptest.Server) {
	t.Helper()
	f := &fakeS3{files: map[string][]byte{}, uploads: map[string]map[int][]byte{}, errorMessage: "Access Denied"}
	writeErr := func(w http.ResponseWriter, status int, code string) {
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(status)
		fmt.Fprintf(w, `<Error><Code>%s</Code><Message>%s</Message></Error>`, code, f.errorMessage)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.methods = append(f.methods, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256") {
			writeErr(w, http.StatusForbidden, "AccessDenied")
			return
		}
		if f.deny {
			writeErr(w, http.StatusForbidden, "AccessDenied")
			return
		}
		rest := strings.TrimPrefix(r.URL.Path, "/")
		parts := strings.SplitN(rest, "/", 2)
		if len(parts) == 0 || parts[0] != bucket {
			writeErr(w, http.StatusNotFound, "NoSuchBucket")
			return
		}
		key := ""
		if len(parts) == 2 {
			key = parts[1]
		}
		q := r.URL.Query()
		switch r.Method {
		case http.MethodHead:
			w.WriteHeader(http.StatusOK)
		case http.MethodPut:
			if q.Get("uploadId") != "" && q.Get("partNumber") != "" {
				id := q.Get("uploadId")
				var num int
				fmt.Sscanf(q.Get("partNumber"), "%d", &num)
				body, _ := io.ReadAll(r.Body)
				if f.failPart == num {
					writeErr(w, http.StatusInternalServerError, "InternalError")
					return
				}
				if _, ok := f.uploads[id]; !ok {
					writeErr(w, http.StatusNotFound, "NoSuchUpload")
					return
				}
				f.uploads[id][num] = body
				w.Header().Set("ETag", fmt.Sprintf(`"part-%d"`, num))
				w.WriteHeader(http.StatusOK)
				return
			}
			body, _ := io.ReadAll(r.Body)
			f.files[key] = body
			w.Header().Set("ETag", `"object-etag"`)
			w.WriteHeader(http.StatusOK)
		case http.MethodPost:
			if q.Has("uploads") {
				f.createCnt++
				id := fmt.Sprintf("upload-%d", f.createCnt)
				f.uploads[id] = map[int][]byte{}
				w.Header().Set("Content-Type", "application/xml")
				fmt.Fprintf(w, `<InitiateMultipartUploadResult><Bucket>%s</Bucket><Key>%s</Key><UploadId>%s</UploadId></InitiateMultipartUploadResult>`, bucket, key, id)
				return
			}
			if q.Get("uploadId") != "" {
				id := q.Get("uploadId")
				body, _ := io.ReadAll(r.Body)
				var req struct {
					Parts []struct {
						PartNumber int `xml:"PartNumber"`
					} `xml:"Part"`
				}
				_ = xml.Unmarshal(body, &req)
				var combined bytes.Buffer
				for _, p := range req.Parts {
					combined.Write(f.uploads[id][p.PartNumber])
				}
				f.files[key] = combined.Bytes()
				delete(f.uploads, id)
				f.completeCnt++
				w.Header().Set("Content-Type", "application/xml")
				fmt.Fprintf(w, `<CompleteMultipartUploadResult><Bucket>%s</Bucket><Key>%s</Key><ETag>"complete-etag"</ETag></CompleteMultipartUploadResult>`, bucket, key)
				return
			}
			writeErr(w, http.StatusMethodNotAllowed, "MethodNotAllowed")
		case http.MethodDelete:
			if q.Get("uploadId") != "" {
				delete(f.uploads, q.Get("uploadId"))
				f.aborts++
				w.WriteHeader(http.StatusNoContent)
				return
			}
			delete(f.files, key)
			w.WriteHeader(http.StatusNoContent)
		case http.MethodGet:
			if q.Get("list-type") == "2" {
				var b strings.Builder
				b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/">`)
				fmt.Fprintf(&b, `<Name>%s</Name><Prefix>%s</Prefix><KeyCount>%d</KeyCount><IsTruncated>false</IsTruncated>`, bucket, q.Get("prefix"), len(f.files))
				names := make([]string, 0, len(f.files))
				for name := range f.files {
					names = append(names, name)
				}
				sort.Strings(names)
				for _, name := range names {
					fmt.Fprintf(&b, `<Contents><Key>%s</Key><Size>%d</Size><LastModified>2026-12-16T03:04:05.000Z</LastModified><ETag>"x"</ETag></Contents>`, name, len(f.files[name]))
				}
				b.WriteString(`</ListBucketResult>`)
				w.Header().Set("Content-Type", "application/xml")
				_, _ = io.WriteString(w, b.String())
				return
			}
			writeErr(w, http.StatusBadRequest, "InvalidRequest")
		default:
			writeErr(w, http.StatusMethodNotAllowed, "MethodNotAllowed")
		}
	}))
	t.Cleanup(srv.Close)
	return f, srv
}

func s3TestConfig(endpoint string) S3Config {
	pathStyle := true
	return S3Config{
		Endpoint:  endpoint,
		Region:    "us-east-1",
		Bucket:    "backups",
		Prefix:    "mote-backups/",
		AccessKey: "access-key-id",
		SecretKey: "top-secret-key-123",
		PathStyle: &pathStyle,
	}
}

func TestS3UploadTestAndMultipart(t *testing.T) {
	s3, srv := newFakeS3(t, "backups")
	remote, err := newS3Remote(s3TestConfig(srv.URL), s3RemoteOptions{MaxAttempts: 1, PartSize: 5 << 20})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	name := "mote-backup-20261216-030405Z.zip"
	local := filepath.Join(dir, name)
	writeFile(t, local, "small-backup-data")
	if err := remote.Upload(context.Background(), local, name); err != nil {
		t.Fatalf("small upload: %v", err)
	}
	s3.mu.Lock()
	if string(s3.files["mote-backups/"+name]) != "small-backup-data" {
		s3.mu.Unlock()
		t.Fatalf("small object stored wrong: %+v", s3.files)
	}
	s3.mu.Unlock()
	if err := remote.Upload(context.Background(), local, "../bad.zip"); err == nil {
		t.Fatal("expected invalid name error")
	}

	if err := remote.Test(context.Background()); err != nil {
		t.Fatalf("S3 Test: %v", err)
	}
	s3.mu.Lock()
	for k := range s3.files {
		if strings.Contains(k, ".mote-probe-") {
			s3.mu.Unlock()
			t.Fatalf("probe not cleaned: %s", k)
		}
	}
	s3.mu.Unlock()

	// Large file uses multipart upload (5 MiB part size, 6 MiB payload).
	big := bytes.Repeat([]byte("abcdefgh"), (6<<20)/8)
	bigName := "mote-backup-20261216-030406Z.zip"
	bigLocal := filepath.Join(dir, bigName)
	if err := os.WriteFile(bigLocal, big, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := remote.Upload(context.Background(), bigLocal, bigName); err != nil {
		t.Fatalf("multipart upload: %v", err)
	}
	s3.mu.Lock()
	if s3.createCnt == 0 || s3.completeCnt != 1 {
		s3.mu.Unlock()
		t.Fatalf("multipart not used: create=%d complete=%d methods=%v", s3.createCnt, s3.completeCnt, s3.methods)
	}
	if !bytes.Equal(s3.files["mote-backups/"+bigName], big) {
		s3.mu.Unlock()
		t.Fatalf("multipart assembled object mismatch: got %d bytes", len(s3.files["mote-backups/"+bigName]))
	}
	s3.mu.Unlock()
}

func TestS3MultipartFailureAborts(t *testing.T) {
	s3, srv := newFakeS3(t, "backups")
	remote, err := newS3Remote(s3TestConfig(srv.URL), s3RemoteOptions{MaxAttempts: 1, PartSize: 5 << 20})
	if err != nil {
		t.Fatal(err)
	}
	s3.mu.Lock()
	s3.failPart = 2
	s3.mu.Unlock()
	dir := t.TempDir()
	name := "mote-backup-20261216-030405Z.zip"
	local := filepath.Join(dir, name)
	if err := os.WriteFile(local, bytes.Repeat([]byte("x"), 6<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := remote.Upload(context.Background(), local, name); err == nil {
		t.Fatal("expected multipart failure")
	}
	s3.mu.Lock()
	defer s3.mu.Unlock()
	if s3.aborts == 0 {
		t.Fatalf("failed multipart upload was not aborted: %v", s3.methods)
	}
	if len(s3.uploads) != 0 {
		t.Fatalf("multipart upload still active: %v", s3.uploads)
	}
}

func TestS3ListPruneAndErrors(t *testing.T) {
	s3, srv := newFakeS3(t, "backups")
	s3.mu.Lock()
	for _, key := range []string{
		"mote-backups/mote-backup-20261216-030405Z.zip",
		"mote-backups/mote-backup-20261215-030405Z.zip",
		"mote-backups/notes.txt",
		"mote-backups/sub/mote-backup-20261214-030405Z.zip",
		"other/mote-backup-20261213-030405Z.zip",
	} {
		s3.files[key] = []byte(key)
	}
	s3.mu.Unlock()
	remote, err := NewS3Remote(s3TestConfig(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	names, err := remote.ListBackups(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, name := range names {
		got[name] = true
	}
	if len(names) != 2 || !got["mote-backup-20261216-030405Z.zip"] || !got["mote-backup-20261215-030405Z.zip"] {
		t.Fatalf("filtered list = %v", names)
	}
	if warn := PruneRemote(context.Background(), remote, 1); warn != "" {
		t.Fatalf("prune warning: %s", warn)
	}
	s3.mu.Lock()
	if _, ok := s3.files["mote-backups/mote-backup-20261215-030405Z.zip"]; ok {
		s3.mu.Unlock()
		t.Fatal("old managed object not deleted")
	}
	for _, keep := range []string{
		"mote-backups/mote-backup-20261216-030405Z.zip",
		"mote-backups/notes.txt",
		"mote-backups/sub/mote-backup-20261214-030405Z.zip",
		"other/mote-backup-20261213-030405Z.zip",
	} {
		if _, ok := s3.files[keep]; !ok {
			s3.mu.Unlock()
			t.Fatalf("unexpected deletion: %s", keep)
		}
	}
	s3.mu.Unlock()

	// Error mapping and secret redaction.
	s3.mu.Lock()
	s3.deny = true
	s3.errorMessage = "Access Denied for top-secret-key-123"
	s3.mu.Unlock()
	err = remote.Test(context.Background())
	if err == nil || !strings.Contains(err.Error(), "认证失败或没有权限") {
		t.Fatalf("expected auth error, got %v", err)
	}
	if strings.Contains(err.Error(), "top-secret-key-123") || strings.Contains(err.Error(), "access-key-id") {
		t.Fatalf("S3 credentials leaked in error: %v", err)
	}
	if err := remote.DeleteBackup(context.Background(), "bad/name.zip"); err == nil {
		t.Fatal("expected invalid delete name error")
	}
	if wrap := remote.wrapError("上传", fmt.Errorf("failed with secret %s", "top-secret-key-123")); strings.Contains(wrap.Error(), "top-secret-key-123") {
		t.Fatalf("wrapError leaked secret: %v", wrap)
	}

	if _, err := NewS3Remote(S3Config{}); err == nil {
		t.Fatal("expected endpoint validation error")
	}
	if _, err := NewRemote(RemoteConfig{Type: "unknown"}); err == nil {
		t.Fatal("expected unknown remote error")
	}
	if _, err := NewRemote(RemoteConfig{Type: RemoteOff}); err == nil {
		t.Fatal("expected off remote error")
	}
}

func TestMissingRemoteFileErrors(t *testing.T) {
	dir := t.TempDir()
	remote, err := NewWebDAVRemote(WebDAVConfig{URL: "https://dav.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if err := remote.Upload(context.Background(), filepath.Join(dir, "missing.zip"), "mote-backup-20261216-030405Z.zip"); err == nil {
		t.Fatal("expected missing local file error")
	}
	if _, err := os.Stat(filepath.Join(dir, "missing.zip")); !os.IsNotExist(err) {
		t.Fatal("unexpected file")
	}
	// Ensure the dedupe/validation helpers do not accept near-miss names.
	if ManagedName("mote-backup-20261216-030405.zip") || ManagedName("mote-backup-20261216-030405Z.zip.partial") {
		t.Fatal("near-miss name accepted")
	}
}

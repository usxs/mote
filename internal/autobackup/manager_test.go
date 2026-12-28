package autobackup

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type memStore struct {
	mu     sync.Mutex
	values map[string]string
	writes int
}

func newMemStore() *memStore { return &memStore{values: map[string]string{}} }

func (s *memStore) Setting(key, fallback string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if v, ok := s.values[key]; ok {
		return v
	}
	return fallback
}

func (s *memStore) SetSettings(_ context.Context, values map[string]string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.values == nil {
		s.values = map[string]string{}
	}
	for k, v := range values {
		s.values[k] = v
	}
	s.writes++
	return nil
}

func (s *memStore) writesCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writes
}

type fakeRemote struct {
	mu          sync.Mutex
	files       map[string][]byte
	listNames   []string
	uploadErrs  []error
	uploadCalls int
	uploadNames []string
	listCalls   int
	listErr     error
	deleteCalls []string
	deleteErr   map[string]error
	testCalls   int
	testErr     error
}

func newFakeRemote() *fakeRemote {
	return &fakeRemote{files: map[string][]byte{}, deleteErr: map[string]error{}}
}

func (f *fakeRemote) Upload(_ context.Context, localPath, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.uploadCalls++
	f.uploadNames = append(f.uploadNames, name)
	idx := f.uploadCalls - 1
	if idx < len(f.uploadErrs) && f.uploadErrs[idx] != nil {
		return f.uploadErrs[idx]
	}
	data, err := os.ReadFile(localPath)
	if err != nil {
		return err
	}
	f.files[name] = data
	f.listNames = append(f.listNames, name)
	return nil
}

func (f *fakeRemote) ListBackups(context.Context) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listCalls++
	if f.listErr != nil {
		return nil, f.listErr
	}
	return append([]string(nil), f.listNames...), nil
}

func (f *fakeRemote) DeleteBackup(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleteCalls = append(f.deleteCalls, name)
	if err := f.deleteErr[name]; err != nil {
		return err
	}
	for i, n := range f.listNames {
		if n == name {
			f.listNames = append(f.listNames[:i], f.listNames[i+1:]...)
			break
		}
	}
	return nil
}

func (f *fakeRemote) Test(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.testCalls++
	return f.testErr
}

type fixture struct {
	t           *testing.T
	dir         string
	store       *memStore
	clockMu     sync.Mutex
	nowValue    time.Time
	backupFn    func(context.Context, io.Writer) error
	backupCalls atomic.Int32
	notifierErr error
	notifyMu    sync.Mutex
	notices     []FailureInfo
	retryMu     sync.Mutex
	retryWaits  []time.Duration
	retryDelays []time.Duration
	remote      *fakeRemote
	factoryErr  error
	factoryMu   sync.Mutex
	factoryCfgs []RemoteConfig
}

func newFixture(t *testing.T, start time.Time) *fixture {
	t.Helper()
	f := &fixture{
		t:        t,
		dir:      t.TempDir(),
		store:    newMemStore(),
		nowValue: start,
		remote:   newFakeRemote(),
	}
	f.backupFn = func(_ context.Context, w io.Writer) error {
		f.backupCalls.Add(1)
		_, err := io.WriteString(w, "zip-content")
		return err
	}
	return f
}

func (f *fixture) now() time.Time {
	f.clockMu.Lock()
	defer f.clockMu.Unlock()
	return f.nowValue
}

func (f *fixture) setNow(t time.Time) {
	f.clockMu.Lock()
	f.nowValue = t
	f.clockMu.Unlock()
}

func (f *fixture) newManager() *Manager {
	f.t.Helper()
	m := NewManager(ManagerOptions{
		Store: f.store,
		Meta: func() Meta {
			return Meta{DataDir: f.dir, SiteTitle: "Mote Test", Timezone: "Asia/Shanghai"}
		},
		Backup: f.backupFn,
		Notifier: func(_ context.Context, info FailureInfo) error {
			f.notifyMu.Lock()
			f.notices = append(f.notices, info)
			f.notifyMu.Unlock()
			return f.notifierErr
		},
		RemoteFactory: func(cfg RemoteConfig) (Remote, error) {
			f.factoryMu.Lock()
			f.factoryCfgs = append(f.factoryCfgs, cfg)
			err := f.factoryErr
			f.factoryMu.Unlock()
			if err != nil {
				return nil, err
			}
			return f.remote, nil
		},
		Now:         f.now,
		Tick:        5 * time.Millisecond,
		JobTimeout:  5 * time.Second,
		RetryDelays: f.retryDelays,
		RetryWait: func(_ context.Context, delay time.Duration) error {
			f.retryMu.Lock()
			f.retryWaits = append(f.retryWaits, delay)
			f.retryMu.Unlock()
			return nil
		},
	})
	f.t.Cleanup(m.Close)
	return m
}

func (f *fixture) noticeCount() int {
	f.notifyMu.Lock()
	defer f.notifyMu.Unlock()
	return len(f.notices)
}

func (f *fixture) lastNotice() FailureInfo {
	f.notifyMu.Lock()
	defer f.notifyMu.Unlock()
	return f.notices[len(f.notices)-1]
}

func baseConfig() Config {
	cfg := DefaultConfig()
	cfg.Remote.Type = RemoteWebDAV
	cfg.Remote.WebDAV.URL = "https://dav.example.com/root"
	cfg.Remote.WebDAV.Directory = "/mote-backups"
	cfg.Remote.WebDAV.Username = "alice"
	cfg.Remote.WebDAV.Password = "webdav-secret"
	return cfg
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// waitIdle waits until the current backup job has fully finished and the
// snapshot satisfies cond. Intermediate phases such as pruning/upload may
// already carry a success flag, so tests must not assert final state while
// Running is still true.
func waitIdle(t *testing.T, what string, m *Manager, cond func(StateView) bool) {
	t.Helper()
	waitFor(t, what, func() bool {
		snap := m.Snapshot()
		return !snap.State.Running && cond(snap.State)
	})
}

func localFiles(t *testing.T, dir string) ([]FileInfo, []string) {
	t.Helper()
	files, err := ListLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var all []string
	for _, e := range entries {
		all = append(all, e.Name())
	}
	return files, all
}

func TestSchedulerDueRunsAndPersists(t *testing.T) {
	t0 := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	f := newFixture(t, t0)
	m := f.newManager()
	cfg := baseConfig()
	cfg.Enabled = true
	cfg.Frequency = FrequencyInterval
	cfg.IntervalHours = 1
	if _, err := m.SaveConfig(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	snap := m.Snapshot()
	if snap.State.NextRunAt != t0.Add(time.Hour).Unix() {
		t.Fatalf("saved next run = %d, want %d", snap.State.NextRunAt, t0.Add(time.Hour).Unix())
	}
	if snap.Config.Remote.WebDAV.Password != "" || !snap.Config.Remote.WebDAV.PasswordSet {
		t.Fatalf("snapshot did not mask webdav password: %+v", snap.Config.Remote.WebDAV)
	}
	m.Start()
	time.Sleep(35 * time.Millisecond)
	if f.backupCalls.Load() != 0 {
		t.Fatal("saving settings or starting before due time must not run a backup")
	}
	dueTime := t0.Add(time.Hour + 2*time.Second)
	f.setNow(dueTime)
	waitIdle(t, "scheduled backup", m, func(st StateView) bool { return st.LastBackupResult == "success" && st.LastUploadResult == "success" })
	files, _ := m.ListLocal()
	if len(files) != 1 || files[0].Name != BackupName(dueTime) {
		t.Fatalf("files = %+v", files)
	}
	snap = m.Snapshot()
	if snap.State.LastUploadResult != "success" || snap.State.NextRunAt != dueTime.Add(time.Hour).Unix() {
		t.Fatalf("state after run = %+v", snap.State)
	}
	var persisted State
	if err := json.Unmarshal([]byte(f.store.Setting(StateKey, "")), &persisted); err != nil || persisted.LastBackupResult != "success" {
		t.Fatalf("state not persisted: %+v %v", persisted, err)
	}
	// A fresh manager restores the persisted config/state (secrets masked).
	m2 := f.newManager()
	snap2 := m2.Snapshot()
	if snap2.State.LastBackupResult != "success" || snap2.Config.Remote.WebDAV.Password != "" {
		t.Fatalf("restored snapshot = %+v", snap2)
	}
	if !snap2.Config.Remote.WebDAV.PasswordSet {
		t.Fatal("restored snapshot lost password_set flag")
	}
}

func TestStartupCatchUpRunsOnlyOnce(t *testing.T) {
	t0 := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	f := newFixture(t, t0)
	cfg := baseConfig()
	cfg.Enabled = true
	cfg.Frequency = FrequencyInterval
	cfg.IntervalHours = 1
	cfg.Remote.Type = RemoteOff
	normalized, err := NormalizeConfig(cfg, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	rawCfg, _ := json.Marshal(normalized)
	rawState, _ := json.Marshal(State{NextRunAt: t0.Add(-3 * time.Hour).Unix()})
	f.store.values[ConfigKey] = string(rawCfg)
	f.store.values[StateKey] = string(rawState)
	m := f.newManager()
	m.Start()
	waitIdle(t, "catch-up run", m, func(st StateView) bool { return st.LastBackupResult == "success" })
	time.Sleep(40 * time.Millisecond)
	files, _ := m.ListLocal()
	if len(files) != 1 {
		t.Fatalf("missed periods should catch up once, got %d files (%+v)", len(files), files)
	}
	if f.backupCalls.Load() != 1 {
		t.Fatalf("backup calls = %d, want 1", f.backupCalls.Load())
	}
	if next := m.Snapshot().State.NextRunAt; next != t0.Add(time.Hour).Unix() {
		t.Fatalf("next run after catch-up = %d, want %d", next, t0.Add(time.Hour).Unix())
	}
}

func TestDailySaveNotImmediateAndManualKeepsSchedule(t *testing.T) {
	sh, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 12, 16, 3, 0, 30, 0, sh)
	f := newFixture(t, t0)
	m := f.newManager()
	cfg := baseConfig()
	cfg.Enabled = true
	cfg.Frequency = FrequencyDaily
	cfg.DailyTime = "03:00"
	if _, err := m.SaveConfig(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	wantNext := time.Date(2026, 12, 17, 3, 0, 0, 0, sh).Unix()
	if got := m.Snapshot().State.NextRunAt; got != wantNext {
		t.Fatalf("next run = %d, want %d", got, wantNext)
	}
	m.Start()
	time.Sleep(35 * time.Millisecond)
	if f.backupCalls.Load() != 0 {
		t.Fatal("daily save at/after target time ran immediately")
	}
	if err := m.RunManual(); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, "manual backup", m, func(st StateView) bool { return st.LastBackupResult == "success" })
	if got := m.Snapshot().State.NextRunAt; got != wantNext {
		t.Fatalf("manual changed next run: %d, want %d", got, wantNext)
	}

	// Manual backup also works while automatic backup is disabled.
	f2 := newFixture(t, t0)
	m2 := f2.newManager()
	m2.Start()
	if err := m2.RunManual(); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, "manual disabled backup", m2, func(st StateView) bool { return st.LastBackupResult == "success" && st.LastUploadResult == "skipped" })
	snap := m2.Snapshot()
	if snap.State.NextRunAt != 0 || snap.State.LastUploadResult != "skipped" {
		t.Fatalf("disabled manual state = %+v", snap.State)
	}
}

func TestManualSingleTaskAndCloseCancels(t *testing.T) {
	t0 := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	f := newFixture(t, t0)
	started := make(chan struct{})
	release := make(chan struct{})
	f.backupFn = func(ctx context.Context, w io.Writer) error {
		f.backupCalls.Add(1)
		close(started)
		select {
		case <-release:
			_, err := io.WriteString(w, "zip-content")
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	m := f.newManager()
	if err := m.RunManual(); err != nil {
		t.Fatal(err)
	}
	<-started
	if err := m.RunManual(); !errors.Is(err, ErrBusy) {
		t.Fatalf("second manual run = %v, want ErrBusy", err)
	}
	close(release)
	waitIdle(t, "manual finish", m, func(st StateView) bool { return st.LastBackupResult == "success" })
	if f.backupCalls.Load() != 1 {
		t.Fatalf("backup calls = %d", f.backupCalls.Load())
	}

	// Close cancels an in-flight job and removes the partial file.
	f2 := newFixture(t, t0)
	started2 := make(chan struct{})
	f2.backupFn = func(ctx context.Context, w io.Writer) error {
		_, _ = io.WriteString(w, "partial")
		close(started2)
		<-ctx.Done()
		return ctx.Err()
	}
	m2 := NewManager(ManagerOptions{
		Store: f2.store, Meta: func() Meta { return Meta{DataDir: f2.dir, Timezone: "Asia/Shanghai"} },
		Backup: f2.backupFn, Now: f2.now, Tick: 5 * time.Millisecond, JobTimeout: 5 * time.Second,
	})
	m2.Start()
	if err := m2.RunManual(); err != nil {
		t.Fatal(err)
	}
	<-started2
	done := make(chan struct{})
	go func() { m2.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not cancel and wait for job")
	}
	m2.Close() // idempotent
	files, all := localFiles(t, filepath.Join(f2.dir, "backups"))
	if len(files) != 0 || len(all) != 0 {
		t.Fatalf("cancelled backup left files: files=%v all=%v", files, all)
	}
}

func TestPendingRestoreBlocksManualAndScheduled(t *testing.T) {
	t0 := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	f := newFixture(t, t0)
	marker := filepath.Join(f.dir, "restore-pending.json")
	writeFile(t, marker, `{"format":"mote-backup","version":1,"database":"sqlite","stage":".restore-123"}`)
	m := f.newManager()
	if err := m.RunManual(); !errors.Is(err, ErrRestorePending) {
		t.Fatalf("manual with pending restore = %v", err)
	}
	if snap := m.Snapshot(); snap.State.LastErrorPhase != "restore_pending" || !strings.Contains(snap.State.LastError, "恢复") {
		t.Fatalf("pending state = %+v", snap.State)
	}

	f2 := newFixture(t, t0)
	cfg := baseConfig()
	cfg.Enabled = true
	cfg.Frequency = FrequencyInterval
	cfg.IntervalHours = 2
	cfg.Remote.Type = RemoteOff
	normalized, _ := NormalizeConfig(cfg, DefaultConfig())
	rawCfg, _ := json.Marshal(normalized)
	rawState, _ := json.Marshal(State{NextRunAt: t0.Add(-time.Minute).Unix()})
	f2.store.values[ConfigKey] = string(rawCfg)
	f2.store.values[StateKey] = string(rawState)
	writeFile(t, filepath.Join(f2.dir, "restore-pending.json"), `{"format":"mote-backup","version":1,"database":"sqlite","stage":".restore-123"}`)
	m2 := f2.newManager()
	m2.Start()
	waitFor(t, "pending skip", func() bool { return m2.Snapshot().State.LastErrorPhase == "restore_pending" })
	snap := m2.Snapshot()
	if snap.State.NextRunAt != t0.Add(2*time.Hour).Unix() {
		t.Fatalf("next run after skip = %d, want %d", snap.State.NextRunAt, t0.Add(2*time.Hour).Unix())
	}
	if f2.backupCalls.Load() != 0 {
		t.Fatal("scheduled backup ran despite pending restore")
	}
	if _, err := os.Stat(filepath.Join(f2.dir, "backups")); !os.IsNotExist(err) {
		t.Fatal("backup directory was created despite pending restore")
	}
}

func TestUploadRetryAndRetentionIndependence(t *testing.T) {
	t0 := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	f := newFixture(t, t0)
	f.retryDelays = []time.Duration{time.Minute, 5 * time.Minute}
	f.remote.uploadErrs = []error{errors.New("first"), errors.New("second"), nil}
	f.remote.listNames = []string{
		"mote-backup-20261215-030405Z.zip",
		"mote-backup-20261214-030405Z.zip",
		"mote-backup-20261213-030405Z.zip",
		"notes.txt",
	}
	backupsDir := filepath.Join(f.dir, "backups")
	if err := os.MkdirAll(backupsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"mote-backup-20261215-030405Z.zip",
		"mote-backup-20261214-030405Z.zip",
		"mote-backup-20261213-030405Z.zip",
	} {
		writeFile(t, filepath.Join(backupsDir, name), name)
	}
	writeFile(t, filepath.Join(backupsDir, "notes.txt"), "keep me")

	m := f.newManager()
	cfg := baseConfig()
	cfg.Enabled = true
	cfg.Keep = 2
	if _, err := m.SaveConfig(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	nextBefore := m.Snapshot().State.NextRunAt
	if err := m.RunManual(); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, "retry upload success", m, func(st StateView) bool { return st.LastUploadResult == "success" })
	snap := m.Snapshot()
	if snap.State.LastBackupResult != "success" || snap.State.LastError != "" || snap.State.CleanupWarning != "" {
		t.Fatalf("state = %+v", snap.State)
	}
	if snap.State.NextRunAt != nextBefore {
		t.Fatalf("manual run changed next run: %d -> %d", nextBefore, snap.State.NextRunAt)
	}
	if f.backupCalls.Load() != 1 || f.remote.uploadCalls != 3 {
		t.Fatalf("backup calls=%d upload calls=%d, want 1 and 3", f.backupCalls.Load(), f.remote.uploadCalls)
	}
	for _, name := range f.remote.uploadNames {
		if name != snap.State.LastBackupFile {
			t.Fatalf("retry uploaded different file names: %v", f.remote.uploadNames)
		}
	}
	f.retryMu.Lock()
	if len(f.retryWaits) != 2 || f.retryWaits[0] != time.Minute || f.retryWaits[1] != 5*time.Minute {
		t.Fatalf("retry waits = %v", f.retryWaits)
	}
	f.retryMu.Unlock()
	files, all := localFiles(t, backupsDir)
	if len(files) != 2 || files[0].Name != snap.State.LastBackupFile || files[1].Name != "mote-backup-20261215-030405Z.zip" {
		t.Fatalf("local retention files = %+v", files)
	}
	foundNotes := false
	for _, name := range all {
		if name == "notes.txt" {
			foundNotes = true
		}
	}
	if !foundNotes {
		t.Fatal("unmanaged local file deleted")
	}
	f.remote.mu.Lock()
	deleted := append([]string(nil), f.remote.deleteCalls...)
	f.remote.mu.Unlock()
	if len(deleted) != 2 || deleted[0] != "mote-backup-20261214-030405Z.zip" || deleted[1] != "mote-backup-20261213-030405Z.zip" {
		t.Fatalf("remote deletions = %v", deleted)
	}
	foundRemoteNotes := false
	for _, name := range f.remote.listNames {
		if name == "notes.txt" {
			foundRemoteNotes = true
		}
	}
	if !foundRemoteNotes {
		t.Fatal("unmanaged remote file deleted")
	}
}

func TestUploadFinalFailureNotifiesOnceAndKeepsLocal(t *testing.T) {
	t0 := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	f := newFixture(t, t0)
	f.retryDelays = []time.Duration{time.Second, time.Minute}
	f.notifierErr = errors.New("notify channel down")
	f.remote.uploadErrs = []error{
		errors.New("upload failed password webdav-secret"),
		errors.New("upload failed password webdav-secret"),
		errors.New("upload failed password webdav-secret"),
	}
	f.remote.listNames = []string{"mote-backup-20200101-000000Z.zip"}
	backupsDir := filepath.Join(f.dir, "backups")
	_ = os.MkdirAll(backupsDir, 0o700)
	writeFile(t, filepath.Join(backupsDir, "mote-backup-20200101-000000Z.zip"), "old")

	m := f.newManager()
	cfg := baseConfig()
	cfg.Enabled = true
	cfg.Keep = 1
	cfg.NotifyOnFailure = true
	if _, err := m.SaveConfig(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	nextBefore := m.Snapshot().State.NextRunAt
	if err := m.RunManual(); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, "final upload failure", m, func(st StateView) bool { return st.LastUploadResult == "failed" })
	time.Sleep(30 * time.Millisecond)
	snap := m.Snapshot()
	st := snap.State
	if st.LastBackupResult != "success" || st.LastUploadResult != "failed" || st.LastErrorPhase != "upload" {
		t.Fatalf("failure state = %+v", st)
	}
	if strings.Contains(st.LastError, "webdav-secret") || strings.Contains(st.LastUploadError, "webdav-secret") {
		t.Fatalf("secret leaked into state: %+v", st)
	}
	if st.NextRunAt != nextBefore {
		t.Fatal("failed manual upload changed next run")
	}
	if f.remote.uploadCalls != 3 || f.remote.listCalls != 0 || len(f.remote.deleteCalls) != 0 {
		t.Fatalf("upload calls=%d list calls=%d deletes=%v", f.remote.uploadCalls, f.remote.listCalls, f.remote.deleteCalls)
	}
	files, _ := localFiles(t, backupsDir)
	if len(files) != 1 || files[0].Name != st.LastBackupFile {
		t.Fatalf("local backup not retained or local prune skipped: %+v", files)
	}
	if f.noticeCount() != 1 {
		t.Fatalf("notifications = %d, want 1", f.noticeCount())
	}
	notice := f.lastNotice()
	if notice.Phase != "upload" || notice.RemoteType != RemoteWebDAV || notice.File != st.LastBackupFile || notice.SiteTitle != "Mote Test" {
		t.Fatalf("notice = %+v", notice)
	}
	if notice.Err == nil || strings.Contains(notice.Err.Error(), "webdav-secret") {
		t.Fatalf("notice error leaked secret or nil: %v", notice.Err)
	}
	// Notification failure does not change the recorded job result.
	if st.LastError == "" {
		t.Fatal("expected visible last error")
	}
}

func TestScheduledBackupFailureSkipsUploadAndNotifies(t *testing.T) {
	t0 := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	f := newFixture(t, t0)
	f.backupFn = func(_ context.Context, w io.Writer) error {
		f.backupCalls.Add(1)
		_, _ = io.WriteString(w, "partial-bytes")
		return errors.New("disk full")
	}
	backupsDir := filepath.Join(f.dir, "backups")
	_ = os.MkdirAll(backupsDir, 0o700)
	for _, name := range []string{
		"mote-backup-20261215-030405Z.zip",
		"mote-backup-20261214-030405Z.zip",
	} {
		writeFile(t, filepath.Join(backupsDir, name), "old")
	}
	cfg := baseConfig()
	cfg.Enabled = true
	cfg.Frequency = FrequencyInterval
	cfg.IntervalHours = 1
	cfg.Keep = 1
	cfg.NotifyOnFailure = true
	normalized, err := NormalizeConfig(cfg, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	rawCfg, _ := json.Marshal(normalized)
	rawState, _ := json.Marshal(State{NextRunAt: t0.Add(-time.Second).Unix()})
	f.store.values[ConfigKey] = string(rawCfg)
	f.store.values[StateKey] = string(rawState)
	m := f.newManager()
	m.Start()
	waitIdle(t, "scheduled failure", m, func(st StateView) bool { return st.LastBackupResult == "failed" })
	time.Sleep(30 * time.Millisecond)
	st := m.Snapshot().State
	if st.LastUploadResult != "skipped" || st.LastErrorPhase != "backup" || !strings.Contains(st.LastError, "disk full") {
		t.Fatalf("state = %+v", st)
	}
	if st.NextRunAt != t0.Add(time.Hour).Unix() {
		t.Fatalf("next run after scheduled failure = %d, want %d", st.NextRunAt, t0.Add(time.Hour).Unix())
	}
	files, all := localFiles(t, backupsDir)
	if len(files) != 2 {
		t.Fatalf("failed backup/prune changed old files: %+v", files)
	}
	for _, name := range all {
		if strings.HasSuffix(name, ".partial") || strings.HasPrefix(name, "mote-backup-20261216") {
			t.Fatalf("failed backup left temp/formal file: %s", name)
		}
	}
	if f.backupCalls.Load() != 1 || f.remote.uploadCalls != 0 || f.remote.listCalls != 0 {
		t.Fatalf("calls backup=%d upload=%d list=%d", f.backupCalls.Load(), f.remote.uploadCalls, f.remote.listCalls)
	}
	if f.noticeCount() != 1 {
		t.Fatalf("notifications = %d, want 1", f.noticeCount())
	}
	if n := f.lastNotice(); n.Phase != "backup" || n.RemoteType != "" {
		t.Fatalf("notice = %+v", n)
	}
}

func TestKeepZeroDisablesAllPruning(t *testing.T) {
	t0 := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	f := newFixture(t, t0)
	f.remote.listNames = []string{"mote-backup-20261214-030405Z.zip"}
	backupsDir := filepath.Join(f.dir, "backups")
	_ = os.MkdirAll(backupsDir, 0o700)
	writeFile(t, filepath.Join(backupsDir, "mote-backup-20261215-030405Z.zip"), "old")
	m := f.newManager()
	cfg := baseConfig()
	cfg.Keep = 0
	cfg.Enabled = false
	if _, err := m.SaveConfig(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	if err := m.RunManual(); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, "keep0 success", m, func(st StateView) bool { return st.LastUploadResult == "success" })
	files, _ := localFiles(t, backupsDir)
	if len(files) != 2 {
		t.Fatalf("keep=0 local files = %+v", files)
	}
	if f.remote.listCalls != 0 || len(f.remote.deleteCalls) != 0 {
		t.Fatalf("keep=0 touched remote cleanup: list=%d dels=%v", f.remote.listCalls, f.remote.deleteCalls)
	}
}

func TestRemotePruneFailureIsOnlyWarning(t *testing.T) {
	t0 := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	f := newFixture(t, t0)
	f.remote.listErr = errors.New("list unavailable")
	m := f.newManager()
	cfg := baseConfig()
	cfg.Keep = 2
	if _, err := m.SaveConfig(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	if err := m.RunManual(); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, "upload success with cleanup warning", m, func(st StateView) bool { return st.LastUploadResult == "success" && st.CleanupWarning != "" })
	st := m.Snapshot().State
	if st.LastUploadResult != "success" || st.LastError != "" || !strings.Contains(st.CleanupWarning, "读取远程备份列表失败") {
		t.Fatalf("cleanup warning state = %+v", st)
	}
}

func TestConfigValidationAndTestConnection(t *testing.T) {
	t0 := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	f := newFixture(t, t0)
	m := f.newManager()
	cfg := baseConfig()
	cfg.Keep = 3
	if _, err := m.SaveConfig(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	if raw := f.store.Setting(ConfigKey, ""); !strings.Contains(raw, "webdav-secret") {
		t.Fatal("secret should be persisted in settings storage")
	}
	if pub := m.Snapshot().Config; pub.Remote.WebDAV.Password != "" || !pub.Remote.WebDAV.PasswordSet {
		t.Fatalf("public snapshot leaked password: %+v", pub.Remote.WebDAV)
	}
	writesBefore := f.store.writesCount()

	// Invalid save leaves config/state untouched.
	bad := baseConfig()
	bad.Keep = 101
	if _, err := m.SaveConfig(context.Background(), bad); err == nil {
		t.Fatal("expected validation error")
	}
	if got := m.Snapshot().Config.Keep; got != 3 {
		t.Fatalf("config changed after failed save: keep=%d", got)
	}

	// Test current form values, reusing the stored password when blank.
	form := baseConfig()
	form.Frequency = FrequencyDaily
	form.DailyTime = "04:30"
	form.Remote.WebDAV.URL = "https://new.example.com/dav"
	form.Remote.WebDAV.Directory = "/backups"
	form.Remote.WebDAV.Username = "bob"
	form.Remote.WebDAV.Password = ""
	f.factoryErr = errors.New("factory rejected webdav-secret")
	err := m.TestConnection(context.Background(), form)
	if err == nil || !strings.Contains(err.Error(), "factory rejected") {
		t.Fatalf("factory test error = %v", err)
	}
	if strings.Contains(err.Error(), "webdav-secret") {
		t.Fatalf("factory error leaked stored secret: %v", err)
	}
	f.factoryMu.Lock()
	f.factoryErr = nil
	calls := append([]RemoteConfig(nil), f.factoryCfgs...)
	f.factoryMu.Unlock()
	if len(calls) != 1 || calls[0].WebDAV.URL != "https://new.example.com/dav" || calls[0].WebDAV.Password != "webdav-secret" {
		t.Fatalf("test connection factory config = %+v", calls)
	}
	if snap := m.Snapshot().Config; snap.Remote.WebDAV.URL != "https://dav.example.com/root" || snap.Frequency != FrequencyInterval || snap.Keep != 3 {
		t.Fatalf("test connection persisted form values: %+v", snap)
	}
	if f.store.writesCount() != writesBefore {
		t.Fatal("test connection wrote settings")
	}

	// A form password overrides for the test only; errors are sanitized.
	form.Remote.WebDAV.Password = "new-form-secret"
	f.remote.testErr = errors.New("bad credentials new-form-secret")
	err = m.TestConnection(context.Background(), form)
	if err == nil || !strings.Contains(err.Error(), "bad credentials") || strings.Contains(err.Error(), "new-form-secret") {
		t.Fatalf("test connection error = %v", err)
	}
	if f.remote.testCalls != 1 {
		t.Fatalf("remote test calls = %d", f.remote.testCalls)
	}
	off := baseConfig()
	off.Remote.Type = RemoteOff
	if err := m.TestConnection(context.Background(), off); err == nil || !strings.Contains(err.Error(), "尚未启用远程存储") {
		t.Fatalf("off remote test = %v", err)
	}
	if f.store.writesCount() != writesBefore || m.Snapshot().Config.Remote.WebDAV.URL != "https://dav.example.com/root" {
		t.Fatal("test connection mutated saved config")
	}
}

func TestRedactionHelpers(t *testing.T) {
	if got := RedactURL("https://user:pass@dav.example.com/path?token=abc"); strings.Contains(got, "pass") || strings.Contains(got, "abc") {
		t.Fatalf("RedactURL leaked credentials: %s", got)
	}
	if got := SanitizeString("failed https://u:p@host/x?token=secret with key top-secret", "top-secret"); strings.Contains(got, "top-secret") || strings.Contains(got, "u:p@") || strings.Contains(got, "token=secret") {
		t.Fatalf("SanitizeString leaked secrets: %s", got)
	}
	if warn := PruneLocal(filepath.Join(t.TempDir(), "missing"), 2); warn != "" {
		t.Fatalf("missing dir prune should be a no-op: %q", warn)
	}
	// Ensure errors.Is works for sentinel errors used by handlers.
	if !errors.Is(ErrRestorePending, ErrRestorePending) {
		t.Fatal("unreachable")
	}
}

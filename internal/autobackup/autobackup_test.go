package autobackup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSchedulingRules(t *testing.T) {
	sh, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	daily := Config{Enabled: true, Frequency: FrequencyDaily, DailyTime: "03:00"}
	now := time.Date(2026, 12, 16, 3, 0, 30, 0, sh)
	got := daily.NextRun(now, sh)
	want := time.Date(2026, 12, 17, 3, 0, 0, 0, sh)
	if !got.Equal(want) {
		t.Fatalf("daily after run = %v, want %v (must not schedule every minute)", got, want)
	}
	now = time.Date(2026, 12, 16, 2, 59, 50, 0, sh)
	if got := daily.NextRun(now, sh); !got.Equal(time.Date(2026, 12, 16, 3, 0, 0, 0, sh)) {
		t.Fatalf("daily before time = %v", got)
	}
	if got := daily.NextRunAfter(want.Add(time.Second), sh, want); !got.Equal(time.Date(2026, 12, 18, 3, 0, 0, 0, sh)) {
		t.Fatalf("daily next after due = %v", got)
	}

	weekly := Config{Enabled: true, Frequency: FrequencyWeekly, WeeklyDay: 1, WeeklyTime: "02:30"}
	now = time.Date(2026, 12, 16, 12, 0, 0, 0, sh) // Wednesday
	got = weekly.NextRun(now, sh)
	want = time.Date(2026, 12, 21, 2, 30, 0, 0, sh) // Monday
	if !got.Equal(want) {
		t.Fatalf("weekly = %v, want %v", got, want)
	}

	interval := Config{Enabled: true, Frequency: FrequencyInterval, IntervalHours: 6}
	now = time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	if got := interval.NextRun(now, sh); !got.Equal(now.Add(6 * time.Hour)) {
		t.Fatalf("interval = %v", got)
	}
	if got := (Config{}).NextRun(now, sh); !got.IsZero() {
		t.Fatalf("disabled NextRun = %v", got)
	}
}

func TestSchedulingDST(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	// Spring forward: 02:30 does not exist; first valid instant after it is 03:00.
	spring := Config{Enabled: true, Frequency: FrequencyDaily, DailyTime: "02:30"}
	now := time.Date(2026, 3, 8, 0, 0, 0, 0, ny)
	got := spring.NextRun(now, ny)
	want := time.Date(2026, 3, 8, 3, 0, 0, 0, ny)
	if !got.Equal(want) {
		t.Fatalf("spring gap = %v, want %v", got, want)
	}

	// Fall back: 01:30 occurs twice, but a repeated wall-clock time must not
	// run twice. NextRun picks the first occurrence and NextRunAfter advances
	// to the next day after that scheduled occurrence.
	fall := Config{Enabled: true, Frequency: FrequencyDaily, DailyTime: "01:30"}
	now = time.Date(2026, 11, 1, 0, 0, 0, 0, ny)
	first := fall.NextRun(now, ny)
	wantFirst := time.Date(2026, 11, 1, 1, 30, 0, 0, ny)
	if !first.Equal(wantFirst) || first.Format("-0700") != "-0400" {
		t.Fatalf("fall first occurrence = %v, want %v EDT", first, wantFirst)
	}
	next := fall.NextRunAfter(first.Add(time.Minute), ny, first)
	wantNext := time.Date(2026, 11, 2, 1, 30, 0, 0, ny)
	if !next.Equal(wantNext) {
		t.Fatalf("fall repeated run = %v, want next day %v", next, wantNext)
	}
}

func TestDefaultConfigAndValidation(t *testing.T) {
	def := DefaultConfig()
	if def.Enabled || def.Frequency != FrequencyInterval || def.IntervalHours != 24 || def.Keep != 7 ||
		def.Remote.Type != RemoteOff || def.NotifyOnFailure || def.DailyTime != "03:00" ||
		def.WeeklyDay != 7 || def.WeeklyTime != "03:00" || def.Remote.WebDAV.Directory != "/mote-backups" ||
		def.Remote.S3.Region != "us-east-1" || def.Remote.S3.Prefix != "mote-backups/" || !def.S3PathStyle() {
		t.Fatalf("unexpected defaults: %+v", def)
	}

	valid := func() Config {
		c := DefaultConfig()
		c.Remote.Type = RemoteWebDAV
		c.Remote.WebDAV.URL = "https://dav.example.com/root"
		c.Remote.WebDAV.Username = "alice"
		c.Remote.WebDAV.Password = "webdav-secret"
		c.Remote.S3.Endpoint = "https://s3.example.com"
		c.Remote.S3.Bucket = "my-bucket"
		c.Remote.S3.AccessKey = "access-key"
		c.Remote.S3.SecretKey = "s3-secret"
		return c
	}
	cur := valid()
	for _, tc := range []struct {
		name string
		edit func(*Config)
	}{
		{"keep negative", func(c *Config) { c.Keep = -1 }},
		{"keep too high", func(c *Config) { c.Keep = MaxKeep + 1 }},
		{"interval zero", func(c *Config) { c.Frequency = FrequencyInterval; c.IntervalHours = 0 }},
		{"interval high", func(c *Config) { c.Frequency = FrequencyInterval; c.IntervalHours = 169 }},
		{"daily bad", func(c *Config) { c.Frequency = FrequencyDaily; c.DailyTime = "24:00" }},
		{"weekly day", func(c *Config) { c.Frequency = FrequencyWeekly; c.WeeklyDay = 0 }},
		{"bad frequency", func(c *Config) { c.Frequency = "monthly" }},
		{"bad remote", func(c *Config) { c.Remote.Type = "ftp" }},
		{"webdav scheme", func(c *Config) { c.Remote.WebDAV.URL = "ftp://dav.example.com" }},
		{"webdav userinfo", func(c *Config) { c.Remote.WebDAV.URL = "https://u:p@dav.example.com" }},
		{"webdav relative", func(c *Config) { c.Remote.WebDAV.Directory = "backups" }},
		{"webdav dotdot", func(c *Config) { c.Remote.WebDAV.Directory = "/a/../b" }},
		{"s3 endpoint", func(c *Config) { c.Remote.Type = RemoteS3; c.Remote.S3.Endpoint = "" }},
		{"s3 bucket", func(c *Config) { c.Remote.Type = RemoteS3; c.Remote.S3.Bucket = "bad/bucket" }},
		{"s3 access", func(c *Config) { c.Remote.Type = RemoteS3; c.Remote.S3.AccessKey = "" }},
		{"s3 prefix", func(c *Config) { c.Remote.Type = RemoteS3; c.Remote.S3.Prefix = "a/../b" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := valid()
			tc.edit(&c)
			if _, err := NormalizeConfig(c, cur); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}

	c := valid()
	c.Keep = 0
	c.Frequency = FrequencyDaily
	c.DailyTime = "7:05"
	c.Remote.WebDAV.Directory = "/backups/2026/"
	got, err := NormalizeConfig(c, cur)
	if err != nil {
		t.Fatalf("valid normalize: %v", err)
	}
	if got.Keep != 0 || got.DailyTime != "7:05" || got.Remote.WebDAV.Directory != "/backups/2026" {
		t.Fatalf("normalized = %+v", got)
	}
	if got.Remote.WebDAV.Password != "webdav-secret" || got.Remote.S3.SecretKey != "s3-secret" {
		t.Fatal("secrets were not carried over when blank")
	}
	c.Remote.Type = RemoteS3
	c.Remote.S3.Prefix = "/logs//mote/"
	c.Remote.S3.SecretKey = ""
	c.Remote.S3.SessionToken = ""
	got, err = NormalizeConfig(c, cur)
	if err != nil {
		t.Fatalf("s3 normalize: %v", err)
	}
	if got.Remote.S3.Prefix != "logs/mote/" || got.Remote.S3.SecretKey != "s3-secret" {
		t.Fatalf("s3 normalized = %+v", got.Remote.S3)
	}
	pub := got.Public()
	if pub.Remote.S3.SecretKey != "" || !pub.Remote.S3.SecretKeySet || pub.Remote.WebDAV.Password != "" || !pub.Remote.WebDAV.PasswordSet {
		t.Fatalf("public config leaked secrets or missed flags: %+v", pub)
	}

	// http endpoints are allowed (UI warns separately).
	httpCfg := valid()
	httpCfg.Remote.WebDAV.URL = "http://dav.example.com"
	if _, err := NormalizeConfig(httpCfg, cur); err != nil {
		t.Fatalf("http webdav should be allowed: %v", err)
	}
}

func TestLocalNamesListingAndPruning(t *testing.T) {
	ts := time.Date(2026, 12, 16, 3, 4, 5, 0, time.UTC)
	if got := BackupName(ts); got != "mote-backup-20261216-030405Z.zip" {
		t.Fatalf("BackupName = %q", got)
	}
	if ManagedName("mote-backup-20261216-030405Z-1.zip") || !ManagedName("mote-backup-20261216-030405Z-2.zip") {
		t.Fatal("ManagedName suffix handling is wrong")
	}
	for _, bad := range []string{"", "../mote-backup-20261216-030405Z.zip", "mote-backup-20261316-030405Z.zip", "notes.txt", ".partial"} {
		if ManagedName(bad) {
			t.Fatalf("ManagedName(%q) = true", bad)
		}
	}

	dir := t.TempDir()
	first, err := NextBackupName(dir, ts)
	if err != nil || first != "mote-backup-20261216-030405Z.zip" {
		t.Fatalf("first name = %q, %v", first, err)
	}
	writeFile(t, filepath.Join(dir, first), "1")
	second, err := NextBackupName(dir, ts)
	if err != nil || second != "mote-backup-20261216-030405Z-2.zip" {
		t.Fatalf("second name = %q, %v", second, err)
	}
	writeFile(t, filepath.Join(dir, second), "2")
	third, err := NextBackupName(dir, ts)
	if err != nil || third != "mote-backup-20261216-030405Z-3.zip" {
		t.Fatalf("third name = %q, %v", third, err)
	}

	writeFile(t, filepath.Join(dir, "mote-backup-20261215-030405Z.zip"), "old")
	writeFile(t, filepath.Join(dir, "mote-backup-20261214-030405Z.zip"), "older")
	writeFile(t, filepath.Join(dir, "notes.txt"), "keep me")
	files, err := ListLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 4 || files[0].Name != "mote-backup-20261216-030405Z-2.zip" || files[1].Name != "mote-backup-20261216-030405Z.zip" {
		t.Fatalf("ListLocal order = %+v", files)
	}

	if warn := PruneLocal(dir, 0); warn != "" {
		t.Fatalf("keep=0 warning: %s", warn)
	}
	if _, err := os.Stat(filepath.Join(dir, "mote-backup-20261214-030405Z.zip")); err != nil {
		t.Fatal("keep=0 deleted a file")
	}
	if warn := PruneLocal(dir, 2); warn != "" {
		t.Fatalf("prune warning: %s", warn)
	}
	files, _ = ListLocal(dir)
	if len(files) != 2 {
		t.Fatalf("after prune files = %+v", files)
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.txt")); err != nil {
		t.Fatal("unmanaged file was deleted")
	}
	if warn := PruneLocal(filepath.Join(dir, "notes.txt"), 2); !strings.Contains(warn, "读取本地备份列表失败") {
		t.Fatalf("unexpected read warning: %q", warn)
	}
}

type fakePruneRemote struct {
	names   []string
	listErr error
	delErr  map[string]error
	deleted []string
	listN   int
}

func (f *fakePruneRemote) Upload(context.Context, string, string) error { return nil }
func (f *fakePruneRemote) Test(context.Context) error                   { return nil }
func (f *fakePruneRemote) ListBackups(context.Context) ([]string, error) {
	f.listN++
	return f.names, f.listErr
}
func (f *fakePruneRemote) DeleteBackup(_ context.Context, name string) error {
	if err := f.delErr[name]; err != nil {
		return err
	}
	f.deleted = append(f.deleted, name)
	return nil
}

func TestPruneRemoteManagedOnly(t *testing.T) {
	rem := &fakePruneRemote{names: []string{
		"mote-backup-20261216-030405Z.zip",
		"mote-backup-20261215-030405Z.zip",
		"mote-backup-20261214-030405Z.zip",
		"mote-backup-20261215-030405Z.zip", // duplicate
		"notes.txt",
		"mote-backup-20261213-030405Z.zip.bak",
	}}
	if warn := PruneRemote(context.Background(), rem, 0); warn != "" || rem.listN != 0 {
		t.Fatalf("keep=0 should not list: %q, %d", warn, rem.listN)
	}
	if warn := PruneRemote(context.Background(), rem, 2); warn != "" {
		t.Fatalf("prune remote warning: %s", warn)
	}
	if len(rem.deleted) != 1 || rem.deleted[0] != "mote-backup-20261214-030405Z.zip" {
		t.Fatalf("deleted = %v", rem.deleted)
	}
	rem = &fakePruneRemote{names: []string{"mote-backup-20261216-030405Z.zip"}, listErr: errors.New("list boom")}
	if warn := PruneRemote(context.Background(), rem, 1); !strings.Contains(warn, "读取远程备份列表失败") {
		t.Fatalf("list warning = %q", warn)
	}
	rem = &fakePruneRemote{
		names:  []string{"mote-backup-20261216-030405Z.zip", "mote-backup-20261215-030405Z.zip"},
		delErr: map[string]error{"mote-backup-20261215-030405Z.zip": errors.New("delete boom")},
	}
	if warn := PruneRemote(context.Background(), rem, 1); !strings.Contains(warn, "删除远程旧备份失败") {
		t.Fatalf("delete warning = %q", warn)
	}
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

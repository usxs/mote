package autobackup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var backupNameRe = regexp.MustCompile(`^mote-backup-(\d{4})(\d{2})(\d{2})-(\d{2})(\d{2})(\d{2})Z(?:-(\d+))?\.zip$`)

// FileInfo describes a local automatic backup archive.
type FileInfo struct {
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	CreatedAt int64  `json:"created_at"`
}

// BackupName formats the UTC backup filename for t.
func BackupName(t time.Time) string {
	return "mote-backup-" + t.UTC().Format("20060102-150405") + "Z.zip"
}

// ManagedName reports whether name is exactly an automatic backup filename.
func ManagedName(name string) bool {
	if name == "" || strings.ContainsAny(name, `/\`) || strings.HasPrefix(name, ".") {
		return false
	}
	_, _, ok := parseManagedName(name)
	return ok
}

func parseManagedName(name string) (time.Time, int, bool) {
	m := backupNameRe.FindStringSubmatch(name)
	if m == nil {
		return time.Time{}, 0, false
	}
	ts, err := time.Parse("20060102150405", m[1]+m[2]+m[3]+m[4]+m[5]+m[6])
	if err != nil {
		return time.Time{}, 0, false
	}
	suffix := 1
	if m[7] != "" {
		n, err := strconv.Atoi(m[7])
		if err != nil || n < 2 {
			return time.Time{}, 0, false
		}
		suffix = n
	}
	return ts.UTC(), suffix, true
}

// NextBackupName picks the first free collision-safe filename for t.
func NextBackupName(dir string, t time.Time) (string, error) {
	base := strings.TrimSuffix(BackupName(t), ".zip")
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	existing := make(map[string]struct{}, len(entries))
	for _, e := range entries {
		existing[e.Name()] = struct{}{}
	}
	for suffix := 1; suffix < 100000; suffix++ {
		name := base + ".zip"
		if suffix >= 2 {
			name = fmt.Sprintf("%s-%d.zip", base, suffix)
		}
		if _, ok := existing[name]; !ok {
			return name, nil
		}
	}
	return "", errors.New("无法生成备份文件名")
}

// ListLocal lists managed local backups, newest first.
func ListLocal(dir string) ([]FileInfo, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []FileInfo{}, nil
	}
	if err != nil {
		return nil, err
	}
	files := make([]FileInfo, 0, len(entries))
	for _, e := range entries {
		name := e.Name()
		if !ManagedName(name) {
			continue
		}
		info, err := e.Info()
		if err != nil || info.IsDir() {
			continue
		}
		files = append(files, FileInfo{
			Name:      name,
			Size:      info.Size(),
			CreatedAt: info.ModTime().Unix(),
		})
	}
	sortNewestFirst(files)
	return files, nil
}

func sortNewestFirst(files []FileInfo) {
	sort.SliceStable(files, func(i, j int) bool {
		ti, si, oki := parseManagedName(files[i].Name)
		tj, sj, okj := parseManagedName(files[j].Name)
		if oki && okj {
			if !ti.Equal(tj) {
				return ti.After(tj)
			}
			if si != sj {
				return si > sj
			}
		}
		return files[i].Name > files[j].Name
	})
}

// PruneLocal deletes managed backups beyond keep (0 disables pruning). It is
// best-effort and returns a cleanup warning instead of failing the backup.
func PruneLocal(dir string, keep int) string {
	return PruneLocalExcept(dir, keep, "")
}

// PruneLocalExcept is PruneLocal but never deletes exclude (the backup that
// was just created), even if its timestamp sorts older after a clock rollback.
func PruneLocalExcept(dir string, keep int, exclude string) string {
	if keep <= 0 {
		return ""
	}
	files, err := ListLocal(dir)
	if err != nil {
		return "读取本地备份列表失败：" + err.Error()
	}
	targets := pruneTargets(files, keep, exclude)
	if len(targets) == 0 {
		return ""
	}
	var failures []string
	for _, name := range targets {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			failures = append(failures, name)
		}
	}
	if len(failures) > 0 {
		return "删除本地旧备份失败：" + strings.Join(failures, "、")
	}
	return ""
}

func pruneTargets(files []FileInfo, keep int, exclude string) []string {
	if keep <= 0 {
		return nil
	}
	others := make([]FileInfo, 0, len(files))
	for _, f := range files {
		if exclude != "" && f.Name == exclude {
			continue
		}
		others = append(others, f)
	}
	allowedOthers := keep
	if exclude != "" {
		allowedOthers = keep - 1
	}
	if allowedOthers < 0 {
		allowedOthers = 0
	}
	if len(others) <= allowedOthers {
		return nil
	}
	targets := make([]string, 0, len(others)-allowedOthers)
	for _, f := range others[allowedOthers:] {
		targets = append(targets, f.Name)
	}
	return targets
}

// Remote is a single configured remote backup target.
type Remote interface {
	Upload(ctx context.Context, localPath, name string) error
	ListBackups(ctx context.Context) ([]string, error)
	DeleteBackup(ctx context.Context, name string) error
	Test(ctx context.Context) error
}

// RemoteFactory builds a Remote from a normalized configuration.
type RemoteFactory func(cfg RemoteConfig) (Remote, error)

// PruneRemote deletes managed remote backups beyond keep. List or delete
// failures only produce a cleanup warning, never an upload failure.
func PruneRemote(ctx context.Context, remote Remote, keep int) string {
	return PruneRemoteExcept(ctx, remote, keep, "")
}

func PruneRemoteExcept(ctx context.Context, remote Remote, keep int, exclude string) string {
	if keep <= 0 {
		return ""
	}
	names, err := remote.ListBackups(ctx)
	if err != nil {
		return "读取远程备份列表失败：" + err.Error()
	}
	seen := make(map[string]struct{}, len(names))
	files := make([]FileInfo, 0, len(names))
	for _, name := range names {
		if !ManagedName(name) {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		files = append(files, FileInfo{Name: name})
	}
	sortNewestFirst(files)
	targets := pruneTargets(files, keep, exclude)
	var failures []string
	for _, name := range targets {
		if err := remote.DeleteBackup(ctx, name); err != nil {
			failures = append(failures, name)
		}
	}
	if len(failures) > 0 {
		return "删除远程旧备份失败：" + strings.Join(failures, "、")
	}
	return ""
}

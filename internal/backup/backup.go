// Package backup creates portable Mote backups and applies an uploaded backup
// on the next process start.
//
// An archive contains a manifest, the database (a consistent SQLite snapshot or
// a MySQL SQL dump) and the uploads directory. Runtime configuration such as
// config.json, the listen address and database credentials is deliberately not
// included: restoring on another host must not copy over its deployment
// settings.
package backup

import (
	"archive/zip"
	"bufio"
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	_ "modernc.org/sqlite"
)

const (
	// Format identifies Mote backup archives.
	Format = "mote-backup"
	// Version is the current archive format version.
	Version = 1

	// MaxUploadBytes is the largest uploaded archive accepted by the admin API.
	MaxUploadBytes int64 = 8 << 30
	// maxExtractBytes limits the uncompressed archive size.
	maxExtractBytes int64 = 16 << 30
	maxArchiveFiles       = 200000

	markerName = "restore-pending.json"
	stageName  = ".restore"
)

// stageMu serializes uploads so two requests cannot swap stages under each
// other or clean up a stage that is still being assembled.
var stageMu sync.Mutex

// Database identifies the database connection used for backup and restore.
type Database struct {
	Driver string
	DSN    string
}

// Env is the runtime environment needed to create or restore a backup. It
// deliberately carries plain values instead of config.Config so this package
// stays independent from application configuration and HTTP layers.
type Env struct {
	DataDir    string
	UploadsDir string
	SQLiteFile string
	Database   Database
}

// Manifest is stored as manifest.json inside the archive.
type Manifest struct {
	Format     string    `json:"format"`
	Version    int       `json:"version"`
	AppVersion string    `json:"app_version,omitempty"`
	Database   string    `json:"database"`
	CreatedAt  time.Time `json:"created_at"`
}

// Info describes a completed backup.
type Info struct {
	Database   string    `json:"database"`
	AppVersion string    `json:"app_version,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	Bytes      int64     `json:"bytes"`
}

// State is persisted in restore-pending.json and consumed at startup.
type State struct {
	Format     string    `json:"format"`
	Version    int       `json:"version"`
	Database   string    `json:"database"`
	AppVersion string    `json:"app_version,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	Stage      string    `json:"stage"`
}

// Result describes an applied restore.
type Result struct {
	Database      string
	AppVersion    string
	CreatedAt     time.Time
	PreRestoreDir string
}

type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

func driverName(env Env) string {
	driver := strings.ToLower(strings.TrimSpace(env.Database.Driver))
	if driver == "" {
		return "sqlite"
	}
	return driver
}

// Create writes a complete backup archive to w. The database handle must belong
// to env's database and be healthy.
func Create(ctx context.Context, env Env, db *sql.DB, appVersion string, w io.Writer) (*Info, error) {
	driver := driverName(env)
	if driver != "sqlite" && driver != "mysql" {
		return nil, fmt.Errorf("unsupported database driver %q", driver)
	}
	now := time.Now().UTC().Truncate(time.Second)
	manifest := Manifest{
		Format:     Format,
		Version:    Version,
		AppVersion: appVersion,
		Database:   driver,
		CreatedAt:  now,
	}
	cw := &countingWriter{w: w}
	zw := zip.NewWriter(cw)
	closeWithError := func(err error) error {
		if cerr := zw.Close(); cerr != nil && err == nil {
			err = cerr
		}
		return err
	}

	if err := writeJSON(zw, "manifest.json", manifest, now); err != nil {
		return nil, closeWithError(err)
	}

	switch driver {
	case "sqlite":
		snapshotDir, err := os.MkdirTemp("", "mote-snapshot-*")
		if err != nil {
			return nil, closeWithError(err)
		}
		defer os.RemoveAll(snapshotDir)
		snapshotPath := filepath.Join(snapshotDir, "mote.db")
		if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, snapshotPath); err != nil {
			return nil, closeWithError(fmt.Errorf("snapshot sqlite database: %w", err))
		}
		if err := appendFile(zw, "db/mote.db", snapshotPath, now); err != nil {
			return nil, closeWithError(err)
		}
	case "mysql":
		entry, err := zw.CreateHeader(&zip.FileHeader{
			Name:     "db/dump.sql",
			Method:   zip.Deflate,
			Modified: now,
		})
		if err != nil {
			return nil, closeWithError(err)
		}
		bw := bufio.NewWriter(entry)
		if err := dumpMySQL(ctx, db, bw); err != nil {
			return nil, closeWithError(err)
		}
		if err := bw.Flush(); err != nil {
			return nil, closeWithError(err)
		}
	}

	if err := appendUploads(ctx, zw, env.UploadsDir, now); err != nil {
		return nil, closeWithError(err)
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return &Info{Database: driver, AppVersion: appVersion, CreatedAt: now, Bytes: cw.n}, nil
}

func writeJSON(zw *zip.Writer, name string, value any, modified time.Time) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	entry, err := zw.CreateHeader(&zip.FileHeader{
		Name:     name,
		Method:   zip.Deflate,
		Modified: modified,
	})
	if err != nil {
		return err
	}
	_, err = entry.Write(data)
	return err
}

func appendFile(zw *zip.Writer, name, source string, modified time.Time) error {
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	header.Name = name
	header.Method = zip.Deflate
	header.Modified = modified
	entry, err := zw.CreateHeader(header)
	if err != nil {
		return err
	}
	f, err := os.Open(source)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(entry, f)
	return err
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (c contextReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

func appendUploads(ctx context.Context, zw *zip.Writer, root string, modified time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := os.Stat(root); errors.Is(err, os.ErrNotExist) {
		return writeDirEntry(zw, "uploads/", modified)
	} else if err != nil {
		return err
	}
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if p == root {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		name := "uploads/" + filepath.ToSlash(rel)
		if d.Type()&fs.ModeSymlink != 0 {
			// Never follow symlinks out of the uploads directory.
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if d.IsDir() {
			return writeDirEntry(zw, name+"/", info.ModTime())
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = name
		header.Method = zip.Deflate
		entry, err := zw.CreateHeader(header)
		if err != nil {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(entry, contextReader{ctx: ctx, r: f})
		return err
	})
}

func writeDirEntry(zw *zip.Writer, name string, modified time.Time) error {
	_, err := zw.CreateHeader(&zip.FileHeader{
		Name:     name,
		Method:   zip.Store,
		Modified: modified,
	})
	return err
}

// Stage validates an uploaded archive and extracts it into the data directory.
// The restore is committed only after the service restarts, so a corrupted or
// partial upload never touches the live database.
func Stage(ctx context.Context, env Env, archivePath string) (*State, error) {
	stageMu.Lock()
	defer stageMu.Unlock()
	driver := driverName(env)
	if driver != "sqlite" && driver != "mysql" {
		return nil, fmt.Errorf("unsupported database driver %q", driver)
	}
	if err := os.MkdirAll(env.DataDir, 0o755); err != nil {
		return nil, err
	}
	tmpStage := filepath.Join(env.DataDir, stageName+"-upload")
	_ = os.RemoveAll(tmpStage)
	if err := os.MkdirAll(tmpStage, 0o700); err != nil {
		return nil, err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(tmpStage)
		}
	}()

	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return nil, fmt.Errorf("打开压缩包失败: %w", err)
	}
	defer zr.Close()
	if len(zr.File) > maxArchiveFiles {
		return nil, fmt.Errorf("压缩包文件数量过多")
	}

	seen := make(map[string]bool, len(zr.File))
	var total int64
	for _, f := range zr.File {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name, err := safeArchiveName(f.Name)
		if err != nil {
			return nil, err
		}
		if err := checkArchivePath(name); err != nil {
			return nil, err
		}
		if seen[name] {
			return nil, fmt.Errorf("压缩包包含重复路径: %s", name)
		}
		seen[name] = true
		if f.FileInfo().Mode()&fs.ModeSymlink != 0 {
			return nil, fmt.Errorf("压缩包不支持符号链接: %s", name)
		}
		dst := filepath.Join(tmpStage, filepath.FromSlash(name))
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return nil, err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, err
		}
		mode := fs.FileMode(0o644)
		if name == "manifest.json" || strings.HasPrefix(name, "db/") {
			mode = 0o600
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
		if err != nil {
			_ = rc.Close()
			return nil, err
		}
		remaining := maxExtractBytes - total
		if remaining <= 0 {
			_ = out.Close()
			_ = rc.Close()
			return nil, fmt.Errorf("压缩包解压后过大")
		}
		n, copyErr := io.Copy(out, contextReader{ctx: ctx, r: io.LimitReader(rc, remaining+1)})
		closeErr := out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return nil, copyErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
		if n > remaining {
			return nil, fmt.Errorf("压缩包解压后过大")
		}
		total += n
	}

	manifestData, err := os.ReadFile(filepath.Join(tmpStage, "manifest.json"))
	if err != nil {
		return nil, fmt.Errorf("备份清单缺失: %w", err)
	}
	var manifest Manifest
	if err := json.Unmarshal(manifestData, &manifest); err != nil {
		return nil, fmt.Errorf("备份清单格式错误: %w", err)
	}
	if manifest.Format != Format || manifest.Version != Version {
		return nil, fmt.Errorf("不支持的备份格式或版本")
	}
	if manifest.Database != driver {
		return nil, fmt.Errorf("备份来自 %s 数据库，当前实例使用 %s，不能直接恢复", manifest.Database, driver)
	}
	if manifest.CreatedAt.IsZero() {
		return nil, fmt.Errorf("备份清单缺少创建时间")
	}
	switch driver {
	case "sqlite":
		if err := validateSQLite(ctx, filepath.Join(tmpStage, "db", "mote.db")); err != nil {
			return nil, err
		}
	case "mysql":
		if err := validateMySQLDump(filepath.Join(tmpStage, "db", "dump.sql")); err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(filepath.Join(tmpStage, "uploads"), 0o755); err != nil {
		return nil, err
	}

	// Use a unique stage directory and switch the marker atomically. A failed
	// upload or marker write therefore leaves a previously staged restore
	// untouched.
	finalStage := filepath.Join(env.DataDir, fmt.Sprintf("%s-%d", stageName, time.Now().UnixNano()))
	if err := os.Rename(tmpStage, finalStage); err != nil {
		return nil, err
	}
	state := &State{
		Format:     Format,
		Version:    Version,
		Database:   manifest.Database,
		AppVersion: manifest.AppVersion,
		CreatedAt:  manifest.CreatedAt,
		Stage:      filepath.Base(finalStage),
	}
	if err := writeMarker(env.DataDir, state); err != nil {
		_ = os.RemoveAll(finalStage)
		return nil, err
	}
	cleanup = false
	removeStaleStages(env.DataDir, state.Stage)
	return state, nil
}

func safeArchiveName(name string) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	if strings.ContainsRune(name, '\x00') {
		return "", fmt.Errorf("压缩包包含非法文件名")
	}
	clean := path.Clean(name)
	if clean == "." || clean == "/" || path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("压缩包包含非法路径: %s", name)
	}
	return clean, nil
}

func checkArchivePath(name string) error {
	switch {
	case name == "manifest.json":
		return nil
	case name == "db/mote.db" || name == "db/dump.sql":
		return nil
	case name == "uploads" || strings.HasPrefix(name, "uploads/"):
		return nil
	default:
		return fmt.Errorf("压缩包包含未知路径: %s", name)
	}
}

func validateSQLite(ctx context.Context, file string) error {
	f, err := os.Open(file)
	if err != nil {
		return fmt.Errorf("备份中缺少 SQLite 数据库: %w", err)
	}
	finfo, statErr := f.Stat()
	header := make([]byte, 16)
	if _, err := io.ReadFull(f, header); err != nil {
		_ = f.Close()
		return fmt.Errorf("SQLite 数据库文件无效: %w", err)
	}
	_ = f.Close()
	if string(header) != "SQLite format 3\x00" {
		return fmt.Errorf("SQLite 数据库文件无效")
	}

	// Opening the uploaded database before the restart catches truncated or
	// corrupted archives while the live site is still running.
	p := filepath.ToSlash(file)
	if runtime.GOOS == "windows" && !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	dsn := (&url.URL{Scheme: "file", Path: p, RawQuery: "mode=ro"}).String()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("无法校验 SQLite 数据库: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	// Large databases on slow disks can legitimately need more than 30s for
	// quick_check; scale the budget with file size while keeping a floor/cap.
	timeout := 30 * time.Second
	if statErr == nil && finfo != nil {
		mb := finfo.Size() / (1 << 20)
		if mb > 0 {
			if extra := time.Duration(mb) * time.Second; timeout+extra < 10*time.Minute {
				timeout += extra
			} else {
				timeout = 10 * time.Minute
			}
		}
	}
	checkCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var check string
	if err := db.QueryRowContext(checkCtx, "PRAGMA quick_check").Scan(&check); err != nil {
		return fmt.Errorf("SQLite 完整性检查失败: %w", err)
	}
	if !strings.EqualFold(strings.TrimSpace(check), "ok") {
		return fmt.Errorf("SQLite 数据库损坏: %s", check)
	}
	var tables int
	if err := db.QueryRowContext(checkCtx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name IN ('admins', 'settings')`).Scan(&tables); err != nil {
		return fmt.Errorf("读取 SQLite 数据表失败: %w", err)
	}
	if tables < 2 {
		return fmt.Errorf("备份中的数据库不是有效的 Mote 数据库")
	}
	return nil
}

func validateMySQLDump(file string) error {
	f, err := os.Open(file)
	if err != nil {
		return fmt.Errorf("备份中缺少 MySQL 数据: %w", err)
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64<<10), 8<<20)
	header, complete, hasAdmins, hasSettings := false, false, false, false
	for scanner.Scan() {
		line := scanner.Text()
		if !header && strings.Contains(line, "Mote MySQL backup") {
			header = true
		}
		if strings.Contains(line, "Mote MySQL backup complete") {
			complete = true
		}
		if strings.Contains(line, "CREATE TABLE") {
			if strings.Contains(line, "`admins`") {
				hasAdmins = true
			}
			if strings.Contains(line, "`settings`") {
				hasSettings = true
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if !header {
		return fmt.Errorf("MySQL 备份文件无效")
	}
	if !complete {
		return fmt.Errorf("MySQL 备份文件不完整或被截断")
	}
	if !hasAdmins || !hasSettings {
		return fmt.Errorf("MySQL 备份缺少 Mote 核心数据表")
	}
	return nil
}

func writeMarker(dataDir string, state *State) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	marker := filepath.Join(dataDir, markerName)
	tmp := marker + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, marker)
}

// Pending returns the restore waiting for the next restart, if any.
func Pending(dataDir string) (*State, error) {
	data, err := os.ReadFile(filepath.Join(dataDir, markerName))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("解析待恢复标记失败: %w", err)
	}
	if state.Format != Format || state.Version != Version {
		return nil, fmt.Errorf("待恢复标记格式不受支持")
	}
	if !validStageName(state.Stage) {
		return nil, fmt.Errorf("待恢复暂存目录无效")
	}
	return &state, nil
}

func validStageName(name string) bool {
	if name == stageName {
		return true // compatibility with the first format revision
	}
	if !strings.HasPrefix(name, stageName+"-") || filepath.Base(name) != name {
		return false
	}
	suffix := strings.TrimPrefix(name, stageName+"-")
	if suffix == "" {
		return false
	}
	for _, c := range suffix {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func removeStaleStages(dataDir, current string) {
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if name == current {
			continue
		}
		if name != stageName && !strings.HasPrefix(name, stageName+"-") {
			continue
		}
		_ = os.RemoveAll(filepath.Join(dataDir, name))
	}
}

// ApplyPending replaces the live database and uploads with the staged backup.
// It must run before the store is opened and before the HTTP server starts.
func ApplyPending(ctx context.Context, env Env) (*Result, error) {
	state, err := Pending(env.DataDir)
	if err != nil {
		return nil, err
	}
	if state == nil {
		return nil, nil
	}
	driver := driverName(env)
	if state.Database != driver {
		return nil, fmt.Errorf("待恢复备份来自 %s 数据库，当前实例使用 %s", state.Database, driver)
	}
	stageDir := filepath.Join(env.DataDir, state.Stage)
	if info, err := os.Stat(stageDir); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("恢复暂存目录不存在，请重新上传备份")
	}
	preDir, err := os.MkdirTemp(env.DataDir, ".pre-restore-")
	if err != nil {
		return nil, fmt.Errorf("创建恢复前备份目录失败: %w", err)
	}
	result := &Result{
		Database:      state.Database,
		AppVersion:    state.AppVersion,
		CreatedAt:     state.CreatedAt,
		PreRestoreDir: preDir,
	}

	switch driver {
	case "sqlite":
		if err := applySQLite(env, stageDir, preDir); err != nil {
			return nil, err
		}
	case "mysql":
		if err := applyMySQL(ctx, env, stageDir, preDir); err != nil {
			return nil, err
		}
	}
	if err := applyUploads(env, stageDir, preDir); err != nil {
		// Keep the database consistent with the still-live uploads: if uploads
		// cannot be switched, restore the previous database before returning.
		var rollbackErr error
		switch driver {
		case "sqlite":
			rollbackErr = restoreSQLiteFromPreDir(env, preDir)
		case "mysql":
			rollbackErr = restoreMySQLDump(ctx, env.Database, filepath.Join(preDir, "mysql.sql"))
		}
		if rollbackErr != nil {
			return nil, fmt.Errorf("恢复上传目录失败: %w；数据库回滚也失败: %v", err, rollbackErr)
		}
		return nil, fmt.Errorf("恢复上传目录失败，已回滚数据库: %w", err)
	}
	if err := os.Remove(filepath.Join(env.DataDir, markerName)); err != nil {
		return nil, fmt.Errorf("恢复完成但移除待恢复标记失败: %w", err)
	}
	_ = os.RemoveAll(stageDir)
	return result, nil
}

func sqliteTargetPath(env Env) (string, error) {
	target := env.SQLiteFile
	if !filepath.IsAbs(target) {
		abs, err := filepath.Abs(target)
		if err != nil {
			return "", err
		}
		target = abs
	}
	return target, nil
}

func restoreSQLiteFromPreDir(env Env, preDir string) error {
	target, err := sqliteTargetPath(env)
	if err != nil {
		return err
	}
	base := filepath.Base(target)
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		src := filepath.Join(preDir, base+suffix)
		if _, err := os.Stat(src); err == nil {
			if err := copyFile(src, target+suffix, 0o600); err != nil {
				return err
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		} else {
			_ = os.Remove(target + suffix)
		}
	}
	return nil
}

func applySQLite(env Env, stageDir, preDir string) error {
	target, err := sqliteTargetPath(env)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	base := filepath.Base(target)
	sidecars := []string{"", "-wal", "-shm", "-journal"}
	restoreOld := func() {
		for _, suffix := range sidecars {
			src := filepath.Join(preDir, base+suffix)
			if _, err := os.Stat(src); err == nil {
				_ = copyFile(src, target+suffix, 0o600)
			} else {
				_ = os.Remove(target + suffix)
			}
		}
	}
	for _, suffix := range sidecars {
		src := target + suffix
		if _, err := os.Stat(src); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return err
		}
		if err := copyFile(src, filepath.Join(preDir, base+suffix), 0o600); err != nil {
			return fmt.Errorf("备份当前 SQLite 文件失败: %w", err)
		}
	}
	for _, suffix := range sidecars[1:] {
		_ = os.Remove(target + suffix)
	}
	tmp := target + ".restore-tmp"
	_ = os.Remove(tmp)
	if err := copyFile(filepath.Join(stageDir, "db", "mote.db"), tmp, 0o600); err != nil {
		restoreOld()
		return err
	}
	if err := os.Rename(tmp, target); err != nil {
		// Windows cannot rename over an existing file. The old database files
		// are preserved in preDir, so replacing the target is safe.
		if removeErr := os.Remove(target); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			restoreOld()
			return err
		}
		if err := os.Rename(tmp, target); err != nil {
			restoreOld()
			return fmt.Errorf("替换 SQLite 数据库失败: %w", err)
		}
	}
	return nil
}

func applyMySQL(ctx context.Context, env Env, stageDir, preDir string) error {
	db, err := openMySQL(env.Database)
	if err != nil {
		return err
	}
	dumpFile, err := os.OpenFile(filepath.Join(preDir, "mysql.sql"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		_ = db.Close()
		return err
	}
	bw := bufio.NewWriter(dumpFile)
	dumpErr := dumpMySQL(ctx, db, bw)
	if dumpErr == nil {
		dumpErr = bw.Flush()
	}
	if closeErr := dumpFile.Close(); dumpErr == nil {
		dumpErr = closeErr
	}
	originalTables, listErr := listMySQLBaseTables(ctx, db)
	_ = db.Close()
	if dumpErr != nil {
		return fmt.Errorf("备份当前 MySQL 数据库失败: %w", dumpErr)
	}
	if listErr != nil {
		return fmt.Errorf("读取当前 MySQL 表列表失败: %w", listErr)
	}
	if err := restoreMySQLDump(ctx, env.Database, filepath.Join(stageDir, "db", "dump.sql")); err != nil {
		cleanupErr := dropExtraMySQLTables(ctx, env.Database, originalTables)
		rollbackErr := restoreMySQLDump(ctx, env.Database, filepath.Join(preDir, "mysql.sql"))
		if cleanupErr != nil {
			return fmt.Errorf("恢复 MySQL 失败: %w；清理新增表也失败: %v", err, cleanupErr)
		}
		if rollbackErr != nil {
			return fmt.Errorf("恢复 MySQL 失败: %w；回滚也失败: %v", err, rollbackErr)
		}
		return fmt.Errorf("恢复 MySQL 失败，已回滚: %w", err)
	}
	return nil
}

func listMySQLBaseTables(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SHOW FULL TABLES WHERE Table_type = 'BASE TABLE'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tables []string
	for rows.Next() {
		var name, tableType string
		if err := rows.Scan(&name, &tableType); err != nil {
			return nil, err
		}
		tables = append(tables, name)
	}
	return tables, rows.Err()
}

func dropExtraMySQLTables(ctx context.Context, cfg Database, keep []string) error {
	db, err := openMySQL(cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	current, err := listMySQLBaseTables(ctx, db)
	if err != nil {
		return err
	}
	keepSet := make(map[string]bool, len(keep))
	for _, name := range keep {
		keepSet[strings.ToLower(name)] = true
	}
	if _, err := db.ExecContext(ctx, `SET FOREIGN_KEY_CHECKS=0`); err != nil {
		return err
	}
	defer db.ExecContext(context.Background(), `SET FOREIGN_KEY_CHECKS=1`)
	for _, name := range current {
		if keepSet[strings.ToLower(name)] {
			continue
		}
		if _, err := db.ExecContext(ctx, `DROP TABLE IF EXISTS `+quoteIdent(name)); err != nil {
			return err
		}
	}
	return nil
}

func applyUploads(env Env, stageDir, preDir string) error {
	stageUploads := filepath.Join(stageDir, "uploads")
	if _, err := os.Stat(stageUploads); errors.Is(err, os.ErrNotExist) {
		// A previous attempt already moved the restored uploads into place.
		return nil
	} else if err != nil {
		return err
	}
	target := env.UploadsDir
	oldUploads := filepath.Join(preDir, "uploads")
	movedOld := false
	if _, err := os.Stat(target); err == nil {
		if err := os.Rename(target, oldUploads); err != nil {
			return fmt.Errorf("备份当前上传目录失败: %w", err)
		}
		movedOld = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		if movedOld {
			_ = os.Rename(oldUploads, target)
		}
		return err
	}
	if err := os.Rename(stageUploads, target); err != nil {
		if movedOld {
			_ = os.Rename(oldUploads, target)
		}
		return fmt.Errorf("恢复上传目录失败: %w", err)
	}
	return nil
}

func copyFile(src, dst string, mode fs.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// dumpMySQL writes a self-contained SQL dump. It reads from a repeatable-read
// transaction so every table belongs to the same snapshot.
func dumpMySQL(ctx context.Context, db *sql.DB, w io.Writer) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `SET SESSION TRANSACTION ISOLATION LEVEL REPEATABLE READ`); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, `START TRANSACTION READ ONLY`); err != nil {
		return err
	}
	defer conn.ExecContext(context.Background(), `ROLLBACK`)

	bw := bufio.NewWriter(w)
	write := func(s string) error {
		_, err := bw.WriteString(s)
		return err
	}
	if err := write("-- Mote MySQL backup\nSET NAMES utf8mb4;\nSET @OLD_SQL_MODE=@@SQL_MODE;\nSET SQL_MODE='';\nSET FOREIGN_KEY_CHECKS=0;\n"); err != nil {
		return err
	}
	rows, err := conn.QueryContext(ctx, `SHOW FULL TABLES WHERE Table_type = 'BASE TABLE'`)
	if err != nil {
		return err
	}
	var tables []string
	for rows.Next() {
		var name, tableType string
		if err := rows.Scan(&name, &tableType); err != nil {
			_ = rows.Close()
			return err
		}
		tables = append(tables, name)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()

	for _, table := range tables {
		var name, createSQL string
		if err := conn.QueryRowContext(ctx, `SHOW CREATE TABLE `+quoteIdent(table)).Scan(&name, &createSQL); err != nil {
			return fmt.Errorf("读取表结构 %s: %w", table, err)
		}
		if err := write("DROP TABLE IF EXISTS " + quoteIdent(table) + ";\n" + createSQL + ";\n"); err != nil {
			return err
		}
		dataRows, err := conn.QueryContext(ctx, `SELECT * FROM `+quoteIdent(table))
		if err != nil {
			return fmt.Errorf("读取表数据 %s: %w", table, err)
		}
		columns, err := dataRows.Columns()
		if err != nil {
			_ = dataRows.Close()
			return err
		}
		values := make([]any, len(columns))
		ptrs := make([]any, len(columns))
		for i := range values {
			ptrs[i] = &values[i]
		}
		prefix := "INSERT INTO " + quoteIdent(table) + " (" + quoteColumns(columns) + ") VALUES ("
		for dataRows.Next() {
			if err := dataRows.Scan(ptrs...); err != nil {
				_ = dataRows.Close()
				return err
			}
			if err := write(prefix); err != nil {
				_ = dataRows.Close()
				return err
			}
			for i, value := range values {
				if i > 0 {
					if err := write(", "); err != nil {
						_ = dataRows.Close()
						return err
					}
				}
				if err := writeMySQLValue(bw, value); err != nil {
					_ = dataRows.Close()
					return err
				}
			}
			if err := write(");\n"); err != nil {
				_ = dataRows.Close()
				return err
			}
		}
		if err := dataRows.Err(); err != nil {
			_ = dataRows.Close()
			return err
		}
		_ = dataRows.Close()
	}
	if err := write("SET FOREIGN_KEY_CHECKS=1;\nSET SQL_MODE=@OLD_SQL_MODE;\n-- Mote MySQL backup complete\n"); err != nil {
		return err
	}
	return bw.Flush()
}

func quoteIdent(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

func quoteColumns(columns []string) string {
	quoted := make([]string, len(columns))
	for i, column := range columns {
		quoted[i] = quoteIdent(column)
	}
	return strings.Join(quoted, ", ")
}

func writeMySQLValue(w io.Writer, value any) error {
	switch v := value.(type) {
	case nil:
		_, err := io.WriteString(w, "NULL")
		return err
	case []byte:
		return writeMySQLBytes(w, v)
	case string:
		return writeMySQLBytes(w, []byte(v))
	case int64:
		_, err := io.WriteString(w, strconv.FormatInt(v, 10))
		return err
	case float64:
		_, err := io.WriteString(w, strconv.FormatFloat(v, 'g', -1, 64))
		return err
	case bool:
		if v {
			_, err := io.WriteString(w, "1")
			return err
		}
		_, err := io.WriteString(w, "0")
		return err
	case time.Time:
		return writeMySQLBytes(w, []byte(v.Format("2006-01-02 15:04:05.999999")))
	default:
		return writeMySQLBytes(w, []byte(fmt.Sprint(v)))
	}
}

func writeMySQLBytes(w io.Writer, b []byte) error {
	if !utf8.Valid(b) {
		_, err := io.WriteString(w, "0x"+hex.EncodeToString(b))
		return err
	}
	var sb strings.Builder
	sb.Grow(len(b) + 2)
	sb.WriteByte('\'')
	for _, c := range b {
		switch c {
		case 0:
			sb.WriteString(`\0`)
		case '\n':
			sb.WriteString(`\n`)
		case '\r':
			sb.WriteString(`\r`)
		case '\\':
			sb.WriteString(`\\`)
		case '\'':
			sb.WriteString(`\'`)
		case '"':
			sb.WriteString(`\"`)
		case 0x1a:
			sb.WriteString(`\Z`)
		default:
			sb.WriteByte(c)
		}
	}
	sb.WriteByte('\'')
	_, err := io.WriteString(w, sb.String())
	return err
}

func openMySQL(cfg Database) (*sql.DB, error) {
	raw := strings.TrimSpace(cfg.DSN)
	if raw == "" {
		return nil, fmt.Errorf("mysql dsn is empty")
	}
	mc, err := mysql.ParseDSN(raw)
	if err != nil {
		return nil, fmt.Errorf("parse mysql dsn: %w", err)
	}
	if mc.Params == nil {
		mc.Params = map[string]string{}
	}
	if _, ok := mc.Params["charset"]; !ok {
		mc.Params["charset"] = "utf8mb4"
	}
	if mc.Collation == "" {
		mc.Collation = "utf8mb4_unicode_ci"
	}
	mc.ParseTime = false
	db, err := sql.Open("mysql", mc.FormatDSN())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	return db, nil
}

func restoreMySQLDump(ctx context.Context, cfg Database, file string) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	db, err := openMySQL(cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `SET FOREIGN_KEY_CHECKS=0`); err != nil {
		return err
	}
	defer conn.ExecContext(context.Background(), `SET FOREIGN_KEY_CHECKS=1`)
	return forEachSQLStatement(f, func(statement string) error {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("执行 SQL 失败: %w", err)
		}
		return nil
	})
}

// forEachSQLStatement splits a MySQL dump without breaking quoted semicolons.
func forEachSQLStatement(r io.Reader, fn func(string) error) error {
	br := bufio.NewReaderSize(r, 64<<10)
	var stmt strings.Builder
	var quote byte
	lineComment := false
	blockComment := false
	blockCommentKeep := false
	escaped := false
	for {
		c, err := br.ReadByte()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return err
		}
		if lineComment {
			if c == '\n' {
				lineComment = false
				stmt.WriteByte(c)
			}
			continue
		}
		if blockComment {
			if blockCommentKeep {
				stmt.WriteByte(c)
			}
			if c == '*' {
				if next, _ := br.Peek(1); len(next) == 1 && next[0] == '/' {
					_, _ = br.ReadByte()
					if blockCommentKeep {
						stmt.WriteByte('/')
					}
					blockComment = false
					blockCommentKeep = false
				}
			}
			continue
		}
		if quote != 0 {
			stmt.WriteByte(c)
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' && quote != '`' {
				escaped = true
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"', '`':
			quote = c
			stmt.WriteByte(c)
		case '#':
			lineComment = true
		case '-':
			next, _ := br.Peek(2)
			// MySQL only treats -- as a comment when the second dash is
			// followed by whitespace. Consume just the second dash here; the
			// whitespace is handled by lineComment so a comment ending in a
			// newline does not swallow the next statement.
			if len(next) == 2 && next[0] == '-' &&
				(next[1] == ' ' || next[1] == '\t' || next[1] == '\n' || next[1] == '\r') {
				_, _ = br.ReadByte()
				lineComment = true
				continue
			}
			stmt.WriteByte(c)
		case '/':
			next, _ := br.Peek(1)
			if len(next) == 1 && next[0] == '*' {
				_, _ = br.ReadByte()
				blockComment = true
				// MySQL version comments (/*!50100 ... */) carry table
				// options and partition definitions. Dropping them would
				// silently change restored schemas, so keep those intact.
				if next, _ := br.Peek(1); len(next) == 1 && next[0] == '!' {
					_, _ = br.ReadByte()
					blockCommentKeep = true
					stmt.WriteString("/*!")
				} else {
					// A comment separates tokens as whitespace does.
					stmt.WriteByte(' ')
				}
				continue
			}
			stmt.WriteByte(c)
		case ';':
			if text := strings.TrimSpace(stmt.String()); text != "" {
				if err := fn(text); err != nil {
					return err
				}
			}
			stmt.Reset()
		default:
			stmt.WriteByte(c)
		}
	}
	if text := strings.TrimSpace(stmt.String()); text != "" {
		if err := fn(text); err != nil {
			return err
		}
	}
	return nil
}

// Package config loads and persists the small amount of state needed before and
// around the database: where data lives, which database to use, and how far the
// first-run wizard has progressed.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Setup stages, in order. "done" means the instance is initialized.
const (
	StageSite     = "site"
	StageDatabase = "database"
	StageAdmin    = "admin"
	StageTheme    = "theme"
	StageDone     = "done"
)

// DefaultAdminPath is the default mount point of the admin console.
const DefaultAdminPath = "/admin"

// reservedAdminPaths are route prefixes owned by the server. The console must
// not shadow them.
var reservedAdminPaths = []string{
	"/api",
	"/media",
	"/setup",
	"/assets",
	"/static",
	"/search",
	"/healthz",
	"/feed.xml",
	"/rss.xml",
	"/sitemap",
	"/sitemap.xml",
	"/robots.txt",
	"/.well-known",
	"/post",
	"/posts",
	"/article",
	"/articles",
	"/page",
	"/pages",
	"/tag",
	"/tags",
	"/category",
	"/categories",
	"/archive",
	"/moments",
	"/nav",
	"/login",
	"/logout",
	"/register",
	"/signin",
	"/signup",
	"/home",
	"/index",
	"/settings",
	"/uploads",
	"/favicon.ico",
	"/docs",
}

// NormalizeAdminPath validates and canonicalizes an admin console mount path.
// It adds a leading slash, removes trailing slashes, rejects root and path
// traversal, and refuses to shadow core server routes.
func NormalizeAdminPath(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return DefaultAdminPath, nil
	}
	if !strings.HasPrefix(value, "/") {
		value = "/" + value
	}
	value = strings.TrimRight(value, "/")
	if value == "" {
		return "", errors.New("admin path must not be the root path")
	}
	if len(value) > 128 {
		return "", fmt.Errorf("admin path %q is too long", value)
	}
	if strings.Contains(value, "//") {
		return "", fmt.Errorf("admin path %q must not contain //", value)
	}
	if strings.Contains(value, "..") {
		return "", fmt.Errorf("admin path %q must not contain ..", value)
	}
	if strings.ContainsAny(value, "?#\\") {
		return "", fmt.Errorf("admin path %q contains an invalid character", value)
	}
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return "", fmt.Errorf("admin path %q contains a control character", value)
		}
		if r > 0x7f {
			return "", fmt.Errorf("admin path %q contains a non-ASCII character", value)
		}
	}
	for _, segment := range strings.Split(strings.TrimPrefix(value, "/"), "/") {
		if segment == "" || segment == "." || segment == ".." {
			return "", fmt.Errorf("admin path %q has an invalid segment", value)
		}
		for _, r := range segment {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
				(r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' || r == '~' {
				continue
			}
			return "", fmt.Errorf("admin path %q contains invalid character %q", value, r)
		}
	}
	lower := strings.ToLower(value)
	for _, reserved := range reservedAdminPaths {
		reserved = strings.ToLower(reserved)
		if lower == reserved || strings.HasPrefix(lower, reserved+"/") || strings.HasPrefix(reserved, lower+"/") {
			return "", fmt.Errorf("admin path %q conflicts with reserved route %q", value, reserved)
		}
	}
	return value, nil
}

// NormalizeRetiredAdminPaths validates and de-duplicates historical admin
// paths. Invalid entries are dropped so a hand-edited config cannot brick the
// server. Entries equal to the active path are removed.
func NormalizeRetiredAdminPaths(values []string, active string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, raw := range values {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		value, err := NormalizeAdminPath(raw)
		if err != nil || value == active {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

// Database describes the persistence backend. DSN is empty for the default
// SQLite database (DataDir/mote.db).
type Database struct {
	Driver string `json:"driver"`
	DSN    string `json:"dsn,omitempty"`
}

// SiteSetup is collected in step 1 of the wizard, before a database may exist.
type SiteSetup struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Logo        string `json:"logo"`
	SiteURL     string `json:"site_url,omitempty"`
	Language    string `json:"language,omitempty"`
}

// Config is stored as JSON in DataDir/config.json.
type Config struct {
	Listen            string     `json:"listen"`
	AdminPath         string     `json:"admin_path"`
	RetiredAdminPaths []string   `json:"retired_admin_paths,omitempty"`
	DataDir           string     `json:"data_dir"`
	Database          Database   `json:"database"`
	Initialized       bool       `json:"initialized"`
	SetupStage        string     `json:"setup_stage"`
	PendingSite       *SiteSetup `json:"pending_site,omitempty"`
	CreatedAt         int64      `json:"created_at"`
	UpdatedAt         int64      `json:"updated_at"`

	// Demo enables the public sample mode. It is runtime-only and only turns on
	// when MOTE_DEMO is explicitly truthy, so a normal or copied config can
	// never be restricted by accident.
	Demo bool `json:"-"`

	path         string
	adminPathEnv bool
}

// AdminPathLocked reports whether MOTE_ADMIN_PATH controls the mount path.
func (c *Config) AdminPathLocked() bool { return c != nil && c.adminPathEnv }

// Load reads config.json, creating an in-memory default on first run.
// MOTE_DATA_DIR, MOTE_LISTEN, MOTE_ADMIN_PATH, MOTE_DB_DRIVER and MOTE_DB_DSN
// take precedence.
func Load() (*Config, error) {
	return loadConfig("", true)
}

// LoadReadOnly reads configuration like Load without creating the data
// directory or writing configuration. A non-empty dataDirOverride takes
// precedence over MOTE_DATA_DIR. It is intended for offline CLI helpers such as
// "mote theme install" that must not disturb a running server's files.
func LoadReadOnly(dataDirOverride string) (*Config, error) {
	return loadConfig(dataDirOverride, false)
}

func loadConfig(dataDirOverride string, createDataDir bool) (*Config, error) {
	dataDir := strings.TrimSpace(dataDirOverride)
	if dataDir == "" {
		dataDir = strings.TrimSpace(os.Getenv("MOTE_DATA_DIR"))
	}
	if dataDir == "" {
		dataDir = "./data"
	}
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, fmt.Errorf("resolve data dir: %w", err)
	}
	if createDataDir {
		if err := os.MkdirAll(abs, 0o755); err != nil {
			return nil, fmt.Errorf("create data dir %s: %w", abs, err)
		}
	}

	cfg := &Config{
		Listen:     ":8787",
		AdminPath:  DefaultAdminPath,
		DataDir:    abs,
		Database:   Database{Driver: "sqlite"},
		SetupStage: StageSite,
		CreatedAt:  time.Now().Unix(),
		UpdatedAt:  time.Now().Unix(),
		path:       filepath.Join(abs, "config.json"),
	}

	raw, err := os.ReadFile(cfg.path)
	switch {
	case err == nil:
		if len(strings.TrimSpace(string(raw))) > 0 {
			if err := json.Unmarshal(raw, cfg); err != nil {
				return nil, fmt.Errorf("parse %s: %w", cfg.path, err)
			}
		}
	case errors.Is(err, os.ErrNotExist):
		// First run.
	default:
		return nil, fmt.Errorf("read %s: %w", cfg.path, err)
	}

	// The data directory is authoritative for this process; it must not be
	// silently inherited from a copied config file.
	cfg.DataDir = abs
	cfg.path = filepath.Join(abs, "config.json")
	if cfg.CreatedAt == 0 {
		cfg.CreatedAt = time.Now().Unix()
	}
	if cfg.UpdatedAt == 0 {
		cfg.UpdatedAt = cfg.CreatedAt
	}
	if cfg.Listen == "" {
		cfg.Listen = ":8787"
	}
	adminPath, err := NormalizeAdminPath(cfg.AdminPath)
	if err != nil {
		return nil, fmt.Errorf("invalid admin_path in %s: %w", cfg.path, err)
	}
	cfg.AdminPath = adminPath
	if cfg.Database.Driver == "" {
		cfg.Database.Driver = "sqlite"
	}
	cfg.Database.Driver = strings.ToLower(strings.TrimSpace(cfg.Database.Driver))
	if cfg.Database.Driver != "sqlite" && cfg.Database.Driver != "mysql" {
		return nil, fmt.Errorf("unsupported database driver %q (want sqlite or mysql)", cfg.Database.Driver)
	}
	if cfg.Initialized {
		cfg.SetupStage = StageDone
	}
	// Older releases had a separate "frontend" step after the administrator was
	// created. It only downloaded a static frontend bundle; the instance is
	// already usable, so finish the wizard during the upgrade.
	if cfg.SetupStage == "frontend" {
		cfg.Initialized = true
		cfg.SetupStage = StageDone
	}
	if cfg.SetupStage == "" {
		cfg.SetupStage = StageSite
	}

	if v := strings.TrimSpace(os.Getenv("MOTE_LISTEN")); v != "" {
		cfg.Listen = v
	}
	if v := strings.TrimSpace(os.Getenv("MOTE_ADMIN_PATH")); v != "" {
		adminPath, err := NormalizeAdminPath(v)
		if err != nil {
			return nil, fmt.Errorf("MOTE_ADMIN_PATH: %w", err)
		}
		cfg.AdminPath = adminPath
		cfg.adminPathEnv = true
	}
	cfg.RetiredAdminPaths = NormalizeRetiredAdminPaths(cfg.RetiredAdminPaths, cfg.AdminPath)
	if v := strings.TrimSpace(os.Getenv("MOTE_DB_DRIVER")); v != "" {
		v = strings.ToLower(v)
		if v != "sqlite" && v != "mysql" {
			return nil, fmt.Errorf("MOTE_DB_DRIVER=%q is not supported", v)
		}
		cfg.Database.Driver = v
	}
	if v, ok := os.LookupEnv("MOTE_DB_DSN"); ok {
		cfg.Database.DSN = strings.TrimSpace(v)
	}
	cfg.Demo = demoFromEnv()
	return cfg, nil
}

// demoFromEnv enables sample mode only for explicit truthy values. Unset,
// empty and false-like values all leave the instance in normal mode.
func demoFromEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("MOTE_DEMO"))) {
	case "1", "true", "on", "yes", "enabled":
		return true
	default:
		return false
	}
}

// Save writes config.json atomically with owner-only permissions.
func (c *Config) Save() error {
	c.UpdatedAt = time.Now().Unix()
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, c.path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// Path returns the absolute config.json path.
func (c *Config) Path() string { return c.path }

// UploadsDir is where user media is stored.
func (c *Config) UploadsDir() string { return filepath.Join(c.DataDir, "uploads") }

// ThemesDir is where external themes live. By convention it sits next to the
// executable so a downloaded theme can be dropped in beside the binary; when
// that location is not writable the data directory is used instead. The
// MOTE_THEMES_DIR environment variable always wins, which is useful for
// containers and for tests.
func (c *Config) ThemesDir() string {
	exe, err := os.Executable()
	if err != nil {
		exe = ""
	}
	return c.ThemesDirForExecutable(exe)
}

// ThemesDirForExecutable resolves the themes directory as if the binary lived
// at executable. An empty executable skips the binary-adjacent candidate.
// The lookup matches ThemesDir exactly: MOTE_THEMES_DIR, writable themes/ next
// to the binary, then the data directory fallback.
func (c *Config) ThemesDirForExecutable(executable string) string {
	if raw := strings.TrimSpace(os.Getenv("MOTE_THEMES_DIR")); raw != "" {
		if abs, err := filepath.Abs(raw); err == nil {
			return abs
		}
		return raw
	}
	if executable != "" {
		dir := filepath.Join(filepath.Dir(executable), "themes")
		if info, err := os.Stat(dir); err == nil {
			if info.IsDir() && dirWritable(dir) {
				return dir
			}
		} else if errors.Is(err, os.ErrNotExist) {
			if err := os.MkdirAll(dir, 0o755); err == nil && dirWritable(dir) {
				return dir
			}
		}
	}
	return filepath.Join(c.DataDir, "themes")
}

// dirWritable reports whether a directory exists and accepts new files. A
// read-only themes directory next to the binary is treated as unavailable so
// the writable data-dir fallback can take over.
func dirWritable(dir string) bool {
	f, err := os.CreateTemp(dir, ".mote-write-test-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

// ThemeSeedDirs returns the bundled theme source directories for this
// executable and its resolved themes directory. MOTE_THEMES_SEED_DIR may hold
// one path or a list separated by os.PathListSeparator; when set it overrides
// the default executable-adjacent locations.
func (c *Config) ThemeSeedDirs(executable string) []string {
	resolved := c.ThemesDirForExecutable(executable)
	return c.ThemeSeedDirsForTarget(executable, resolved)
}

// ThemeSeedDirsForTarget resolves seed sources against an already resolved
// destination. Sources equal to the destination are omitted so a bundled
// executable-adjacent themes/ directory never copies onto itself. Order:
// MOTE_THEMES_SEED_DIR, executable-adjacent themes-seed/, then
// executable-adjacent themes/ when it is not the destination itself.
func (c *Config) ThemeSeedDirsForTarget(executable, themesDir string) []string {
	if raw := strings.TrimSpace(os.Getenv("MOTE_THEMES_SEED_DIR")); raw != "" {
		var out []string
		for _, item := range filepath.SplitList(raw) {
			item = strings.TrimSpace(item)
			if item == "" {
				continue
			}
			if abs, err := filepath.Abs(item); err == nil {
				item = abs
			}
			out = append(out, item)
		}
		return out
	}
	if executable == "" {
		return nil
	}
	exeDir := filepath.Dir(executable)
	var out []string
	for _, candidate := range []string{
		filepath.Join(exeDir, "themes-seed"),
		filepath.Join(exeDir, "themes"),
	} {
		if sameConfigPath(candidate, themesDir) {
			continue
		}
		out = append(out, candidate)
	}
	return out
}

func sameConfigPath(a, b string) bool {
	if strings.TrimSpace(a) == "" || strings.TrimSpace(b) == "" {
		return false
	}
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	if errA == nil {
		a = filepath.Clean(absA)
	}
	if errB == nil {
		b = filepath.Clean(absB)
	}
	if a == b {
		return true
	}
	realA, errA := filepath.EvalSymlinks(a)
	realB, errB := filepath.EvalSymlinks(b)
	if errA == nil && errB == nil && filepath.Clean(realA) == filepath.Clean(realB) {
		return true
	}
	return false
}

// SQLitePath is the default database file used when DSN is empty.
func (c *Config) SQLitePath() string { return filepath.Join(c.DataDir, "mote.db") }

// SQLiteFile returns the database file actually opened by the SQLite driver.
// A DSN may point outside the data directory or use the file: URL form.
func (c *Config) SQLiteFile() string {
	dsn := strings.TrimSpace(c.Database.DSN)
	if dsn == "" {
		return c.SQLitePath()
	}
	if strings.HasPrefix(dsn, "file:") {
		if u, err := url.Parse(dsn); err == nil && u.Path != "" {
			return u.Path
		}
		dsn = strings.TrimPrefix(dsn, "file:")
	}
	if i := strings.IndexByte(dsn, '?'); i >= 0 {
		dsn = dsn[:i]
	}
	if dsn == "" {
		return c.SQLitePath()
	}
	return dsn
}

// DBSummary is safe for API responses (never includes credentials).
func (c *Config) DBSummary() map[string]any {
	summary := map[string]any{"driver": c.Database.Driver}
	switch c.Database.Driver {
	case "mysql":
		summary["database"] = mysqlDatabaseName(c.Database.DSN)
	case "sqlite":
		summary["database"] = filepath.Base(c.SQLiteFile())
	}
	return summary
}

func mysqlDatabaseName(dsn string) string {
	// DSN form: user:pass@tcp(host:port)/dbname?params
	slash := strings.LastIndex(dsn, "/")
	if slash < 0 || slash == len(dsn)-1 {
		return "mysql"
	}
	name := dsn[slash+1:]
	if q := strings.IndexByte(name, '?'); q >= 0 {
		name = name[:q]
	}
	if name == "" {
		return "mysql"
	}
	return name
}

// MarkInitialized advances the wizard to its terminal state.
func (c *Config) MarkInitialized() {
	c.Initialized = true
	c.SetupStage = StageDone
}

// Package theme discovers, installs and updates frontend themes stored as
// directories in the configured themes directory.
package theme

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	// MetadataFile is the manifest expected in every theme.
	MetadataFile = "theme.json"

	maxArchiveSize   = 30 << 20
	maxThemeFileSize = 10 << 20
	maxThemeTotal    = 80 << 20
	maxThemeFiles    = 1000

	maxSettingGroups = 20
	maxSettingFields = 160
	maxSettingOpts   = 50
)

var settingKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

var (
	ErrNotFound     = errors.New("theme not found")
	ErrExists       = errors.New("theme already exists")
	ErrInvalidTheme = errors.New("invalid theme package")
	idPattern       = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	repoPattern     = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	assetPattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*\.zip$`)
)

// SettingOption is one choice in a select setting.
type SettingOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Setting describes one configurable field exposed by a theme's settings page.
// Defaults are decoded as any so themes can use booleans and numbers without
// stringly-typed conversions on the client.
type Setting struct {
	Key         string          `json:"key"`
	Label       string          `json:"label"`
	Type        string          `json:"type"`
	Default     any             `json:"default,omitempty"`
	Placeholder string          `json:"placeholder,omitempty"`
	Help        string          `json:"help,omitempty"`
	Options     []SettingOption `json:"options,omitempty"`
	Min         *float64        `json:"min,omitempty"`
	Max         *float64        `json:"max,omitempty"`
	MaxLength   int             `json:"max_length,omitempty"`
	Integer     bool            `json:"integer,omitempty"`
	Unit        string          `json:"unit,omitempty"`
}

// SettingGroup groups related theme settings under one card.
type SettingGroup struct {
	Key         string    `json:"key"`
	Label       string    `json:"label"`
	Description string    `json:"description,omitempty"`
	Fields      []Setting `json:"fields"`
}

// HeroConfig declares an optional home hero template owned by the theme.
// The server only injects it on a clean home page when the optional boolean
// setting is enabled. Template uses generic branding placeholders.
type HeroConfig struct {
	Template string `json:"template"`
	Setting  string `json:"setting,omitempty"`
}

// Theme describes one installed theme.
type Theme struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	Version      string         `json:"version"`
	Author       string         `json:"author"`
	Description  string         `json:"description"`
	Preview      string         `json:"preview"`
	Repository   string         `json:"repository,omitempty"`
	ReleaseAsset string         `json:"release_asset,omitempty"`
	Hero         *HeroConfig    `json:"hero,omitempty"`
	Settings     []SettingGroup `json:"settings,omitempty"`
	External     bool           `json:"external"`
	Path         string         `json:"-"`
}

// ReadFile reads a file inside the theme directory after rejecting traversal
// and absolute paths.
func (t Theme) ReadFile(rel string) ([]byte, error) {
	clean, err := safeRelativePath(rel)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(t.Path) == "" {
		return nil, ErrNotFound
	}
	return os.ReadFile(filepath.Join(t.Path, filepath.FromSlash(clean)))
}

// ReleaseAssetName returns the GitHub release asset used for one-click updates.
func (t Theme) ReleaseAssetName() string {
	if strings.TrimSpace(t.ReleaseAsset) != "" {
		return strings.TrimSpace(t.ReleaseAsset)
	}
	return t.ID + ".zip"
}

// Manager owns the external themes directory.
type Manager struct {
	dir string
}

// NewManager creates the themes directory when possible.
func NewManager(dir string) *Manager {
	_ = os.MkdirAll(dir, 0o755)
	return &Manager{dir: dir}
}

// Dir returns the external themes root.
func (m *Manager) Dir() string { return m.dir }

// List returns installed themes sorted by display name.
func (m *Manager) List() []Theme {
	out := []Theme{}
	entries, err := os.ReadDir(m.dir)
	if err != nil {
		return out
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		t, err := m.load(entry.Name())
		if err != nil {
			continue
		}
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name == out[j].Name {
			return out[i].ID < out[j].ID
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Get resolves a theme id to its descriptor.
func (m *Manager) Get(id string) (Theme, error) {
	if !validID(id) {
		return Theme{}, ErrNotFound
	}
	return m.load(id)
}

func (m *Manager) load(id string) (Theme, error) {
	if !validID(id) {
		return Theme{}, ErrNotFound
	}
	dir := filepath.Join(m.dir, id)
	t, err := readTheme(dir)
	if err != nil {
		return Theme{}, err
	}
	if !validID(t.ID) || t.ID != id {
		return Theme{}, fmt.Errorf("%w: theme.json 的 id 必须与目录名一致", ErrInvalidTheme)
	}
	if err := validateThemeFiles(dir, t); err != nil {
		return Theme{}, err
	}
	t.External = true
	t.Path = dir
	return t, nil
}

// DirOf returns the directory of an installed theme.
func (m *Manager) DirOf(id string) (string, bool) {
	if !validID(id) {
		return "", false
	}
	dir := filepath.Join(m.dir, id)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return "", false
	}
	return dir, true
}

// Remove deletes a theme directory. Callers decide whether the theme is active.
func (m *Manager) Remove(id string) error {
	if !validID(id) {
		return ErrNotFound
	}
	dir := filepath.Join(m.dir, id)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return ErrNotFound
	}
	return os.RemoveAll(dir)
}

// InstallZip extracts a zip archive into the themes directory. Every member is
// validated against Zip Slip before anything is written, and only regular files
// are accepted.
func (m *Manager) InstallZip(archive io.ReaderAt, size int64) (Theme, error) {
	return m.installZip(archive, size, false, "")
}

// InstallZipUpdate installs an uploaded theme zip, replacing an existing theme
// with the same id atomically. It reports whether an existing theme was
// replaced, which lets the admin console offer manual updates without asking
// operators to delete the active theme first.
func (m *Manager) InstallZipUpdate(archive io.ReaderAt, size int64) (Theme, bool, error) {
	return m.InstallZipExpecting(archive, size, "")
}

// InstallZipExpecting installs or atomically replaces a theme archive and,
// when expectedID is non-empty, rejects packages declaring a different id
// before anything is committed. Official-theme installs use this to pin the
// downloaded archive to the official theme id.
func (m *Manager) InstallZipExpecting(archive io.ReaderAt, size int64, expectedID string) (Theme, bool, error) {
	root, staging, err := m.extractZip(archive, size)
	if err != nil {
		return Theme{}, false, err
	}
	defer os.RemoveAll(staging)
	t, err := validateExtracted(root)
	if err != nil {
		return Theme{}, false, err
	}
	if expectedID != "" && t.ID != expectedID {
		return Theme{}, false, fmt.Errorf("%w: 主题包 id 与预期主题 %s 不一致", ErrInvalidTheme, expectedID)
	}
	target := filepath.Join(m.dir, t.ID)
	replaced := false
	if info, err := os.Stat(target); err == nil && info.IsDir() {
		replaced = true
	} else if err == nil {
		return Theme{}, false, ErrExists
	}
	if err := m.commitExtracted(root, t, target, replaced); err != nil {
		return Theme{}, false, err
	}
	t.External = true
	t.Path = target
	return t, replaced, nil
}

func (m *Manager) installZip(archive io.ReaderAt, size int64, replace bool, expectedID string) (Theme, error) {
	root, staging, err := m.extractZip(archive, size)
	if err != nil {
		return Theme{}, err
	}
	defer os.RemoveAll(staging)
	t, err := validateExtracted(root)
	if err != nil {
		return Theme{}, err
	}
	if expectedID != "" && t.ID != expectedID {
		return Theme{}, fmt.Errorf("%w: 主题包 id 与已安装主题不一致", ErrInvalidTheme)
	}
	target := filepath.Join(m.dir, t.ID)
	if _, err := os.Stat(target); err == nil {
		if !replace {
			return Theme{}, ErrExists
		}
	} else if replace {
		return Theme{}, ErrNotFound
	}
	if err := m.commitExtracted(root, t, target, replace); err != nil {
		return Theme{}, err
	}
	t.External = true
	t.Path = target
	return t, nil
}

func validateExtracted(root string) (Theme, error) {
	t, err := readTheme(root)
	if err != nil {
		return Theme{}, err
	}
	if !validID(t.ID) {
		return Theme{}, fmt.Errorf("%w: 主题 id 只能包含小写字母、数字、点、下划线或短横线", ErrInvalidTheme)
	}
	if info, err := os.Stat(filepath.Join(root, "index.html")); err != nil || info.IsDir() {
		return Theme{}, fmt.Errorf("%w: 缺少 index.html", ErrInvalidTheme)
	}
	if t.Preview != "" {
		if _, err := safeRelativePath(t.Preview); err != nil {
			return Theme{}, fmt.Errorf("%w: preview 路径非法", ErrInvalidTheme)
		}
	}
	if err := validateThemeFiles(root, t); err != nil {
		return Theme{}, err
	}
	return t, nil
}

func (m *Manager) commitExtracted(root string, t Theme, target string, replace bool) error {
	if !replace {
		return os.Rename(root, target)
	}
	backup, err := os.MkdirTemp(m.dir, ".backup-")
	if err != nil {
		return err
	}
	_ = os.Remove(backup)
	if err := os.Rename(target, backup); err != nil {
		return err
	}
	if err := os.Rename(root, target); err != nil {
		_ = os.Rename(backup, target)
		return err
	}
	_ = os.RemoveAll(backup)
	return nil
}

// ReplaceZip atomically replaces an installed theme with a zip of the same id.
// The previous directory is restored if the swap fails.
func (m *Manager) ReplaceZip(archive io.ReaderAt, size int64, expectedID string) (Theme, error) {
	if !validID(expectedID) {
		return Theme{}, ErrNotFound
	}
	target := filepath.Join(m.dir, expectedID)
	if info, err := os.Stat(target); err != nil || !info.IsDir() {
		return Theme{}, ErrNotFound
	}
	return m.installZip(archive, size, true, expectedID)
}

func validateThemeFiles(root string, t Theme) error {
	if t.Hero != nil {
		tpl, err := safeRelativePath(t.Hero.Template)
		if err != nil {
			return fmt.Errorf("%w: hero.template 路径非法", ErrInvalidTheme)
		}
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(tpl)))
		if err != nil || info.IsDir() {
			return fmt.Errorf("%w: 缺少 Hero 模板 %s", ErrInvalidTheme, tpl)
		}
	}
	return nil
}

func (m *Manager) extractZip(archive io.ReaderAt, size int64) (string, string, error) {
	if size <= 0 || size > maxArchiveSize {
		return "", "", fmt.Errorf("%w: 压缩包需小于 30MB", ErrInvalidTheme)
	}
	zr, err := zip.NewReader(archive, size)
	if err != nil {
		return "", "", fmt.Errorf("%w: 无法读取 zip", ErrInvalidTheme)
	}
	if len(zr.File) == 0 || len(zr.File) > maxThemeFiles {
		return "", "", fmt.Errorf("%w: 文件数量异常", ErrInvalidTheme)
	}
	tmp, err := os.MkdirTemp(m.dir, ".install-")
	if err != nil {
		return "", "", err
	}
	cleanup := func() { _ = os.RemoveAll(tmp) }
	var total int64
	for _, f := range zr.File {
		name := strings.ReplaceAll(f.Name, "\\", "/")
		if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, "\x00") {
			cleanup()
			return "", "", fmt.Errorf("%w: 非法路径", ErrInvalidTheme)
		}
		clean := path.Clean(name)
		if clean == "." {
			continue
		}
		if clean == ".." || strings.HasPrefix(clean, "../") || path.IsAbs(clean) || strings.Contains(clean, ":") {
			cleanup()
			return "", "", fmt.Errorf("%w: 非法路径 %s", ErrInvalidTheme, name)
		}
		if f.Mode()&os.ModeSymlink != 0 {
			cleanup()
			return "", "", fmt.Errorf("%w: 不允许符号链接", ErrInvalidTheme)
		}
		target := filepath.Join(tmp, filepath.FromSlash(clean))
		if !strings.HasPrefix(target, tmp+string(os.PathSeparator)) {
			cleanup()
			return "", "", fmt.Errorf("%w: 非法路径", ErrInvalidTheme)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				cleanup()
				return "", "", err
			}
			continue
		}
		if f.UncompressedSize64 > maxThemeFileSize {
			cleanup()
			return "", "", fmt.Errorf("%w: 单个文件超过 10MB", ErrInvalidTheme)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			cleanup()
			return "", "", err
		}
		rc, err := f.Open()
		if err != nil {
			cleanup()
			return "", "", err
		}
		dst, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			rc.Close()
			cleanup()
			return "", "", err
		}
		written, copyErr := io.Copy(dst, io.LimitReader(rc, maxThemeFileSize+1))
		closeErr := dst.Close()
		rc.Close()
		if copyErr != nil {
			cleanup()
			return "", "", copyErr
		}
		if closeErr != nil {
			cleanup()
			return "", "", closeErr
		}
		if written > maxThemeFileSize {
			cleanup()
			return "", "", fmt.Errorf("%w: 单个文件超过 10MB", ErrInvalidTheme)
		}
		total += written
		if total > maxThemeTotal {
			cleanup()
			return "", "", fmt.Errorf("%w: 解压后体积过大", ErrInvalidTheme)
		}
	}
	root, err := findThemeRoot(tmp)
	if err != nil {
		cleanup()
		return "", "", err
	}
	return root, tmp, nil
}

func findThemeRoot(tmp string) (string, error) {
	if _, err := os.Stat(filepath.Join(tmp, MetadataFile)); err == nil {
		return tmp, nil
	}
	entries, err := os.ReadDir(tmp)
	if err != nil {
		return "", err
	}
	var dirs []string
	for _, entry := range entries {
		if entry.IsDir() {
			dirs = append(dirs, entry.Name())
		}
	}
	if len(dirs) == 1 {
		candidate := filepath.Join(tmp, dirs[0])
		if _, err := os.Stat(filepath.Join(candidate, MetadataFile)); err == nil {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("%w: 根目录缺少 %s", ErrInvalidTheme, MetadataFile)
}

func readTheme(dir string) (Theme, error) {
	raw, err := os.ReadFile(filepath.Join(dir, MetadataFile))
	if err != nil {
		return Theme{}, ErrNotFound
	}
	if len(raw) > 64<<10 {
		return Theme{}, ErrInvalidTheme
	}
	var t Theme
	if err := json.Unmarshal(raw, &t); err != nil {
		return Theme{}, fmt.Errorf("%w: %s 格式错误", ErrInvalidTheme, MetadataFile)
	}
	t.ID = strings.TrimSpace(t.ID)
	t.Name = strings.TrimSpace(t.Name)
	t.Version = strings.TrimSpace(t.Version)
	t.Author = strings.TrimSpace(t.Author)
	t.Description = strings.TrimSpace(t.Description)
	t.Preview = strings.TrimSpace(t.Preview)
	t.Repository = strings.TrimSpace(t.Repository)
	t.ReleaseAsset = strings.TrimSpace(t.ReleaseAsset)
	if t.Name == "" {
		t.Name = t.ID
	}
	if t.Version == "" {
		t.Version = "1.0.0"
	}
	if t.Repository != "" && !repoPattern.MatchString(t.Repository) {
		return Theme{}, fmt.Errorf("%w: repository 需为 owner/repo", ErrInvalidTheme)
	}
	if t.ReleaseAsset != "" && !assetPattern.MatchString(t.ReleaseAsset) {
		return Theme{}, fmt.Errorf("%w: release_asset 文件名无效", ErrInvalidTheme)
	}
	if err := normalizeSettings(t.Settings); err != nil {
		return Theme{}, err
	}
	if t.Hero != nil {
		t.Hero.Template = strings.TrimSpace(t.Hero.Template)
		t.Hero.Setting = strings.TrimSpace(t.Hero.Setting)
		if t.Hero.Template == "" {
			return Theme{}, fmt.Errorf("%w: hero.template 不能为空", ErrInvalidTheme)
		}
		if _, err := safeRelativePath(t.Hero.Template); err != nil {
			return Theme{}, fmt.Errorf("%w: hero.template 路径非法", ErrInvalidTheme)
		}
		if t.Hero.Setting != "" {
			found := false
			for _, g := range t.Settings {
				for _, f := range g.Fields {
					if f.Key == t.Hero.Setting {
						if f.Type != "boolean" {
							return Theme{}, fmt.Errorf("%w: hero.setting 必须引用布尔设置项", ErrInvalidTheme)
						}
						found = true
					}
				}
			}
			if !found {
				return Theme{}, fmt.Errorf("%w: hero.setting 引用了不存在的设置项", ErrInvalidTheme)
			}
		}
	}
	return t, nil
}

var themeSettingTypes = map[string]bool{
	"text": true, "textarea": true, "number": true, "boolean": true,
	"select": true, "url": true, "color": true,
}

// normalizeSettings validates the declarative settings form shipped in
// theme.json. Keeping this in the theme manager means a broken schema never
// reaches the admin UI or the public settings endpoint.
func normalizeSettings(groups []SettingGroup) error {
	if len(groups) > maxSettingGroups {
		return fmt.Errorf("%w: 设置分组不能超过 %d 个", ErrInvalidTheme, maxSettingGroups)
	}
	groupKeys := map[string]bool{}
	fieldKeys := map[string]bool{}
	fieldCount := 0
	for gi := range groups {
		g := &groups[gi]
		g.Key = strings.TrimSpace(g.Key)
		g.Label = strings.TrimSpace(g.Label)
		g.Description = strings.TrimSpace(g.Description)
		if !settingKeyPattern.MatchString(g.Key) || groupKeys[g.Key] {
			return fmt.Errorf("%w: 设置分组 key 无效或重复", ErrInvalidTheme)
		}
		if g.Label == "" || len([]rune(g.Label)) > 80 {
			return fmt.Errorf("%w: 设置分组标题不能为空且不能超过 80 个字符", ErrInvalidTheme)
		}
		if len([]rune(g.Description)) > 300 {
			return fmt.Errorf("%w: 设置分组描述不能超过 300 个字符", ErrInvalidTheme)
		}
		groupKeys[g.Key] = true
		if len(g.Fields) == 0 {
			return fmt.Errorf("%w: 设置分组 %s 没有字段", ErrInvalidTheme, g.Key)
		}
		for fi := range g.Fields {
			f := &g.Fields[fi]
			fieldCount++
			f.Key = strings.TrimSpace(f.Key)
			f.Label = strings.TrimSpace(f.Label)
			f.Placeholder = strings.TrimSpace(f.Placeholder)
			f.Help = strings.TrimSpace(f.Help)
			f.Type = strings.ToLower(strings.TrimSpace(f.Type))
			f.Unit = strings.TrimSpace(f.Unit)
			if !settingKeyPattern.MatchString(f.Key) || fieldKeys[f.Key] {
				return fmt.Errorf("%w: 设置字段 key 无效或重复: %s", ErrInvalidTheme, f.Key)
			}
			if f.Label == "" || len([]rune(f.Label)) > 80 {
				return fmt.Errorf("%w: 设置字段 %s 标题无效", ErrInvalidTheme, f.Key)
			}
			if !themeSettingTypes[f.Type] {
				return fmt.Errorf("%w: 设置字段 %s 类型无效", ErrInvalidTheme, f.Key)
			}
			if len([]rune(f.Help)) > 400 || len([]rune(f.Placeholder)) > 200 || len([]rune(f.Unit)) > 20 {
				return fmt.Errorf("%w: 设置字段 %s 文案过长", ErrInvalidTheme, f.Key)
			}
			if f.MaxLength < 0 || f.MaxLength > 20000 {
				return fmt.Errorf("%w: 设置字段 %s max_length 无效", ErrInvalidTheme, f.Key)
			}
			if f.Min != nil && f.Max != nil && *f.Min > *f.Max {
				return fmt.Errorf("%w: 设置字段 %s min 不能大于 max", ErrInvalidTheme, f.Key)
			}
			if f.Type == "select" {
				if len(f.Options) == 0 || len(f.Options) > maxSettingOpts {
					return fmt.Errorf("%w: 设置字段 %s 选项数量无效", ErrInvalidTheme, f.Key)
				}
				seen := map[string]bool{}
				for oi := range f.Options {
					f.Options[oi].Label = strings.TrimSpace(f.Options[oi].Label)
					f.Options[oi].Value = strings.TrimSpace(f.Options[oi].Value)
					if f.Options[oi].Label == "" || f.Options[oi].Value == "" || seen[f.Options[oi].Value] {
						return fmt.Errorf("%w: 设置字段 %s 选项无效", ErrInvalidTheme, f.Key)
					}
					seen[f.Options[oi].Value] = true
				}
			} else if len(f.Options) > 0 {
				return fmt.Errorf("%w: 设置字段 %s 只有 select 可以声明选项", ErrInvalidTheme, f.Key)
			}
			normalized, err := normalizeSettingDefault(*f)
			if err != nil {
				return err
			}
			f.Default = normalized
			fieldKeys[f.Key] = true
		}
	}
	if fieldCount > maxSettingFields {
		return fmt.Errorf("%w: 设置字段不能超过 %d 个", ErrInvalidTheme, maxSettingFields)
	}
	return nil
}

func normalizeSettingDefault(f Setting) (any, error) {
	switch f.Type {
	case "boolean":
		if f.Default == nil {
			return false, nil
		}
		v, ok := f.Default.(bool)
		if !ok {
			return nil, fmt.Errorf("%w: 设置字段 %s 的默认值必须是布尔值", ErrInvalidTheme, f.Key)
		}
		return v, nil
	case "number":
		if f.Default == nil {
			return float64(0), nil
		}
		v, ok := f.Default.(float64)
		if !ok {
			return nil, fmt.Errorf("%w: 设置字段 %s 的默认值必须是数字", ErrInvalidTheme, f.Key)
		}
		if f.Integer {
			v = float64(int64(v))
		}
		if f.Min != nil && v < *f.Min {
			v = *f.Min
		}
		if f.Max != nil && v > *f.Max {
			v = *f.Max
		}
		return v, nil
	case "select":
		if f.Default == nil || f.Default == "" {
			return f.Options[0].Value, nil
		}
		v, ok := f.Default.(string)
		if !ok {
			return nil, fmt.Errorf("%w: 设置字段 %s 的默认值必须是字符串", ErrInvalidTheme, f.Key)
		}
		for _, opt := range f.Options {
			if opt.Value == v {
				return v, nil
			}
		}
		return nil, fmt.Errorf("%w: 设置字段 %s 的默认值不在选项中", ErrInvalidTheme, f.Key)
	default:
		if f.Default == nil {
			return "", nil
		}
		v, ok := f.Default.(string)
		if !ok {
			return nil, fmt.Errorf("%w: 设置字段 %s 的默认值必须是字符串", ErrInvalidTheme, f.Key)
		}
		return v, nil
	}
}

// PreviewFile resolves a theme preview image and keeps it inside the theme dir.
func (m *Manager) PreviewFile(id, preview string) (string, error) {
	if preview == "" {
		return "", ErrNotFound
	}
	dir, ok := m.DirOf(id)
	if !ok {
		return "", ErrNotFound
	}
	rel, err := safeRelativePath(preview)
	if err != nil {
		return "", ErrNotFound
	}
	file := filepath.Join(dir, filepath.FromSlash(rel))
	if !strings.HasPrefix(file, dir+string(os.PathSeparator)) {
		return "", ErrNotFound
	}
	info, err := os.Stat(file)
	if err != nil || info.IsDir() {
		return "", ErrNotFound
	}
	return file, nil
}

func safeRelativePath(raw string) (string, error) {
	raw = strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/")
	if raw == "" || strings.HasPrefix(raw, "/") || strings.Contains(raw, "\x00") {
		return "", ErrInvalidTheme
	}
	clean := path.Clean(raw)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || path.IsAbs(clean) || strings.Contains(clean, ":") {
		return "", ErrInvalidTheme
	}
	return clean, nil
}

func validID(id string) bool {
	return idPattern.MatchString(id) && id != "." && id != ".."
}

// SeedThemes copies bundled theme directories from sources into destDir
// without overwriting themes that are already installed. Only valid theme
// directories with a parseable theme.json whose id matches the directory name
// are copied. Hidden entries, symlinks and invalid paths are ignored; each
// theme is staged in a temporary directory and atomically renamed into place.
// Failures are logged and never stop the remaining themes or sources.
func SeedThemes(destDir string, sources []string) []string {
	destDir = strings.TrimSpace(destDir)
	if destDir == "" {
		return nil
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		slog.Warn("seed bundled themes: create destination failed", "dir", destDir, "error", err)
		return nil
	}
	installed := installedSeedIDs(destDir)
	var copied []string
	for _, sourceDir := range sources {
		sourceDir = strings.TrimSpace(sourceDir)
		if sourceDir == "" {
			continue
		}
		info, err := os.Lstat(sourceDir)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				slog.Warn("seed bundled themes: read source failed", "source", sourceDir, "error", err)
			}
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			continue
		}
		entries, err := os.ReadDir(sourceDir)
		if err != nil {
			slog.Warn("seed bundled themes: list source failed", "source", sourceDir, "error", err)
			continue
		}
		for _, entry := range entries {
			name := entry.Name()
			if strings.HasPrefix(name, ".") || !validID(name) {
				continue
			}
			if entry.Type()&os.ModeSymlink != 0 || !entry.IsDir() {
				continue
			}
			src := filepath.Join(sourceDir, name)
			srcInfo, err := os.Lstat(src)
			if err != nil || srcInfo.Mode()&os.ModeSymlink != 0 || !srcInfo.IsDir() {
				continue
			}
			t, err := readTheme(src)
			if err != nil {
				continue
			}
			if !validID(t.ID) || t.ID != name {
				continue
			}
			if err := validateThemeFiles(src, t); err != nil {
				continue
			}
			target := filepath.Join(destDir, name)
			if _, err := os.Lstat(target); err == nil {
				continue
			}
			if installed[t.ID] {
				continue
			}
			if err := seedCopyTheme(src, target, destDir); err != nil {
				if errors.Is(err, ErrExists) {
					continue
				}
				slog.Warn("seed bundled themes: copy theme failed", "source", src, "theme", name, "error", err)
				continue
			}
			installed[t.ID] = true
			copied = append(copied, t.ID)
			slog.Info("seeded bundled theme", "id", t.ID, "path", target)
		}
	}
	return copied
}

func installedSeedIDs(destDir string) map[string]bool {
	ids := map[string]bool{}
	entries, err := os.ReadDir(destDir)
	if err != nil {
		return ids
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if t, err := readTheme(filepath.Join(destDir, entry.Name())); err == nil && t.ID != "" {
			ids[t.ID] = true
		}
	}
	return ids
}

func seedCopyTheme(srcDir, target, destDir string) error {
	if _, err := os.Lstat(target); err == nil {
		return ErrExists
	}
	tmp, err := os.MkdirTemp(destDir, ".seed-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := copySeedTree(srcDir, tmp, new(int64), new(int)); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		return err
	}
	if _, err := os.Lstat(target); err == nil {
		return ErrExists
	}
	return os.Rename(tmp, target)
}

func copySeedTree(src, dst string, total *int64, count *int) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") {
			return fmt.Errorf("%w: 非法路径 %s", ErrInvalidTheme, name)
		}
		*count++
		if *count > maxThemeFiles {
			return fmt.Errorf("%w: 文件数量异常", ErrInvalidTheme)
		}
		srcPath := filepath.Join(src, name)
		dstPath := filepath.Join(dst, name)
		info, err := os.Lstat(srcPath)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: 不允许符号链接", ErrInvalidTheme)
		}
		switch {
		case info.IsDir():
			if err := os.MkdirAll(dstPath, 0o755); err != nil {
				return err
			}
			if err := copySeedTree(srcPath, dstPath, total, count); err != nil {
				return err
			}
		case info.Mode().IsRegular():
			if info.Size() > maxThemeFileSize {
				return fmt.Errorf("%w: 单个文件超过 10MB", ErrInvalidTheme)
			}
			*total += info.Size()
			if *total > maxThemeTotal {
				return fmt.Errorf("%w: 解压后体积过大", ErrInvalidTheme)
			}
			perm := os.FileMode(0o644)
			if info.Mode().Perm()&0o111 != 0 {
				perm = 0o755
			}
			if err := copySeedFile(srcPath, dstPath, perm); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%w: 不支持的文件类型 %s", ErrInvalidTheme, name)
		}
	}
	return nil
}

func copySeedFile(src, dst string, perm os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, io.LimitReader(in, maxThemeFileSize+1))
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

// Package theme discovers and installs external frontend themes. The binary
// always embeds a default theme, so a missing or broken themes directory can
// never make the site unrenderable.
package theme

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	// DefaultID is the built-in theme identifier.
	DefaultID = "default"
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
	ErrBuiltin      = errors.New("built-in theme cannot be removed")
	ErrInvalidTheme = errors.New("invalid theme package")
	idPattern       = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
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

// Theme describes one installed theme.
type Theme struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Version     string         `json:"version"`
	Author      string         `json:"author"`
	Description string         `json:"description"`
	Preview     string         `json:"preview"`
	Settings    []SettingGroup `json:"settings,omitempty"`
	External    bool           `json:"external"`
	Path        string         `json:"-"`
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

// Default returns the embedded theme descriptor.
func Default() Theme {
	return Theme{
		ID:          DefaultID,
		Name:        "Mote Default",
		Version:     "1.0.0",
		Author:      "Mote",
		Description: "内置默认主题，二进制自带，无需外部文件。",
	}
}

// List returns the built-in theme first, then valid external themes.
func (m *Manager) List() []Theme {
	out := []Theme{Default()}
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
	sort.Slice(out[1:], func(i, j int) bool { return out[1+i].Name < out[1+j].Name })
	return out
}

// Get resolves a theme id to its descriptor.
func (m *Manager) Get(id string) (Theme, error) {
	if id == "" || id == DefaultID {
		return Default(), nil
	}
	return m.load(id)
}

func (m *Manager) load(id string) (Theme, error) {
	if !validID(id) || id == DefaultID {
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
	t.External = true
	t.Path = dir
	return t, nil
}

// DirOf returns the directory of an external theme.
func (m *Manager) DirOf(id string) (string, bool) {
	if !validID(id) || id == DefaultID {
		return "", false
	}
	dir := filepath.Join(m.dir, id)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return "", false
	}
	return dir, true
}

// Remove deletes an external theme directory.
func (m *Manager) Remove(id string) error {
	if id == DefaultID {
		return ErrBuiltin
	}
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
	if size <= 0 || size > maxArchiveSize {
		return Theme{}, fmt.Errorf("%w: 压缩包需小于 30MB", ErrInvalidTheme)
	}
	zr, err := zip.NewReader(archive, size)
	if err != nil {
		return Theme{}, fmt.Errorf("%w: 无法读取 zip", ErrInvalidTheme)
	}
	if len(zr.File) == 0 || len(zr.File) > maxThemeFiles {
		return Theme{}, fmt.Errorf("%w: 文件数量异常", ErrInvalidTheme)
	}
	tmp, err := os.MkdirTemp(m.dir, ".install-")
	if err != nil {
		return Theme{}, err
	}
	defer os.RemoveAll(tmp)

	var total int64
	for _, f := range zr.File {
		name := strings.ReplaceAll(f.Name, "\\", "/")
		if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, "\x00") {
			return Theme{}, fmt.Errorf("%w: 非法路径", ErrInvalidTheme)
		}
		clean := path.Clean(name)
		if clean == "." {
			continue
		}
		if clean == ".." || strings.HasPrefix(clean, "../") || path.IsAbs(clean) || strings.Contains(clean, ":") {
			return Theme{}, fmt.Errorf("%w: 非法路径 %s", ErrInvalidTheme, name)
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return Theme{}, fmt.Errorf("%w: 不允许符号链接", ErrInvalidTheme)
		}
		target := filepath.Join(tmp, filepath.FromSlash(clean))
		if !strings.HasPrefix(target, tmp+string(os.PathSeparator)) {
			return Theme{}, fmt.Errorf("%w: 非法路径", ErrInvalidTheme)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return Theme{}, err
			}
			continue
		}
		if f.UncompressedSize64 > maxThemeFileSize {
			return Theme{}, fmt.Errorf("%w: 单个文件超过 10MB", ErrInvalidTheme)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return Theme{}, err
		}
		rc, err := f.Open()
		if err != nil {
			return Theme{}, err
		}
		dst, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			rc.Close()
			return Theme{}, err
		}
		written, copyErr := io.Copy(dst, io.LimitReader(rc, maxThemeFileSize+1))
		closeErr := dst.Close()
		rc.Close()
		if copyErr != nil {
			return Theme{}, copyErr
		}
		if closeErr != nil {
			return Theme{}, closeErr
		}
		if written > maxThemeFileSize {
			return Theme{}, fmt.Errorf("%w: 单个文件超过 10MB", ErrInvalidTheme)
		}
		total += written
		if total > maxThemeTotal {
			return Theme{}, fmt.Errorf("%w: 解压后体积过大", ErrInvalidTheme)
		}
	}

	root, err := findThemeRoot(tmp)
	if err != nil {
		return Theme{}, err
	}
	t, err := readTheme(root)
	if err != nil {
		return Theme{}, err
	}
	if !validID(t.ID) || t.ID == DefaultID {
		return Theme{}, fmt.Errorf("%w: 主题 id 只能包含小写字母、数字、点、下划线或短横线", ErrInvalidTheme)
	}
	if _, err := os.Stat(filepath.Join(root, "index.html")); err != nil {
		return Theme{}, fmt.Errorf("%w: 缺少 index.html", ErrInvalidTheme)
	}
	if t.Preview != "" {
		if _, err := safeRelativePath(t.Preview); err != nil {
			return Theme{}, fmt.Errorf("%w: preview 路径非法", ErrInvalidTheme)
		}
	}
	target := filepath.Join(m.dir, t.ID)
	if _, err := os.Stat(target); err == nil {
		return Theme{}, ErrExists
	}
	if root == tmp {
		// Rename the temp directory itself.
		if err := os.Rename(tmp, target); err != nil {
			return Theme{}, err
		}
		// The deferred cleanup now targets a missing path, which is harmless.
	} else {
		if err := os.Rename(root, target); err != nil {
			return Theme{}, err
		}
	}
	t.External = true
	t.Path = target
	return t, nil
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
	if t.Name == "" {
		t.Name = t.ID
	}
	if t.Version == "" {
		t.Version = "1.0.0"
	}
	if err := normalizeSettings(t.Settings); err != nil {
		return Theme{}, err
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

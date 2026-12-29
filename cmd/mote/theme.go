package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/usxs/mote/internal/config"
	"github.com/usxs/mote/internal/theme"
	"github.com/usxs/mote/internal/version"
)

const (
	themeDefaultRepo     = "usxs/mote-theme-folio"
	themeDefaultAsset    = "folio.zip"
	themeOfficialID      = "folio"
	themeMaxDownloadSize = 30 << 20
	themeRequestTimeout  = 60 * time.Second
	themeOverallTimeout  = 3 * time.Minute
)

// themeDefaultProxies mirrors scripts/fetch-theme.sh. They are prefixes that
// are prepended to the official GitHub URL, tried after the direct URL fails.
var themeDefaultProxies = []string{
	"https://ghproxy.net/",
	"https://gh-proxy.com/",
	"https://ghfast.top/",
	"https://gh.llkk.cc/",
}

var (
	themeRepoPattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*/[A-Za-z0-9][A-Za-z0-9_.-]*$`)
	themeAssetPattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*\.zip$`)
	themeVersionPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,127}$`)
)

const themeUsage = `用法: mote theme <命令> [选项]

命令:
  install   下载并安装官方主题，或安装本地主题 zip

运行 "mote theme install --help" 查看安装选项。
`

const themeInstallUsage = `用法: mote theme install [选项]

下载并安装官方主题 Mote Folio，或安装本地主题 zip。
默认安装到与服务端一致的主题目录（程序同级 themes/，回退到数据目录 themes/）。

选项:
  --dest DIR         主题根目录（最终安装到 DIR/<theme-id>；默认遵循 MOTE_THEMES_DIR 等解析）
  --file PATH        安装本地主题 zip（优先于 MOTE_THEME_ZIP；不限制主题 id）
  --version TAG      主题 Release 标签（默认：构建固定版本，未固定时 latest；或 MOTE_THEME_VERSION；缺少 v 时自动补 v）
  --repo OWNER/REPO  主题 GitHub 仓库（默认 usxs/mote-theme-folio，或 MOTE_THEME_REPO）
  --asset NAME.zip   Release 资产名（默认 folio.zip，或 MOTE_THEME_ASSET）
  --data-dir DIR     数据目录（默认 ./data 或 MOTE_DATA_DIR）
  -h, --help         显示帮助

环境变量:
  MOTE_PROXIES       空格分隔的 GitHub 加速前缀；设为空字符串时仅直连
  MOTE_THEME_ZIP     本地主题 zip 路径
  MOTE_THEMES_DIR    主题根目录（未传 --dest 时优先使用）

示例:
  ./mote theme install
  ./mote theme install --version 1.0.0
  ./mote theme install --file folio.zip --dest ./themes
`

type themeRunnerDeps struct {
	httpClient       *http.Client
	githubBase       string
	version          string
	themeVersion     string
	executable       func() (string, error)
	loadConfig       func(dataDirOverride string) (*config.Config, error)
	maxDownloadBytes int64
	overallTimeout   time.Duration
}

func (d themeRunnerDeps) withDefaults() themeRunnerDeps {
	if d.httpClient == nil {
		d.httpClient = &http.Client{Timeout: themeRequestTimeout}
	}
	if strings.TrimSpace(d.githubBase) == "" {
		d.githubBase = "https://github.com"
	}
	if strings.TrimSpace(d.version) == "" {
		d.version = version.Version
	}
	if strings.TrimSpace(d.themeVersion) == "" {
		d.themeVersion = version.ThemeVersion
	}
	if d.executable == nil {
		d.executable = os.Executable
	}
	if d.loadConfig == nil {
		d.loadConfig = config.LoadReadOnly
	}
	if d.maxDownloadBytes <= 0 {
		d.maxDownloadBytes = themeMaxDownloadSize
	}
	if d.overallTimeout <= 0 {
		d.overallTimeout = themeOverallTimeout
	}
	return d
}

// runTheme keeps all CLI output testable by writing to the provided streams
// and returning errors instead of calling os.Exit.
func runTheme(args []string, stdout, stderr io.Writer) error {
	return runThemeWith(themeRunnerDeps{}, args, stdout, stderr)
}

func runThemeWith(deps themeRunnerDeps, args []string, stdout, stderr io.Writer) error {
	deps = deps.withDefaults()
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(stdout, themeUsage)
		return nil
	}
	switch args[0] {
	case "install":
		return runThemeInstall(deps, args[1:], stdout, stderr)
	default:
		return fmt.Errorf("未知命令 %q\n\n%s", args[0], themeUsage)
	}
}

type themeInstallOptions struct {
	dest    string
	dataDir string
	file    string
	version string
	repo    string
	asset   string
}

func runThemeInstall(deps themeRunnerDeps, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("mote theme install", flag.ContinueOnError)
	// Parse errors are returned and printed once by main; keep flag's own
	// output quiet and render usage explicitly with the returned error.
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}

	destFlag := fs.String("dest", "", "theme root directory")
	dataDirFlag := fs.String("data-dir", "", "data directory")
	fileFlag := fs.String("file", "", "local theme zip")
	versionFlag := fs.String("version", "", "release tag")
	repoFlag := fs.String("repo", "", "GitHub repository")
	assetFlag := fs.String("asset", "", "release asset")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(stdout, themeInstallUsage)
			return nil
		}
		return fmt.Errorf("参数错误: %v\n\n%s", err, themeInstallUsage)
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("未知参数 %q\n\n%s", fs.Arg(0), themeInstallUsage)
	}

	opts := themeInstallOptions{
		dest:    strings.TrimSpace(*destFlag),
		dataDir: strings.TrimSpace(*dataDirFlag),
		file:    firstThemeValue(*fileFlag, os.Getenv("MOTE_THEME_ZIP")),
		version: firstThemeValue(*versionFlag, os.Getenv("MOTE_THEME_VERSION")),
		repo:    firstThemeValue(*repoFlag, os.Getenv("MOTE_THEME_REPO")),
		asset:   firstThemeValue(*assetFlag, os.Getenv("MOTE_THEME_ASSET")),
	}
	if opts.version == "" {
		if pinned := strings.TrimSpace(deps.themeVersion); pinned != "" && !strings.EqualFold(pinned, "latest") {
			opts.version = pinned
		} else {
			opts.version = "latest"
		}
	}
	if opts.repo == "" {
		opts.repo = themeDefaultRepo
	}
	if opts.asset == "" {
		opts.asset = themeDefaultAsset
	}

	dest, err := resolveThemeDest(opts.dest, opts.dataDir, deps)
	if err != nil {
		return err
	}

	if opts.file != "" {
		return installLocalTheme(opts.file, dest, stdout)
	}
	return installDownloadedTheme(deps, opts, dest, stdout)
}

func firstThemeValue(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

func resolveThemeDest(dest, dataDir string, deps themeRunnerDeps) (string, error) {
	if dest = strings.TrimSpace(dest); dest != "" {
		abs, err := filepath.Abs(dest)
		if err != nil {
			return "", fmt.Errorf("解析主题目录 %s: %w", dest, err)
		}
		return abs, nil
	}
	cfg, err := deps.loadConfig(strings.TrimSpace(dataDir))
	if err != nil {
		return "", fmt.Errorf("加载配置: %w", err)
	}
	exe := ""
	if deps.executable != nil {
		if path, err := deps.executable(); err == nil {
			exe = path
		}
	}
	dir := strings.TrimSpace(cfg.ThemesDirForExecutable(exe))
	if dir == "" {
		return "", errors.New("无法确定主题目录，请使用 --dest 指定")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("解析主题目录 %s: %w", dir, err)
	}
	return abs, nil
}

func installLocalTheme(path, dest string, stdout io.Writer) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("读取本地主题包 %s: %w", path, err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return fmt.Errorf("读取本地主题包信息 %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("本地主题包不是普通文件: %s", path)
	}
	manager := theme.NewManager(dest)
	t, replaced, err := manager.InstallZipExpecting(f, info.Size(), "")
	if err != nil {
		return fmt.Errorf("安装主题失败: %w", err)
	}
	printThemeInstalled(stdout, t, replaced)
	return nil
}

func installDownloadedTheme(deps themeRunnerDeps, opts themeInstallOptions, dest string, stdout io.Writer) error {
	tag, err := themeReleaseTag(opts.version)
	if err != nil {
		return err
	}
	if err := validateThemeRepo(opts.repo); err != nil {
		return err
	}
	if err := validateThemeAsset(opts.asset); err != nil {
		return err
	}
	directURL, err := themeReleaseURL(deps.githubBase, opts.repo, tag, opts.asset)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), deps.overallTimeout)
	defer cancel()
	data, err := downloadThemeZip(ctx, deps, directURL, themeProxyPrefixes())
	if err != nil {
		return err
	}

	manager := theme.NewManager(dest)
	t, replaced, err := manager.InstallZipExpecting(bytes.NewReader(data), int64(len(data)), themeOfficialID)
	if err != nil {
		return fmt.Errorf("安装主题失败: %w", err)
	}
	printThemeInstalled(stdout, t, replaced)
	return nil
}

func printThemeInstalled(w io.Writer, t theme.Theme, replaced bool) {
	action := "已安装"
	if replaced {
		action = "已更新"
	}
	fmt.Fprintf(w, "主题%s: %s (%s) 版本 %s\n", action, t.Name, t.ID, t.Version)
	fmt.Fprintf(w, "安装路径: %s\n", t.Path)
}

func validateThemeRepo(repo string) error {
	if len(repo) > 200 || !themeRepoPattern.MatchString(repo) {
		return fmt.Errorf("--repo 需为 owner/repo 格式（例如 %s）: %q", themeDefaultRepo, repo)
	}
	for _, segment := range strings.Split(repo, "/") {
		if segment == "." || segment == ".." {
			return fmt.Errorf("--repo 需为 owner/repo 格式（例如 %s）: %q", themeDefaultRepo, repo)
		}
	}
	return nil
}

func validateThemeAsset(asset string) error {
	if len(asset) > 128 || !themeAssetPattern.MatchString(asset) {
		return fmt.Errorf("--asset 需为 .zip 文件名: %q", asset)
	}
	return nil
}

// themeReleaseTag matches scripts/fetch-theme.sh: latest stays latest, and a
// specific release tag gets a leading "v" when the user omitted it.
func themeReleaseTag(raw string) (string, error) {
	tag := strings.TrimSpace(raw)
	if tag == "" || tag == "latest" {
		return "latest", nil
	}
	if !themeVersionPattern.MatchString(tag) || strings.Contains(tag, "..") {
		return "", fmt.Errorf("--version 标签格式无效: %q", raw)
	}
	if !strings.HasPrefix(tag, "v") {
		tag = "v" + tag
	}
	return tag, nil
}

func themeReleaseURL(base, repo, tag, asset string) (string, error) {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", fmt.Errorf("无效的下载基础地址: %q", base)
	}
	if tag == "latest" {
		return base + "/" + repo + "/releases/latest/download/" + asset, nil
	}
	return base + "/" + repo + "/releases/download/" + tag + "/" + asset, nil
}

// themeProxyPrefixes returns MOTE_PROXIES when explicitly set (an empty value
// means direct-only), otherwise the same default proxy list as the shell tool.
func themeProxyPrefixes() []string {
	if raw, ok := os.LookupEnv("MOTE_PROXIES"); ok {
		return strings.Fields(raw)
	}
	proxies := make([]string, len(themeDefaultProxies))
	copy(proxies, themeDefaultProxies)
	return proxies
}

func themeCandidateURLs(directURL string, proxies []string) []string {
	candidates := make([]string, 0, 1+len(proxies))
	candidates = append(candidates, directURL)
	for _, proxy := range proxies {
		proxy = strings.TrimSpace(proxy)
		if proxy == "" {
			continue
		}
		candidates = append(candidates, strings.TrimRight(proxy, "/")+"/"+directURL)
	}
	return candidates
}

func downloadThemeZip(ctx context.Context, deps themeRunnerDeps, directURL string, proxies []string) ([]byte, error) {
	candidates := themeCandidateURLs(directURL, proxies)
	userAgent := "Mote/" + strings.TrimSpace(deps.version)
	var lastErr error
	for _, candidate := range candidates {
		data, err := downloadThemeBytes(ctx, deps.httpClient, candidate, userAgent, deps.maxDownloadBytes)
		if err == nil {
			return data, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("没有可用的下载地址")
	}
	return nil, fmt.Errorf("主题下载失败（已尝试 %d 个地址）: %v；请检查网络连接，设置 MOTE_PROXIES 指定加速前缀，或使用 --file folio.zip 安装本地主题包", len(candidates), lastErr)
}

func downloadThemeBytes(ctx context.Context, client *http.Client, rawURL, userAgent string, maxBytes int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/octet-stream")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > maxBytes {
		return nil, errors.New(themeSizeLimitError(maxBytes))
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("读取响应失败: %w", err)
	}
	if int64(len(data)) > maxBytes {
		return nil, errors.New(themeSizeLimitError(maxBytes))
	}
	if len(data) == 0 {
		return nil, errors.New("响应内容为空")
	}
	return data, nil
}

func themeSizeLimitError(maxBytes int64) string {
	if maxBytes > 0 && maxBytes%(1<<20) == 0 {
		return fmt.Sprintf("主题包超过 %dMB 大小限制", maxBytes>>20)
	}
	return fmt.Sprintf("主题包超过 %d 字节大小限制", maxBytes)
}

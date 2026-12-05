// Command snapshot downloads the public offline snapshot from a running Mote
// instance and writes it atomically to frontend/snapshot.json.
//
// The backend keeps the previous snapshot when this command fails, so a broken
// deployment or a temporarily stopped Cloudflare Tunnel never replaces good
// fallback content with an error page or an empty document.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxSnapshotBytes = 128 << 20

func main() {
	base := flag.String("base", "http://127.0.0.1:8787", "Mote 站点地址，可带 /api/v1 前缀")
	out := flag.String("out", "frontend/snapshot.json", "快照输出路径")
	timeout := flag.Duration("timeout", 60*time.Second, "拉取超时")
	flag.Parse()

	if err := run(*base, *out, *timeout); err != nil {
		fmt.Fprintf(os.Stderr, "snapshot: %v\n", err)
		if _, statErr := os.Stat(*out); statErr == nil {
			fmt.Fprintf(os.Stderr, "旧快照保持不变：%s\n", *out)
		}
		os.Exit(1)
	}
}

func run(base, out string, timeout time.Duration) error {
	if timeout <= 0 {
		return errors.New("-timeout 必须大于 0")
	}
	endpoint, err := snapshotEndpoint(base)
	if err != nil {
		return err
	}

	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "mote-snapshot/1")

	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("请求 %s 失败: %w", endpoint, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxSnapshotBytes+1))
	if err != nil {
		return fmt.Errorf("读取响应失败: %w", err)
	}
	if len(body) > maxSnapshotBytes {
		return fmt.Errorf("快照超过 %d MiB，已拒绝写入", maxSnapshotBytes>>20)
	}
	if resp.StatusCode != http.StatusOK {
		message := strings.TrimSpace(string(body))
		if len(message) > 300 {
			message = message[:300] + "…"
		}
		if message == "" {
			message = http.StatusText(resp.StatusCode)
		}
		return fmt.Errorf("后端返回 HTTP %d：%s", resp.StatusCode, message)
	}

	var meta struct {
		Version     int   `json:"version"`
		GeneratedAt int64 `json:"generated_at"`
		Site        *struct {
			Site *struct {
				Private bool `json:"private"`
			} `json:"site"`
		} `json:"site"`
	}
	if err := json.Unmarshal(body, &meta); err != nil {
		return fmt.Errorf("响应不是合法 JSON: %w", err)
	}
	if meta.Version != 1 {
		return fmt.Errorf("不支持的快照版本 %d", meta.Version)
	}
	if meta.Site == nil {
		return errors.New("快照缺少 site 字段")
	}
	if meta.Site.Site != nil && meta.Site.Site.Private {
		return errors.New("站点处于私有模式，拒绝把含私有内容的快照写入前端")
	}

	if err := writeAtomic(out, body); err != nil {
		return err
	}
	fmt.Printf("snapshot: 已更新 %s（%d 字节，generated_at=%d）\n", out, len(body), meta.GeneratedAt)
	return nil
}

func snapshotEndpoint(base string) (string, error) {
	base = strings.TrimSpace(base)
	if base == "" {
		return "", errors.New("-base 不能为空")
	}
	if !strings.Contains(base, "://") {
		base = "http://" + base
	}
	u, err := url.Parse(base)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("无效的 -base：%s", base)
	}
	p := strings.TrimRight(u.Path, "/")
	switch {
	case strings.HasSuffix(p, "/api/v1/snapshot"):
		// Already a complete endpoint.
	case strings.HasSuffix(p, "/api/v1"):
		p += "/snapshot"
	case strings.HasSuffix(p, "/api"):
		p += "/v1/snapshot"
	default:
		p += "/api/v1/snapshot"
	}
	u.Path = p
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

func writeAtomic(path string, body []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建目录 %s 失败: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".mote-snapshot-*.json")
	if err != nil {
		return fmt.Errorf("创建临时文件失败: %w", err)
	}
	tmpName := tmp.Name()
	remove := true
	defer func() {
		if remove {
			_ = os.Remove(tmpName)
		}
	}()

	data := body
	if !bytes.HasSuffix(data, []byte("\n")) {
		data = append(data, '\n')
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("写入临时文件失败: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("同步临时文件失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("关闭临时文件失败: %w", err)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return fmt.Errorf("设置快照权限失败: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("替换快照失败: %w", err)
	}
	remove = false
	return nil
}

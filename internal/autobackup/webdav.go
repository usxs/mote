package autobackup

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"
)

const remoteUserAgent = "Mote-AutoBackup/1.0 (+https://github.com/usxs/mote)"

// newRemoteHTTPClient follows same-origin redirects for safe methods only, so
// Authorization headers are never forwarded to another host and WebDAV
// write/delete requests are not silently rewritten into GET.
func newRemoteHTTPClient() *http.Client {
	return &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			if len(via) > 0 && !sameOrigin(req.URL, via[0].URL) {
				return http.ErrUseLastResponse
			}
			if len(via) > 0 {
				orig := via[0]
				if (orig.Method != http.MethodGet && orig.Method != http.MethodHead) || req.Method != orig.Method {
					return errors.New("WebDAV 写入请求不支持会改变请求方法的重定向")
				}
			}
			return nil
		},
	}
}

func sameOrigin(a, b *url.URL) bool {
	return strings.EqualFold(a.Scheme, b.Scheme) && strings.EqualFold(a.Host, b.Host)
}

// WebDAVRemote is a WebDAV backup target.
type WebDAVRemote struct {
	cfg    WebDAVConfig
	client *http.Client
	base   *url.URL
}

func NewWebDAVRemote(cfg WebDAVConfig) (*WebDAVRemote, error) {
	u, err := validateHTTPURL(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("WebDAV 地址无效：%v", err)
	}
	if cfg.Directory == "" {
		cfg.Directory = DefaultWebDAVDir
	}
	dir, err := normalizeWebDAVDir(cfg.Directory)
	if err != nil {
		return nil, err
	}
	cfg.Directory = dir
	return &WebDAVRemote{cfg: cfg, client: newRemoteHTTPClient(), base: u}, nil
}

func (w *WebDAVRemote) endpointURL(name string) string {
	u := *w.base
	p := strings.TrimRight(u.Path, "/") + w.cfg.Directory
	if name != "" {
		p = path.Join(p, name)
	} else {
		p = path.Clean(p)
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	u.Path = p
	u.RawPath = ""
	return u.String()
}

func (w *WebDAVRemote) dirURL(segments []string) string {
	u := *w.base
	p := strings.TrimRight(u.Path, "/")
	for _, seg := range segments {
		p += "/" + seg
	}
	if p == "" {
		p = "/"
	}
	u.Path = p
	u.RawPath = ""
	return u.String()
}

func (w *WebDAVRemote) newRequest(ctx context.Context, method, rawURL string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", remoteUserAgent)
	if w.cfg.Username != "" || w.cfg.Password != "" {
		req.SetBasicAuth(w.cfg.Username, w.cfg.Password)
	}
	return req, nil
}

func (w *WebDAVRemote) do(ctx context.Context, method, rawURL string, body io.Reader, headers map[string]string) (*http.Response, error) {
	req, err := w.newRequest(ctx, method, rawURL, body)
	if err != nil {
		return nil, errors.New("WebDAV 请求创建失败")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := w.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("WebDAV %s 请求失败：%v", method, sanitizeWebDAVError(err, w.cfg.Password))
	}
	return resp, nil
}

func sanitizeWebDAVError(err error, secret string) string {
	return SanitizeString(err.Error(), secret)
}

func drainClose(resp *http.Response) {
	if resp == nil || resp.Body == nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	_ = resp.Body.Close()
}

func webdavStatusError(action string, status int) error {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("WebDAV %s失败：认证失败或没有权限（HTTP %d）", action, status)
	case http.StatusNotFound:
		return fmt.Errorf("WebDAV %s失败：远程路径不存在（HTTP %d）", action, status)
	case http.StatusConflict:
		return fmt.Errorf("WebDAV %s失败：远程目录不可写或父目录不存在（HTTP %d）", action, status)
	default:
		return fmt.Errorf("WebDAV %s失败（HTTP %d）", action, status)
	}
}

func (w *WebDAVRemote) putFile(ctx context.Context, rawURL, localPath string, size int64) error {
	f, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer f.Close()
	req, err := w.newRequest(ctx, http.MethodPut, rawURL, f)
	if err != nil {
		return errors.New("WebDAV 上传请求创建失败")
	}
	req.ContentLength = size
	req.Header.Set("Content-Type", "application/zip")
	resp, err := w.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("WebDAV 上传请求失败：%v", sanitizeWebDAVError(err, w.cfg.Password))
	}
	defer drainClose(resp)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return webdavStatusError("上传", resp.StatusCode)
	}
	return nil
}

func (w *WebDAVRemote) putBytes(ctx context.Context, rawURL string, data []byte) error {
	req, err := w.newRequest(ctx, http.MethodPut, rawURL, bytes.NewReader(data))
	if err != nil {
		return errors.New("WebDAV 上传请求创建失败")
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := w.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("WebDAV 上传请求失败：%v", sanitizeWebDAVError(err, w.cfg.Password))
	}
	defer drainClose(resp)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return webdavStatusError("上传", resp.StatusCode)
	}
	return nil
}

// Upload writes a same-directory temporary object, atomically MOVEs it over
// the final name, and falls back to a direct final PUT when MOVE is unsupported.
func (w *WebDAVRemote) Upload(ctx context.Context, localPath, name string) error {
	if !ManagedName(name) {
		return errors.New("备份文件名无效")
	}
	info, err := os.Stat(localPath)
	if err != nil {
		return fmt.Errorf("读取本地备份失败：%v", err)
	}
	if err := w.ensureDirectory(ctx); err != nil {
		return err
	}
	finalURL := w.endpointURL(name)
	tempName := "." + name + "." + randomHex(6) + ".uploading"
	tempURL := w.endpointURL(tempName)
	tempExists := true
	defer func() {
		if tempExists {
			w.deleteBestEffort(tempURL)
		}
	}()
	if err := w.putFile(ctx, tempURL, localPath, info.Size()); err != nil {
		return err
	}

	moveReq, err := w.newRequest(ctx, "MOVE", tempURL, nil)
	if err != nil {
		return errors.New("WebDAV 移动请求创建失败")
	}
	moveReq.Header.Set("Destination", finalURL)
	moveReq.Header.Set("Overwrite", "T")
	resp, err := w.client.Do(moveReq)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("WebDAV 移动到最终文件失败：%v", sanitizeWebDAVError(err, w.cfg.Password))
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	_ = resp.Body.Close()
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		tempExists = false
	case resp.StatusCode == http.StatusMethodNotAllowed || resp.StatusCode == http.StatusNotImplemented:
		// Fallback: delete the temporary object, then PUT the final path.
		if err := w.deleteObject(ctx, tempURL); err != nil && !errors.Is(err, errObjectNotFound) {
			return err
		}
		tempExists = false
		if err := w.putFile(ctx, finalURL, localPath, info.Size()); err != nil {
			w.deleteBestEffort(finalURL)
			return err
		}
	default:
		return webdavStatusError("移动到最终文件", resp.StatusCode)
	}

	// Best-effort existence and size verification. Unsupported HEAD is ignored.
	headReq, err := w.newRequest(ctx, http.MethodHead, finalURL, nil)
	if err == nil {
		headResp, headErr := w.client.Do(headReq)
		if headErr == nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(headResp.Body, 1<<20))
			_ = headResp.Body.Close()
			code := headResp.StatusCode
			switch {
			case code >= 200 && code < 300:
				if headResp.ContentLength >= 0 && headResp.ContentLength != info.Size() {
					return fmt.Errorf("WebDAV 上传校验失败：文件大小不一致（期望 %d，实际 %d）", info.Size(), headResp.ContentLength)
				}
			case code == http.StatusNotFound:
				return errors.New("WebDAV 上传校验失败：未找到已上传的最终文件（HTTP 404）")
			}
		}
	}
	return nil
}

var errObjectNotFound = errors.New("object not found")

func (w *WebDAVRemote) deleteObject(ctx context.Context, rawURL string) error {
	resp, err := w.do(ctx, http.MethodDelete, rawURL, nil, nil)
	if err != nil {
		return err
	}
	defer drainClose(resp)
	if resp.StatusCode == http.StatusNotFound {
		return errObjectNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return webdavStatusError("删除", resp.StatusCode)
	}
	return nil
}

func (w *WebDAVRemote) deleteBestEffort(rawURL string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	resp, err := w.do(ctx, http.MethodDelete, rawURL, nil, nil)
	if err == nil {
		drainClose(resp)
	}
}

func (w *WebDAVRemote) DeleteBackup(ctx context.Context, name string) error {
	if !ManagedName(name) {
		return errors.New("备份文件名无效")
	}
	err := w.deleteObject(ctx, w.endpointURL(name))
	if errors.Is(err, errObjectNotFound) {
		return nil
	}
	return err
}

type davMultistatus struct {
	Responses []davResponse `xml:"response"`
}

type davResponse struct {
	Href     string        `xml:"href"`
	Propstat []davPropstat `xml:"propstat"`
}

type davPropstat struct {
	Prop   davProp `xml:"prop"`
	Status string  `xml:"status"`
}

type davProp struct {
	ResourceType davResourceType `xml:"resourcetype"`
	Length       string          `xml:"getcontentlength"`
}

type davResourceType struct {
	Collection *struct{} `xml:"collection"`
}

func (w *WebDAVRemote) ListBackups(ctx context.Context) ([]string, error) {
	rawURL := w.endpointURL("")
	body := `<?xml version="1.0" encoding="utf-8"?><d:propfind xmlns:d="DAV:"><d:prop><d:resourcetype/><d:getcontentlength/></d:prop></d:propfind>`
	req, err := w.newRequest(ctx, "PROPFIND", rawURL, strings.NewReader(body))
	if err != nil {
		return nil, errors.New("WebDAV 列表请求创建失败")
	}
	req.Header.Set("Depth", "1")
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	resp, err := w.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("WebDAV 读取远程备份列表失败：%v", sanitizeWebDAVError(err, w.cfg.Password))
	}
	defer resp.Body.Close()
	if resp.StatusCode != 207 && resp.StatusCode != 200 {
		return nil, webdavStatusError("读取远程备份列表", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("WebDAV 读取远程备份列表失败：%v", sanitizeWebDAVError(err, w.cfg.Password))
	}
	var ms davMultistatus
	if err := xml.Unmarshal(data, &ms); err != nil {
		return nil, errors.New("WebDAV 返回的目录列表格式无法解析")
	}
	dirURL, _ := url.Parse(rawURL)
	dirPath := path.Clean(dirURL.Path)
	var out []string
	for _, r := range ms.Responses {
		collection := false
		for _, ps := range r.Propstat {
			if ps.Prop.ResourceType.Collection != nil {
				collection = true
			}
		}
		if collection {
			continue
		}
		href := strings.TrimSpace(r.Href)
		if href == "" {
			continue
		}
		hu, err := url.Parse(href)
		if err != nil {
			continue
		}
		p := hu.Path
		if !strings.HasPrefix(p, "/") {
			if resolved, err := dirURL.Parse(href); err == nil {
				p = resolved.Path
			}
		}
		p = path.Clean(p)
		if path.Dir(p) != dirPath {
			continue
		}
		name, err := url.PathUnescape(path.Base(hu.Path))
		if err != nil {
			name = path.Base(p)
		}
		if ManagedName(name) {
			out = append(out, name)
		}
	}
	return out, nil
}

// Test creates the remote directory, uploads a random probe, and deletes it.
func (w *WebDAVRemote) Test(ctx context.Context) error {
	if err := w.ensureDirectory(ctx); err != nil {
		return err
	}
	probeName := ".mote-probe-" + randomHex(10) + ".tmp"
	probeURL := w.endpointURL(probeName)
	data := []byte("mote-webdav-probe-" + randomHex(8))
	if err := w.putBytes(ctx, probeURL, data); err != nil {
		return err
	}
	defer w.deleteBestEffort(probeURL)
	if err := w.deleteObject(ctx, probeURL); err != nil && !errors.Is(err, errObjectNotFound) {
		return fmt.Errorf("WebDAV 探测对象清理失败：%v", err)
	}
	return nil
}

func (w *WebDAVRemote) ensureDirectory(ctx context.Context) error {
	raw := strings.Trim(w.cfg.Directory, "/")
	if raw == "" {
		return nil
	}
	segments := strings.Split(raw, "/")
	// WebDAV MKCOL is not recursive; create each managed directory segment.
	for i := range segments {
		if segments[i] == "" {
			continue
		}
		u := w.dirURL(segments[:i+1])
		resp, err := w.do(ctx, "MKCOL", u, nil, nil)
		if err != nil {
			return err
		}
		drainClose(resp)
		switch resp.StatusCode {
		case http.StatusCreated, http.StatusOK, http.StatusNoContent, http.StatusMethodNotAllowed:
			// 405 usually means the collection already exists.
		default:
			return webdavStatusError("创建远程目录", resp.StatusCode)
		}
	}
	return nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

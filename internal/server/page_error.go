package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/usxs/mote/internal/store"
)

// pageError is a typed public-page failure. The HTTP handler turns it into a
// real error response with the matching status code instead of returning 200
// with an error fragment inside the normal page shell.
type pageError struct {
	Status  int
	Title   string
	Message string
	Err     error
}

func (e *pageError) Error() string {
	if e == nil {
		return ""
	}
	if e.Err != nil {
		return fmt.Sprintf("page error %d: %v", e.Status, e.Err)
	}
	return fmt.Sprintf("page error %d: %s", e.Status, e.Title)
}

func (e *pageError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func errPageStatus(status int) *pageError {
	title, message := pageErrorCopy(status)
	return &pageError{Status: status, Title: title, Message: message}
}

func errPageNotFound() *pageError {
	return errPageStatus(http.StatusNotFound)
}

func errPageUnavailable(err error) *pageError {
	title, message := pageErrorCopy(http.StatusServiceUnavailable)
	return &pageError{Status: http.StatusServiceUnavailable, Title: title, Message: message, Err: err}
}

func pageErrorFrom(err error) *pageError {
	if err == nil {
		return nil
	}
	var pageErr *pageError
	if errors.As(err, &pageErr) {
		return pageErr
	}
	if errors.Is(err, store.ErrNotFound) {
		return errPageNotFound()
	}
	if pageErrorIsTransient(err) {
		return errPageUnavailable(err)
	}
	title, message := pageErrorCopy(http.StatusInternalServerError)
	return &pageError{Status: http.StatusInternalServerError, Title: title, Message: message, Err: err}
}

func pageErrorIsTransient(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	message := strings.ToLower(err.Error())
	for _, needle := range []string{
		"connection refused",
		"connection reset",
		"broken pipe",
		"no such host",
		"i/o timeout",
		"network is unreachable",
		"database is locked",
		"database table is locked",
		"too many connections",
		"server has gone away",
		"database or disk is full",
		"unavailable",
	} {
		if strings.Contains(message, needle) {
			return true
		}
	}
	return false
}

func pageErrorCopy(status int) (string, string) {
	switch status {
	case http.StatusUnauthorized:
		return "需要访问权限", "站点当前为私有模式，仅管理员可以访问。"
	case http.StatusForbidden:
		return "访问被拒绝", "当前访问地址已被站点管理员限制。"
	case http.StatusNotFound:
		return "页面不存在", "你访问的页面不存在或已被移除。"
	case http.StatusRequestTimeout, http.StatusTooEarly:
		return "请求超时", "请求没有在预期时间内完成，请稍后重试。"
	case http.StatusTooManyRequests:
		return "请求过于频繁", "访问过于频繁，请稍后再试。"
	case http.StatusBadGateway:
		return "上游服务不可用", "站点依赖的上游服务暂时不可用，请稍后重试。"
	case http.StatusServiceUnavailable:
		return "服务暂时不可用", "数据库或后端服务暂时不可用，请稍后重试。"
	case http.StatusGatewayTimeout:
		return "上游服务超时", "站点依赖的上游服务响应超时，请稍后重试。"
	case http.StatusInternalServerError:
		return "服务器出错了", "服务器处理请求时遇到问题，请稍后重试。"
	default:
		return "加载失败", "页面暂时无法加载，请稍后重试。"
	}
}

// writeErrorPage renders the independent public error template with real HTTP
// status, noindex headers and no dependency on the browser app or public API.
func (s *Server) writeErrorPage(w http.ResponseWriter, r *http.Request, sc SiteConfig, status int, title, message string) {
	if status < http.StatusBadRequest {
		status = http.StatusInternalServerError
	}
	if strings.TrimSpace(title) == "" || strings.TrimSpace(message) == "" {
		title, message = pageErrorCopy(status)
	}
	if strings.TrimSpace(sc.Title) == "" {
		sc.Title = "Mote"
	}
	if strings.TrimSpace(sc.Language) == "" {
		sc.Language = "zh-CN"
	}

	view := seoView{
		Title:       title + " · " + sc.Title,
		Description: message,
		Type:        "website",
		Lang:        sc.Language,
		Base:        s.seoBase(r, sc),
		NoIndex:     true,
		Status:      status,
		Section:     "error",
	}
	data := injectSEO(s.errorPageHTML(), sc.Language, s.seoHead(view, sc))
	branding := sc
	if !s.moduleEnabled("newsletter") {
		branding.NewsletterFormEnabled = false
	}
	data = injectBranding(data, branding)
	replacements := map[string]string{
		"{{MOTE_ERROR_CODE}}":    strconv.Itoa(status),
		"{{MOTE_ERROR_TITLE}}":   title,
		"{{MOTE_ERROR_MESSAGE}}": message,
	}
	for marker, value := range replacements {
		data = bytes.ReplaceAll(data, []byte(marker), []byte(html.EscapeString(value)))
	}
	data = injectMenu(data, s.visibleMenu())

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

func (s *Server) errorPageHTML() []byte {
	root := s.activeFrontendRoot()
	if root != nil {
		if data, err := fs.ReadFile(root, "error.html"); err == nil {
			return data
		}
	}
	// An older external theme may not ship error.html yet. Fall back to the
	// embedded default template so a real status page is still available.
	if s.frontend != nil {
		if data, err := fs.ReadFile(s.frontend, "error.html"); err == nil {
			return data
		}
	}
	return []byte(defaultErrorHTML)
}

const defaultErrorHTML = `<!doctype html>
<html lang="zh-CN" data-seo-lang>
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<!--seo:start--><title>加载失败</title><!--seo:end-->
<link rel="stylesheet" href="/assets/mote/fonts/fonts.css?v=1.0.4">
<style>body{font-family:'Inter Variable','Noto Sans SC Variable',sans-serif;font-synthesis-weight:none;max-width:680px;margin:12vh auto;padding:0 24px;line-height:1.7;color:#2b2622;background:#f7f3ea}a{color:#b0492d}.code{font-family:ui-monospace,monospace;color:#8a8178;font-size:13px}h1{font-family:'Smiley Sans','Inter Variable','Noto Sans SC Variable',sans-serif;font-weight:400;font-size:32px;line-height:1.2;margin:8px 0 12px}.mark{width:52px;height:52px;border:1px solid #d9d0c4;border-radius:50%;display:grid;place-items:center;font-size:22px;margin:22px 0}</style>
</head>
<body>
<main>
<p class="code">HTTP {{MOTE_ERROR_CODE}}</p>
<div class="mark">!</div>
<h1>{{MOTE_ERROR_TITLE}}</h1>
<p>{{MOTE_ERROR_MESSAGE}}</p>
<p><a href="/">返回首页</a> · <a href="/search">搜索内容</a></p>
</main>
</body>
</html>`

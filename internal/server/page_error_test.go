package server

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/usxs/mote/internal/store"
)

func TestPageErrorFrom(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		{name: "not found", err: store.ErrNotFound, want: http.StatusNotFound},
		{name: "deadline", err: context.DeadlineExceeded, want: http.StatusServiceUnavailable},
		{name: "connection refused", err: errors.New("dial tcp: connect: connection refused"), want: http.StatusServiceUnavailable},
		{name: "database locked", err: errors.New("database is locked"), want: http.StatusServiceUnavailable},
		{name: "unknown", err: errors.New("boom"), want: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pageErrorFrom(tt.err).Status; got != tt.want {
				t.Fatalf("status = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestWriteErrorPageUsesRealStatusAndErrorTemplate(t *testing.T) {
	front := fstest.MapFS{
		"error.html": &fstest.MapFile{Data: []byte(`<!doctype html><html lang="zh-CN" data-seo-lang><head><!--seo:start--><title>fallback</title><!--seo:end--></head><body><main id="main">HTTP {{MOTE_ERROR_CODE}} {{MOTE_ERROR_TITLE}} {{MOTE_ERROR_MESSAGE}}</main></body></html>`), Mode: fs.FileMode(0o444)},
	}
	s := &Server{frontend: front}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "https://example.com/post/missing", nil)
	s.writeErrorPage(rec, req, SiteConfig{Title: "测试站", Language: "zh-CN", SiteURL: "https://example.com"}, http.StatusNotFound, "", "")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if got := rec.Header().Get("X-Robots-Tag"); !strings.Contains(got, "noindex") {
		t.Fatalf("X-Robots-Tag = %q", got)
	}
	body := rec.Body.String()
	for _, want := range []string{"HTTP", "404", "页面不存在"} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
	if strings.Contains(body, "assets/app.js") {
		t.Fatal("error page must not load the SPA")
	}
}

func TestRenderHomeWithoutStoreIs503(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodGet, "https://example.com/", nil)
	_, err := s.renderHome(req, SiteConfig{Title: "测试站", Description: "desc", PostsPerPage: 10})
	if err == nil {
		t.Fatal("expected an error when the store is unavailable")
	}
	if got := pageErrorFrom(err).Status; got != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", got)
	}
}

func TestWriteErrorPageUsesUploadedBrandLogo(t *testing.T) {
	s := &Server{frontend: os.DirFS("../../frontend")}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "https://example.com/missing", nil)
	s.writeErrorPage(rec, req, SiteConfig{
		Title:       "StarSpace",
		Description: "日常折腾记录。",
		Language:    "zh-CN",
		SiteURL:     "https://example.com",
		Logo:        "/media/logo.png",
	}, http.StatusNotFound, "", "")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`class="brand-logo" id="brand-logo">`,
		`id="brand-logo-img" src="/media/logo.png"`,
		`class="brand-mark" id="brand-mark" aria-hidden="true" hidden>`,
		`class="state-brand-logo" src="/media/logo.png"`,
		`class="state-brand-mark" aria-hidden="true" hidden>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("error page with logo missing %q\n%s", want, body)
		}
	}
	if strings.Contains(body, "{{MOTE_") {
		t.Errorf("error page still has unreplaced branding placeholders\n%s", body)
	}

	withoutLogo := httptest.NewRecorder()
	s.writeErrorPage(withoutLogo, req, SiteConfig{Title: "StarSpace", Language: "zh-CN", SiteURL: "https://example.com"}, http.StatusNotFound, "", "")
	body = withoutLogo.Body.String()
	for _, want := range []string{
		`class="brand-logo" id="brand-logo" hidden>`,
		`class="brand-mark" id="brand-mark" aria-hidden="true">S</span>`,
		`class="state-brand-mark" aria-hidden="true">S</span>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("error page without logo missing %q\n%s", want, body)
		}
	}
}

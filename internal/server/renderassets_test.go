package server_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRenderAssetsAreServedAtStableRoot(t *testing.T) {
	// Even when the admin console is mounted under a custom path, shared
	// renderer assets stay available at /assets/mote/.
	srv := newTestServerAt(t, "custom-panel")
	cases := []struct {
		path        string
		contentType string
		cache       string
		body        string
	}{
		{"/assets/mote/mote-markdown.js", "javascript", "no-cache", "window.MoteMarkdown"},
		{"/assets/mote/mote-markdown.css", "text/css", "no-cache", ".math-block"},
		{"/assets/mote/vendor/katex/katex.min.js", "javascript", "immutable", "katex"},
		{"/assets/mote/vendor/katex/katex.min.css", "text/css", "immutable", ".katex"},
		{"/assets/mote/vendor/mermaid/mermaid.min.js", "javascript", "immutable", "mermaid"},
		{"/assets/mote/fonts/fonts.css?v=1.0.5", "text/css", "immutable", "@font-face"},
		{"/assets/mote/fonts/fonts.css", "text/css", "no-cache", "@font-face"},
		{"/assets/mote/fonts/files/inter-latin-wght-normal.woff2", "font/woff2", "immutable", ""},
		{"/assets/mote/fonts/licenses/OFL-Inter.txt", "text/plain", "no-cache", "SIL Open Font License"},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
			}
			if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, tc.contentType) {
				t.Fatalf("Content-Type = %q, want %q", ct, tc.contentType)
			}
			if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, tc.cache) {
				t.Fatalf("Cache-Control = %q, want %q", cc, tc.cache)
			}
			body, _ := io.ReadAll(rec.Body)
			if tc.body != "" && !strings.Contains(string(body), tc.body) {
				t.Fatalf("body does not contain %q", tc.body)
			}
		})
	}
}

func TestMarkdownStylesheetAlignsTableCells(t *testing.T) {
	srv := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/assets/mote/mote-markdown.css", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, selector := range []string{
		`.preview-content th[align="center"]`,
		`.preview-content td[align="center"]`,
		`.preview-content th[align="right"]`,
		`.preview-content td[align="right"]`,
		`.prose th[align="center"]`,
		`.prose td[align="center"]`,
		`.prose th[align="right"]`,
		`.prose td[align="right"]`,
	} {
		if !strings.Contains(body, selector) {
			t.Errorf("stylesheet does not contain %q", selector)
		}
	}
}

func TestRenderAssetsMissingIsNotFound(t *testing.T) {
	srv := newTestServer(t)
	for _, p := range []string{
		"/assets/mote/missing.js",
		"/assets/mote/",
	} {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s status = %d, want 404", p, rec.Code)
		}
	}
}

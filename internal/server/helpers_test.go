package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientIPIgnoresUntrustedProxyHeaders(t *testing.T) {
	t.Setenv("MOTE_TRUSTED_PROXIES", "")
	req := httptest.NewRequest(http.MethodGet, "/api/v1/site", nil)
	req.RemoteAddr = "198.51.100.10:12345"
	req.Header.Set("CF-Connecting-IP", "203.0.113.5")
	req.Header.Set("X-Real-IP", "203.0.113.6")
	req.Header.Set("X-Forwarded-For", "203.0.113.7")
	if got := clientIP(req); got != "198.51.100.10" {
		t.Fatalf("clientIP() = %q, want 198.51.100.10", got)
	}
}

func TestClientIPTrustedProxyUsesForwardedChain(t *testing.T) {
	t.Setenv("MOTE_TRUSTED_PROXIES", "10.0.0.1/32")
	req := httptest.NewRequest(http.MethodGet, "/api/v1/site", nil)
	req.RemoteAddr = "10.0.0.1:12345"
	req.Header.Set("X-Forwarded-For", "192.0.2.99, 198.51.100.20, 10.0.0.1")
	if got := clientIP(req); got != "198.51.100.20" {
		t.Fatalf("trusted XFF clientIP() = %q, want 198.51.100.20", got)
	}
}

func TestClientIPTrustedProxyIgnoresForgedLeftHopsAndCFHeader(t *testing.T) {
	t.Setenv("MOTE_TRUSTED_PROXIES", "127.0.0.1")
	req := httptest.NewRequest(http.MethodGet, "/api/v1/site", nil)
	req.RemoteAddr = "127.0.0.1:54321"
	req.Header.Set("CF-Connecting-IP", "203.0.113.5")
	req.Header.Set("X-Forwarded-For", "203.0.113.1, 198.51.100.10")
	if got := clientIP(req); got != "198.51.100.10" {
		t.Fatalf("clientIP() = %q, want 198.51.100.10", got)
	}
}

func TestClientIPTrustedProxyFallsBackToRealIP(t *testing.T) {
	t.Setenv("MOTE_TRUSTED_PROXIES", "127.0.0.1/32, ::1")
	req := httptest.NewRequest(http.MethodGet, "/api/v1/site", nil)
	req.RemoteAddr = "[::1]:54321"
	req.Header.Set("CF-Connecting-IP", "203.0.113.5")
	req.Header.Set("X-Real-IP", "198.51.100.10")
	if got := clientIP(req); got != "198.51.100.10" {
		t.Fatalf("clientIP() = %q, want 198.51.100.10", got)
	}
}

func TestClientIPTrustedProxyWithNoHeadersReturnsPeer(t *testing.T) {
	t.Setenv("MOTE_TRUSTED_PROXIES", "127.0.0.1/32")
	req := httptest.NewRequest(http.MethodGet, "/api/v1/site", nil)
	req.RemoteAddr = "127.0.0.1:54321"
	req.Header.Set("CF-Connecting-IP", "203.0.113.5")
	if got := clientIP(req); got != "127.0.0.1" {
		t.Fatalf("clientIP() = %q, want 127.0.0.1", got)
	}
}

func TestRequestSchemeIgnoresUntrustedForwardedProto(t *testing.T) {
	t.Setenv("MOTE_TRUSTED_PROXIES", "")
	req := httptest.NewRequest(http.MethodGet, "/api/v1/site", nil)
	req.RemoteAddr = "198.51.100.10:12345"
	req.Header.Set("X-Forwarded-Proto", "https")
	if got := requestScheme(req); got != "http" {
		t.Fatalf("requestScheme() = %q, want http", got)
	}
	if got := requestBaseURL(req); got != "http://"+req.Host {
		t.Fatalf("requestBaseURL() = %q, want %q", got, "http://"+req.Host)
	}
}

func TestRequestSchemeTrustedProxyHonorsForwardedProto(t *testing.T) {
	t.Setenv("MOTE_TRUSTED_PROXIES", "10.0.0.1/32")
	req := httptest.NewRequest(http.MethodGet, "/api/v1/site", nil)
	req.RemoteAddr = "10.0.0.1:12345"
	req.Header.Set("X-Forwarded-Proto", "https")
	if got := requestScheme(req); got != "https" {
		t.Fatalf("requestScheme() = %q, want https", got)
	}
}

func TestRequestSchemeTrustedProxyRejectsBogusProto(t *testing.T) {
	t.Setenv("MOTE_TRUSTED_PROXIES", "10.0.0.1/32")
	req := httptest.NewRequest(http.MethodGet, "/api/v1/site", nil)
	req.RemoteAddr = "10.0.0.1:12345"
	req.Header.Set("X-Forwarded-Proto", "gopher")
	if got := requestScheme(req); got != "http" {
		t.Fatalf("requestScheme() = %q, want http", got)
	}
}

func TestRequestOriginIgnoresUntrustedForwardedHost(t *testing.T) {
	t.Setenv("MOTE_TRUSTED_PROXIES", "")
	req := httptest.NewRequest(http.MethodGet, "/api/auth/passkey/login/begin", nil)
	req.RemoteAddr = "198.51.100.10:12345"
	req.Host = "blog.example.com"
	req.Header.Set("X-Forwarded-Host", "evil.example")
	req.Header.Set("X-Forwarded-Proto", "https")
	if got := requestOrigin(req); got != "http://blog.example.com" {
		t.Fatalf("requestOrigin() = %q, want http://blog.example.com", got)
	}
}

func TestRequestOriginTrustedProxyHonorsForwardedHost(t *testing.T) {
	t.Setenv("MOTE_TRUSTED_PROXIES", "10.0.0.1/32")
	req := httptest.NewRequest(http.MethodGet, "/api/auth/passkey/login/begin", nil)
	req.RemoteAddr = "10.0.0.1:12345"
	req.Host = "internal:8080"
	req.Header.Set("X-Forwarded-Host", "blog.example.com")
	req.Header.Set("X-Forwarded-Proto", "https")
	if got := requestOrigin(req); got != "https://blog.example.com" {
		t.Fatalf("requestOrigin() = %q, want https://blog.example.com", got)
	}
}

func TestRequestOriginPrefersBrowserOriginHeader(t *testing.T) {
	t.Setenv("MOTE_TRUSTED_PROXIES", "")
	req := httptest.NewRequest(http.MethodGet, "/api/auth/passkey/login/begin", nil)
	req.RemoteAddr = "198.51.100.10:12345"
	req.Host = "blog.example.com"
	req.Header.Set("Origin", "https://blog.example.com")
	if got := requestOrigin(req); got != "https://blog.example.com" {
		t.Fatalf("requestOrigin() = %q, want https://blog.example.com", got)
	}
}

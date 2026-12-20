package safehttp

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func stubResponse(status int, body string, contentLength int64) *http.Response {
	return &http.Response{
		StatusCode:    status,
		Status:        fmt.Sprintf("%d %s", status, http.StatusText(status)),
		Header:        make(http.Header),
		Body:          io.NopCloser(strings.NewReader(body)),
		ContentLength: contentLength,
	}
}

func stubDialAndLookup(t *testing.T, lookup func(context.Context, string) ([]net.IPAddr, error), dial func(context.Context, string, string) (net.Conn, error)) {
	t.Helper()
	oldLookup, oldDial := lookupIP, dialIP
	if lookup != nil {
		lookupIP = lookup
	}
	if dial != nil {
		dialIP = dial
	}
	t.Cleanup(func() {
		lookupIP = oldLookup
		dialIP = oldDial
	})
}

func withStubClient(t *testing.T, rt http.RoundTripper) {
	t.Helper()
	old := newClient
	newClient = func(opts Options) *http.Client {
		return &http.Client{Transport: rt}
	}
	t.Cleanup(func() { newClient = old })
}

func TestNewClientDefaults(t *testing.T) {
	client := NewClient(Options{})
	if client.Timeout != 30*time.Second {
		t.Fatalf("Timeout = %v, want 30s", client.Timeout)
	}
	lt, ok := client.Transport.(*limitTransport)
	if !ok {
		t.Fatalf("Transport = %T, want *limitTransport", client.Transport)
	}
	if lt.maxBytes != defaultDownloadMaxBytes {
		t.Fatalf("maxBytes = %d, want %d", lt.maxBytes, defaultDownloadMaxBytes)
	}
	tr, ok := lt.base.(*http.Transport)
	if !ok {
		t.Fatalf("base transport = %T, want *http.Transport", lt.base)
	}
	if tr.Proxy != nil {
		t.Fatal("Proxy must be nil")
	}
	if tr.DialContext == nil {
		t.Fatal("DialContext must be set")
	}
	if tr.TLSClientConfig == nil || tr.TLSClientConfig.MinVersion != tls.VersionTLS12 {
		t.Fatalf("TLSClientConfig = %+v, want MinVersion TLS1.2", tr.TLSClientConfig)
	}
	if tr.TLSClientConfig.ServerName != "" {
		t.Fatalf("ServerName = %q, want empty (derived per request host)", tr.TLSClientConfig.ServerName)
	}
	if tr.TLSClientConfig.InsecureSkipVerify {
		t.Fatal("InsecureSkipVerify must be false")
	}

	custom := NewClient(Options{Timeout: 5 * time.Second, MaxBytes: 1234, MaxRedirects: 7})
	if custom.Timeout != 5*time.Second {
		t.Fatalf("custom Timeout = %v, want 5s", custom.Timeout)
	}
	if lt := custom.Transport.(*limitTransport); lt.maxBytes != 1234 {
		t.Fatalf("custom maxBytes = %d, want 1234", lt.maxBytes)
	}
}

func TestDialerBlocksBeforeLookupOrDial(t *testing.T) {
	stubDialAndLookup(t, func(ctx context.Context, host string) ([]net.IPAddr, error) {
		t.Errorf("lookupIP called for blocked host %q", host)
		return nil, errors.New("unexpected lookup")
	}, func(ctx context.Context, network, addr string) (net.Conn, error) {
		t.Errorf("dialIP called with %q", addr)
		return nil, errors.New("unexpected dial")
	})

	opts := Options{AllowHTTP: true, AllowPrivate: true, Timeout: 2 * time.Second}
	blocked := []string{
		"http://localhost/",
		"http://localhost./",
		"http://foo.localhost/",
		"http://printer.local/",
		"http://metadata.google.internal/",
		"http://metadata.goog/",
		"http://127.0.0.1/",
		"http://127.0.0.2:8080/",
		"http://[::1]/",
		"http://[::ffff:127.0.0.1]/",
		"http://169.254.169.254/latest/meta-data/",
		"http://168.63.129.16/",
		"http://100.100.100.200/",
		"http://[fd00:ec2::254]/",
		"http://[fe80::1]/",
		"http://224.0.0.1/",
	}
	for _, raw := range blocked {
		client := NewClient(opts)
		_, err := client.Get(raw)
		if err == nil || !errors.Is(err, ErrBlockedURL) {
			t.Errorf("Get(%q) error = %v, want ErrBlockedURL", raw, err)
		}
	}
}

func TestDialerResolvesAndDialsVettedIP(t *testing.T) {
	var lookups []string
	stubDialAndLookup(t, func(ctx context.Context, host string) ([]net.IPAddr, error) {
		lookups = append(lookups, host)
		return []net.IPAddr{
			{IP: net.ParseIP("93.184.216.34")},
			{IP: net.ParseIP("93.184.216.35")},
		}, nil
	}, nil)
	dialErr := errors.New("stop dial")
	var dials []string
	stubDialAndLookup(t, nil, func(ctx context.Context, network, addr string) (net.Conn, error) {
		dials = append(dials, addr)
		return nil, dialErr
	})

	client := NewClient(Options{AllowHTTP: true, Timeout: 2 * time.Second})
	_, err := client.Get("http://example.com:8080/path")
	if err == nil || !errors.Is(err, dialErr) {
		t.Fatalf("Get error = %v, want dial error", err)
	}
	if !slices.Equal(lookups, []string{"example.com"}) {
		t.Fatalf("lookups = %v, want [example.com]", lookups)
	}
	wantDials := []string{"93.184.216.34:8080", "93.184.216.35:8080"}
	if !slices.Equal(dials, wantDials) {
		t.Fatalf("dials = %v, want %v", dials, wantDials)
	}
}

func TestDialerResolvedIPChecks(t *testing.T) {
	t.Run("mixed private and public blocks by default", func(t *testing.T) {
		dialed := false
		stubDialAndLookup(t, func(ctx context.Context, host string) ([]net.IPAddr, error) {
			return []net.IPAddr{
				{IP: net.ParseIP("10.0.0.5")},
				{IP: net.ParseIP("93.184.216.34")},
			}, nil
		}, func(ctx context.Context, network, addr string) (net.Conn, error) {
			dialed = true
			return nil, errors.New("should not dial")
		})
		_, err := NewClient(Options{AllowHTTP: true}).Get("http://mixed.example/")
		if !errors.Is(err, ErrBlockedURL) {
			t.Fatalf("error = %v, want ErrBlockedURL", err)
		}
		if dialed {
			t.Fatal("dialed despite blocked resolved IP")
		}
	})

	t.Run("mixed loopback blocks even with AllowPrivate", func(t *testing.T) {
		dialed := false
		stubDialAndLookup(t, func(ctx context.Context, host string) ([]net.IPAddr, error) {
			return []net.IPAddr{
				{IP: net.ParseIP("127.0.0.1")},
				{IP: net.ParseIP("10.0.0.5")},
			}, nil
		}, func(ctx context.Context, network, addr string) (net.Conn, error) {
			dialed = true
			return nil, errors.New("should not dial")
		})
		_, err := NewClient(Options{AllowHTTP: true, AllowPrivate: true}).Get("http://mixed.example/")
		if !errors.Is(err, ErrBlockedURL) {
			t.Fatalf("error = %v, want ErrBlockedURL", err)
		}
		if dialed {
			t.Fatal("dialed despite loopback resolved IP")
		}
	})

	t.Run("private dialed when AllowPrivate", func(t *testing.T) {
		var dialed string
		stubDialAndLookup(t, func(ctx context.Context, host string) ([]net.IPAddr, error) {
			return []net.IPAddr{{IP: net.ParseIP("10.0.0.5")}}, nil
		}, func(ctx context.Context, network, addr string) (net.Conn, error) {
			dialed = addr
			return nil, errors.New("stop")
		})
		_, err := NewClient(Options{AllowHTTP: true, AllowPrivate: true}).Get("http://internal.example:8080/")
		if err == nil {
			t.Fatal("expected dial error")
		}
		if errors.Is(err, ErrBlockedURL) {
			t.Fatalf("unexpected ErrBlockedURL: %v", err)
		}
		if dialed != "10.0.0.5:8080" {
			t.Fatalf("dialed = %q, want 10.0.0.5:8080", dialed)
		}
	})

	t.Run("resolved loopback blocked even with AllowPrivate", func(t *testing.T) {
		dialed := false
		stubDialAndLookup(t, func(ctx context.Context, host string) ([]net.IPAddr, error) {
			return []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}, nil
		}, func(ctx context.Context, network, addr string) (net.Conn, error) {
			dialed = true
			return nil, errors.New("should not dial")
		})
		_, err := NewClient(Options{AllowHTTP: true, AllowPrivate: true}).Get("http://rebind.example/")
		if !errors.Is(err, ErrBlockedURL) {
			t.Fatalf("error = %v, want ErrBlockedURL", err)
		}
		if dialed {
			t.Fatal("dialed loopback")
		}
	})

	t.Run("lookup error fails closed", func(t *testing.T) {
		dialed := false
		stubDialAndLookup(t, func(ctx context.Context, host string) ([]net.IPAddr, error) {
			return nil, errors.New("dns failure")
		}, func(ctx context.Context, network, addr string) (net.Conn, error) {
			dialed = true
			return nil, errors.New("should not dial")
		})
		_, err := NewClient(Options{AllowHTTP: true}).Get("http://broken.example/")
		if err == nil {
			t.Fatal("expected error")
		}
		if dialed {
			t.Fatal("dialed after DNS failure")
		}
	})
}

func testTLSCert(t *testing.T, host string) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	caTmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "safehttp test CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	caCert, err := x509.ParseCertificate(caDER)
	if err != nil {
		t.Fatal(err)
	}

	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	leafTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: host},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{host},
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTmpl, caCert, &leafKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(leafDER)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(caCert)
	return tls.Certificate{Certificate: [][]byte{leafDER, caDER}, PrivateKey: leafKey, Leaf: leaf}, pool
}

func TestNewClientTLSRedirectAndLimits(t *testing.T) {
	const host = "api.example.test"
	cert, pool := testTLSCert(t, host)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/start":
			http.Redirect(w, r, "/final", http.StatusFound)
		case "/final":
			fmt.Fprintf(w, "%s|%s", r.Header.Get("Authorization"), r.Header.Get("Cookie"))
		case "/big":
			_, _ = w.Write(bytes.Repeat([]byte("x"), 64))
		case "/downgrade":
			http.Redirect(w, r, "http://"+host+"/final", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	srv.StartTLS()
	defer srv.Close()

	var dialed []string
	stubDialAndLookup(t, func(ctx context.Context, h string) ([]net.IPAddr, error) {
		if h != host {
			return nil, fmt.Errorf("unexpected host %q", h)
		}
		return []net.IPAddr{{IP: net.ParseIP("93.184.216.34")}}, nil
	}, func(ctx context.Context, network, addr string) (net.Conn, error) {
		dialed = append(dialed, addr)
		var d net.Dialer
		return d.DialContext(ctx, network, srv.Listener.Addr().String())
	})

	client := NewClient(Options{MaxBytes: 32, Timeout: 5 * time.Second})
	tr := client.Transport.(*limitTransport).base.(*http.Transport)
	tr.TLSClientConfig.RootCAs = pool

	req, err := http.NewRequest(http.MethodGet, "https://"+host+"/start", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("Cookie", "session=abc")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("redirected TLS request failed: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if string(body) != "|" {
		t.Fatalf("final handler saw credentials: %q", body)
	}
	if len(dialed) == 0 {
		t.Fatal("dial hook was not called")
	}
	for _, addr := range dialed {
		if addr != "93.184.216.34:443" {
			t.Fatalf("dialed %q, want vetted IP 93.184.216.34:443", addr)
		}
	}

	// Body limit applies to direct client use too.
	resp, err = client.Get("https://" + host + "/big")
	if err != nil {
		t.Fatalf("GET /big: %v", err)
	}
	_, err = io.ReadAll(resp.Body)
	resp.Body.Close()
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("read oversized body error = %v, want ErrTooLarge", err)
	}

	// HTTPS-to-HTTP redirect downgrade is blocked.
	_, err = client.Get("https://" + host + "/downgrade")
	if !errors.Is(err, ErrBlockedURL) {
		t.Fatalf("downgrade redirect error = %v, want ErrBlockedURL", err)
	}
}

func TestCheckRedirect(t *testing.T) {
	stubDialAndLookup(t, func(ctx context.Context, host string) ([]net.IPAddr, error) {
		switch host {
		case "public.example":
			return []net.IPAddr{{IP: net.ParseIP("93.184.216.34")}}, nil
		case "private.example":
			return []net.IPAddr{{IP: net.ParseIP("10.1.2.3")}}, nil
		case "loop.example":
			return []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}, nil
		default:
			return nil, fmt.Errorf("unexpected lookup %q", host)
		}
	}, func(ctx context.Context, network, addr string) (net.Conn, error) {
		return nil, errors.New("redirect test must not dial")
	})

	makeReq := func(t *testing.T, raw string) *http.Request {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, raw, nil)
		if err != nil {
			t.Fatalf("NewRequest(%q): %v", raw, err)
		}
		return req
	}

	t.Run("allows public redirect and strips credentials", func(t *testing.T) {
		client := NewClient(Options{})
		prev := makeReq(t, "https://public.example/start")
		next := makeReq(t, "https://public.example/next")
		next.Header.Set("Authorization", "Bearer token")
		next.Header.Set("Proxy-Authorization", "Basic abc")
		next.Header.Set("Cookie", "a=b")
		next.Header.Set("X-Keep", "yes")
		if err := client.CheckRedirect(next, []*http.Request{prev}); err != nil {
			t.Fatalf("CheckRedirect error = %v", err)
		}
		for _, h := range []string{"Authorization", "Proxy-Authorization", "Cookie"} {
			if v := next.Header.Get(h); v != "" {
				t.Errorf("%s = %q, want stripped", h, v)
			}
		}
		if got := next.Header.Get("X-Keep"); got != "yes" {
			t.Errorf("X-Keep = %q, want yes", got)
		}
	})

	t.Run("scheme downgrade blocked even with AllowHTTP", func(t *testing.T) {
		client := NewClient(Options{AllowHTTP: true})
		prev := makeReq(t, "https://public.example/start")
		next := makeReq(t, "http://public.example/next")
		err := client.CheckRedirect(next, []*http.Request{prev})
		if !errors.Is(err, ErrBlockedURL) {
			t.Fatalf("error = %v, want ErrBlockedURL", err)
		}
	})

	t.Run("http redirect allowed when AllowHTTP", func(t *testing.T) {
		client := NewClient(Options{AllowHTTP: true})
		prev := makeReq(t, "http://public.example/start")
		next := makeReq(t, "http://public.example/next")
		if err := client.CheckRedirect(next, []*http.Request{prev}); err != nil {
			t.Fatalf("CheckRedirect error = %v", err)
		}
		nextHTTPS := makeReq(t, "https://public.example/next")
		if err := client.CheckRedirect(nextHTTPS, []*http.Request{prev}); err != nil {
			t.Fatalf("http->https CheckRedirect error = %v", err)
		}
	})

	t.Run("http redirect blocked by default", func(t *testing.T) {
		client := NewClient(Options{})
		prev := makeReq(t, "https://public.example/start")
		next := makeReq(t, "http://public.example/next")
		if err := client.CheckRedirect(next, []*http.Request{prev}); !errors.Is(err, ErrBlockedURL) {
			t.Fatalf("error = %v, want ErrBlockedURL", err)
		}
	})

	t.Run("targets validated", func(t *testing.T) {
		prev := makeReq(t, "https://public.example/start")
		cases := []struct {
			target string
			opts   Options
			blocks bool
		}{
			{"https://localhost/", Options{AllowPrivate: true}, true},
			{"https://foo.localhost/", Options{AllowPrivate: true}, true},
			{"https://metadata.google.internal/", Options{AllowPrivate: true}, true},
			{"https://private.example/", Options{}, true},
			{"https://private.example/", Options{AllowPrivate: true}, false},
			{"https://loop.example/", Options{AllowPrivate: true}, true},
			{"https://127.0.0.1/", Options{AllowPrivate: true}, true},
			{"https://user:pass@public.example/", Options{}, true},
			{"https://@public.example/", Options{}, true},
			{"ftp://public.example/", Options{AllowHTTP: true}, true},
			{"file:///etc/passwd", Options{}, true},
			{"https://169.254.169.254/latest/meta-data/", Options{AllowPrivate: true}, true},
		}
		for _, tc := range cases {
			client := NewClient(tc.opts)
			next := makeReq(t, tc.target)
			err := client.CheckRedirect(next, []*http.Request{prev})
			if tc.blocks && !errors.Is(err, ErrBlockedURL) {
				t.Errorf("target %q opts %+v: error = %v, want ErrBlockedURL", tc.target, tc.opts, err)
			}
			if !tc.blocks && err != nil {
				t.Errorf("target %q opts %+v: unexpected error %v", tc.target, tc.opts, err)
			}
		}
	})

	t.Run("max redirects", func(t *testing.T) {
		client := NewClient(Options{MaxRedirects: 2})
		reqs := make([]*http.Request, 0, 4)
		for i := 0; i < 4; i++ {
			reqs = append(reqs, makeReq(t, fmt.Sprintf("https://public.example/%d", i)))
		}
		// via length 2 means this is the 2nd redirect, allowed.
		if err := client.CheckRedirect(reqs[2], reqs[:2]); err != nil {
			t.Fatalf("2nd redirect error = %v", err)
		}
		// via length 3 means this would follow a 3rd redirect, rejected.
		if err := client.CheckRedirect(reqs[3], reqs[:3]); !errors.Is(err, ErrTooManyRedirects) {
			t.Fatalf("3rd redirect error = %v, want ErrTooManyRedirects", err)
		}

		defaultClient := NewClient(Options{})
		if err := defaultClient.CheckRedirect(reqs[3], reqs[:3]); err != nil {
			t.Fatalf("default 3rd redirect error = %v", err)
		}
		reqs = append(reqs, makeReq(t, "https://public.example/4"))
		if err := defaultClient.CheckRedirect(reqs[4], reqs[:4]); !errors.Is(err, ErrTooManyRedirects) {
			t.Fatalf("default 4th redirect error = %v, want ErrTooManyRedirects", err)
		}
	})
}

func TestLimitTransportAndBodyLimit(t *testing.T) {
	t.Run("exact limit allowed", func(t *testing.T) {
		base := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode:    http.StatusOK,
				Header:        make(http.Header),
				Body:          io.NopCloser(strings.NewReader("12345")),
				ContentLength: -1,
			}, nil
		})
		lt := &limitTransport{base: base, maxBytes: 5}
		resp, err := lt.RoundTrip(httptest.NewRequest(http.MethodGet, "https://example.com/", nil))
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("ReadAll error = %v", err)
		}
		if string(body) != "12345" {
			t.Fatalf("body = %q, want 12345", body)
		}
	})

	t.Run("over limit returns ErrTooLarge", func(t *testing.T) {
		base := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode:    http.StatusOK,
				Header:        make(http.Header),
				Body:          io.NopCloser(strings.NewReader("123456")),
				ContentLength: -1,
			}, nil
		})
		lt := &limitTransport{base: base, maxBytes: 5}
		resp, err := lt.RoundTrip(httptest.NewRequest(http.MethodGet, "https://example.com/", nil))
		if err != nil {
			t.Fatal(err)
		}
		_, err = io.ReadAll(resp.Body)
		if !errors.Is(err, ErrTooLarge) {
			t.Fatalf("ReadAll error = %v, want ErrTooLarge", err)
		}
	})

	t.Run("content length over limit closes body", func(t *testing.T) {
		closed := false
		base := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode:    http.StatusOK,
				Header:        make(http.Header),
				Body:          &trackingReadCloser{Reader: strings.NewReader("123456"), closed: &closed},
				ContentLength: 6,
			}, nil
		})
		lt := &limitTransport{base: base, maxBytes: 5}
		resp, err := lt.RoundTrip(httptest.NewRequest(http.MethodGet, "https://example.com/", nil))
		if err != nil {
			t.Fatal(err)
		}
		_, err = io.ReadAll(resp.Body)
		if !errors.Is(err, ErrTooLarge) {
			t.Fatalf("ReadAll error = %v, want ErrTooLarge", err)
		}
		if !closed {
			t.Fatal("underlying body was not closed")
		}
	})
}

type trackingReadCloser struct {
	io.Reader
	closed *bool
}

func (r *trackingReadCloser) Close() error {
	*r.closed = true
	return nil
}

func TestGetToFileSuccess(t *testing.T) {
	var gotMethod, gotURL string
	withStubClient(t, roundTripFunc(func(r *http.Request) (*http.Response, error) {
		gotMethod, gotURL = r.Method, r.URL.String()
		return stubResponse(http.StatusOK, "payload", 7), nil
	}))
	dest := filepath.Join(t.TempDir(), "out.bin")
	n, err := GetToFile(context.Background(), "https://93.184.216.34/file", dest, Options{})
	if err != nil {
		t.Fatalf("GetToFile error = %v", err)
	}
	if n != 7 {
		t.Fatalf("n = %d, want 7", n)
	}
	if gotMethod != http.MethodGet {
		t.Fatalf("method = %q, want GET", gotMethod)
	}
	if gotURL != "https://93.184.216.34/file" {
		t.Fatalf("url = %q", gotURL)
	}
	data, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "payload" {
		t.Fatalf("file = %q, want payload", data)
	}
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("mode = %o, want 600", perm)
	}
}

func TestGetToFileOverwritesExistingFileMode(t *testing.T) {
	withStubClient(t, roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return stubResponse(http.StatusOK, "new", 3), nil
	}))
	dest := filepath.Join(t.TempDir(), "out.bin")
	if err := os.WriteFile(dest, []byte("old-content-longer"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dest, 0o644); err != nil {
		t.Fatal(err)
	}
	n, err := GetToFile(context.Background(), "https://93.184.216.34/file", dest, Options{})
	if err != nil {
		t.Fatalf("GetToFile error = %v", err)
	}
	if n != 3 {
		t.Fatalf("n = %d, want 3", n)
	}
	data, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "new" {
		t.Fatalf("file = %q, want new", data)
	}
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("mode = %o, want 600", perm)
	}
}

type failingBody struct {
	data   []byte
	err    error
	closed bool
}

func (b *failingBody) Read(p []byte) (int, error) {
	if len(b.data) > 0 {
		n := copy(p, b.data)
		b.data = b.data[n:]
		return n, nil
	}
	return 0, b.err
}

func (b *failingBody) Close() error {
	b.closed = true
	return nil
}

func TestGetToFileErrors(t *testing.T) {
	readErr := errors.New("connection reset")
	tests := []struct {
		name       string
		maxBytes   int64
		response   *http.Response
		wantErr    error
		wantLarge  bool
		wantExists bool
		checkBody  bool
	}{
		{
			name:     "non-2xx status",
			response: stubResponse(http.StatusNotFound, "missing", 7),
		},
		{
			name:      "content length over limit",
			maxBytes:  5,
			response:  stubResponse(http.StatusOK, "123456", 6),
			wantLarge: true,
		},
		{
			name:      "unknown length over limit",
			maxBytes:  5,
			response:  stubResponse(http.StatusOK, "123456", -1),
			wantLarge: true,
		},
		{
			name:       "exact limit allowed",
			maxBytes:   5,
			response:   stubResponse(http.StatusOK, "12345", -1),
			wantExists: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			withStubClient(t, roundTripFunc(func(r *http.Request) (*http.Response, error) {
				return tc.response, nil
			}))
			dest := filepath.Join(t.TempDir(), "out.bin")
			n, err := GetToFile(context.Background(), "https://93.184.216.34/file", dest, Options{MaxBytes: tc.maxBytes})
			if tc.wantLarge {
				if !errors.Is(err, ErrTooLarge) {
					t.Fatalf("error = %v, want ErrTooLarge", err)
				}
			} else if tc.wantExists {
				if err != nil {
					t.Fatalf("error = %v, want nil", err)
				}
				if n != 5 {
					t.Fatalf("n = %d, want 5", n)
				}
			} else if err == nil {
				t.Fatal("expected error")
			}
			_, statErr := os.Stat(dest)
			if tc.wantExists && statErr != nil {
				t.Fatalf("dest missing: %v", statErr)
			}
			if !tc.wantExists && !os.IsNotExist(statErr) {
				t.Fatalf("dest should not exist after error, stat err = %v", statErr)
			}
		})
	}

	t.Run("read error cleans up partial file", func(t *testing.T) {
		body := &failingBody{data: []byte("partial"), err: readErr}
		withStubClient(t, roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode:    http.StatusOK,
				Header:        make(http.Header),
				Body:          body,
				ContentLength: -1,
			}, nil
		}))
		dest := filepath.Join(t.TempDir(), "out.bin")
		_, err := GetToFile(context.Background(), "https://93.184.216.34/file", dest, Options{MaxBytes: 100})
		if !errors.Is(err, readErr) {
			t.Fatalf("error = %v, want read error", err)
		}
		if !body.closed {
			t.Fatal("response body was not closed")
		}
		if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
			t.Fatalf("dest should be removed, stat err = %v", statErr)
		}
	})

	t.Run("blocked URL does not create client or file", func(t *testing.T) {
		old := newClient
		called := false
		newClient = func(opts Options) *http.Client {
			called = true
			return &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				return nil, errors.New("must not request")
			})}
		}
		t.Cleanup(func() { newClient = old })
		dest := filepath.Join(t.TempDir(), "out.bin")
		_, err := GetToFile(context.Background(), "http://127.0.0.1/x", dest, Options{AllowHTTP: true, AllowPrivate: true})
		if !errors.Is(err, ErrBlockedURL) {
			t.Fatalf("error = %v, want ErrBlockedURL", err)
		}
		if called {
			t.Fatal("newClient was called for blocked URL")
		}
		if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
			t.Fatalf("dest should not exist, stat err = %v", statErr)
		}
	})
}

func TestReadAll(t *testing.T) {
	t.Run("returns 2xx body and status", func(t *testing.T) {
		withStubClient(t, roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.Method != http.MethodGet {
				t.Errorf("method = %q, want GET", r.Method)
			}
			return stubResponse(http.StatusOK, "hello", 5), nil
		}))
		body, status, err := ReadAll(context.Background(), "https://93.184.216.34/api", Options{})
		if err != nil {
			t.Fatalf("ReadAll error = %v", err)
		}
		if status != http.StatusOK || string(body) != "hello" {
			t.Fatalf("status/body = %d/%q, want 200/hello", status, body)
		}
	})

	t.Run("returns non-2xx body and status without error", func(t *testing.T) {
		withStubClient(t, roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return stubResponse(http.StatusNotFound, "missing", 7), nil
		}))
		body, status, err := ReadAll(context.Background(), "https://93.184.216.34/api", Options{})
		if err != nil {
			t.Fatalf("ReadAll error = %v", err)
		}
		if status != http.StatusNotFound || string(body) != "missing" {
			t.Fatalf("status/body = %d/%q, want 404/missing", status, body)
		}
	})

	t.Run("custom max bytes", func(t *testing.T) {
		withStubClient(t, roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return stubResponse(http.StatusOK, "abcd", -1), nil
		}))
		body, status, err := ReadAll(context.Background(), "https://93.184.216.34/api", Options{MaxBytes: 3})
		if !errors.Is(err, ErrTooLarge) {
			t.Fatalf("error = %v, want ErrTooLarge", err)
		}
		if status != http.StatusOK || body != nil {
			t.Fatalf("status/body = %d/%v, want 200/nil", status, body)
		}
	})

	t.Run("content length over custom max keeps status", func(t *testing.T) {
		withStubClient(t, roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return stubResponse(http.StatusAccepted, "abcd", 4), nil
		}))
		body, status, err := ReadAll(context.Background(), "https://93.184.216.34/api", Options{MaxBytes: 3})
		if !errors.Is(err, ErrTooLarge) {
			t.Fatalf("error = %v, want ErrTooLarge", err)
		}
		if status != http.StatusAccepted || body != nil {
			t.Fatalf("status/body = %d/%v, want 202/nil", status, body)
		}
	})

	t.Run("default max is 1 MiB", func(t *testing.T) {
		const oneMiB = 1 << 20
		over := strings.Repeat("a", oneMiB+1)
		withStubClient(t, roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return stubResponse(http.StatusOK, over, -1), nil
		}))
		body, status, err := ReadAll(context.Background(), "https://93.184.216.34/api", Options{})
		if !errors.Is(err, ErrTooLarge) {
			t.Fatalf("over-limit error = %v, want ErrTooLarge", err)
		}
		if status != http.StatusOK || body != nil {
			t.Fatalf("status/body = %d/%v, want 200/nil", status, body)
		}

		exact := strings.Repeat("b", oneMiB)
		withStubClient(t, roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return stubResponse(http.StatusOK, exact, -1), nil
		}))
		body, status, err = ReadAll(context.Background(), "https://93.184.216.34/api", Options{})
		if err != nil {
			t.Fatalf("exact-limit error = %v", err)
		}
		if status != http.StatusOK || len(body) != oneMiB {
			t.Fatalf("status/len = %d/%d, want 200/%d", status, len(body), oneMiB)
		}
	})

	t.Run("transport error", func(t *testing.T) {
		transportErr := errors.New("boom")
		withStubClient(t, roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return nil, transportErr
		}))
		body, status, err := ReadAll(context.Background(), "https://93.184.216.34/api", Options{})
		if !errors.Is(err, transportErr) {
			t.Fatalf("error = %v, want transport error", err)
		}
		if status != 0 || body != nil {
			t.Fatalf("status/body = %d/%v, want 0/nil", status, body)
		}
	})

	t.Run("blocked URL", func(t *testing.T) {
		body, status, err := ReadAll(context.Background(), "https://localhost/", Options{AllowPrivate: true})
		if !errors.Is(err, ErrBlockedURL) {
			t.Fatalf("error = %v, want ErrBlockedURL", err)
		}
		if status != 0 || body != nil {
			t.Fatalf("status/body = %d/%v, want 0/nil", status, body)
		}
	})
}

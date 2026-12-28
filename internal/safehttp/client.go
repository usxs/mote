package safehttp

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

// dialIP is a package-level hook used after address vetting; tests can replace
// it to avoid real network connections while still verifying the vetted target.
var dialIP = func(ctx context.Context, network, addr string) (net.Conn, error) {
	d := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	return d.DialContext(ctx, network, addr)
}

// newClient is a package-level hook so tests can exercise GetToFile and ReadAll
// with a stub transport. Production code always uses NewClient.
var newClient = NewClient

// NewClient returns an HTTP client with SSRF protections: it resolves and
// validates every connection target, dials only vetted IPs, validates redirects
// against the same policy, strips credentials on redirects, and limits response
// body sizes.
func NewClient(opts Options) *http.Client {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	maxRedirects := opts.MaxRedirects
	if maxRedirects <= 0 {
		maxRedirects = defaultMaxRedirects
	}
	maxBytes := opts.MaxBytes
	if maxBytes <= 0 {
		maxBytes = defaultDownloadMaxBytes
	}

	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil // never delegate to environment proxies
	tr.DialContext = dialContext(opts)
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if tr.TLSClientConfig != nil {
		tlsCfg = tr.TLSClientConfig.Clone()
		tlsCfg.MinVersion = tls.VersionTLS12
	}
	// Leave ServerName empty: net/http derives it from the request URL host, so
	// SNI and certificate verification use the original hostname even though
	// DialContext connects to a vetted IP address.
	tr.TLSClientConfig = tlsCfg

	return &http.Client{
		Transport: &limitTransport{base: tr, maxBytes: maxBytes},
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > maxRedirects {
				return fmt.Errorf("%w: stopped after %d redirects", ErrTooManyRedirects, maxRedirects)
			}
			if len(via) > 0 {
				prev := via[len(via)-1]
				if strings.EqualFold(prev.URL.Scheme, "https") && !strings.EqualFold(req.URL.Scheme, "https") {
					return fmt.Errorf("%w: redirect from https to %s is not allowed", ErrBlockedURL, req.URL.Scheme)
				}
				// Do not forward credentials to redirect targets, even on the
				// same host.
				req.Header.Del("Authorization")
				req.Header.Del("Proxy-Authorization")
				req.Header.Del("Cookie")
			}
			if _, err := ValidateURL(req.URL.String(), opts); err != nil {
				return fmt.Errorf("redirect to %s: %w", req.URL.Redacted(), err)
			}
			return nil
		},
	}
}

func dialContext(opts Options) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, blockedf("invalid dial address %q: %v", addr, err)
		}
		if err := validatePort(port); err != nil {
			return nil, err
		}
		host, err = normalizeHost(host)
		if err != nil {
			return nil, err
		}
		if err := checkHostname(host, opts); err != nil {
			return nil, err
		}

		var ips []net.IP
		if ip := net.ParseIP(host); ip != nil {
			ips = []net.IP{ip}
		} else {
			lookupCtx, cancel := context.WithTimeout(ctx, lookupTimeout(opts))
			defer cancel()
			addrs, err := lookupIP(lookupCtx, host)
			if err != nil {
				return nil, fmt.Errorf("%w: resolve %q: %w", ErrBlockedURL, host, err)
			}
			if len(addrs) == 0 {
				return nil, blockedf("host %q resolved to no addresses", host)
			}
			for _, a := range addrs {
				ips = append(ips, a.IP)
			}
		}

		// Validate every resolved address before dialing any of them.
		for _, ip := range ips {
			if err := validateIP(ip, opts); err != nil {
				return nil, fmt.Errorf("safehttp: host %q: %w", host, err)
			}
		}

		var firstErr error
		for _, ip := range ips {
			target := net.JoinHostPort(ip.String(), port)
			conn, err := dialIP(ctx, network, target)
			if err == nil && conn != nil {
				return conn, nil
			}
			if err == nil {
				err = errors.New("dial returned nil connection")
			}
			if firstErr == nil {
				firstErr = err
			}
		}
		return nil, fmt.Errorf("safehttp: dial %q: %w", host, firstErr)
	}
}

// limitTransport enforces a response body cap on every response, including
// those returned by redirects and direct client use.
type limitTransport struct {
	base     http.RoundTripper
	maxBytes int64
}

func (t *limitTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.base.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if resp.Body != nil && t.maxBytes > 0 {
		if resp.ContentLength > t.maxBytes {
			_ = resp.Body.Close()
			resp.Body = &errorReadCloser{err: fmt.Errorf("%w: content length %d exceeds limit %d bytes", ErrTooLarge, resp.ContentLength, t.maxBytes)}
		} else {
			resp.Body = &maxBytesReadCloser{rc: resp.Body, remaining: t.maxBytes, limit: t.maxBytes}
		}
	}
	return resp, nil
}

type errorReadCloser struct {
	err error
}

func (e *errorReadCloser) Read([]byte) (int, error) { return 0, e.err }
func (e *errorReadCloser) Close() error             { return nil }

type maxBytesReadCloser struct {
	rc        io.ReadCloser
	remaining int64
	limit     int64
	exceeded  bool
}

func (r *maxBytesReadCloser) Read(p []byte) (int, error) {
	if r.exceeded {
		return 0, fmt.Errorf("%w: response body exceeds %d bytes", ErrTooLarge, r.limit)
	}
	if len(p) == 0 {
		return 0, nil
	}
	if r.remaining <= 0 {
		var probe [1]byte
		n, err := r.rc.Read(probe[:])
		if n > 0 {
			r.exceeded = true
			return 0, fmt.Errorf("%w: response body exceeds %d bytes", ErrTooLarge, r.limit)
		}
		return 0, err
	}
	if int64(len(p)) > r.remaining {
		p = p[:r.remaining]
	}
	n, err := r.rc.Read(p)
	r.remaining -= int64(n)
	if r.remaining < 0 {
		r.exceeded = true
		return 0, fmt.Errorf("%w: response body exceeds %d bytes", ErrTooLarge, r.limit)
	}
	return n, err
}

func (r *maxBytesReadCloser) Close() error { return r.rc.Close() }

func copyLimited(dst io.Writer, src io.Reader, max int64) (int64, error) {
	var r io.Reader = src
	if max < math.MaxInt64 {
		r = io.LimitReader(src, max+1)
	}
	n, err := io.Copy(dst, r)
	if err != nil {
		return n, err
	}
	if n > max {
		return n, fmt.Errorf("%w: response body exceeds %d bytes", ErrTooLarge, max)
	}
	return n, nil
}

func readAllLimited(src io.Reader, max int64) ([]byte, error) {
	var r io.Reader = src
	if max < math.MaxInt64 {
		r = io.LimitReader(src, max+1)
	}
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, fmt.Errorf("%w: response body exceeds %d bytes", ErrTooLarge, max)
	}
	return b, nil
}

// GetToFile downloads rawURL with GET into destPath. It requires a 2xx status,
// creates destPath with mode 0600, enforces Options.MaxBytes (default 512 MiB),
// removes destPath on any error after creation, and returns bytes written.
func GetToFile(ctx context.Context, rawURL, destPath string, opts Options) (int64, error) {
	if destPath == "" {
		return 0, errors.New("safehttp: destination path is empty")
	}
	opts = withMaxBytes(opts, defaultDownloadMaxBytes)
	u, err := ValidateURL(rawURL, opts)
	if err != nil {
		return 0, err
	}
	client := newClient(opts)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return 0, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, fmt.Errorf("safehttp: GET %s: unexpected status %d", u.Redacted(), resp.StatusCode)
	}
	if resp.ContentLength > opts.MaxBytes {
		return 0, fmt.Errorf("%w: content length %d exceeds limit %d bytes", ErrTooLarge, resp.ContentLength, opts.MaxBytes)
	}

	f, err := os.OpenFile(destPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, fmt.Errorf("safehttp: create %s: %w", destPath, err)
	}
	removeDest := true
	defer func() {
		if removeDest {
			_ = f.Close()
			_ = os.Remove(destPath)
		}
	}()
	if err := f.Chmod(0o600); err != nil {
		return 0, fmt.Errorf("safehttp: chmod %s: %w", destPath, err)
	}

	written, err := copyLimited(f, resp.Body, opts.MaxBytes)
	if err != nil {
		return 0, fmt.Errorf("safehttp: download %s: %w", u.Redacted(), err)
	}
	if err := f.Close(); err != nil {
		return 0, fmt.Errorf("safehttp: close %s: %w", destPath, err)
	}
	removeDest = false
	return written, nil
}

// ReadAll performs a GET request and returns the response body and HTTP status
// code. Non-2xx statuses are returned without error so callers can inspect
// them. The body is capped at Options.MaxBytes (default 1 MiB); exceeding the
// cap returns the status code and an error wrapping ErrTooLarge.
func ReadAll(ctx context.Context, rawURL string, opts Options) ([]byte, int, error) {
	opts = withMaxBytes(opts, defaultAPIMaxBytes)
	u, err := ValidateURL(rawURL, opts)
	if err != nil {
		return nil, 0, err
	}
	client := newClient(opts)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, 0, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	status := resp.StatusCode
	if resp.ContentLength > opts.MaxBytes {
		return nil, status, fmt.Errorf("%w: content length %d exceeds limit %d bytes", ErrTooLarge, resp.ContentLength, opts.MaxBytes)
	}
	body, err := readAllLimited(resp.Body, opts.MaxBytes)
	if err != nil {
		return nil, status, fmt.Errorf("safehttp: read %s: %w", u.Redacted(), err)
	}
	return body, status, nil
}

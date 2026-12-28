package main

import (
	"bufio"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// tlsSniffTimeout bounds how long a new connection may take to send its
	// first byte. Without it a port scanner or a stalled client could hold a
	// sniff goroutine forever.
	tlsSniffTimeout = 10 * time.Second

	// tlsSniffWorkers limits connections that are waiting for their first byte.
	tlsSniffWorkers = 256
)

// newTLSSniffListener wraps ln and terminates TLS for connections whose first
// byte starts a TLS handshake. Plaintext connections pass through unchanged so
// the HTTP handler can redirect them to HTTPS on the same port.
//
// Sniffing happens in per-connection goroutines instead of inside Accept: a
// client that connects and sends nothing must not block the accept loop.
func newTLSSniffListener(ln net.Listener, cfg *tls.Config) net.Listener {
	l := &tlsSniffListener{
		Listener: ln,
		cfg:      cfg,
		conns:    make(chan net.Conn),
		errc:     make(chan error, 1),
		done:     make(chan struct{}),
		sem:      make(chan struct{}, tlsSniffWorkers),
	}
	go l.acceptLoop()
	return l
}

type tlsSniffListener struct {
	net.Listener
	cfg *tls.Config

	conns chan net.Conn
	errc  chan error
	done  chan struct{}
	sem   chan struct{}

	closeOnce sync.Once
}

func (l *tlsSniffListener) acceptLoop() {
	var tempDelay time.Duration
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				select {
				case l.errc <- err:
				case <-l.done:
				}
				return
			}
			if ne, ok := err.(net.Error); ok && ne.Temporary() {
				if tempDelay == 0 {
					tempDelay = 5 * time.Millisecond
				} else {
					tempDelay *= 2
				}
				if tempDelay > time.Second {
					tempDelay = time.Second
				}
				time.Sleep(tempDelay)
				continue
			}
			select {
			case l.errc <- err:
			case <-l.done:
			}
			return
		}
		tempDelay = 0
		select {
		case l.sem <- struct{}{}:
		default:
			// Too many connections are still waiting for their first byte.
			// Drop this one rather than blocking the accept loop.
			_ = c.Close()
			continue
		}
		go l.serveConn(c)
	}
}

func (l *tlsSniffListener) serveConn(c net.Conn) {
	defer func() { <-l.sem }()

	_ = c.SetReadDeadline(time.Now().Add(tlsSniffTimeout))
	br := bufio.NewReader(c)
	first, err := br.Peek(1)
	_ = c.SetReadDeadline(time.Time{})
	if err != nil {
		_ = c.Close()
		return
	}

	var conn net.Conn
	if first[0] == 0x16 {
		conn = tls.Server(&bufferedConn{Conn: c, r: br}, l.cfg)
	} else {
		conn = &bufferedConn{Conn: c, r: br}
	}

	select {
	case l.conns <- conn:
	case <-l.done:
		_ = conn.Close()
	}
}

func (l *tlsSniffListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case err := <-l.errc:
		return nil, err
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l *tlsSniffListener) Close() error {
	l.closeOnce.Do(func() { close(l.done) })
	return l.Listener.Close()
}

// bufferedConn preserves bytes already read while sniffing the first byte.
type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) {
	return c.r.Read(p)
}

// redirectPlaintextToHTTPS sends plaintext requests to HTTPS, except for
// Cloudflare Tunnel traffic and health checks. Cloudflare adds CF-Ray and
// CF-Connecting-IP to every proxied request; those headers are the reliable
// way to tell tunnel traffic from LAN traffic because Docker port publishing
// hides the original source IP (LAN clients also arrive as the bridge
// gateway).
//
// This is a convenience redirect, not an access-control boundary: a LAN client
// can spoof the CF-* headers to stay on HTTP. Use HTTPS for confidentiality.
func redirectPlaintextToHTTPS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS != nil || r.URL.Path == "/healthz" || isCloudflareRequest(r) {
			next.ServeHTTP(w, r)
			return
		}
		host := strings.TrimSpace(r.Host)
		if !safeRedirectHost(host) {
			http.Error(w, "invalid Host header", http.StatusBadRequest)
			return
		}
		target := *r.URL
		target.Scheme = "https"
		target.Host = host
		// Never emit a protocol-relative or host-injected Location header.
		target.Opaque = ""
		http.Redirect(w, r, target.String(), http.StatusPermanentRedirect)
	})
}

// safeRedirectHost accepts only a bare hostname/IP with an optional numeric
// port. This prevents Host-header values containing userinfo, paths or extra
// URLs from turning the HTTP->HTTPS redirect into an open redirect.
func safeRedirectHost(host string) bool {
	if host == "" || len(host) > 255 || strings.ContainsAny(host, " \t\r\n/\\@?#%") {
		return false
	}
	hostPart := host
	if h, port, err := net.SplitHostPort(host); err == nil {
		if port == "" {
			return false
		}
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			return false
		}
		hostPart = h
	} else if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		hostPart = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	} else if strings.ContainsAny(host, ":[]") {
		return false
	}
	if hostPart == "" {
		return false
	}
	if ip := net.ParseIP(hostPart); ip != nil {
		return true
	}
	hostPart = strings.TrimSuffix(hostPart, ".")
	if hostPart == "" {
		return false
	}
	for _, label := range strings.Split(hostPart, ".") {
		if label == "" || len(label) > 63 {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
				return false
			}
		}
	}
	return true
}

func isCloudflareRequest(r *http.Request) bool {
	return r.Header.Get("CF-Ray") != "" || r.Header.Get("CF-Connecting-IP") != ""
}

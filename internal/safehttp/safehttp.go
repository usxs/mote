// Package safehttp provides outbound HTTP(S) fetching with SSRF protections:
// only public IP targets are dialed, DNS is validated at connect time to avoid
// rebinding, redirects are revalidated hop by hop, and response size/time are
// bounded.
package safehttp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var (
	ErrBlockedURL       = errors.New("safehttp: blocked URL")
	ErrTooLarge         = errors.New("safehttp: response body too large")
	ErrTooManyRedirects = errors.New("safehttp: too many redirects")
)

const (
	defaultTimeout          = 30 * time.Second
	defaultMaxRedirects     = 3
	defaultDownloadMaxBytes = 512 << 20
	defaultAPIMaxBytes      = 1 << 20
)

// Options controls outbound requests made through this package.
type Options struct {
	AllowPrivate bool
	// AllowLoopback permits loopback destinations (127.0.0.0/8, ::1 and
	// localhost names) for administrator-configured self-hosted integrations.
	// Metadata, link-local and unspecified addresses stay blocked.
	AllowLoopback bool
	AllowHTTP     bool
	Timeout       time.Duration
	MaxRedirects  int
	MaxBytes      int64
}

// lookupIP is a package-level hook used by tests.
var lookupIP = func(ctx context.Context, host string) ([]net.IPAddr, error) {
	return net.DefaultResolver.LookupIPAddr(ctx, host)
}

func blockedf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrBlockedURL, fmt.Sprintf(format, args...))
}

func withMaxBytes(opts Options, fallback int64) Options {
	if opts.MaxBytes <= 0 {
		opts.MaxBytes = fallback
	}
	return opts
}

func lookupTimeout(opts Options) time.Duration {
	if opts.Timeout > 0 {
		if opts.Timeout < 5*time.Second {
			return opts.Timeout
		}
		return 5 * time.Second
	}
	return 5 * time.Second
}

func validatePort(port string) error {
	if port == "" {
		return blockedf("empty port")
	}
	for _, r := range port {
		if r < '0' || r > '9' {
			return blockedf("invalid port %q", port)
		}
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return blockedf("invalid port %q", port)
	}
	return nil
}

func normalizeHost(host string) (string, error) {
	host = strings.ToLower(host)
	if strings.Contains(host, "%") {
		return "", blockedf("IPv6 zone identifiers are not allowed")
	}
	if strings.HasSuffix(host, ".") {
		host = strings.TrimSuffix(host, ".")
	}
	if host == "" || strings.HasSuffix(host, ".") {
		return "", blockedf("invalid hostname")
	}
	return host, nil
}

func checkHostname(host string, opts Options) error {
	if host == "" {
		return blockedf("empty hostname")
	}
	if ip := net.ParseIP(host); ip != nil {
		return nil
	}
	// Always reject known metadata names without DNS resolution.
	if host == "metadata" || host == "instance-data" ||
		host == "metadata.goog" || host == "metadata.google.internal" || host == "instance-data.ec2.internal" {
		return blockedf("blocked hostname %q", host)
	}
	if host == "localhost" || host == "localhost.localdomain" || host == "ip6-localhost" || host == "ip6-loopback" ||
		strings.HasSuffix(host, ".localhost") {
		if opts.AllowLoopback {
			return nil
		}
		return blockedf("blocked hostname %q", host)
	}
	// .local mDNS names remain blocked to avoid multicast DNS spoofing.
	if host == "local" || strings.HasSuffix(host, ".local") {
		return blockedf("blocked hostname %q", host)
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 {
			return blockedf("invalid hostname %q", host)
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return blockedf("invalid hostname %q", host)
		}
		for _, r := range label {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
				continue
			}
			return blockedf("invalid hostname %q", host)
		}
	}
	return nil
}

// IsPublicIP reports whether ip is a globally routable unicast address.
func IsPublicIP(ip net.IP) bool {
	return validateIP(ip, Options{}) == nil
}

func validateIP(ip net.IP, opts Options) error {
	if ip == nil {
		return blockedf("nil IP")
	}
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return blockedf("invalid IP")
	}
	addr = addr.Unmap()
	if addr.Is4() {
		b := addr.As4()
		// Always blocked: metadata endpoints, loopback, unspecified, link-local,
		// multicast, reserved, documentation, benchmarking and 6to4 relay.
		if addr == netip.MustParseAddr("168.63.129.16") || addr == netip.MustParseAddr("100.100.100.200") {
			return blockedf("metadata address %s is not allowed", addr)
		}
		if b[0] == 127 {
			if opts.AllowLoopback {
				return nil
			}
			return blockedf("non-public IPv4 %s", addr)
		}
		switch {
		case b[0] == 0,
			b[0] == 169 && b[1] == 254,
			b[0] >= 224,
			b[0] == 192 && b[1] == 0 && b[2] == 0,
			b[0] == 192 && b[1] == 0 && b[2] == 2,
			b[0] == 192 && b[1] == 88 && b[2] == 99,
			b[0] == 198 && (b[1] == 18 || b[1] == 19),
			b[0] == 198 && b[1] == 51 && b[2] == 100,
			b[0] == 203 && b[1] == 0 && b[2] == 113:
			return blockedf("non-public IPv4 %s", addr)
		}
		private := (b[0] == 10) ||
			(b[0] == 172 && b[1] >= 16 && b[1] <= 31) ||
			(b[0] == 192 && b[1] == 168) ||
			(b[0] == 100 && b[1] >= 64 && b[1] <= 127)
		if private && !opts.AllowPrivate {
			return blockedf("private IPv4 %s", addr)
		}
		return nil
	}
	if addr.Is6() {
		if addr == netip.MustParseAddr("fd00:ec2::254") {
			return blockedf("metadata address %s is not allowed", addr)
		}
		if addr == netip.MustParseAddr("::1") {
			if opts.AllowLoopback {
				return nil
			}
			return blockedf("non-public IPv6 %s", addr)
		}
		for _, p := range []string{
			"::/128", "fe80::/10", "ff00::/8", "fec0::/10",
			"2001:db8::/32", "3fff::/20", "2001::/23",
			"2002::/16", "64:ff9b::/96", "64:ff9b:1::/48", "100::/64",
		} {
			if netip.MustParsePrefix(p).Contains(addr) {
				return blockedf("non-public IPv6 %s", addr)
			}
		}
		if netip.MustParsePrefix("fc00::/7").Contains(addr) {
			if !opts.AllowPrivate {
				return blockedf("private IPv6 %s", addr)
			}
			return nil
		}
		if !netip.MustParsePrefix("2000::/3").Contains(addr) {
			return blockedf("non-global IPv6 %s", addr)
		}
		return nil
	}
	return blockedf("unsupported IP")
}

// ValidateURL validates scheme, host, port and resolves DNS to ensure every
// address is allowed under opts.
func ValidateURL(raw string, opts Options) (*url.URL, error) {
	if raw == "" || len(raw) > 4096 {
		return nil, blockedf("empty or oversized URL")
	}
	if strings.TrimSpace(raw) != raw {
		return nil, blockedf("URL has surrounding whitespace")
	}
	for _, r := range raw {
		if r <= 0x20 || r == 0x7f || r == '\\' {
			return nil, blockedf("URL contains invalid characters")
		}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, blockedf("invalid URL")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && !(opts.AllowHTTP && scheme == "http") {
		return nil, blockedf("scheme %q is not allowed", u.Scheme)
	}
	if u.User != nil {
		return nil, blockedf("credentials in URL are not allowed")
	}
	if u.Opaque != "" || u.Host == "" || u.Hostname() == "" {
		return nil, blockedf("URL is missing a host")
	}
	if strings.Contains(u.Host, "%") {
		return nil, blockedf("host zone identifiers are not allowed")
	}
	port := u.Port()
	if strings.HasSuffix(u.Host, ":") {
		return nil, blockedf("empty port is not allowed")
	}
	if port != "" {
		if err := validatePort(port); err != nil {
			return nil, err
		}
	}
	host, err := normalizeHost(u.Hostname())
	if err != nil {
		return nil, err
	}
	if err := checkHostname(host, opts); err != nil {
		return nil, err
	}
	if ip := net.ParseIP(host); ip != nil {
		if err := validateIP(ip, opts); err != nil {
			return nil, err
		}
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout(opts))
		defer cancel()
		addrs, err := lookupIP(ctx, host)
		if err != nil {
			return nil, fmt.Errorf("%w: resolve %q: %w", ErrBlockedURL, host, err)
		}
		if len(addrs) == 0 {
			return nil, blockedf("host %q resolved to no addresses", host)
		}
		for _, a := range addrs {
			if err := validateIP(a.IP, opts); err != nil {
				return nil, err
			}
		}
	}
	u.Scheme = scheme
	hostPort := host
	if strings.Contains(host, ":") {
		hostPort = "[" + host + "]"
	}
	if port != "" {
		hostPort = net.JoinHostPort(host, port)
	}
	if u.Host != hostPort {
		// Preserve explicit default port if the original had one; net.JoinHostPort
		// adds brackets for IPv6.
		u.Host = hostPort
	}
	return u, nil
}

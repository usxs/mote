package safehttp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func stubLookup(t *testing.T, fn func(ctx context.Context, host string) ([]net.IPAddr, error)) {
	t.Helper()
	old := lookupIP
	lookupIP = fn
	t.Cleanup(func() { lookupIP = old })
}

func publicLookup(host string) ([]net.IPAddr, error) {
	return []net.IPAddr{{IP: net.ParseIP("93.184.216.34")}}, nil
}

func TestValidateIP(t *testing.T) {
	tests := []struct {
		ip           string
		allowPrivate bool
		ok           bool
	}{
		// Public addresses.
		{ip: "8.8.8.8", ok: true},
		{ip: "1.1.1.1", ok: true},
		{ip: "93.184.216.34", ok: true},
		{ip: "172.15.255.255", ok: true},
		{ip: "172.32.0.1", ok: true},
		{ip: "192.167.0.1", ok: true},
		{ip: "198.20.0.1", ok: true},
		{ip: "100.63.255.255", ok: true},
		{ip: "100.128.0.0", ok: true},
		{ip: "2001:4860:4860::8888", ok: true},
		{ip: "2606:4700:4700::1111", ok: true},
		{ip: "::ffff:8.8.8.8", ok: true},

		// RFC1918, CGNAT, ULA: allowed only with AllowPrivate.
		{ip: "10.0.0.1", ok: false},
		{ip: "10.255.255.255", ok: false},
		{ip: "10.0.0.1", allowPrivate: true, ok: true},
		{ip: "172.16.0.1", ok: false},
		{ip: "172.31.255.255", ok: false},
		{ip: "172.16.0.1", allowPrivate: true, ok: true},
		{ip: "172.31.255.255", allowPrivate: true, ok: true},
		{ip: "192.168.1.1", ok: false},
		{ip: "192.168.1.1", allowPrivate: true, ok: true},
		{ip: "100.64.0.1", ok: false},
		{ip: "100.127.255.255", ok: false},
		{ip: "100.64.0.1", allowPrivate: true, ok: true},
		{ip: "100.127.255.255", allowPrivate: true, ok: true},
		{ip: "::ffff:10.0.0.1", ok: false},
		{ip: "::ffff:10.0.0.1", allowPrivate: true, ok: true},
		{ip: "fc00::1", ok: false},
		{ip: "fd12:3456::1", ok: false},
		{ip: "fc00::1", allowPrivate: true, ok: true},
		{ip: "fd12:3456::1", allowPrivate: true, ok: true},

		// Always blocked, even with AllowPrivate.
		{ip: "127.0.0.1", ok: false},
		{ip: "127.0.0.1", allowPrivate: true, ok: false},
		{ip: "127.255.255.254", allowPrivate: true, ok: false},
		{ip: "0.0.0.0", allowPrivate: true, ok: false},
		{ip: "0.1.2.3", allowPrivate: true, ok: false},
		{ip: "169.254.1.1", allowPrivate: true, ok: false},
		{ip: "169.254.169.254", allowPrivate: true, ok: false},
		{ip: "169.254.170.2", allowPrivate: true, ok: false},
		{ip: "168.63.129.16", allowPrivate: true, ok: false},
		{ip: "100.100.100.200", allowPrivate: true, ok: false},
		{ip: "224.0.0.1", allowPrivate: true, ok: false},
		{ip: "239.255.255.255", allowPrivate: true, ok: false},
		{ip: "240.0.0.1", allowPrivate: true, ok: false},
		{ip: "255.255.255.255", allowPrivate: true, ok: false},
		{ip: "192.0.0.1", allowPrivate: true, ok: false},
		{ip: "192.0.2.1", allowPrivate: true, ok: false},
		{ip: "198.51.100.1", allowPrivate: true, ok: false},
		{ip: "203.0.113.1", allowPrivate: true, ok: false},
		{ip: "198.18.0.1", allowPrivate: true, ok: false},
		{ip: "198.19.255.255", allowPrivate: true, ok: false},
		{ip: "192.88.99.1", allowPrivate: true, ok: false},
		{ip: "::1", allowPrivate: true, ok: false},
		{ip: "::", allowPrivate: true, ok: false},
		{ip: "::ffff:127.0.0.1", allowPrivate: true, ok: false},
		{ip: "::ffff:169.254.169.254", allowPrivate: true, ok: false},
		{ip: "fe80::1", allowPrivate: true, ok: false},
		{ip: "ff02::1", allowPrivate: true, ok: false},
		{ip: "fec0::1", allowPrivate: true, ok: false},
		{ip: "fd00:ec2::254", allowPrivate: true, ok: false},
		{ip: "2001:db8::1", allowPrivate: true, ok: false},
		{ip: "3fff::1", allowPrivate: true, ok: false},
		{ip: "2001::1", allowPrivate: true, ok: false},
		{ip: "2001:2::1", allowPrivate: true, ok: false},
		{ip: "2002:7f00:1::1", allowPrivate: true, ok: false},
		{ip: "64:ff9b::127.0.0.1", allowPrivate: true, ok: false},
		{ip: "100::1", allowPrivate: true, ok: false},
		{ip: "::2", allowPrivate: true, ok: false},
		{ip: "4000::1", allowPrivate: true, ok: false},
		{ip: "2001:1::1", allowPrivate: true, ok: false},
	}

	for _, tt := range tests {
		name := fmt.Sprintf("%s/allowPrivate=%v", tt.ip, tt.allowPrivate)
		t.Run(name, func(t *testing.T) {
			ip := net.ParseIP(tt.ip)
			if ip == nil {
				t.Fatalf("bad test IP %q", tt.ip)
			}
			err := validateIP(ip, Options{AllowPrivate: tt.allowPrivate})
			if tt.ok && err != nil {
				t.Fatalf("validateIP(%s) = %v, want nil", tt.ip, err)
			}
			if !tt.ok {
				if err == nil {
					t.Fatalf("validateIP(%s) = nil, want ErrBlockedURL", tt.ip)
				}
				if !errors.Is(err, ErrBlockedURL) {
					t.Fatalf("validateIP(%s) = %v, want ErrBlockedURL", tt.ip, err)
				}
			}
		})
	}
}

func TestAllowLoopbackOptIn(t *testing.T) {
	opts := Options{AllowPrivate: true, AllowLoopback: true}
	for _, ip := range []string{"127.0.0.1", "127.8.9.10", "::1", "::ffff:127.0.0.1", "10.0.0.5", "192.168.1.2", "fc00::1"} {
		if err := validateIP(net.ParseIP(ip), opts); err != nil {
			t.Errorf("validateIP(%s) with AllowLoopback = %v, want nil", ip, err)
		}
	}
	// Cloud metadata, unspecified and multicast/link-local stay blocked.
	for _, ip := range []string{"169.254.169.254", "169.254.170.2", "168.63.129.16", "100.100.100.200", "fd00:ec2::254", "0.0.0.0", "::", "fe80::1", "224.0.0.1", "ff02::1"} {
		if err := validateIP(net.ParseIP(ip), opts); !errors.Is(err, ErrBlockedURL) {
			t.Errorf("validateIP(%s) with AllowLoopback = %v, want ErrBlockedURL", ip, err)
		}
	}

	stubLookup(t, func(ctx context.Context, host string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}, nil
	})
	for _, raw := range []string{"http://127.0.0.1:8080/", "http://[::1]:8080/", "http://localhost:8080/", "http://app.localhost/"} {
		if _, err := ValidateURL(raw, Options{AllowHTTP: true, AllowPrivate: true, AllowLoopback: true}); err != nil {
			t.Errorf("ValidateURL(%q) with AllowLoopback = %v, want nil", raw, err)
		}
	}
	// Metadata hostnames are never exempted, even with every opt-in enabled.
	for _, raw := range []string{"http://metadata.google.internal/", "http://metadata/", "http://instance-data/", "http://printer.local/"} {
		if _, err := ValidateURL(raw, Options{AllowHTTP: true, AllowPrivate: true, AllowLoopback: true}); !errors.Is(err, ErrBlockedURL) {
			t.Errorf("ValidateURL(%q) with AllowLoopback = %v, want ErrBlockedURL", raw, err)
		}
	}
}

func TestValidateURLValid(t *testing.T) {
	var lookedUp []string
	stubLookup(t, func(ctx context.Context, host string) ([]net.IPAddr, error) {
		lookedUp = append(lookedUp, host)
		return publicLookup(host)
	})

	tests := []struct {
		raw  string
		opts Options
	}{
		{raw: "https://example.com/path?q=1#frag"},
		{raw: "https://example.com.:8443/"},
		{raw: "HTTPS://Example.COM/"},
		{raw: "https://example.com:1/"},
		{raw: "https://example.com:80/"},
		{raw: "https://example.com:65535/"},
		{raw: "https://93.184.216.34/file"},
		{raw: "https://[2606:4700:4700::1111]/"},
		{raw: "https://[::ffff:8.8.8.8]/"},
		{raw: "http://example.com/", opts: Options{AllowHTTP: true}},
		{raw: "https://10.0.0.1/", opts: Options{AllowPrivate: true}},
		{raw: "https://172.16.5.4/", opts: Options{AllowPrivate: true}},
		{raw: "https://192.168.1.20/", opts: Options{AllowPrivate: true}},
		{raw: "https://100.64.0.1/", opts: Options{AllowPrivate: true}},
		{raw: "https://[fc00::1]/", opts: Options{AllowPrivate: true}},
		{raw: "https://[fd12:3456::1]/", opts: Options{AllowPrivate: true}},
	}
	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			u, err := ValidateURL(tt.raw, tt.opts)
			if err != nil {
				t.Fatalf("ValidateURL(%q) error = %v", tt.raw, err)
			}
			if u == nil {
				t.Fatal("ValidateURL returned nil URL")
			}
			if strings.HasPrefix(strings.ToLower(tt.raw), "https") && u.Scheme != "https" {
				t.Fatalf("scheme = %q, want https", u.Scheme)
			}
		})
	}

	if len(lookedUp) == 0 {
		t.Fatal("expected DNS lookups")
	}
	for _, host := range lookedUp {
		if host != strings.ToLower(host) || strings.HasSuffix(host, ".") {
			t.Fatalf("lookup host was not normalized: %q", host)
		}
	}
}

func TestValidateURLBlocked(t *testing.T) {
	stubLookup(t, func(ctx context.Context, host string) ([]net.IPAddr, error) {
		return publicLookup(host)
	})

	tests := []string{
		"",
		"not a url",
		"/relative/path",
		"//example.com/path",
		"ftp://example.com/file",
		"file:///etc/passwd",
		"gopher://example.com/",
		"javascript:alert(1)",
		"https://",
		"https:///path",
		"https://user:pass@example.com/",
		"https://user@example.com/",
		"https://@example.com/",
		"https://example.com:0/",
		"https://example.com:65536/",
		"https://example.com:99999999999999999999/",
		"https://example.com:/",
		"https://example.com:abc/",
		"https://example.com/a b",
		"https://example.com/\nX",
		" https://example.com/",
		"https://example.com\\@127.0.0.1/",
		"https://localhost/",
		"https://LOCALHOST./",
		"https://app.localhost/",
		"https://printer.local/",
		"https://local/",
		"https://localhost.localdomain/",
		"https://metadata.google.internal/",
		"https://metadata.goog/",
		"https://metadata/",
		"https://instance-data/",
		"https://169.254.169.254/latest/meta-data/",
		"https://169.254.170.2/v2/credentials",
		"https://168.63.129.16/machine?comp=goalstate",
		"https://100.100.100.200/latest/meta-data/",
		"https://[fd00:ec2::254]/",
		"https://[fe80::1%25eth0]/",
		"https://127.0.0.1/",
		"https://[::1]/",
		"https://[::ffff:127.0.0.1]/",
		"https://10.0.0.1/",
		"https://172.16.0.1/",
		"https://192.168.1.1/",
		"https://100.64.0.1/",
		"https://[fc00::1]/",
		"https://198.18.0.1/",
		"https://192.0.2.1/",
		"https://[2001:db8::1]/",
		"https://example.com../",
		"https://.example.com/",
		"http://example.com/",
		"https://[::2]/",
		"https://[4000::1]/",
		"https://[2001:1::1]/",
	}
	for _, raw := range tests {
		t.Run(raw, func(t *testing.T) {
			if _, err := ValidateURL(raw, Options{}); err == nil {
				t.Fatalf("ValidateURL(%q) = nil, want error", raw)
			} else if !errors.Is(err, ErrBlockedURL) {
				t.Fatalf("ValidateURL(%q) = %v, want ErrBlockedURL", raw, err)
			}
		})
	}

	// Disallowed even when AllowHTTP/AllowPrivate are set.
	blockedWithOptions := []string{
		"ftp://example.com/file",
		"file:///etc/passwd",
		"https://localhost/",
		"https://foo.localhost/",
		"https://foo.local/",
		"https://metadata.google.internal/",
		"https://127.0.0.1/",
		"https://[::1]/",
		"https://169.254.169.254/",
		"https://[fe80::1]/",
		"https://224.0.0.1/",
		"https://[ff02::1]/",
		"https://0.0.0.0/",
		"https://255.255.255.255/",
		"https://198.18.0.1/",
		"https://192.0.2.1/",
		"https://[2001:db8::1]/",
		"https://168.63.129.16/",
		"https://100.100.100.200/",
		"https://[fd00:ec2::254]/",
		"https://[::ffff:127.0.0.1]/",
		"https://240.0.0.1/",
		"https://[2002:7f00:1::1]/",
	}
	for _, raw := range blockedWithOptions {
		t.Run("allow-all/"+raw, func(t *testing.T) {
			_, err := ValidateURL(raw, Options{AllowHTTP: true, AllowPrivate: true})
			if !errors.Is(err, ErrBlockedURL) {
				t.Fatalf("ValidateURL(%q) = %v, want ErrBlockedURL", raw, err)
			}
		})
	}
}

func TestValidateURLDNS(t *testing.T) {
	t.Run("all public allowed", func(t *testing.T) {
		stubLookup(t, func(ctx context.Context, host string) ([]net.IPAddr, error) {
			return []net.IPAddr{
				{IP: net.ParseIP("93.184.216.34")},
				{IP: net.ParseIP("2606:4700:4700::1111")},
			}, nil
		})
		if _, err := ValidateURL("https://example.com/", Options{}); err != nil {
			t.Fatalf("ValidateURL error = %v", err)
		}
	})

	t.Run("any private blocks by default", func(t *testing.T) {
		stubLookup(t, func(ctx context.Context, host string) ([]net.IPAddr, error) {
			return []net.IPAddr{
				{IP: net.ParseIP("93.184.216.34")},
				{IP: net.ParseIP("10.0.0.5")},
			}, nil
		})
		_, err := ValidateURL("https://example.com/", Options{})
		if !errors.Is(err, ErrBlockedURL) {
			t.Fatalf("ValidateURL error = %v, want ErrBlockedURL", err)
		}
	})

	t.Run("private allowed with AllowPrivate", func(t *testing.T) {
		stubLookup(t, func(ctx context.Context, host string) ([]net.IPAddr, error) {
			return []net.IPAddr{
				{IP: net.ParseIP("93.184.216.34")},
				{IP: net.ParseIP("10.0.0.5")},
			}, nil
		})
		if _, err := ValidateURL("https://example.com/", Options{AllowPrivate: true}); err != nil {
			t.Fatalf("ValidateURL error = %v", err)
		}
	})

	t.Run("any loopback blocks even with AllowPrivate", func(t *testing.T) {
		stubLookup(t, func(ctx context.Context, host string) ([]net.IPAddr, error) {
			return []net.IPAddr{
				{IP: net.ParseIP("93.184.216.34")},
				{IP: net.ParseIP("127.0.0.1")},
			}, nil
		})
		_, err := ValidateURL("https://example.com/", Options{AllowPrivate: true})
		if !errors.Is(err, ErrBlockedURL) {
			t.Fatalf("ValidateURL error = %v, want ErrBlockedURL", err)
		}
	})

	t.Run("numeric host resolving to loopback blocked", func(t *testing.T) {
		var lookedHost string
		stubLookup(t, func(ctx context.Context, host string) ([]net.IPAddr, error) {
			lookedHost = host
			return []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}, nil
		})
		_, err := ValidateURL("https://2130706433/", Options{AllowPrivate: true})
		if !errors.Is(err, ErrBlockedURL) {
			t.Fatalf("ValidateURL error = %v, want ErrBlockedURL", err)
		}
		if lookedHost != "2130706433" {
			t.Fatalf("looked up host = %q, want 2130706433", lookedHost)
		}
	})

	t.Run("no addresses blocked", func(t *testing.T) {
		stubLookup(t, func(ctx context.Context, host string) ([]net.IPAddr, error) {
			return nil, nil
		})
		_, err := ValidateURL("https://example.com/", Options{})
		if !errors.Is(err, ErrBlockedURL) {
			t.Fatalf("ValidateURL error = %v, want ErrBlockedURL", err)
		}
	})

	t.Run("lookup error fails closed", func(t *testing.T) {
		stubLookup(t, func(ctx context.Context, host string) ([]net.IPAddr, error) {
			return nil, errors.New("dns failure")
		})
		_, err := ValidateURL("https://example.com/", Options{})
		if !errors.Is(err, ErrBlockedURL) {
			t.Fatalf("ValidateURL = %v, want ErrBlockedURL", err)
		}
	})

	t.Run("single-label and private internal names use AllowPrivate", func(t *testing.T) {
		stubLookup(t, func(ctx context.Context, host string) ([]net.IPAddr, error) {
			return []net.IPAddr{{IP: net.ParseIP("10.0.0.8")}}, nil
		})
		for _, raw := range []string{"https://nas/", "https://nas.internal/"} {
			if _, err := ValidateURL(raw, Options{}); !errors.Is(err, ErrBlockedURL) {
				t.Errorf("ValidateURL(%q) without AllowPrivate = %v, want ErrBlockedURL", raw, err)
			}
			if _, err := ValidateURL(raw, Options{AllowPrivate: true}); err != nil {
				t.Errorf("ValidateURL(%q) with AllowPrivate = %v, want nil", raw, err)
			}
		}
	})

	t.Run("localhost names are not resolved", func(t *testing.T) {
		called := false
		stubLookup(t, func(ctx context.Context, host string) ([]net.IPAddr, error) {
			called = true
			return publicLookup(host)
		})
		for _, raw := range []string{"https://localhost/", "https://x.localhost/", "https://x.local/", "https://metadata.google.internal/"} {
			if _, err := ValidateURL(raw, Options{AllowPrivate: true}); !errors.Is(err, ErrBlockedURL) {
				t.Errorf("ValidateURL(%q) = %v, want ErrBlockedURL", raw, err)
			}
		}
		if called {
			t.Fatal("lookupIP was called for a blocked hostname")
		}
	})

	t.Run("lookup timeout from options", func(t *testing.T) {
		stubLookup(t, func(ctx context.Context, host string) ([]net.IPAddr, error) {
			deadline, ok := ctx.Deadline()
			if !ok {
				t.Fatal("lookup context has no deadline")
			}
			if time.Until(deadline) > time.Second {
				t.Fatalf("lookup deadline too far in the future: %v", time.Until(deadline))
			}
			return publicLookup(host)
		})
		if _, err := ValidateURL("https://example.com/", Options{Timeout: 500 * time.Millisecond}); err != nil {
			t.Fatalf("ValidateURL error = %v", err)
		}
	})
}

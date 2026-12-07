package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNewTLSSniffListener(t *testing.T) {
	cert := newTestCertificate(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS != nil {
			_, _ = io.WriteString(w, "tls")
			return
		}
		_, _ = io.WriteString(w, "plain")
	})}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(newTLSSniffListener(ln, &tls.Config{
			Certificates: []tls.Certificate{cert},
			MinVersion:   tls.VersionTLS12,
			NextProtos:   []string{"http/1.1"},
		}))
	}()
	t.Cleanup(func() {
		_ = srv.Close()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	})

	addr := ln.Addr().String()
	if got := readBody(t, http.DefaultClient, "http://"+addr); got != "plain" {
		t.Fatalf("plaintext body = %q, want plain", got)
	}
	tlsClient := &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}}
	if got := readBody(t, tlsClient, "https://"+addr); got != "tls" {
		t.Fatalf("TLS body = %q, want tls", got)
	}
}

func TestTLSSniffListenerDoesNotBlockOnIdleConn(t *testing.T) {
	cert := newTestCertificate(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "plain")
	})}
	sniff := newTLSSniffListener(ln, &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
		NextProtos:   []string{"http/1.1"},
	}).(*tlsSniffListener)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(sniff)
	}()
	t.Cleanup(func() {
		_ = srv.Close()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	})

	idle, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer idle.Close()
	for i := 0; i < 100 && len(sniff.sem) == 0; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if len(sniff.sem) == 0 {
		t.Fatal("idle connection was not accepted")
	}

	client := &http.Client{Timeout: 3 * time.Second}
	if got := readBody(t, client, "http://"+ln.Addr().String()); got != "plain" {
		t.Fatalf("plaintext body = %q, want plain", got)
	}
}

func TestRedirectPlaintextToHTTPS(t *testing.T) {
	h := redirectPlaintextToHTTPS(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	tests := []struct {
		name     string
		method   string
		target   string
		remote   string
		headers  map[string]string
		tls      bool
		want     int
		location string
	}{
		{
			name:     "lan http",
			method:   http.MethodGet,
			target:   "http://192.168.100.1:8787/admin/?x=1",
			remote:   "192.168.100.50:1234",
			want:     http.StatusPermanentRedirect,
			location: "https://192.168.100.1:8787/admin/?x=1",
		},
		{
			name:     "lan post",
			method:   http.MethodPost,
			target:   "http://192.168.100.1:8787/api/auth/login",
			remote:   "192.168.100.50:1234",
			want:     http.StatusPermanentRedirect,
			location: "https://192.168.100.1:8787/api/auth/login",
		},
		{
			name:    "cloudflare ray",
			method:  http.MethodGet,
			target:  "http://www.starspace.cc/admin/",
			remote:  "172.18.0.1:1234",
			headers: map[string]string{"CF-Ray": "test"},
			want:    http.StatusNoContent,
		},
		{
			name:    "cloudflare client ip",
			method:  http.MethodGet,
			target:  "http://www.starspace.cc/admin/",
			remote:  "172.18.0.1:1234",
			headers: map[string]string{"CF-Connecting-IP": "203.0.113.10"},
			want:    http.StatusNoContent,
		},
		{
			name:   "https",
			method: http.MethodGet,
			target: "https://192.168.100.1:8787/admin/",
			remote: "192.168.100.50:1234",
			tls:    true,
			want:   http.StatusNoContent,
		},
		{
			name:   "healthz",
			method: http.MethodGet,
			target: "http://192.168.100.1:8787/healthz",
			remote: "192.168.100.50:1234",
			want:   http.StatusNoContent,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.target, nil)
			req.RemoteAddr = tt.remote
			for key, value := range tt.headers {
				req.Header.Set(key, value)
			}
			if tt.tls {
				req.TLS = &tls.ConnectionState{}
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d", rec.Code, tt.want)
			}
			if got := rec.Header().Get("Location"); got != tt.location {
				t.Fatalf("Location = %q, want %q", got, tt.location)
			}
		})
	}
}

func readBody(t *testing.T, client *http.Client, url string) string {
	t.Helper()
	resp, err := client.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func newTestCertificate(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	return cert
}

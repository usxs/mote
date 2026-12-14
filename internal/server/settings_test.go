package server

import (
	"testing"
)

func TestSiteConfigSiteURLValidation(t *testing.T) {
	tests := []struct {
		name    string
		siteURL string
		wantErr bool
	}{
		{name: "empty uses request origin", siteURL: ""},
		{name: "bare https origin", siteURL: "https://www.example.com"},
		{name: "origin with port", siteURL: "http://127.0.0.1:8080"},
		{name: "ipv6 origin", siteURL: "https://[2001:db8::1]:8443"},
		{name: "path rejected", siteURL: "https://www.example.com/v1", wantErr: true},
		{name: "query rejected", siteURL: "https://www.example.com?token=1", wantErr: true},
		{name: "fragment rejected", siteURL: "https://www.example.com#top", wantErr: true},
		{name: "credentials rejected", siteURL: "https://admin:secret@www.example.com", wantErr: true},
		{name: "scheme rejected", siteURL: "ftp://www.example.com", wantErr: true},
		{name: "relative rejected", siteURL: "//www.example.com", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sc := defaultSiteConfig()
			sc.SiteURL = tt.siteURL
			err := sc.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestDecodeSEOConfigPreservesIndexingDefault(t *testing.T) {
	got := decodeSEOConfig(`{"default_title":"Custom title"}`, defaultSEOConfig())
	if !got.AllowIndexing {
		t.Fatal("missing allow_indexing must keep the default true")
	}
	if got.DefaultTitle != "Custom title" {
		t.Fatalf("default_title = %q", got.DefaultTitle)
	}

	got = decodeSEOConfig(`{"allow_indexing":false}`, defaultSEOConfig())
	if got.AllowIndexing {
		t.Fatal("explicit allow_indexing=false must be honored")
	}
}

func TestSiteConfigSiteURLNormalized(t *testing.T) {
	sc := defaultSiteConfig()
	sc.SiteURL = "  https://www.example.com/  "
	got := sc.normalized().SiteURL
	if got != "https://www.example.com" {
		t.Fatalf("normalized site URL = %q", got)
	}
}

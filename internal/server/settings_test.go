package server

import (
	"strings"
	"testing"
)

func TestValidateBackendOrigin(t *testing.T) {
	valid := []string{
		"",
		"https://api.example.com",
		"https://api.example.com/",
		"http://127.0.0.1:8080",
		"https://[2001:db8::1]:8443",
		"https://api-1.example.co.uk",
	}
	for _, raw := range valid {
		if err := validateBackendOrigin(raw); err != nil {
			t.Errorf("validateBackendOrigin(%q) = %v, want nil", raw, err)
		}
	}

	invalid := map[string]string{
		"api.example.com":                   "完整的 http(s)",
		"ftp://api.example.com":             "完整的 http(s)",
		"https://":                          "完整的 http(s)",
		"https://api.example.com/path":      "不能包含路径",
		"https://api.example.com/v1/":       "不能包含路径",
		"https://api.example.com//":         "不能包含路径",
		"https://user:pass@api.example.com": "账号信息",
		"https://api.example.com?x=1":       "查询参数",
		"https://api.example.com/?x=1":      "查询参数",
		"https://api.example.com#section":   "锚点",
	}
	for raw, want := range invalid {
		err := validateBackendOrigin(raw)
		if err == nil {
			t.Errorf("validateBackendOrigin(%q) should fail", raw)
			continue
		}
		if !strings.Contains(err.Error(), want) {
			t.Errorf("validateBackendOrigin(%q) = %v, want text %q", raw, err, want)
		}
	}
}

func TestSiteConfigBackendURLValidation(t *testing.T) {
	tests := []struct {
		name    string
		backend string
		wantErr bool
	}{
		{name: "empty uses request origin", backend: ""},
		{name: "bare https origin", backend: "https://api.example.com"},
		{name: "origin with port", backend: "http://127.0.0.1:8080"},
		{name: "path rejected", backend: "https://api.example.com/v1", wantErr: true},
		{name: "query rejected", backend: "https://api.example.com?token=1", wantErr: true},
		{name: "fragment rejected", backend: "https://api.example.com#top", wantErr: true},
		{name: "credentials rejected", backend: "https://admin:secret@api.example.com", wantErr: true},
		{name: "scheme rejected", backend: "ftp://api.example.com", wantErr: true},
		{name: "relative rejected", backend: "//api.example.com", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sc := defaultSiteConfig()
			sc.BackendURL = tt.backend
			err := sc.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestSiteConfigBackendURLNormalized(t *testing.T) {
	sc := defaultSiteConfig()
	sc.BackendURL = "  https://api.example.com/  "
	got := sc.normalized().BackendURL
	if got != "https://api.example.com" {
		t.Fatalf("normalized backend URL = %q", got)
	}
}

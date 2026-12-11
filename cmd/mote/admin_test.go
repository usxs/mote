package main

import (
	"reflect"
	"testing"
)

func TestNormalizeAdminArgs(t *testing.T) {
	tests := []struct {
		name string
		in   []string
		want []string
	}{
		{
			name: "positional before flags",
			in:   []string{"set-username", "new-admin", "--data-dir", "/srv/mote"},
			want: []string{"--data-dir", "/srv/mote", "set-username", "new-admin"},
		},
		{
			name: "equals form and boolean flag",
			in:   []string{"set-password", "--stdin", "--data-dir=/srv/mote"},
			want: []string{"--stdin", "--data-dir=/srv/mote", "set-password"},
		},
		{
			name: "double dash ends flag parsing",
			in:   []string{"status", "--", "--data-dir", "/srv/mote"},
			want: []string{"status", "--data-dir", "/srv/mote"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalizeAdminArgs(tt.in); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("normalizeAdminArgs(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

package mediapath

import (
	"path/filepath"
	"testing"
)

func TestParseAndResolve(t *testing.T) {
	for _, raw := range []string{"/media/abc.webp", "/media/a-640.webp", "/media/snake_case.webp"} {
		name, ok := Parse(raw)
		if !ok || name != raw[len("/media/"):] {
			t.Fatalf("Parse(%q) = %q, %v", raw, name, ok)
		}
	}
	invalid := []string{
		"/media/", "/media/../etc/passwd", "/media/default/abc.webp", "/media/default/../x",
		"/media/default/a/b", "/media/unknown/x", "/media/.hidden", "/media//x", "/other/x",
		"/media/x?y=1", "/media/a%2fb", "/media/a b.webp", "/media/",
	}
	for _, raw := range invalid {
		if _, ok := Parse(raw); ok {
			t.Fatalf("Parse(%q) unexpectedly succeeded", raw)
		}
	}
	dest, ok := Resolve("/data/uploads", "/media/a.webp")
	if !ok || dest != filepath.Join("/data/uploads", "a.webp") {
		t.Fatalf("Resolve = %q %v", dest, ok)
	}
}

func TestUUID(t *testing.T) {
	if !ValidUUID("123e4567-e89b-42d3-a456-426614174000") {
		t.Fatal("expected valid uuid")
	}
	for _, bad := range []string{"default", "not-a-uuid", "123e4567-e89b-42d3-a456-42661417400", "123E4567-E89B-42D3-A456-426614174000"} {
		if ValidUUID(bad) {
			t.Fatalf("ValidUUID(%q) = true", bad)
		}
	}
	id, err := NewUUID()
	if err != nil || !ValidUUID(id) {
		t.Fatalf("NewUUID = %q, %v", id, err)
	}
}

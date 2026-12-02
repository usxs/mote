package textutil

import "testing"

func TestSlugify(t *testing.T) {
	cases := map[string]string{
		"Hello Mote":                  "hello-mote",
		"  Go 1.22 新特性  ":             "go-1-22",
		"Cloudflare Pages & Workers!": "cloudflare-pages-workers",
		"":                            "",
		"---":                         "",
	}
	for in, want := range cases {
		if got := Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestInitial(t *testing.T) {
	cases := map[string]string{
		"mote": "M",
		"导航":   "导",
		"  Ā ": "Ā",
		"":     "·",
	}
	for in, want := range cases {
		if got := Initial(in); got != want {
			t.Errorf("Initial(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTruncateRunes(t *testing.T) {
	if got := TruncateRunes("你好世界", 2); got != "你好…" {
		t.Errorf("got %q", got)
	}
	if got := TruncateRunes("short", 10); got != "short" {
		t.Errorf("got %q", got)
	}
	if got := TruncateRunes("x", 0); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestExcerptStripsHTML(t *testing.T) {
	got := Excerpt("<p>Hello <strong>世界</strong>&amp; friends</p>", 8)
	want := "Hello 世界…"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestReadingMinutes(t *testing.T) {
	if got := ReadingMinutes(""); got != 1 {
		t.Errorf("empty = %d, want 1", got)
	}
	if got := ReadingMinutes("<p>你好世界</p>"); got != 1 {
		t.Errorf("short = %d, want 1", got)
	}
}

func TestJoinURL(t *testing.T) {
	cases := []struct{ base, path, want string }{
		{"https://example.com/", "/api", "https://example.com/api"},
		{"https://example.com", "api", "https://example.com/api"},
		{"https://example.com", "", "https://example.com"},
	}
	for _, c := range cases {
		if got := JoinURL(c.base, c.path); got != c.want {
			t.Errorf("JoinURL(%q,%q) = %q, want %q", c.base, c.path, got, c.want)
		}
	}
}

package server

import "testing"

func TestAbsoluteMediaHTML(t *testing.T) {
	in := `<p><img src="/media/a.webp" alt="x"><a href="/media/a.pdf">pdf</a><img src="https://cdn.example.com/b.webp"></p>`
	want := `<p><img src="https://api.example.com/media/a.webp" alt="x"><a href="https://api.example.com/media/a.pdf">pdf</a><img src="https://cdn.example.com/b.webp"></p>`
	if got := absoluteMediaHTML(in, "https://api.example.com/"); got != want {
		t.Fatalf("absoluteMediaHTML() = %q, want %q", got, want)
	}
	if got := absoluteMediaHTML(in, "  "); got != in {
		t.Fatalf("empty base should keep content, got %q", got)
	}
}

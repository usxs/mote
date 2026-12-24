package server

import "testing"

func TestInjectAnalytics(t *testing.T) {
	shell := []byte("<html><body><div id=\"main\"></div></body></html>")
	snippet := `<script defer src="https://umami.example/script.js" data-website-id="abc"></script>`

	got := string(injectAnalytics(shell, snippet))
	want := "<html><body><div id=\"main\"></div>" + snippet + "\n</body></html>"
	if got != want {
		t.Fatalf("injectAnalytics() = %q, want %q", got, want)
	}
	if got := string(injectAnalytics(shell, "  \n\t ")); got != string(shell) {
		t.Fatalf("blank analytics changed shell: %q", got)
	}
	if got := string(injectAnalytics([]byte("<html></html>"), snippet)); got != "<html></html>" {
		t.Fatalf("shell without body closing tag changed: %q", got)
	}
}

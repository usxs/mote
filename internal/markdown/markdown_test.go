package markdown

import (
	"strings"
	"testing"
)

func TestRenderSafeNeutralisesUnsafeURLs(t *testing.T) {
	out := RenderSafe("[click](javascript:alert(1)) ![x](data:image/svg+xml,test) [ok](https://example.com)")
	lower := strings.ToLower(out)
	if strings.Contains(lower, "javascript:") {
		t.Fatalf("javascript URL survived: %s", out)
	}
	if strings.Contains(lower, "data:image") {
		t.Fatalf("data URL survived: %s", out)
	}
	if !strings.Contains(out, `href="https://example.com"`) {
		t.Fatalf("safe link was removed: %s", out)
	}
	// Raw HTML is never passed through: goldmark omits it (or escapes it,
	// depending on renderer settings), so no executable tag may survive.
	out = RenderSafe("<script>alert(1)</script>")
	if strings.Contains(out, "<script>") {
		t.Fatalf("raw HTML was not neutralised: %s", out)
	}
	if !strings.Contains(out, "raw HTML omitted") && !strings.Contains(out, "&lt;script&gt;") {
		t.Fatalf("unexpected raw HTML handling: %s", out)
	}
}

package markdown

import (
	"strings"
	"testing"
)

func TestRenderMath(t *testing.T) {
	out := Render("行内 $E=mc^2$ 与 $$a^2+b^2=c^2$$，价格 $5 和 $10 保持不变。\n\n$$x$$ 后面文字\n\n$$\n\\int_0^1 x^2 dx\n$$\n")
	for _, want := range []string{
		`<span class="math math-inline">E=mc^2</span>`,
		`<span class="math math-inline math-display">a^2+b^2=c^2</span>`,
		`<span class="math math-inline math-display">x</span> 后面文字`,
		`<div class="math math-block">\int_0^1 x^2 dx</div>`,
		`价格 $5 和 $10 保持不变`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in %s", want, out)
		}
	}
}

func TestRenderMathEscapesHTML(t *testing.T) {
	out := Render("$<img src=x onerror=alert(1)>$")
	if strings.Contains(out, "<img") {
		t.Fatalf("math emitted raw HTML: %s", out)
	}
	if !strings.Contains(out, "&lt;img") {
		t.Fatalf("math content was not escaped: %s", out)
	}
}

func TestRenderExtendedMarkdown(t *testing.T) {
	src := "# 标题\n\n" +
		"```mermaid\ngraph TD\n  A --> B\n```\n\n" +
		"```go\nfmt.Println(\"hi\")\n```\n\n" +
		"- [x] 完成\n\n" +
		"| a | b |\n|---|---|\n| 1 | 2 |\n\n" +
		"脚注[^1]\n\n[^1]: 说明\n\n" +
		"术语\n: 定义\n\n" +
		":smile: ~~删除~~ https://example.com\n"
	out := Render(src)
	for _, want := range []string{
		`<h1 id="heading">标题</h1>`,
		`<code class="language-mermaid">graph TD`,
		`class="chroma"`,
		`type="checkbox"`,
		`<table>`,
		`class="footnote-ref"`,
		`<dl>`,
		`<dt>术语</dt>`,
		`<dd>定义</dd>`,
		`&#x1f604;`,
		`<del>删除</del>`,
		`<a href="https://example.com">https://example.com</a>`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in %s", want, out)
		}
	}
}

func TestRenderStillOmitsRawHTML(t *testing.T) {
	out := Render("<script>alert(1)</script>\n\n<div>raw</div>")
	if strings.Contains(out, "<script") || strings.Contains(out, "<div>raw") {
		t.Fatalf("raw HTML was emitted: %s", out)
	}
	if !strings.Contains(out, "raw HTML omitted") {
		t.Fatalf("unexpected raw HTML output: %s", out)
	}
}

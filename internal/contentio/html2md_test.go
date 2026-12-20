package contentio

import "testing"

func TestHTMLToMarkdownBlocksAndInline(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "headings and paragraphs",
			in:   "<h1>Title</h1><p>First   paragraph\nwith <strong>bold</strong> and <em>italic</em>.</p><h3>Sub</h3>",
			want: "# Title\n\nFirst paragraph with **bold** and *italic*.\n\n### Sub",
		},
		{
			name: "breaks and hr",
			in:   "<p>Line one<br>Line two<br/>Line three</p><hr><p>Next</p>",
			want: "Line one\nLine two\nLine three\n\n---\n\nNext",
		},
		{
			name: "inline variants",
			in:   "<p><b>Bold</b> <i>Italic</i> <s>Strike</s> <del>Del</del> <code>x := 1</code></p>",
			want: "**Bold** *Italic* ~~Strike~~ ~~Del~~ `x := 1`",
		},
		{
			name: "links and images",
			in:   `<p>Visit <a href="https://example.com/a?b=1&amp;c=2" title="t">Example</a>.</p><p><a href='/x'><img src="/media/a.png" alt="A [pic]"/></a><img src=/media/b.png alt='Bee'></p>`,
			want: "Visit [Example](https://example.com/a?b=1&c=2).\n\n[![A \\[pic\\]](/media/a.png)](/x)![Bee](/media/b.png)",
		},
		{
			name: "entities",
			in:   "<p>Tom &amp; Jerry &lt;3 &quot;quoted&quot; &#39;single&#39; &nbsp;end</p>",
			want: "Tom & Jerry <3 \"quoted\" 'single' \u00a0end",
		},
		{
			name: "blockquote",
			in:   "<blockquote><p>Quoted <strong>text</strong></p><p>Second</p></blockquote>",
			want: "> Quoted **text**\n>\n> Second",
		},
		{
			name: "nested blockquote",
			in:   "<blockquote><blockquote><p>Deep</p></blockquote></blockquote>",
			want: "> > Deep",
		},
		{
			name: "unordered list",
			in:   "<ul><li>One</li><li>Two <em>em</em></li></ul>",
			want: "- One\n- Two *em*",
		},
		{
			name: "nested mixed lists",
			in:   "<ul><li>Item<ul><li>Sub one</li><li>Sub two<ol start=\"3\"><li>Deep</li></ol></li></ul></li><li>Last</li></ul>",
			want: "- Item\n  - Sub one\n  - Sub two\n    3. Deep\n- Last",
		},
		{
			name: "ordered list",
			in:   "<ol><li>First</li><li>Second</li></ol>",
			want: "1. First\n2. Second",
		},
		{
			name: "pre code language",
			in:   "<pre><code class=\"language-go\">package main\n\nfunc main() {\n\tfmt.Println(\"hi\")\n}\n</code></pre>",
			want: "```go\npackage main\n\nfunc main() {\n\tfmt.Println(\"hi\")\n}\n```",
		},
		{
			name: "pre plain and fence length",
			in:   "<pre>a ``` b</pre>",
			want: "````\na ``` b\n````",
		},
		{
			name: "inline code with backticks",
			in:   "<p><code>a ` b</code> and <code>`edge`</code></p>",
			want: "``a ` b`` and `` `edge` ``",
		},
		{
			name: "blockquote containing code",
			in:   "<blockquote><pre><code class=\"language-js\">let x = 1;\n</code></pre></blockquote>",
			want: "> ```js\n> let x = 1;\n> ```",
		},
		{
			name: "div and unknown tags stripped",
			in:   "<div><section><p>Keep <span>span</span> text</p></section></div><article>Article text</article>",
			want: "Keep span text\n\nArticle text",
		},
		{
			name: "skip script style noscript",
			in:   `<p>Before</p><script type="text/javascript">if (a < b) { document.write("<p>bad</p>"); }</script><style>.x { color: red; } </style><noscript><p>No JS</p></noscript><p>After</p>`,
			want: "Before\n\nAfter",
		},
		{
			name: "skip comments and doctype",
			in:   "<!DOCTYPE html><!-- comment <p>hidden</p> --><p>Visible</p>",
			want: "Visible",
		},
		{
			name: "malformed unclosed paragraphs and inline",
			in:   "<p>One<p>Two <b>bold",
			want: "One\n\nTwo **bold**",
		},
		{
			name: "malformed list items and stray closer",
			in:   "</div><ul><li>Alpha<li>Beta</ul><p>Tail",
			want: "- Alpha\n- Beta\n\nTail",
		},
		{
			name: "implicit close p before block",
			in:   "<p>Intro<div>Block</div><p>After",
			want: "Intro\n\nBlock\n\nAfter",
		},
		{
			name: "uppercase tags and self closing",
			in:   "<P>Hello <BR/> World</P><HR/>",
			want: "Hello\nWorld\n\n---",
		},
		{
			name: "empty input",
			in:   "   \n\t ",
			want: "",
		},
		{
			name: "malformed attr spacing and quotes",
			in:   `<p><a HREF = "/a" >Link</a> <img ALT='Alt' SRC="/i.png" /></p>`,
			want: "[Link](/a) ![Alt](/i.png)",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := HTMLToMarkdown(tc.in); got != tc.want {
				t.Errorf("HTMLToMarkdown(%q):\n got: %q\nwant: %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestHTMLToMarkdownPreservesPreWhitespace(t *testing.T) {
	in := "<pre>  indented\n\nline with trailing  \n\ttabbed</pre>"
	want := "```\n  indented\n\nline with trailing  \n\ttabbed\n```"
	if got := HTMLToMarkdown(in); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestHTMLToMarkdownNormalizesBlankLines(t *testing.T) {
	in := "<p>A</p>\n\n\n<p>B</p><p></p><p>   </p><p>C</p>"
	want := "A\n\nB\n\nC"
	if got := HTMLToMarkdown(in); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Package markdown renders GitHub-flavoured Markdown for posts, pages and
// moments. Raw HTML is escaped by design: content is authored by an admin, but
// the same output is embedded in RSS and the public site, so a conservative
// renderer is the safer default.
package markdown

import (
	"bytes"
	stdhtml "html"
	"regexp"
	"strings"

	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/yuin/goldmark"
	emoji "github.com/yuin/goldmark-emoji"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
)

var md = goldmark.New(
	goldmark.WithExtensions(
		extension.GFM,
		extension.Footnote,
		extension.Typographer,
		extension.DefinitionList,
		emoji.Emoji,
		highlighting.NewHighlighting(
			highlighting.WithStyle("github"),
			highlighting.WithFormatOptions(chromahtml.WithClasses(true)),
		),
		&mathExtension{},
	),
	goldmark.WithParserOptions(
		parser.WithAutoHeadingID(),
	),
	goldmark.WithRendererOptions(
		html.WithHardWraps(),
		html.WithXHTML(),
	),
)

// Render converts Markdown to HTML.
func Render(src string) string {
	src = strings.TrimSpace(src)
	if src == "" {
		return ""
	}
	var buf bytes.Buffer
	if err := md.Convert([]byte(src), &buf); err != nil {
		return "<p>" + templateEscape(src) + "</p>"
	}
	return buf.String()
}

var unsafeURLAttribute = regexp.MustCompile(`(?i)(href|src)\s*=\s*("[^"]*"|'[^']*')`)

// RenderSafe renders Markdown that may come from an external source. Raw HTML
// is already escaped by Render; this additionally neutralises script-bearing
// URL schemes that Markdown links and images can carry.
func RenderSafe(src string) string {
	out := Render(src)
	return unsafeURLAttribute.ReplaceAllStringFunc(out, func(attr string) string {
		eq := strings.IndexByte(attr, '=')
		if eq < 0 {
			return attr
		}
		name := strings.ToLower(strings.TrimSpace(attr[:eq]))
		value := strings.Trim(strings.TrimSpace(attr[eq+1:]), `"'`)
		value = stdhtml.UnescapeString(value)
		value = strings.Map(func(r rune) rune {
			if r <= 0x20 || r == 0x7f {
				return -1
			}
			return r
		}, value)
		lower := strings.ToLower(value)
		if strings.HasPrefix(lower, "javascript:") || strings.HasPrefix(lower, "vbscript:") || strings.HasPrefix(lower, "data:") {
			if name == "href" {
				return `href="#"`
			}
			return `src=""`
		}
		return attr
	})
}

func templateEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&#34;")
	return r.Replace(s)
}

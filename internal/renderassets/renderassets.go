// Package renderassets embeds shared browser assets used to render Markdown
// enhancements (KaTeX, Mermaid, syntax highlighting) in the admin console and
// the public frontend.
package renderassets

import (
	"embed"
	"io/fs"
)

//go:embed all:static
var embedded embed.FS

// FS is rooted at the static directory, so "mote-markdown.js" and
// "vendor/katex/katex.min.js" are served directly.
var FS fs.FS

func init() {
	sub, err := fs.Sub(embedded, "static")
	if err != nil {
		panic(err)
	}
	FS = sub
}

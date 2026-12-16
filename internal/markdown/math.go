package markdown

import (
	"bytes"
	stdhtml "html"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

var (
	kindMathInline = ast.NewNodeKind("MoteMathInline")
	kindMathBlock  = ast.NewNodeKind("MoteMathBlock")
)

// MathInline is inline ($...$ or $$...$$) math rendered on the client by KaTeX.
type MathInline struct {
	ast.BaseInline
	Value   []byte
	Display bool
}

func (n *MathInline) Kind() ast.NodeKind { return kindMathInline }

func (n *MathInline) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{
		"Value":   string(n.Value),
		"Display": boolString(n.Display),
	}, nil)
}

// MathBlock is display ($$...$$) math rendered on the client by KaTeX.
type MathBlock struct {
	ast.BaseBlock
	Value  []byte
	closed bool
}

func (n *MathBlock) Kind() ast.NodeKind { return kindMathBlock }

func (n *MathBlock) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{
		"Value": string(n.Value),
	}, nil)
}

func boolString(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

type mathInlineParser struct{}

func (p *mathInlineParser) Trigger() []byte { return []byte{'$'} }

func (p *mathInlineParser) Parse(parent ast.Node, block text.Reader, pc parser.Context) ast.Node {
	line, _ := block.PeekLine()
	if len(line) == 0 || line[0] != '$' {
		return nil
	}
	line = trimLineEnding(line)
	n := 1
	if len(line) > 1 && line[1] == '$' {
		n = 2
	}
	start := n
	if start >= len(line) {
		return nil
	}
	if n == 1 {
		// Do not treat currency such as "$5" or "$ 5" as math.
		if line[start] == ' ' || line[start] == '\t' || isASCIIDigit(line[start]) {
			return nil
		}
	}
	for i := start; i < len(line); i++ {
		if line[i] == '\\' {
			i++
			continue
		}
		if line[i] != '$' {
			continue
		}
		if n == 1 {
			// Closing single-dollar delimiter: reject whitespace before it or
			// a digit directly after it so prose prices are left alone.
			if i == start || line[i-1] == ' ' || line[i-1] == '\t' {
				continue
			}
			if i+1 < len(line) && isASCIIDigit(line[i+1]) {
				continue
			}
			value := append([]byte(nil), line[start:i]...)
			block.Advance(i + 1)
			return &MathInline{Value: value}
		}
		if i+1 < len(line) && line[i+1] == '$' {
			value := append([]byte(nil), line[start:i]...)
			if len(value) == 0 {
				return nil
			}
			block.Advance(i + 2)
			return &MathInline{Value: value, Display: true}
		}
	}
	return nil
}

type mathBlockParser struct{}

func (p *mathBlockParser) Trigger() []byte { return []byte{'$'} }

func (p *mathBlockParser) Open(parent ast.Node, reader text.Reader, pc parser.Context) (ast.Node, parser.State) {
	line, _ := reader.PeekLine()
	pos := pc.BlockOffset()
	if pos < 0 || pos >= len(line) || line[pos] != '$' {
		return nil, parser.NoChildren
	}
	rest := line[pos:]
	if !bytes.HasPrefix(rest, []byte("$$")) {
		return nil, parser.NoChildren
	}
	body := trimLineEnding(rest[2:])
	if idx := findUnescapedDoubleDollar(body); idx >= 0 {
		if len(bytes.TrimSpace(body[idx+2:])) == 0 {
			node := &MathBlock{Value: bytes.TrimSpace(body[:idx]), closed: true}
			reader.AdvanceToEOL()
			return node, parser.NoChildren
		}
		// "$$...$$ text" on one line is inline display math followed by
		// normal paragraph content; leave it to the inline parser.
		return nil, parser.NoChildren
	}
	node := &MathBlock{}
	if trimmed := bytes.TrimSpace(body); len(trimmed) > 0 {
		node.Value = append(node.Value, trimmed...)
		node.Value = append(node.Value, '\n')
	}
	reader.AdvanceToEOL()
	return node, parser.NoChildren
}

func (p *mathBlockParser) Continue(node ast.Node, reader text.Reader, pc parser.Context) parser.State {
	mathNode, ok := node.(*MathBlock)
	if !ok {
		return parser.Close
	}
	if mathNode.closed {
		return parser.Close
	}
	line, _ := reader.PeekLine()
	if line == nil {
		mathNode.Value = bytes.TrimSpace(mathNode.Value)
		return parser.Close
	}
	body := bytes.TrimSpace(trimLineEnding(line))
	if idx := findUnescapedDoubleDollar(body); idx >= 0 {
		prefix := bytes.TrimSpace(body[:idx])
		if len(prefix) > 0 {
			mathNode.Value = append(mathNode.Value, prefix...)
			mathNode.Value = append(mathNode.Value, '\n')
		}
		mathNode.Value = bytes.TrimSpace(mathNode.Value)
		mathNode.closed = true
		reader.AdvanceToEOL()
		return parser.Close
	}
	if len(body) > 0 {
		mathNode.Value = append(mathNode.Value, body...)
		mathNode.Value = append(mathNode.Value, '\n')
	}
	reader.AdvanceToEOL()
	return parser.Continue | parser.NoChildren
}

func (p *mathBlockParser) Close(node ast.Node, reader text.Reader, pc parser.Context) {
	if n, ok := node.(*MathBlock); ok {
		n.Value = bytes.TrimSpace(n.Value)
	}
}

func (p *mathBlockParser) CanInterruptParagraph() bool { return true }
func (p *mathBlockParser) CanAcceptIndentedLine() bool { return false }

type mathRenderer struct{}

func (r *mathRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindMathInline, r.renderInline)
	reg.Register(kindMathBlock, r.renderBlock)
}

func (r *mathRenderer) renderInline(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*MathInline)
	class := "math math-inline"
	if n.Display {
		class += " math-display"
	}
	_, _ = w.WriteString(`<span class="` + class + `">` + stdhtml.EscapeString(string(n.Value)) + `</span>`)
	return ast.WalkSkipChildren, nil
}

func (r *mathRenderer) renderBlock(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*MathBlock)
	_, _ = w.WriteString(`<div class="math math-block">` + stdhtml.EscapeString(string(n.Value)) + "</div>\n")
	return ast.WalkSkipChildren, nil
}

type mathExtension struct{}

func (e *mathExtension) Extend(m goldmark.Markdown) {
	m.Parser().AddOptions(
		parser.WithBlockParsers(util.Prioritized(&mathBlockParser{}, 500)),
		parser.WithInlineParsers(util.Prioritized(&mathInlineParser{}, 500)),
	)
	m.Renderer().AddOptions(
		renderer.WithNodeRenderers(util.Prioritized(&mathRenderer{}, 500)),
	)
}

func trimLineEnding(line []byte) []byte {
	line = bytes.TrimSuffix(line, []byte("\n"))
	line = bytes.TrimSuffix(line, []byte("\r"))
	return line
}

func isASCIIDigit(b byte) bool { return b >= '0' && b <= '9' }

func findUnescapedDoubleDollar(b []byte) int {
	for i := 0; i+1 < len(b); i++ {
		if b[i] == '\\' {
			i++
			continue
		}
		if b[i] == '$' && b[i+1] == '$' {
			return i
		}
	}
	return -1
}

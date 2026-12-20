package contentio

import (
	"html"
	"strconv"
	"strings"
)

type htmlNode struct {
	tag      string
	text     string
	attrs    map[string]string
	children []*htmlNode
}

var htmlVoidTags = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true,
	"hr": true, "img": true, "input": true, "link": true, "meta": true,
	"param": true, "source": true, "track": true, "wbr": true,
}

var htmlSkipContentTags = map[string]bool{
	"script": true, "style": true, "noscript": true,
}

var htmlBlockTags = map[string]bool{
	"address": true, "article": true, "aside": true, "blockquote": true,
	"div": true, "dl": true, "dt": true, "dd": true, "fieldset": true,
	"figcaption": true, "figure": true, "footer": true, "form": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"header": true, "hr": true, "li": true, "main": true, "nav": true,
	"ol": true, "p": true, "pre": true, "section": true, "table": true,
	"thead": true, "tbody": true, "tfoot": true, "tr": true, "td": true,
	"th": true, "ul": true,
}

// HTMLToMarkdown converts an HTML fragment into Markdown without relying on
// an external HTML parser. Script, style, and noscript content is dropped.
func HTMLToMarkdown(input string) string {
	root := parseHTML(input)
	r := &htmlRenderer{}
	out := r.renderBlocks(root.children)
	return normalizeMarkdown(out)
}

type htmlParser struct {
	stack []*htmlNode
}

func parseHTML(input string) *htmlNode {
	root := &htmlNode{tag: "#root"}
	p := &htmlParser{stack: []*htmlNode{root}}
	s := input
	i := 0
	for i < len(s) {
		if s[i] != '<' {
			next := strings.IndexByte(s[i:], '<')
			if next < 0 {
				p.appendText(s[i:])
				break
			}
			p.appendText(s[i : i+next])
			i += next
			continue
		}

		if strings.HasPrefix(s[i:], "<!--") {
			end := strings.Index(s[i+4:], "-->")
			if end < 0 {
				break
			}
			i = i + 4 + end + 3
			continue
		}
		if strings.HasPrefix(s[i:], "<![CDATA[") {
			end := strings.Index(s[i+9:], "]]>")
			if end < 0 {
				p.appendRawText(s[i+9:])
				break
			}
			p.appendRawText(s[i+9 : i+9+end])
			i = i + 9 + end + 3
			continue
		}
		if strings.HasPrefix(s[i:], "<!") || strings.HasPrefix(s[i:], "<?") {
			end := strings.IndexByte(s[i:], '>')
			if end < 0 {
				break
			}
			i += end + 1
			continue
		}

		if i+1 < len(s) && s[i+1] == '/' {
			name, next := parseHTMLCloseTag(s, i)
			i = next
			if name != "" {
				p.closeTag(name)
			}
			continue
		}

		if i+1 < len(s) && isASCIILetter(s[i+1]) {
			name, attrs, selfClose, next := parseHTMLOpenTag(s, i)
			i = next
			if name == "" {
				continue
			}
			if htmlSkipContentTags[name] {
				if !selfClose {
					i = skipRawHTMLContent(s, i, name)
				}
				continue
			}
			p.handleOpenTag(name, attrs, selfClose)
			continue
		}

		p.appendRawText("<")
		i++
	}
	return root
}

func (p *htmlParser) currentNode() *htmlNode {
	return p.stack[len(p.stack)-1]
}

func (p *htmlParser) appendText(raw string) {
	if raw == "" {
		return
	}
	p.appendRawText(html.UnescapeString(raw))
}

func (p *htmlParser) appendRawText(text string) {
	if text == "" {
		return
	}
	cur := p.currentNode()
	if n := len(cur.children); n > 0 && cur.children[n-1].tag == "" {
		cur.children[n-1].text += text
		return
	}
	cur.children = append(cur.children, &htmlNode{text: text})
}

func (p *htmlParser) handleOpenTag(name string, attrs map[string]string, selfClose bool) {
	if htmlVoidTags[name] {
		selfClose = true
	}

	if isHTMLBlockTag(name) {
		p.closeOpenInScope("p")
	}
	switch name {
	case "li":
		p.closeOpenInScope("li", "ul", "ol")
	case "dt", "dd":
		p.closeOpenInScope("dt", "dl")
		p.closeOpenInScope("dd", "dl")
	case "tr":
		p.closeOpenInScope("tr", "table")
	case "td", "th":
		p.closeOpenInScope("td", "tr", "table")
		p.closeOpenInScope("th", "tr", "table")
	case "h1", "h2", "h3", "h4", "h5", "h6":
		p.closeOpenInScope("h1", "ul", "ol", "blockquote")
		p.closeOpenInScope("h2", "ul", "ol", "blockquote")
		p.closeOpenInScope("h3", "ul", "ol", "blockquote")
		p.closeOpenInScope("h4", "ul", "ol", "blockquote")
		p.closeOpenInScope("h5", "ul", "ol", "blockquote")
		p.closeOpenInScope("h6", "ul", "ol", "blockquote")
	}

	node := &htmlNode{tag: name, attrs: attrs}
	cur := p.currentNode()
	cur.children = append(cur.children, node)
	if !selfClose {
		p.stack = append(p.stack, node)
	}
}

// closeOpenInScope closes the nearest matching open tag unless one of the
// boundary tags is encountered first.
func (p *htmlParser) closeOpenInScope(target string, boundaries ...string) {
	for i := len(p.stack) - 1; i > 0; i-- {
		tag := p.stack[i].tag
		if tag == target {
			p.stack = p.stack[:i]
			return
		}
		for _, b := range boundaries {
			if tag == b {
				return
			}
		}
	}
}

func (p *htmlParser) closeTag(name string) {
	for i := len(p.stack) - 1; i > 0; i-- {
		if p.stack[i].tag == name {
			p.stack = p.stack[:i]
			return
		}
	}
}

func parseHTMLOpenTag(s string, pos int) (name string, attrs map[string]string, selfClose bool, next int) {
	attrs = make(map[string]string)
	i := pos + 1
	start := i
	for i < len(s) && isHTMLTagNameChar(s[i]) {
		i++
	}
	name = strings.ToLower(s[start:i])
	if name == "" {
		return "", attrs, false, pos + 1
	}

	for i < len(s) {
		for i < len(s) && isHTMLSpace(s[i]) {
			i++
		}
		if i >= len(s) {
			break
		}
		if s[i] == '>' {
			i++
			break
		}
		if s[i] == '/' && i+1 < len(s) && s[i+1] == '>' {
			selfClose = true
			i += 2
			break
		}

		attrStart := i
		for i < len(s) && !isHTMLSpace(s[i]) && s[i] != '=' && s[i] != '>' && s[i] != '/' {
			i++
		}
		if i == attrStart {
			i++
			continue
		}
		attrName := strings.ToLower(s[attrStart:i])
		for i < len(s) && isHTMLSpace(s[i]) {
			i++
		}
		attrValue := ""
		if i < len(s) && s[i] == '=' {
			i++
			for i < len(s) && isHTMLSpace(s[i]) {
				i++
			}
			if i < len(s) && (s[i] == '"' || s[i] == '\'') {
				quote := s[i]
				i++
				valStart := i
				for i < len(s) && s[i] != quote {
					i++
				}
				attrValue = html.UnescapeString(s[valStart:i])
				if i < len(s) {
					i++
				}
			} else {
				valStart := i
				for i < len(s) && !isHTMLSpace(s[i]) && s[i] != '>' {
					if s[i] == '/' && i+1 < len(s) && s[i+1] == '>' {
						break
					}
					i++
				}
				attrValue = html.UnescapeString(s[valStart:i])
			}
		}
		if _, exists := attrs[attrName]; !exists {
			attrs[attrName] = attrValue
		}
	}
	return name, attrs, selfClose, i
}

func parseHTMLCloseTag(s string, pos int) (name string, next int) {
	i := pos + 2
	for i < len(s) && isHTMLSpace(s[i]) {
		i++
	}
	start := i
	for i < len(s) && isHTMLTagNameChar(s[i]) {
		i++
	}
	name = strings.ToLower(s[start:i])
	end := strings.IndexByte(s[i:], '>')
	if end < 0 {
		return name, len(s)
	}
	return name, i + end + 1
}

func skipRawHTMLContent(s string, pos int, tag string) int {
	lower := strings.ToLower(s)
	needle := "</" + tag
	search := pos
	for search < len(lower) {
		idx := strings.Index(lower[search:], needle)
		if idx < 0 {
			return len(s)
		}
		start := search + idx
		after := start + len(needle)
		if after >= len(s) || isHTMLSpace(s[after]) || s[after] == '>' || s[after] == '/' {
			end := strings.IndexByte(s[after:], '>')
			if end < 0 {
				return len(s)
			}
			return after + end + 1
		}
		search = after
	}
	return len(s)
}

func isASCIILetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isHTMLTagNameChar(c byte) bool {
	return isASCIILetter(c) || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == ':' || c == '.'
}

func isHTMLSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}

func isHTMLBlockTag(tag string) bool {
	return htmlBlockTags[tag]
}

type htmlRenderer struct{}

func (r *htmlRenderer) renderBlocks(nodes []*htmlNode) string {
	var blocks []string
	var inlineBuf strings.Builder

	flush := func() {
		if inlineBuf.Len() == 0 {
			return
		}
		text := cleanInlineBlock(inlineBuf.String())
		inlineBuf.Reset()
		if text != "" {
			blocks = append(blocks, text)
		}
	}

	for _, n := range nodes {
		if n.tag == "" {
			inlineBuf.WriteString(collapseHTMLWhitespace(n.text))
			continue
		}
		if isHTMLBlockTag(n.tag) {
			flush()
			if block := r.renderBlock(n); block != "" {
				blocks = append(blocks, block)
			}
			continue
		}
		inlineBuf.WriteString(r.renderInline(n))
	}
	flush()
	return strings.Join(blocks, "\n\n")
}

func (r *htmlRenderer) renderBlock(n *htmlNode) string {
	switch n.tag {
	case "p":
		if hasHTMLBlockChild(n) {
			return r.renderBlocks(n.children)
		}
		return cleanInlineBlock(r.renderInlineChildren(n.children))
	case "h1", "h2", "h3", "h4", "h5", "h6":
		level := int(n.tag[1] - '0')
		text := cleanInlineBlock(r.renderInlineChildren(n.children))
		text = strings.ReplaceAll(text, "\n", " ")
		if text == "" {
			return ""
		}
		return strings.Repeat("#", level) + " " + text
	case "hr":
		return "---"
	case "blockquote":
		inner := r.renderBlocks(n.children)
		if strings.TrimSpace(inner) == "" {
			return ""
		}
		lines := strings.Split(inner, "\n")
		for i, line := range lines {
			if line == "" {
				lines[i] = ">"
			} else {
				lines[i] = "> " + line
			}
		}
		return strings.Join(lines, "\n")
	case "pre":
		return r.renderPre(n)
	case "ul", "ol":
		return r.renderList(n)
	case "li":
		return cleanInlineBlock(r.renderBlocks(n.children))
	case "dt", "dd":
		return cleanInlineBlock(r.renderBlocks(n.children))
	default:
		if isHTMLBlockTag(n.tag) {
			return r.renderBlocks(n.children)
		}
		return cleanInlineBlock(r.renderInline(n))
	}
}

func hasHTMLBlockChild(n *htmlNode) bool {
	for _, c := range n.children {
		if c.tag != "" && isHTMLBlockTag(c.tag) && c.tag != "li" {
			return true
		}
	}
	return false
}

func (r *htmlRenderer) renderInlineChildren(nodes []*htmlNode) string {
	var b strings.Builder
	for _, c := range nodes {
		if c.tag == "" {
			b.WriteString(collapseHTMLWhitespace(c.text))
		} else {
			b.WriteString(r.renderInline(c))
		}
	}
	return b.String()
}

func (r *htmlRenderer) renderInline(n *htmlNode) string {
	if n.tag == "" {
		return collapseHTMLWhitespace(n.text)
	}
	switch n.tag {
	case "br":
		return "\n"
	case "strong", "b":
		return wrapInline("**", r.renderInlineChildren(n.children))
	case "em", "i":
		return wrapInline("*", r.renderInlineChildren(n.children))
	case "del", "s", "strike":
		return wrapInline("~~", r.renderInlineChildren(n.children))
	case "code":
		return renderInlineCode(rawTextOf(n))
	case "a":
		href := strings.TrimSpace(n.attrs["href"])
		inner := r.renderInlineChildren(n.children)
		if href == "" {
			return inner
		}
		label := strings.TrimSpace(inner)
		if label == "" {
			label = href
		}
		return "[" + label + "](" + formatLinkDestination(href) + ")"
	case "img":
		src := strings.TrimSpace(n.attrs["src"])
		if src == "" {
			return ""
		}
		alt := collapseHTMLWhitespace(n.attrs["alt"])
		alt = strings.ReplaceAll(alt, "\\", "\\\\")
		alt = strings.ReplaceAll(alt, "[", "\\[")
		alt = strings.ReplaceAll(alt, "]", "\\]")
		return "![" + strings.TrimSpace(alt) + "](" + formatLinkDestination(src) + ")"
	case "script", "style", "noscript":
		return ""
	default:
		if isHTMLBlockTag(n.tag) {
			return strings.ReplaceAll(r.renderBlock(n), "\n\n", " ")
		}
		return r.renderInlineChildren(n.children)
	}
}

func wrapInline(marker, inner string) string {
	if inner == "" {
		return ""
	}
	start := 0
	for start < len(inner) && isHTMLSpace(inner[start]) {
		start++
	}
	end := len(inner)
	for end > start && isHTMLSpace(inner[end-1]) {
		end--
	}
	if start == end {
		return inner
	}
	return inner[:start] + marker + inner[start:end] + marker + inner[end:]
}

func renderInlineCode(content string) string {
	if content == "" {
		return ""
	}
	content = strings.ReplaceAll(content, "\r\n", "\n")
	content = strings.ReplaceAll(content, "\n", " ")
	run := longestBacktickRun(content)
	fence := strings.Repeat("`", maxInt(1, run+1))
	pad := ""
	if strings.HasPrefix(content, "`") || strings.HasSuffix(content, "`") ||
		(strings.HasPrefix(content, " ") && strings.HasSuffix(content, " ") && strings.TrimSpace(content) != "") {
		pad = " "
	}
	return fence + pad + content + pad + fence
}

func (r *htmlRenderer) renderPre(n *htmlNode) string {
	content := rawTextOf(n)
	lang := codeLanguageFromAttrs(n.attrs)
	if lang == "" {
		for _, c := range n.children {
			if c.tag == "code" {
				lang = codeLanguageFromAttrs(c.attrs)
				if lang != "" {
					break
				}
			}
		}
	}
	fence := strings.Repeat("`", maxInt(3, longestBacktickRun(content)+1))
	var b strings.Builder
	b.WriteString(fence)
	b.WriteString(lang)
	b.WriteByte('\n')
	b.WriteString(content)
	if content != "" && !strings.HasSuffix(content, "\n") {
		b.WriteByte('\n')
	}
	b.WriteString(fence)
	return b.String()
}

func codeLanguageFromAttrs(attrs map[string]string) string {
	if lang := sanitizeCodeLanguage(attrs["lang"]); lang != "" {
		return lang
	}
	for _, field := range strings.Fields(attrs["class"]) {
		if strings.HasPrefix(field, "language-") {
			if lang := sanitizeCodeLanguage(strings.TrimPrefix(field, "language-")); lang != "" {
				return lang
			}
		}
		if strings.HasPrefix(field, "lang-") {
			if lang := sanitizeCodeLanguage(strings.TrimPrefix(field, "lang-")); lang != "" {
				return lang
			}
		}
	}
	return ""
}

func sanitizeCodeLanguage(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '+' || r == '-' || r == '#' || r == '.') {
			return ""
		}
	}
	return s
}

func rawTextOf(n *htmlNode) string {
	var b strings.Builder
	var walk func(*htmlNode)
	walk = func(cur *htmlNode) {
		if cur.tag == "" {
			b.WriteString(cur.text)
			return
		}
		if cur.tag == "br" {
			b.WriteByte('\n')
			return
		}
		if htmlSkipContentTags[cur.tag] {
			return
		}
		for _, c := range cur.children {
			walk(c)
		}
	}
	for _, c := range n.children {
		walk(c)
	}
	return b.String()
}

func longestBacktickRun(s string) int {
	best, cur := 0, 0
	for i := 0; i < len(s); i++ {
		if s[i] == '`' {
			cur++
			if cur > best {
				best = cur
			}
		} else {
			cur = 0
		}
	}
	return best
}

func (r *htmlRenderer) renderList(n *htmlNode) string {
	ordered := n.tag == "ol"
	start := 1
	if ordered {
		if raw, ok := n.attrs["start"]; ok {
			if v, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil {
				start = v
			}
		}
	}
	num := start
	var out []string
	for _, c := range n.children {
		if c.tag == "li" {
			marker := "- "
			if ordered {
				marker = strconv.Itoa(num) + ". "
				num++
			}
			out = append(out, r.renderListItem(c, marker))
			continue
		}
		if c.tag == "" && strings.TrimSpace(c.text) == "" {
			continue
		}
		if c.tag == "ul" || c.tag == "ol" {
			out = append(out, r.renderList(c))
			continue
		}
		content := cleanInlineBlock(r.renderInline(c))
		if content == "" {
			continue
		}
		marker := "- "
		if ordered {
			marker = strconv.Itoa(num) + ". "
			num++
		}
		out = append(out, marker+content)
	}
	return strings.Join(out, "\n")
}

func (r *htmlRenderer) renderListItem(li *htmlNode, marker string) string {
	indent := strings.Repeat(" ", len(marker))
	var mainNodes []*htmlNode
	var nestedLists []*htmlNode
	for _, c := range li.children {
		if c.tag == "ul" || c.tag == "ol" {
			nestedLists = append(nestedLists, c)
			continue
		}
		mainNodes = append(mainNodes, c)
	}

	main := strings.TrimSpace(r.renderBlocks(mainNodes))
	var lines []string
	if main == "" {
		lines = append(lines, strings.TrimRight(marker, " "))
	} else {
		for i, line := range strings.Split(main, "\n") {
			if i == 0 {
				lines = append(lines, marker+line)
			} else if line == "" {
				lines = append(lines, "")
			} else {
				lines = append(lines, indent+line)
			}
		}
	}
	for _, nl := range nestedLists {
		nested := r.renderList(nl)
		if nested == "" {
			continue
		}
		for _, line := range strings.Split(nested, "\n") {
			if line == "" {
				lines = append(lines, "")
			} else {
				lines = append(lines, indent+line)
			}
		}
	}
	return strings.Join(lines, "\n")
}

func collapseHTMLWhitespace(s string) string {
	var b strings.Builder
	inSpace := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if isHTMLSpace(c) {
			if !inSpace {
				b.WriteByte(' ')
				inSpace = true
			}
			continue
		}
		inSpace = false
		b.WriteByte(c)
	}
	return b.String()
}

func collapseHorizontalSpaces(s string) string {
	var b strings.Builder
	inSpace := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\f' || c == '\v' {
			if !inSpace {
				b.WriteByte(' ')
				inSpace = true
			}
			continue
		}
		inSpace = false
		b.WriteByte(c)
	}
	return b.String()
}

func cleanInlineBlock(s string) string {
	s = collapseHorizontalSpaces(s)
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	for len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

func formatLinkDestination(dest string) string {
	if dest == "" {
		return ""
	}
	if strings.ContainsAny(dest, " \t\n\r") && !strings.ContainsAny(dest, "<>") {
		return "<" + dest + ">"
	}
	return dest
}

func normalizeMarkdown(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")

	var out []string
	inFence := false
	var fenceChar byte
	fenceLen := 0
	lastBlank := false

	for _, line := range lines {
		if inFence {
			out = append(out, line)
			if ch, n, rest := htmlMarkdownFenceInfo(line); ch == fenceChar && n >= fenceLen && strings.TrimSpace(rest) == "" {
				inFence = false
			}
			continue
		}
		if ch, n, _ := htmlMarkdownFenceInfo(line); n >= 3 {
			inFence = true
			fenceChar = ch
			fenceLen = n
			out = append(out, strings.TrimRight(line, " \t"))
			lastBlank = false
			continue
		}
		line = strings.TrimRight(line, " \t")
		if strings.TrimSpace(line) == "" {
			if len(out) == 0 || lastBlank {
				continue
			}
			lastBlank = true
			out = append(out, "")
			continue
		}
		lastBlank = false
		out = append(out, line)
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return strings.Join(out, "\n")
}

func htmlMarkdownFenceInfo(line string) (ch byte, n int, rest string) {
	i := 0
	for i < len(line) {
		c := line[i]
		if c == ' ' || c == '\t' || c == '>' {
			i++
			continue
		}
		break
	}
	if i >= len(line) || (line[i] != '`' && line[i] != '~') {
		return 0, 0, ""
	}
	ch = line[i]
	j := i
	for j < len(line) && line[j] == ch {
		j++
	}
	n = j - i
	if n < 3 {
		return 0, 0, ""
	}
	return ch, n, line[j:]
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

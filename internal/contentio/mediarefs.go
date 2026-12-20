package contentio

import "strings"

// ExtractMediaRefs returns unique root-relative /media/... paths referenced by
// markdown image/link destinations, reference definitions, and raw
// parenthesized media paths. Order of first appearance is preserved.
func ExtractMediaRefs(markdown string) []string {
	refs := make([]string, 0)
	seen := make(map[string]struct{})
	add := func(raw string) {
		ref := normalizeMediaRef(raw)
		if ref == "" {
			return
		}
		if _, ok := seen[ref]; ok {
			return
		}
		seen[ref] = struct{}{}
		refs = append(refs, ref)
	}

	// Parenthesized destinations cover inline images/links and raw
	// "(/media/...)" mentions, including destinations with balanced parens or
	// an optional markdown title after whitespace.
	for i := 0; i < len(markdown); i++ {
		if markdown[i] != '(' {
			continue
		}
		closeIdx, ok := findMatchingParen(markdown, i)
		if !ok {
			continue
		}
		inside := markdown[i+1 : closeIdx]
		add(markdownDestination(inside))
	}

	// Reference-style link definitions: [id]: /media/file.png
	lines := strings.Split(markdown, "\n")
	for _, line := range lines {
		t := strings.TrimLeft(line, " \t")
		if !strings.HasPrefix(t, "[") {
			continue
		}
		end := strings.Index(t, "]:")
		if end <= 1 {
			continue
		}
		rest := strings.TrimSpace(t[end+2:])
		if rest == "" {
			continue
		}
		if rest[0] == '<' {
			if gt := strings.IndexByte(rest, '>'); gt > 0 {
				add(rest[1:gt])
			}
			continue
		}
		add(firstMarkdownToken(rest))
	}

	return refs
}

func findMatchingParen(s string, open int) (int, bool) {
	depth := 0
	var quote byte
	escaped := false
	for i := open; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			if i > open && isHTMLSpace(s[i-1]) {
				quote = c
			}
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i, true
			}
		}
	}
	return 0, false
}

func markdownDestination(inside string) string {
	s := strings.TrimSpace(inside)
	if s == "" {
		return ""
	}
	if s[0] == '<' {
		if gt := strings.IndexByte(s, '>'); gt > 0 {
			return s[1:gt]
		}
		return ""
	}
	return firstMarkdownToken(s)
}

func firstMarkdownToken(s string) string {
	for i := 0; i < len(s); i++ {
		if isHTMLSpace(s[i]) {
			return s[:i]
		}
	}
	return s
}

func normalizeMediaRef(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if cut := strings.IndexAny(s, "?#"); cut >= 0 {
		s = s[:cut]
	}
	if !strings.HasPrefix(s, "/media/") {
		return ""
	}
	rest := strings.TrimPrefix(s, "/media/")
	if rest == "" || strings.ContainsAny(rest, " \t\r\n") {
		return ""
	}
	return s
}

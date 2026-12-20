// Package contentio provides pure content conversion helpers for Markdown
// export/import, WordPress WXR import, and HTML-to-Markdown conversion.
package contentio

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// ExportMeta is the frontmatter metadata written alongside an exported post.
type ExportMeta struct {
	Title         string
	Slug          string
	Status        string
	Excerpt       string
	Cover         string
	Category      string
	Tags          []string
	PublishedAt   int64
	UpdatedAt     int64
	Pinned        bool
	Hidden        bool
	AllowComments bool
	Encrypted     bool
}

// MarshalExportMarkdown renders meta as YAML-compatible frontmatter followed
// by the markdown body. Values are encoded as JSON literals.
func MarshalExportMarkdown(meta ExportMeta, markdownBody string) []byte {
	var b bytes.Buffer
	b.WriteString("---\n")
	writeFMString(&b, "title", meta.Title)
	writeFMString(&b, "slug", meta.Slug)
	writeFMString(&b, "status", meta.Status)
	writeFMString(&b, "excerpt", meta.Excerpt)
	writeFMString(&b, "cover", meta.Cover)
	writeFMString(&b, "category", meta.Category)
	writeFMJSON(&b, "tags", meta.Tags)
	writeFMInt(&b, "published_at", meta.PublishedAt)
	writeFMInt(&b, "updated_at", meta.UpdatedAt)
	writeFMBool(&b, "pinned", meta.Pinned)
	writeFMBool(&b, "hidden", meta.Hidden)
	writeFMBool(&b, "allow_comments", meta.AllowComments)
	writeFMBool(&b, "encrypted", meta.Encrypted)
	b.WriteString("---\n\n")
	b.WriteString(markdownBody)
	return b.Bytes()
}

func writeFMString(b *bytes.Buffer, key, value string) {
	b.WriteString(key)
	b.WriteString(": ")
	b.WriteString(marshalJSONValue(value))
	b.WriteByte('\n')
}

func writeFMJSON(b *bytes.Buffer, key string, value any) {
	b.WriteString(key)
	b.WriteString(": ")
	b.WriteString(marshalJSONValue(value))
	b.WriteByte('\n')
}

func writeFMInt(b *bytes.Buffer, key string, value int64) {
	b.WriteString(key)
	b.WriteString(": ")
	b.WriteString(strconv.FormatInt(value, 10))
	b.WriteByte('\n')
}

func writeFMBool(b *bytes.Buffer, key string, value bool) {
	b.WriteString(key)
	b.WriteString(": ")
	b.WriteString(strconv.FormatBool(value))
	b.WriteByte('\n')
}

func marshalJSONValue(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		// All supported value types are JSON encodable; this is unreachable.
		return "null"
	}
	return strings.TrimSuffix(buf.String(), "\n")
}

// ParseExportMarkdown reads frontmatter metadata and returns the untouched
// markdown body. Unknown frontmatter keys are ignored.
func ParseExportMarkdown(data []byte) (ExportMeta, string, error) {
	var meta ExportMeta
	s := string(data)
	s = strings.TrimPrefix(s, "\xef\xbb\xbf")

	line, pos, ok := nextFMReadLine(s, 0)
	if !ok || strings.TrimSpace(line) != "---" {
		return meta, "", fmt.Errorf("contentio: missing frontmatter")
	}

	type fmLine struct {
		num  int
		text string
	}
	var lines []fmLine
	lineNum := 1
	closed := false
	for {
		lineNum++
		line, next, ok := nextFMReadLine(s, pos)
		if !ok {
			break
		}
		pos = next
		if trimmed := strings.TrimSpace(line); trimmed == "---" || trimmed == "..." {
			closed = true
			break
		}
		lines = append(lines, fmLine{num: lineNum, text: line})
	}
	if !closed {
		return meta, "", fmt.Errorf("contentio: frontmatter closing delimiter not found")
	}

	// The serializer places one blank line between the closing delimiter and
	// the body; consume that single optional separator line without touching
	// any other body bytes.
	if strings.HasPrefix(s[pos:], "\r\n") {
		pos += 2
	} else if strings.HasPrefix(s[pos:], "\n") {
		pos++
	}
	body := s[pos:]

	for _, fl := range lines {
		line := strings.TrimSpace(fl.text)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		colon := strings.IndexByte(line, ':')
		if colon <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:colon]))
		rawVal := strings.TrimSpace(line[colon+1:])

		var err error
		switch key {
		case "title":
			meta.Title, err = parseFMString(rawVal)
		case "slug":
			meta.Slug, err = parseFMString(rawVal)
		case "status":
			meta.Status, err = parseFMString(rawVal)
		case "excerpt":
			meta.Excerpt, err = parseFMString(rawVal)
		case "cover":
			meta.Cover, err = parseFMString(rawVal)
		case "category":
			meta.Category, err = parseFMString(rawVal)
		case "tags":
			meta.Tags, err = parseFMStringList(rawVal)
		case "published_at":
			meta.PublishedAt, err = parseFMInt64(rawVal)
		case "updated_at":
			meta.UpdatedAt, err = parseFMInt64(rawVal)
		case "pinned":
			meta.Pinned, err = parseFMBool(rawVal)
		case "hidden":
			meta.Hidden, err = parseFMBool(rawVal)
		case "allow_comments":
			meta.AllowComments, err = parseFMBool(rawVal)
		case "encrypted":
			meta.Encrypted, err = parseFMBool(rawVal)
		default:
			continue
		}
		if err != nil {
			return meta, "", fmt.Errorf("contentio: frontmatter line %d key %s: %w", fl.num, key, err)
		}
	}

	return meta, body, nil
}

func nextFMReadLine(s string, pos int) (string, int, bool) {
	if pos >= len(s) {
		return "", pos, false
	}
	idx := strings.IndexByte(s[pos:], '\n')
	if idx < 0 {
		line := strings.TrimSuffix(s[pos:], "\r")
		return line, len(s), true
	}
	line := s[pos : pos+idx]
	line = strings.TrimSuffix(line, "\r")
	return line, pos + idx + 1, true
}

func parseFMString(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	switch raw[0] {
	case '"':
		var out string
		if err := json.Unmarshal([]byte(raw), &out); err == nil {
			return out, nil
		}
		if out, err := strconv.Unquote(raw); err == nil {
			return out, nil
		}
		return "", fmt.Errorf("invalid quoted string %q", raw)
	case '\'':
		if len(raw) < 2 || raw[len(raw)-1] != '\'' {
			return "", fmt.Errorf("unterminated single-quoted string %q", raw)
		}
		return strings.ReplaceAll(raw[1:len(raw)-1], "''", "'"), nil
	default:
		return raw, nil
	}
}

func parseFMStringList(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" || raw == "~" {
		return nil, nil
	}
	if strings.HasPrefix(raw, "[") {
		var list []string
		if err := json.Unmarshal([]byte(raw), &list); err == nil {
			return list, nil
		}
		inner := strings.TrimSpace(raw)
		inner = strings.TrimPrefix(inner, "[")
		inner = strings.TrimSuffix(inner, "]")
		parts, err := splitFMList(inner)
		if err != nil {
			return nil, err
		}
		list = make([]string, 0, len(parts))
		for _, part := range parts {
			item, err := parseFMString(part)
			if err != nil {
				return nil, err
			}
			if item != "" {
				list = append(list, item)
			}
		}
		return list, nil
	}
	parts, err := splitFMList(raw)
	if err != nil {
		return nil, err
	}
	list := make([]string, 0, len(parts))
	for _, part := range parts {
		item, err := parseFMString(part)
		if err != nil {
			return nil, err
		}
		if item != "" {
			list = append(list, item)
		}
	}
	return list, nil
}

func splitFMList(s string) ([]string, error) {
	var parts []string
	var cur strings.Builder
	var quote byte
	escaped := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			cur.WriteByte(c)
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' && quote == '"' {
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
			quote = c
			cur.WriteByte(c)
		case ',':
			parts = append(parts, strings.TrimSpace(cur.String()))
			cur.Reset()
		default:
			cur.WriteByte(c)
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("unterminated quoted list value")
	}
	if last := strings.TrimSpace(cur.String()); last != "" {
		parts = append(parts, last)
	}
	return parts, nil
}

func parseFMInt64(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, nil
	}
	if s[0] == '"' || s[0] == '\'' {
		unquoted, err := parseFMString(s)
		if err != nil {
			return 0, err
		}
		s = strings.TrimSpace(unquoted)
	}
	if s == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid integer %q", raw)
	}
	return n, nil
}

func parseFMBool(raw string) (bool, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') {
		unquoted, err := parseFMString(s)
		if err != nil {
			return false, err
		}
		s = strings.ToLower(strings.TrimSpace(unquoted))
	}
	switch s {
	case "", "false", "no", "off", "0":
		return false, nil
	case "true", "yes", "on", "1":
		return true, nil
	default:
		return false, fmt.Errorf("invalid boolean %q", raw)
	}
}

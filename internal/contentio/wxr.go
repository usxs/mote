package contentio

import (
	"bufio"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode/utf16"
)

var wxrUTF16Decl = regexp.MustCompile(`(?i)encoding\s*=\s*["']utf-16(?:le|be)?["']`)

// WXRPost is a post or page extracted from a WordPress WXR export.
type WXRPost struct {
	Type        string
	Status      string
	Title       string
	Slug        string
	ContentHTML string
	ExcerptHTML string
	CreatedAt   int64
	UpdatedAt   int64
	PublishedAt int64
	Categories  []string
	Tags        []string
	FeaturedURL string
	ID          string
}

type wxrFrame struct {
	name  string
	space string
	attrs []xml.Attr
	buf   []byte
}

type wxrRawItem struct {
	postType       string
	status         string
	title          string
	link           string
	slug           string
	contentHTML    string
	excerptHTML    string
	postDateGMT    string
	postDate       string
	modifiedGMT    string
	modified       string
	pubDate        string
	postID         string
	attachmentURL  string
	categories     []string
	tags           []string
	thumbID        string
	pendingMetaKey string
}

// ParseWXR parses a WordPress WXR (RSS) export and returns posts and pages.
// Attachment items are used to resolve featured image URLs referenced by
// wp:postmeta _thumbnail_id values.
func ParseWXR(r io.Reader) ([]WXRPost, error) {
	br := bufio.NewReader(r)
	if head, _ := br.Peek(3); len(head) >= 3 && head[0] == 0xEF && head[1] == 0xBB && head[2] == 0xBF {
		_, _ = br.Discard(3)
	} else if head, _ := br.Peek(2); len(head) >= 2 &&
		((head[0] == 0xFF && head[1] == 0xFE) || (head[0] == 0xFE && head[1] == 0xFF)) {
		// UTF-16 cannot be sniffed by encoding/xml itself because the XML
		// declaration bytes are not ASCII; transcode the whole document first.
		data, err := io.ReadAll(br)
		if err != nil {
			return nil, err
		}
		bigEndian := head[0] == 0xFE
		decoded := decodeUTF16Bytes(data[2:], bigEndian)
		// Rewrite the XML declaration so the UTF-8 decoder does not try to
		// apply the original UTF-16 declaration a second time.
		decoded = wxrUTF16Decl.ReplaceAllString(decoded, `encoding="utf-8"`)
		br = bufio.NewReader(strings.NewReader(decoded))
	}
	dec := xml.NewDecoder(br)
	dec.CharsetReader = func(charset string, input io.Reader) (io.Reader, error) {
		switch strings.ToLower(strings.TrimSpace(charset)) {
		case "", "utf-8", "utf8", "us-ascii":
			return input, nil
		case "utf-16", "utf-16le", "utf-16be":
			data, err := io.ReadAll(input)
			if err != nil {
				return nil, err
			}
			bigEndian := strings.HasSuffix(strings.ToLower(strings.TrimSpace(charset)), "be")
			return strings.NewReader(decodeUTF16Bytes(data, bigEndian)), nil
		case "windows-1252", "cp1252", "iso-8859-1", "latin1", "latin-1":
			data, err := io.ReadAll(input)
			if err != nil {
				return nil, err
			}
			return strings.NewReader(decodeSingleByte(data, strings.Contains(strings.ToLower(charset), "1252"))), nil
		default:
			return nil, fmt.Errorf("unsupported charset %q", charset)
		}
	}

	posts := make([]WXRPost, 0)
	thumbs := make([]string, 0)
	attachments := make(map[string]string)

	var inItem bool
	var sawElement bool
	var cur wxrRawItem
	var frames []*wxrFrame

	finalize := func() {
		rawType := strings.ToLower(strings.TrimSpace(cur.postType))
		switch rawType {
		case "attachment":
			id := strings.TrimSpace(cur.postID)
			url := strings.TrimSpace(cur.attachmentURL)
			if id != "" && url != "" {
				attachments[id] = url
			}
		case "post", "page":
			status := "draft"
			if strings.EqualFold(strings.TrimSpace(cur.status), "publish") {
				status = "published"
			}
			created := firstWXRTime(cur.postDateGMT, cur.postDate, cur.pubDate)
			updated := firstWXRTime(cur.modifiedGMT, cur.modified)
			if updated == 0 {
				updated = created
			}
			var published int64
			if status == "published" {
				published = created
			}
			slug := strings.TrimSpace(cur.slug)
			if slug == "" {
				slug = slugFromWXRPermalink(cur.link)
			}
			posts = append(posts, WXRPost{
				Type:        rawType,
				Status:      status,
				Title:       strings.TrimSpace(cur.title),
				Slug:        slug,
				ContentHTML: strings.TrimSpace(cur.contentHTML),
				ExcerptHTML: strings.TrimSpace(cur.excerptHTML),
				CreatedAt:   created,
				UpdatedAt:   updated,
				PublishedAt: published,
				Categories:  uniqueWXRNames(cur.categories),
				Tags:        uniqueWXRNames(cur.tags),
				ID:          strings.TrimSpace(cur.postID),
			})
			thumbs = append(thumbs, strings.TrimSpace(cur.thumbID))
		}
	}

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("parse wxr: %w", err)
		}

		switch t := tok.(type) {
		case xml.StartElement:
			sawElement = true
			local := t.Name.Local
			if !inItem {
				if local == "item" {
					inItem = true
					cur = wxrRawItem{}
					frames = []*wxrFrame{{name: "item", space: t.Name.Space}}
				}
				continue
			}
			frames = append(frames, &wxrFrame{name: local, space: t.Name.Space, attrs: t.Attr})

		case xml.CharData:
			if inItem && len(frames) > 0 {
				top := frames[len(frames)-1]
				top.buf = append(top.buf, t...)
			}

		case xml.EndElement:
			if !inItem {
				continue
			}
			if len(frames) <= 1 && t.Name.Local == "item" {
				finalize()
				inItem = false
				frames = nil
				cur = wxrRawItem{}
				continue
			}
			if len(frames) == 0 {
				continue
			}
			f := frames[len(frames)-1]
			frames = frames[:len(frames)-1]
			text := string(f.buf)
			if len(frames) > 0 {
				// Let wrappers collect text of any nested markup as well.
				parent := frames[len(frames)-1]
				parent.buf = append(parent.buf, f.buf...)
			}
			processWXRFrame(&cur, f, text, frames)
		}
	}

	if !sawElement {
		return nil, fmt.Errorf("parse wxr: empty document")
	}

	for i := range posts {
		thumb := thumbs[i]
		if thumb == "" {
			continue
		}
		if url, ok := attachments[thumb]; ok {
			posts[i].FeaturedURL = url
		} else if strings.HasPrefix(thumb, "http://") || strings.HasPrefix(thumb, "https://") {
			posts[i].FeaturedURL = thumb
		}
	}
	return posts, nil
}

func processWXRFrame(item *wxrRawItem, f *wxrFrame, raw string, ancestors []*wxrFrame) {
	text := strings.TrimSpace(raw)
	inPostMeta := false
	for _, a := range ancestors {
		if a.name == "postmeta" {
			inPostMeta = true
			break
		}
	}

	switch f.name {
	case "title":
		if len(ancestors) == 1 && ancestors[0].name == "item" {
			item.title = text
		}
	case "link":
		if len(ancestors) == 1 && ancestors[0].name == "item" && text != "" {
			item.link = text
		}
	case "encoded":
		space := strings.ToLower(f.space)
		if strings.Contains(space, "excerpt") {
			item.excerptHTML = text
		} else {
			item.contentHTML = text
		}
	case "post_type":
		item.postType = text
	case "status":
		item.status = text
	case "post_name":
		item.slug = text
	case "post_date_gmt":
		item.postDateGMT = text
	case "post_date":
		item.postDate = text
	case "post_modified_gmt":
		item.modifiedGMT = text
	case "post_modified":
		item.modified = text
	case "pubDate":
		item.pubDate = text
	case "post_id":
		item.postID = text
	case "attachment_url":
		item.attachmentURL = text
	case "category":
		domain := ""
		for _, attr := range f.attrs {
			if strings.EqualFold(attr.Name.Local, "domain") {
				domain = strings.ToLower(strings.TrimSpace(attr.Value))
				break
			}
		}
		if text != "" {
			switch domain {
			case "category":
				item.categories = append(item.categories, text)
			case "post_tag":
				item.tags = append(item.tags, text)
			}
		}
	case "meta_key":
		if inPostMeta {
			item.pendingMetaKey = text
		}
	case "meta_value":
		if inPostMeta {
			if item.pendingMetaKey == "_thumbnail_id" && item.thumbID == "" {
				item.thumbID = text
			}
			item.pendingMetaKey = ""
		}
	case "postmeta":
		item.pendingMetaKey = ""
	}
}

func slugFromWXRPermalink(link string) string {
	link = strings.TrimSpace(link)
	if link == "" {
		return ""
	}
	if i := strings.IndexAny(link, "?#"); i >= 0 {
		link = link[:i]
	}
	link = strings.TrimRight(link, "/")
	if i := strings.LastIndexByte(link, '/'); i >= 0 && i+1 < len(link) {
		// Skip scheme/host-only URLs.
		rest := link[i+1:]
		if !strings.Contains(link[:i], ":") || strings.Count(link, "/") > 2 {
			return rest
		}
	}
	return ""
}

func uniqueWXRNames(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func firstWXRTime(values ...string) int64 {
	for _, v := range values {
		if ts := parseWXRTime(v); ts != 0 {
			return ts
		}
	}
	return 0
}

func parseWXRTime(raw string) int64 {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0
	}
	if strings.HasPrefix(s, "0000-00-00") {
		return 0
	}
	// WordPress post_date/post_date_gmt are UTC wall-clock timestamps.
	utcLayouts := []string{
		"2006-01-02 15:04:05",
		"2006-01-02 15:04:05 -0700",
		"2006-01-02T15:04:05",
	}
	for _, layout := range utcLayouts {
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return t.Unix()
		}
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, time.RFC1123Z, time.RFC1123} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Unix()
		}
	}
	return 0
}

func decodeUTF16Bytes(data []byte, bigEndian bool) string {
	units := make([]uint16, 0, len(data)/2)
	for i := 0; i+1 < len(data); i += 2 {
		if bigEndian {
			units = append(units, uint16(data[i])<<8|uint16(data[i+1]))
		} else {
			units = append(units, uint16(data[i+1])<<8|uint16(data[i]))
		}
	}
	return string(utf16.Decode(units))
}

var cp1252High = [32]rune{
	0x20AC, 0x0081, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x008D, 0x017D, 0x008F,
	0x0090, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x009D, 0x017E, 0x0178,
}

func decodeSingleByte(data []byte, windows1252 bool) string {
	var b bytes.Buffer
	b.Grow(len(data) * 2)
	for _, c := range data {
		r := rune(c)
		if windows1252 && c >= 0x80 && c <= 0x9F {
			r = cp1252High[c-0x80]
		}
		b.WriteRune(r)
	}
	return b.String()
}

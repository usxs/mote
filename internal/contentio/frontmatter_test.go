package contentio

import (
	"reflect"
	"strings"
	"testing"
)

func TestFrontmatterRoundTrip(t *testing.T) {
	meta := ExportMeta{
		Title:         "Hello \"World\"\nLine 2: # not a comment \\ slash\tTab",
		Slug:          "hello-world-2",
		Status:        "published",
		Excerpt:       `An <b>excerpt</b> & "quotes" — 中文`,
		Cover:         "/media/cover.png",
		Category:      "技术 & 生活",
		Tags:          []string{"go", `c++ "lang"`, "line\nbreak", "emoji 🚀", `back\slash`},
		PublishedAt:   1700000000,
		UpdatedAt:     1700003600,
		Pinned:        true,
		Hidden:        true,
		AllowComments: false,
		Encrypted:     true,
	}
	body := "# Heading\n\nBody with ---\nand \"quotes\" & unicode 世界\n"

	data := MarshalExportMarkdown(meta, body)
	if !strings.HasPrefix(string(data), "---\ntitle: ") {
		t.Fatalf("unexpected prefix: %q", string(data))
	}
	if !strings.Contains(string(data), "\n---\n\n# Heading") {
		t.Fatalf("missing closing delimiter separator: %q", string(data))
	}
	// Every frontmatter line stays a single line because strings are JSON encoded.
	headerEnd := strings.Index(string(data), "\n---\n\n")
	if headerEnd < 0 {
		t.Fatalf("no header end: %q", string(data))
	}
	if got := strings.Count(string(data)[:headerEnd], "\n"); got != 13 {
		t.Fatalf("header line count = %d, want 13\n%s", got, string(data)[:headerEnd])
	}

	gotMeta, gotBody, err := ParseExportMarkdown(data)
	if err != nil {
		t.Fatalf("ParseExportMarkdown error: %v", err)
	}
	if !reflect.DeepEqual(gotMeta, meta) {
		t.Fatalf("meta mismatch:\n got %#v\nwant %#v", gotMeta, meta)
	}
	if gotBody != body {
		t.Fatalf("body mismatch: got %q want %q", gotBody, body)
	}
}

func TestFrontmatterRoundTripEmptyAndNil(t *testing.T) {
	meta := ExportMeta{}
	data := MarshalExportMarkdown(meta, "")
	gotMeta, body, err := ParseExportMarkdown(data)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if body != "" {
		t.Fatalf("body = %q, want empty", body)
	}
	if gotMeta.Tags != nil {
		t.Fatalf("Tags = %#v, want nil", gotMeta.Tags)
	}
	if !reflect.DeepEqual(gotMeta, meta) {
		t.Fatalf("meta mismatch: %#v vs %#v", gotMeta, meta)
	}

	meta.Tags = []string{}
	data = MarshalExportMarkdown(meta, "\nleading newline\n")
	gotMeta, body, err = ParseExportMarkdown(data)
	if err != nil {
		t.Fatalf("parse empty tags: %v", err)
	}
	if gotMeta.Tags == nil || len(gotMeta.Tags) != 0 {
		t.Fatalf("Tags = %#v, want empty non-nil", gotMeta.Tags)
	}
	if body != "\nleading newline\n" {
		t.Fatalf("body = %q", body)
	}
}

func TestParseExportMarkdownHandWrittenFrontmatter(t *testing.T) {
	input := "\xef\xbb\xbf---\n" +
		"title: Plain title\n" +
		"slug: 'single ''quoted'' slug'\n" +
		"status: \"draft\"\n" +
		"excerpt: \"line\\nbreak \\u4e16\\u754c \\x21\"\n" +
		"cover: /cover.jpg\n" +
		"category: News\n" +
		"tags: [\"go\", \"web\", \"has \\\"quote\\\"\"]\n" +
		"published_at: 1700000000\n" +
		"updated_at: \"1700000001\"\n" +
		"pinned: true\n" +
		"hidden: yes\n" +
		"allow_comments: \"false\"\n" +
		"encrypted: 1\n" +
		"unknown_key: whatever\n" +
		"malformed line without colon\n" +
		"# comment\n" +
		"---\n" +
		"Body line\n"
	meta, body, err := ParseExportMarkdown([]byte(input))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if meta.Title != "Plain title" {
		t.Errorf("Title = %q", meta.Title)
	}
	if meta.Slug != "single 'quoted' slug" {
		t.Errorf("Slug = %q", meta.Slug)
	}
	if meta.Status != "draft" {
		t.Errorf("Status = %q", meta.Status)
	}
	if meta.Excerpt != "line\nbreak 世界 !" {
		t.Errorf("Excerpt = %q", meta.Excerpt)
	}
	if meta.Cover != "/cover.jpg" || meta.Category != "News" {
		t.Errorf("Cover/Category = %q/%q", meta.Cover, meta.Category)
	}
	wantTags := []string{"go", "web", `has "quote"`}
	if !reflect.DeepEqual(meta.Tags, wantTags) {
		t.Errorf("Tags = %#v, want %#v", meta.Tags, wantTags)
	}
	if meta.PublishedAt != 1700000000 || meta.UpdatedAt != 1700000001 {
		t.Errorf("times = %d/%d", meta.PublishedAt, meta.UpdatedAt)
	}
	if !meta.Pinned || !meta.Hidden || meta.AllowComments || !meta.Encrypted {
		t.Errorf("bools = pinned:%v hidden:%v comments:%v encrypted:%v", meta.Pinned, meta.Hidden, meta.AllowComments, meta.Encrypted)
	}
	if body != "Body line\n" {
		t.Errorf("body = %q", body)
	}
}

func TestParseExportMarkdownFallbackListAndString(t *testing.T) {
	input := "---\n" +
		"title: \"tab\\tvalue\"\n" +
		"tags: [go, 'web dev', \"quoted, item\"]\n" +
		"hidden: on\n" +
		"pinned: off\n" +
		"---\nbody"
	meta, body, err := ParseExportMarkdown([]byte(input))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if meta.Title != "tab\tvalue" {
		t.Errorf("Title = %q", meta.Title)
	}
	want := []string{"go", "web dev", "quoted, item"}
	if !reflect.DeepEqual(meta.Tags, want) {
		t.Errorf("Tags = %#v, want %#v", meta.Tags, want)
	}
	if !meta.Hidden {
		t.Errorf("Hidden should be true from on")
	}
	if meta.Pinned {
		t.Errorf("Pinned should be false from off")
	}
	if body != "body" {
		t.Errorf("body = %q", body)
	}
}

func TestParseExportMarkdownCRLFAndDotsDelimiter(t *testing.T) {
	input := "---\r\ntitle: \"Hi\"\r\npublished_at: 42\r\n...\r\n\r\nBody\r\nLine\r\n"
	meta, body, err := ParseExportMarkdown([]byte(input))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if meta.Title != "Hi" || meta.PublishedAt != 42 {
		t.Errorf("meta = %#v", meta)
	}
	if body != "Body\r\nLine\r\n" {
		t.Errorf("body = %q, want CRLF preserved", body)
	}
}

func TestParseExportMarkdownErrors(t *testing.T) {
	cases := []string{
		"",
		"plain markdown only\n",
		"---\ntitle: no closing delimiter\n",
		"---\npinned: maybe\n---\nbody",
		"---\npublished_at: nope\n---\nbody",
		"---\ntitle: \"unterminated\n---\nbody",
	}
	for _, input := range cases {
		if _, _, err := ParseExportMarkdown([]byte(input)); err == nil {
			t.Errorf("ParseExportMarkdown(%q) unexpectedly succeeded", input)
		}
	}
}

package contentio

import (
	"reflect"
	"testing"
)

func TestExtractMediaRefs(t *testing.T) {
	md := `# Gallery

![cover](/media/cover.png "Cover")
[pdf](/media/docs/file.pdf)
[duplicate](/media/cover.png)
Raw mention (/media/raw.gif) and nested (see (/media/nested.webp)).
Paren filename [x](/media/a(1).png)
Single quoted title [t](/media/t.png 'T')
Angle dest [angle](</media/angle.png>)
Query [q](/media/q.png?v=1#frag)
Reference usage [ref][id]

[id]: /media/ref.jpg "Title"
![external](https://cdn.example.com/media/no.png)
![absolute](/mediax/no.png)
![other](/other/no.png)
`
	want := []string{
		"/media/cover.png",
		"/media/docs/file.pdf",
		"/media/raw.gif",
		"/media/nested.webp",
		"/media/a(1).png",
		"/media/t.png",
		"/media/angle.png",
		"/media/q.png",
		"/media/ref.jpg",
	}
	got := ExtractMediaRefs(md)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ExtractMediaRefs:\n got %#v\nwant %#v", got, want)
	}
}

func TestExtractMediaRefsEmpty(t *testing.T) {
	for _, md := range []string{"", "plain text", "![x](https://example.com/a.png)", "(/other/a.png)"} {
		if got := ExtractMediaRefs(md); len(got) != 0 {
			t.Errorf("ExtractMediaRefs(%q) = %#v, want empty", md, got)
		}
	}
}

func TestHTMLToMarkdownThenMediaRefs(t *testing.T) {
	html := `<p><img src="/media/one.png" alt="One"></p><p><a href="/media/two.pdf">Two</a></p><script>var x = "/media/ignored.png";</script>`
	md := HTMLToMarkdown(html)
	wantMD := "![One](/media/one.png)\n\n[Two](/media/two.pdf)"
	if md != wantMD {
		t.Fatalf("markdown = %q, want %q", md, wantMD)
	}
	wantRefs := []string{"/media/one.png", "/media/two.pdf"}
	if got := ExtractMediaRefs(md); !reflect.DeepEqual(got, wantRefs) {
		t.Fatalf("refs = %#v, want %#v", got, wantRefs)
	}
}

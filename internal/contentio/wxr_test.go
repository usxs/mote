package contentio

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParseWXRPostsPagesAndFeaturedImage(t *testing.T) {
	sample := `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"
	xmlns:excerpt="http://wordpress.org/export/1.2/excerpt/"
	xmlns:content="http://purl.org/rss/1.0/modules/content/"
	xmlns:dc="http://purl.org/dc/elements/1.1/"
	xmlns:wp="http://wordpress.org/export/1.2/">
<channel>
	<title>Demo Site</title>
	<link>https://example.com</link>
	<item>
		<title><![CDATA[Hello & Welcome]]></title>
		<link>https://example.com/2024/01/hello-world/</link>
		<dc:creator><![CDATA[admin]]></dc:creator>
		<content:encoded><![CDATA[<p>Hello &amp; world</p>]]></content:encoded>
		<excerpt:encoded><![CDATA[Short <em>summary</em>]]></excerpt:encoded>
		<wp:post_id>101</wp:post_id>
		<wp:post_date><![CDATA[2024-01-02 03:04:05]]></wp:post_date>
		<wp:post_date_gmt><![CDATA[2024-01-02 03:04:05]]></wp:post_date_gmt>
		<wp:post_modified><![CDATA[2024-01-03 04:05:06]]></wp:post_modified>
		<wp:post_modified_gmt><![CDATA[2024-01-03 04:05:06]]></wp:post_modified_gmt>
		<wp:post_name><![CDATA[hello-world]]></wp:post_name>
		<wp:status><![CDATA[publish]]></wp:status>
		<wp:post_type><![CDATA[post]]></wp:post_type>
		<wp:postmeta>
			<wp:meta_key><![CDATA[_edit_last]]></wp:meta_key>
			<wp:meta_value><![CDATA[1]]></wp:meta_value>
		</wp:postmeta>
		<wp:postmeta>
			<wp:meta_key><![CDATA[_thumbnail_id]]></wp:meta_key>
			<wp:meta_value><![CDATA[900]]></wp:meta_value>
		</wp:postmeta>
		<category domain="category" nicename="news"><![CDATA[News]]></category>
		<category domain="category" nicename="news-dup"><![CDATA[News]]></category>
		<category domain="post_tag" nicename="go"><![CDATA[Go]]></category>
		<category domain="post_tag" nicename="web"><![CDATA[Web]]></category>
	</item>
	<item>
		<title><![CDATA[About]]></title>
		<link>https://example.com/about/</link>
		<content:encoded><![CDATA[<h2>About us</h2>]]></content:encoded>
		<wp:post_id>102</wp:post_id>
		<wp:post_date><![CDATA[2024-02-03T04:05:06Z]]></wp:post_date>
		<wp:post_date_gmt><![CDATA[0000-00-00 00:00:00]]></wp:post_date_gmt>
		<wp:post_name></wp:post_name>
		<wp:status><![CDATA[draft]]></wp:status>
		<wp:post_type><![CDATA[page]]></wp:post_type>
		<category domain="category" nicename="pages"><![CDATA[Pages]]></category>
		<wp:postmeta>
			<wp:meta_key>_thumbnail_id</wp:meta_key>
			<wp:meta_value>901</wp:meta_value>
		</wp:postmeta>
	</item>
	<item>
		<title>Private Post</title>
		<content:encoded><![CDATA[<p>Secret</p>]]></content:encoded>
		<wp:post_id>103</wp:post_id>
		<wp:post_date>2024-03-01 00:00:00</wp:post_date>
		<wp:post_date_gmt>2024-03-01 00:00:00</wp:post_date_gmt>
		<wp:post_name>private-post</wp:post_name>
		<wp:status>private</wp:status>
		<wp:post_type>post</wp:post_type>
		<wp:postmeta>
			<wp:meta_key>_thumbnail_id</wp:meta_key>
			<wp:meta_value>999</wp:meta_value>
		</wp:postmeta>
	</item>
	<item>
		<title>Featured Image</title>
		<wp:post_id>900</wp:post_id>
		<wp:post_type>attachment</wp:post_type>
		<wp:status>inherit</wp:status>
		<wp:attachment_url><![CDATA[https://example.com/wp-content/uploads/2024/01/featured.jpg]]></wp:attachment_url>
	</item>
	<item>
		<title>Page Image</title>
		<wp:post_id>901</wp:post_id>
		<wp:post_type>attachment</wp:post_type>
		<wp:attachment_url><![CDATA[https://example.com/wp-content/uploads/2024/02/page.png]]></wp:attachment_url>
	</item>
	<item>
		<title>Menu Item</title>
		<wp:post_id>104</wp:post_id>
		<wp:post_type>nav_menu_item</wp:post_type>
		<wp:status>publish</wp:status>
	</item>
</channel>
</rss>`

	posts, err := ParseWXR(strings.NewReader(sample))
	if err != nil {
		t.Fatalf("ParseWXR: %v", err)
	}
	if len(posts) != 3 {
		t.Fatalf("got %d posts, want 3: %#v", len(posts), posts)
	}

	created := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC).Unix()
	updated := time.Date(2024, 1, 3, 4, 5, 6, 0, time.UTC).Unix()
	p := posts[0]
	if p.Type != "post" || p.Status != "published" {
		t.Errorf("post type/status = %q/%q", p.Type, p.Status)
	}
	if p.Title != "Hello & Welcome" {
		t.Errorf("Title = %q", p.Title)
	}
	if p.Slug != "hello-world" || p.ID != "101" {
		t.Errorf("Slug/ID = %q/%q", p.Slug, p.ID)
	}
	if p.ContentHTML != "<p>Hello &amp; world</p>" {
		t.Errorf("ContentHTML = %q", p.ContentHTML)
	}
	if p.ExcerptHTML != "Short <em>summary</em>" {
		t.Errorf("ExcerptHTML = %q", p.ExcerptHTML)
	}
	if p.CreatedAt != created || p.UpdatedAt != updated || p.PublishedAt != created {
		t.Errorf("times = %d/%d/%d, want %d/%d/%d", p.CreatedAt, p.UpdatedAt, p.PublishedAt, created, updated, created)
	}
	if !reflect.DeepEqual(p.Categories, []string{"News"}) {
		t.Errorf("Categories = %#v", p.Categories)
	}
	if !reflect.DeepEqual(p.Tags, []string{"Go", "Web"}) {
		t.Errorf("Tags = %#v", p.Tags)
	}
	if p.FeaturedURL != "https://example.com/wp-content/uploads/2024/01/featured.jpg" {
		t.Errorf("FeaturedURL = %q", p.FeaturedURL)
	}

	page := posts[1]
	if page.Type != "page" || page.Status != "draft" {
		t.Errorf("page type/status = %q/%q", page.Type, page.Status)
	}
	if page.Slug != "about" {
		t.Errorf("page slug from link = %q", page.Slug)
	}
	if page.CreatedAt != time.Date(2024, 2, 3, 4, 5, 6, 0, time.UTC).Unix() {
		t.Errorf("page CreatedAt = %d", page.CreatedAt)
	}
	if page.UpdatedAt != page.CreatedAt {
		t.Errorf("page UpdatedAt = %d, want fallback CreatedAt %d", page.UpdatedAt, page.CreatedAt)
	}
	if page.PublishedAt != 0 {
		t.Errorf("draft PublishedAt = %d, want 0", page.PublishedAt)
	}
	if page.FeaturedURL != "https://example.com/wp-content/uploads/2024/02/page.png" {
		t.Errorf("page FeaturedURL = %q", page.FeaturedURL)
	}
	if !reflect.DeepEqual(page.Categories, []string{"Pages"}) || page.Tags != nil {
		t.Errorf("page categories/tags = %#v/%#v", page.Categories, page.Tags)
	}

	priv := posts[2]
	if priv.Status != "draft" {
		t.Errorf("private status = %q, want draft", priv.Status)
	}
	if priv.PublishedAt != 0 {
		t.Errorf("draft published = %d", priv.PublishedAt)
	}
	if priv.FeaturedURL != "" {
		t.Errorf("unresolved FeaturedURL = %q, want empty", priv.FeaturedURL)
	}
}

func TestParseWXRDirectThumbnailURLAndRFC3339Modified(t *testing.T) {
	sample := `<rss xmlns:wp="http://wordpress.org/export/1.2/"><channel>
<item>
  <title>Post</title>
  <wp:post_type>post</wp:post_type>
  <wp:status>publish</wp:status>
  <wp:post_id>1</wp:post_id>
  <wp:post_name>post</wp:post_name>
  <wp:post_date_gmt>2024-05-06T07:08:09Z</wp:post_date_gmt>
  <wp:post_modified_gmt>2024-05-07 08:09:10</wp:post_modified_gmt>
  <wp:postmeta><wp:meta_key>_thumbnail_id</wp:meta_key><wp:meta_value>https://example.com/direct.jpg</wp:meta_value></wp:postmeta>
</item>
</channel></rss>`
	posts, err := ParseWXR(strings.NewReader(sample))
	if err != nil {
		t.Fatalf("ParseWXR: %v", err)
	}
	if len(posts) != 1 {
		t.Fatalf("len = %d", len(posts))
	}
	p := posts[0]
	if p.CreatedAt != time.Date(2024, 5, 6, 7, 8, 9, 0, time.UTC).Unix() {
		t.Errorf("CreatedAt = %d", p.CreatedAt)
	}
	if p.UpdatedAt != time.Date(2024, 5, 7, 8, 9, 10, 0, time.UTC).Unix() {
		t.Errorf("UpdatedAt = %d", p.UpdatedAt)
	}
	if p.FeaturedURL != "https://example.com/direct.jpg" {
		t.Errorf("FeaturedURL = %q", p.FeaturedURL)
	}
}

func TestParseWXRMalformedAndEmpty(t *testing.T) {
	if _, err := ParseWXR(strings.NewReader("<rss><channel><item>")); err == nil {
		t.Error("malformed XML should fail")
	}
	if _, err := ParseWXR(strings.NewReader("")); err == nil {
		t.Error("empty input should fail")
	}
	posts, err := ParseWXR(strings.NewReader(`<rss version="2.0"><channel><title>Empty</title></channel></rss>`))
	if err != nil {
		t.Fatalf("valid empty WXR: %v", err)
	}
	if len(posts) != 0 {
		t.Fatalf("got %d posts, want 0", len(posts))
	}
}

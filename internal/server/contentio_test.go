package server_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"hash/crc32"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"strings"
	"testing"

	"github.com/usxs/mote/internal/contentio"
	"github.com/usxs/mote/internal/store"
)

type contentIOReportItem struct {
	Kind   string `json:"kind"`
	Slug   string `json:"slug"`
	Title  string `json:"title"`
	Status string `json:"status"`
	Reason string `json:"reason"`
}

type contentIOImportResult struct {
	Manifest map[string]any        `json:"manifest"`
	Report   []contentIOReportItem `json:"report"`
	Counts   contentIOImportCounts `json:"counts"`
}

type contentIOImportCounts struct {
	Imported      int      `json:"imported"`
	Skipped       int      `json:"skipped"`
	Failed        int      `json:"failed"`
	MediaImported int      `json:"media_imported"`
	Warnings      []string `json:"warnings"`
}

func contentIODo(c *client, method, target string, body io.Reader, contentType, origin string) *httptest.ResponseRecorder {
	c.t.Helper()
	req := httptest.NewRequest(method, target, body)
	req.Host = "blog.example.com"
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	rec := httptest.NewRecorder()
	c.srv.ServeHTTP(rec, req)
	return rec
}

func contentIOImportRequest(t *testing.T, c *client, filename string, data []byte, fields map[string]string) (int, response, []byte) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	part, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	rec := contentIODo(c, http.MethodPost, "/api/admin/content/import", &body, mw.FormDataContentType(), "http://blog.example.com")
	var resp response
	raw := rec.Body.Bytes()
	if strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		if err := json.Unmarshal(raw, &resp); err != nil {
			t.Fatalf("decode import response: %v body=%s", err, raw)
		}
	}
	return rec.Code, resp, raw
}

func contentIOZip(t *testing.T, files [][2]any) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, entry := range files {
		name := entry[0].(string)
		var data []byte
		switch v := entry[1].(type) {
		case string:
			data = []byte(v)
		case []byte:
			data = v
		default:
			t.Fatalf("unsupported zip payload type %T", entry[1])
		}
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %q: %v", name, err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatalf("zip write %q: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

const contentIOManifest = `{"format":"mote-export","version":1,"created_at":1700000000,"generator":"Mote/test","counts":{"posts":0,"pages":0,"media":0},"skipped_encrypted":[],"warnings":[]}`

func contentIOReadZip(t *testing.T, data []byte) map[string][]byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	out := make(map[string][]byte, len(zr.File))
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open zip entry %s: %v", f.Name, err)
		}
		body, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("read zip entry %s: %v", f.Name, err)
		}
		if _, dup := out[f.Name]; dup {
			t.Fatalf("duplicate zip entry %s", f.Name)
		}
		out[f.Name] = body
	}
	return out
}

func contentIOListPosts(t *testing.T, c *client) []store.Post {
	t.Helper()
	code, resp, raw := c.call(http.MethodGet, "/api/admin/posts?limit=100", "", nil)
	if code != 200 || !resp.OK {
		t.Fatalf("list posts: %d %+v %s", code, resp.Error, raw)
	}
	var posts []store.Post
	if err := json.Unmarshal(resp.Data, &posts); err != nil {
		t.Fatalf("decode posts: %v", err)
	}
	return posts
}

func contentIOListPages(t *testing.T, c *client) []store.Page {
	t.Helper()
	code, resp, raw := c.call(http.MethodGet, "/api/admin/pages", "", nil)
	if code != 200 || !resp.OK {
		t.Fatalf("list pages: %d %+v %s", code, resp.Error, raw)
	}
	var pages []store.Page
	if err := json.Unmarshal(resp.Data, &pages); err != nil {
		t.Fatalf("decode pages: %v", err)
	}
	return pages
}

func contentIOGetPost(t *testing.T, c *client, id int64) store.Post {
	t.Helper()
	code, resp, raw := c.call(http.MethodGet, "/api/admin/posts/"+jsonInt(id), "", nil)
	if code != 200 || !resp.OK {
		t.Fatalf("get post %d: %d %+v %s", id, code, resp.Error, raw)
	}
	var post store.Post
	if err := json.Unmarshal(resp.Data, &post); err != nil {
		t.Fatalf("decode post: %v", err)
	}
	return post
}

func contentIOGetPage(t *testing.T, c *client, id int64) store.Page {
	t.Helper()
	code, resp, raw := c.call(http.MethodGet, "/api/admin/pages/"+jsonInt(id), "", nil)
	if code != 200 || !resp.OK {
		t.Fatalf("get page %d: %d %+v %s", id, code, resp.Error, raw)
	}
	var page store.Page
	if err := json.Unmarshal(resp.Data, &page); err != nil {
		t.Fatalf("decode page: %v", err)
	}
	return page
}

func jsonInt(v int64) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

func contentIOFindPost(posts []store.Post, slug string) *store.Post {
	for i := range posts {
		if posts[i].Slug == slug {
			return &posts[i]
		}
	}
	return nil
}

func contentIOReportBySlug(report []contentIOReportItem, slug string) *contentIOReportItem {
	for i := range report {
		if report[i].Slug == slug {
			return &report[i]
		}
	}
	return nil
}

func contentIOPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, image.White.C)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestContentIOExportAndImportRoundTrip(t *testing.T) {
	_, src := configuredInstance(t)

	uploadCode, uploadResp, media := uploadTestMedia(t, src, 0)
	if uploadCode != 201 || !uploadResp.OK || !strings.HasPrefix(media.Path, "/media/") {
		t.Fatalf("upload media: %d %+v %+v", uploadCode, uploadResp.Error, media)
	}
	mediaName := path.Base(media.Path)

	// Category and rich post referencing the uploaded media as body and cover.
	code, resp, _ := src.call(http.MethodPost, "/api/admin/categories", "http://blog.example.com", map[string]any{
		"name": "技术", "slug": "tech-cn", "description": "技术文章",
	})
	if code != 201 || !resp.OK {
		t.Fatalf("create category: %d %+v", code, resp.Error)
	}
	var category store.Category
	_ = json.Unmarshal(resp.Data, &category)

	postBody := "Intro paragraph.\n\n![chart](" + media.Path + " \"title\")\n\n**bold** text."
	code, resp, _ = src.call(http.MethodPost, "/api/admin/posts", "http://blog.example.com", map[string]any{
		"title":       "图文 Export",
		"slug":        "pic-post",
		"excerpt":     "封面摘要",
		"content":     postBody,
		"cover":       media.Path,
		"category_id": category.ID,
		"tags":        []string{"Go", "导出"},
		"status":      "published",
		"pinned":      true,
		"hidden":      false,
	})
	if code != 201 || !resp.OK {
		t.Fatalf("create pic post: %d %+v", code, resp.Error)
	}

	// Encrypted post must be skipped and reported.
	code, resp, _ = src.call(http.MethodPost, "/api/admin/posts", "http://blog.example.com", map[string]any{
		"title": "Secret Encrypted", "slug": "secret-enc", "content": "top secret body",
		"status": "published", "encrypted": true, "enc_password": "open-sesame",
	})
	if code != 201 || !resp.OK {
		t.Fatalf("create encrypted post: %d %+v", code, resp.Error)
	}

	// Page with media reference.
	code, resp, _ = src.call(http.MethodPost, "/api/admin/pages", "http://blog.example.com", map[string]any{
		"title": "About Mote", "slug": "about", "status": "published",
		"content": "Page intro\n\n![p](" + media.Path + ")",
	})
	if code != 201 || !resp.OK {
		t.Fatalf("create page: %d %+v", code, resp.Error)
	}

	rec := contentIODo(src, http.MethodGet, "/api/admin/content/export?include_encrypted=1", nil, "", "")
	if rec.Code != 200 {
		t.Fatalf("export status = %d body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/zip" {
		t.Fatalf("export Content-Type = %q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "mote-export-") || !strings.Contains(cd, ".zip") {
		t.Fatalf("export Content-Disposition = %q", cd)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("export Cache-Control = %q", cc)
	}
	if got := rec.Header().Get("X-Mote-Export-Skipped-Encrypted"); got != "1" {
		t.Fatalf("X-Mote-Export-Skipped-Encrypted = %q, want 1", got)
	}

	exportData := rec.Body.Bytes()
	files := contentIOReadZip(t, exportData)
	manifestRaw, ok := files["manifest.json"]
	if !ok {
		t.Fatal("export missing manifest.json")
	}
	var manifest struct {
		Format           string         `json:"format"`
		Version          int            `json:"version"`
		Generator        string         `json:"generator"`
		Counts           map[string]int `json:"counts"`
		SkippedEncrypted []string       `json:"skipped_encrypted"`
		Warnings         []string       `json:"warnings"`
	}
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	if manifest.Format != "mote-export" || manifest.Version != 1 || !strings.HasPrefix(manifest.Generator, "Mote/") {
		t.Fatalf("manifest header = %+v", manifest)
	}
	if manifest.Counts["posts"] != 3 || manifest.Counts["pages"] != 1 || manifest.Counts["media"] != 1 {
		t.Fatalf("manifest counts = %+v", manifest.Counts)
	}
	if len(manifest.SkippedEncrypted) != 1 || manifest.SkippedEncrypted[0] != "secret-enc" {
		t.Fatalf("skipped_encrypted = %+v", manifest.SkippedEncrypted)
	}
	if _, leaked := files["posts/secret-enc.md"]; leaked {
		t.Fatal("encrypted post must not be exported")
	}
	if _, ok := files["posts/pic-post.md"]; !ok {
		t.Fatalf("missing posts/pic-post.md; entries=%v", contentIOKeys(files))
	}
	if _, ok := files["pages/about.md"]; !ok {
		t.Fatalf("missing pages/about.md; entries=%v", contentIOKeys(files))
	}
	if _, ok := files["media/"+mediaName]; !ok {
		t.Fatalf("missing media/%s; entries=%v", mediaName, contentIOKeys(files))
	}

	pm, pbody, err := contentio.ParseExportMarkdown(files["posts/pic-post.md"])
	if err != nil {
		t.Fatalf("parse exported post: %v", err)
	}
	if pm.Title != "图文 Export" || pm.Slug != "pic-post" || pm.Status != "published" || pm.Category != "技术" {
		t.Fatalf("exported post meta = %+v", pm)
	}
	if pm.Cover != media.Path || !pm.Pinned || len(pm.Tags) != 2 {
		t.Fatalf("exported post cover/flags/tags = %+v", pm)
	}
	if pbody != postBody {
		t.Fatalf("exported post body = %q, want %q", pbody, postBody)
	}

	// Import into a fresh instance; category already exists there to test reuse.
	_, dst := bareInstance(t)
	code, resp, _ = dst.call(http.MethodPost, "/api/admin/categories", "http://blog.example.com", map[string]any{
		"name": "技术", "slug": "existing-tech",
	})
	if code != 201 || !resp.OK {
		t.Fatalf("pre-create category: %d %+v", code, resp.Error)
	}

	code, resp, raw := contentIOImportRequest(t, dst, "mote-export.zip", exportData, nil)
	if code != 200 || !resp.OK {
		t.Fatalf("import status = %d resp=%+v body=%s", code, resp.Error, raw)
	}
	var result contentIOImportResult
	if err := json.Unmarshal(resp.Data, &result); err != nil {
		t.Fatalf("decode import result: %v body=%s", err, raw)
	}
	if result.Counts.Imported != 4 || result.Counts.Skipped != 0 || result.Counts.Failed != 0 || result.Counts.MediaImported != 1 {
		t.Fatalf("import counts = %+v report=%+v", result.Counts, result.Report)
	}
	if result.Manifest["format"] != "mote-export" {
		t.Fatalf("import manifest = %+v", result.Manifest)
	}

	posts := contentIOListPosts(t, dst)
	if len(posts) != 3 {
		t.Fatalf("imported posts count = %d, want 3", len(posts))
	}
	imported := contentIOFindPost(posts, "pic-post")
	if imported == nil {
		t.Fatalf("imported pic-post missing; posts=%v", contentIOSlugs(posts))
	}
	fullPost := contentIOGetPost(t, dst, imported.ID)
	if fullPost.Title != "图文 Export" || fullPost.Excerpt != "封面摘要" || fullPost.Status != "published" || !fullPost.Pinned {
		t.Fatalf("imported post fields = %+v", fullPost)
	}
	if fullPost.Category == nil || fullPost.Category.Name != "技术" || fullPost.Category.Slug != "existing-tech" {
		t.Fatalf("imported post category = %+v (existing category should be reused)", fullPost.Category)
	}
	if len(fullPost.Tags) != 2 {
		t.Fatalf("imported post tags = %+v", fullPost.Tags)
	}
	newCover := fullPost.Cover
	if !strings.HasPrefix(newCover, "/media/") || path.Base(newCover) == mediaName {
		t.Fatalf("imported cover = %q, want newly processed media path", newCover)
	}
	if strings.Contains(fullPost.Content, media.Path) {
		t.Fatalf("imported post body still references old media path %q: %s", media.Path, fullPost.Content)
	}
	if !strings.Contains(fullPost.Content, newCover) || !strings.Contains(fullPost.Content, "**bold** text.") {
		t.Fatalf("imported post body = %q, want rewritten media %q", fullPost.Content, newCover)
	}
	if strings.Contains(strings.Join(contentIOSlugs(posts), ","), "secret-enc") {
		t.Fatal("encrypted post should not be imported")
	}

	pages := contentIOListPages(t, dst)
	var about *store.Page
	for i := range pages {
		if pages[i].Slug == "about" {
			about = &pages[i]
			break
		}
	}
	if about == nil {
		t.Fatalf("imported page about missing; pages=%+v", pages)
	}
	fullPage := contentIOGetPage(t, dst, about.ID)
	if fullPage.Title != "About Mote" || fullPage.Status != "published" {
		t.Fatalf("imported page = %+v", fullPage)
	}
	if !strings.Contains(fullPage.Content, newCover) || strings.Contains(fullPage.Content, media.Path) {
		t.Fatalf("imported page content = %q, want rewritten cover/media %q", fullPage.Content, newCover)
	}

	// Tags created case-insensitively; category reuse kept exactly one category.
	code, resp, raw = dst.call(http.MethodGet, "/api/admin/categories", "", nil)
	if code != 200 || !resp.OK {
		t.Fatalf("list categories: %d %s", code, raw)
	}
	var categories []store.Category
	_ = json.Unmarshal(resp.Data, &categories)
	if len(categories) != 1 {
		t.Fatalf("categories = %+v, want only pre-existing category", categories)
	}
	code, resp, raw = dst.call(http.MethodGet, "/api/admin/tags", "", nil)
	if code != 200 || !resp.OK {
		t.Fatalf("list tags: %d %s", code, raw)
	}
	var tags []store.Tag
	_ = json.Unmarshal(resp.Data, &tags)
	if len(tags) != 2 {
		t.Fatalf("tags = %+v, want 2", tags)
	}

	// Re-importing the same archive skips all slug conflicts without media churn.
	code, resp, raw = contentIOImportRequest(t, dst, "mote-export.zip", exportData, nil)
	if code != 200 || !resp.OK {
		t.Fatalf("re-import status = %d resp=%+v body=%s", code, resp.Error, raw)
	}
	var second contentIOImportResult
	_ = json.Unmarshal(resp.Data, &second)
	if second.Counts.Imported != 0 || second.Counts.Skipped != 4 || second.Counts.Failed != 0 || second.Counts.MediaImported != 0 {
		t.Fatalf("re-import counts = %+v report=%+v", second.Counts, second.Report)
	}
	if r := contentIOReportBySlug(second.Report, "pic-post"); r == nil || r.Status != "skipped" || r.Reason != "slug_exists" {
		t.Fatalf("re-import report pic-post = %+v", r)
	}
	if posts := contentIOListPosts(t, dst); len(posts) != 3 {
		t.Fatalf("posts after re-import = %d, want 3", len(posts))
	}
}

func TestContentIOImportSkipsEncryptedAndWarnsMissingMedia(t *testing.T) {
	_, c := bareInstance(t)

	encryptedMD := contentio.MarshalExportMarkdown(contentio.ExportMeta{
		Title: "Encrypted Export", Slug: "enc-import", Status: "published", Encrypted: true,
	}, "should not import")
	missingMD := contentio.MarshalExportMarkdown(contentio.ExportMeta{
		Title: "Missing Media", Slug: "missing-media", Status: "draft",
	}, "Body with ![gone](/media/does-not-exist.png) and [file](/media/also-missing.pdf).")

	archive := contentIOZip(t, [][2]any{
		{"manifest.json", contentIOManifest},
		{"posts/enc-import.md", encryptedMD},
		{"posts/missing-media.md", missingMD},
	})
	code, resp, raw := contentIOImportRequest(t, c, "export.zip", archive, nil)
	if code != 200 || !resp.OK {
		t.Fatalf("import status = %d resp=%+v body=%s", code, resp.Error, raw)
	}
	var result contentIOImportResult
	_ = json.Unmarshal(resp.Data, &result)
	if result.Counts.Imported != 1 || result.Counts.Skipped != 1 || result.Counts.Failed != 0 || result.Counts.MediaImported != 0 {
		t.Fatalf("counts = %+v report=%+v", result.Counts, result.Report)
	}
	if r := contentIOReportBySlug(result.Report, "enc-import"); r == nil || r.Status != "skipped" || r.Reason != "encrypted" {
		t.Fatalf("encrypted report = %+v", r)
	}
	if len(result.Counts.Warnings) == 0 {
		t.Fatal("expected warnings for missing media")
	}
	joinedWarnings := strings.Join(result.Counts.Warnings, "\n")
	if !strings.Contains(joinedWarnings, "/media/does-not-exist.png") || !strings.Contains(joinedWarnings, "/media/also-missing.pdf") {
		t.Fatalf("warnings = %v", result.Counts.Warnings)
	}
	posts := contentIOListPosts(t, c)
	if contentIOFindPost(posts, "enc-import") != nil {
		t.Fatal("encrypted post must be skipped")
	}
	imported := contentIOFindPost(posts, "missing-media")
	if imported == nil {
		t.Fatalf("missing-media post not imported; posts=%v", contentIOSlugs(posts))
	}
	fullPost := contentIOGetPost(t, c, imported.ID)
	if !strings.Contains(fullPost.Content, "/media/does-not-exist.png") || !strings.Contains(fullPost.Content, "/media/also-missing.pdf") {
		t.Fatalf("original refs should be kept: %q", fullPost.Content)
	}
}

func TestContentIOImportRejectsMaliciousArchives(t *testing.T) {
	_, c := bareInstance(t)

	symlinkZip := func() []byte {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		w, _ := zw.Create("manifest.json")
		_, _ = w.Write([]byte(contentIOManifest))
		hdr := &zip.FileHeader{Name: "link", Method: zip.Store}
		hdr.SetMode(os.ModeSymlink | 0o777)
		sw, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatalf("symlink header: %v", err)
		}
		_, _ = sw.Write([]byte("manifest.json"))
		_ = zw.Close()
		return buf.Bytes()
	}
	encryptedEntryZip := func() []byte {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		w, _ := zw.Create("manifest.json")
		_, _ = w.Write([]byte(contentIOManifest))
		secret := []byte("flag=encrypted")
		hdr := &zip.FileHeader{
			Name:               "secret.txt",
			Method:             zip.Store,
			Flags:              0x1,
			CRC32:              crc32.ChecksumIEEE(secret),
			UncompressedSize64: uint64(len(secret)),
			CompressedSize64:   uint64(len(secret)),
		}
		raw, err := zw.CreateRaw(hdr)
		if err != nil {
			t.Fatalf("create raw entry: %v", err)
		}
		_, _ = raw.Write(secret)
		_ = zw.Close()
		return buf.Bytes()
	}
	zipBomb := func() []byte {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		w, _ := zw.Create("manifest.json")
		_, _ = w.Write([]byte(contentIOManifest))
		bw, _ := zw.Create("bomb.bin")
		_, _ = bw.Write(bytes.Repeat([]byte("A"), 4<<20))
		_ = zw.Close()
		return buf.Bytes()
	}

	cases := []struct {
		name string
		data []byte
		code string
	}{
		{"traversal", contentIOZip(t, [][2]any{{"manifest.json", contentIOManifest}, {"../evil.txt", "x"}}), "invalid_archive"},
		{"nested-traversal", contentIOZip(t, [][2]any{{"manifest.json", contentIOManifest}, {"posts/../../evil.md", "x"}}), "invalid_archive"},
		{"absolute", contentIOZip(t, [][2]any{{"manifest.json", contentIOManifest}, {"/etc/passwd", "x"}}), "invalid_archive"},
		{"backslash", contentIOZip(t, [][2]any{{"manifest.json", contentIOManifest}, {`posts\evil.md`, "x"}}), "invalid_archive"},
		{"duplicate", contentIOZip(t, [][2]any{{"manifest.json", contentIOManifest}, {"posts/a.md", "x"}, {"posts/a.md", "y"}}), "invalid_archive"},
		{"missing-manifest", contentIOZip(t, [][2]any{{"posts/a.md", "x"}}), "invalid_archive"},
		{"wrong-format", contentIOZip(t, [][2]any{{"manifest.json", `{"format":"other","version":1}`}}), "invalid_archive"},
		{"wrong-version", contentIOZip(t, [][2]any{{"manifest.json", `{"format":"mote-export","version":2}`}}), "invalid_archive"},
		{"symlink", symlinkZip(), "invalid_archive"},
		{"encrypted-entry", encryptedEntryZip(), "invalid_archive"},
		{"zip-bomb", zipBomb(), "invalid_archive"},
		{"not-a-zip", []byte("this is not a zip archive"), "invalid_archive"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, resp, raw := contentIOImportRequest(t, c, "bad.zip", tc.data, nil)
			if code != http.StatusBadRequest || resp.OK || resp.Error == nil || resp.Error.Code != tc.code {
				t.Fatalf("status=%d resp=%+v body=%s, want 400 %s", code, resp.Error, raw, tc.code)
			}
		})
	}

	// Missing file field and invalid WXR XML.
	var empty bytes.Buffer
	mw := multipart.NewWriter(&empty)
	_ = mw.WriteField("note", "no file")
	_ = mw.Close()
	rec := contentIODo(c, http.MethodPost, "/api/admin/content/import", &empty, mw.FormDataContentType(), "http://blog.example.com")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing file status = %d body=%s", rec.Code, rec.Body.String())
	}
	code, resp, raw := contentIOImportRequest(t, c, "broken.xml", []byte("<rss><channel><item><title>broken"), map[string]string{"type": "wxr"})
	if code != http.StatusBadRequest || resp.OK || resp.Error == nil || resp.Error.Code != "invalid_wxr" {
		t.Fatalf("invalid wxr status=%d resp=%+v body=%s", code, resp.Error, raw)
	}
	// Ensure no posts were imported by any rejected archive.
	if posts := contentIOListPosts(t, c); len(posts) != 0 {
		t.Fatalf("posts after rejected imports = %d, want 0", len(posts))
	}
}

func contentIOWXR(emptyTitle bool, withRemoteImage bool) string {
	title := "WP Post"
	if emptyTitle {
		title = ""
	}
	imageHTML := ""
	if withRemoteImage {
		imageHTML = `<p><img src="http://127.0.0.1:1/blocked.png" alt="blocked" /></p>`
	}
	return `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:excerpt="http://wordpress.org/export/1.2/excerpt/" xmlns:content="http://purl.org/rss/1.0/modules/content/" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:wp="http://wordpress.org/export/1.2/">
<channel>
  <title>Old WordPress</title>
  <item>
    <title>` + title + `</title>
    <link>https://old.example.com/2024/01/wp-post/</link>
    <dc:creator>admin</dc:creator>
    <pubDate>Mon, 01 Jan 2024 10:00:00 +0000</pubDate>
    <category domain="category" nicename="news"><![CDATA[News]]></category>
    <category domain="post_tag" nicename="go"><![CDATA[Go Lang]]></category>
    <category domain="post_tag" nicename="mote"><![CDATA[Mote]]></category>
    <content:encoded><![CDATA[<p>Hello <strong>WP</strong> world.</p>` + imageHTML + `]]></content:encoded>
    <excerpt:encoded><![CDATA[Short <em>summary</em>]]></excerpt:encoded>
    <wp:post_id>10</wp:post_id>
    <wp:post_date>2024-01-01 10:00:00</wp:post_date>
    <wp:post_date_gmt>2024-01-01 10:00:00</wp:post_date_gmt>
    <wp:post_modified>2024-01-02 10:00:00</wp:post_modified>
    <wp:post_modified_gmt>2024-01-02 10:00:00</wp:post_modified_gmt>
    <wp:status>publish</wp:status>
    <wp:post_name>wp-post</wp:post_name>
    <wp:post_type>post</wp:post_type>
    <wp:postmeta><wp:meta_key>_thumbnail_id</wp:meta_key><wp:meta_value>20</wp:meta_value></wp:postmeta>
  </item>
  <item>
    <title>Cover Attachment</title>
    <link>https://old.example.com/wp-content/uploads/2024/01/cover.png</link>
    <wp:post_id>20</wp:post_id>
    <wp:post_name>cover</wp:post_name>
    <wp:attachment_url>https://old.example.com/wp-content/uploads/2024/01/cover.png</wp:attachment_url>
    <wp:post_type>attachment</wp:post_type>
  </item>
  <item>
    <title>WP Post Duplicate</title>
    <wp:post_id>11</wp:post_id>
    <content:encoded><![CDATA[<p>Duplicate slug body</p>]]></content:encoded>
    <wp:status>publish</wp:status>
    <wp:post_name>wp-post</wp:post_name>
    <wp:post_type>post</wp:post_type>
  </item>
  <item>
    <title>About WP</title>
    <link>https://old.example.com/about-wp/</link>
    <pubDate>Mon, 01 Jan 2024 11:00:00 +0000</pubDate>
    <content:encoded><![CDATA[<p>Page <strong>body</strong>.</p>]]></content:encoded>
    <wp:post_id>30</wp:post_id>
    <wp:post_date>2024-01-01 11:00:00</wp:post_date>
    <wp:status>publish</wp:status>
    <wp:post_name>about-wp</wp:post_name>
    <wp:post_type>page</wp:post_type>
  </item>
</channel>
</rss>`
}

func TestContentIOImportWXR(t *testing.T) {
	_, c := bareInstance(t)

	// filename .xml auto-detects WXR; empty-title item is appended separately.
	xmlData := strings.Replace(contentIOWXR(false, true), "</channel>", `
  <item>
    <title>Untitled Draft</title>
    <wp:status>draft</wp:status>
    <wp:post_name></wp:post_name>
    <wp:post_type>post</wp:post_type>
  </item>
</channel>`, 1)
	// The item above has a title but no explicit slug: slug falls back to a
	// generated value from textutil.Slugify (ASCII-only -> empty) and then from
	// the title. Keep an untitled failing item too.
	xmlData = strings.Replace(xmlData, "<title>Untitled Draft</title>", "<title></title>", 1)

	code, resp, raw := contentIOImportRequest(t, c, "wordpress.xml", []byte(xmlData), map[string]string{
		"download_media": "1",
	})
	if code != 200 || !resp.OK {
		t.Fatalf("wxr import status = %d resp=%+v body=%s", code, resp.Error, raw)
	}
	var result contentIOImportResult
	if err := json.Unmarshal(resp.Data, &result); err != nil {
		t.Fatalf("decode wxr import: %v body=%s", err, raw)
	}
	if result.Manifest["format"] != "wordpress-wxr" {
		t.Fatalf("wxr manifest = %+v", result.Manifest)
	}
	if result.Counts.Imported != 2 || result.Counts.Skipped != 1 || result.Counts.Failed != 1 || result.Counts.MediaImported != 0 {
		t.Fatalf("wxr counts = %+v report=%+v", result.Counts, result.Report)
	}
	if r := contentIOReportBySlug(result.Report, "wp-post"); r == nil || r.Status != "imported" {
		t.Fatalf("wp-post report = %+v", r)
	}
	// Duplicate slug should be skipped.
	var duplicate, failedTitle bool
	for _, item := range result.Report {
		if item.Title == "WP Post Duplicate" && item.Status == "skipped" && item.Reason == "slug_exists" {
			duplicate = true
		}
		if item.Title == "" && item.Status == "failed" && item.Kind == "post" {
			failedTitle = true
		}
	}
	if !duplicate {
		t.Fatalf("duplicate item not reported as skipped: %+v", result.Report)
	}
	if !failedTitle {
		t.Fatalf("untitled item not reported as failed: %+v", result.Report)
	}

	// Remote loopback image download must be blocked and reported.
	if len(result.Counts.Warnings) == 0 {
		t.Fatal("expected remote image download warning")
	}
	joinedWarnings := strings.Join(result.Counts.Warnings, "\n")
	if !strings.Contains(joinedWarnings, "http://127.0.0.1:1/blocked.png") {
		t.Fatalf("warnings = %v", result.Counts.Warnings)
	}

	posts := contentIOListPosts(t, c)
	if len(posts) != 1 {
		t.Fatalf("wxr imported posts = %d (%v), want 1", len(posts), contentIOSlugs(posts))
	}
	post := contentIOGetPost(t, c, posts[0].ID)
	if post.Slug != "wp-post" || post.Title != "WP Post" || post.Status != "published" {
		t.Fatalf("wxr post = %+v", post)
	}
	if post.Excerpt != "Short summary" {
		t.Fatalf("wxr post excerpt = %q", post.Excerpt)
	}
	if post.Category == nil || post.Category.Name != "News" {
		t.Fatalf("wxr post category = %+v", post.Category)
	}
	if len(post.Tags) != 2 {
		t.Fatalf("wxr post tags = %+v", post.Tags)
	}
	if post.Cover != "https://old.example.com/wp-content/uploads/2024/01/cover.png" {
		t.Fatalf("wxr post cover = %q", post.Cover)
	}
	if post.PublishedAt == 0 {
		t.Fatal("wxr post published_at should be set")
	}
	if !strings.Contains(post.Content, "**WP**") || !strings.Contains(post.Content, "Hello") {
		t.Fatalf("wxr post content not converted to markdown: %q", post.Content)
	}
	if !strings.Contains(post.Content, "http://127.0.0.1:1/blocked.png") {
		t.Fatalf("blocked remote image should remain original: %q", post.Content)
	}

	pages := contentIOListPages(t, c)
	if len(pages) != 1 {
		t.Fatalf("wxr imported pages = %d, want 1", len(pages))
	}
	fullPage := contentIOGetPage(t, c, pages[0].ID)
	if fullPage.Slug != "about-wp" || fullPage.Title != "About WP" || fullPage.Status != "published" {
		t.Fatalf("wxr page = %+v", fullPage)
	}
	if !strings.Contains(fullPage.Content, "**body**") || !strings.Contains(fullPage.Content, "Page") {
		t.Fatalf("wxr page content = %q", fullPage.Content)
	}

	// Re-import conflict skips both existing post and page.
	code, resp, raw = contentIOImportRequest(t, c, "wordpress.xml", []byte(contentIOWXR(false, false)), nil)
	if code != 200 || !resp.OK {
		t.Fatalf("wxr re-import status = %d resp=%+v body=%s", code, resp.Error, raw)
	}
	var second contentIOImportResult
	_ = json.Unmarshal(resp.Data, &second)
	// wp-post imported first time? It was already imported -> skipped; duplicate -> skipped; page -> skipped.
	if second.Counts.Imported != 0 || second.Counts.Skipped != 3 || second.Counts.Failed != 0 {
		t.Fatalf("wxr re-import counts = %+v report=%+v", second.Counts, second.Report)
	}
}

func contentIOKeys(m map[string][]byte) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

func contentIOSlugs(posts []store.Post) []string {
	out := make([]string, 0, len(posts))
	for _, p := range posts {
		out = append(out, p.Slug)
	}
	return out
}

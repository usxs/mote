package server_test

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFaviconRoutesServeDefaultIconsAndHTMLHints(t *testing.T) {
	_, c := configuredInstance(t)

	code, _, body := c.call(http.MethodGet, "/", "", nil)
	if code != 200 {
		t.Fatalf("home status = %d", code)
	}
	html := string(body)
	for _, want := range []string{
		`<link rel="icon" type="image/png" sizes="192x192" href="https://blog.example.com/favicon.png">`,
		`<link rel="apple-touch-icon" sizes="180x180" href="https://blog.example.com/apple-touch-icon.png">`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("home missing %q\n%s", want, html)
		}
	}
	if strings.Contains(html, "/assets/favicon.svg") {
		t.Errorf("home still references legacy SVG favicon\n%s", html)
	}

	code, _, pngBody := c.call(http.MethodGet, "/favicon.png", "", nil)
	if code != 200 || c.lastHeader("Content-Type") != "image/png" {
		t.Fatalf("favicon.png = %d %q", code, c.lastHeader("Content-Type"))
	}
	if c.lastHeader("Cache-Control") == "" || c.lastHeader("ETag") == "" {
		t.Fatalf("favicon.png missing cache headers: %v", c.last)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(pngBody))
	if err != nil || cfg.Width != 192 || cfg.Height != 192 {
		t.Fatalf("favicon.png dimensions = %dx%d, err %v", cfg.Width, cfg.Height, err)
	}

	etag := c.lastHeader("ETag")
	req := httptest.NewRequest(http.MethodGet, "/favicon.png", nil)
	req.Host = "blog.example.com"
	req.Header.Set("If-None-Match", etag)
	rec := httptest.NewRecorder()
	c.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotModified || rec.Body.Len() != 0 {
		t.Fatalf("conditional favicon.png = %d, body %d bytes", rec.Code, rec.Body.Len())
	}

	code, _, appleBody := c.call(http.MethodGet, "/apple-touch-icon.png", "", nil)
	if code != 200 {
		t.Fatalf("apple-touch-icon.png = %d", code)
	}
	cfg, err = png.DecodeConfig(bytes.NewReader(appleBody))
	if err != nil || cfg.Width != 180 || cfg.Height != 180 {
		t.Fatalf("apple-touch-icon.png dimensions = %dx%d, err %v", cfg.Width, cfg.Height, err)
	}

	code, _, icoBody := c.call(http.MethodGet, "/favicon.ico", "", nil)
	if code != 200 || c.lastHeader("Content-Type") != "image/x-icon" {
		t.Fatalf("favicon.ico = %d %q", code, c.lastHeader("Content-Type"))
	}
	if len(icoBody) < 22 || binary.LittleEndian.Uint16(icoBody[2:4]) != 1 || icoBody[6] != 64 || icoBody[7] != 64 {
		t.Fatalf("favicon.ico has invalid header")
	}
	if !bytes.Equal(icoBody[22:26], []byte{0x89, 'P', 'N', 'G'}) {
		t.Fatalf("favicon.ico does not embed a PNG payload")
	}
	cfg, err = png.DecodeConfig(bytes.NewReader(icoBody[22:]))
	if err != nil || cfg.Width != 64 || cfg.Height != 64 {
		t.Fatalf("favicon.ico PNG dimensions = %dx%d, err %v", cfg.Width, cfg.Height, err)
	}
}

func TestUploadedImageFaviconIsConvertedToPNG(t *testing.T) {
	_, c := configuredInstance(t)

	original := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			original.SetRGBA(x, y, color.RGBA{R: 0, G: 0, B: 255, A: 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, original); err != nil {
		t.Fatalf("encode source icon: %v", err)
	}
	var multi bytes.Buffer
	mw := multipart.NewWriter(&multi)
	part, err := mw.CreateFormFile("file", "icon.png")
	if err != nil {
		t.Fatalf("multipart: %v", err)
	}
	if _, err := part.Write(pngBuf.Bytes()); err != nil {
		t.Fatalf("write multipart: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	upload := httptest.NewRequest(http.MethodPost, "/api/admin/media", &multi)
	upload.Host = "blog.example.com"
	upload.Header.Set("Content-Type", mw.FormDataContentType())
	upload.Header.Set("Origin", "http://blog.example.com")
	if c.cookie != nil {
		upload.AddCookie(c.cookie)
	}
	rec := httptest.NewRecorder()
	c.srv.ServeHTTP(rec, upload)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload media = %d %s", rec.Code, rec.Body.String())
	}
	var env response
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode upload response: %v", err)
	}
	var media struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(env.Data, &media); err != nil || !strings.HasPrefix(media.Path, "/media/") {
		t.Fatalf("uploaded media path = %q, err %v", media.Path, err)
	}
	if !strings.HasSuffix(media.Path, ".webp") {
		t.Fatalf("uploaded media path = %q, want converted WebP", media.Path)
	}

	code, resp, _ := c.call(http.MethodGet, "/api/admin/settings", "", nil)
	if code != 200 {
		t.Fatalf("get settings: %d", code)
	}
	var payload struct {
		Site map[string]any `json:"site"`
	}
	if err := json.Unmarshal(resp.Data, &payload); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	payload.Site["favicon"] = media.Path
	if code, resp, _ := c.call(http.MethodPut, "/api/admin/settings", "http://blog.example.com", map[string]any{
		"site": payload.Site,
	}); code != 200 {
		t.Fatalf("save settings: %d %+v", code, resp.Error)
	}

	code, _, body := c.call(http.MethodGet, "/favicon.png", "", nil)
	if code != 200 {
		t.Fatalf("configured favicon.png = %d", code)
	}
	img, err := png.Decode(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("decode configured favicon.png: %v", err)
	}
	if img.Bounds().Dx() != 192 || img.Bounds().Dy() != 192 {
		t.Fatalf("configured favicon.png dimensions = %v", img.Bounds())
	}
	r, g, b, _ := img.At(96, 96).RGBA()
	if r>>8 > 48 || g>>8 > 48 || b>>8 < 200 {
		t.Fatalf("configured favicon center color = (%d,%d,%d), want blue", r>>8, g>>8, b>>8)
	}

	code, _, home := c.call(http.MethodGet, "/", "", nil)
	if code != 200 || !strings.Contains(string(home), `rel="icon" type="image/png"`) {
		t.Fatalf("home after favicon update missing PNG icon link")
	}
	if strings.Contains(string(home), media.Path) {
		t.Fatalf("home should not link the raw WebP favicon directly")
	}
}

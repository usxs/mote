package server

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/usxs/mote/internal/config"
	"github.com/usxs/mote/internal/mediapath"
	"github.com/usxs/mote/internal/store"
)

func TestProcessMediaUploadBuildsResponsiveWebP(t *testing.T) {
	dir := t.TempDir()
	s := &Server{uploads: dir}
	img := image.NewRGBA(image.Rect(0, 0, 1000, 500))
	for y := 0; y < 500; y++ {
		for x := 0; x < 1000; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 255), G: uint8(y % 255), B: 120, A: 255})
		}
	}
	var raw bytes.Buffer
	if err := png.Encode(&raw, img); err != nil {
		t.Fatal(err)
	}

	media, err := s.processMediaUpload(bytes.NewReader(raw.Bytes()), "photo.png", "image/png", ".png")
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	if media.MIME != "image/webp" {
		t.Fatalf("mime = %q", media.MIME)
	}
	if len(media.Variants) != 3 {
		t.Fatalf("variants = %#v", media.Variants)
	}
	want := []int{320, 640, 1000}
	for i, v := range media.Variants {
		if v.Width != want[i] {
			t.Fatalf("variant %d width = %d, want %d", i, v.Width, want[i])
		}
		dest, ok := mediapath.Resolve(dir, v.Path)
		if !ok {
			t.Fatalf("invalid variant path %q", v.Path)
		}
		info, err := os.Stat(dest)
		if err != nil || info.Size() == 0 {
			t.Fatalf("variant file %s: %v", v.Path, err)
		}
	}
	if media.Thumbnail != media.Variants[0].Path || media.Path != media.Variants[2].Path {
		t.Fatalf("primary/thumbnail = %q / %q", media.Path, media.Thumbnail)
	}
}

func TestHandleAdminUploadMediaConvertsAndStores(t *testing.T) {
	dataDir := t.TempDir()
	st, err := store.Open(config.Database{Driver: "sqlite"}, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	s := &Server{
		cfg:     &config.Config{Initialized: true, DataDir: dataDir},
		st:      st,
		uploads: filepath.Join(dataDir, "uploads"),
	}
	if err := os.MkdirAll(s.uploads, 0o755); err != nil {
		t.Fatal(err)
	}

	img := image.NewRGBA(image.Rect(0, 0, 800, 600))
	var raw bytes.Buffer
	if err := png.Encode(&raw, img); err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "upload.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(raw.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/admin/media", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	s.handleAdminUploadMedia(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	items, _, err := st.ListMedia(context.Background(), "", 1, 10)
	if err != nil || len(items) != 1 {
		t.Fatalf("media = %#v err = %v", items, err)
	}
	if len(items[0].Variants) == 0 || items[0].MIME != "image/webp" {
		t.Fatalf("media = %#v", items[0])
	}
	if !strings.HasPrefix(items[0].Path, "/media/") || strings.HasPrefix(items[0].Path, "/media/default/") {
		t.Fatalf("flat media path = %q", items[0].Path)
	}
	entries, _ := os.ReadDir(s.uploads)
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) == ".png" {
			t.Fatalf("original png should have been discarded: %s", entry.Name())
		}
	}
}

func TestProcessMediaUploadKeepsAnimatedGIF(t *testing.T) {
	dir := t.TempDir()
	s := &Server{uploads: dir}
	palette := color.Palette{color.Black, color.White}
	frames := []*image.Paletted{
		image.NewPaletted(image.Rect(0, 0, 10, 10), palette),
		image.NewPaletted(image.Rect(0, 0, 10, 10), palette),
	}
	frames[1].SetColorIndex(5, 5, 1)
	var raw bytes.Buffer
	if err := gif.EncodeAll(&raw, &gif.GIF{Image: frames, Delay: []int{10, 10}}); err != nil {
		t.Fatal(err)
	}
	media, err := s.processMediaUpload(bytes.NewReader(raw.Bytes()), "anim.gif", "image/gif", ".gif")
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	if media.MIME != "image/gif" || len(media.Variants) != 0 {
		t.Fatalf("animated gif should be kept as-is: %#v", media)
	}
	dest, ok := mediapath.Resolve(dir, media.Path)
	if !ok {
		t.Fatalf("invalid gif path %q", media.Path)
	}
	if _, err := os.Stat(dest); err != nil {
		t.Fatalf("gif file: %v", err)
	}
}

func TestHandleMediaMissingIsNotCached(t *testing.T) {
	s := &Server{uploads: t.TempDir()}
	req := httptest.NewRequest(http.MethodGet, "/media/legacy-missing-image.webp", nil)
	rec := httptest.NewRecorder()
	s.handleMedia(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
}

package server

import (
	"bytes"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/usxs/mote/internal/store"
)

const maxMediaSize = 25 << 20

// handleMedia serves uploads without directory listings. Only flat file names
// are accepted; traversal and dotfiles are rejected before touching the disk.
func (s *Server) handleMedia(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/media/")
	if name == "" || strings.Contains(name, "/") || strings.HasPrefix(name, ".") {
		http.NotFound(w, r)
		return
	}
	clean := path.Clean(name)
	if clean != name || strings.Contains(clean, "..") {
		http.NotFound(w, r)
		return
	}
	dest := filepath.Join(s.uploads, clean)
	info, err := os.Stat(dest)
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeFile(w, r, dest)
}

var mediaTypes = map[string]string{
	"image/jpeg":      ".jpg",
	"image/png":       ".png",
	"image/gif":       ".gif",
	"image/webp":      ".webp",
	"image/avif":      ".avif",
	"application/pdf": ".pdf",
}

func (s *Server) handleAdminListMedia(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	page := queryInt(r, "page", 1, 1, 100000)
	limit := queryInt(r, "limit", 30, 1, 100)
	items, meta, err := st.ListMedia(r.Context(), q, page, limit)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, items, map[string]any{"pagination": meta})
}

func (s *Server) handleAdminUploadMedia(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxMediaSize+1<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		writeFail(w, http.StatusRequestEntityTooLarge, "file_too_large", "文件不能超过 25MB")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		s.badRequest(w, "请选择要上传的文件")
		return
	}
	defer file.Close()
	if header.Size > maxMediaSize {
		writeFail(w, http.StatusRequestEntityTooLarge, "file_too_large", "文件不能超过 25MB")
		return
	}
	head := make([]byte, 512)
	n, _ := io.ReadFull(file, head)
	head = head[:n]
	mime := strings.Split(http.DetectContentType(head), ";")[0]
	ext, allowed := mediaTypes[mime]
	if !allowed {
		writeFail(w, http.StatusUnsupportedMediaType, "unsupported_type", "仅支持 JPG/PNG/GIF/WebP/AVIF 图片和 PDF 文件")
		return
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		writeFail(w, http.StatusInternalServerError, "upload_failed", "读取上传文件失败")
		return
	}
	if !s.configSnapshot().Initialized {
		// setup is complete by the time this route is reachable; keep the guard
		// for safety so media never lands in an uninitialised data directory.
		writeFail(w, http.StatusServiceUnavailable, "setup_required", "站点尚未初始化")
		return
	}
	name := randomHex(12) + ext
	dest := filepath.Join(s.uploads, name)
	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "upload_failed", "保存文件失败")
		return
	}
	size, err := io.Copy(out, io.LimitReader(file, maxMediaSize+1))
	closeErr := out.Close()
	if err != nil || closeErr != nil || size > maxMediaSize {
		_ = os.Remove(dest)
		writeFail(w, http.StatusInternalServerError, "upload_failed", "保存文件失败")
		return
	}
	media := &store.Media{
		Path: "/media/" + name, Filename: safeFilename(header.Filename), MIME: mime,
		Size: size, CreatedAt: time.Now().Unix(),
	}
	if width, height, err := imageDimensions(dest); err == nil {
		media.Width, media.Height = width, height
	}
	if err := st.CreateMedia(r.Context(), media); err != nil {
		_ = os.Remove(dest)
		writeStoreError(w, err)
		return
	}
	writeCreated(w, media)
}

func (s *Server) handleAdminDeleteMedia(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "媒体 ID 无效")
		return
	}
	media, err := st.GetMedia(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	name := filepath.Base(media.Path)
	if name == "." || name == string(filepath.Separator) || name == "" {
		s.badRequest(w, "媒体路径无效")
		return
	}
	if err := os.Remove(filepath.Join(s.uploads, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
		writeFail(w, http.StatusInternalServerError, "delete_failed", "删除文件失败")
		return
	}
	if err := st.DeleteMedia(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{"deleted": true}, nil)
}

func safeFilename(name string) string {
	name = filepath.Base(strings.TrimSpace(name))
	name = strings.Map(func(r rune) rune {
		if r < 32 || r == '/' || r == '\\' {
			return -1
		}
		return r
	}, name)
	runes := []rune(name)
	if len(runes) > 120 {
		name = string(runes[:120])
	}
	if name == "" || name == "." {
		name = "file"
	}
	return name
}

func imageDimensions(path string) (int, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	var head [512]byte
	n, _ := io.ReadFull(f, head[:])
	cfg, _, err := image.DecodeConfig(bytes.NewReader(head[:n]))
	if err != nil {
		return 0, 0, err
	}
	return cfg.Width, cfg.Height, nil
}

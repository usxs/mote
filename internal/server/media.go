package server

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gen2brain/vpx/webp"
	"github.com/usxs/mote/internal/mediapath"
	"github.com/usxs/mote/internal/store"
	"golang.org/x/image/draw"
)

const maxMediaSize = 25 << 20

// Demo uploads stay smaller so an hourly reset does not have to copy large
// files back and forth.
func (s *Server) mediaUploadLimit() int64 {
	if s.demo {
		return 10 << 20
	}
	return maxMediaSize
}

func (s *Server) mediaUploadLimitLabel() string {
	if s.demo {
		return "10MB"
	}
	return "25MB"
}

func (s *Server) mediaDiskPath(raw string) (string, bool) {
	return mediapath.Resolve(s.uploads, raw)
}

// mediaHotlinkAllowed enforces same-origin or empty Referer access for media.
// It intentionally compares only the authority host: reverse proxies often
// terminate TLS before the request reaches Mote.
func (s *Server) mediaHotlinkAllowed(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Add("Vary", "Referer")
	ref := strings.TrimSpace(r.Header.Get("Referer"))
	if ref == "" {
		return true
	}
	u, err := url.Parse(ref)
	if err != nil || u.Host == "" || !sameMediaAuthority(u, r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return false
	}
	return true
}

func sameMediaAuthority(u *url.URL, r *http.Request) bool {
	host := strings.ToLower(strings.TrimSpace(u.Host))
	reqHost := strings.ToLower(strings.TrimSpace(r.Host))
	if host == "" || reqHost == "" {
		return false
	}
	normalize := func(authority, scheme string) string {
		if h, p, err := net.SplitHostPort(authority); err == nil {
			if (scheme == "http" && p == "80") || (scheme == "https" && p == "443") {
				return strings.ToLower(h)
			}
			return strings.ToLower(h) + ":" + p
		}
		return strings.ToLower(authority)
	}
	reqScheme := "http"
	if r.TLS != nil {
		reqScheme = "https"
	}
	return normalize(u.Host, strings.ToLower(u.Scheme)) == normalize(r.Host, reqScheme)
}

// handleMedia serves uploaded files from the uploads directory with stable
// flat paths. Directory listings, nested paths and traversal are rejected.
func (s *Server) handleMedia(w http.ResponseWriter, r *http.Request) {
	// A missing upload must not be cached by the browser or an edge cache:
	// otherwise a temporary mount problem turns into a long-lived broken image.
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.mediaHotlinkAllowed(w, r) {
		return
	}
	dest, ok := s.mediaDiskPath(r.URL.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if info, err := os.Stat(dest); err == nil && info.Mode().IsRegular() {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		http.ServeFile(w, r, dest)
		return
	}
	http.NotFound(w, r)
}

var mediaTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/gif":  ".gif",
	"image/webp": ".webp",
	"image/avif": ".avif",
}

func (s *Server) handleAdminListMedia(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	page := queryInt(r, "page", 1, 1, 100000)
	limit := queryInt(r, "limit", 30, 1, 100)
	var groupID int64
	if raw := strings.TrimSpace(r.URL.Query().Get("group_id")); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			writeFail(w, http.StatusBadRequest, "invalid_group", "分组无效")
			return
		}
		if _, err := st.GetMediaGroup(r.Context(), id); err != nil {
			writeStoreError(w, err)
			return
		}
		groupID = id
	}
	items, meta, err := st.ListMediaByGroup(r.Context(), q, groupID, page, limit)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, items, map[string]any{"pagination": meta})
}

func (s *Server) resolveUploadGroup(ctx context.Context, st *store.Store, raw string) (*store.MediaGroup, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return st.DefaultMediaGroup(ctx)
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return nil, store.ErrNotFound
	}
	return st.GetMediaGroup(ctx, id)
}

func (s *Server) handleAdminUploadMedia(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	limit := s.mediaUploadLimit()
	r.Body = http.MaxBytesReader(w, r.Body, limit+1<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		writeFail(w, http.StatusRequestEntityTooLarge, "file_too_large", "文件不能超过 "+s.mediaUploadLimitLabel())
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		s.badRequest(w, "请选择要上传的文件")
		return
	}
	defer file.Close()
	if header.Size > limit {
		writeFail(w, http.StatusRequestEntityTooLarge, "file_too_large", "文件不能超过 "+s.mediaUploadLimitLabel())
		return
	}
	head := make([]byte, 512)
	n, _ := io.ReadFull(file, head)
	head = head[:n]
	mime := strings.Split(http.DetectContentType(head), ";")[0]
	ext, allowed := mediaTypes[mime]
	if !allowed {
		writeFail(w, http.StatusUnsupportedMediaType, "unsupported_type", "仅支持 JPG/PNG/GIF/WebP/AVIF 图片")
		return
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		writeFail(w, http.StatusBadRequest, "upload_failed", "读取文件失败")
		return
	}
	if !s.configSnapshot().Initialized {
		// setup is complete by the time this route is reachable; keep the guard
		// for safety so media never lands in an uninitialised data directory.
		writeFail(w, http.StatusServiceUnavailable, "setup_required", "站点尚未初始化")
		return
	}
	group, err := s.resolveUploadGroup(r.Context(), st, r.FormValue("group_id"))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeFail(w, http.StatusNotFound, "group_not_found", "分组不存在")
			return
		}
		writeStoreError(w, err)
		return
	}
	media, err := s.processMediaUpload(file, safeFilename(header.Filename), mime, ext)
	if err != nil {
		writeFail(w, http.StatusBadRequest, "upload_failed", err.Error())
		return
	}
	media.GroupID = group.ID
	media.GroupUUID = group.UUID
	if err := st.CreateMedia(r.Context(), media); err != nil {
		s.removeMediaFiles(media)
		writeStoreError(w, err)
		return
	}
	writeCreated(w, media)
}

var imageWidths = []int{320, 640, 1280, 2560}

// processMediaUpload converts raster images to responsive WebP variants and
// deliberately discards the uploaded original. AVIF and animated GIFs cannot
// be represented faithfully by the encoder, so those keep the original file as
// a compatibility path. Group membership is database metadata only; files
// always stay in the flat uploads directory.
func (s *Server) processMediaUpload(file io.Reader, filename, mime, ext string) (*store.Media, error) {
	if mime == "image/avif" {
		return s.storeOriginalUpload(file, filename, mime, ext)
	}
	limit := s.mediaUploadLimit()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, errors.New("文件不能超过 " + s.mediaUploadLimitLabel())
	}
	if mime == "image/gif" && isAnimatedGIF(data) {
		return s.storeBytes(filename, "image/gif", ".gif", data, nil)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("无法读取图片尺寸")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 80_000_000 {
		return nil, errors.New("图片像素过大")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("图片解码失败")
	}
	base := randomHex(12)
	targets := make([]int, 0, len(imageWidths)+1)
	for _, width := range imageWidths {
		if width < cfg.Width {
			targets = append(targets, width)
		}
	}
	if cfg.Width <= imageWidths[len(imageWidths)-1] {
		targets = append(targets, cfg.Width)
	}
	if len(targets) == 0 {
		targets = append(targets, imageWidths[len(imageWidths)-1])
	}

	variants := make([]store.MediaVariant, 0, len(targets))
	for _, width := range targets {
		height := int(float64(cfg.Height) * float64(width) / float64(cfg.Width))
		if height < 1 {
			height = 1
		}
		resized := resizeImage(img, width, height)
		var buf bytes.Buffer
		if err := webp.Encode(&buf, resized, webp.EncodeOptions{Quality: 82, Method: 4}); err != nil {
			continue
		}
		name := base + "-" + itoa(width) + ".webp"
		if err := writeUploadFile(s.uploads, name, buf.Bytes()); err != nil {
			cleanupVariants(s.uploads, variants)
			return nil, errors.New("保存 WebP 失败")
		}
		variants = append(variants, store.MediaVariant{
			Width: width, Height: height, Path: mediapath.URL(name), Size: int64(buf.Len()),
		})
	}
	if len(variants) == 0 {
		return s.storeBytes(filename, mime, ext, data, nil)
	}
	primary := variants[len(variants)-1]
	return &store.Media{
		Path: primary.Path, Filename: filename, MIME: "image/webp",
		Size: primary.Size, Width: primary.Width, Height: primary.Height,
		Variants: variants, Thumbnail: variants[0].Path, CreatedAt: time.Now().Unix(),
	}, nil
}

func (s *Server) storeOriginalUpload(file io.Reader, filename, mime, ext string) (*store.Media, error) {
	if err := os.MkdirAll(s.uploads, 0o755); err != nil {
		return nil, errors.New("保存文件失败")
	}
	name := randomHex(12) + ext
	dest := filepath.Join(s.uploads, name)
	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return nil, errors.New("保存文件失败")
	}
	limit := s.mediaUploadLimit()
	size, err := io.Copy(out, io.LimitReader(file, limit+1))
	closeErr := out.Close()
	if err != nil || closeErr != nil || size > limit {
		_ = os.Remove(dest)
		if err == nil && closeErr == nil && size > limit {
			return nil, errors.New("文件不能超过 " + s.mediaUploadLimitLabel())
		}
		return nil, errors.New("保存文件失败")
	}
	m := &store.Media{Path: mediapath.URL(name), Filename: filename, MIME: mime, Size: size, CreatedAt: time.Now().Unix()}
	if width, height, err := imageDimensions(dest); err == nil {
		m.Width, m.Height = width, height
	}
	return m, nil
}

func (s *Server) storeBytes(filename, mime, ext string, data []byte, variants []store.MediaVariant) (*store.Media, error) {
	name := randomHex(12) + ext
	if err := writeUploadFile(s.uploads, name, data); err != nil {
		return nil, errors.New("保存文件失败")
	}
	m := &store.Media{Path: mediapath.URL(name), Filename: filename, MIME: mime, Size: int64(len(data)), Variants: variants, CreatedAt: time.Now().Unix()}
	if width, height, err := imageDimensions(filepath.Join(s.uploads, name)); err == nil {
		m.Width, m.Height = width, height
	}
	return m, nil
}

func (s *Server) deleteMediaFiles(m *store.Media) error {
	if m == nil {
		return nil
	}
	paths := []string{m.Path}
	for _, v := range m.Variants {
		paths = append(paths, v.Path)
	}
	for _, p := range paths {
		dest, ok := s.mediaDiskPath(p)
		if !ok {
			continue
		}
		if err := os.Remove(dest); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (s *Server) removeMediaFiles(m *store.Media) {
	if m == nil {
		return
	}
	paths := []string{m.Path}
	for _, v := range m.Variants {
		paths = append(paths, v.Path)
	}
	for _, p := range paths {
		if dest, ok := s.mediaDiskPath(p); ok {
			_ = os.Remove(dest)
		}
	}
}

func writeUploadFile(dir, name string, data []byte) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	dest := filepath.Join(dir, name)
	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, writeErr := out.Write(data)
	closeErr := out.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(dest)
		return errors.New("write upload")
	}
	return nil
}

func cleanupVariants(dir string, variants []store.MediaVariant) {
	for _, v := range variants {
		if name, ok := mediapath.Parse(v.Path); ok {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
}

func resizeImage(src image.Image, width, height int) image.Image {
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	return dst
}

func isAnimatedGIF(data []byte) bool {
	decoded, err := gif.DecodeAll(bytes.NewReader(data))
	return err == nil && len(decoded.Image) > 1
}

func itoa(n int) string {
	return strconv.Itoa(n)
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
	if err := s.deleteMediaFiles(media); err != nil {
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

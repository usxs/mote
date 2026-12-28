// Package favicon owns the site icon endpoints (/favicon.ico, /favicon.png and
// /apple-touch-icon.png), including source resolution, image cropping, format
// conversion and the in-memory icon cache. It is an isolated leaf package that
// depends only on the standard library, mediapath and image codecs; the server
// injects narrow port callbacks for settings, theme assets and uploads.
package favicon

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	stdDraw "image/draw"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"math"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "github.com/gen2brain/vpx/webp"
	"github.com/usxs/mote/internal/mediapath"
	"github.com/usxs/mote/internal/safehttp"
	xdraw "golang.org/x/image/draw"
)

const (
	faviconPNGSize      = 192
	touchIconPNGSize    = 180
	faviconICOSize      = 64
	faviconSourceLimit  = 8 << 20
	faviconMaxPixels    = 40_000_000
	faviconRemoteTTL    = 6 * time.Hour
	faviconFailureTTL   = 30 * time.Second
	faviconHTTPTimeout  = 6 * time.Second
	defaultFaviconKey   = "default"
	faviconCacheSoftCap = 16
)

// Deps are the narrow ports the favicon service needs from the composition
// root. Every callback is resolved lazily per request and may be nil.
type Deps struct {
	// Favicon returns the currently configured favicon URL (trimmed by the
	// service). When nil, DefaultFavicon is used.
	Favicon func() string
	// DefaultFavicon is the settings fallback (defaultSiteConfig().Favicon)
	// used when Favicon is nil.
	DefaultFavicon string
	// FrontendRoot returns the active theme filesystem for embedded assets.
	FrontendRoot func() fs.FS
	// UploadsDir returns the current media uploads directory.
	UploadsDir func() string
}

// Service owns the favicon cache state and handles icon requests.
type Service struct {
	deps Deps

	mu       sync.Mutex
	favicons map[string]*faviconEntry
	failures map[string]time.Time
}

// New creates a favicon service with the given ports.
func New(deps Deps) *Service {
	return &Service{deps: deps, favicons: make(map[string]*faviconEntry), failures: make(map[string]time.Time)}
}

func (s *Service) faviconSetting() string {
	if s.deps.Favicon != nil {
		return s.deps.Favicon()
	}
	return s.deps.DefaultFavicon
}

func (s *Service) uploadsDir() string {
	if s.deps.UploadsDir == nil {
		return ""
	}
	return s.deps.UploadsDir()
}

func (s *Service) frontendRoot() fs.FS {
	if s.deps.FrontendRoot == nil {
		return nil
	}
	return s.deps.FrontendRoot()
}

type faviconSourceKind int

const (
	faviconSourceDefault faviconSourceKind = iota
	faviconSourceLocal
	faviconSourceEmbedded
	faviconSourceRemote
)

type faviconSource struct {
	kind      faviconSourceKind
	key       string
	filePath  string
	remoteURL string
	modTime   time.Time
	size      int64
}

type faviconEntry struct {
	png       []byte
	apple     []byte
	ico       []byte
	fetchedAt time.Time
}

var faviconHTTPClient = safehttp.NewClient(safehttp.Options{
	AllowHTTP:     true,
	AllowPrivate:  true,
	AllowLoopback: true,
	Timeout:       faviconHTTPTimeout,
	MaxRedirects:  3,
	MaxBytes:      faviconSourceLimit + 1,
})

// HandleFavicon serves the favicon routes with exact content types, ETag and
// cache headers. Unknown paths return 404.
func (s *Service) HandleFavicon(w http.ResponseWriter, r *http.Request) {
	var (
		body  []byte
		ctype string
	)
	switch r.URL.Path {
	case "/favicon.ico":
		ctype = "image/x-icon"
	case "/favicon.png":
		ctype = "image/png"
	case "/apple-touch-icon.png":
		ctype = "image/png"
	default:
		http.NotFound(w, r)
		return
	}

	entry := s.faviconEntryFor(r.Context(), s.faviconSetting())
	if entry == nil {
		http.Error(w, "icon unavailable", http.StatusInternalServerError)
		return
	}
	switch r.URL.Path {
	case "/favicon.ico":
		body = entry.ico
	case "/favicon.png":
		body = entry.png
	case "/apple-touch-icon.png":
		body = entry.apple
	}

	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:8]) + `"`
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Header().Set("ETag", etag)
	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	_, _ = w.Write(body)
}

func etagMatches(header, etag string) bool {
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		if part == "*" || strings.TrimPrefix(part, "W/") == etag {
			return true
		}
	}
	return false
}

func (s *Service) faviconEntryFor(ctx context.Context, raw string) *faviconEntry {
	src := s.faviconSourceFor(raw)
	now := time.Now()
	s.mu.Lock()
	var existing *faviconEntry
	if s.favicons != nil {
		existing = s.favicons[src.key]
	}
	failedAt := s.failures[src.key]
	s.mu.Unlock()
	if existing != nil && (src.kind != faviconSourceRemote || now.Sub(existing.fetchedAt) < faviconRemoteTTL) {
		return existing
	}
	if !failedAt.IsZero() && now.Sub(failedAt) < faviconFailureTTL {
		if existing != nil {
			return existing
		}
		return s.defaultFaviconEntry(now)
	}

	img, err := s.readFaviconSource(ctx, src)
	if err == nil {
		var entry *faviconEntry
		entry, err = buildFaviconEntry(img)
		if err == nil {
			entry.fetchedAt = now
			s.mu.Lock()
			delete(s.failures, src.key)
			s.mu.Unlock()
			s.storeFaviconEntry(src.key, entry)
			return entry
		}
	}
	s.mu.Lock()
	if len(s.failures) >= faviconCacheSoftCap {
		s.failures = make(map[string]time.Time)
	}
	s.failures[src.key] = now
	s.mu.Unlock()
	if existing != nil {
		return existing
	}
	return s.defaultFaviconEntry(now)
}

func (s *Service) defaultFaviconEntry(now time.Time) *faviconEntry {
	s.mu.Lock()
	if s.favicons != nil {
		if existing := s.favicons[defaultFaviconKey]; existing != nil {
			s.mu.Unlock()
			return existing
		}
	}
	s.mu.Unlock()

	entry, err := buildFaviconEntry(defaultFaviconImage())
	if err != nil {
		return nil
	}
	entry.fetchedAt = now
	s.storeFaviconEntry(defaultFaviconKey, entry)
	return entry
}

func (s *Service) storeFaviconEntry(key string, entry *faviconEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.favicons == nil {
		s.favicons = make(map[string]*faviconEntry)
	}
	if len(s.favicons) >= faviconCacheSoftCap {
		if _, ok := s.favicons[key]; !ok {
			s.favicons = make(map[string]*faviconEntry)
		}
	}
	s.favicons[key] = entry
}

func (s *Service) faviconSourceFor(raw string) faviconSource {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return faviconSource{kind: faviconSourceDefault, key: defaultFaviconKey}
	}
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
		u, err := url.Parse(raw)
		if err != nil {
			return faviconSource{kind: faviconSourceDefault, key: defaultFaviconKey}
		}
		clean := path.Clean("/" + strings.TrimPrefix(u.Path, "/"))
		if strings.HasPrefix(clean, "/media/") {
			dest, ok := mediapath.Resolve(s.uploadsDir(), clean)
			if !ok {
				return faviconSource{kind: faviconSourceDefault, key: defaultFaviconKey}
			}
			info, err := os.Stat(dest)
			if err != nil || !info.Mode().IsRegular() {
				return faviconSource{kind: faviconSourceDefault, key: defaultFaviconKey}
			}
			return faviconSource{
				kind:     faviconSourceLocal,
				key:      fmt.Sprintf("media:%s:%d:%d", dest, info.ModTime().UnixNano(), info.Size()),
				filePath: dest,
				modTime:  info.ModTime(),
				size:     info.Size(),
			}
		}
		rel := strings.TrimPrefix(clean, "/")
		if rel == "" || path.Clean(rel) != rel || strings.HasPrefix(rel, ".") || strings.HasPrefix(rel, "..") {
			return faviconSource{kind: faviconSourceDefault, key: defaultFaviconKey}
		}
		if root := s.frontendRoot(); root != nil {
			if info, err := fs.Stat(root, rel); err == nil && info.Mode().IsRegular() {
				return faviconSource{
					kind:     faviconSourceEmbedded,
					key:      fmt.Sprintf("asset:%s:%d:%d", rel, info.ModTime().UnixNano(), info.Size()),
					filePath: rel,
					modTime:  info.ModTime(),
					size:     info.Size(),
				}
			}
		}
		return faviconSource{kind: faviconSourceDefault, key: defaultFaviconKey}
	}
	if u, err := url.Parse(raw); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
		return faviconSource{
			kind:      faviconSourceRemote,
			key:       "remote:" + raw,
			remoteURL: raw,
		}
	}
	return faviconSource{kind: faviconSourceDefault, key: defaultFaviconKey}
}

func (s *Service) readFaviconSource(ctx context.Context, src faviconSource) (image.Image, error) {
	switch src.kind {
	case faviconSourceDefault:
		return defaultFaviconImage(), nil
	case faviconSourceLocal:
		if src.modTime.IsZero() && src.size == 0 {
			return nil, errors.New("favicon file missing")
		}
		if info, err := os.Stat(src.filePath); err != nil || !info.Mode().IsRegular() || info.Size() > faviconSourceLimit {
			return nil, errors.New("invalid favicon file")
		}
		data, err := os.ReadFile(src.filePath)
		if err != nil {
			return nil, err
		}
		return decodeFaviconImage(data)
	case faviconSourceEmbedded:
		if src.size > faviconSourceLimit {
			return nil, errors.New("favicon file too large")
		}
		root := s.frontendRoot()
		if root == nil {
			return nil, errors.New("frontend assets unavailable")
		}
		data, err := fs.ReadFile(root, src.filePath)
		if err != nil {
			return nil, err
		}
		return decodeFaviconImage(data)
	case faviconSourceRemote:
		return fetchRemoteFavicon(ctx, src.remoteURL)
	default:
		return nil, errors.New("unknown favicon source")
	}
}

func decodeFaviconImage(data []byte) (image.Image, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, errors.New("invalid image dimensions")
	}
	if int64(cfg.Width)*int64(cfg.Height) > faviconMaxPixels {
		return nil, errors.New("image too large")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return img, nil
}

func fetchRemoteFavicon(ctx context.Context, remoteURL string) (image.Image, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, remoteURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mote-Favicon/1.0")
	req.Header.Set("Accept", "image/*")
	resp, err := faviconHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("fetch favicon: unexpected status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, faviconSourceLimit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > faviconSourceLimit {
		return nil, errors.New("remote favicon too large")
	}
	return decodeFaviconImage(data)
}

func buildFaviconEntry(src image.Image) (*faviconEntry, error) {
	square := squareCrop(src)
	encode := func(size int) ([]byte, error) {
		var buf bytes.Buffer
		if err := png.Encode(&buf, resizeImage(square, size, size)); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}
	iconPNG, err := encode(faviconPNGSize)
	if err != nil {
		return nil, err
	}
	applePNG, err := encode(touchIconPNGSize)
	if err != nil {
		return nil, err
	}
	icoPNG, err := encode(faviconICOSize)
	if err != nil {
		return nil, err
	}
	return &faviconEntry{
		png:   iconPNG,
		apple: applePNG,
		ico:   wrapPNGAsICO(icoPNG),
	}, nil
}

func resizeImage(src image.Image, width, height int) image.Image {
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Over, nil)
	return dst
}

func squareCrop(src image.Image) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == h {
		return src
	}
	side := w
	if h < side {
		side = h
	}
	dst := image.NewRGBA(image.Rect(0, 0, side, side))
	offset := image.Pt(b.Min.X+(w-side)/2, b.Min.Y+(h-side)/2)
	stdDraw.Draw(dst, dst.Bounds(), src, offset, stdDraw.Src)
	return dst
}

func wrapPNGAsICO(pngData []byte) []byte {
	out := make([]byte, 22+len(pngData))
	// ICONDIR header: reserved=0, type=1 (icon), image count=1.
	binary.LittleEndian.PutUint16(out[0:2], 0)
	binary.LittleEndian.PutUint16(out[2:4], 1)
	binary.LittleEndian.PutUint16(out[4:6], 1)
	// ICONDIRENTRY pointing at the embedded PNG payload.
	out[6] = faviconICOSize
	out[7] = faviconICOSize
	out[8] = 0
	out[9] = 0
	binary.LittleEndian.PutUint16(out[10:12], 1)
	binary.LittleEndian.PutUint16(out[12:14], 32)
	binary.LittleEndian.PutUint32(out[14:18], uint32(len(pngData)))
	binary.LittleEndian.PutUint32(out[18:22], 22)
	copy(out[22:], pngData)
	return out
}

func defaultFaviconImage() image.Image {
	const size = 192
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	orange := color.NRGBA{R: 0xb0, G: 0x49, B: 0x2d, A: 0xff}
	cream := color.NRGBA{R: 0xff, G: 0xfa, B: 0xf2, A: 0xff}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			rectCov := coverage(signedRoundedRect(fx, fy, 12, 12, 180, 180, 48))
			if rectCov <= 0 {
				continue
			}
			circleCov := coverage(math.Hypot(fx-96, fy-96) - 27)
			mix := func(a, b uint8) uint8 {
				return uint8(math.Round(float64(a)*(1-circleCov) + float64(b)*circleCov))
			}
			img.SetNRGBA(x, y, color.NRGBA{
				R: mix(orange.R, cream.R),
				G: mix(orange.G, cream.G),
				B: mix(orange.B, cream.B),
				A: uint8(math.Round(rectCov * 255)),
			})
		}
	}
	return img
}

func coverage(signedDistance float64) float64 {
	v := 0.5 - signedDistance
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func signedRoundedRect(px, py, x0, y0, x1, y1, radius float64) float64 {
	cx, cy := (x0+x1)/2, (y0+y1)/2
	hx, hy := (x1-x0)/2-radius, (y1-y0)/2-radius
	dx := math.Abs(px-cx) - hx
	dy := math.Abs(py-cy) - hy
	outside := math.Hypot(math.Max(dx, 0), math.Max(dy, 0))
	inside := math.Min(math.Max(dx, dy), 0)
	return outside + inside - radius
}

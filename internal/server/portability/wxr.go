package portability

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/usxs/mote/internal/contentio"
	"github.com/usxs/mote/internal/safehttp"
	"github.com/usxs/mote/internal/store"
	"github.com/usxs/mote/internal/textutil"
)

// ---------------- WordPress WXR import ----------------

func (s *Service) importWXR(ctx context.Context, st *store.Store, r io.Reader, downloadMedia bool) (any, []contentImportReport, contentImportCounts, *contentImportError) {
	posts, err := contentio.ParseWXR(r)
	if err != nil {
		return nil, nil, contentImportCounts{}, &contentImportError{
			status:  http.StatusBadRequest,
			code:    "invalid_wxr",
			message: "无法解析 WXR 文件",
		}
	}
	im, err := newContentImporter(ctx, s, st)
	if err != nil {
		return nil, nil, contentImportCounts{}, &contentImportError{
			status:  http.StatusInternalServerError,
			code:    "import_failed",
			message: "初始化导入失败",
		}
	}
	postCount := 0
	pageCount := 0
	for _, wp := range posts {
		if strings.EqualFold(strings.TrimSpace(wp.Type), "page") {
			pageCount++
		} else {
			postCount++
		}
	}
	manifest := map[string]any{
		"format":  contentWXRFormat,
		"version": contentWXRVersion,
		"posts":   postCount,
		"pages":   pageCount,
	}

	remoteCache := make(map[string]string)
	remoteFailed := make(map[string]string)

	for _, wp := range posts {
		kind := "post"
		if strings.EqualFold(strings.TrimSpace(wp.Type), "page") {
			kind = "page"
		}
		title := strings.TrimSpace(wp.Title)
		rawSlug := strings.TrimSpace(wp.Slug)
		if rawSlug == "" {
			rawSlug = textutil.Slugify(title)
		}
		if rawSlug == "" {
			rawSlug = store.LooseSlug(title)
		}
		slug := store.LooseSlug(rawSlug)
		if title == "" {
			im.addItem(kind, slug, title, "failed", "缺少标题")
			continue
		}
		taken, err := st.SlugTaken(ctx, kind, slug)
		if err != nil {
			im.addItem(kind, slug, title, "failed", "无法检查 slug")
			continue
		}
		if taken {
			im.addItem(kind, slug, title, "skipped", "slug_exists")
			continue
		}

		body := contentio.HTMLToMarkdown(wp.ContentHTML)
		excerpt := strings.TrimSpace(textutil.PlainText(wp.ExcerptHTML))
		cover := strings.TrimSpace(wp.FeaturedURL)

		if downloadMedia {
			urls := extractRemoteImageURLs(body)
			if kind == "post" && isHTTPURL(cover) {
				found := false
				for _, existing := range urls {
					if existing == cover {
						found = true
						break
					}
				}
				if !found {
					urls = append(urls, cover)
				}
			}
			itemDownloads := 0
			for _, rawURL := range urls {
				if newPath, ok := remoteCache[rawURL]; ok {
					body = strings.ReplaceAll(body, rawURL, newPath)
					if cover == rawURL {
						cover = newPath
					}
					continue
				}
				if reason, bad := remoteFailed[rawURL]; bad {
					im.warnf("远程图片 %s 未导入: %s", rawURL, reason)
					continue
				}
				if itemDownloads >= maxRemoteMediaPerItem {
					im.warnf("单篇导入远程图片超过 %d 张上限，已跳过: %s", maxRemoteMediaPerItem, rawURL)
					continue
				}
				if im.remoteDownloads >= maxRemoteMediaTotal {
					im.warnf("导入远程图片超过 %d 张上限，已跳过: %s", maxRemoteMediaTotal, rawURL)
					continue
				}
				itemDownloads++
				im.remoteDownloads++
				newPath, err := im.downloadRemoteMedia(rawURL)
				if err != nil {
					reason := err.Error()
					remoteFailed[rawURL] = reason
					im.warnf("远程图片 %s 未导入: %s", rawURL, reason)
					continue
				}
				remoteCache[rawURL] = newPath
				body = strings.ReplaceAll(body, rawURL, newPath)
				if cover == rawURL {
					cover = newPath
				}
			}
		}

		if kind == "page" {
			page, err := st.CreatePage(ctx, store.PageInput{
				Slug:    slug,
				Title:   title,
				Content: body,
				Status:  normalizeImportStatus(wp.Status),
			})
			if err != nil {
				im.addItem(kind, slug, title, "failed", "创建页面失败")
				continue
			}
			im.addItem(kind, page.Slug, page.Title, "imported", "")
			continue
		}

		var categoryID *int64
		catName := ""
		for _, rawCat := range wp.Categories {
			if trimmed := strings.TrimSpace(rawCat); trimmed != "" {
				catName = trimmed
				break
			}
		}
		if catName != "" {
			cat, err := im.resolveCategory(catName)
			if err != nil {
				im.addItem(kind, slug, title, "failed", "创建分类失败")
				continue
			}
			if cat != nil {
				id := cat.ID
				categoryID = &id
			}
		}
		tags, err := im.resolveTags(wp.Tags)
		if err != nil {
			im.addItem(kind, slug, title, "failed", "创建标签失败")
			continue
		}
		post, err := st.CreatePost(ctx, store.PostInput{
			Slug:        slug,
			Title:       title,
			Excerpt:     excerpt,
			Content:     body,
			Cover:       cover,
			CategoryID:  categoryID,
			Tags:        tags,
			Status:      normalizeImportStatus(wp.Status),
			PublishedAt: wp.PublishedAt,
		})
		if err != nil {
			im.addItem(kind, slug, title, "failed", "创建文章失败")
			continue
		}
		im.addItem(kind, post.Slug, post.Title, "imported", "")
	}
	return manifest, im.report, im.counts, nil
}

func (im *contentImporter) downloadRemoteMedia(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return "", errors.New("不支持的地址")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", errors.New("不支持的地址")
	}
	limit := im.svc.mediaUploadLimit()
	data, status, err := safehttp.ReadAll(im.ctx, rawURL, safehttp.Options{
		AllowHTTP: true,
		Timeout:   remoteMediaTimeout,
		MaxBytes:  limit,
	})
	if err != nil {
		return "", err
	}
	if status < 200 || status >= 300 {
		return "", fmt.Errorf("HTTP %d", status)
	}
	if int64(len(data)) > limit {
		return "", errors.New("文件超过媒体大小限制")
	}
	filename := safeFilename(path.Base(u.Path))
	if filename == "" {
		filename = "remote-image"
	}
	mime, ext, ok := imageTypeForData(filename, data)
	if !ok {
		return "", errors.New("不是支持的图片格式")
	}
	return im.importPreparedMedia(data, filename, mime, ext)
}

// ---------------- Image / URL helpers ----------------

// safeFilename normalizes an upload filename into a safe basename. It mirrors
// media.SafeFilename so the isolated package does not import the media service.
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

var contentMediaMimeByExt = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".gif":  "image/gif",
	".webp": "image/webp",
	".avif": "image/avif",
}

func isAVIFData(data []byte) bool {
	if len(data) < 16 || string(data[4:8]) != "ftyp" {
		return false
	}
	boxSize := int(data[0])<<24 | int(data[1])<<16 | int(data[2])<<8 | int(data[3])
	if boxSize < 16 || boxSize > len(data) {
		return false
	}
	if brand := string(data[8:12]); brand == "avif" || brand == "avis" {
		return true
	}
	for off := 16; off+4 <= boxSize; off += 4 {
		if brand := string(data[off : off+4]); brand == "avif" || brand == "avis" {
			return true
		}
	}
	return false
}

func detectImageMIME(data []byte) string {
	if isAVIFData(data) {
		return "image/avif"
	}
	detected := http.DetectContentType(data)
	if i := strings.IndexByte(detected, ';'); i >= 0 {
		detected = strings.TrimSpace(detected[:i])
	}
	switch strings.ToLower(detected) {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		return strings.ToLower(detected)
	}
	return ""
}

// imageTypeForData chooses mime and extension from the content bytes. A
// filename extension is only trusted when it matches the detected format so
// an archive cannot smuggle HTML/JS bytes as an image.
func imageTypeForData(name string, data []byte) (string, string, bool) {
	detected := detectImageMIME(data)
	if detected == "" {
		return "", "", false
	}
	ext := strings.ToLower(filepath.Ext(name))
	if mime, ok := contentMediaMimeByExt[ext]; ok {
		if mime != detected {
			return "", "", false
		}
		return mime, ext, true
	}
	switch detected {
	case "image/jpeg":
		return "image/jpeg", ".jpg", true
	case "image/png":
		return "image/png", ".png", true
	case "image/gif":
		return "image/gif", ".gif", true
	case "image/webp":
		return "image/webp", ".webp", true
	case "image/avif":
		return "image/avif", ".avif", true
	}
	return "", "", false
}

var (
	mdInlineImageRE = regexp.MustCompile(`!\[(?:\\.|[^\]\\])*\]\(\s*(<[^>\n]*>|[^)\s]+)`)
	mdRefImageRE    = regexp.MustCompile(`!\[(?:\\.|[^\]\\])*\]\[([^\]]*)\]`)
	mdRefDefRE      = regexp.MustCompile(`(?m)^\s{0,3}\[([^\]]+)\]:\s*(<[^>\n]*>|\S+)`)
	htmlImgSrcRE    = regexp.MustCompile(`(?i)<img\b[^>]*\bsrc\s*=\s*(?:"([^"]*)"|'([^']*)')`)
)

func isHTTPURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return (scheme == "http" || scheme == "https") && u.Host != ""
}

// extractRemoteImageURLs returns remote http(s) image destinations referenced
// by markdown (inline, reference-style, or raw <img> tags).
func extractRemoteImageURLs(md string) []string {
	seen := make(map[string]bool)
	out := make([]string, 0)
	add := func(raw string) {
		raw = strings.TrimSpace(raw)
		if strings.HasPrefix(raw, "<") && strings.HasSuffix(raw, ">") && len(raw) >= 2 {
			raw = strings.TrimSpace(raw[1 : len(raw)-1])
		}
		if raw == "" || seen[raw] || !isHTTPURL(raw) {
			return
		}
		seen[raw] = true
		out = append(out, raw)
	}
	for _, m := range mdInlineImageRE.FindAllStringSubmatch(md, -1) {
		add(m[1])
	}
	for _, m := range htmlImgSrcRE.FindAllStringSubmatch(md, -1) {
		if m[1] != "" {
			add(m[1])
		} else {
			add(m[2])
		}
	}
	defs := make(map[string]string)
	for _, m := range mdRefDefRE.FindAllStringSubmatch(md, -1) {
		key := strings.ToLower(strings.TrimSpace(m[1]))
		if key == "" {
			continue
		}
		defs[key] = strings.TrimSpace(m[2])
	}
	if len(defs) > 0 {
		for _, m := range mdRefImageRE.FindAllStringSubmatch(md, -1) {
			key := strings.ToLower(strings.TrimSpace(m[1]))
			if key == "" {
				continue
			}
			if u, ok := defs[key]; ok {
				add(u)
			}
		}
	}
	return out
}

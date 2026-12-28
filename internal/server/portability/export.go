package portability

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/usxs/mote/internal/contentio"
	"github.com/usxs/mote/internal/mediapath"
	"github.com/usxs/mote/internal/server/httpx"
	"github.com/usxs/mote/internal/store"
	"github.com/usxs/mote/internal/version"
)

// HandleAdminExport exports posts, pages and referenced local media as a zip
// archive. Encrypted posts are skipped and reported in the manifest and in the
// X-Mote-Export-Skipped-Encrypted response header.
func (s *Service) HandleAdminExport(w http.ResponseWriter, r *http.Request) {
	st := httpx.RequireStore(w, s.db())
	if st == nil {
		return
	}
	ctx := r.Context()

	posts, err := listAllPostsForExport(ctx, st)
	if err != nil {
		httpx.WriteFail(w, http.StatusInternalServerError, "export_failed", "导出文章失败")
		return
	}
	pages, err := listAllPagesForExport(ctx, st)
	if err != nil {
		httpx.WriteFail(w, http.StatusInternalServerError, "export_failed", "导出页面失败")
		return
	}
	categories, err := st.ListCategories(ctx, false)
	if err != nil {
		httpx.WriteFail(w, http.StatusInternalServerError, "export_failed", "导出分类失败")
		return
	}
	categoryNames := make(map[int64]string, len(categories))
	for _, c := range categories {
		categoryNames[c.ID] = c.Name
	}

	type exportEntry struct {
		name string
		data []byte
	}
	entries := make([]exportEntry, 0, len(posts)+len(pages))
	skippedEncrypted := make([]string, 0)
	warnings := make([]string, 0)
	usedPostNames := map[string]bool{}
	usedPageNames := map[string]bool{}

	type exportMediaFile struct {
		name string
		disk string
	}
	mediaFiles := make([]exportMediaFile, 0)
	mediaChecked := map[string]bool{}
	var totalBytes int64

	addMedia := func(raw string) {
		name, ok := mediapath.Parse(raw)
		if !ok {
			warnings = append(warnings, "无效的媒体引用: "+raw)
			return
		}
		if mediaChecked[name] {
			return
		}
		mediaChecked[name] = true
		dest, ok := mediapath.Resolve(s.uploadsDir(), raw)
		if !ok {
			warnings = append(warnings, "无效的媒体路径: "+raw)
			return
		}
		info, err := os.Lstat(dest)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				warnings = append(warnings, "媒体文件缺失: "+raw)
			} else {
				warnings = append(warnings, "无法读取媒体文件: "+raw)
			}
			return
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			warnings = append(warnings, "媒体不是普通文件: "+raw)
			return
		}
		if info.Size() > maxExportMediaBytes {
			warnings = append(warnings, "媒体文件过大，已跳过: "+raw)
			return
		}
		if totalBytes+info.Size() > maxExportZipBytes {
			warnings = append(warnings, "导出体积超过上限，已跳过媒体: "+raw)
			return
		}
		totalBytes += info.Size()
		mediaFiles = append(mediaFiles, exportMediaFile{name: name, disk: dest})
	}

	exportedPosts := 0
	for _, p := range posts {
		if p.Encrypted {
			skippedEncrypted = append(skippedEncrypted, p.Slug)
			continue
		}
		base := exportSlugBase(p.Slug, p.ID)
		base = uniqueExportBase(base, usedPostNames)
		category := ""
		if p.Category != nil && strings.TrimSpace(p.Category.Name) != "" {
			category = p.Category.Name
		} else if p.CategoryID != nil {
			category = categoryNames[*p.CategoryID]
		}
		tags := make([]string, 0, len(p.Tags))
		for _, tag := range p.Tags {
			if name := strings.TrimSpace(tag.Name); name != "" {
				tags = append(tags, name)
			}
		}
		meta := contentio.ExportMeta{
			Title:         p.Title,
			Slug:          p.Slug,
			Status:        p.Status,
			Excerpt:       p.Excerpt,
			Cover:         p.Cover,
			Category:      category,
			Tags:          tags,
			PublishedAt:   p.PublishedAt,
			UpdatedAt:     p.UpdatedAt,
			Pinned:        p.Pinned,
			Hidden:        p.Hidden,
			AllowComments: p.AllowComments,
			Encrypted:     false,
		}
		data := contentio.MarshalExportMarkdown(meta, p.Content)
		entries = append(entries, exportEntry{name: "posts/" + base + ".md", data: data})
		totalBytes += int64(len(data))
		exportedPosts++

		for _, ref := range contentio.ExtractMediaRefs(p.Content) {
			addMedia(ref)
		}
		if ref, _, ok := parseLocalMediaRef(p.Cover); ok {
			addMedia(ref)
		}
	}

	exportedPages := 0
	for _, p := range pages {
		base := exportSlugBase(p.Slug, p.ID)
		base = uniqueExportBase(base, usedPageNames)
		meta := contentio.ExportMeta{
			Title:     p.Title,
			Slug:      p.Slug,
			Status:    p.Status,
			Tags:      []string{},
			UpdatedAt: p.UpdatedAt,
			Pinned:    p.Pinned,
			Hidden:    p.Hidden,
			Encrypted: false,
		}
		data := contentio.MarshalExportMarkdown(meta, p.Content)
		entries = append(entries, exportEntry{name: "pages/" + base + ".md", data: data})
		totalBytes += int64(len(data))
		exportedPages++

		for _, ref := range contentio.ExtractMediaRefs(p.Content) {
			addMedia(ref)
		}
	}

	generator := contentExportGenerator + version.Version
	if strings.TrimSpace(version.Version) == "" {
		generator = contentExportGenerator + "dev"
	}
	manifest := contentExportManifest{
		Format:    contentExportFormat,
		Version:   contentExportVersion,
		CreatedAt: time.Now().Unix(),
		Generator: generator,
		Counts: contentExportCounts{
			Posts: exportedPosts,
			Pages: exportedPages,
			Media: len(mediaFiles),
		},
		SkippedEncrypted: skippedEncrypted,
		Warnings:         warnings,
	}
	manifestData, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		httpx.WriteFail(w, http.StatusInternalServerError, "export_failed", "生成清单失败")
		return
	}

	tmpDir := strings.TrimSpace(s.tempDir())
	if tmpDir != "" {
		if err := os.MkdirAll(tmpDir, 0o755); err != nil {
			tmpDir = ""
		}
	}
	tmp, err := os.CreateTemp(tmpDir, ".mote-export-*.zip")
	if err != nil {
		httpx.WriteFail(w, http.StatusInternalServerError, "export_failed", "创建导出文件失败")
		return
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	defer tmp.Close()

	zw := zip.NewWriter(tmp)
	now := time.Now()
	writeEntry := func(name string, data []byte) error {
		hdr := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: now}
		writer, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		_, err = writer.Write(data)
		return err
	}

	buildErr := writeEntry("manifest.json", manifestData)
	for _, e := range entries {
		if buildErr != nil {
			break
		}
		buildErr = writeEntry(e.name, e.data)
	}
	for _, mf := range mediaFiles {
		if buildErr != nil {
			break
		}
		src, err := os.Open(mf.disk)
		if err != nil {
			buildErr = err
			break
		}
		hdr := &zip.FileHeader{Name: "media/" + mf.name, Method: zip.Deflate, Modified: now}
		writer, err := zw.CreateHeader(hdr)
		if err != nil {
			src.Close()
			buildErr = err
			break
		}
		_, err = io.Copy(writer, io.LimitReader(src, maxExportMediaBytes+1))
		closeErr := src.Close()
		if err != nil {
			buildErr = err
			break
		}
		if closeErr != nil {
			buildErr = closeErr
			break
		}
	}
	if buildErr == nil {
		buildErr = zw.Close()
	} else {
		_ = zw.Close()
	}
	if buildErr != nil {
		httpx.WriteFail(w, http.StatusInternalServerError, "export_failed", "生成导出压缩包失败")
		return
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		httpx.WriteFail(w, http.StatusInternalServerError, "export_failed", "读取导出文件失败")
		return
	}
	info, err := tmp.Stat()
	if err != nil {
		httpx.WriteFail(w, http.StatusInternalServerError, "export_failed", "读取导出文件失败")
		return
	}
	downloadName := "mote-export-" + time.Now().Format("20060102-150405") + ".zip"
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", downloadName))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Mote-Export-Skipped-Encrypted", strconv.Itoa(len(skippedEncrypted)))
	http.ServeContent(w, r, downloadName, info.ModTime(), tmp)
}

// ---------------- Export helpers ----------------

func listAllPostsForExport(ctx context.Context, st *store.Store) ([]store.Post, error) {
	const pageSize = 100
	out := make([]store.Post, 0)
	for page := 1; page <= 100000; page++ {
		items, meta, err := st.ListPosts(ctx, store.ListOptions{Page: page, Limit: pageSize, WithContent: true}, false)
		if err != nil {
			return nil, err
		}
		out = append(out, items...)
		if len(items) == 0 || meta.Total == 0 || page*pageSize >= meta.Total {
			break
		}
	}
	return out, nil
}

func listAllPagesForExport(ctx context.Context, st *store.Store) ([]store.Page, error) {
	listed, err := st.ListPages(ctx, false)
	if err != nil {
		return nil, err
	}
	out := make([]store.Page, 0, len(listed))
	for _, p := range listed {
		full, err := st.GetPageByID(ctx, p.ID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				continue
			}
			return nil, err
		}
		out = append(out, *full)
	}
	return out, nil
}

func exportSlugBase(slug string, id int64) string {
	if strings.TrimSpace(slug) == "" {
		return "item-" + strconv.FormatInt(id, 10)
	}
	return store.LooseSlug(slug)
}

func uniqueExportBase(base string, used map[string]bool) string {
	name := base
	for i := 2; used[name]; i++ {
		name = base + "-" + strconv.Itoa(i)
	}
	used[name] = true
	return name
}

// parseLocalMediaRef splits an optional query/fragment from a /media/<name>
// reference and validates the resulting path.
func parseLocalMediaRef(raw string) (ref, name string, ok bool) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "/media/") {
		return "", "", false
	}
	ref = raw
	if i := strings.IndexAny(ref, "?#"); i >= 0 {
		ref = ref[:i]
	}
	name, ok = mediapath.Parse(ref)
	if !ok {
		return "", "", false
	}
	return ref, name, true
}

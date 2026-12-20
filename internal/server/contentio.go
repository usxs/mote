package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/usxs/mote/internal/contentio"
	"github.com/usxs/mote/internal/mediapath"
	"github.com/usxs/mote/internal/safehttp"
	"github.com/usxs/mote/internal/store"
	"github.com/usxs/mote/internal/textutil"
	"github.com/usxs/mote/internal/version"
)

const (
	contentExportFormat          = "mote-export"
	contentExportVersion         = 1
	contentExportGenerator       = "Mote/"
	contentWXRFormat             = "wordpress-wxr"
	contentWXRVersion            = 1
	maxExportZipBytes      int64 = 1 << 30 // 1 GiB safeguard for media payloads
	maxExportMediaBytes    int64 = 64 << 20

	maxImportUploadBytes int64 = 256 << 20
	maxWXRUploadBytes    int64 = 64 << 20
	maxImportZipEntries        = 2000
	maxImportZipEntry    int64 = 32 << 20
	maxImportZipTotal    int64 = 512 << 20
	maxImportZipRatio          = 200
	maxImportManifest    int64 = 2 << 20

	maxRemoteMediaPerItem = 20
	maxRemoteMediaTotal   = 100
	remoteMediaTimeout    = 15 * time.Second
)

// ---------------- HTTP handlers ----------------

// handleAdminExport exports posts, pages and referenced local media as a zip
// archive. Encrypted posts are skipped and reported in the manifest and in the
// X-Mote-Export-Skipped-Encrypted response header.
func (s *Server) handleAdminExport(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	ctx := r.Context()

	posts, err := listAllPostsForExport(ctx, st)
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "export_failed", "导出文章失败")
		return
	}
	pages, err := listAllPagesForExport(ctx, st)
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "export_failed", "导出页面失败")
		return
	}
	categories, err := st.ListCategories(ctx, false)
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "export_failed", "导出分类失败")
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
		dest, ok := mediapath.Resolve(s.uploads, raw)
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
		writeFail(w, http.StatusInternalServerError, "export_failed", "生成清单失败")
		return
	}

	tmpDir := strings.TrimSpace(s.configSnapshot().DataDir)
	if tmpDir != "" {
		if err := os.MkdirAll(tmpDir, 0o755); err != nil {
			tmpDir = ""
		}
	}
	tmp, err := os.CreateTemp(tmpDir, ".mote-export-*.zip")
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "export_failed", "创建导出文件失败")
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
		writeFail(w, http.StatusInternalServerError, "export_failed", "生成导出压缩包失败")
		return
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		writeFail(w, http.StatusInternalServerError, "export_failed", "读取导出文件失败")
		return
	}
	info, err := tmp.Stat()
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "export_failed", "读取导出文件失败")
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

// handleAdminImport imports a Mote export zip or a WordPress WXR file uploaded
// as multipart form field "file".
func (s *Server) handleAdminImport(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	ctx := r.Context()

	// Allow a little multipart overhead on top of the file limit.
	r.Body = http.MaxBytesReader(w, r.Body, maxImportUploadBytes+(4<<20))
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) || strings.Contains(strings.ToLower(err.Error()), "request body too large") {
			writeFail(w, http.StatusRequestEntityTooLarge, "file_too_large", "导入文件不能超过 256 MiB")
			return
		}
		writeFail(w, http.StatusBadRequest, "invalid_request", "请使用 multipart/form-data 上传文件")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeFail(w, http.StatusBadRequest, "file_required", "请选择要导入的文件")
		return
	}
	defer file.Close()
	if header.Size > maxImportUploadBytes {
		writeFail(w, http.StatusRequestEntityTooLarge, "file_too_large", "导入文件不能超过 256 MiB")
		return
	}

	explicitType := strings.ToLower(strings.TrimSpace(r.FormValue("type")))
	if explicitType == "" {
		explicitType = strings.ToLower(strings.TrimSpace(r.FormValue("kind")))
	}
	filename := strings.TrimSpace(header.Filename)
	lowerName := strings.ToLower(filename)
	wxrHint := explicitType == "wxr" || explicitType == "wordpress" || strings.Contains(explicitType, "wxr") || strings.HasSuffix(lowerName, ".xml")
	if wxrHint && header.Size > maxWXRUploadBytes {
		writeFail(w, http.StatusRequestEntityTooLarge, "file_too_large", "WXR 文件不能超过 64 MiB")
		return
	}

	tmp, err := os.CreateTemp("", "mote-import-*")
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "import_failed", "创建导入临时文件失败")
		return
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	defer tmp.Close()

	n, err := io.Copy(tmp, io.LimitReader(file, maxImportUploadBytes+1))
	if err != nil {
		writeFail(w, http.StatusBadRequest, "invalid_request", "读取上传文件失败")
		return
	}
	if n > maxImportUploadBytes {
		writeFail(w, http.StatusRequestEntityTooLarge, "file_too_large", "导入文件不能超过 256 MiB")
		return
	}
	if n == 0 {
		writeFail(w, http.StatusBadRequest, "empty_file", "导入文件为空")
		return
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		writeFail(w, http.StatusInternalServerError, "import_failed", "读取导入文件失败")
		return
	}
	head := make([]byte, 4096)
	hn, _ := io.ReadFull(tmp, head)
	head = head[:hn]

	isWXR := wxrHint || looksLikeWXR(head)
	downloadMedia := parseTruthyOption(r.FormValue("download_media"))

	if isWXR {
		if n > maxWXRUploadBytes {
			writeFail(w, http.StatusRequestEntityTooLarge, "file_too_large", "WXR 文件不能超过 64 MiB")
			return
		}
		if _, err := tmp.Seek(0, io.SeekStart); err != nil {
			writeFail(w, http.StatusInternalServerError, "import_failed", "读取导入文件失败")
			return
		}
		manifest, report, counts, ierr := s.importWXR(ctx, st, tmp, downloadMedia)
		if ierr != nil {
			writeFail(w, ierr.status, ierr.code, ierr.message)
			return
		}
		writeOK(w, contentImportResponse{Manifest: manifest, Report: report, Counts: counts}, nil)
		return
	}

	zr, err := zip.NewReader(tmp, n)
	if err != nil {
		writeFail(w, http.StatusBadRequest, "invalid_archive", "不是有效的 Mote 导出压缩包")
		return
	}
	manifest, ierr := validateImportArchive(zr)
	if ierr != nil {
		writeFail(w, ierr.status, ierr.code, ierr.message)
		return
	}
	manifest, report, counts, ierr := s.importMoteArchive(ctx, st, zr, manifest)
	if ierr != nil {
		writeFail(w, ierr.status, ierr.code, ierr.message)
		return
	}
	writeOK(w, contentImportResponse{Manifest: manifest, Report: report, Counts: counts}, nil)
}

// ---------------- Response / manifest shapes ----------------

type contentExportCounts struct {
	Posts int `json:"posts"`
	Pages int `json:"pages"`
	Media int `json:"media"`
}

type contentExportManifest struct {
	Format           string              `json:"format"`
	Version          int                 `json:"version"`
	CreatedAt        int64               `json:"created_at"`
	Generator        string              `json:"generator"`
	Counts           contentExportCounts `json:"counts"`
	SkippedEncrypted []string            `json:"skipped_encrypted"`
	Warnings         []string            `json:"warnings"`
}

type contentImportReport struct {
	Kind   string `json:"kind"`
	Slug   string `json:"slug"`
	Title  string `json:"title"`
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

type contentImportCounts struct {
	Imported      int      `json:"imported"`
	Skipped       int      `json:"skipped"`
	Failed        int      `json:"failed"`
	MediaImported int      `json:"media_imported"`
	Warnings      []string `json:"warnings"`
}

type contentImportResponse struct {
	Manifest any                   `json:"manifest"`
	Report   []contentImportReport `json:"report"`
	Counts   contentImportCounts   `json:"counts"`
}

type contentImportError struct {
	status  int
	code    string
	message string
}

func importArchiveError(detail string) *contentImportError {
	msg := "不是有效的 Mote 导出包"
	if detail != "" {
		msg += ": " + detail
	}
	return &contentImportError{status: http.StatusBadRequest, code: "invalid_archive", message: msg}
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

func looksLikeWXR(head []byte) bool {
	h := bytes.TrimSpace(bytes.TrimPrefix(head, []byte{0xEF, 0xBB, 0xBF}))
	lower := bytes.ToLower(h)
	return bytes.HasPrefix(lower, []byte("<?xml")) ||
		bytes.Contains(lower, []byte("<rss")) ||
		bytes.Contains(lower, []byte("<wxr_version"))
}

func parseTruthyOption(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func normalizeImportStatus(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), "published") {
		return "published"
	}
	return "draft"
}

// ---------------- Zip validation ----------------

func validateImportArchive(zr *zip.Reader) (map[string]any, *contentImportError) {
	if len(zr.File) == 0 {
		return nil, importArchiveError("压缩包为空")
	}
	if len(zr.File) > maxImportZipEntries {
		return nil, importArchiveError("压缩包条目数量超过上限")
	}
	seen := make(map[string]bool, len(zr.File))
	var manifestFile *zip.File
	var totalCompressed, totalUncompressed uint64
	const ratioOverflowGuard = uint64(1<<63) / maxImportZipRatio
	_ = ratioOverflowGuard

	for _, f := range zr.File {
		if err := validateZipEntryName(f.Name); err != nil {
			return nil, importArchiveError(err.Error())
		}
		if seen[f.Name] {
			return nil, importArchiveError("压缩包包含重复条目")
		}
		seen[f.Name] = true
		if f.Flags&0x1 != 0 {
			return nil, importArchiveError("不支持加密的压缩包条目")
		}
		mode := f.Mode()
		isDir := strings.HasSuffix(f.Name, "/")
		if isDir {
			if mode&os.ModeSymlink != 0 || (mode&os.ModeType != 0 && !mode.IsDir()) {
				return nil, importArchiveError("压缩包包含不支持的目录条目类型")
			}
		} else {
			if mode&os.ModeSymlink != 0 || !mode.IsRegular() {
				return nil, importArchiveError("压缩包包含不支持的条目类型")
			}
		}
		if f.UncompressedSize64 > uint64(maxImportZipEntry) {
			return nil, importArchiveError("压缩包单个条目过大")
		}
		totalCompressed += f.CompressedSize64
		totalUncompressed += f.UncompressedSize64
		if totalUncompressed > uint64(maxImportZipTotal) {
			return nil, importArchiveError("压缩包解压后体积过大")
		}
		if f.UncompressedSize64 > 1<<20 {
			if f.CompressedSize64 == 0 {
				return nil, importArchiveError("压缩包压缩比异常")
			}
			if f.CompressedSize64 <= ratioOverflowGuard && f.UncompressedSize64 > f.CompressedSize64*uint64(maxImportZipRatio) {
				return nil, importArchiveError("压缩包压缩比异常")
			}
		}
		if f.Name == "manifest.json" {
			manifestFile = f
		}
	}
	if totalUncompressed > 0 {
		if totalCompressed == 0 {
			return nil, importArchiveError("压缩包压缩比异常")
		}
		if totalCompressed <= ratioOverflowGuard && totalUncompressed > totalCompressed*uint64(maxImportZipRatio) {
			return nil, importArchiveError("压缩包压缩比异常")
		}
	}
	if manifestFile == nil {
		return nil, importArchiveError("缺少 manifest.json")
	}
	data, err := readZipEntry(manifestFile, maxImportManifest)
	if err != nil {
		return nil, importArchiveError("无法读取 manifest.json")
	}
	var header struct {
		Format  string `json:"format"`
		Version int    `json:"version"`
	}
	if err := json.Unmarshal(data, &header); err != nil {
		return nil, importArchiveError("manifest.json 格式错误")
	}
	if header.Format != contentExportFormat {
		return nil, importArchiveError("manifest.json format 不正确")
	}
	if header.Version != contentExportVersion {
		return nil, importArchiveError("不支持的 manifest.json version")
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, importArchiveError("manifest.json 格式错误")
	}
	if doc == nil {
		doc = map[string]any{}
	}
	return doc, nil
}

func validateZipEntryName(name string) error {
	if name == "" {
		return errors.New("压缩包条目名称为空")
	}
	if strings.ContainsAny(name, "\x00\\") {
		return errors.New("压缩包条目名称包含非法字符")
	}
	if strings.HasPrefix(name, "/") || filepath.IsAbs(name) || (len(name) >= 2 && name[1] == ':') {
		return errors.New("压缩包条目使用绝对路径")
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return errors.New("压缩包条目名称包含控制字符")
		}
	}
	trimmed := strings.TrimSuffix(name, "/")
	if trimmed == "" {
		return errors.New("压缩包条目名称无效")
	}
	for _, part := range strings.Split(trimmed, "/") {
		if part == "" || part == "." || part == ".." {
			return errors.New("压缩包条目包含路径穿越")
		}
	}
	return nil
}

func readZipEntry(f *zip.File, limit int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("压缩包条目超过大小限制")
	}
	return data, nil
}

// ---------------- Shared import state ----------------

type contentImporter struct {
	s            *Server
	st           *store.Store
	ctx          context.Context
	report       []contentImportReport
	counts       contentImportCounts
	warnSeen     map[string]bool
	categories   []*store.Category
	categoryByID map[string]*store.Category
	tagCache     map[string]*store.Tag
	group        *store.MediaGroup

	remoteDownloads int
}

func newContentImporter(ctx context.Context, s *Server, st *store.Store) (*contentImporter, error) {
	categories, err := st.ListCategories(ctx, false)
	if err != nil {
		return nil, err
	}
	tags, err := st.ListTags(ctx, false)
	if err != nil {
		return nil, err
	}
	im := &contentImporter{
		s:            s,
		st:           st,
		ctx:          ctx,
		report:       make([]contentImportReport, 0),
		counts:       contentImportCounts{Warnings: make([]string, 0)},
		warnSeen:     make(map[string]bool),
		categories:   make([]*store.Category, 0, len(categories)),
		categoryByID: make(map[string]*store.Category),
		tagCache:     make(map[string]*store.Tag),
	}
	for i := range categories {
		c := categories[i]
		cp := &c
		im.categories = append(im.categories, cp)
		im.categoryByID[strings.ToLower(strings.TrimSpace(cp.Name))] = cp
		im.categoryByID[strings.ToLower(strings.TrimSpace(cp.Slug))] = cp
	}
	for i := range tags {
		t := tags[i]
		cp := &t
		im.tagCache[strings.ToLower(strings.TrimSpace(cp.Name))] = cp
		im.tagCache[strings.ToLower(strings.TrimSpace(cp.Slug))] = cp
	}
	return im, nil
}

func (im *contentImporter) addItem(kind, slug, title, status, reason string) {
	im.report = append(im.report, contentImportReport{
		Kind:   kind,
		Slug:   slug,
		Title:  title,
		Status: status,
		Reason: reason,
	})
	switch status {
	case "imported":
		im.counts.Imported++
	case "skipped":
		im.counts.Skipped++
	case "failed":
		im.counts.Failed++
	}
}

func (im *contentImporter) warnf(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if im.warnSeen[msg] {
		return
	}
	im.warnSeen[msg] = true
	im.counts.Warnings = append(im.counts.Warnings, msg)
}

func (im *contentImporter) defaultGroup() (*store.MediaGroup, error) {
	if im.group != nil {
		return im.group, nil
	}
	group, err := im.st.DefaultMediaGroup(im.ctx)
	if err != nil {
		return nil, err
	}
	im.group = group
	return group, nil
}

// importPreparedMedia stores an already validated image upload and records it
// in the default media group.
func (im *contentImporter) importPreparedMedia(data []byte, filename, mime, ext string) (string, error) {
	if int64(len(data)) > im.s.mediaUploadLimit() {
		return "", errors.New("文件超过媒体大小限制")
	}
	media, err := im.s.processMediaUpload(bytes.NewReader(data), filename, mime, ext)
	if err != nil {
		return "", err
	}
	group, err := im.defaultGroup()
	if err != nil {
		im.s.removeMediaFiles(media)
		return "", err
	}
	media.GroupID = group.ID
	media.GroupUUID = group.UUID
	if err := im.st.CreateMedia(im.ctx, media); err != nil {
		im.s.removeMediaFiles(media)
		return "", err
	}
	im.counts.MediaImported++
	return media.Path, nil
}

func (im *contentImporter) resolveCategory(raw string) (*store.Category, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return nil, nil
	}
	if c := im.categoryByID[strings.ToLower(name)]; c != nil {
		return c, nil
	}
	baseSlug := store.LooseSlug(name)
	if c := im.categoryByID[strings.ToLower(baseSlug)]; c != nil {
		return c, nil
	}
	created, err := im.st.CreateCategory(im.ctx, name, baseSlug, "", 0)
	if err != nil {
		return nil, err
	}
	cp := *created
	im.categories = append(im.categories, &cp)
	im.categoryByID[strings.ToLower(strings.TrimSpace(cp.Name))] = &cp
	im.categoryByID[strings.ToLower(strings.TrimSpace(cp.Slug))] = &cp
	im.categoryByID[strings.ToLower(name)] = &cp
	im.categoryByID[strings.ToLower(baseSlug)] = &cp
	return &cp, nil
}

func (im *contentImporter) resolveTags(rawNames []string) ([]string, error) {
	out := make([]string, 0, 12)
	seenInput := make(map[string]bool)
	seenResolved := make(map[string]bool)
	for _, raw := range rawNames {
		name := strings.TrimSpace(raw)
		name = strings.TrimPrefix(name, "#")
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		name = textutil.TruncateRunes(name, 40)
		key := strings.ToLower(name)
		if seenInput[key] {
			continue
		}
		seenInput[key] = true
		display := name
		tag := im.tagCache[key]
		if tag == nil {
			tag = im.tagCache[strings.ToLower(store.LooseSlug(name))]
		}
		if tag != nil {
			display = tag.Name
		}
		// Tags are created by CreatePost (syncPostTagsTx) keyed by slug; dedupe
		// on the same slug here so a single post never inserts a tag twice.
		resolvedKey := strings.ToLower(store.LooseSlug(display))
		if seenResolved[resolvedKey] {
			continue
		}
		seenResolved[resolvedKey] = true
		out = append(out, display)
		if len(out) >= 12 {
			break
		}
	}
	return out, nil
}

// ---------------- Mote export zip import ----------------

func (s *Server) importMoteArchive(ctx context.Context, st *store.Store, zr *zip.Reader, manifest map[string]any) (map[string]any, []contentImportReport, contentImportCounts, *contentImportError) {
	im, err := newContentImporter(ctx, s, st)
	if err != nil {
		return nil, nil, contentImportCounts{}, &contentImportError{status: http.StatusInternalServerError, code: "import_failed", message: "初始化导入失败"}
	}

	type markdownEntry struct {
		kind      string
		entrySlug string
		file      *zip.File
	}
	postEntries := make([]markdownEntry, 0)
	pageEntries := make([]markdownEntry, 0)
	mediaFiles := make(map[string]*zip.File)
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/") {
			continue
		}
		switch {
		case strings.HasPrefix(f.Name, "posts/"):
			rest := strings.TrimPrefix(f.Name, "posts/")
			if !strings.Contains(rest, "/") && strings.HasSuffix(rest, ".md") {
				postEntries = append(postEntries, markdownEntry{
					kind:      "post",
					entrySlug: strings.TrimSuffix(rest, ".md"),
					file:      f,
				})
			}
		case strings.HasPrefix(f.Name, "pages/"):
			rest := strings.TrimPrefix(f.Name, "pages/")
			if !strings.Contains(rest, "/") && strings.HasSuffix(rest, ".md") {
				pageEntries = append(pageEntries, markdownEntry{
					kind:      "page",
					entrySlug: strings.TrimSuffix(rest, ".md"),
					file:      f,
				})
			}
		case strings.HasPrefix(f.Name, "media/"):
			rest := strings.TrimPrefix(f.Name, "media/")
			if strings.Contains(rest, "/") {
				continue
			}
			if _, ok := mediapath.Parse("/media/" + rest); !ok {
				continue
			}
			mediaFiles[rest] = f
		}
	}
	sort.Slice(postEntries, func(i, j int) bool { return postEntries[i].file.Name < postEntries[j].file.Name })
	sort.Slice(pageEntries, func(i, j int) bool { return pageEntries[i].file.Name < pageEntries[j].file.Name })

	mediaCache := make(map[string]string)
	mediaFailed := make(map[string]string)
	resolveZipMedia := func(rawRef string) (string, bool) {
		name, ok := mediapath.Parse(rawRef)
		if !ok {
			im.warnf("媒体 %s 未导入: 引用无效", rawRef)
			return "", false
		}
		if p, ok := mediaCache[name]; ok {
			return p, true
		}
		if reason, bad := mediaFailed[name]; bad {
			im.warnf("媒体 %s 未导入: %s", rawRef, reason)
			return "", false
		}
		zf := mediaFiles[name]
		if zf == nil {
			mediaFailed[name] = "导出包中缺少该文件"
			im.warnf("媒体 %s 未导入: %s", rawRef, mediaFailed[name])
			return "", false
		}
		data, err := readZipEntry(zf, maxImportZipEntry)
		if err != nil {
			mediaFailed[name] = "读取失败"
			im.warnf("媒体 %s 未导入: %s", rawRef, mediaFailed[name])
			return "", false
		}
		mime, ext, ok := imageTypeForData(name, data)
		if !ok {
			mediaFailed[name] = "不支持的图片格式"
			im.warnf("媒体 %s 未导入: %s", rawRef, mediaFailed[name])
			return "", false
		}
		newPath, err := im.importPreparedMedia(data, successFilename(name), mime, ext)
		if err != nil {
			mediaFailed[name] = err.Error()
			im.warnf("媒体 %s 未导入: %s", rawRef, mediaFailed[name])
			return "", false
		}
		mediaCache[name] = newPath
		return newPath, true
	}

	processEntry := func(e markdownEntry) {
		data, err := readZipEntry(e.file, maxImportZipEntry)
		if err != nil {
			im.addItem(e.kind, e.entrySlug, "", "failed", "无法读取 Markdown 文件")
			return
		}
		meta, body, err := contentio.ParseExportMarkdown(data)
		if err != nil {
			im.addItem(e.kind, e.entrySlug, "", "failed", "Markdown 元数据解析失败")
			return
		}
		rawSlug := strings.TrimSpace(meta.Slug)
		if rawSlug == "" {
			rawSlug = strings.TrimSpace(e.entrySlug)
		}
		slug := store.LooseSlug(rawSlug)
		title := strings.TrimSpace(meta.Title)
		if meta.Encrypted {
			im.addItem(e.kind, slug, title, "skipped", "encrypted")
			return
		}
		if title == "" {
			im.addItem(e.kind, slug, title, "failed", "缺少标题")
			return
		}
		taken, err := st.SlugTaken(ctx, e.kind, slug)
		if err != nil {
			im.addItem(e.kind, slug, title, "failed", "无法检查 slug")
			return
		}
		if taken {
			im.addItem(e.kind, slug, title, "skipped", "slug_exists")
			return
		}

		refs := contentio.ExtractMediaRefs(body)
		coverRef := ""
		if e.kind == "post" {
			if ref, _, ok := parseLocalMediaRef(meta.Cover); ok {
				coverRef = ref
				found := false
				for _, existing := range refs {
					if existing == coverRef {
						found = true
						break
					}
				}
				if !found {
					refs = append(refs, coverRef)
				}
			}
		}
		for _, ref := range refs {
			newPath, ok := resolveZipMedia(ref)
			if !ok || newPath == ref {
				continue
			}
			body = strings.ReplaceAll(body, ref, newPath)
			if coverRef != "" && ref == coverRef {
				meta.Cover = strings.ReplaceAll(meta.Cover, ref, newPath)
			}
		}

		if e.kind == "page" {
			page, err := st.CreatePage(ctx, store.PageInput{
				Slug:    slug,
				Title:   title,
				Content: body,
				Status:  normalizeImportStatus(meta.Status),
				Pinned:  meta.Pinned,
				Hidden:  meta.Hidden,
			})
			if err != nil {
				im.addItem(e.kind, slug, title, "failed", "创建页面失败")
				return
			}
			im.addItem(e.kind, page.Slug, page.Title, "imported", "")
			return
		}

		var categoryID *int64
		if strings.TrimSpace(meta.Category) != "" {
			cat, err := im.resolveCategory(meta.Category)
			if err != nil {
				im.addItem(e.kind, slug, title, "failed", "创建分类失败")
				return
			}
			if cat != nil {
				id := cat.ID
				categoryID = &id
			}
		}
		tags, err := im.resolveTags(meta.Tags)
		if err != nil {
			im.addItem(e.kind, slug, title, "failed", "创建标签失败")
			return
		}
		allowComments := meta.AllowComments
		post, err := st.CreatePost(ctx, store.PostInput{
			Slug:          slug,
			Title:         title,
			Excerpt:       meta.Excerpt,
			Content:       body,
			Cover:         strings.TrimSpace(meta.Cover),
			CategoryID:    categoryID,
			Tags:          tags,
			Status:        normalizeImportStatus(meta.Status),
			Pinned:        meta.Pinned,
			AllowComments: &allowComments,
			Hidden:        meta.Hidden,
			Encrypted:     false,
			PublishedAt:   meta.PublishedAt,
		})
		if err != nil {
			im.addItem(e.kind, slug, title, "failed", "创建文章失败")
			return
		}
		im.addItem(e.kind, post.Slug, post.Title, "imported", "")
	}

	for _, e := range postEntries {
		processEntry(e)
	}
	for _, e := range pageEntries {
		processEntry(e)
	}
	return manifest, im.report, im.counts, nil
}

func successFilename(name string) string {
	filename := safeFilename(name)
	if filename == "" {
		return "media"
	}
	return filename
}

// ---------------- WordPress WXR import ----------------

func (s *Server) importWXR(ctx context.Context, st *store.Store, r io.Reader, downloadMedia bool) (any, []contentImportReport, contentImportCounts, *contentImportError) {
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
	limit := im.s.mediaUploadLimit()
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

var contentMediaMimeByExt = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".gif":  "image/gif",
	".webp": "image/webp",
	".avif": "image/avif",
}

// imageTypeForData chooses mime and extension preferring the filename
// extension, falling back to content sniffing for extensionless URLs.
func imageTypeForData(name string, data []byte) (string, string, bool) {
	ext := strings.ToLower(filepath.Ext(name))
	if mime, ok := contentMediaMimeByExt[ext]; ok {
		return mime, ext, true
	}
	detected := http.DetectContentType(data)
	if i := strings.IndexByte(detected, ';'); i >= 0 {
		detected = strings.TrimSpace(detected[:i])
	}
	switch strings.ToLower(detected) {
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

// Command import-legacy migrates the archived StarSpace (Node) content into a
// Mote SQLite database: articles, musings and images.
package main

import (
	"context"
	"flag"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "golang.org/x/image/webp"

	"github.com/usxs/mote/internal/markdown"
	"github.com/usxs/mote/internal/store"
)

const cstOffset = 8 * 3600

var legacyURLPrefixes = []string{
	"https://api.starspace.cc/img/",
	"http://api.starspace.cc/img/",
}

var imageMarkdown = regexp.MustCompile(`!\[[^\]]*\]\((https?://[^)\s]+)\)`)

type legacyDoc struct {
	meta map[string]string
	body string
}

func main() {
	src := flag.String("src", "", "extracted backup directory (contains backend/)")
	dbPath := flag.String("db", "", "path to mote.db")
	uploads := flag.String("uploads", "", "path to uploads directory")
	dry := flag.Bool("dry", false, "parse only, do not write")
	flag.Parse()
	if *src == "" || *dbPath == "" || *uploads == "" {
		fmt.Fprintln(os.Stderr, "usage: import-legacy -src DIR -db FILE -uploads DIR [-dry]")
		os.Exit(2)
	}
	if err := run(*src, *dbPath, *uploads, *dry); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(src, dbPath, uploads string, dry bool) error {
	backend := filepath.Clean(src)
	if filepath.Base(backend) != "backend" {
		if _, err := os.Stat(filepath.Join(backend, "backend")); err == nil {
			backend = filepath.Join(backend, "backend")
		}
	}
	if _, err := os.Stat(filepath.Join(backend, "article")); err != nil {
		return fmt.Errorf("legacy backend not found under %s", backend)
	}
	ctx := context.Background()
	st, err := store.Open(store.Options{
		Driver:         "sqlite",
		DSN:            dbPath,
		DataDir:        filepath.Dir(dbPath),
		RenderMarkdown: markdown.Render,
	})
	if err != nil {
		return fmt.Errorf("open mote db: %w", err)
	}
	defer st.Close()
	if dry {
		fmt.Println("[dry] opened", dbPath)
	}
	if err := os.MkdirAll(uploads, 0o755); err != nil {
		return err
	}

	mediaMap, mediaCount, err := importImages(ctx, st, backend, uploads, dry)
	if err != nil {
		return err
	}
	fmt.Printf("images: %d mapped\n", mediaCount)

	posts, err := importArticles(ctx, st, backend, mediaMap, dry)
	if err != nil {
		return err
	}
	fmt.Printf("articles: %d imported\n", posts)

	moments, err := importMusings(ctx, st, backend, mediaMap, dry)
	if err != nil {
		return err
	}
	fmt.Printf("musings: %d imported\n", moments)

	if !dry {
		if err := st.RebuildSearch(ctx); err != nil {
			fmt.Println("search rebuild failed:", err)
		}
	}
	return nil
}

func importImages(ctx context.Context, st *store.Store, backend, uploads string, dry bool) (map[string]string, int, error) {
	root := filepath.Join(backend, "img")
	mapping := map[string]string{}
	var files []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	sort.Strings(files)
	for _, path := range files {
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		datePart := strings.SplitN(rel, "/", 2)[0]
		name := "legacy-" + strings.ReplaceAll(rel, "/", "-")
		newPath := "/media/" + name
		for _, prefix := range legacyURLPrefixes {
			mapping[prefix+rel] = newPath
		}
		info, err := os.Stat(path)
		if err != nil {
			return nil, 0, err
		}
		var existingID int64
		_ = st.DB().QueryRowContext(ctx, `SELECT id FROM media WHERE path = ?`, newPath).Scan(&existingID)
		if existingID != 0 {
			fmt.Printf("  media exists: %s\n", newPath)
			continue
		}
		width, height := imageSize(path)
		created := legacyDay(datePart)
		if dry {
			fmt.Printf("  [dry] media %s -> %s (%d bytes %dx%d)\n", rel, newPath, info.Size(), width, height)
			continue
		}
		if err := copyFile(path, filepath.Join(uploads, name)); err != nil {
			return nil, 0, err
		}
		m := &store.Media{
			Path:      newPath,
			Filename:  filepath.Base(rel),
			MIME:      mimeFor(filepath.Ext(path)),
			Size:      info.Size(),
			Width:     width,
			Height:    height,
			CreatedAt: created,
		}
		if err := st.CreateMedia(ctx, m); err != nil {
			return nil, 0, err
		}
		if _, err := st.DB().ExecContext(ctx, `UPDATE media SET created_at = ? WHERE id = ?`, created, m.ID); err != nil {
			return nil, 0, err
		}
		fmt.Printf("  media %s -> %s\n", rel, newPath)
	}
	return mapping, len(files), nil
}

func importArticles(ctx context.Context, st *store.Store, backend string, mediaMap map[string]string, dry bool) (int, error) {
	root := filepath.Join(backend, "article")
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dir := entry.Name()
		file := filepath.Join(root, dir, dir+".md")
		raw, err := os.ReadFile(file)
		if err != nil {
			return count, err
		}
		doc := parseDoc(string(raw))
		title := strings.TrimSpace(doc.meta["title"])
		if title == "" {
			title = dir
		}
		slug := store.LooseSlug(dir)
		if slug == "" {
			slug = store.LooseSlug(title)
		}
		published := parseLegacyTime(doc.meta["date"], 0)
		updated := published
		if ms := parseMillis(doc.meta["mtime"]); ms > 0 {
			updated = time.UnixMilli(ms).In(time.FixedZone("CST", cstOffset)).Unix()
		}
		content := replaceMediaURLs(doc.body, mediaMap)
		var existing int64
		_ = st.DB().QueryRowContext(ctx, `SELECT id FROM posts WHERE slug = ?`, slug).Scan(&existing)
		if existing != 0 {
			fmt.Printf("  post exists: %s\n", slug)
			continue
		}
		if dry {
			fmt.Printf("  [dry] post %s (%s, %s, %d bytes)\n", title, slug, doc.meta["date"], len(content))
			count++
			continue
		}
		post, err := st.CreatePost(ctx, store.PostInput{
			Slug:        slug,
			Title:       title,
			Content:     content,
			Status:      "published",
			Tags:        splitTags(doc.meta["tags"]),
			PublishedAt: published,
		})
		if err != nil {
			return count, fmt.Errorf("create post %s: %w", title, err)
		}
		if _, err := st.DB().ExecContext(ctx, `UPDATE posts SET created_at = ?, updated_at = ?, published_at = ? WHERE id = ?`, published, updated, published, post.ID); err != nil {
			return count, err
		}
		fmt.Printf("  post %s -> /post/%s\n", title, slug)
		count++
	}
	return count, nil
}

func importMusings(ctx context.Context, st *store.Store, backend string, mediaMap map[string]string, dry bool) (int, error) {
	root := filepath.Join(backend, "Musings")
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, entry.Name()))
		if err != nil {
			return count, err
		}
		doc := parseDoc(string(raw))
		created := parseLegacyTime(doc.meta["date"], parseMillis(doc.meta["mtime"]))
		updated := created
		if ms := parseMillis(doc.meta["mtime"]); ms > 0 {
			updated = time.UnixMilli(ms).In(time.FixedZone("CST", cstOffset)).Unix()
		}
		content, images := extractMomentImages(doc.body, mediaMap)
		content = replaceMediaURLs(content, mediaMap)
		content = strings.TrimSpace(content)
		var existing int64
		_ = st.DB().QueryRowContext(ctx, `SELECT id FROM moments WHERE created_at = ? AND content = ?`, created, content).Scan(&existing)
		if existing != 0 {
			fmt.Printf("  moment exists: %s\n", entry.Name())
			continue
		}
		if dry {
			fmt.Printf("  [dry] moment %s (%d images) %q\n", entry.Name(), len(images), content)
			count++
			continue
		}
		moment, err := st.CreateMoment(ctx, store.MomentInput{Content: content, Images: images, Status: "published"})
		if err != nil {
			return count, fmt.Errorf("create moment %s: %w", entry.Name(), err)
		}
		if _, err := st.DB().ExecContext(ctx, `UPDATE moments SET created_at = ?, updated_at = ? WHERE id = ?`, created, updated, moment.ID); err != nil {
			return count, err
		}
		fmt.Printf("  moment %s -> %d image(s)\n", entry.Name(), len(images))
		count++
	}
	return count, nil
}

func parseDoc(raw string) legacyDoc {
	doc := legacyDoc{meta: map[string]string{}, body: strings.TrimSpace(raw)}
	if !strings.HasPrefix(raw, "---") {
		return doc
	}
	rest := strings.TrimPrefix(raw, "---")
	rest = strings.TrimPrefix(rest, "\r\n")
	rest = strings.TrimPrefix(rest, "\n")
	idx := strings.Index(rest, "\n---")
	if idx < 0 {
		return doc
	}
	header := rest[:idx]
	doc.body = strings.TrimSpace(rest[idx+4:])
	for _, line := range strings.Split(header, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		doc.meta[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	return doc
}

func extractMomentImages(body string, mediaMap map[string]string) (string, []string) {
	var images []string
	content := imageMarkdown.ReplaceAllStringFunc(body, func(match string) string {
		sub := imageMarkdown.FindStringSubmatch(match)
		if len(sub) < 2 {
			return ""
		}
		url := sub[1]
		if mapped, ok := mediaMap[url]; ok {
			url = mapped
		}
		images = append(images, url)
		return ""
	})
	content = strings.ReplaceAll(content, "\r\n", "\n")
	for strings.Contains(content, "\n\n\n") {
		content = strings.ReplaceAll(content, "\n\n\n", "\n\n")
	}
	return strings.TrimSpace(content), images
}

func replaceMediaURLs(content string, mediaMap map[string]string) string {
	for oldURL, newURL := range mediaMap {
		content = strings.ReplaceAll(content, oldURL, newURL)
	}
	return content
}

func splitTags(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == '，' || r == ' ' })
	out := make([]string, 0, len(fields))
	for _, item := range fields {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

func parseLegacyTime(value string, fallbackMillis int64) int64 {
	value = strings.TrimSpace(value)
	loc := time.FixedZone("CST", cstOffset)
	for _, layout := range []string{"2006-01-02 15:04", "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, value, loc); err == nil {
			return t.Unix()
		}
	}
	if fallbackMillis > 0 {
		return time.UnixMilli(fallbackMillis).In(loc).Unix()
	}
	return time.Now().Unix()
}

func parseMillis(value string) int64 {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0
	}
	if n < 1_000_000_000_000 {
		n *= 1000
	}
	return n
}

func legacyDay(date string) int64 {
	if t, err := time.ParseInLocation("2006-01-02", date, time.FixedZone("CST", cstOffset)); err == nil {
		return t.Unix()
	}
	return time.Now().Unix()
}

func imageSize(path string) (int, int) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}

func mimeFor(ext string) string {
	switch strings.ToLower(ext) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".avif":
		return "image/avif"
	case ".pdf":
		return "application/pdf"
	default:
		return "application/octet-stream"
	}
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

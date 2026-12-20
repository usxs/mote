package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/usxs/mote/internal/markdown"
	"github.com/usxs/mote/internal/secure"
	"github.com/usxs/mote/internal/textutil"
)

// ErrPasswordRequired is returned when an encrypted post is saved without a
// password and no existing ciphertext can be preserved.
var ErrPasswordRequired = errors.New("encryption password required")

// ErrWrongPassword is returned when a post cannot be decrypted.
var ErrWrongPassword = secure.ErrWrongPassword

// NormalizePage clamps page/limit to sane values.
func NormalizePage(page, limit int) (int, int) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}
	return page, limit
}

// PageCount computes total pages.
func PageCount(total, limit int) int {
	if total <= 0 || limit <= 0 {
		return 0
	}
	return (total + limit - 1) / limit
}

// LooseSlug keeps Unicode letters (so Chinese tags and categories get readable
// URL values) and normalizes whitespace to hyphens.
func LooseSlug(input string) string {
	input = strings.TrimSpace(strings.ToLower(input))
	var b strings.Builder
	lastDash := false
	for _, r := range input {
		ok := unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '.' || r == '_'
		if ok {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
		if b.Len() > 240 {
			break
		}
	}
	out := strings.Trim(b.String(), "-._")
	if out == "" {
		return "item"
	}
	return out
}

func randomSuffix(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(buf)
}

func normalizeStatus(status string, allowed ...string) string {
	status = strings.ToLower(strings.TrimSpace(status))
	for _, a := range allowed {
		if status == a {
			return status
		}
	}
	return allowed[0]
}

func normalizeTagNames(names []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(names))
	for _, name := range names {
		name = strings.TrimSpace(name)
		name = strings.TrimPrefix(name, "#")
		if name == "" {
			continue
		}
		name = textutil.TruncateRunes(name, 40)
		key := strings.ToLower(name)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, name)
		if len(out) >= 12 {
			break
		}
	}
	return out
}

func (s *Store) slugExists(ctx context.Context, table, slug string, excludeID int64) (bool, error) {
	var n int
	q := fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE slug = ? AND id <> ?`, table)
	if err := s.db.QueryRowContext(ctx, q, slug, excludeID).Scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *Store) uniqueSlug(ctx context.Context, table, base string, excludeID int64) (string, error) {
	base = strings.Trim(base, "-_.")
	if len([]rune(base)) > 80 {
		base = string([]rune(base)[:80])
	}
	if base == "" {
		base = "item"
	}
	candidate := base
	for i := 2; i < 200; i++ {
		exists, err := s.slugExists(ctx, table, candidate, excludeID)
		if err != nil {
			return "", err
		}
		if !exists {
			return candidate, nil
		}
		candidate = base + "-" + strconv.Itoa(i)
	}
	return base + "-" + randomSuffix(4), nil
}

// ---------------- Posts ----------------

// Decrypt returns the plaintext body of an encrypted post. Unencrypted posts
// simply return their stored content.
func (p *Post) Decrypt(password string) (string, error) {
	if p == nil || !p.Encrypted {
		if p == nil {
			return "", ErrNotFound
		}
		return p.Content, nil
	}
	return secure.Decrypt(secure.Payload{Salt: p.EncSalt, IV: p.EncIV, Tag: p.EncTag, Data: p.EncData}, password)
}

func postSelectFields(withContent bool) string {
	content := "'' AS content, '' AS content_html,"
	if withContent {
		content = "p.content, p.content_html,"
	}
	return `p.id, p.slug, p.title, p.excerpt, ` + content + `
		p.cover, p.category_id, p.status, p.pinned, p.allow_comments, p.hidden,
		p.encrypted, p.enc_hint, p.enc_salt, p.enc_iv, p.enc_tag, p.enc_data, p.views,
		p.published_at, p.created_at, p.updated_at, p.deleted_at,
		c.id, c.name, c.slug, c.description, c.sort, c.created_at, c.updated_at`
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanPost(sc rowScanner, withContent bool) (*Post, error) {
	var (
		p                                Post
		catID, cID                       sql.NullInt64
		catName, catSlug, catDescription sql.NullString
		catSort, catCreated, catUpdated  sql.NullInt64
	)
	dest := []any{
		&p.ID, &p.Slug, &p.Title, &p.Excerpt, &p.Content, &p.ContentHTML,
		&p.Cover, &catID, &p.Status, &p.Pinned, &p.AllowComments, &p.Hidden,
		&p.Encrypted, &p.EncHint, &p.EncSalt, &p.EncIV, &p.EncTag, &p.EncData, &p.Views,
		&p.PublishedAt, &p.CreatedAt, &p.UpdatedAt, &p.DeletedAt,
		&cID, &catName, &catSlug, &catDescription, &catSort, &catCreated, &catUpdated,
	}
	if err := sc.Scan(dest...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if catID.Valid {
		id := catID.Int64
		p.CategoryID = &id
	}
	if cID.Valid {
		p.Category = &Category{
			ID:          cID.Int64,
			Name:        catName.String,
			Slug:        catSlug.String,
			Description: catDescription.String,
			Sort:        int(catSort.Int64),
			CreatedAt:   catCreated.Int64,
			UpdatedAt:   catUpdated.Int64,
		}
	}
	p.Tags = []Tag{}
	p.Locked = p.Encrypted
	if withContent && p.ContentHTML != "" {
		p.ReadingMinutes = textutil.ReadingMinutes(p.ContentHTML)
	} else if p.Excerpt != "" {
		p.ReadingMinutes = textutil.ReadingMinutes(p.Excerpt)
	}
	return &p, nil
}

// ListPosts returns posts for the public site or the admin dashboard.
func (s *Store) ListPosts(ctx context.Context, opt ListOptions, public bool) ([]Post, PageMeta, error) {
	page, limit := NormalizePage(opt.Page, opt.Limit)
	clauses := []string{"1=1"}
	args := []any{}
	if opt.DeletedOnly {
		clauses = append(clauses, "p.deleted_at > 0")
	} else {
		clauses = append(clauses, "p.deleted_at = 0")
	}
	if public {
		clauses = append(clauses, "p.status = 'published'", "p.published_at <= ?", "p.hidden = 0")
		args = append(args, time.Now().Unix())
	} else if opt.Status == "published" || opt.Status == "draft" {
		clauses = append(clauses, "p.status = ?")
		args = append(args, opt.Status)
	}
	if opt.Category != "" {
		clauses = append(clauses, "p.category_id = (SELECT id FROM categories WHERE slug = ?)")
		args = append(args, opt.Category)
	}
	if opt.Tag != "" {
		clauses = append(clauses, `EXISTS (
			SELECT 1 FROM post_tags pt JOIN tags t ON t.id = pt.tag_id
			WHERE pt.post_id = p.id AND t.slug = ?)`)
		args = append(args, opt.Tag)
	}
	for _, tagSlug := range opt.Tags {
		if tagSlug == "" {
			continue
		}
		clauses = append(clauses, `EXISTS (
			SELECT 1 FROM post_tags pt JOIN tags t ON t.id = pt.tag_id
			WHERE pt.post_id = p.id AND t.slug = ?)`)
		args = append(args, tagSlug)
	}
	if opt.Topic != "" {
		clauses = append(clauses, `EXISTS (
			SELECT 1 FROM post_topics pt JOIN topics t ON t.id = pt.topic_id
			WHERE pt.post_id = p.id AND t.slug = ?)`)
		args = append(args, opt.Topic)
	}
	if q := strings.TrimSpace(opt.Query); q != "" {
		like := "%" + strings.ToLower(q) + "%"
		clauses = append(clauses, "(LOWER(p.title) LIKE ? OR LOWER(p.excerpt) LIKE ? OR LOWER(p.content) LIKE ?)")
		args = append(args, like, like, like)
	}
	where := strings.Join(clauses, " AND ")

	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM posts p WHERE `+where, args...).Scan(&total); err != nil {
		return nil, PageMeta{}, err
	}

	orderBy := "p.pinned DESC, p.published_at DESC, p.id DESC"
	if !public {
		// 后台按更新时间排序，让刚编辑过的草稿（published_at=0）也能出现在第一页。
		orderBy = "p.pinned DESC, p.updated_at DESC, p.id DESC"
		if opt.DeletedOnly {
			orderBy = "p.deleted_at DESC, p.id DESC"
		}
	} else if !opt.DeletedOnly {
		orderBy = "p.pinned DESC, p.published_at DESC, p.id DESC"
	}
	query := `SELECT ` + postSelectFields(opt.WithContent) + `
		FROM posts p LEFT JOIN categories c ON c.id = p.category_id
		WHERE ` + where + `
		ORDER BY ` + orderBy + `
		LIMIT ? OFFSET ?`
	args = append(args, limit, (page-1)*limit)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, PageMeta{}, err
	}
	defer rows.Close()
	var posts []Post
	for rows.Next() {
		p, err := scanPost(rows, opt.WithContent)
		if err != nil {
			return nil, PageMeta{}, err
		}
		posts = append(posts, *p)
	}
	if err := rows.Err(); err != nil {
		return nil, PageMeta{}, err
	}
	if err := s.attachTags(ctx, posts); err != nil {
		return nil, PageMeta{}, err
	}
	if err := s.attachTopics(ctx, posts); err != nil {
		return nil, PageMeta{}, err
	}
	if !public {
		if err := s.attachRelatedIDs(ctx, posts); err != nil {
			return nil, PageMeta{}, err
		}
	}
	return posts, PageMeta{Page: page, Limit: limit, Total: total, TotalPages: PageCount(total, limit)}, nil
}

func (s *Store) attachTags(ctx context.Context, posts []Post) error {
	if len(posts) == 0 {
		return nil
	}
	ids := make([]string, 0, len(posts))
	index := make(map[int64]int, len(posts))
	for i := range posts {
		posts[i].Tags = []Tag{}
		ids = append(ids, strconv.FormatInt(posts[i].ID, 10))
		index[posts[i].ID] = i
	}
	query := `SELECT pt.post_id, t.id, t.name, t.slug
		FROM post_tags pt JOIN tags t ON t.id = pt.tag_id
		WHERE pt.post_id IN (` + strings.Join(ids, ",") + `) ORDER BY t.name`
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var postID int64
		var t Tag
		if err := rows.Scan(&postID, &t.ID, &t.Name, &t.Slug); err != nil {
			return err
		}
		if i, ok := index[postID]; ok {
			posts[i].Tags = append(posts[i].Tags, t)
		}
	}
	return rows.Err()
}

// GetPost fetches one post. public=true hides drafts and future posts.
func (s *Store) GetPost(ctx context.Context, slug string, public bool) (*Post, error) {
	query := `SELECT ` + postSelectFields(true) + `
		FROM posts p LEFT JOIN categories c ON c.id = p.category_id
		WHERE p.slug = ? AND p.deleted_at = 0`
	args := []any{slug}
	if public {
		query += ` AND p.status = 'published' AND p.published_at <= ? AND p.hidden = 0`
		args = append(args, time.Now().Unix())
	}
	p, err := scanPost(s.db.QueryRowContext(ctx, query, args...), true)
	if err != nil {
		return nil, err
	}
	list := []Post{*p}
	if err := s.attachTags(ctx, list); err != nil {
		return nil, err
	}
	if err := s.attachTopics(ctx, list); err != nil {
		return nil, err
	}
	if err := s.attachRelatedIDs(ctx, list); err != nil {
		return nil, err
	}
	*p = list[0]
	return p, nil
}

// GetPostByID fetches one post for editing.
func (s *Store) GetPostByID(ctx context.Context, id int64) (*Post, error) {
	query := `SELECT ` + postSelectFields(true) + `
		FROM posts p LEFT JOIN categories c ON c.id = p.category_id WHERE p.id = ?`
	p, err := scanPost(s.db.QueryRowContext(ctx, query, id), true)
	if err != nil {
		return nil, err
	}
	list := []Post{*p}
	if err := s.attachTags(ctx, list); err != nil {
		return nil, err
	}
	if err := s.attachTopics(ctx, list); err != nil {
		return nil, err
	}
	if err := s.attachRelatedIDs(ctx, list); err != nil {
		return nil, err
	}
	*p = list[0]
	return p, nil
}

// CreatePost inserts a post and its tags.
func (s *Store) CreatePost(ctx context.Context, in PostInput) (*Post, error) {
	now := time.Now().Unix()
	in.Title = strings.TrimSpace(in.Title)
	in.Status = normalizeStatus(in.Status, "draft", "published")
	if in.PublishedAt == 0 && in.Status == "published" {
		in.PublishedAt = now
	}
	html := markdown.Render(in.Content)
	excerpt := strings.TrimSpace(in.Excerpt)
	storedContent := in.Content
	var enc secure.Payload
	if in.Encrypted {
		if strings.TrimSpace(in.EncPassword) == "" {
			return nil, ErrPasswordRequired
		}
		payload, err := secure.Encrypt(in.Content, in.EncPassword)
		if err != nil {
			return nil, err
		}
		enc = payload
		storedContent = ""
		html = ""
		if excerpt == "" {
			excerpt = strings.TrimSpace(in.EncHint)
		}
	} else if excerpt == "" {
		excerpt = textutil.Excerpt(html, 180)
	}
	base := strings.TrimSpace(in.Slug)
	if base == "" {
		base = textutil.Slugify(in.Title)
	}
	if base == "" {
		base = textutil.Slugify("post") + "-" + time.Now().Format("20060102") + "-" + randomSuffix(2)
	}
	base = LooseSlug(base)
	slug, err := s.uniqueSlug(ctx, "posts", base, 0)
	if err != nil {
		return nil, err
	}
	allowComments := true
	if in.AllowComments != nil {
		allowComments = *in.AllowComments
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `
		INSERT INTO posts (slug, title, excerpt, content, content_html, cover, category_id, status, pinned,
			allow_comments, hidden, encrypted, enc_hint, enc_salt, enc_iv, enc_tag, enc_data,
			views, published_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?)`,
		slug, in.Title, excerpt, storedContent, html, strings.TrimSpace(in.Cover), in.CategoryID, in.Status,
		in.Pinned, allowComments, in.Hidden, in.Encrypted, strings.TrimSpace(in.EncHint),
		enc.Salt, enc.IV, enc.Tag, enc.Data, in.PublishedAt, now, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	if err := s.syncPostTagsTx(ctx, tx, id, in.Tags); err != nil {
		return nil, err
	}
	if err := s.syncPostTopicsTx(ctx, tx, id, in.TopicIDs); err != nil {
		return nil, err
	}
	if err := s.syncPostRelatedTx(ctx, tx, id, in.RelatedIDs); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	s.syncSearchDocumentBestEffort(ctx, "post", id)
	post, err := s.GetPostByID(ctx, id)
	if err != nil {
		return nil, err
	}
	_ = s.SaveRevision(ctx, "post", id, post.Title, SnapshotPostRevision(post))
	return post, nil
}

// UpdatePost replaces the writable fields of a post.
func (s *Store) UpdatePost(ctx context.Context, id int64, in PostInput) (*Post, error) {
	current, err := s.GetPostByID(ctx, id)
	if err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	in.Title = strings.TrimSpace(in.Title)
	in.Status = normalizeStatus(in.Status, "draft", "published")
	publishedAt := in.PublishedAt
	if publishedAt == 0 {
		if in.Status == "published" {
			publishedAt = current.PublishedAt
			if publishedAt == 0 {
				publishedAt = now
			}
		} else {
			publishedAt = current.PublishedAt
		}
	}
	storedContent := in.Content
	html := markdown.Render(storedContent)
	excerpt := strings.TrimSpace(in.Excerpt)
	enc := secure.Payload{Salt: current.EncSalt, IV: current.EncIV, Tag: current.EncTag, Data: current.EncData}
	encrypted := in.Encrypted
	switch {
	case in.Encrypted:
		if strings.TrimSpace(in.EncPassword) != "" && in.Content != "" {
			payload, err := secure.Encrypt(in.Content, in.EncPassword)
			if err != nil {
				return nil, err
			}
			enc = payload
			storedContent = ""
			html = ""
		} else if current.Encrypted {
			// Metadata-only edit: keep the existing ciphertext when the editor
			// was never unlocked or the author did not change the body.
			if in.Content != "" {
				return nil, ErrPasswordRequired
			}
			storedContent = ""
			html = ""
			if strings.TrimSpace(in.EncHint) == "" {
				in.EncHint = current.EncHint
			}
		} else {
			return nil, ErrPasswordRequired
		}
		encrypted = true
		if excerpt == "" {
			excerpt = strings.TrimSpace(in.EncHint)
		}
	case current.Encrypted:
		// Turning encryption off requires the password. Use the supplied body
		// when the editor has it; otherwise decrypt the stored body.
		if strings.TrimSpace(in.EncPassword) == "" {
			return nil, ErrPasswordRequired
		}
		plain, err := secure.Decrypt(enc, in.EncPassword)
		if err != nil {
			return nil, ErrWrongPassword
		}
		if in.Content == "" {
			storedContent = plain
			html = markdown.Render(plain)
		}
		enc = secure.Payload{}
		if excerpt == "" {
			excerpt = textutil.Excerpt(html, 180)
		}
	default:
		if excerpt == "" {
			excerpt = textutil.Excerpt(html, 180)
		}
	}
	base := strings.TrimSpace(in.Slug)
	if base == "" {
		base = current.Slug
	}
	base = LooseSlug(base)
	slug, err := s.uniqueSlug(ctx, "posts", base, id)
	if err != nil {
		return nil, err
	}
	allowComments := current.AllowComments
	if in.AllowComments != nil {
		allowComments = *in.AllowComments
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `
		UPDATE posts SET slug = ?, title = ?, excerpt = ?, content = ?, content_html = ?, cover = ?,
			category_id = ?, status = ?, pinned = ?, allow_comments = ?, hidden = ?, encrypted = ?,
			enc_hint = ?, enc_salt = ?, enc_iv = ?, enc_tag = ?, enc_data = ?,
			published_at = ?, updated_at = ?
		WHERE id = ?`,
		slug, in.Title, excerpt, storedContent, html, strings.TrimSpace(in.Cover), in.CategoryID, in.Status,
		in.Pinned, allowComments, in.Hidden, encrypted, strings.TrimSpace(in.EncHint),
		enc.Salt, enc.IV, enc.Tag, enc.Data, publishedAt, now, id); err != nil {
		return nil, err
	}
	if err := s.syncPostTagsTx(ctx, tx, id, in.Tags); err != nil {
		return nil, err
	}
	if err := s.syncPostTopicsTx(ctx, tx, id, in.TopicIDs); err != nil {
		return nil, err
	}
	if err := s.syncPostRelatedTx(ctx, tx, id, in.RelatedIDs); err != nil {
		return nil, err
	}
	if current.Slug != slug {
		if err := s.recordAutoRedirectTx(ctx, tx, "/post/"+current.Slug, "/post/"+slug); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	s.syncSearchDocumentBestEffort(ctx, "post", id)
	post, err := s.GetPostByID(ctx, id)
	if err != nil {
		return nil, err
	}
	_ = s.SaveRevision(ctx, "post", id, post.Title, SnapshotPostRevision(post))
	return post, nil
}

// DeletePost moves a post to the recycle bin.
func (s *Store) DeletePost(ctx context.Context, id int64) error {
	return s.softDeleteContent(ctx, "posts", id)
}

func (s *Store) syncPostTagsTx(ctx context.Context, tx *sql.Tx, postID int64, names []string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM post_tags WHERE post_id = ?`, postID); err != nil {
		return err
	}
	for _, name := range normalizeTagNames(names) {
		slug := LooseSlug(name)
		var tagID int64
		err := tx.QueryRowContext(ctx, `SELECT id FROM tags WHERE slug = ?`, slug).Scan(&tagID)
		if errors.Is(err, sql.ErrNoRows) {
			res, err := tx.ExecContext(ctx, `INSERT INTO tags (name, slug, created_at) VALUES (?, ?, ?)`, name, slug, time.Now().Unix())
			if err != nil {
				return err
			}
			tagID, _ = res.LastInsertId()
		} else if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO post_tags (post_id, tag_id) VALUES (?, ?)`, postID, tagID); err != nil {
			return err
		}
	}
	return nil
}

// IncrementPostViews bumps the view counter.
func (s *Store) IncrementPostViews(ctx context.Context, id int64) {
	_, _ = s.db.ExecContext(ctx, `UPDATE posts SET views = views + 1 WHERE id = ?`, id)
}

// ---------------- Categories ----------------

// ListCategories returns categories with published (or total) post counts.
func (s *Store) ListCategories(ctx context.Context, public bool) ([]Category, error) {
	joinStatus := ""
	having := ""
	if public {
		joinStatus = " AND p.deleted_at = 0 AND p.status = 'published' AND p.published_at <= " + strconv.FormatInt(time.Now().Unix(), 10) + " AND p.hidden = 0"
		having = " HAVING COUNT(p.id) > 0"
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.name, c.slug, c.description, c.sort, c.created_at, c.updated_at, COUNT(p.id)
		FROM categories c LEFT JOIN posts p ON p.category_id = c.id AND p.deleted_at = 0`+joinStatus+`
		GROUP BY c.id, c.name, c.slug, c.description, c.sort, c.created_at, c.updated_at`+having+`
		ORDER BY c.sort ASC, c.id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Category{}
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Slug, &c.Description, &c.Sort, &c.CreatedAt, &c.UpdatedAt, &c.PostCount); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetCategoryBySlug looks up a category by slug.
func (s *Store) GetCategoryBySlug(ctx context.Context, slug string) (*Category, error) {
	var c Category
	err := s.db.QueryRowContext(ctx,
		`SELECT id, name, slug, description, sort, created_at, updated_at FROM categories WHERE slug = ?`, slug).
		Scan(&c.ID, &c.Name, &c.Slug, &c.Description, &c.Sort, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &c, err
}

// CreateCategory inserts a category.
func (s *Store) CreateCategory(ctx context.Context, name, slug, description string, sort int) (*Category, error) {
	now := time.Now().Unix()
	if strings.TrimSpace(slug) == "" {
		slug = LooseSlug(name)
	}
	slug = LooseSlug(slug)
	unique, err := s.uniqueSlug(ctx, "categories", slug, 0)
	if err != nil {
		return nil, err
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO categories (name, slug, description, sort, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		strings.TrimSpace(name), unique, strings.TrimSpace(description), sort, now, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &Category{ID: id, Name: name, Slug: unique, Description: description, Sort: sort, CreatedAt: now, UpdatedAt: now}, nil
}

// UpdateCategory updates a category.
func (s *Store) UpdateCategory(ctx context.Context, id int64, name, slug, description string, sort int) (*Category, error) {
	var current Category
	err := s.db.QueryRowContext(ctx,
		`SELECT id, name, slug, description, sort, created_at, updated_at FROM categories WHERE id = ?`, id).
		Scan(&current.ID, &current.Name, &current.Slug, &current.Description, &current.Sort, &current.CreatedAt, &current.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(name) == "" {
		name = current.Name
	}
	if strings.TrimSpace(slug) == "" {
		slug = current.Slug
	}
	slug = LooseSlug(slug)
	unique, err := s.uniqueSlug(ctx, "categories", slug, id)
	if err != nil {
		return nil, err
	}
	_, err = s.db.ExecContext(ctx,
		`UPDATE categories SET name = ?, slug = ?, description = ?, sort = ?, updated_at = ? WHERE id = ?`,
		strings.TrimSpace(name), unique, strings.TrimSpace(description), sort, time.Now().Unix(), id)
	if err != nil {
		return nil, err
	}
	return s.GetCategoryBySlug(ctx, unique)
}

// DeleteCategory removes a category and detaches its posts.
func (s *Store) DeleteCategory(ctx context.Context, id int64) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE posts SET category_id = NULL WHERE category_id = ?`, id); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM categories WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------- Tags ----------------

// ListTags returns tags with post counts.
func (s *Store) ListTags(ctx context.Context, public bool) ([]Tag, error) {
	join := `LEFT JOIN post_tags pt ON pt.tag_id = t.id LEFT JOIN posts p ON p.id = pt.post_id AND p.deleted_at = 0`
	where := ""
	if public {
		where = ` WHERE (p.status = 'published' AND p.published_at <= ` + strconv.FormatInt(time.Now().Unix(), 10) + ` AND p.hidden = 0)`
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.id, t.name, t.slug, COUNT(p.id) FROM tags t `+join+where+`
		GROUP BY t.id, t.name, t.slug ORDER BY COUNT(p.id) DESC, t.name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Tag{}
	for rows.Next() {
		var t Tag
		if err := rows.Scan(&t.ID, &t.Name, &t.Slug, &t.PostCount); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// UpdateTag renames a tag.
func (s *Store) UpdateTag(ctx context.Context, id int64, name, slug string) error {
	var current Tag
	err := s.db.QueryRowContext(ctx, `SELECT id, name, slug FROM tags WHERE id = ?`, id).Scan(&current.ID, &current.Name, &current.Slug)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = current.Name
	}
	if strings.TrimSpace(slug) == "" {
		slug = current.Slug
	}
	unique, err := s.uniqueSlug(ctx, "tags", LooseSlug(slug), id)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE tags SET name = ?, slug = ? WHERE id = ?`, name, unique, id)
	return err
}

// DeleteTag removes a tag and its post links.
func (s *Store) DeleteTag(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM tags WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// CreateTag adds a tag and returns it with a unique slug.
func (s *Store) CreateTag(ctx context.Context, name, slug string) (*Tag, error) {
	name = strings.TrimSpace(name)
	if slug = strings.ToLower(strings.TrimSpace(slug)); slug == "" {
		slug = textutil.Slugify(name)
		if slug == "" {
			slug = LooseSlug(name)
		}
	}
	if slug == "" {
		slug = "tag-" + randomSuffix(4)
	}
	unique, err := s.uniqueSlug(ctx, "tags", slug, 0)
	if err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	res, err := s.db.ExecContext(ctx, `INSERT INTO tags (name, slug, created_at) VALUES (?, ?, ?)`,
		name, unique, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &Tag{ID: id, Name: name, Slug: unique, CreatedAt: now}, nil
}

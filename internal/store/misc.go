package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/usxs/mote/internal/mediapath"
	"github.com/usxs/mote/internal/textutil"
)

// ---------------- Moments ----------------

func scanMoment(sc rowScanner) (*Moment, error) {
	var (
		m      Moment
		images string
	)
	if err := sc.Scan(&m.ID, &m.Content, &m.ContentHTML, &images, &m.Status, &m.Pinned, &m.Hidden, &m.DeletedAt, &m.CreatedAt, &m.UpdatedAt,
		&m.LikeCount, &m.CommentCount, &m.PendingCommentCount); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	m.Images = []string{}
	if images != "" {
		_ = json.Unmarshal([]byte(images), &m.Images)
	}
	return &m, nil
}

const momentSelectColumns = `m.id, m.content, m.content_html, m.images, m.status, m.pinned, m.hidden, m.deleted_at, m.created_at, m.updated_at,
	(SELECT COUNT(*) FROM moment_likes l WHERE l.moment_id = m.id) AS like_count,
	(SELECT COUNT(*) FROM comments c WHERE c.moment_id = m.id AND c.status = 'approved') AS comment_count,
	(SELECT COUNT(*) FROM comments c WHERE c.moment_id = m.id AND c.status = 'pending') AS pending_comment_count`

func normalizeImages(images []string) []string {
	out := make([]string, 0, len(images))
	seen := map[string]bool{}
	for _, raw := range images {
		raw = strings.TrimSpace(raw)
		if raw == "" || seen[raw] {
			continue
		}
		seen[raw] = true
		out = append(out, raw)
		if len(out) >= 9 {
			break
		}
	}
	return out
}

// ListMoments returns moments, newest first.
func (s *Store) ListMoments(ctx context.Context, public bool) ([]Moment, error) {
	query := `SELECT ` + momentSelectColumns + ` FROM moments m WHERE m.deleted_at = 0`
	if public {
		query += ` AND m.status = 'published' AND m.hidden = 0`
	}
	query += ` ORDER BY m.pinned DESC, m.created_at DESC LIMIT 200`
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Moment{}
	for rows.Next() {
		m, err := scanMoment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

// GetMoment returns one moment by id.
func (s *Store) GetMoment(ctx context.Context, id int64) (*Moment, error) {
	return scanMoment(s.db.QueryRowContext(ctx,
		`SELECT `+momentSelectColumns+` FROM moments m WHERE m.id = ? AND m.deleted_at = 0`, id))
}

// GetPublicMoment returns a visible published moment.
func (s *Store) GetPublicMoment(ctx context.Context, id int64) (*Moment, error) {
	return scanMoment(s.db.QueryRowContext(ctx,
		`SELECT `+momentSelectColumns+` FROM moments m WHERE m.id = ? AND m.deleted_at = 0 AND m.status = 'published' AND m.hidden = 0`, id))
}

// LikedMomentIDs returns the moment ids this anonymous visitor has liked.
func (s *Store) LikedMomentIDs(ctx context.Context, visitorHash string) (map[int64]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT moment_id FROM moment_likes WHERE visitor_hash = ?`, visitorHash)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// ToggleMomentLike adds or removes one anonymous like and returns the new state.
func (s *Store) ToggleMomentLike(ctx context.Context, momentID int64, visitorHash string) (bool, int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var id int64
	err = tx.QueryRowContext(ctx,
		`SELECT id FROM moment_likes WHERE moment_id = ? AND visitor_hash = ?`, momentID, visitorHash).Scan(&id)
	liked := false
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO moment_likes (moment_id, visitor_hash, created_at) VALUES (?, ?, ?)`,
			momentID, visitorHash, time.Now().Unix()); err != nil {
			return false, 0, err
		}
		liked = true
	case err != nil:
		return false, 0, err
	default:
		if _, err := tx.ExecContext(ctx, `DELETE FROM moment_likes WHERE id = ?`, id); err != nil {
			return false, 0, err
		}
	}

	var count int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM moment_likes WHERE moment_id = ?`, momentID).Scan(&count); err != nil {
		return false, 0, err
	}
	if err := tx.Commit(); err != nil {
		return false, 0, err
	}
	return liked, count, nil
}

// CreateMoment inserts a moment.
func (s *Store) CreateMoment(ctx context.Context, in MomentInput) (*Moment, error) {
	now := time.Now().Unix()
	status := normalizeStatus(in.Status, "published", "draft")
	images, _ := json.Marshal(normalizeImages(in.Images))
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO moments (content, content_html, images, status, pinned, hidden, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		strings.TrimSpace(in.Content), s.render(in.Content), string(images), status, in.Pinned, in.Hidden, now, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	s.syncSearchDocumentBestEffort(ctx, "moment", id)
	return s.GetMoment(ctx, id)
}

// UpdateMoment updates a moment.
func (s *Store) UpdateMoment(ctx context.Context, id int64, in MomentInput) (*Moment, error) {
	current, err := s.GetMoment(ctx, id)
	if err != nil {
		return nil, err
	}
	status := current.Status
	if in.Status != "" {
		status = normalizeStatus(in.Status, "published", "draft")
	}
	images, _ := json.Marshal(normalizeImages(in.Images))
	_, err = s.db.ExecContext(ctx, `
		UPDATE moments SET content = ?, content_html = ?, images = ?, status = ?, pinned = ?, hidden = ?, updated_at = ? WHERE id = ?`,
		strings.TrimSpace(in.Content), s.render(in.Content), string(images), status, in.Pinned, in.Hidden, time.Now().Unix(), id)
	if err != nil {
		return nil, err
	}
	s.syncSearchDocumentBestEffort(ctx, "moment", id)
	return s.GetMoment(ctx, id)
}

// DeleteMoment moves a moment to the recycle bin.
func (s *Store) DeleteMoment(ctx context.Context, id int64) error {
	return s.softDeleteContent(ctx, "moments", id)
}

// ---------------- Pages ----------------

func scanPage(sc rowScanner) (*Page, error) {
	var p Page
	if err := sc.Scan(&p.ID, &p.Slug, &p.Title, &p.Content, &p.ContentHTML, &p.Status, &p.Pinned, &p.Hidden, &p.DeletedAt, &p.CreatedAt, &p.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

const pageSelectColumns = `id, slug, title, content, content_html, status, pinned, hidden, deleted_at, created_at, updated_at`

// ListPages returns standalone pages.
func (s *Store) ListPages(ctx context.Context, public bool) ([]Page, error) {
	query := `SELECT id, slug, title, '' AS content, '' AS content_html, status, pinned, hidden, deleted_at, created_at, updated_at FROM pages WHERE deleted_at = 0`
	if public {
		query += ` AND status = 'published' AND hidden = 0`
	}
	query += ` ORDER BY pinned DESC, id ASC`
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Page{}
	for rows.Next() {
		p, err := scanPage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

// GetPage returns a full page by slug.
func (s *Store) GetPage(ctx context.Context, slug string, public bool) (*Page, error) {
	query := `SELECT ` + pageSelectColumns + ` FROM pages WHERE slug = ? AND deleted_at = 0`
	if public {
		query += ` AND status = 'published' AND hidden = 0`
	}
	return scanPage(s.db.QueryRowContext(ctx, query, slug))
}

// GetPageByID returns a page for editing.
func (s *Store) GetPageByID(ctx context.Context, id int64) (*Page, error) {
	return scanPage(s.db.QueryRowContext(ctx,
		`SELECT `+pageSelectColumns+` FROM pages WHERE id = ? AND deleted_at = 0`, id))
}

// CreatePage inserts a page.
func (s *Store) CreatePage(ctx context.Context, in PageInput) (*Page, error) {
	now := time.Now().Unix()
	base := strings.TrimSpace(in.Slug)
	if base == "" {
		base = LooseSlug(in.Title)
	}
	slug, err := s.uniqueSlug(ctx, "pages", LooseSlug(base), 0)
	if err != nil {
		return nil, err
	}
	status := normalizeStatus(in.Status, "draft", "published")
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO pages (slug, title, content, content_html, status, pinned, hidden, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		slug, strings.TrimSpace(in.Title), in.Content, s.render(in.Content), status, in.Pinned, in.Hidden, now, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	s.syncSearchDocumentBestEffort(ctx, "page", id)
	page, err := s.GetPageByID(ctx, id)
	if err != nil {
		return nil, err
	}
	_ = s.SaveRevision(ctx, "page", id, page.Title, SnapshotPageRevision(page))
	return page, nil
}

// UpdatePage updates a page and records an automatic redirect when its slug changes.
func (s *Store) UpdatePage(ctx context.Context, id int64, in PageInput) (*Page, error) {
	current, err := s.GetPageByID(ctx, id)
	if err != nil {
		return nil, err
	}
	base := strings.TrimSpace(in.Slug)
	if base == "" {
		base = current.Slug
	}
	slug, err := s.uniqueSlug(ctx, "pages", LooseSlug(base), id)
	if err != nil {
		return nil, err
	}
	status := current.Status
	if strings.TrimSpace(in.Status) != "" {
		status = normalizeStatus(in.Status, "draft", "published")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `
		UPDATE pages SET slug = ?, title = ?, content = ?, content_html = ?, status = ?, pinned = ?, hidden = ?, updated_at = ? WHERE id = ?`,
		slug, strings.TrimSpace(in.Title), in.Content, s.render(in.Content), status, in.Pinned, in.Hidden, time.Now().Unix(), id)
	if err != nil {
		return nil, err
	}
	if current.Slug != slug {
		if err := s.recordAutoRedirectTx(ctx, tx, "/page/"+current.Slug, "/page/"+slug); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	s.syncSearchDocumentBestEffort(ctx, "page", id)
	page, err := s.GetPageByID(ctx, id)
	if err != nil {
		return nil, err
	}
	_ = s.SaveRevision(ctx, "page", id, page.Title, SnapshotPageRevision(page))
	return page, nil
}

// DeletePage moves a page to the recycle bin.
func (s *Store) DeletePage(ctx context.Context, id int64) error {
	return s.softDeleteContent(ctx, "pages", id)
}

// ---------------- Comments ----------------

// ListPostComments returns approved comments for one post.
func (s *Store) ListPostComments(ctx context.Context, postID int64) ([]Comment, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, post_id, moment_id, parent_id, name, email, content, status, ip, user_agent, is_owner, created_at
		FROM comments WHERE post_id = ? AND status = 'approved' ORDER BY created_at ASC`, postID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Comment{}
	for rows.Next() {
		c, err := scanComment(rows, "post")
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

// ListMomentComments returns comments for one moment. When public is true only
// approved comments are returned.
func (s *Store) ListMomentComments(ctx context.Context, momentID int64, public bool) ([]Comment, error) {
	query := `
		SELECT id, post_id, moment_id, parent_id, name, email, content, status, ip, user_agent, is_owner, created_at
		FROM comments WHERE moment_id = ?`
	if public {
		query += ` AND status = 'approved'`
	}
	query += ` ORDER BY created_at ASC`
	rows, err := s.db.QueryContext(ctx, query, momentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Comment{}
	for rows.Next() {
		c, err := scanComment(rows, "moment")
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

// CountApprovedComments counts visible comments on a post.
func (s *Store) CountApprovedComments(ctx context.Context, postID int64) (int64, error) {
	var n int64
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM comments WHERE post_id = ? AND status = 'approved'`, postID).Scan(&n)
	return n, err
}

// ListComments is the admin inbox.
func (s *Store) ListComments(ctx context.Context, status, target string, page, limit int) ([]Comment, PageMeta, error) {
	page, limit = NormalizePage(page, limit)
	clauses := []string{"1=1"}
	args := []any{}
	switch status {
	case "pending", "approved", "spam", "rejected":
		clauses = append(clauses, "c.status = ?")
		args = append(args, status)
	}
	switch target {
	case "post":
		clauses = append(clauses, "c.post_id IS NOT NULL")
	case "moment":
		clauses = append(clauses, "c.moment_id IS NOT NULL")
	}
	where := strings.Join(clauses, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM comments c WHERE `+where, args...).Scan(&total); err != nil {
		return nil, PageMeta{}, err
	}
	args = append(args, limit, (page-1)*limit)
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.post_id, c.moment_id, COALESCE(p.title, ''), COALESCE(m.content, ''),
			COALESCE(p.slug, ''), c.parent_id, c.name, c.email, c.content,
			c.status, c.ip, c.user_agent, c.is_owner, c.created_at
		FROM comments c
		LEFT JOIN posts p ON p.id = c.post_id
		LEFT JOIN moments m ON m.id = c.moment_id
		WHERE `+where+` ORDER BY c.created_at DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, PageMeta{}, err
	}
	defer rows.Close()
	out := []Comment{}
	for rows.Next() {
		var (
			c             Comment
			postID        sql.NullInt64
			momentID      sql.NullInt64
			postTitle     string
			momentContent string
			postSlug      string
			parent        sql.NullInt64
			isOwner       int
		)
		if err := rows.Scan(&c.ID, &postID, &momentID, &postTitle, &momentContent, &postSlug,
			&parent, &c.Name, &c.Email, &c.Content, &c.Status, &c.IP, &c.UserAgent, &isOwner, &c.CreatedAt); err != nil {
			return nil, PageMeta{}, err
		}
		c.PostID = postID.Int64
		c.MomentID = momentID.Int64
		c.PostTitle = postTitle
		c.PostSlug = postSlug
		c.IsOwner = isOwner != 0
		if parent.Valid {
			v := parent.Int64
			c.ParentID = &v
		}
		if c.MomentID != 0 {
			c.TargetType = "moment"
			c.MomentPreview = textutil.TruncateRunes(strings.TrimSpace(momentContent), 80)
		} else {
			c.TargetType = "post"
		}
		out = append(out, c)
	}
	return out, PageMeta{Page: page, Limit: limit, Total: total, TotalPages: PageCount(total, limit)}, rows.Err()
}

// CreateComment stores a public post submission as pending moderation.
func (s *Store) CreateComment(ctx context.Context, postID int64, in CommentInput, ip, userAgent string) (*Comment, error) {
	return s.createComment(ctx, postID, 0, in.ParentID, in.Name, in.Email, in.Content, "pending", ip, userAgent, false)
}

// CreateMomentComment stores a public moment submission as pending moderation.
func (s *Store) CreateMomentComment(ctx context.Context, momentID int64, in CommentInput, ip, userAgent string) (*Comment, error) {
	return s.createComment(ctx, 0, momentID, in.ParentID, in.Name, in.Email, in.Content, "pending", ip, userAgent, false)
}

// CreateOwnerReply stores an auto-approved comment written by the site owner.
func (s *Store) CreateOwnerReply(ctx context.Context, postID, momentID int64, parentID *int64, name, content string) (*Comment, error) {
	return s.createComment(ctx, postID, momentID, parentID, name, "", content, "approved", "", "owner", true)
}

func (s *Store) createComment(ctx context.Context, postID, momentID int64, parentID *int64, name, email, content, status, ip, userAgent string, isOwner bool) (*Comment, error) {
	postValue, momentValue := any(nil), any(nil)
	if postID > 0 {
		postValue = postID
	}
	if momentID > 0 {
		momentValue = momentID
	}
	ownerValue := 0
	if isOwner {
		ownerValue = 1
	}
	now := time.Now().Unix()
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO comments (post_id, moment_id, parent_id, name, email, content, status, is_owner, ip, user_agent, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		postValue, momentValue, parentID, strings.TrimSpace(textutil.TruncateRunes(name, 60)), strings.TrimSpace(email),
		strings.TrimSpace(textutil.TruncateRunes(content, 4000)), status, ownerValue, ip, userAgent, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	targetType := "post"
	if momentID > 0 {
		targetType = "moment"
	}
	return &Comment{ID: id, PostID: postID, MomentID: momentID, TargetType: targetType, ParentID: parentID,
		Name: name, Email: email, Content: content, Status: status, IsOwner: isOwner, IP: ip, UserAgent: userAgent, CreatedAt: now}, nil
}

// RenameOwnerReplies keeps historical owner replies in sync with the current
// owner nickname.
func (s *Store) RenameOwnerReplies(ctx context.Context, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `UPDATE comments SET name = ? WHERE is_owner = 1`, name)
	return err
}

// UpdateCommentStatus moderates a comment.
func (s *Store) UpdateCommentStatus(ctx context.Context, id int64, status string) error {
	switch status {
	case "pending", "approved", "spam", "rejected":
	default:
		return ErrNotFound
	}
	res, err := s.db.ExecContext(ctx, `UPDATE comments SET status = ? WHERE id = ?`, status, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var one int
		err := s.db.QueryRowContext(ctx, `SELECT 1 FROM comments WHERE id = ?`, id).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	return nil
}

// DeleteComment removes a comment.
func (s *Store) DeleteComment(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM comments WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------- Media ----------------

func scanMedia(sc rowScanner) (Media, error) {
	var (
		m        Media
		variants string
		isGroup  sql.NullString
	)
	if err := sc.Scan(&m.ID, &m.Path, &m.Filename, &m.MIME, &m.Size, &m.Width, &m.Height, &variants, &m.CreatedAt, &m.GroupID, &isGroup, &m.Alt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return m, ErrNotFound
		}
		return m, err
	}
	m.GroupUUID = isGroup.String
	if m.GroupUUID == "" {
		m.GroupUUID = mediapath.DefaultGroup
	}
	if variants != "" {
		_ = json.Unmarshal([]byte(variants), &m.Variants)
	}
	if len(m.Variants) > 0 {
		m.Thumbnail = m.Variants[0].Path
	}
	return m, nil
}

const mediaSelectColumns = `m.id, m.path, m.filename, m.mime, m.size, m.width, m.height, m.variants, m.created_at,
	m.group_id, COALESCE(g.uuid, 'default'), m.alt`

// ListMedia returns uploaded media, newest first. It keeps the historical
// unfiltered signature for callers that do not care about groups.
func (s *Store) ListMedia(ctx context.Context, query string, page, limit int) ([]Media, PageMeta, error) {
	return s.ListMediaByGroup(ctx, query, 0, page, limit)
}

// ListMediaByGroup filters media by group when groupID > 0. Query matches
// filename or path within that group.
func (s *Store) ListMediaByGroup(ctx context.Context, query string, groupID int64, page, limit int) ([]Media, PageMeta, error) {
	page, limit = NormalizePage(page, 24)
	clauses := []string{"1=1"}
	args := []any{}
	if groupID > 0 {
		clauses = append(clauses, "m.group_id = ?")
		args = append(args, groupID)
	}
	if q := strings.TrimSpace(query); q != "" {
		clauses = append(clauses, "(LOWER(m.filename) LIKE ? OR LOWER(m.path) LIKE ?)")
		like := "%" + strings.ToLower(q) + "%"
		args = append(args, like, like)
	}
	where := strings.Join(clauses, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM media m WHERE `+where, args...).Scan(&total); err != nil {
		return nil, PageMeta{}, err
	}
	args = append(args, limit, (page-1)*limit)
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+mediaSelectColumns+`
		FROM media m LEFT JOIN media_groups g ON g.id = m.group_id
		WHERE `+where+` ORDER BY m.created_at DESC, m.id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, PageMeta{}, err
	}
	defer rows.Close()
	out := []Media{}
	for rows.Next() {
		m, err := scanMedia(rows)
		if err != nil {
			return nil, PageMeta{}, err
		}
		out = append(out, m)
	}
	return out, PageMeta{Page: page, Limit: limit, Total: total, TotalPages: PageCount(total, limit)}, rows.Err()
}

// GetMedia returns one media row with group information.
func (s *Store) GetMedia(ctx context.Context, id int64) (*Media, error) {
	m, err := scanMedia(s.db.QueryRowContext(ctx, `
		SELECT `+mediaSelectColumns+`
		FROM media m LEFT JOIN media_groups g ON g.id = m.group_id
		WHERE m.id = ?`, id))
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// CreateMedia records an uploaded file. A zero GroupID assigns the default
// group so legacy callers keep working.
func (s *Store) CreateMedia(ctx context.Context, m *Media) error {
	if m.GroupID == 0 {
		group, err := s.DefaultMediaGroup(ctx)
		if err != nil {
			return err
		}
		m.GroupID = group.ID
		m.GroupUUID = group.UUID
	} else {
		group, err := s.GetMediaGroup(ctx, m.GroupID)
		if err != nil {
			return err
		}
		m.GroupUUID = group.UUID
	}
	variants, _ := json.Marshal(m.Variants)
	if m.Variants == nil {
		variants = []byte("[]")
	}
	now := time.Now().Unix()
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO media (path, filename, mime, size, width, height, variants, group_id, created_at, alt)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.Path, m.Filename, m.MIME, m.Size, m.Width, m.Height, string(variants), m.GroupID, now, strings.TrimSpace(m.Alt))
	if err != nil {
		return err
	}
	m.ID, _ = res.LastInsertId()
	m.CreatedAt = now
	return nil
}

// DeleteMedia removes a media row. Files are deleted by the caller.
func (s *Store) DeleteMedia(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM media WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------- Search ----------------

// searchLike is the portable fallback used by MySQL and very short queries.
func (s *Store) searchLike(ctx context.Context, query string, limit int) ([]SearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return []SearchResult{}, nil
	}
	if limit < 1 || limit > 50 {
		limit = 5
	}
	like := "%" + strings.ToLower(query) + "%"
	now := time.Now().Unix()
	out := []SearchResult{}

	postRows, err := s.db.QueryContext(ctx, `
		SELECT slug, title, excerpt FROM posts
		WHERE status = 'published' AND deleted_at = 0 AND published_at <= ? AND hidden = 0 AND encrypted = 0
			AND (LOWER(title) LIKE ? OR LOWER(excerpt) LIKE ? OR LOWER(content) LIKE ?)
		ORDER BY published_at DESC LIMIT ?`, now, like, like, like, limit)
	if err != nil {
		return nil, err
	}
	for postRows.Next() {
		var slug, title, excerpt string
		if err := postRows.Scan(&slug, &title, &excerpt); err != nil {
			postRows.Close()
			return nil, err
		}
		out = append(out, SearchResult{Type: "post", Title: title, Slug: slug, URL: "/post/" + slug, Excerpt: excerpt})
	}
	postRows.Close()

	pageRows, err := s.db.QueryContext(ctx, `
		SELECT slug, title, content FROM pages
		WHERE status = 'published' AND deleted_at = 0 AND hidden = 0 AND (LOWER(title) LIKE ? OR LOWER(content) LIKE ?)
		ORDER BY id ASC LIMIT ?`, like, like, limit)
	if err != nil {
		return nil, err
	}
	for pageRows.Next() {
		var slug, title, content string
		if err := pageRows.Scan(&slug, &title, &content); err != nil {
			pageRows.Close()
			return nil, err
		}
		out = append(out, SearchResult{Type: "page", Title: title, Slug: slug, URL: "/page/" + slug, Excerpt: textutil.Excerpt(content, 160)})
	}
	pageRows.Close()

	momentRows, err := s.db.QueryContext(ctx, `
		SELECT id, content FROM moments WHERE status = 'published' AND deleted_at = 0 AND hidden = 0 AND LOWER(content) LIKE ?
		ORDER BY created_at DESC LIMIT ?`, like, limit)
	if err != nil {
		return nil, err
	}
	for momentRows.Next() {
		var id int64
		var content string
		if err := momentRows.Scan(&id, &content); err != nil {
			momentRows.Close()
			return nil, err
		}
		out = append(out, SearchResult{Type: "moment", Title: "瞬间", Slug: strconv.FormatInt(id, 10), URL: "/moments", Excerpt: textutil.Excerpt(content, 160)})
	}
	momentRows.Close()

	navRows, err := s.db.QueryContext(ctx, `
		SELECT i.name, i.url, i.description, g.name FROM nav_items i
		JOIN nav_groups g ON g.id = i.group_id
		WHERE LOWER(i.name) LIKE ? OR LOWER(i.description) LIKE ? OR LOWER(i.url) LIKE ?
		ORDER BY i.sort ASC LIMIT ?`, like, like, like, limit)
	if err != nil {
		return nil, err
	}
	for navRows.Next() {
		var name, url, desc, group string
		if err := navRows.Scan(&name, &url, &desc, &group); err != nil {
			navRows.Close()
			return nil, err
		}
		out = append(out, SearchResult{Type: "nav", Title: name, URL: url, Excerpt: desc, Group: group})
	}
	navRows.Close()
	return out, nil
}

// Archive groups published posts by year and month.
func (s *Store) Archive(ctx context.Context) ([]ArchiveBucket, error) {
	var yearExpr, monthExpr string
	if s.Dialect() == "mysql" {
		yearExpr = "YEAR(FROM_UNIXTIME(published_at))"
		monthExpr = "MONTH(FROM_UNIXTIME(published_at))"
	} else {
		yearExpr = "CAST(strftime('%Y', published_at, 'unixepoch') AS INTEGER)"
		monthExpr = "CAST(strftime('%m', published_at, 'unixepoch') AS INTEGER)"
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+yearExpr+` AS y, `+monthExpr+` AS m, COUNT(*) FROM posts
		WHERE status = 'published' AND deleted_at = 0 AND published_at <= ? AND hidden = 0
		GROUP BY y, m ORDER BY y DESC, m DESC`, time.Now().Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ArchiveBucket{}
	for rows.Next() {
		var b ArchiveBucket
		if err := rows.Scan(&b.Year, &b.Month, &b.Count); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// GetComment returns one comment by id.
func (s *Store) GetComment(ctx context.Context, id int64) (*Comment, error) {
	c := Comment{}
	var (
		postID   sql.NullInt64
		momentID sql.NullInt64
		parent   sql.NullInt64
		isOwner  int
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT id, post_id, moment_id, parent_id, name, email, content, status, ip, user_agent, is_owner, created_at
		FROM comments WHERE id = ?`, id).Scan(&c.ID, &postID, &momentID, &parent, &c.Name, &c.Email,
		&c.Content, &c.Status, &c.IP, &c.UserAgent, &isOwner, &c.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c.PostID = postID.Int64
	c.MomentID = momentID.Int64
	c.IsOwner = isOwner != 0
	if c.MomentID != 0 {
		c.TargetType = "moment"
	} else {
		c.TargetType = "post"
	}
	if parent.Valid {
		v := parent.Int64
		c.ParentID = &v
	}
	return &c, nil
}

// scanComment reads the common comment column list.
func scanComment(sc rowScanner, targetType string) (*Comment, error) {
	c := Comment{TargetType: targetType}
	var (
		postID   sql.NullInt64
		momentID sql.NullInt64
		parent   sql.NullInt64
		isOwner  int
	)
	if err := sc.Scan(&c.ID, &postID, &momentID, &parent, &c.Name, &c.Email, &c.Content,
		&c.Status, &c.IP, &c.UserAgent, &isOwner, &c.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	c.PostID = postID.Int64
	c.MomentID = momentID.Int64
	c.IsOwner = isOwner != 0
	if parent.Valid {
		v := parent.Int64
		c.ParentID = &v
	}
	return &c, nil
}

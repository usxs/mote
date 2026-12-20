package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// migrateV14 adds revisions, topics, related posts, media alt text and link
// check results.
func (s *Store) migrateV14(ctx context.Context) error {
	tables := []string{
		`CREATE TABLE IF NOT EXISTS content_revisions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			target_type VARCHAR(16) NOT NULL,
			target_id BIGINT NOT NULL,
			title TEXT NOT NULL DEFAULT '',
			payload TEXT NOT NULL,
			created_at BIGINT NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS topics (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name VARCHAR(120) NOT NULL,
			slug VARCHAR(160) NOT NULL UNIQUE,
			description TEXT NOT NULL DEFAULT '',
			sort INTEGER NOT NULL DEFAULT 0,
			created_at BIGINT NOT NULL DEFAULT 0,
			updated_at BIGINT NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS post_topics (
			post_id BIGINT NOT NULL,
			topic_id BIGINT NOT NULL,
			PRIMARY KEY (post_id, topic_id)
		)`,
		`CREATE TABLE IF NOT EXISTS post_related (
			post_id BIGINT NOT NULL,
			related_id BIGINT NOT NULL,
			sort INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (post_id, related_id)
		)`,
		`CREATE TABLE IF NOT EXISTS link_checks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			target_type VARCHAR(16) NOT NULL DEFAULT 'internal',
			url TEXT NOT NULL,
			status VARCHAR(16) NOT NULL DEFAULT 'broken',
			status_code INTEGER NOT NULL DEFAULT 0,
			error TEXT NOT NULL DEFAULT '',
			checked_at BIGINT NOT NULL DEFAULT 0
		)`,
	}
	indexes := []string{
		`CREATE INDEX IF NOT EXISTS idx_revisions_target ON content_revisions (target_type, target_id, id DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_post_topics_topic ON post_topics (topic_id, post_id)`,
		`CREATE INDEX IF NOT EXISTS idx_link_checks_status ON link_checks (status, checked_at)`,
	}
	if s.dialect == "mysql" {
		ns, err := s.db.ExecContext(ctx, `SELECT 1`)
		_ = ns
		_ = err
		tables = []string{
			`CREATE TABLE IF NOT EXISTS content_revisions (
				id BIGINT PRIMARY KEY AUTO_INCREMENT,
				target_type VARCHAR(16) NOT NULL,
				target_id BIGINT NOT NULL,
				title TEXT NOT NULL,
				payload LONGTEXT NOT NULL,
				created_at BIGINT NOT NULL DEFAULT 0,
				KEY idx_revisions_target (target_type, target_id, id)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
			`CREATE TABLE IF NOT EXISTS topics (
				id BIGINT PRIMARY KEY AUTO_INCREMENT,
				name VARCHAR(120) NOT NULL,
				slug VARCHAR(160) NOT NULL UNIQUE,
				description TEXT NOT NULL,
				sort INT NOT NULL DEFAULT 0,
				created_at BIGINT NOT NULL DEFAULT 0,
				updated_at BIGINT NOT NULL DEFAULT 0
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
			`CREATE TABLE IF NOT EXISTS post_topics (
				post_id BIGINT NOT NULL,
				topic_id BIGINT NOT NULL,
				PRIMARY KEY (post_id, topic_id),
				KEY idx_post_topics_topic (topic_id, post_id)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
			`CREATE TABLE IF NOT EXISTS post_related (
				post_id BIGINT NOT NULL,
				related_id BIGINT NOT NULL,
				sort INT NOT NULL DEFAULT 0,
				PRIMARY KEY (post_id, related_id)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
			`CREATE TABLE IF NOT EXISTS link_checks (
				id BIGINT PRIMARY KEY AUTO_INCREMENT,
				target_type VARCHAR(16) NOT NULL DEFAULT 'internal',
				url VARCHAR(2000) NOT NULL,
				status VARCHAR(16) NOT NULL DEFAULT 'broken',
				status_code INT NOT NULL DEFAULT 0,
				error TEXT NOT NULL,
				checked_at BIGINT NOT NULL DEFAULT 0,
				KEY idx_link_checks_status (status, checked_at)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		}
		indexes = nil
	}
	for _, stmt := range tables {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migrate v14: %w", err)
		}
	}
	for _, stmt := range indexes {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migrate v14 index: %w", err)
		}
	}
	if _, err := s.db.ExecContext(ctx, `ALTER TABLE media ADD COLUMN alt VARCHAR(500) NOT NULL DEFAULT ''`); err != nil &&
		!strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
		return fmt.Errorf("add media.alt: %w", err)
	}
	return nil
}

// ---------------- Revisions ----------------

// SaveRevision stores a snapshot and keeps at most 30 revisions per target.
// Identical consecutive snapshots are ignored.
func (s *Store) SaveRevision(ctx context.Context, targetType string, targetID int64, title, payload string) error {
	if targetType != "post" && targetType != "page" {
		return errors.New("invalid revision target")
	}
	var latest string
	err := s.db.QueryRowContext(ctx,
		`SELECT payload FROM content_revisions WHERE target_type = ? AND target_id = ? ORDER BY id DESC LIMIT 1`,
		targetType, targetID).Scan(&latest)
	if err == nil && latest == payload {
		return nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO content_revisions (target_type, target_id, title, payload, created_at) VALUES (?, ?, ?, ?, ?)`,
		targetType, targetID, title, payload, time.Now().Unix()); err != nil {
		return err
	}
	_, _ = s.db.ExecContext(ctx, `DELETE FROM content_revisions WHERE target_type = ? AND target_id = ? AND id NOT IN (
		SELECT id FROM (SELECT id FROM content_revisions WHERE target_type = ? AND target_id = ? ORDER BY id DESC LIMIT 30) keep
	)`, targetType, targetID, targetType, targetID)
	return nil
}

func (s *Store) ListRevisions(ctx context.Context, targetType string, targetID int64) ([]ContentRevision, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, target_type, target_id, title, created_at FROM content_revisions WHERE target_type = ? AND target_id = ? ORDER BY id DESC LIMIT 30`,
		targetType, targetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ContentRevision{}
	for rows.Next() {
		var r ContentRevision
		if err := rows.Scan(&r.ID, &r.TargetType, &r.TargetID, &r.Title, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) GetRevision(ctx context.Context, id int64) (*ContentRevision, error) {
	var r ContentRevision
	err := s.db.QueryRowContext(ctx,
		`SELECT id, target_type, target_id, title, payload, created_at FROM content_revisions WHERE id = ?`, id).
		Scan(&r.ID, &r.TargetType, &r.TargetID, &r.Title, &r.Payload, &r.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// ---------------- Topics ----------------

func (s *Store) ListTopics(ctx context.Context, public bool) ([]Topic, error) {
	where := ""
	if public {
		where = ` WHERE (SELECT COUNT(*) FROM post_topics pt JOIN posts p ON p.id = pt.post_id
			WHERE pt.topic_id = topics.id AND p.deleted_at = 0 AND p.status = 'published' AND p.published_at <= ` +
			fmt.Sprintf("%d", time.Now().Unix()) + ` AND p.hidden = 0) > 0`
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, slug, description, sort, created_at, updated_at,
		(SELECT COUNT(*) FROM post_topics pt JOIN posts p ON p.id = pt.post_id
		 WHERE pt.topic_id = topics.id AND p.deleted_at = 0 AND p.status = 'published' AND p.published_at <= `+
		fmt.Sprintf("%d", time.Now().Unix())+` AND p.hidden = 0) AS post_count
		FROM topics`+where+` ORDER BY sort ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Topic{}
	for rows.Next() {
		var t Topic
		if err := rows.Scan(&t.ID, &t.Name, &t.Slug, &t.Description, &t.Sort, &t.CreatedAt, &t.UpdatedAt, &t.PostCount); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) GetTopic(ctx context.Context, slug string, public bool) (*Topic, error) {
	t := &Topic{}
	err := s.db.QueryRowContext(ctx, `SELECT id, name, slug, description, sort, created_at, updated_at FROM topics WHERE slug = ?`, slug).
		Scan(&t.ID, &t.Name, &t.Slug, &t.Description, &t.Sort, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM post_topics pt JOIN posts p ON p.id = pt.post_id
		WHERE pt.topic_id = ? AND p.deleted_at = 0 AND p.status = 'published' AND p.published_at <= ? AND p.hidden = 0`,
		t.ID, time.Now().Unix()).Scan(&t.PostCount)
	if public && t.PostCount == 0 {
		return nil, ErrNotFound
	}
	return t, nil
}

func (s *Store) GetTopicByID(ctx context.Context, id int64) (*Topic, error) {
	t := &Topic{}
	err := s.db.QueryRowContext(ctx, `SELECT id, name, slug, description, sort, created_at, updated_at FROM topics WHERE id = ?`, id).
		Scan(&t.ID, &t.Name, &t.Slug, &t.Description, &t.Sort, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return t, nil
}

func (s *Store) CreateTopic(ctx context.Context, in TopicInput) (*Topic, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, errors.New("topic name is required")
	}
	base := strings.TrimSpace(in.Slug)
	if base == "" {
		base = LooseSlug(in.Name)
	}
	slug, err := s.uniqueSlug(ctx, "topics", LooseSlug(base), 0)
	if err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	res, err := s.db.ExecContext(ctx, `INSERT INTO topics (name, slug, description, sort, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		in.Name, slug, strings.TrimSpace(in.Description), in.Sort, now, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetTopicByID(ctx, id)
}

func (s *Store) UpdateTopic(ctx context.Context, id int64, in TopicInput) (*Topic, error) {
	current, err := s.GetTopicByID(ctx, id)
	if err != nil {
		return nil, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, errors.New("topic name is required")
	}
	base := strings.TrimSpace(in.Slug)
	if base == "" {
		base = current.Slug
	}
	slug, err := s.uniqueSlug(ctx, "topics", LooseSlug(base), id)
	if err != nil {
		return nil, err
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE topics SET name = ?, slug = ?, description = ?, sort = ?, updated_at = ? WHERE id = ?`,
		in.Name, slug, strings.TrimSpace(in.Description), in.Sort, time.Now().Unix(), id); err != nil {
		return nil, err
	}
	return s.GetTopicByID(ctx, id)
}

func (s *Store) DeleteTopic(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM post_topics WHERE topic_id = ?`, id); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM topics WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

func (s *Store) ListTopicPosts(ctx context.Context, topicID int64, public bool) ([]Post, error) {
	where := `p.deleted_at = 0`
	args := []any{topicID}
	if public {
		where += ` AND p.status = 'published' AND p.published_at <= ? AND p.hidden = 0`
		args = append(args, time.Now().Unix())
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+postSelectFields(true)+`
		FROM posts p JOIN post_topics pt ON pt.post_id = p.id
		LEFT JOIN categories c ON c.id = p.category_id
		WHERE pt.topic_id = ? AND `+where+`
		ORDER BY p.pinned DESC, p.published_at DESC, p.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	posts := []Post{}
	for rows.Next() {
		p, err := scanPost(rows, true)
		if err != nil {
			return nil, err
		}
		posts = append(posts, *p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.attachTags(ctx, posts); err != nil {
		return nil, err
	}
	if err := s.attachTopics(ctx, posts); err != nil {
		return nil, err
	}
	return posts, nil
}

func (s *Store) attachTopics(ctx context.Context, posts []Post) error {
	if len(posts) == 0 {
		return nil
	}
	index := map[int64]int{}
	ids := make([]string, 0, len(posts))
	for i := range posts {
		posts[i].Topics = []Topic{}
		index[posts[i].ID] = i
		ids = append(ids, fmt.Sprintf("%d", posts[i].ID))
	}
	rows, err := s.db.QueryContext(ctx, `SELECT pt.post_id, t.id, t.name, t.slug, t.description, t.sort, t.created_at, t.updated_at
		FROM post_topics pt JOIN topics t ON t.id = pt.topic_id
		WHERE pt.post_id IN (`+strings.Join(ids, ",")+`) ORDER BY t.sort ASC, t.name ASC`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var postID int64
		var t Topic
		if err := rows.Scan(&postID, &t.ID, &t.Name, &t.Slug, &t.Description, &t.Sort, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return err
		}
		if i, ok := index[postID]; ok {
			posts[i].Topics = append(posts[i].Topics, t)
		}
	}
	return rows.Err()
}

func (s *Store) attachRelatedIDs(ctx context.Context, posts []Post) error {
	for i := range posts {
		rows, err := s.db.QueryContext(ctx, `SELECT related_id FROM post_related WHERE post_id = ? ORDER BY sort ASC, related_id ASC`, posts[i].ID)
		if err != nil {
			return err
		}
		ids := []int64{}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		_ = rows.Close()
		posts[i].RelatedIDs = ids
	}
	return nil
}

func (s *Store) syncPostTopicsTx(ctx context.Context, tx *sql.Tx, postID int64, topicIDs []int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM post_topics WHERE post_id = ?`, postID); err != nil {
		return err
	}
	seen := map[int64]bool{}
	for _, id := range topicIDs {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM topics WHERE id = ?`, id).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO post_topics (post_id, topic_id) VALUES (?, ?)`, postID, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) syncPostRelatedTx(ctx context.Context, tx *sql.Tx, postID int64, relatedIDs []int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM post_related WHERE post_id = ?`, postID); err != nil {
		return err
	}
	seen := map[int64]bool{}
	sort := 0
	for _, id := range relatedIDs {
		if id <= 0 || id == postID || seen[id] {
			continue
		}
		seen[id] = true
		sort++
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM posts WHERE id = ? AND deleted_at = 0`, id).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO post_related (post_id, related_id, sort) VALUES (?, ?, ?)`, postID, id, sort); err != nil {
			return err
		}
	}
	return nil
}

// RelatedPosts returns manually curated posts first, then fills the rest by
// shared tags/category score and recency. Only public posts are returned.
func (s *Store) RelatedPosts(ctx context.Context, slug string, limit int) ([]Post, error) {
	if limit < 1 || limit > 12 {
		limit = 6
	}
	current, err := s.GetPost(ctx, slug, true)
	if err != nil {
		return nil, err
	}
	out := []Post{}
	seen := map[int64]bool{current.ID: true}
	manualRows, err := s.db.QueryContext(ctx, `SELECT r.related_id FROM post_related r JOIN posts p ON p.id = r.related_id
		WHERE r.post_id = ? AND p.deleted_at = 0 AND p.status = 'published' AND p.published_at <= ? AND p.hidden = 0
		ORDER BY r.sort ASC, r.related_id ASC`, current.ID, time.Now().Unix())
	if err == nil {
		for manualRows.Next() {
			var id int64
			if manualRows.Scan(&id) == nil && !seen[id] && len(out) < limit {
				seen[id] = true
				if p, err := s.GetPostByID(ctx, id); err == nil && p.Status == "published" && p.DeletedAt == 0 && !p.Hidden {
					out = append(out, publicPost(p))
				}
			}
		}
		_ = manualRows.Close()
	}
	if len(out) >= limit {
		return out, s.attachTopics(ctx, out)
	}
	now := time.Now().Unix()
	rows, err := s.db.QueryContext(ctx, `SELECT `+postSelectFields(true)+`
		FROM posts p LEFT JOIN categories c ON c.id = p.category_id
		WHERE p.deleted_at = 0 AND p.status = 'published' AND p.published_at <= ? AND p.hidden = 0 AND p.id <> ?
		ORDER BY p.published_at DESC, p.id DESC LIMIT 80`, now, current.ID)
	if err != nil {
		return nil, err
	}
	candidates := []Post{}
	for rows.Next() {
		p, err := scanPost(rows, true)
		if err != nil {
			rows.Close()
			return nil, err
		}
		candidates = append(candidates, *p)
	}
	_ = rows.Close()
	if err := s.attachTags(ctx, candidates); err != nil {
		return nil, err
	}
	tagSet := map[string]bool{}
	for _, t := range current.Tags {
		tagSet[fmt.Sprintf("%d", t.ID)] = true
	}
	type scored struct {
		idx   int
		score int
		pub   int64
	}
	list := []scored{}
	for i := range candidates {
		if seen[candidates[i].ID] {
			continue
		}
		score := 0
		for _, t := range candidates[i].Tags {
			if tagSet[fmt.Sprintf("%d", t.ID)] {
				score += 3
			}
		}
		if current.CategoryID != nil && candidates[i].CategoryID != nil && *current.CategoryID == *candidates[i].CategoryID {
			score += 2
		}
		if score > 0 {
			list = append(list, scored{idx: i, score: score, pub: candidates[i].PublishedAt})
		}
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].score != list[j].score {
			return list[i].score > list[j].score
		}
		return list[i].pub > list[j].pub
	})
	for _, item := range list {
		if len(out) >= limit {
			break
		}
		p := candidates[item.idx]
		if seen[p.ID] {
			continue
		}
		seen[p.ID] = true
		out = append(out, publicPost(&p))
	}
	if err := s.attachTopics(ctx, out); err != nil {
		return nil, err
	}
	return out, nil
}

func publicPost(p *Post) Post {
	out := *p
	out.Content = ""
	out.ContentHTML = ""
	out.EncSalt, out.EncIV, out.EncTag, out.EncData = "", "", "", ""
	return out
}

// UpdateMediaAlt updates a media item's alternative text.
func (s *Store) UpdateMediaAlt(ctx context.Context, id int64, alt string) (*Media, error) {
	alt = strings.TrimSpace(alt)
	if len([]rune(alt)) > 200 {
		alt = string([]rune(alt)[:200])
	}
	res, err := s.db.ExecContext(ctx, `UPDATE media SET alt = ? WHERE id = ?`, alt, id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	return s.GetMedia(ctx, id)
}

// ---------------- Link checks ----------------

func (s *Store) ReplaceLinkChecks(ctx context.Context, results []LinkCheckResult) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM link_checks`); err != nil {
		return err
	}
	now := time.Now().Unix()
	for _, r := range results {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO link_checks (target_type, url, status, status_code, error, checked_at) VALUES (?, ?, ?, ?, ?, ?)`,
			r.TargetType, r.URL, r.Status, r.StatusCode, r.Error, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ListLinkChecks(ctx context.Context) ([]LinkCheckResult, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, target_type, url, status, status_code, error, checked_at FROM link_checks ORDER BY status ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LinkCheckResult{}
	for rows.Next() {
		var r LinkCheckResult
		if err := rows.Scan(&r.ID, &r.TargetType, &r.URL, &r.Status, &r.StatusCode, &r.Error, &r.CheckedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SnapshotPostRevision creates the JSON payload stored for a post snapshot.
func SnapshotPostRevision(p *Post) string {
	payload := map[string]any{
		"title":          p.Title,
		"excerpt":        p.Excerpt,
		"content":        p.Content,
		"cover":          p.Cover,
		"category_id":    p.CategoryID,
		"tags":           tagNames(p.Tags),
		"status":         p.Status,
		"allow_comments": p.AllowComments,
		"pinned":         p.Pinned,
		"hidden":         p.Hidden,
		"enc_hint":       p.EncHint,
		"topic_ids":      topicIDs(p.Topics),
		"related_ids":    p.RelatedIDs,
	}
	raw, _ := json.Marshal(payload)
	return string(raw)
}

func tagNames(tags []Tag) []string {
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		out = append(out, t.Name)
	}
	return out
}

func topicIDs(topics []Topic) []int64 {
	out := make([]int64, 0, len(topics))
	for _, t := range topics {
		out = append(out, t.ID)
	}
	return out
}

// SnapshotPageRevision creates the JSON payload stored for a page snapshot.
func SnapshotPageRevision(p *Page) string {
	payload := map[string]any{"title": p.Title, "content": p.Content, "status": p.Status, "pinned": p.Pinned, "hidden": p.Hidden}
	raw, _ := json.Marshal(payload)
	return string(raw)
}

package store

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"path"
	"strings"
	"time"
)

// RedirectError is a user-correctable redirect validation failure.
type RedirectError struct {
	Code    string
	Message string
}

func (e *RedirectError) Error() string { return e.Message }

var redirectReservedPrefixes = []string{
	"/api", "/admin", "/media", "/assets", "/static", "/uploads",
	"/install", "/setup", "/health", "/robots.txt", "/favicon.ico",
	"/sitemap", "/feed", "/rss", "/search", "/moments", "/archives",
	"/tags", "/categories", "/links", "/nav", "/login", "/logout",
	"/webhooks", "/newsletter",
}

func redirectError(code, message string) error {
	return &RedirectError{Code: code, Message: message}
}

func normalizeRedirectPath(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") || len(raw) > 500 {
		return "", false
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f || r == '?' || r == '#' || r == '\\' || r == ' ' || r == '%' {
			return "", false
		}
	}
	if strings.Contains(raw, "//") {
		return "", false
	}
	cleaned := path.Clean(raw)
	if cleaned == "." || cleaned == "" {
		return "", false
	}
	if cleaned != "/" && strings.HasSuffix(raw, "/") {
		// Normalize a single trailing slash; reject odd repeated slash forms.
		if strings.HasSuffix(cleaned, "/") {
			return "", false
		}
	}
	// Reject dot-segment tricks (path.Clean would silently change them).
	if raw != "/" && cleaned != strings.TrimSuffix(raw, "/") {
		return "", false
	}
	if strings.Contains(cleaned, "..") {
		return "", false
	}
	return cleaned, true
}

func isReservedRedirectPath(p string) bool {
	for _, prefix := range redirectReservedPrefixes {
		if p == prefix || strings.HasPrefix(p, prefix+"/") {
			return true
		}
	}
	return p == "/" || p == "/post" || p == "/page"
}

func (s *Store) redirectPathHasContent(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, p string) (bool, error) {
	var slug, table string
	switch {
	case strings.HasPrefix(p, "/post/"):
		slug = strings.TrimPrefix(p, "/post/")
		table = "posts"
	case strings.HasPrefix(p, "/page/"):
		slug = strings.TrimPrefix(p, "/page/")
		table = "pages"
	default:
		return false, nil
	}
	if slug == "" || strings.Contains(slug, "/") {
		return false, nil
	}
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table+` WHERE slug = ? AND deleted_at = 0`, slug).Scan(&n)
	return n > 0, err
}

func (s *Store) validateRedirectTx(ctx context.Context, source, target string, excludeID int64) (string, string, error) {
	source, ok := normalizeRedirectPath(source)
	if !ok {
		return "", "", redirectError("invalid_source", "源路径格式不正确")
	}
	if isReservedRedirectPath(source) {
		return "", "", redirectError("reserved_source", "源路径为系统保留路径")
	}
	target, ok = normalizeRedirectPath(target)
	if !ok || target == "" {
		return "", "", redirectError("invalid_target", "目标路径格式不正确")
	}
	if source == target {
		return "", "", redirectError("self_redirect", "源路径和目标路径不能相同")
	}
	// Decode already performed by callers; use URL path for space rejection.
	if _, err := url.ParseRequestURI(source); err != nil {
		return "", "", redirectError("invalid_source", "源路径格式不正确")
	}
	occupied, err := s.redirectPathHasContent(ctx, s.db, source)
	if err != nil {
		return "", "", err
	}
	if occupied {
		return "", "", redirectError("source_conflict", "源路径已被现有内容占用")
	}
	// Reject a cycle by following the target chain.
	cur := target
	visited := map[string]bool{source: true}
	for i := 0; i < 64; i++ {
		if cur == source {
			return "", "", redirectError("redirect_cycle", "重定向会形成循环")
		}
		if visited[cur] {
			return "", "", redirectError("redirect_cycle", "重定向会形成循环")
		}
		visited[cur] = true
		if occupied, err := s.redirectPathHasContent(ctx, s.db, cur); err != nil {
			return "", "", err
		} else if occupied {
			break
		}
		var next string
		var id int64
		err := s.db.QueryRowContext(ctx, `SELECT id, target FROM redirects WHERE source = ?`, cur).Scan(&id, &next)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return "", "", err
		}
		if id == excludeID {
			break
		}
		cur = next
	}
	return source, target, nil
}

// ListRedirects returns redirects with optional search and pagination.
func (s *Store) ListRedirects(ctx context.Context, query string, page, limit int) ([]Redirect, PageMeta, error) {
	page, limit = NormalizePage(page, limit)
	where := "1=1"
	args := []any{}
	if q := strings.TrimSpace(query); q != "" {
		where = "(LOWER(source) LIKE ? OR LOWER(target) LIKE ?)"
		like := "%" + strings.ToLower(q) + "%"
		args = append(args, like, like)
	}
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM redirects WHERE `+where, args...).Scan(&total); err != nil {
		return nil, PageMeta{}, err
	}
	args = append(args, limit, (page-1)*limit)
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, source, target, auto, hits, last_hit_at, created_at, updated_at
		FROM redirects WHERE `+where+` ORDER BY updated_at DESC, id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, PageMeta{}, err
	}
	defer rows.Close()
	out := []Redirect{}
	for rows.Next() {
		var r Redirect
		var auto int
		if err := rows.Scan(&r.ID, &r.Source, &r.Target, &auto, &r.Hits, &r.LastHitAt, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, PageMeta{}, err
		}
		r.Auto = auto != 0
		out = append(out, r)
	}
	return out, PageMeta{Page: page, Limit: limit, Total: total, TotalPages: PageCount(total, limit)}, rows.Err()
}

func (s *Store) GetRedirect(ctx context.Context, id int64) (*Redirect, error) {
	var r Redirect
	var auto int
	err := s.db.QueryRowContext(ctx, `
		SELECT id, source, target, auto, hits, last_hit_at, created_at, updated_at
		FROM redirects WHERE id = ?`, id).Scan(&r.ID, &r.Source, &r.Target, &auto, &r.Hits, &r.LastHitAt, &r.CreatedAt, &r.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	r.Auto = auto != 0
	return &r, nil
}

// CreateRedirect validates and inserts a manual redirect rule.
func (s *Store) CreateRedirect(ctx context.Context, source, target string) (*Redirect, error) {
	source, target, err := s.validateRedirectTx(ctx, source, target, 0)
	if err != nil {
		return nil, err
	}
	var existing int
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM redirects WHERE source = ?`, source).Scan(&existing)
	if err != nil {
		return nil, err
	}
	if existing > 0 {
		return nil, redirectError("redirect_exists", "该源路径的重定向规则已存在")
	}
	now := time.Now().Unix()
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO redirects (source, target, auto, hits, last_hit_at, created_at, updated_at)
		VALUES (?, ?, 0, 0, 0, ?, ?)`, source, target, now, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetRedirect(ctx, id)
}

// UpdateRedirect edits an existing rule after validating conflicts and cycles.
func (s *Store) UpdateRedirect(ctx context.Context, id int64, source, target string) (*Redirect, error) {
	if _, err := s.GetRedirect(ctx, id); err != nil {
		return nil, err
	}
	source, target, err := s.validateRedirectTx(ctx, source, target, id)
	if err != nil {
		return nil, err
	}
	var existing int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM redirects WHERE source = ? AND id <> ?`, source, id).Scan(&existing); err != nil {
		return nil, err
	}
	if existing > 0 {
		return nil, redirectError("redirect_exists", "该源路径的重定向规则已存在")
	}
	_, err = s.db.ExecContext(ctx, `UPDATE redirects SET source = ?, target = ?, updated_at = ? WHERE id = ?`,
		source, target, time.Now().Unix(), id)
	if err != nil {
		return nil, err
	}
	return s.GetRedirect(ctx, id)
}

// DeleteRedirect removes a redirect rule.
func (s *Store) DeleteRedirect(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM redirects WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ResolveRedirect finds an active redirect for a public path and increments hits.
func (s *Store) ResolveRedirect(ctx context.Context, source string) (*Redirect, error) {
	normalized, ok := normalizeRedirectPath(source)
	if !ok {
		return nil, ErrNotFound
	}
	var r Redirect
	var auto int
	err := s.db.QueryRowContext(ctx, `
		SELECT id, source, target, auto, hits, last_hit_at, created_at, updated_at
		FROM redirects WHERE source = ?`, normalized).
		Scan(&r.ID, &r.Source, &r.Target, &auto, &r.Hits, &r.LastHitAt, &r.CreatedAt, &r.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	r.Auto = auto != 0
	if r.Auto {
		active, err := s.redirectTargetActive(ctx, r.Target)
		if err != nil {
			return nil, err
		}
		if !active {
			return nil, ErrNotFound
		}
	}
	now := time.Now().Unix()
	if _, err := s.db.ExecContext(ctx, `UPDATE redirects SET hits = hits + 1, last_hit_at = ? WHERE id = ?`, now, r.ID); err != nil {
		return nil, err
	}
	r.Hits++
	r.LastHitAt = now
	return &r, nil
}

func (s *Store) redirectTargetActive(ctx context.Context, target string) (bool, error) {
	switch {
	case strings.HasPrefix(target, "/post/"):
		slug := strings.TrimPrefix(target, "/post/")
		var n int
		now := time.Now().Unix()
		err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM posts WHERE slug = ? AND deleted_at = 0 AND status = 'published' AND hidden = 0 AND published_at <= ?`, slug, now).Scan(&n)
		return n > 0, err
	case strings.HasPrefix(target, "/page/"):
		slug := strings.TrimPrefix(target, "/page/")
		var n int
		err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM pages WHERE slug = ? AND deleted_at = 0 AND status = 'published' AND hidden = 0`, slug).Scan(&n)
		return n > 0, err
	default:
		return false, nil
	}
}

// recordAutoRedirectTx records a slug change inside the caller's transaction,
// without overriding a manual rule and merging chains of automatic rules.
func (s *Store) recordAutoRedirectTx(ctx context.Context, tx *sql.Tx, from, to string) error {
	from, ok1 := normalizeRedirectPath(from)
	to, ok2 := normalizeRedirectPath(to)
	if !ok1 || !ok2 || from == to || isReservedRedirectPath(from) {
		return nil
	}
	var existingID int64
	var existingAuto int
	err := tx.QueryRowContext(ctx, `SELECT id, auto FROM redirects WHERE source = ?`, from).Scan(&existingID, &existingAuto)
	exists := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if exists && existingAuto == 0 {
		return nil // manual rules always win
	}
	// Resolve any existing redirect chain starting at the new target so old
	// links jump straight to the final destination in one hop.
	final := to
	visited := map[string]bool{from: true}
	for i := 0; i < 64; i++ {
		if occupied, err := s.redirectPathHasContent(ctx, tx, final); err != nil {
			return err
		} else if occupied {
			break
		}
		var next string
		var id int64
		err := tx.QueryRowContext(ctx, `SELECT id, target FROM redirects WHERE source = ?`, final).Scan(&id, &next)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return err
		}
		if id == existingID || visited[next] {
			break
		}
		visited[next] = true
		final = next
	}
	if final == from || visited[final] && final != to {
		return nil
	}
	now := time.Now().Unix()
	if exists {
		if _, err := tx.ExecContext(ctx, `UPDATE redirects SET target = ?, updated_at = ? WHERE id = ?`, final, now, existingID); err != nil {
			return err
		}
	} else {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO redirects (source, target, auto, hits, last_hit_at, created_at, updated_at)
			VALUES (?, ?, 1, 0, 0, ?, ?)`, from, final, now, now); err != nil {
			return err
		}
	}
	// Merge auto rules that pointed at the old path, without creating self loops.
	if _, err := tx.ExecContext(ctx, `UPDATE redirects SET target = ?, updated_at = ? WHERE auto = 1 AND target = ? AND source <> ? AND source <> ?`,
		final, now, from, from, final); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM redirects WHERE auto = 1 AND source = target`); err != nil {
		return err
	}
	return nil
}

// FollowRedirect resolves chained rules to their final destination for callers
// that want to flatten manual+auto chains in one response. Returns the input
// path when no rule applies.
func (s *Store) FollowRedirect(ctx context.Context, target string) string {
	cur := target
	seen := map[string]bool{cur: true}
	for i := 0; i < 16; i++ {
		normalized, ok := normalizeRedirectPath(cur)
		if !ok {
			return cur
		}
		var next string
		err := s.db.QueryRowContext(ctx, `SELECT target FROM redirects WHERE source = ?`, normalized).Scan(&next)
		if errors.Is(err, sql.ErrNoRows) {
			return cur
		}
		if err != nil {
			return cur
		}
		if occupied, err := s.redirectPathHasContent(ctx, s.db, normalized); err == nil && occupied {
			return cur
		}
		if seen[next] {
			return cur
		}
		seen[next] = true
		cur = next
	}
	return cur
}

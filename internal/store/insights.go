package store

import (
	"context"
	"time"
)

// Insights compiles the local dashboard statistics in one call. It deliberately
// uses a few simple queries instead of a warehouse so a self-hosted SQLite
// instance stays fast.
func (s *Store) Insights(ctx context.Context) (Insights, error) {
	var out Insights
	out.Monthly = []MonthCount{}
	out.Yearly = []YearCount{}
	out.Categories = []NameCount{}
	out.Tags = []NameCount{}
	out.TopPosts = []TopPost{}
	out.TopCommented = []TopPost{}
	out.TopCommenters = []TopCommenter{}

	wordExpr := `COALESCE(SUM(LENGTH(content)), 0)`
	if s.dialect == "mysql" {
		wordExpr = `COALESCE(SUM(CHAR_LENGTH(content)), 0)`
	}
	counts := []struct {
		query string
		dst   *int64
	}{
		{`SELECT COUNT(*) FROM posts WHERE deleted_at = 0 AND status = 'published'`, &out.Totals.Posts},
		{`SELECT COUNT(*) FROM posts WHERE deleted_at = 0 AND status = 'draft'`, &out.Totals.Drafts},
		{`SELECT ` + wordExpr + ` FROM posts WHERE deleted_at = 0 AND status = 'published'`, &out.Totals.Words},
		{`SELECT COUNT(*) FROM categories`, &out.Totals.Categories},
		{`SELECT COUNT(*) FROM tags`, &out.Totals.Tags},
		{`SELECT COUNT(*) FROM comments`, &out.Totals.Comments},
		{`SELECT COUNT(*) FROM links WHERE status = 'approved'`, &out.Totals.Links},
		{`SELECT COALESCE(SUM(views), 0) FROM posts WHERE deleted_at = 0 AND status = 'published'`, &out.Totals.Views},
		{`SELECT COUNT(*) FROM media`, &out.Totals.Media},
		{`SELECT COUNT(*) FROM monitors WHERE enabled = 1 AND is_up = 1`, &out.Totals.MonitorUp},
		{`SELECT COUNT(*) FROM monitors WHERE enabled = 1 AND is_up = 0 AND last_checked_at > 0`, &out.Totals.MonitorDown},
	}
	for _, c := range counts {
		if err := s.db.QueryRowContext(ctx, c.query).Scan(c.dst); err != nil {
			return out, err
		}
	}

	// Publication trend: read timestamps and bucket them in Go so SQLite and
	// MySQL produce identical buckets without timezone-specific SQL functions.
	rows, err := s.db.QueryContext(ctx, `SELECT published_at FROM posts WHERE deleted_at = 0 AND status = 'published' AND published_at > 0`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	monthly := map[string]int64{}
	yearly := map[int]int64{}
	for rows.Next() {
		var ts int64
		if err := rows.Scan(&ts); err != nil {
			return out, err
		}
		t := time.Unix(ts, 0).In(time.Local)
		monthly[t.Format("2006-01")]++
		yearly[t.Year()]++
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	now := time.Now().In(time.Local)
	for i := 11; i >= 0; i-- {
		key := now.AddDate(0, -i, 0).Format("2006-01")
		out.Monthly = append(out.Monthly, MonthCount{Month: key, Count: monthly[key]})
	}
	for i := 5; i >= 0; i-- {
		year := now.AddDate(-i, 0, 0).Year()
		out.Yearly = append(out.Yearly, YearCount{Year: year, Count: yearly[year]})
	}

	if out.Categories, err = s.nameCounts(ctx, `
		SELECT c.name, COUNT(*) AS total FROM categories c
		JOIN posts p ON p.category_id = c.id AND p.deleted_at = 0 AND p.status = 'published'
		GROUP BY c.id, c.name ORDER BY total DESC LIMIT 12`); err != nil {
		return out, err
	}
	if out.Tags, err = s.nameCounts(ctx, `
		SELECT t.name, COUNT(*) AS total FROM tags t
		JOIN post_tags pt ON pt.tag_id = t.id
		JOIN posts p ON p.id = pt.post_id AND p.deleted_at = 0 AND p.status = 'published'
		GROUP BY t.id, t.name ORDER BY total DESC LIMIT 12`); err != nil {
		return out, err
	}

	rows, err = s.db.QueryContext(ctx, `
		SELECT p.id, p.title, p.slug, p.views,
			(SELECT COUNT(*) FROM comments c WHERE c.post_id = p.id AND c.status = 'approved') AS comments
		FROM posts p WHERE p.deleted_at = 0 AND p.status = 'published'
		ORDER BY p.views DESC, p.id ASC LIMIT 10`)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var p TopPost
		if err := rows.Scan(&p.ID, &p.Title, &p.Slug, &p.Views, &p.Comments); err != nil {
			rows.Close()
			return out, err
		}
		out.TopPosts = append(out.TopPosts, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}

	rows, err = s.db.QueryContext(ctx, `
		SELECT p.id, p.title, p.slug, p.views, COUNT(c.id) AS comments
		FROM posts p JOIN comments c ON c.post_id = p.id AND c.status = 'approved'
		WHERE p.deleted_at = 0 AND p.status = 'published'
		GROUP BY p.id, p.title, p.slug, p.views
		ORDER BY comments DESC, p.views DESC LIMIT 10`)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var p TopPost
		if err := rows.Scan(&p.ID, &p.Title, &p.Slug, &p.Views, &p.Comments); err != nil {
			rows.Close()
			return out, err
		}
		out.TopCommented = append(out.TopCommented, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}

	rows, err = s.db.QueryContext(ctx, `
		SELECT name, COUNT(*) AS total FROM comments
		WHERE status = 'approved' AND name <> ''
		GROUP BY name ORDER BY total DESC, name ASC LIMIT 10`)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var c TopCommenter
		if err := rows.Scan(&c.Name, &c.Count); err != nil {
			rows.Close()
			return out, err
		}
		out.TopCommenters = append(out.TopCommenters, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}

	out.Monitor, err = s.MonitorUptime(ctx, time.Now().AddDate(0, 0, -7).Unix())
	if err != nil {
		return out, err
	}
	return out, nil
}

func (s *Store) nameCounts(ctx context.Context, query string) ([]NameCount, error) {
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NameCount{}
	for rows.Next() {
		var n NameCount
		if err := rows.Scan(&n.Name, &n.Count); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

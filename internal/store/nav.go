package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// ---------------- Navigation groups ----------------

// ListNavGroups returns every navigation group with its items.
func (s *Store) ListNavGroups(ctx context.Context) ([]NavGroup, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, slug, description, sort, collapsed, created_at, updated_at
		FROM nav_groups ORDER BY sort ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NavGroup{}
	index := map[int64]int{}
	for rows.Next() {
		var g NavGroup
		if err := rows.Scan(&g.ID, &g.Name, &g.Slug, &g.Description, &g.Sort, &g.Collapsed, &g.CreatedAt, &g.UpdatedAt); err != nil {
			return nil, err
		}
		g.Items = []NavItem{}
		out = append(out, g)
		index[g.ID] = len(out) - 1
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}
	items, err := s.db.QueryContext(ctx, `
		SELECT id, group_id, name, description, url, icon, sort, created_at, updated_at
		FROM nav_items ORDER BY sort ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer items.Close()
	for items.Next() {
		var it NavItem
		if err := items.Scan(&it.ID, &it.GroupID, &it.Name, &it.Description, &it.URL, &it.Icon, &it.Sort, &it.CreatedAt, &it.UpdatedAt); err != nil {
			return nil, err
		}
		if i, ok := index[it.GroupID]; ok {
			out[i].Items = append(out[i].Items, it)
		}
	}
	return out, items.Err()
}

// GetNavGroupBySlug returns one group with items.
func (s *Store) GetNavGroupBySlug(ctx context.Context, slug string) (*NavGroup, error) {
	var g NavGroup
	err := s.db.QueryRowContext(ctx, `
		SELECT id, name, slug, description, sort, collapsed, created_at, updated_at
		FROM nav_groups WHERE slug = ?`, slug).
		Scan(&g.ID, &g.Name, &g.Slug, &g.Description, &g.Sort, &g.Collapsed, &g.CreatedAt, &g.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	g.Items = []NavItem{}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, group_id, name, description, url, icon, sort, created_at, updated_at
		FROM nav_items WHERE group_id = ? ORDER BY sort ASC, id ASC`, g.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var it NavItem
		if err := rows.Scan(&it.ID, &it.GroupID, &it.Name, &it.Description, &it.URL, &it.Icon, &it.Sort, &it.CreatedAt, &it.UpdatedAt); err != nil {
			return nil, err
		}
		g.Items = append(g.Items, it)
	}
	return &g, rows.Err()
}

// CreateNavGroup inserts a group.
func (s *Store) CreateNavGroup(ctx context.Context, name, slug, description string, collapsed bool) (*NavGroup, error) {
	now := time.Now().Unix()
	if strings.TrimSpace(slug) == "" {
		slug = LooseSlug(name)
	}
	slug, err := s.uniqueSlug(ctx, "nav_groups", LooseSlug(slug), 0)
	if err != nil {
		return nil, err
	}
	var next int
	_ = s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(sort), 0) + 1 FROM nav_groups`).Scan(&next)
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO nav_groups (name, slug, description, sort, collapsed, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		strings.TrimSpace(name), slug, strings.TrimSpace(description), next, collapsed, now, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &NavGroup{ID: id, Name: name, Slug: slug, Description: description, Sort: next, Collapsed: collapsed, CreatedAt: now, UpdatedAt: now, Items: []NavItem{}}, nil
}

// UpdateNavGroup updates a group.
func (s *Store) UpdateNavGroup(ctx context.Context, id int64, name, slug, description string, collapsed *bool, sort *int) (*NavGroup, error) {
	var current NavGroup
	err := s.db.QueryRowContext(ctx, `
		SELECT id, name, slug, description, sort, collapsed, created_at, updated_at
		FROM nav_groups WHERE id = ?`, id).
		Scan(&current.ID, &current.Name, &current.Slug, &current.Description, &current.Sort, &current.Collapsed, &current.CreatedAt, &current.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(name) != "" {
		current.Name = strings.TrimSpace(name)
	}
	if strings.TrimSpace(slug) != "" {
		unique, err := s.uniqueSlug(ctx, "nav_groups", LooseSlug(slug), id)
		if err != nil {
			return nil, err
		}
		current.Slug = unique
	}
	current.Description = strings.TrimSpace(description)
	if collapsed != nil {
		current.Collapsed = *collapsed
	}
	if sort != nil {
		current.Sort = *sort
	}
	now := time.Now().Unix()
	_, err = s.db.ExecContext(ctx, `
		UPDATE nav_groups SET name = ?, slug = ?, description = ?, sort = ?, collapsed = ?, updated_at = ? WHERE id = ?`,
		current.Name, current.Slug, current.Description, current.Sort, current.Collapsed, now, id)
	if err != nil {
		return nil, err
	}
	s.syncNavGroupSearchBestEffort(ctx, id)
	return s.GetNavGroupBySlug(ctx, current.Slug)
}

// DeleteNavGroup removes a group; items are removed by the foreign key.
func (s *Store) DeleteNavGroup(ctx context.Context, id int64) error {
	itemIDs := s.navItemIDsForSearch(ctx, id)
	res, err := s.db.ExecContext(ctx, `DELETE FROM nav_groups WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	for _, itemID := range itemIDs {
		s.syncSearchDocumentBestEffort(ctx, "nav", itemID)
	}
	return nil
}

// ---------------- Navigation items ----------------

// GetNavItem returns a single item.
func (s *Store) GetNavItem(ctx context.Context, id int64) (*NavItem, error) {
	var it NavItem
	err := s.db.QueryRowContext(ctx, `
		SELECT id, group_id, name, description, url, icon, sort, created_at, updated_at
		FROM nav_items WHERE id = ?`, id).
		Scan(&it.ID, &it.GroupID, &it.Name, &it.Description, &it.URL, &it.Icon, &it.Sort, &it.CreatedAt, &it.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &it, err
}

// CreateNavItem inserts an item.
func (s *Store) CreateNavItem(ctx context.Context, in NavItemInput) (*NavItem, error) {
	now := time.Now().Unix()
	var next int
	_ = s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(sort), 0) + 1 FROM nav_items WHERE group_id = ?`, in.GroupID).Scan(&next)
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO nav_items (group_id, name, description, url, icon, sort, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		in.GroupID, strings.TrimSpace(in.Name), strings.TrimSpace(in.Description), strings.TrimSpace(in.URL),
		strings.TrimSpace(in.Icon), next, now, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	s.syncSearchDocumentBestEffort(ctx, "nav", id)
	return s.GetNavItem(ctx, id)
}

// UpdateNavItem updates an item.
func (s *Store) UpdateNavItem(ctx context.Context, id int64, in NavItemInput) (*NavItem, error) {
	current, err := s.GetNavItem(ctx, id)
	if err != nil {
		return nil, err
	}
	if in.GroupID > 0 {
		current.GroupID = in.GroupID
	}
	current.Name = strings.TrimSpace(in.Name)
	current.Description = strings.TrimSpace(in.Description)
	current.URL = strings.TrimSpace(in.URL)
	current.Icon = strings.TrimSpace(in.Icon)
	if in.Sort > 0 {
		current.Sort = in.Sort
	}
	_, err = s.db.ExecContext(ctx, `
		UPDATE nav_items SET group_id = ?, name = ?, description = ?, url = ?, icon = ?, sort = ?, updated_at = ? WHERE id = ?`,
		current.GroupID, current.Name, current.Description, current.URL, current.Icon, current.Sort, time.Now().Unix(), id)
	if err != nil {
		return nil, err
	}
	s.syncSearchDocumentBestEffort(ctx, "nav", id)
	return s.GetNavItem(ctx, id)
}

// DeleteNavItem removes an item.
func (s *Store) DeleteNavItem(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM nav_items WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	s.syncSearchDocumentBestEffort(ctx, "nav", id)
	return nil
}

// ReorderNav applies new sort values for groups then items.
func (s *Store) ReorderNav(ctx context.Context, in NavReorder) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	now := time.Now().Unix()
	for i, id := range in.GroupIDs {
		if _, err := tx.ExecContext(ctx, `UPDATE nav_groups SET sort = ?, updated_at = ? WHERE id = ?`, i+1, now, id); err != nil {
			return err
		}
	}
	for i, id := range in.ItemIDs {
		if _, err := tx.ExecContext(ctx, `UPDATE nav_items SET sort = ?, updated_at = ? WHERE id = ?`, i+1, now, id); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return nil
}

// SeedNavDefaults is used by the setup wizard to prefill a friendly nav page.
func (s *Store) SeedNavDefaults(ctx context.Context) error {
	groups, err := s.ListNavGroups(ctx)
	if err != nil || len(groups) > 0 {
		return err
	}
	group, err := s.CreateNavGroup(ctx, "常用推荐", "common", "常用工具与服务", false)
	if err != nil {
		return err
	}
	seed := []NavItemInput{
		{GroupID: group.ID, Name: "Cloudflare", URL: "https://www.cloudflare.com", Description: "CDN 与 DNS"},
		{GroupID: group.ID, Name: "GitHub", URL: "https://github.com", Description: "代码托管"},
		{GroupID: group.ID, Name: "DeepSeek", URL: "https://www.deepseek.com", Description: "大模型"},
	}
	for _, in := range seed {
		if _, err := s.CreateNavItem(ctx, in); err != nil {
			return err
		}
	}
	return nil
}

package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

const notificationTemplateColumns = `scene, subject, html, bark_title, bark_body, bark_group, bark_icon, bark_sound, updated_at`

func scanNotificationTemplate(sc rowScanner) (*NotificationTemplate, error) {
	var t NotificationTemplate
	err := sc.Scan(&t.Scene, &t.Subject, &t.HTML, &t.BarkTitle, &t.BarkBody, &t.BarkGroup, &t.BarkIcon, &t.BarkSound, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// ListNotificationTemplates returns all configured notification scenes.
func (s *Store) ListNotificationTemplates(ctx context.Context) ([]NotificationTemplate, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+notificationTemplateColumns+` FROM notification_templates ORDER BY scene ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NotificationTemplate{}
	for rows.Next() {
		t, err := scanNotificationTemplate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

// GetNotificationTemplate returns one scene.
func (s *Store) GetNotificationTemplate(ctx context.Context, scene string) (*NotificationTemplate, error) {
	return scanNotificationTemplate(s.db.QueryRowContext(ctx, `SELECT `+notificationTemplateColumns+` FROM notification_templates WHERE scene = ?`, scene))
}

// SaveNotificationTemplate inserts or replaces one scene.
func (s *Store) SaveNotificationTemplate(ctx context.Context, t NotificationTemplate) error {
	now := time.Now().Unix()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO notification_templates (scene, subject, html, bark_title, bark_body, bark_group, bark_icon, bark_sound, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(scene) DO UPDATE SET
			subject = excluded.subject, html = excluded.html,
			bark_title = excluded.bark_title, bark_body = excluded.bark_body,
			bark_group = excluded.bark_group, bark_icon = excluded.bark_icon,
			bark_sound = excluded.bark_sound, updated_at = excluded.updated_at`,
		t.Scene, t.Subject, t.HTML, t.BarkTitle, t.BarkBody, t.BarkGroup, t.BarkIcon, t.BarkSound, now)
	if err == nil {
		return nil
	}
	// MySQL has no ON CONFLICT clause.
	if s.dialect == "mysql" {
		_, err = s.db.ExecContext(ctx, `
			INSERT INTO notification_templates (scene, subject, html, bark_title, bark_body, bark_group, bark_icon, bark_sound, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON DUPLICATE KEY UPDATE
				subject = VALUES(subject), html = VALUES(html),
				bark_title = VALUES(bark_title), bark_body = VALUES(bark_body),
				bark_group = VALUES(bark_group), bark_icon = VALUES(bark_icon),
				bark_sound = VALUES(bark_sound), updated_at = VALUES(updated_at)`,
			t.Scene, t.Subject, t.HTML, t.BarkTitle, t.BarkBody, t.BarkGroup, t.BarkIcon, t.BarkSound, now)
	}
	return err
}

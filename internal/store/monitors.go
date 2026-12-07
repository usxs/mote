package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

const monitorLogRetention = 7 * 24 * time.Hour

func scanMonitor(sc rowScanner) (*Monitor, error) {
	var m Monitor
	err := sc.Scan(
		&m.ID, &m.Name, &m.URL, &m.IntervalSec, &m.TimeoutSec, &m.Enabled,
		&m.LastStatus, &m.IsUp, &m.LastLatencyMS, &m.LastCheckedAt,
		&m.CreatedAt, &m.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

const monitorColumns = `id, name, url, interval_sec, timeout_sec, enabled, last_status, is_up, last_latency_ms, last_checked_at, created_at, updated_at`

// ListMonitors returns every monitor, newest first.
func (s *Store) ListMonitors(ctx context.Context) ([]Monitor, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+monitorColumns+` FROM monitors ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Monitor
	for rows.Next() {
		m, err := scanMonitor(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		s.decorateMonitor(ctx, &out[i])
	}
	if out == nil {
		out = []Monitor{}
	}
	return out, nil
}

// EnabledMonitors returns monitors that may be due for a scheduled check.
func (s *Store) EnabledMonitors(ctx context.Context) ([]Monitor, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+monitorColumns+` FROM monitors WHERE enabled = 1 ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Monitor{}
	for rows.Next() {
		m, err := scanMonitor(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

func (s *Store) decorateMonitor(ctx context.Context, m *Monitor) {
	now := time.Now()
	for _, window := range []struct {
		dst *float64
		dur time.Duration
	}{
		{&m.Uptime24h, 24 * time.Hour},
		{&m.Uptime7d, 7 * 24 * time.Hour},
	} {
		var total, up int64
		_ = s.db.QueryRowContext(ctx, `
			SELECT COUNT(*), COALESCE(SUM(is_up), 0) FROM monitor_logs
			WHERE monitor_id = ? AND checked_at >= ?`, m.ID, now.Add(-window.dur).Unix()).Scan(&total, &up)
		if total > 0 {
			*window.dst = roundPercent(float64(up) / float64(total) * 100)
		}
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT is_up FROM monitor_logs WHERE monitor_id = ? ORDER BY checked_at DESC, id DESC LIMIT 30`, m.ID)
	if err != nil {
		return
	}
	defer rows.Close()
	var recent []int
	for rows.Next() {
		var up bool
		if err := rows.Scan(&up); err != nil {
			return
		}
		if up {
			recent = append(recent, 1)
		} else {
			recent = append(recent, 0)
		}
	}
	for i, j := 0, len(recent)-1; i < j; i, j = i+1, j-1 {
		recent[i], recent[j] = recent[j], recent[i]
	}
	m.Recent = recent
}

func roundPercent(v float64) float64 {
	return float64(int64(v*100+0.5)) / 100
}

// GetMonitor returns a single monitor.
func (s *Store) GetMonitor(ctx context.Context, id int64) (*Monitor, error) {
	m, err := scanMonitor(s.db.QueryRowContext(ctx, `SELECT `+monitorColumns+` FROM monitors WHERE id = ?`, id))
	if err != nil {
		return nil, err
	}
	s.decorateMonitor(ctx, m)
	return m, nil
}

// CreateMonitor inserts a monitor.
func (s *Store) CreateMonitor(ctx context.Context, in MonitorInput) (*Monitor, error) {
	now := time.Now().Unix()
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO monitors (name, url, interval_sec, timeout_sec, enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		in.Name, in.URL, in.IntervalSec, in.TimeoutSec, in.Enabled, now, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetMonitor(ctx, id)
}

// UpdateMonitor replaces the editable monitor fields. Historical results are
// kept when the URL changes so uptime history stays continuous.
func (s *Store) UpdateMonitor(ctx context.Context, id int64, in MonitorInput) (*Monitor, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE monitors SET name = ?, url = ?, interval_sec = ?, timeout_sec = ?, enabled = ?, updated_at = ?
		WHERE id = ?`,
		in.Name, in.URL, in.IntervalSec, in.TimeoutSec, in.Enabled, time.Now().Unix(), id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := s.GetMonitor(ctx, id); err != nil {
			return nil, err
		}
	}
	return s.GetMonitor(ctx, id)
}

// DeleteMonitor removes a monitor and its logs.
func (s *Store) DeleteMonitor(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM monitor_logs WHERE monitor_id = ?`, id); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM monitors WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

// RecordMonitorResult stores the latest result and appends a log entry. Logs
// older than seven days are pruned in the same transaction.
func (s *Store) RecordMonitorResult(ctx context.Context, id int64, statusCode int, isUp bool, latencyMS int64, errMsg string) (*Monitor, error) {
	now := time.Now().Unix()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `
		UPDATE monitors SET last_status = ?, is_up = ?, last_latency_ms = ?, last_checked_at = ?, updated_at = ?
		WHERE id = ?`, statusCode, isUp, latencyMS, now, now, id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		// MySQL reports zero affected rows when the values did not change, so
		// verify existence instead of treating that as a missing monitor.
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM monitors WHERE id = ?`, id).Scan(&exists); err != nil {
			return nil, err
		}
		if exists == 0 {
			return nil, ErrNotFound
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO monitor_logs (monitor_id, status_code, is_up, latency_ms, error_msg, checked_at)
		VALUES (?, ?, ?, ?, ?, ?)`, id, statusCode, isUp, latencyMS, errMsg, now); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM monitor_logs WHERE monitor_id = ? AND checked_at < ?`,
		id, time.Now().Add(-monitorLogRetention).Unix()); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetMonitor(ctx, id)
}

// CleanupMonitorLogs prunes old checks for all monitors.
func (s *Store) CleanupMonitorLogs(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM monitor_logs WHERE checked_at < ?`,
		time.Now().Add(-monitorLogRetention).Unix())
	return err
}

// ListMonitorLogs returns recent checks, newest first.
func (s *Store) ListMonitorLogs(ctx context.Context, monitorID int64, limit int) ([]MonitorLog, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, monitor_id, status_code, is_up, latency_ms, error_msg, checked_at
		FROM monitor_logs WHERE monitor_id = ? ORDER BY checked_at DESC, id DESC LIMIT ?`, monitorID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MonitorLog{}
	for rows.Next() {
		var l MonitorLog
		if err := rows.Scan(&l.ID, &l.MonitorID, &l.StatusCode, &l.IsUp, &l.LatencyMS, &l.ErrorMsg, &l.CheckedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// MonitorUptime aggregates availability since the given timestamp.
func (s *Store) MonitorUptime(ctx context.Context, since int64) (MonitorUptime, error) {
	var u MonitorUptime
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*), COALESCE(SUM(is_up), 0), COALESCE(AVG(latency_ms), 0)
		FROM monitor_logs WHERE checked_at >= ?`, since).Scan(&u.TotalChecks, &u.UpChecks, &u.AvgLatency)
	if err != nil {
		return u, err
	}
	if u.TotalChecks > 0 {
		u.Uptime = roundPercent(float64(u.UpChecks) / float64(u.TotalChecks) * 100)
	}
	return u, nil
}

package autobackup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/usxs/mote/internal/backup"
)

var (
	ErrBusy           = errors.New("backup_busy")
	ErrRestorePending = errors.New("restore_pending")
	ErrInvalidName    = errors.New("invalid_backup_name")
	ErrNotFound       = errors.New("backup_not_found")
	ErrClosed         = errors.New("manager_closed")
)

const (
	PhaseIdle           = "idle"
	PhaseCreatingLocal  = "creating_local"
	PhasePruningLocal   = "pruning_local"
	PhaseUploading      = "uploading"
	PhaseWaitingRetry   = "waiting_retry"
	PhasePruningRemote  = "pruning_remote"
	DefaultTickInterval = 30 * time.Second
	DefaultJobTimeout   = 30 * time.Minute
)

// DefaultRetryDelays are the waits between upload attempts. A job makes at
// most three upload attempts (initial + two retries).
var DefaultRetryDelays = []time.Duration{time.Minute, 5 * time.Minute}

type State struct {
	LastBackupAt     int64  `json:"last_backup_at,omitempty"`
	LastBackupResult string `json:"last_backup_result,omitempty"`
	LastBackupFile   string `json:"last_backup_file,omitempty"`
	LastBackupSize   int64  `json:"last_backup_size,omitempty"`
	LastBackupError  string `json:"last_backup_error,omitempty"`
	LastUploadAt     int64  `json:"last_upload_at,omitempty"`
	LastUploadResult string `json:"last_upload_result,omitempty"`
	LastUploadRemote string `json:"last_upload_remote,omitempty"`
	LastUploadError  string `json:"last_upload_error,omitempty"`
	LastError        string `json:"last_error,omitempty"`
	LastErrorPhase   string `json:"last_error_phase,omitempty"`
	LastErrorAt      int64  `json:"last_error_at,omitempty"`
	CleanupWarning   string `json:"cleanup_warning,omitempty"`
	NextRunAt        int64  `json:"next_run_at,omitempty"`
}

type StateView struct {
	State
	Running bool   `json:"running"`
	Phase   string `json:"phase"`
}

type Snapshot struct {
	Config   Config
	State    StateView
	Timezone string
}

type Meta struct {
	DataDir   string
	SiteTitle string
	Timezone  string
}

type SettingStore interface {
	Setting(key, fallback string) string
	SetSettings(ctx context.Context, values map[string]string) error
}

type FailureInfo struct {
	File       string
	Phase      string
	RemoteType string
	Err        error
	OccurredAt time.Time
	SiteTitle  string
	Timezone   string
}

type Notifier func(ctx context.Context, info FailureInfo) error

type ManagerOptions struct {
	Store         SettingStore
	Meta          func() Meta
	Backup        func(ctx context.Context, w io.Writer) error
	Notifier      Notifier
	RemoteFactory func(cfg RemoteConfig) (Remote, error)
	Now           func() time.Time
	Tick          time.Duration
	JobTimeout    time.Duration
	RetryDelays   []time.Duration
	RetryWait     func(ctx context.Context, delay time.Duration) error
}

type Manager struct {
	store         SettingStore
	meta          func() Meta
	backupFn      func(ctx context.Context, w io.Writer) error
	notifier      Notifier
	remoteFactory func(cfg RemoteConfig) (Remote, error)
	now           func() time.Time
	tick          time.Duration
	jobTimeout    time.Duration
	retryDelays   []time.Duration
	retryWait     func(ctx context.Context, delay time.Duration) error

	mu         sync.Mutex
	cfg        Config
	state      State
	running    bool
	phase      string
	closed     bool
	rootCtx    context.Context
	rootCancel context.CancelFunc
	jobCancel  context.CancelFunc

	jobsWG sync.WaitGroup

	schedOpMu   sync.Mutex
	schedMu     sync.Mutex
	schedCancel context.CancelFunc
	schedWG     sync.WaitGroup
}

func NewManager(opts ManagerOptions) *Manager {
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	tick := opts.Tick
	if tick <= 0 {
		tick = DefaultTickInterval
	}
	timeout := opts.JobTimeout
	if timeout <= 0 {
		timeout = DefaultJobTimeout
	}
	factory := opts.RemoteFactory
	if factory == nil {
		factory = NewRemote
	}
	delays := opts.RetryDelays
	if delays == nil {
		delays = DefaultRetryDelays
	}
	wait := opts.RetryWait
	if wait == nil {
		wait = func(ctx context.Context, delay time.Duration) error {
			if delay <= 0 {
				return nil
			}
			timer := time.NewTimer(delay)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-timer.C:
				return nil
			}
		}
	}
	rootCtx, rootCancel := context.WithCancel(context.Background())
	m := &Manager{
		store:         opts.Store,
		meta:          opts.Meta,
		backupFn:      opts.Backup,
		notifier:      opts.Notifier,
		remoteFactory: factory,
		now:           now,
		tick:          tick,
		jobTimeout:    timeout,
		retryDelays:   append([]time.Duration(nil), delays...),
		retryWait:     wait,
		cfg:           DefaultConfig(),
		phase:         PhaseIdle,
		rootCtx:       rootCtx,
		rootCancel:    rootCancel,
	}
	if m.meta == nil {
		m.meta = func() Meta { return Meta{Timezone: DefaultTimezone} }
	}
	if m.store != nil {
		if raw := m.store.Setting(ConfigKey, ""); raw != "" {
			cfg, err := ParseConfigStrict(raw)
			m.cfg = cfg
			if err != nil {
				log.Printf("autobackup: stored config could not be parsed, using defaults: %v", err)
				m.state.LastError = "自动备份配置无法解析，已使用默认配置"
				m.state.LastErrorPhase = "config"
				m.state.LastErrorAt = time.Now().Unix()
			}
		}
		if raw := m.store.Setting(StateKey, ""); raw != "" {
			var st State
			if err := json.Unmarshal([]byte(raw), &st); err == nil {
				m.state = st
			}
		}
	}
	return m
}

// Start starts the scheduler loop. It is safe to call more than once.
func (m *Manager) Start() {
	m.schedOpMu.Lock()
	defer m.schedOpMu.Unlock()
	m.startScheduler()
}

func (m *Manager) startScheduler() {
	m.mu.Lock()
	closed := m.closed
	m.mu.Unlock()
	if closed {
		return
	}
	m.schedMu.Lock()
	defer m.schedMu.Unlock()
	if m.schedCancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(m.rootCtx)
	m.schedCancel = cancel
	m.schedWG.Add(1)
	go m.schedulerLoop(ctx)
}

func (m *Manager) stopScheduler() {
	m.schedMu.Lock()
	cancel := m.schedCancel
	m.schedCancel = nil
	m.schedMu.Unlock()
	if cancel != nil {
		cancel()
		m.schedWG.Wait()
	}
}

func (m *Manager) RestartScheduler() {
	m.schedOpMu.Lock()
	defer m.schedOpMu.Unlock()
	m.stopScheduler()
	m.startScheduler()
}

// Close stops the scheduler and cancels any running backup job, waiting for it
// to exit. Local backup writes and WebDAV temp upload cleanup run with
// cancellation-independent short contexts so no partial file is left behind.
func (m *Manager) Close() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	cancel := m.jobCancel
	m.rootCancel()
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	m.schedOpMu.Lock()
	m.stopScheduler()
	m.schedOpMu.Unlock()
	m.jobsWG.Wait()
}

func (m *Manager) schedulerLoop(ctx context.Context) {
	defer m.schedWG.Done()
	m.checkDue()
	ticker := time.NewTicker(m.tick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.checkDue()
		}
	}
}

func (m *Manager) checkDue() {
	now := m.now()
	meta := m.meta()
	m.mu.Lock()
	if m.closed || !m.cfg.Enabled || m.running {
		m.mu.Unlock()
		return
	}
	if m.state.NextRunAt == 0 {
		next := nextRunUnix(m.cfg, now, meta)
		if next != 0 {
			m.state.NextRunAt = next
			if m.state.LastErrorPhase == "config" {
				m.state.LastError = ""
				m.state.LastErrorPhase = ""
			}
			m.persistLocked()
			m.mu.Unlock()
			return
		}
		// An enabled schedule that produces no next run is invalid (for
		// example a corrupt stored clock time). Report it once instead of
		// re-persisting state every scheduler tick.
		if m.cfg.Enabled && m.state.LastErrorPhase != "config" {
			m.state.LastError = "自动备份计划无效，请检查频率与时间配置"
			m.state.LastErrorPhase = "config"
			m.state.LastErrorAt = now.Unix()
			m.persistLocked()
		}
		m.mu.Unlock()
		return
	}
	if now.Unix() < m.state.NextRunAt {
		m.mu.Unlock()
		return
	}
	cfg := m.cfg
	due := time.Unix(m.state.NextRunAt, 0)
	st, pendingErr := backup.Pending(meta.DataDir)
	if pendingErr != nil || st != nil {
		if pendingErr != nil {
			m.state.LastError = "读取待处理恢复状态失败：" + pendingErr.Error()
		} else {
			m.state.LastError = "存在待完成的恢复操作，本次自动备份已跳过"
		}
		m.state.LastErrorPhase = "restore_pending"
		m.state.LastErrorAt = now.Unix()
		m.state.NextRunAt = nextRunAfterUnix(cfg, now, meta, due)
		m.persistLocked()
		m.mu.Unlock()
		return
	}
	ctx := m.launchLocked()
	m.mu.Unlock()
	if ctx == nil {
		return
	}
	go m.runJob(ctx, "scheduled", due)
}

func (m *Manager) launchLocked() context.Context {
	if m.closed || m.running {
		return nil
	}
	ctx, cancel := context.WithTimeout(m.rootCtx, m.jobTimeout)
	m.running = true
	m.phase = PhaseCreatingLocal
	m.jobCancel = cancel
	m.jobsWG.Add(1)
	return ctx
}

func (m *Manager) RunManual() error {
	now := m.now()
	meta := m.meta()
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return ErrClosed
	}
	if m.running {
		m.mu.Unlock()
		return ErrBusy
	}
	st, pendingErr := backup.Pending(meta.DataDir)
	if pendingErr != nil {
		m.state.LastError = "读取待处理恢复状态失败：" + pendingErr.Error()
		m.state.LastErrorPhase = "restore_pending"
		m.state.LastErrorAt = now.Unix()
		m.persistLocked()
		m.mu.Unlock()
		return fmt.Errorf("检查待处理恢复状态失败：%w", pendingErr)
	}
	if st != nil {
		m.state.LastError = "存在待完成的恢复操作，请先完成恢复或重启服务"
		m.state.LastErrorPhase = "restore_pending"
		m.state.LastErrorAt = now.Unix()
		m.persistLocked()
		m.mu.Unlock()
		return ErrRestorePending
	}
	ctx := m.launchLocked()
	m.mu.Unlock()
	if ctx == nil {
		return ErrClosed
	}
	go m.runJob(ctx, "manual", time.Time{})
	return nil
}

func (m *Manager) setPhase(phase string) {
	m.mu.Lock()
	if m.running {
		m.phase = phase
	}
	m.mu.Unlock()
}

func (m *Manager) runJob(ctx context.Context, source string, scheduledFor time.Time) {
	defer m.jobsWG.Done()
	defer func() {
		m.mu.Lock()
		m.running = false
		m.phase = PhaseIdle
		if m.jobCancel != nil {
			m.jobCancel()
			m.jobCancel = nil
		}
		m.mu.Unlock()
	}()

	meta := m.meta()
	m.mu.Lock()
	cfg := m.cfg
	m.mu.Unlock()
	dir := filepath.Join(meta.DataDir, "backups")
	now := m.now()

	name, size, err := m.createLocal(ctx, dir, now)
	if err != nil {
		m.recordFailure(ctx, cfg, meta, name, "backup", "", err, scheduledFor, "")
		return
	}

	m.mu.Lock()
	m.state.LastBackupAt = now.Unix()
	m.state.LastBackupResult = "success"
	m.state.LastBackupFile = name
	m.state.LastBackupSize = size
	m.state.LastBackupError = ""
	m.phase = PhasePruningLocal
	m.persistLocked()
	m.mu.Unlock()

	localWarning := PruneLocalExcept(dir, cfg.Keep, name)
	cleanupWarning := localWarning

	if cfg.Remote.Type != "off" {
		if ctx.Err() != nil {
			m.recordFailure(ctx, cfg, meta, name, "upload", cfg.Remote.Type, ctx.Err(), scheduledFor, cleanupWarning)
			return
		}
		m.setPhase(PhaseUploading)
		remote, ferr := m.remoteFactory(cfg.Remote)
		if ferr != nil {
			m.recordFailure(ctx, cfg, meta, name, "upload", cfg.Remote.Type, ferr, scheduledFor, cleanupWarning)
			return
		}
		if err := m.uploadWithRetry(ctx, remote, filepath.Join(dir, name), name); err != nil {
			m.recordFailure(ctx, cfg, meta, name, "upload", cfg.Remote.Type, err, scheduledFor, cleanupWarning)
			return
		}
		m.mu.Lock()
		m.state.LastUploadAt = m.now().Unix()
		m.state.LastUploadResult = "success"
		m.state.LastUploadRemote = cfg.Remote.Type
		m.state.LastUploadError = ""
		m.phase = PhasePruningRemote
		m.persistLocked()
		m.mu.Unlock()

		remoteWarning := PruneRemoteExcept(ctx, remote, cfg.Keep, name)
		cleanupWarning = joinWarnings(localWarning, remoteWarning)
	}

	m.mu.Lock()
	m.state.LastError = ""
	m.state.LastErrorPhase = ""
	m.state.LastErrorAt = 0
	m.state.CleanupWarning = cleanupWarning
	if cfg.Remote.Type == "off" {
		m.state.LastUploadAt = now.Unix()
		m.state.LastUploadResult = "skipped"
		m.state.LastUploadRemote = ""
		m.state.LastUploadError = ""
	}
	if source == "scheduled" {
		m.advanceNextLocked(scheduledFor, m.now(), meta)
	}
	m.persistLocked()
	m.mu.Unlock()
}

func (m *Manager) createLocal(ctx context.Context, dir string, now time.Time) (name string, size int64, err error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return BackupName(now), 0, err
	}
	if m.backupFn == nil {
		return BackupName(now), 0, errors.New("备份功能未初始化")
	}
	name, err = NextBackupName(dir, now)
	if err != nil {
		return name, 0, err
	}
	partial := filepath.Join(dir, name+".partial")
	f, err := os.OpenFile(partial, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return name, 0, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = f.Close()
			_ = os.Remove(partial)
		}
	}()
	if err := m.backupFn(ctx, f); err != nil {
		return name, 0, err
	}
	if err := ctx.Err(); err != nil {
		return name, 0, err
	}
	if err := f.Sync(); err != nil {
		return name, 0, err
	}
	info, err := f.Stat()
	if err != nil {
		return name, 0, err
	}
	if err := f.Close(); err != nil {
		return name, 0, err
	}
	if err := os.Rename(partial, filepath.Join(dir, name)); err != nil {
		return name, 0, err
	}
	committed = true
	return name, info.Size(), nil
}

func (m *Manager) uploadWithRetry(ctx context.Context, remote Remote, localPath, name string) error {
	delays := m.retryDelays
	attempts := len(delays) + 1
	var lastErr error
	for i := 0; i < attempts; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := remote.Upload(ctx, localPath, name); err == nil {
			return nil
		} else {
			lastErr = err
		}
		if i >= attempts-1 {
			break
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		delay := time.Duration(0)
		if i < len(delays) {
			delay = delays[i]
		}
		m.setPhase(PhaseWaitingRetry)
		if err := m.retryWait(ctx, delay); err != nil {
			return err
		}
		m.setPhase(PhaseUploading)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return lastErr
}

func (m *Manager) recordFailure(ctx context.Context, cfg Config, meta Meta, name, phase, remoteType string, err error, scheduledFor time.Time, warning string) {
	now := m.now()
	clean := sanitizeConfigError(err, cfg).Error()
	if m.rootCtx.Err() != nil {
		m.mu.Lock()
		m.state.LastError = "备份任务已取消"
		m.state.LastErrorPhase = phase
		m.state.LastErrorAt = now.Unix()
		m.state.CleanupWarning = warning
		m.persistLocked()
		m.mu.Unlock()
		return
	}
	m.mu.Lock()
	m.state.LastError = clean
	m.state.LastErrorPhase = phase
	m.state.LastErrorAt = now.Unix()
	m.state.CleanupWarning = warning
	if phase == "backup" {
		m.state.LastBackupAt = now.Unix()
		m.state.LastBackupResult = "failed"
		m.state.LastBackupFile = name
		m.state.LastBackupSize = 0
		m.state.LastBackupError = clean
		m.state.LastUploadAt = now.Unix()
		m.state.LastUploadResult = "skipped"
		m.state.LastUploadRemote = ""
		m.state.LastUploadError = ""
	} else if phase == "upload" {
		m.state.LastUploadAt = now.Unix()
		m.state.LastUploadResult = "failed"
		m.state.LastUploadRemote = remoteType
		m.state.LastUploadError = clean
	}
	if !scheduledFor.IsZero() {
		m.advanceNextLocked(scheduledFor, now, meta)
	}
	m.persistLocked()
	m.mu.Unlock()

	log.Printf("autobackup: %s failed for %s: %s", phase, name, clean)
	if (phase == "backup" || phase == "upload") && cfg.NotifyOnFailure && m.notifier != nil {
		info := FailureInfo{
			File:       name,
			Phase:      phase,
			RemoteType: remoteType,
			Err:        errors.New(clean),
			OccurredAt: now,
			SiteTitle:  meta.SiteTitle,
			Timezone:   meta.Timezone,
		}
		nctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		if nerr := m.notifier(nctx, info); nerr != nil {
			log.Printf("autobackup: failure notification failed: %v", nerr)
		}
		cancel()
	}
}

func nextRunUnix(cfg Config, now time.Time, meta Meta) int64 {
	next := cfg.NextRun(now, LoadLocation(meta.Timezone))
	if next.IsZero() {
		return 0
	}
	return next.Unix()
}

func nextRunAfterUnix(cfg Config, now time.Time, meta Meta, scheduledFor time.Time) int64 {
	next := cfg.NextRunAfter(now, LoadLocation(meta.Timezone), scheduledFor)
	if next.IsZero() {
		return 0
	}
	return next.Unix()
}

func (m *Manager) advanceNextLocked(scheduledFor time.Time, now time.Time, meta Meta) {
	if scheduledFor.IsZero() {
		return
	}
	if !m.cfg.Enabled {
		m.state.NextRunAt = 0
		return
	}
	next := m.cfg.NextRunAfter(now, LoadLocation(meta.Timezone), scheduledFor)
	if next.IsZero() {
		m.state.NextRunAt = 0
		return
	}
	m.state.NextRunAt = next.Unix()
}

func joinWarnings(parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, "；")
}

func (m *Manager) persistLocked() {
	if m.store == nil {
		return
	}
	data, err := json.Marshal(m.state)
	if err != nil {
		return
	}
	if err := m.store.SetSettings(context.Background(), map[string]string{StateKey: string(data)}); err != nil {
		log.Printf("autobackup: persist state failed: %v", err)
	}
}

func (m *Manager) Snapshot() Snapshot {
	meta := m.meta()
	tz := meta.Timezone
	if _, err := time.LoadLocation(tz); err != nil || strings.TrimSpace(tz) == "" {
		tz = DefaultTimezone
	}
	m.mu.Lock()
	view := StateView{State: m.state, Running: m.running, Phase: m.phase}
	if view.Phase == "" {
		view.Phase = PhaseIdle
	}
	if !view.Running {
		view.Phase = PhaseIdle
	}
	cfg := m.cfg.Public()
	m.mu.Unlock()
	return Snapshot{Config: cfg, State: view, Timezone: tz}
}

func (m *Manager) SaveConfig(ctx context.Context, in Config) (Config, error) {
	meta := m.meta()
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return Config{}, ErrClosed
	}
	cfg, err := NormalizeConfig(in, m.cfg)
	if err != nil {
		m.mu.Unlock()
		return Config{}, err
	}
	oldCfg, oldState := m.cfg, m.state
	m.cfg = cfg
	if cfg.Enabled {
		m.state.NextRunAt = nextRunUnix(cfg, m.now(), meta)
	} else {
		m.state.NextRunAt = 0
	}
	cfgData, err := json.Marshal(cfg)
	if err != nil {
		m.cfg, m.state = oldCfg, oldState
		m.mu.Unlock()
		return Config{}, err
	}
	stateData, _ := json.Marshal(m.state)
	if m.store != nil {
		if err := m.store.SetSettings(ctx, map[string]string{ConfigKey: string(cfgData), StateKey: string(stateData)}); err != nil {
			m.cfg, m.state = oldCfg, oldState
			m.mu.Unlock()
			return Config{}, err
		}
	}
	pub := cfg.Public()
	m.mu.Unlock()
	m.RestartScheduler()
	return pub, nil
}

// ValidateConfig checks in against the stored configuration without saving it.
func (m *Manager) ValidateConfig(in Config) error {
	m.mu.Lock()
	cur := m.cfg
	m.mu.Unlock()
	_, err := NormalizeConfig(in, cur)
	return err
}

func (m *Manager) TestConnection(ctx context.Context, in Config) error {
	m.mu.Lock()
	cur := m.cfg
	m.mu.Unlock()
	cfg, err := NormalizeConfig(in, cur)
	if err != nil {
		return err
	}
	if cfg.Remote.Type == "off" {
		return errors.New("尚未启用远程存储")
	}
	remote, err := m.remoteFactory(cfg.Remote)
	if err != nil {
		return sanitizeConfigError(err, cfg)
	}
	opCtx, cancel := context.WithTimeout(ctx, connectionTestTimeout)
	defer cancel()
	err = remote.Test(opCtx)
	if err == nil {
		return nil
	}
	return errors.New(sanitizeConfigError(err, cfg).Error())
}

func (m *Manager) backupsDir() string {
	return filepath.Join(m.meta().DataDir, "backups")
}

func (m *Manager) ListLocal() ([]FileInfo, error) {
	return ListLocal(m.backupsDir())
}

func (m *Manager) LocalFilePath(name string) (string, error) {
	if !ManagedName(name) {
		return "", ErrInvalidName
	}
	path := filepath.Join(m.backupsDir(), name)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", ErrNotFound
	}
	return path, nil
}

func (m *Manager) DeleteLocal(name string) error {
	path, err := m.LocalFilePath(name)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func NewRemote(cfg RemoteConfig) (Remote, error) {
	switch cfg.Type {
	case "webdav":
		return NewWebDAVRemote(cfg.WebDAV)
	case "s3":
		return NewS3Remote(cfg.S3)
	case "off", "":
		return nil, errors.New("尚未启用远程存储")
	default:
		return nil, fmt.Errorf("不支持的远程存储类型: %s", cfg.Type)
	}
}

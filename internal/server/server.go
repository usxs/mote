// Package server exposes the Mote HTTP API, the embedded admin console and the
// public frontend template.
package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/usxs/mote/internal/autobackup"
	"github.com/usxs/mote/internal/config"
	"github.com/usxs/mote/internal/i18n"
	"github.com/usxs/mote/internal/lifecycle"
	"github.com/usxs/mote/internal/notify"
	"github.com/usxs/mote/internal/renderassets"
	"github.com/usxs/mote/internal/server/analytics"
	"github.com/usxs/mote/internal/server/captcha"
	"github.com/usxs/mote/internal/server/favicon"
	"github.com/usxs/mote/internal/server/media"
	"github.com/usxs/mote/internal/server/monitor"
	"github.com/usxs/mote/internal/server/notifications"
	"github.com/usxs/mote/internal/server/probe"
	"github.com/usxs/mote/internal/server/redirects"
	themesvc "github.com/usxs/mote/internal/server/themes"
	"github.com/usxs/mote/internal/server/webhooks"
	"github.com/usxs/mote/internal/store"
	"github.com/usxs/mote/internal/theme"
	"github.com/usxs/mote/internal/update"
	"github.com/usxs/mote/internal/version"
)

const sessionCookieName = "mote_session"

// Options wires the server to its dependencies.
type Options struct {
	Config        *config.Config
	Store         *store.Store
	AdminFS       fs.FS
	OpenAPI       []byte
	Updater       *update.Checker
	SetupToken    string
	RestoreNotice *RestoreNotice
}

// RestoreNotice describes a pending backup restore applied during startup. It
// is used to emit the backup.recovered webhook once the server is running.
type RestoreNotice struct {
	Database        string
	AppVersion      string
	BackupCreatedAt int64
	PreviousDataDir string
}

// Server is the HTTP application.
type Server struct {
	svcMu            sync.Mutex
	redirectsSvc     *redirects.Service
	probeSvc         *probe.Service
	webhooksSvc      *webhooks.Service
	monitorSvc       *monitor.Service
	mediaSvc         *media.Service
	notificationsSvc *notifications.Service

	mu               sync.RWMutex
	cfg              *config.Config
	st               *store.Store
	uploads          string
	adminFS          fs.FS
	adminPath        string
	retiredAdminPath map[string]struct{}
	openapi          []byte
	updater          *update.Checker
	setupTok         string
	demo             bool

	challenges         *challengeStore
	captchaSvc         *captcha.Service
	snapshotMu         sync.Mutex
	snapshotCache      []byte
	snapshotAt         time.Time
	loginLimiter       *rateLimiter
	commentLimiter     *rateLimiter
	commentLimitMu     sync.Mutex
	commentLimitPerMin float64
	commentLimitBurst  float64
	likeLimiter        *rateLimiter
	linkLimiter        *rateLimiter
	unlockLimiter      *rateLimiter
	setupLimiter       *rateLimiter
	adminPathLimiter   *rateLimiter
	setupMu            sync.Mutex
	startedAt          time.Time

	themes           *theme.Manager
	themeAPIBase     string
	themeHTTPClient  *http.Client
	themeUpdates     *themesvc.UpdateCache
	themeUpdatesOnce sync.Once

	autoBackupMu  sync.Mutex
	autoBackupMgr *autobackup.Manager

	newsletterLimiter  *rateLimiter
	newsletterSecretMu sync.Mutex
	newsletterDelay    time.Duration
	newsletterSendMail func(context.Context, notify.Config, notify.Message) error

	webhookRetryBase   time.Duration
	indexNowHTTPClient *http.Client
	linkCheckMu        sync.Mutex

	workers             lifecycle.Manager
	workersOnce         sync.Once
	monitorWorker       *monitorWorker
	autoBackupWorker    *autoBackupWorker
	recycleWorker       *recycleWorker
	webhookWorker       *webhookWorker
	indexNowWorker      *indexNowWorker
	newsletterWorker    *newsletterWorker
	linkCheckWorker     *linkCheckWorker
	notificationsWorker *notificationsWorker

	analyticsSvc *analytics.Service

	faviconSvc *favicon.Service

	handler http.Handler
}

// New builds the full route table.
func New(opt Options) (*Server, error) {
	if opt.Config == nil {
		return nil, errors.New("server: config is required")
	}
	adminPath, err := config.NormalizeAdminPath(opt.Config.AdminPath)
	if err != nil {
		return nil, fmt.Errorf("server: invalid admin path: %w", err)
	}
	retired := make(map[string]struct{})
	for _, p := range config.NormalizeRetiredAdminPaths(opt.Config.RetiredAdminPaths, adminPath) {
		retired[p] = struct{}{}
	}
	if adminPath != config.DefaultAdminPath {
		// Always reject the default mount point once the console moved. This
		// also protects installations whose retired list predates this feature.
		retired[config.DefaultAdminPath] = struct{}{}
	}
	themesDir := opt.Config.ThemesDir()
	exe, _ := os.Executable()
	if copied := theme.SeedThemes(themesDir, opt.Config.ThemeSeedDirsForTarget(exe, themesDir)); len(copied) > 0 {
		slog.Info("seeded bundled themes", "dir", themesDir, "themes", copied)
	}
	s := &Server{
		cfg:               opt.Config,
		st:                opt.Store,
		uploads:           opt.Config.UploadsDir(),
		adminFS:           opt.AdminFS,
		adminPath:         adminPath,
		retiredAdminPath:  retired,
		openapi:           opt.OpenAPI,
		updater:           opt.Updater,
		setupTok:          strings.TrimSpace(opt.SetupToken),
		demo:              opt.Config.Demo,
		challenges:        newChallengeStore(),
		loginLimiter:      newRateLimiter(10, 10),
		commentLimiter:    newRateLimiter(20, 5),
		likeLimiter:       newRateLimiter(120, 30),
		linkLimiter:       newRateLimiter(10, 5),
		unlockLimiter:     newRateLimiter(8, 4),
		setupLimiter:      newRateLimiter(30, 10),
		adminPathLimiter:  newRateLimiter(20, 20),
		newsletterLimiter: newRateLimiter(6, 3),
		newsletterDelay:   newsletterDefaultDelay,
		webhookRetryBase:  webhooks.DefaultWebhookRetryBase,
		startedAt:         time.Now(),
		themes:            theme.NewManager(themesDir),
		themeHTTPClient:   &http.Client{Timeout: 60 * time.Second},
		themeUpdates:      themesvc.NewUpdateCache(),
	}
	if err := os.MkdirAll(s.uploads, 0o755); err != nil {
		return nil, fmt.Errorf("create uploads dir: %w", err)
	}
	s.ensureNotificationTemplates(context.Background())
	s.handler = s.buildHandler(adminPath)
	if opt.Store != nil {
		s.startBackgroundWorkers()
	}
	if s.st != nil && opt.RestoreNotice != nil {
		s.dispatchBackupRecovered(map[string]any{
			"database":          opt.RestoreNotice.Database,
			"app_version":       opt.RestoreNotice.AppVersion,
			"backup_created_at": opt.RestoreNotice.BackupCreatedAt,
			"previous_data_dir": opt.RestoreNotice.PreviousDataDir,
		})
	}
	return s, nil
}

// startBackgroundWorkers starts every database-backed worker. Callers must
// stop any previous generation first (see stopBackgroundWorkers).
func (s *Server) startBackgroundWorkers() {
	s.ensureWorkers()
	if err := s.workers.Start(); err != nil && !errors.Is(err, lifecycle.ErrClosed) {
		slog.Warn("start background workers failed", "err", err)
	}
}

// stopBackgroundWorkers stops all workers and waits for in-flight work before
// the store is closed or swapped.
func (s *Server) stopBackgroundWorkers() {
	s.ensureWorkers()
	if err := s.workers.Stop(); err != nil {
		slog.Warn("stop background workers failed", "err", err)
	}
}

// restartBatch2Workers stops and restarts the integration workers so module
// switches take effect immediately without a process restart.
func (s *Server) restartBatch2Workers() {
	s.restartWorkers("webhooks", "indexnow", "newsletter")
}

// Close stops background workers permanently. It is safe to call more than
// once and from concurrent callers.
func (s *Server) Close() {
	s.ensureWorkers()
	if err := s.workers.Close(); err != nil {
		slog.Warn("close background workers failed", "err", err)
	}
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	handler, retired := s.routeHandler(r.URL.Path)
	if retired {
		// Never redirect or reveal where the console moved. The request is
		// rejected before the mux, background middleware or admin UI runs.
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		writeFail(w, http.StatusUnauthorized, "unauthorized", "未授权")
		return
	}
	if handler == nil {
		writeFail(w, http.StatusServiceUnavailable, "unavailable", "服务尚未就绪")
		return
	}
	if s.setupRouteRetired(r.URL.Path) {
		http.NotFound(w, r)
		return
	}
	handler.ServeHTTP(w, r)
}

// setupRouteRetired reports whether a setup document path must disappear once
// the instance is initialized. Both the fixed shortcut and the console-hosted
// wizard are sealed; the setup API has its own initialized check.
func (s *Server) setupRouteRetired(path string) bool {
	// The wizard lives at the fixed /setup path only. The console-hosted
	// variant is sealed at every stage so the entry point never follows
	// MOTE_ADMIN_PATH.
	if hasRoutePrefix(path, s.adminPathNow()+"/setup") {
		return true
	}
	return s.configSnapshot().Initialized && hasRoutePrefix(path, "/setup")
}

func (s *Server) buildHandler(adminPath string) http.Handler {
	mux := http.NewServeMux()

	// Meta.
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /api/v1/version", s.handleVersion)
	mux.HandleFunc("GET /api/v1/openapi.yaml", s.handleOpenAPI)
	mux.HandleFunc("GET /api/v1/ai-prompt", s.handleAIPromptJSON)
	mux.HandleFunc("GET /api/v1/ai-prompt.md", s.handleAIPromptMarkdown)

	// First-run wizard.
	mux.HandleFunc("GET /api/setup/status", s.handleSetupStatus)
	mux.HandleFunc("POST /api/setup/site", s.handleSetupSite)
	mux.HandleFunc("POST /api/setup/database/test", s.handleSetupDatabaseTest)
	mux.HandleFunc("POST /api/setup/database", s.handleSetupDatabase)
	mux.HandleFunc("POST /api/setup/admin", s.handleSetupAdmin)
	mux.HandleFunc("POST /api/setup/theme/official", s.handleSetupThemeOfficial)
	mux.HandleFunc("POST /api/setup/theme/upload", s.handleSetupThemeUpload)
	mux.HandleFunc("POST /api/setup/complete", s.handleSetupComplete)

	// Authentication and machine credentials.
	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/auth/login/mfa", s.handleMFALogin)
	mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	mux.HandleFunc("GET /api/auth/2fa", s.requireAuth(s.handleTOTPStatus, false))
	mux.HandleFunc("POST /api/auth/2fa/setup", s.requireAuth(s.handleTOTPSetup, true))
	mux.HandleFunc("POST /api/auth/2fa/enable", s.requireAuth(s.handleTOTPEnable, true))
	mux.HandleFunc("POST /api/auth/2fa/disable", s.requireAuth(s.handleTOTPDisable, true))
	mux.HandleFunc("POST /api/auth/2fa/recovery-codes", s.requireAuth(s.handleTOTPRecoveryCodes, true))
	mux.HandleFunc("GET /api/auth/passkeys", s.requireAuth(s.handlePasskeyList, false))
	mux.HandleFunc("POST /api/auth/passkeys/register/begin", s.requireAuth(s.handlePasskeyRegisterBegin, true))
	mux.HandleFunc("POST /api/auth/passkeys/register/finish", s.requireAuth(s.handlePasskeyRegisterFinish, true))
	mux.HandleFunc("PUT /api/auth/passkeys/{id}", s.requireAuth(s.handlePasskeyRename, true))
	mux.HandleFunc("DELETE /api/auth/passkeys/{id}", s.requireAuth(s.handlePasskeyDelete, true))
	mux.HandleFunc("GET /api/auth/passkey/available", s.handlePasskeyAvailable)
	mux.HandleFunc("POST /api/auth/passkey/login/begin", s.handlePasskeyLoginBegin)
	mux.HandleFunc("POST /api/auth/passkey/login/finish", s.handlePasskeyLoginFinish)
	mux.HandleFunc("GET /api/auth/me", s.handleMe)
	mux.HandleFunc("POST /api/auth/password", s.requireAuth(s.handleChangePassword, true))
	mux.HandleFunc("GET /api/auth/sessions", s.requireAuth(s.handleListSessions, false))
	mux.HandleFunc("DELETE /api/auth/sessions/{id}", s.requireAuth(s.handleDeleteSession, true))
	mux.HandleFunc("GET /api/admin/api-keys", s.requireAuth(s.handleListAPIKeys, false))
	mux.HandleFunc("POST /api/admin/api-keys", s.requireAuth(s.handleCreateAPIKey, true))
	mux.HandleFunc("DELETE /api/admin/api-keys/{id}", s.requireAuth(s.handleDeleteAPIKey, true))
	mux.HandleFunc("POST /api/admin/mobile/bind", s.requireAuth(s.handleMobileBind, true))
	mux.HandleFunc("GET /api/admin/mobile/devices", s.requireAuth(s.handleListMobileDevices, false))
	mux.HandleFunc("DELETE /api/admin/mobile/devices/{id}", s.requireAuth(s.handleDeleteMobileDevice, true))

	// Public read API.
	mux.HandleFunc("GET /api/v1/site", s.handlePublicSite)
	mux.HandleFunc("GET /api/v1/menu", s.handlePublicMenu)
	mux.HandleFunc("GET /api/v1/theme", s.handlePublicThemeSettings)
	mux.HandleFunc("GET /api/v1/i18n/en", s.handleEnglishDictionary)
	mux.HandleFunc("GET /api/v1/snapshot", s.handlePublicSnapshot)
	mux.HandleFunc("GET /api/v1/captcha", s.handlePublicCaptcha)
	mux.HandleFunc("GET /api/v1/probe", s.requireModule("probe", s.handlePublicProbe))
	mux.HandleFunc("GET /api/v1/monitors", s.requireModule("monitor", s.handlePublicMonitors))
	mux.HandleFunc("GET /api/v1/links", s.requireModule("links", s.handlePublicLinks))
	mux.HandleFunc("POST /api/v1/links/apply", s.requireModule("links", s.handlePublicLinkApply))
	mux.HandleFunc("GET /api/v1/posts", s.handlePublicPosts)
	mux.HandleFunc("GET /api/v1/posts/{slug}", s.handlePublicPost)
	mux.HandleFunc("POST /api/v1/posts/{slug}/unlock", s.handlePublicPostUnlock)
	mux.HandleFunc("GET /api/v1/posts/{slug}/comments", s.handlePublicComments)
	mux.HandleFunc("POST /api/v1/posts/{slug}/comments", s.handlePublicCommentCreate)
	mux.HandleFunc("GET /api/v1/categories", s.handlePublicCategories)
	mux.HandleFunc("GET /api/v1/tags", s.handlePublicTags)
	mux.HandleFunc("GET /api/v1/moments", s.handlePublicMoments)
	mux.HandleFunc("POST /api/v1/moments/{id}/like", s.handlePublicMomentLike)
	mux.HandleFunc("GET /api/v1/moments/{id}/comments", s.handlePublicMomentComments)
	mux.HandleFunc("POST /api/v1/moments/{id}/comments", s.handlePublicMomentCommentCreate)
	mux.HandleFunc("GET /api/v1/pages", s.handlePublicPages)
	mux.HandleFunc("GET /api/v1/pages/{slug}", s.handlePublicPage)
	mux.HandleFunc("GET /api/v1/nav", s.handlePublicNav)
	mux.HandleFunc("GET /api/v1/nav/{slug}", s.handlePublicNavGroup)
	mux.HandleFunc("GET /api/v1/search", s.handlePublicSearch)
	mux.HandleFunc("GET /api/v1/archive", s.handlePublicArchive)
	mux.HandleFunc("GET /feed.xml", s.handleFeed)
	mux.HandleFunc("GET /rss.xml", s.handleFeed)
	mux.HandleFunc("GET /sitemap.xml", s.handleSitemap)
	mux.HandleFunc("GET /sitemap/{page}", s.handleSitemap)
	mux.HandleFunc("GET /robots.txt", s.handleRobots)
	mux.HandleFunc("GET /.well-known/tdmrep.json", s.handleTDMRep)

	// Admin write API.
	mux.HandleFunc("GET /api/admin/stats", s.requireAuth(s.handleAdminStats, false))
	mux.HandleFunc("GET /api/admin/posts", s.requireAuth(s.handleAdminListPosts, false))
	mux.HandleFunc("POST /api/admin/posts", s.requireAuth(s.handleAdminCreatePost, true))
	mux.HandleFunc("POST /api/admin/preview", s.requireAuth(s.handleAdminPreviewPost, true))
	mux.HandleFunc("GET /api/admin/posts/{id}", s.requireAuth(s.handleAdminGetPost, false))
	mux.HandleFunc("POST /api/admin/posts/{id}/unlock", s.requireAuth(s.handleAdminUnlockPost, true))
	mux.HandleFunc("PUT /api/admin/posts/{id}", s.requireAuth(s.handleAdminUpdatePost, true))
	mux.HandleFunc("DELETE /api/admin/posts/{id}", s.requireAuth(s.handleAdminDeletePost, true))

	mux.HandleFunc("GET /api/admin/categories", s.requireAuth(s.handleAdminListCategories, false))
	mux.HandleFunc("POST /api/admin/categories", s.requireAuth(s.handleAdminCreateCategory, true))
	mux.HandleFunc("PUT /api/admin/categories/{id}", s.requireAuth(s.handleAdminUpdateCategory, true))
	mux.HandleFunc("DELETE /api/admin/categories/{id}", s.requireAuth(s.handleAdminDeleteCategory, true))

	mux.HandleFunc("GET /api/admin/tags", s.requireAuth(s.handleAdminListTags, false))
	mux.HandleFunc("POST /api/admin/tags", s.requireAuth(s.handleAdminCreateTag, true))
	mux.HandleFunc("PUT /api/admin/tags/{id}", s.requireAuth(s.handleAdminUpdateTag, true))
	mux.HandleFunc("DELETE /api/admin/tags/{id}", s.requireAuth(s.handleAdminDeleteTag, true))

	mux.HandleFunc("GET /api/admin/moments", s.requireAuth(s.handleAdminListMoments, false))
	mux.HandleFunc("GET /api/admin/moments/{id}", s.requireAuth(s.handleAdminGetMoment, false))
	mux.HandleFunc("GET /api/admin/moments/{id}/comments", s.requireAuth(s.handleAdminMomentComments, false))
	mux.HandleFunc("POST /api/admin/moments/{id}/comments", s.requireAuth(s.handleAdminMomentReply, true))
	mux.HandleFunc("POST /api/admin/moments", s.requireAuth(s.handleAdminCreateMoment, true))
	mux.HandleFunc("PUT /api/admin/moments/{id}", s.requireAuth(s.handleAdminUpdateMoment, true))
	mux.HandleFunc("DELETE /api/admin/moments/{id}", s.requireAuth(s.handleAdminDeleteMoment, true))

	mux.HandleFunc("GET /api/admin/pages", s.requireAuth(s.handleAdminListPages, false))
	mux.HandleFunc("GET /api/admin/pages/{id}", s.requireAuth(s.handleAdminGetPage, false))
	mux.HandleFunc("POST /api/admin/pages", s.requireAuth(s.handleAdminCreatePage, true))
	mux.HandleFunc("PUT /api/admin/pages/{id}", s.requireAuth(s.handleAdminUpdatePage, true))
	mux.HandleFunc("DELETE /api/admin/pages/{id}", s.requireAuth(s.handleAdminDeletePage, true))

	mux.HandleFunc("GET /api/admin/posts/{id}/revisions", s.requireAuth(s.handleAdminListPostRevisions, false))
	mux.HandleFunc("GET /api/admin/pages/{id}/revisions", s.requireAuth(s.handleAdminListPageRevisions, false))
	mux.HandleFunc("GET /api/admin/revisions/{id}", s.requireAuth(s.handleAdminGetRevision, false))
	mux.HandleFunc("POST /api/admin/revisions/{id}/restore", s.requireAuth(s.handleAdminRestoreRevision, true))
	mux.HandleFunc("PATCH /api/admin/media/{id}/alt", s.requireAuth(s.handleAdminUpdateMediaAlt, true))
	mux.HandleFunc("GET /api/admin/link-checks", s.requireAuth(s.handleAdminGetLinkChecks, false))
	mux.HandleFunc("POST /api/admin/link-checks/run", s.requireAuth(s.handleAdminRunLinkChecks, true))

	mux.HandleFunc("GET /api/admin/nav", s.requireAuth(s.handleAdminNav, false))
	mux.HandleFunc("POST /api/admin/nav/groups", s.requireAuth(s.handleAdminCreateNavGroup, true))
	mux.HandleFunc("PUT /api/admin/nav/groups/{id}", s.requireAuth(s.handleAdminUpdateNavGroup, true))
	mux.HandleFunc("DELETE /api/admin/nav/groups/{id}", s.requireAuth(s.handleAdminDeleteNavGroup, true))
	mux.HandleFunc("POST /api/admin/nav/items", s.requireAuth(s.handleAdminCreateNavItem, true))
	mux.HandleFunc("PUT /api/admin/nav/items/{id}", s.requireAuth(s.handleAdminUpdateNavItem, true))
	mux.HandleFunc("DELETE /api/admin/nav/items/{id}", s.requireAuth(s.handleAdminDeleteNavItem, true))
	mux.HandleFunc("POST /api/admin/nav/reorder", s.requireAuth(s.handleAdminReorderNav, true))

	mux.HandleFunc("GET /api/admin/links", s.requireAuth(s.requireModule("links", s.handleAdminLinks), false))
	mux.HandleFunc("POST /api/admin/links", s.requireAuth(s.requireModule("links", s.handleAdminLinks), true))
	mux.HandleFunc("PUT /api/admin/links/{id}", s.requireAuth(s.requireModule("links", s.handleAdminLink), true))
	mux.HandleFunc("DELETE /api/admin/links/{id}", s.requireAuth(s.requireModule("links", s.handleAdminLink), true))

	mux.HandleFunc("GET /api/admin/comments", s.requireAuth(s.handleAdminListComments, false))
	mux.HandleFunc("POST /api/admin/comments/{id}/reply", s.requireAuth(s.handleAdminCommentReply, true))
	mux.HandleFunc("PUT /api/admin/comments/{id}", s.requireAuth(s.handleAdminUpdateComment, true))
	mux.HandleFunc("DELETE /api/admin/comments/{id}", s.requireAuth(s.handleAdminDeleteComment, true))

	mux.HandleFunc("GET /api/admin/media", s.requireAuth(s.handleAdminListMedia, false))
	mux.HandleFunc("POST /api/admin/media", s.requireAuth(s.handleAdminUploadMedia, true))
	mux.HandleFunc("DELETE /api/admin/media/{id}", s.requireAuth(s.handleAdminDeleteMedia, true))
	mux.HandleFunc("GET /api/admin/media/groups", s.requireAuth(s.handleAdminListMediaGroups, false))
	mux.HandleFunc("POST /api/admin/media/groups", s.requireAuth(s.handleAdminCreateMediaGroup, true))
	mux.HandleFunc("PUT /api/admin/media/groups/{id}", s.requireAuth(s.handleAdminUpdateMediaGroup, true))
	mux.HandleFunc("DELETE /api/admin/media/groups/{id}", s.requireAuth(s.handleAdminDeleteMediaGroup, true))
	mux.HandleFunc("POST /api/admin/media/move", s.requireAuth(s.handleAdminMoveMedia, true))

	mux.HandleFunc("GET /api/admin/menu", s.requireAuth(s.handleAdminMenu, false))
	mux.HandleFunc("PUT /api/admin/menu", s.requireAuth(s.handleAdminMenu, true))

	mux.HandleFunc("GET /api/admin/settings", s.requireAuth(s.handleAdminGetSettings, false))
	mux.HandleFunc("PUT /api/admin/settings", s.requireAuth(s.handleAdminSaveSettings, true))
	mux.HandleFunc("GET /api/admin/backup", s.requireAuth(s.handleAdminBackup, true))
	mux.HandleFunc("POST /api/admin/backup", s.requireAuth(s.handleAdminBackupDownload, true))
	mux.HandleFunc("POST /api/admin/restore", s.requireAuth(s.handleAdminRestore, true))
	mux.HandleFunc("POST /api/admin/restore/local", s.requireAuth(s.handleAdminRestoreLocal, true))
	mux.HandleFunc("POST /api/admin/restore/url", s.requireAuth(s.handleAdminRestoreURL, true))
	mux.HandleFunc("GET /api/admin/recycle", s.requireAuth(s.handleAdminListRecycle, false))
	mux.HandleFunc("POST /api/admin/recycle/bulk", s.requireAuth(s.handleAdminBulkRecycle, true))
	mux.HandleFunc("POST /api/admin/recycle/clear", s.requireAuth(s.handleAdminClearRecycle, true))
	mux.HandleFunc("GET /api/admin/redirects", s.requireAuth(s.handleAdminListRedirects, false))
	mux.HandleFunc("POST /api/admin/redirects", s.requireAuth(s.handleAdminCreateRedirect, true))
	mux.HandleFunc("GET /api/admin/redirects/{id}", s.requireAuth(s.handleAdminGetRedirect, false))
	mux.HandleFunc("PUT /api/admin/redirects/{id}", s.requireAuth(s.handleAdminUpdateRedirect, true))
	mux.HandleFunc("DELETE /api/admin/redirects/{id}", s.requireAuth(s.handleAdminDeleteRedirect, true))
	mux.HandleFunc("GET /api/admin/auto-backup", s.requireAuth(s.handleAdminGetAutoBackup, true))
	mux.HandleFunc("PUT /api/admin/auto-backup", s.requireAuth(s.handleAdminSaveAutoBackup, true))
	mux.HandleFunc("POST /api/admin/auto-backup/test", s.requireAuth(s.handleAdminTestAutoBackup, true))
	mux.HandleFunc("POST /api/admin/auto-backup/run", s.requireAuth(s.handleAdminRunAutoBackup, true))
	mux.HandleFunc("GET /api/admin/auto-backup/files/{name}", s.requireAuth(s.handleAdminDownloadAutoBackup, true))
	mux.HandleFunc("DELETE /api/admin/auto-backup/files/{name}", s.requireAuth(s.handleAdminDeleteAutoBackup, true))

	mux.HandleFunc("GET /api/admin/modules", s.requireAuth(s.handleAdminModules, false))
	mux.HandleFunc("PUT /api/admin/modules", s.requireAuth(s.handleAdminModules, true))

	mux.HandleFunc("GET /api/admin/themes", s.requireAuth(s.handleAdminThemes, false))
	mux.HandleFunc("GET /api/admin/themes/updates", s.requireAuth(s.handleAdminThemeUpdates, false))
	mux.HandleFunc("POST /api/admin/themes/updates/check", s.requireAuth(s.handleAdminThemeUpdatesCheck, true))
	mux.HandleFunc("POST /api/admin/themes/install", s.requireAuth(s.handleAdminThemeInstall, true))
	mux.HandleFunc("POST /api/admin/themes/install-official", s.requireAuth(s.handleAdminThemeInstallOfficial, true))
	mux.HandleFunc("POST /api/admin/themes/{id}/activate", s.requireAuth(s.handleAdminThemeActivate, true))
	mux.HandleFunc("POST /api/admin/themes/{id}/update", s.requireAuth(s.handleAdminThemeUpdate, true))
	mux.HandleFunc("DELETE /api/admin/themes/{id}", s.requireAuth(s.handleAdminTheme, true))
	mux.HandleFunc("GET /api/admin/themes/{id}/preview", s.requireAuth(s.handleAdminThemePreview, false))
	mux.HandleFunc("GET /api/admin/theme-settings", s.requireAuth(s.handleAdminGetThemeSettings, false))
	mux.HandleFunc("PUT /api/admin/theme-settings", s.requireAuth(s.handleAdminSaveThemeSettings, true))

	mux.HandleFunc("GET /api/admin/probe", s.requireAuth(s.requireModule("probe", s.handleAdminProbeSettings), false))
	mux.HandleFunc("PUT /api/admin/probe", s.requireAuth(s.requireModule("probe", s.handleAdminProbeSettings), true))
	mux.HandleFunc("GET /api/admin/monitors", s.requireAuth(s.requireModule("monitor", s.handleAdminMonitors), false))
	mux.HandleFunc("POST /api/admin/monitors", s.requireAuth(s.requireModule("monitor", s.handleAdminMonitors), true))
	mux.HandleFunc("PUT /api/admin/monitors/{id}", s.requireAuth(s.requireModule("monitor", s.handleAdminMonitor), true))
	mux.HandleFunc("DELETE /api/admin/monitors/{id}", s.requireAuth(s.requireModule("monitor", s.handleAdminMonitor), true))
	mux.HandleFunc("POST /api/admin/monitors/{id}/check", s.requireAuth(s.requireModule("monitor", s.handleAdminMonitorCheck), true))
	mux.HandleFunc("GET /api/admin/monitors/{id}/logs", s.requireAuth(s.requireModule("monitor", s.handleAdminMonitorLogs), false))

	mux.HandleFunc("GET /api/admin/insights", s.requireAuth(s.requireModule("stats", s.handleAdminInsights), false))
	mux.HandleFunc("GET /api/admin/analytics", s.requireAuth(s.requireModule("stats", s.handleAdminAnalytics), false))
	mux.HandleFunc("GET /api/admin/notify", s.requireAuth(s.handleAdminGetNotify, false))
	mux.HandleFunc("PUT /api/admin/notify", s.requireAuth(s.handleAdminSaveNotify, true))
	mux.HandleFunc("POST /api/admin/notify/test", s.requireAuth(s.handleAdminTestNotify, true))
	mux.HandleFunc("GET /api/admin/notification-templates", s.requireAuth(s.handleAdminNotificationTemplates, false))
	mux.HandleFunc("POST /api/admin/notification-templates/preview", s.requireAuth(s.handleAdminPreviewNotificationTemplate, true))
	mux.HandleFunc("PUT /api/admin/notification-templates/{scene}", s.requireAuth(s.handleAdminNotificationTemplate, true))
	mux.HandleFunc("POST /api/admin/notification-templates/{scene}", s.requireAuth(s.handleAdminNotificationTemplate, true))

	mux.HandleFunc("GET /api/admin/update", s.requireAuth(s.handleAdminUpdateState, false))
	mux.HandleFunc("POST /api/admin/update/check", s.requireAuth(s.handleAdminUpdateCheck, true))

	mux.HandleFunc("GET /api/admin/security/admin-path", s.requireAuth(s.handleAdminPathGet, false))
	mux.HandleFunc("PUT /api/admin/security/admin-path", s.requireAuth(s.handleAdminPathUpdate, true))

	// Batch 2: public newsletter endpoints, IndexNow and admin features.
	mux.HandleFunc("POST /api/v1/newsletter/subscribe", s.requireModule("newsletter", s.handleNewsletterSubscribe))
	mux.HandleFunc("GET /newsletter/confirm", s.requireModule("newsletter", s.handleNewsletterConfirmLanding))
	mux.HandleFunc("POST /api/v1/newsletter/confirm", s.requireModule("newsletter", s.handleNewsletterConfirm))
	mux.HandleFunc("/newsletter/unsubscribe", s.requireModule("newsletter", s.handleNewsletterUnsubscribePage))

	mux.HandleFunc("GET /api/admin/indexnow", s.requireAuth(s.requireModule("indexnow", s.handleAdminGetIndexNow), false))
	mux.HandleFunc("PUT /api/admin/indexnow", s.requireAuth(s.requireModule("indexnow", s.handleAdminSaveIndexNow), true))
	mux.HandleFunc("POST /api/admin/indexnow/regenerate", s.requireAuth(s.requireModule("indexnow", s.handleAdminRegenerateIndexNowKey), true))
	mux.HandleFunc("POST /api/admin/indexnow/submit", s.requireAuth(s.requireModule("indexnow", s.handleAdminSubmitIndexNow), true))

	mux.HandleFunc("GET /api/admin/webhooks", s.requireAuth(s.requireModule("webhooks", s.handleAdminListWebhooks), false))
	mux.HandleFunc("POST /api/admin/webhooks", s.requireAuth(s.requireModule("webhooks", s.handleAdminCreateWebhook), true))
	mux.HandleFunc("PUT /api/admin/webhooks/{id}", s.requireAuth(s.requireModule("webhooks", s.handleAdminUpdateWebhook), true))
	mux.HandleFunc("DELETE /api/admin/webhooks/{id}", s.requireAuth(s.requireModule("webhooks", s.handleAdminDeleteWebhook), true))
	mux.HandleFunc("POST /api/admin/webhooks/{id}/toggle", s.requireAuth(s.requireModule("webhooks", s.handleAdminToggleWebhook), true))
	mux.HandleFunc("POST /api/admin/webhooks/{id}/test", s.requireAuth(s.requireModule("webhooks", s.handleAdminTestWebhook), true))
	mux.HandleFunc("GET /api/admin/webhooks/{id}/deliveries", s.requireAuth(s.requireModule("webhooks", s.handleAdminListWebhookDeliveries), false))
	mux.HandleFunc("GET /api/admin/webhook-settings", s.requireAuth(s.requireModule("webhooks", s.handleAdminWebhookSettings), false))
	mux.HandleFunc("PUT /api/admin/webhook-settings", s.requireAuth(s.requireModule("webhooks", s.handleAdminWebhookSettings), true))

	mux.HandleFunc("GET /api/admin/content/export", s.requireAuth(s.handleAdminExport, false))
	mux.HandleFunc("POST /api/admin/content/import", s.requireAuth(s.handleAdminImport, true))

	mux.HandleFunc("GET /api/admin/newsletter/subscribers", s.requireAuth(s.requireModule("newsletter", s.handleAdminNewsletterSubscribers), false))
	mux.HandleFunc("GET /api/admin/newsletter/subscribers/export", s.requireAuth(s.requireModule("newsletter", s.handleAdminNewsletterExport), false))
	mux.HandleFunc("DELETE /api/admin/newsletter/subscribers/{id}", s.requireAuth(s.requireModule("newsletter", s.handleAdminDeleteNewsletterSubscriber), true))
	mux.HandleFunc("GET /api/admin/newsletter/stats", s.requireAuth(s.requireModule("newsletter", s.handleAdminNewsletterStats), false))
	mux.HandleFunc("GET /api/admin/newsletter/campaigns", s.requireAuth(s.requireModule("newsletter", s.handleAdminListNewsletterCampaigns), false))
	mux.HandleFunc("POST /api/admin/newsletter/campaigns", s.requireAuth(s.requireModule("newsletter", s.handleAdminCreateNewsletterCampaign), true))
	mux.HandleFunc("GET /api/admin/newsletter/campaigns/{id}", s.requireAuth(s.requireModule("newsletter", s.handleAdminGetNewsletterCampaign), false))
	mux.HandleFunc("PUT /api/admin/newsletter/campaigns/{id}", s.requireAuth(s.requireModule("newsletter", s.handleAdminUpdateNewsletterCampaign), true))
	mux.HandleFunc("DELETE /api/admin/newsletter/campaigns/{id}", s.requireAuth(s.requireModule("newsletter", s.handleAdminDeleteNewsletterCampaign), true))
	mux.HandleFunc("POST /api/admin/newsletter/campaigns/{id}/preview", s.requireAuth(s.requireModule("newsletter", s.handleAdminPreviewNewsletterCampaign), true))
	mux.HandleFunc("POST /api/admin/newsletter/campaigns/{id}/test", s.requireAuth(s.requireModule("newsletter", s.handleAdminTestNewsletterCampaign), true))
	mux.HandleFunc("POST /api/admin/newsletter/campaigns/{id}/send", s.requireAuth(s.requireModule("newsletter", s.handleAdminSendNewsletterCampaign), true))
	mux.HandleFunc("POST /api/admin/newsletter/campaigns/{id}/retry", s.requireAuth(s.requireModule("newsletter", s.handleAdminRetryNewsletterCampaign), true))
	mux.HandleFunc("GET /api/admin/newsletter/campaigns/{id}/deliveries", s.requireAuth(s.requireModule("newsletter", s.handleAdminNewsletterCampaignDeliveries), false))

	// Embedded admin console, uploaded media and public frontend. Both forms of
	// the mount path serve the console directly; no redirect is involved.
	mux.HandleFunc(adminPath, s.handleAdminStatic)
	mux.HandleFunc(adminPath+"/", s.handleAdminStatic)
	mux.HandleFunc("/setup", s.handleSetupShortcut)
	mux.HandleFunc("/setup/", s.handleSetupShortcut)
	// Shared browser render assets (KaTeX, Mermaid, Markdown styles). Served
	// at a stable root path so both the admin console and public frontend can
	// reference them regardless of the configured admin mount path.
	mux.HandleFunc("GET /assets/mote/", s.handleRenderAssets)
	mux.HandleFunc("/favicon.ico", s.handleFavicon)
	mux.HandleFunc("/favicon.png", s.handleFavicon)
	mux.HandleFunc("/apple-touch-icon.png", s.handleFavicon)
	mux.HandleFunc("/media/", s.handleMedia)
	mux.HandleFunc("/", s.handleFrontend)

	return s.middleware(mux)
}

// hasRoutePrefix reports whether path is prefix itself or lives below it.
func hasRoutePrefix(path, prefix string) bool {
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

func (s *Server) isAdminPath(path string) bool {
	s.mu.RLock()
	adminPath := s.adminPath
	s.mu.RUnlock()
	return hasRoutePrefix(path, adminPath)
}

func (s *Server) adminPathNow() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.adminPath
}

// routeHandler returns the handler and retirement state for path from one
// consistent snapshot. Reading the path and handler under the same lock closes
// the race where a request passes the old-path guard just as the console moves.
func (s *Server) routeHandler(path string) (http.Handler, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if hasRoutePrefix(path, s.adminPath) {
		return s.handler, false
	}
	for retired := range s.retiredAdminPath {
		if hasRoutePrefix(path, retired) {
			return nil, true
		}
	}
	return s.handler, false
}

// isRetiredAdminPath reports whether path belongs to a previous console mount.
func (s *Server) isRetiredAdminPath(path string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if hasRoutePrefix(path, s.adminPath) {
		return false
	}
	for retired := range s.retiredAdminPath {
		if hasRoutePrefix(path, retired) {
			return true
		}
	}
	return false
}

// ---------------- Middleware ----------------

func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if s.isAdminPath(r.URL.Path) || hasRoutePrefix(r.URL.Path, "/setup") {
			w.Header().Set("X-Frame-Options", "DENY")
		} else {
			w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		}
		if s.applyCORS(w, r) {
			return
		}
		if s.demo && s.demoRestricted(r) {
			writeFail(w, http.StatusForbidden, "demo_restricted", "演示站不能修改这项设置，数据每小时重置")
			return
		}
		if !s.isAdminPath(r.URL.Path) && s.blockedIP(r) {
			writeFail(w, http.StatusForbidden, "ip_blocked", "该访问地址已被站点管理员阻止")
			return
		}
		if s.privateBlocks(r.URL.Path) {
			writeFail(w, http.StatusUnauthorized, "private_site", "站点当前为私有模式")
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") || s.isAdminPath(r.URL.Path) || hasRoutePrefix(r.URL.Path, "/setup") {
			w.Header().Set("Cache-Control", "no-store")
		}
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			if recovered := recover(); recovered != nil {
				slog.Error("panic serving request", "path", r.URL.Path, "panic", recovered)
				if !rec.wrote {
					writeFail(rec, http.StatusInternalServerError, "internal_error", "服务器内部错误")
				}
			}
			slog.Info("http", "method", r.Method, "path", r.URL.Path, "status", rec.status,
				"duration_ms", time.Since(start).Milliseconds(), "ip", clientIP(r))
		}()
		next.ServeHTTP(rec, r)
	})
}

// demoRestricted blocks the small set of operations that change how the demo
// itself runs, expose private configuration, or trigger outbound side effects.
// Content editing, comments, reactions, passkeys and media uploads stay
// available for the full experience; the database and uploads are reset by the
// deployment every hour.
func (s *Server) demoRestricted(r *http.Request) bool {
	p := r.URL.Path

	// Full downloads and configuration dumps are blocked for every method.
	// The auto-backup status endpoint is the one exception: the admin UI shows
	// its settings read-only on demo sites, and the handler scrubs remote
	// credentials and local file lists before responding.
	if p == "/api/admin/backup" || hasRoutePrefix(p, "/api/admin/restore") ||
		(hasRoutePrefix(p, "/api/admin/auto-backup") && !(r.Method == http.MethodGet && p == "/api/admin/auto-backup")) ||
		hasRoutePrefix(p, "/api/admin/notify") ||
		hasRoutePrefix(p, "/api/admin/notification-templates") ||
		hasRoutePrefix(p, "/api/admin/newsletter/campaigns") && r.Method != http.MethodGet ||
		hasRoutePrefix(p, "/api/admin/newsletter/subscribers") && (r.Method != http.MethodGet || p == "/api/admin/newsletter/subscribers/export") ||
		(hasRoutePrefix(p, "/api/admin/webhooks") || hasRoutePrefix(p, "/api/admin/webhook-settings")) && r.Method != http.MethodGet ||
		hasRoutePrefix(p, "/api/admin/indexnow") ||
		hasRoutePrefix(p, "/api/admin/link-checks") && r.Method != http.MethodGet ||
		hasRoutePrefix(p, "/api/admin/content") ||
		hasRoutePrefix(p, "/api/admin/api-keys") ||
		hasRoutePrefix(p, "/api/admin/mobile") ||
		hasRoutePrefix(p, "/api/auth/sessions") {
		return true
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return false
	}
	switch {
	case p == "/api/auth/password",
		hasRoutePrefix(p, "/api/auth/2fa"),
		hasRoutePrefix(p, "/api/admin/menu"),
		hasRoutePrefix(p, "/api/admin/nav"),
		hasRoutePrefix(p, "/api/admin/settings"),
		hasRoutePrefix(p, "/api/admin/modules"),
		hasRoutePrefix(p, "/api/admin/themes"),
		p == "/api/admin/theme-settings",
		hasRoutePrefix(p, "/api/admin/probe"),
		hasRoutePrefix(p, "/api/admin/monitors"),
		hasRoutePrefix(p, "/api/admin/update"),
		hasRoutePrefix(p, "/api/admin/security/admin-path"):
		return true
	}
	return false
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (w *statusRecorder) WriteHeader(status int) {
	if !w.wrote {
		w.status = status
		w.wrote = true
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusRecorder) Write(b []byte) (int, error) {
	if !w.wrote {
		w.wrote = true
	}
	return w.ResponseWriter.Write(b)
}

// ---------------- State accessors ----------------

func (s *Server) db() *store.Store {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.st
}

func (s *Server) config() *config.Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

func (s *Server) configSnapshot() config.Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.cfg == nil {
		return config.Config{}
	}
	cp := *s.cfg
	if s.cfg.PendingSite != nil {
		site := *s.cfg.PendingSite
		cp.PendingSite = &site
	}
	cp.RetiredAdminPaths = append([]string(nil), s.cfg.RetiredAdminPaths...)
	return cp
}

func (s *Server) setStore(st *store.Store) {
	// Stop every background worker against the old database before it is
	// closed, then start a fresh generation against the new one.
	s.stopBackgroundWorkers()
	s.mu.Lock()
	old := s.st
	s.st = st
	s.mu.Unlock()
	if old != nil && old != st {
		_ = old.Close()
	}
	if st != nil {
		s.startBackgroundWorkers()
	}
}

func (s *Server) replaceConfig(cfg *config.Config) {
	s.mu.Lock()
	s.cfg = cfg
	s.mu.Unlock()
}

func (s *Server) updateConfig(mutate func(*config.Config)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Mutate and persist a copy so a failed write never leaves the live server
	// running with an unsaved configuration.
	next := *s.cfg
	if s.cfg.PendingSite != nil {
		pending := *s.cfg.PendingSite
		next.PendingSite = &pending
	}
	if len(s.cfg.RetiredAdminPaths) > 0 {
		next.RetiredAdminPaths = append([]string(nil), s.cfg.RetiredAdminPaths...)
	}
	mutate(&next)
	if err := next.Save(); err != nil {
		return err
	}
	s.cfg = &next
	return nil
}

// ---------------- Static serving ----------------

func (s *Server) handleSetupShortcut(w http.ResponseWriter, r *http.Request) {
	if s.configSnapshot().Initialized {
		http.NotFound(w, r)
		return
	}
	s.serveAdminIndex(w)
}

// serveAdminIndex serves the console shell without a redirect. The setup
// wizard uses the same embedded application, so /setup stays a stable entry
// point regardless of MOTE_ADMIN_PATH.
func (s *Server) serveAdminIndex(w http.ResponseWriter) {
	if s.adminFS == nil {
		http.Error(w, "404 page not found", http.StatusNotFound)
		return
	}
	data, err := fs.ReadFile(s.adminFS, "index.html")
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "admin_ui_missing", "控制台资源缺失")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy",
		"default-src 'self'; img-src 'self' data: blob: https:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; font-src 'self' data:; frame-ancestors 'none'")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(renderAdminIndex(data, s.adminPathNow()))
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	status := "ok"
	dbState := "disabled"
	if st := s.db(); st != nil {
		dbState = "connected"
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := st.Ping(ctx); err != nil {
			status = "degraded"
			dbState = "error"
		}
	}
	writeOK(w, map[string]any{
		"status":   status,
		"database": dbState,
		"version":  version.Version,
		"time":     time.Now().Unix(),
	}, nil)
}

func (s *Server) handleVersion(w http.ResponseWriter, r *http.Request) {
	writeOK(w, versionPayload(), nil)
}

func (s *Server) handleAdminStatic(w http.ResponseWriter, r *http.Request) {
	if s.isRetiredAdminPath(r.URL.Path) {
		w.Header().Set("Cache-Control", "no-store")
		writeFail(w, http.StatusUnauthorized, "unauthorized", "未授权")
		return
	}
	if s.adminFS == nil {
		http.NotFound(w, r)
		return
	}
	adminPath := s.adminPathNow()
	rel := strings.TrimPrefix(r.URL.Path, adminPath)
	rel = strings.TrimPrefix(rel, "/")
	rel = path.Clean("/" + rel)
	rel = strings.TrimPrefix(rel, "/")
	if rel == "" {
		rel = "index.html"
	}
	if strings.Contains(rel, "..") {
		w.Header().Set("Cache-Control", "no-store")
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(s.adminFS, rel)
	if err != nil {
		// Unknown paths belong to the SPA router; missing asset files do not.
		if strings.Contains(path.Base(rel), ".") {
			http.NotFound(w, r)
			return
		}
		rel = "index.html"
		data, err = fs.ReadFile(s.adminFS, rel)
		if err != nil {
			writeFail(w, http.StatusInternalServerError, "admin_ui_missing", "控制台资源缺失")
			return
		}
	}
	w.Header().Set("Content-Type", contentTypeFor(rel))
	w.Header().Set("Content-Security-Policy",
		"default-src 'self'; img-src 'self' data: blob: https:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; font-src 'self' data:; frame-ancestors 'none'")
	if rel == "index.html" {
		data = renderAdminIndex(data, adminPath)
		w.Header().Set("Cache-Control", "no-store")
	} else {
		// Revalidate console assets on every load so a new binary never pairs
		// a fresh ES module with a stale one from the browser cache.
		w.Header().Set("Cache-Control", "no-cache")
	}
	_, _ = w.Write(data)
}

// renderAdminIndex substitutes the console mount path into its asset and
// metadata references so the same embedded files work under any prefix.
func renderAdminIndex(data []byte, adminPath string) []byte {
	return bytes.ReplaceAll(data, []byte("__MOTE_ADMIN_PATH__"), []byte(html.EscapeString(adminPath)))
}

// isFrontendDocumentPath reports whether a path is a public document route.
// Slugs may contain dots (for example "分享一个-.cc-域名"), so the static file
// extension check must not turn those pages into 404s.
func isFrontendDocumentPath(p string) bool {
	switch p {
	case "/", "/moments", "/nav", "/archive", "/search", "/probe", "/detection", "/links":
		return true
	}
	for _, prefix := range []string{"/post/", "/page/", "/tag/", "/category/"} {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return false
}

// handleRenderAssets serves the embedded Markdown renderer dependencies.
func (s *Server) handleRenderAssets(w http.ResponseWriter, r *http.Request) {
	rel := strings.TrimPrefix(r.URL.Path, "/assets/mote/")
	rel = path.Clean("/" + rel)
	rel = strings.TrimPrefix(rel, "/")
	if rel == "" || strings.Contains(rel, "..") {
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(renderassets.FS, rel)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentTypeFor(rel))
	if strings.HasPrefix(rel, "vendor/") || strings.HasPrefix(rel, "fonts/files/") ||
		(rel == "fonts/fonts.css" && r.URL.Query().Get("v") != "") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	_, _ = w.Write(data)
}

// noThemeCopy explains the next actionable step without exposing the
// configurable admin mount path on public pages.
func noThemeCopy(language string) (string, string) {
	if i18n.Normalize(language) == "en" {
		return "Site unavailable", "No theme is installed or enabled. Sign in to the admin console, open System → Themes, and install the official theme or upload a theme package."
	}
	return "站点暂不可用", "尚未安装或启用任何主题。请登录管理后台 → 系统 → 主题管理，安装官方主题或上传主题包。"
}

func (s *Server) handleFrontend(w http.ResponseWriter, r *http.Request) {
	cfg := s.configSnapshot()
	if !cfg.Initialized {
		http.Redirect(w, r, "/setup", http.StatusFound)
		return
	}
	if s.handleIndexNowKeyFile(w, r) {
		return
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		if target := s.resolvePublicRedirect(r); target != "" {
			if q := r.URL.RawQuery; q != "" {
				if strings.Contains(target, "?") {
					target += "&" + q
				} else {
					target += "?" + q
				}
			}
			http.Redirect(w, r, target, http.StatusMovedPermanently)
			return
		}
	}
	switch {
	case r.URL.Path == "/links" && !s.moduleEnabled("links"):
		http.NotFound(w, r)
		return
	case (r.URL.Path == "/probe" || r.URL.Path == "/detection") && !s.moduleEnabled("probe") && !s.moduleEnabled("monitor"):
		http.NotFound(w, r)
		return
	}
	root := s.activeFrontendRoot()
	if root == nil {
		sc, err := s.siteSettings()
		if err != nil {
			sc = defaultSiteConfig()
		}
		title, message := noThemeCopy(sc.Language)
		s.writeErrorPage(w, r, sc, http.StatusServiceUnavailable, title, message)
		return
	}
	rel := path.Clean("/" + r.URL.Path)
	rel = strings.TrimPrefix(rel, "/")
	if rel == "" {
		rel = "index.html"
	}
	if strings.Contains(rel, "..") {
		w.Header().Set("Cache-Control", "no-store")
		http.NotFound(w, r)
		return
	}
	// Serve runtime configuration for the embedded template. All API and media
	// requests are same-origin in the single-domain deployment.
	if rel == "assets/config.js" {
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=60")
		_, _ = w.Write([]byte("window.MOTE_CONFIG = " + mustJSON(s.frontendConfig(r)) + ";\n"))
		return
	}
	data, err := fs.ReadFile(root, rel)
	if err != nil {
		if strings.Contains(path.Base(rel), ".") && !isFrontendDocumentPath("/"+rel) {
			w.Header().Set("Cache-Control", "no-store")
			http.NotFound(w, r)
			return
		}
		rel = "index.html"
		data, err = fs.ReadFile(root, rel)
		if err != nil {
			http.NotFound(w, r)
			return
		}
	}
	w.Header().Set("Content-Type", contentTypeFor(rel))
	if strings.HasPrefix(rel, "assets/") && !s.activeThemeIsExternal() {
		w.Header().Set("Cache-Control", "public, max-age=3600")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	if rel == "index.html" {
		sc, err := s.siteSettings()
		if err != nil {
			s.writeErrorPage(w, r, SiteConfig{Title: "Mote", Language: "zh-CN"}, http.StatusInternalServerError, "", "")
			return
		}
		if sc.Private {
			s.writeErrorPage(w, r, sc, http.StatusUnauthorized, "", "")
			return
		}
		view, err := s.resolveSEO(r, sc)
		if err != nil {
			pageErr := pageErrorFrom(err)
			s.writeErrorPage(w, r, sc, pageErr.Status, pageErr.Title, pageErr.Message)
			return
		}
		if view.Status >= http.StatusBadRequest {
			s.writeErrorPage(w, r, sc, view.Status, "", "")
			return
		}
		main, err := s.renderMain(r, view, sc)
		if err != nil {
			pageErr := pageErrorFrom(err)
			s.writeErrorPage(w, r, sc, pageErr.Status, pageErr.Title, pageErr.Message)
			return
		}
		if s.isNonPublicHost(r, sc) {
			view.NoIndex = true
		}
		if view.NoIndex {
			w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		}
		if !s.moduleEnabled("newsletter") {
			sc.NewsletterFormEnabled = false
		}
		data = injectSEO(data, sc.Language, s.seoHead(view, sc))
		data = injectMain(data, main)
		data = injectBranding(data, sc)
		data = injectAnalytics(data, sc.Analytics)
		if t, ok := s.activeTheme(); ok && s.homeHeroHTML(r, sc, t) != "" {
			data = bytes.Replace(data, []byte("<body>"), []byte(`<body class="has-hero">`), 1)
		}
		data = injectMenuForPath(data, s.visibleMenu(), r.URL.Path, requestOrigin(r))
	}
	_, _ = w.Write(data)
}

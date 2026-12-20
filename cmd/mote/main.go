// Command mote runs the self-hosted Mote blog and navigation server.
package main

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	mote "github.com/usxs/mote"
	"github.com/usxs/mote/internal/adminui"
	"github.com/usxs/mote/internal/backup"
	"github.com/usxs/mote/internal/config"
	"github.com/usxs/mote/internal/server"
	"github.com/usxs/mote/internal/store"
	"github.com/usxs/mote/internal/update"
	"github.com/usxs/mote/internal/version"
)

const defaultUpdateRepo = "usxs/mote"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "admin" {
		if err := runAdmin(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "错误:", err)
			os.Exit(1)
		}
		return
	}
	if err := run(); err != nil {
		slog.Error("mote failed to start", "error", err)
		os.Exit(1)
	}
}

func run() error {
	var (
		dataDir   = flag.String("data-dir", "", "data directory (default: ./data, env MOTE_DATA_DIR)")
		listen    = flag.String("listen", "", "listen address (default: :8787, env MOTE_LISTEN)")
		doVersion = flag.Bool("version", false, "print version and exit")
	)
	flag.Parse()
	if *doVersion {
		fmt.Printf("mote %s (commit %s, built %s)\n", version.Version, version.Commit, version.BuildDate)
		return nil
	}

	// Flags participate in config loading so that config.json is read from and
	// written to the directory the operator actually chose.
	if *dataDir != "" {
		if err := os.Setenv("MOTE_DATA_DIR", *dataDir); err != nil {
			return fmt.Errorf("set MOTE_DATA_DIR: %w", err)
		}
	}
	if *listen != "" {
		if err := os.Setenv("MOTE_LISTEN", *listen); err != nil {
			return fmt.Errorf("set MOTE_LISTEN: %w", err)
		}
	}
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}

	tlsCertFile := strings.TrimSpace(os.Getenv("MOTE_TLS_CERT"))
	tlsKeyFile := strings.TrimSpace(os.Getenv("MOTE_TLS_KEY"))
	if (tlsCertFile == "") != (tlsKeyFile == "") {
		return fmt.Errorf("MOTE_TLS_CERT and MOTE_TLS_KEY must be set together")
	}
	var tlsConfig *tls.Config
	if tlsCertFile != "" {
		cert, err := tls.LoadX509KeyPair(tlsCertFile, tlsKeyFile)
		if err != nil {
			return fmt.Errorf("load TLS certificate: %w", err)
		}
		tlsConfig = &tls.Config{
			Certificates: []tls.Certificate{cert},
			MinVersion:   tls.VersionTLS12,
			NextProtos:   []string{"http/1.1"},
		}
	}

	logLevel := slog.LevelInfo
	if os.Getenv("MOTE_DEBUG") != "" {
		logLevel = slog.LevelDebug
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel}))
	slog.SetDefault(logger)

	// A backup uploaded from the admin console is applied before the database
	// is opened, so the live SQLite file is never swapped under a running pool.
	var restoreNotice *server.RestoreNotice
	if restored, err := backup.ApplyPending(context.Background(), cfg); err != nil {
		// Keep the site available with its existing data. The pending marker is
		// left in place so the restore can be retried or replaced.
		slog.Error("apply pending restore failed; starting with existing data", "error", err)
	} else if restored != nil {
		slog.Info("pending backup restored",
			"database", restored.Database,
			"backup_created_at", restored.CreatedAt,
			"previous_data", restored.PreRestoreDir)
		restoreNotice = &server.RestoreNotice{
			Database:        restored.Database,
			AppVersion:      restored.AppVersion,
			BackupCreatedAt: restored.CreatedAt.Unix(),
			PreviousDataDir: restored.PreRestoreDir,
		}
	}

	var st *store.Store
	if cfg.Initialized {
		st, err = store.Open(cfg.Database, cfg.DataDir)
		if err != nil {
			return fmt.Errorf("open database: %w", err)
		}
		defer st.Close()
		if err := st.PurgeExpiredSessions(context.Background()); err != nil {
			slog.Warn("purge expired sessions failed", "error", err)
		}
	} else {
		slog.Info("instance is not initialised yet; the setup wizard will start", "url", "http://"+displayHost(cfg.Listen)+cfg.AdminPath+"/setup")
	}

	adminFS, err := fs.Sub(adminui.FS, "static")
	if err != nil {
		return fmt.Errorf("admin assets: %w", err)
	}
	frontendFS, err := fs.Sub(mote.Frontend, "frontend")
	if err != nil {
		return fmt.Errorf("frontend assets: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	updater := update.New(defaultUpdateRepo, version.Version, os.Getenv("MOTE_UPDATE_TOKEN"))
	if updater.Enabled() {
		go updater.Start(ctx, 6*time.Hour)
	}

	srv, err := server.New(server.Options{
		Config:        cfg,
		Store:         st,
		AdminFS:       adminFS,
		FrontendFS:    frontendFS,
		OpenAPI:       mote.OpenAPI,
		Updater:       updater,
		SetupToken:    os.Getenv("MOTE_SETUP_TOKEN"),
		RestoreNotice: restoreNotice,
	})
	if err != nil {
		return fmt.Errorf("build server: %w", err)
	}
	defer srv.Close()

	handler := http.Handler(srv)
	if tlsConfig != nil {
		handler = redirectPlaintextToHTTPS(srv)
	}
	httpServer := &http.Server{
		Addr:              cfg.Listen,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	serve := httpServer.ListenAndServe
	if tlsConfig != nil {
		ln, err := net.Listen("tcp", cfg.Listen)
		if err != nil {
			return fmt.Errorf("listen %s: %w", cfg.Listen, err)
		}
		serve = func() error {
			return httpServer.Serve(newTLSSniffListener(ln, tlsConfig))
		}
	}
	scheme := "http"
	if tlsConfig != nil {
		scheme = "https"
	}
	errCh := make(chan error, 1)
	go func() {
		slog.Info("mote is running", "listen", cfg.Listen, "scheme", scheme, "version", version.Version, "data", cfg.DataDir)
		if !cfg.Initialized {
			slog.Info("open the setup wizard", "url", scheme+"://"+displayHost(cfg.Listen)+cfg.AdminPath+"/setup")
		}
		errCh <- serve()
	}()

	select {
	case <-ctx.Done():
		slog.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown: %w", err)
		}
		return nil
	case err := <-errCh:
		if err == http.ErrServerClosed {
			return nil
		}
		return err
	}
}

func displayHost(listen string) string {
	switch listen {
	case "", ":8787":
		return "127.0.0.1:8787"
	}
	if listen[0] == ':' {
		return "127.0.0.1" + listen
	}
	if listen == "0.0.0.0:8787" {
		return "127.0.0.1:8787"
	}
	return listen
}

package server

import (
	"context"
	"errors"
	"image"
	"io"
	"time"

	"github.com/usxs/mote/internal/server/media"
	"github.com/usxs/mote/internal/server/monitor"
	"github.com/usxs/mote/internal/server/probe"
	"github.com/usxs/mote/internal/server/redirects"
	"github.com/usxs/mote/internal/server/sitecfg"
	"github.com/usxs/mote/internal/server/webhooks"
	"github.com/usxs/mote/internal/store"
)

// The service accessors below lazily construct the isolated domain services
// and inject the server's dynamic dependencies. A server can be constructed
// as a struct literal in tests, so every accessor must work without New().
//
// Store access is always passed as a function (s.db) rather than a snapshot
// pointer: setup and restore flows swap the store on a live Server.

func (s *Server) redirectsService() *redirects.Service {
	s.svcMu.Lock()
	defer s.svcMu.Unlock()
	if s.redirectsSvc == nil {
		s.redirectsSvc = redirects.New(s.db)
	}
	return s.redirectsSvc
}

func (s *Server) probeService() *probe.Service {
	s.svcMu.Lock()
	defer s.svcMu.Unlock()
	if s.probeSvc == nil {
		s.probeSvc = probe.New(probe.Deps{
			DB: s.db,
			Load: func() (sitecfg.ProbeConfig, error) {
				sc, err := s.siteSettings()
				return sc.Probe, err
			},
			Save: func(ctx context.Context, cfg sitecfg.ProbeConfig) error {
				st := s.db()
				if st == nil {
					return errors.New("store unavailable")
				}
				return st.SetSettings(ctx, map[string]string{"site.probe": sitecfg.JSON(cfg)})
			},
		})
	}
	return s.probeSvc
}

func (s *Server) webhooksService() *webhooks.Service {
	s.svcMu.Lock()
	defer s.svcMu.Unlock()
	if s.webhooksSvc == nil {
		s.webhooksSvc = webhooks.New(webhooks.Deps{
			DB:        s.db,
			Gate:      func() bool { return s.moduleEnabled("webhooks") },
			RetryBase: func() time.Duration { return s.webhookRetryBase },
		})
	}
	return s.webhooksSvc
}

func (s *Server) monitorService() *monitor.Service {
	s.svcMu.Lock()
	defer s.svcMu.Unlock()
	if s.monitorSvc == nil {
		s.monitorSvc = monitor.New(monitor.Deps{
			DB:              s.db,
			DispatchWebhook: s.dispatchWebhook,
		})
	}
	return s.monitorSvc
}

func (s *Server) mediaService() *media.Service {
	s.svcMu.Lock()
	defer s.svcMu.Unlock()
	if s.mediaSvc == nil {
		s.mediaSvc = media.New(media.Deps{
			DB:          s.db,
			Uploads:     func() string { return s.uploads },
			Demo:        func() bool { return s.demo },
			Initialized: func() bool { return s.configSnapshot().Initialized },
		})
	}
	return s.mediaSvc
}

// Thin facades keep existing call sites (contentio, favicon, tests) stable
// while the implementation lives in the media subpackage.

func (s *Server) mediaUploadLimit() int64 { return s.mediaService().UploadLimit() }

func (s *Server) mediaUploadLimitLabel() string {
	return s.mediaService().UploadLimitLabel()
}

func (s *Server) processMediaUpload(file io.Reader, filename, mime, ext string) (*store.Media, error) {
	return s.mediaService().ProcessUpload(file, filename, mime, ext)
}

func (s *Server) removeMediaFiles(m *store.Media) { s.mediaService().RemoveFiles(m) }

func safeFilename(name string) string { return media.SafeFilename(name) }

func resizeImage(src image.Image, width, height int) image.Image {
	return media.ResizeImage(src, width, height)
}

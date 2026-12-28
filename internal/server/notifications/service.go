// Package notifications owns comment/link notification configuration, template
// rendering and delivery for the Mote server.
package notifications

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/usxs/mote/internal/server/httpx"
	"github.com/usxs/mote/internal/store"
)

// SiteConfig is the narrow slice of site settings notifications depend on.
type SiteConfig struct {
	Title       string
	Description string
	Logo        string
	Language    string
	SiteURL     string
	Copyright   string
}

// Deps are the narrow ports the notification service needs from the server.
// DB is fetched dynamically so setup/restore swaps are picked up.
type Deps struct {
	DB           func() *store.Store
	SiteSettings func() SiteConfig
	Initialized  func() bool
}

const notificationDeliveryConcurrency = 16

// Service owns notification settings, templates and delivery.
type Service struct {
	deps Deps

	mu     sync.Mutex
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	sem    chan struct{}
}

// New creates a notification service. Delivery starts immediately; the
// server worker calls Stop/Start around store swaps and shutdown.
func New(deps Deps) *Service {
	s := &Service{deps: deps, sem: make(chan struct{}, notificationDeliveryConcurrency)}
	s.Start()
	return s
}

// Start enables asynchronous best-effort notification delivery.
func (s *Service) Start() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx != nil && s.ctx.Err() == nil {
		return
	}
	s.ctx, s.cancel = context.WithCancel(context.Background())
}

// Stop cancels in-flight deliveries and waits for them to finish. Calls made
// after Stop are dropped until Start is called again.
func (s *Service) Stop() {
	s.mu.Lock()
	cancel := s.cancel
	s.cancel = nil
	s.ctx = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.wg.Wait()
}

// async runs a bounded best-effort delivery tracked by the service lifecycle.
func (s *Service) async(fn func(context.Context)) {
	s.mu.Lock()
	parent := s.ctx
	select {
	case s.sem <- struct{}{}:
	default:
		s.mu.Unlock()
		return
	}
	if parent == nil || parent.Err() != nil {
		<-s.sem
		s.mu.Unlock()
		return
	}
	s.wg.Add(1)
	s.mu.Unlock()

	go func() {
		defer s.wg.Done()
		defer func() { <-s.sem }()
		ctx, cancel := context.WithTimeout(parent, 25*time.Second)
		defer cancel()
		fn(ctx)
	}()
}

func (s *Service) db() *store.Store {
	if s.deps.DB == nil {
		return nil
	}
	return s.deps.DB()
}

func (s *Service) siteConfig() SiteConfig {
	if s.deps.SiteSettings == nil {
		return SiteConfig{}
	}
	return s.deps.SiteSettings()
}

func (s *Service) initialized() bool {
	return s.deps.Initialized != nil && s.deps.Initialized()
}

func (s *Service) requireStore(w http.ResponseWriter) *store.Store {
	return httpx.RequireStore(w, s.db())
}

func (s *Service) badRequest(w http.ResponseWriter, message string) {
	httpx.BadRequest(w, message)
}

func writeOK(w http.ResponseWriter, data any, meta any) {
	httpx.WriteOK(w, data, meta)
}

func writeFail(w http.ResponseWriter, status int, code, message string) {
	httpx.WriteFail(w, status, code, message)
}

func writeStoreError(w http.ResponseWriter, err error) {
	httpx.WriteStoreError(w, err)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) bool {
	return httpx.DecodeJSON(w, r, dst, maxBytes)
}

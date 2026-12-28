package server

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/usxs/mote/internal/lifecycle"
	"github.com/usxs/mote/internal/server/webhooks"
)

// Background workers are lifecycle components registered in a single manager.
// Registering them together gives restart/shutdown one lock, one order and one
// place to wait for in-flight work. Individual wrappers below are kept for the
// rest of the server package and existing tests.

func (s *Server) ensureWorkers() {
	s.workersOnce.Do(func() {
		s.monitorWorker = &monitorWorker{s: s}
		s.autoBackupWorker = &autoBackupWorker{s: s}
		s.recycleWorker = &recycleWorker{s: s}
		s.webhookWorker = &webhookWorker{s: s}
		s.indexNowWorker = &indexNowWorker{s: s}
		s.newsletterWorker = &newsletterWorker{s: s}
		s.linkCheckWorker = &linkCheckWorker{s: s}
		s.notificationsWorker = &notificationsWorker{s: s}
		for _, component := range []lifecycle.Component{
			s.monitorWorker,
			s.autoBackupWorker,
			s.recycleWorker,
			s.webhookWorker,
			s.indexNowWorker,
			s.newsletterWorker,
			s.linkCheckWorker,
			s.notificationsWorker,
		} {
			if err := s.workers.Register(component); err != nil {
				slog.Warn("register background worker failed", "component", component.Name(), "err", err)
			}
		}
	})
}

func (s *Server) restartWorkers(names ...string) {
	s.ensureWorkers()
	if err := s.workers.Restart(names...); err != nil && !errors.Is(err, lifecycle.ErrClosed) {
		slog.Warn("restart background workers failed", "components", names, "err", err)
	}
}

func (s *Server) stopWorker(name string) {
	s.ensureWorkers()
	if err := s.workers.Stop(name); err != nil && !errors.Is(err, lifecycle.ErrClosed) {
		slog.Warn("stop background worker failed", "component", name, "err", err)
	}
}

// ---------------- monitor ----------------

type monitorWorker struct {
	s      *Server
	mu     sync.Mutex
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func (w *monitorWorker) Name() string { return "monitor" }
func (w *monitorWorker) Enabled() bool {
	return w.s.db() != nil && w.s.moduleEnabled("monitor")
}
func (w *monitorWorker) Start() error {
	if w.s.db() == nil {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.mu.Lock()
	w.cancel = cancel
	w.wg.Add(1)
	w.mu.Unlock()
	go func() {
		defer w.wg.Done()
		w.s.runMonitorScheduler(ctx)
	}()
	return nil
}
func (w *monitorWorker) Stop() error {
	w.mu.Lock()
	cancel := w.cancel
	w.cancel = nil
	w.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	w.wg.Wait()
	return nil
}

// ---------------- auto backup ----------------

type autoBackupWorker struct {
	s *Server
}

func (w *autoBackupWorker) Name() string  { return "autobackup" }
func (w *autoBackupWorker) Enabled() bool { return w.s.db() != nil }
func (w *autoBackupWorker) Start() error  { w.s.startAutoBackupManager(); return nil }
func (w *autoBackupWorker) Stop() error   { w.s.stopAutoBackup(); return nil }

// ---------------- recycle cleanup ----------------

type recycleWorker struct {
	s      *Server
	mu     sync.Mutex
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func (w *recycleWorker) Name() string  { return "recycle" }
func (w *recycleWorker) Enabled() bool { return w.s.db() != nil }
func (w *recycleWorker) Start() error {
	if w.s.db() == nil {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.mu.Lock()
	w.cancel = cancel
	w.wg.Add(1)
	w.mu.Unlock()
	go func() {
		defer w.wg.Done()
		w.s.purgeExpiredRecycle(ctx)
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				w.s.purgeExpiredRecycle(ctx)
			}
		}
	}()
	return nil
}
func (w *recycleWorker) Stop() error {
	w.mu.Lock()
	cancel := w.cancel
	w.cancel = nil
	w.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	w.wg.Wait()
	return nil
}

// ---------------- webhook ----------------

type webhookWorker struct {
	s      *Server
	mu     sync.Mutex
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func (w *webhookWorker) Name() string { return "webhooks" }
func (w *webhookWorker) Enabled() bool {
	return w.s.db() != nil && w.s.moduleEnabled("webhooks")
}
func (w *webhookWorker) Start() error {
	st := w.s.db()
	if st == nil {
		return nil
	}
	// A previous process may have exited while holding a job lease. This is a
	// single-process scheduler, so clearing leases at startup is safe.
	initCtx, initCancel := context.WithTimeout(context.Background(), 5*time.Second)
	_ = st.ResetWebhookJobLocks(initCtx)
	initCancel()

	ctx, cancel := context.WithCancel(context.Background())
	w.mu.Lock()
	w.cancel = cancel
	w.wg.Add(webhooks.WebhookWorkerCount)
	w.mu.Unlock()
	for i := 0; i < webhooks.WebhookWorkerCount; i++ {
		go func() {
			defer w.wg.Done()
			w.s.webhooksService().Run(ctx)
		}()
	}
	return nil
}
func (w *webhookWorker) Stop() error {
	w.mu.Lock()
	cancel := w.cancel
	w.cancel = nil
	w.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	w.wg.Wait()
	return nil
}

// ---------------- indexnow ----------------

type indexNowWorker struct {
	s      *Server
	mu     sync.Mutex
	cancel context.CancelFunc
	wake   chan struct{}
	wg     sync.WaitGroup
}

func (w *indexNowWorker) Name() string { return "indexnow" }
func (w *indexNowWorker) Enabled() bool {
	return w.s.db() != nil && w.s.moduleEnabled("indexnow")
}
func (w *indexNowWorker) Start() error {
	if w.s.db() == nil {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	wake := make(chan struct{}, 1)
	w.mu.Lock()
	w.cancel = cancel
	w.wake = wake
	w.wg.Add(1)
	w.mu.Unlock()
	go func() {
		defer w.wg.Done()
		_ = w.s.processIndexNow(ctx)
		ticker := time.NewTicker(indexNowTicker)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			case <-wake:
			}
			_ = w.s.processIndexNow(ctx)
		}
	}()
	return nil
}
func (w *indexNowWorker) Stop() error {
	w.mu.Lock()
	cancel := w.cancel
	w.cancel = nil
	w.wake = nil
	w.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	w.wg.Wait()
	return nil
}
func (w *indexNowWorker) Wake() {
	w.mu.Lock()
	ch := w.wake
	w.mu.Unlock()
	if ch == nil {
		return
	}
	select {
	case ch <- struct{}{}:
	default:
	}
}

// ---------------- newsletter ----------------

type newsletterWorker struct {
	s      *Server
	mu     sync.Mutex
	cancel context.CancelFunc
	wake   chan struct{}
	wg     sync.WaitGroup
}

func (w *newsletterWorker) Name() string { return "newsletter" }
func (w *newsletterWorker) Enabled() bool {
	return w.s.db() != nil && w.s.moduleEnabled("newsletter")
}
func (w *newsletterWorker) Start() error {
	if w.s.db() == nil {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	wake := make(chan struct{}, 1)
	w.mu.Lock()
	w.cancel = cancel
	w.wake = wake
	w.wg.Add(1)
	w.mu.Unlock()
	go func() {
		defer w.wg.Done()
		w.s.processNewsletterQueue(ctx)
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-wake:
			case <-ticker.C:
			}
			w.s.processNewsletterQueue(ctx)
		}
	}()
	return nil
}
func (w *newsletterWorker) Stop() error {
	w.mu.Lock()
	cancel := w.cancel
	w.cancel = nil
	w.wake = nil
	w.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	w.wg.Wait()
	return nil
}
func (w *newsletterWorker) Wake() {
	w.mu.Lock()
	ch := w.wake
	w.mu.Unlock()
	if ch == nil {
		return
	}
	select {
	case ch <- struct{}{}:
	default:
	}
}

// ---------------- link check ----------------

type linkCheckWorker struct {
	s      *Server
	mu     sync.Mutex
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func (w *linkCheckWorker) Name() string  { return "linkcheck" }
func (w *linkCheckWorker) Enabled() bool { return w.s.db() != nil }
func (w *linkCheckWorker) Start() error {
	if w.s.db() == nil {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.mu.Lock()
	w.cancel = cancel
	w.wg.Add(1)
	w.mu.Unlock()
	go func() {
		defer w.wg.Done()
		timer := time.NewTimer(20 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				w.s.maybeRunScheduledLinkCheck(ctx)
				timer.Reset(time.Minute)
			}
		}
	}()
	return nil
}
func (w *linkCheckWorker) Stop() error {
	w.mu.Lock()
	cancel := w.cancel
	w.cancel = nil
	w.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	w.wg.Wait()
	return nil
}

// ---------------- notifications ----------------

// notificationsWorker ties asynchronous comment/link notification delivery to
// the server lifecycle so shutdown and store swaps cancel and wait for it.
type notificationsWorker struct {
	s *Server
}

func (w *notificationsWorker) Name() string  { return "notifications" }
func (w *notificationsWorker) Enabled() bool { return true }
func (w *notificationsWorker) Start() error {
	w.s.notificationsService().Start()
	return nil
}
func (w *notificationsWorker) Stop() error {
	w.s.notificationsService().Stop()
	return nil
}

// ---------------- compatibility wrappers ----------------

func (s *Server) startWebhookWorkers()   { s.restartWorkers("webhooks") }
func (s *Server) stopWebhookWorkers()    { s.stopWorker("webhooks") }
func (s *Server) startIndexNowWorker()   { s.restartWorkers("indexnow") }
func (s *Server) stopIndexNowWorker()    { s.stopWorker("indexnow") }
func (s *Server) startNewsletterWorker() { s.restartWorkers("newsletter") }
func (s *Server) stopNewsletterWorker()  { s.stopWorker("newsletter") }
func (s *Server) startLinkCheckWorker()  { s.restartWorkers("linkcheck") }
func (s *Server) stopLinkCheckWorker()   { s.stopWorker("linkcheck") }
func (s *Server) syncMonitorScheduler()  { s.restartWorkers("monitor") }
func (s *Server) stopMonitorScheduler()  { s.stopWorker("monitor") }
func (s *Server) startRecycleCleanup()   { s.restartWorkers("recycle") }
func (s *Server) stopRecycleCleanup()    { s.stopWorker("recycle") }
func (s *Server) syncAutoBackup()        { s.restartWorkers("autobackup") }

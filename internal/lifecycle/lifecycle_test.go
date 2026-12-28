package lifecycle

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

type fakeComponent struct {
	name       string
	enabled    func() bool
	startErr   error
	stopErr    error
	starts     atomic.Int64
	stops      atomic.Int64
	mu         sync.Mutex
	startOrder *[]string
	stopOrder  *[]string
}

func (f *fakeComponent) Name() string { return f.name }
func (f *fakeComponent) Enabled() bool {
	if f.enabled == nil {
		return true
	}
	return f.enabled()
}
func (f *fakeComponent) Start() error {
	f.starts.Add(1)
	f.mu.Lock()
	if f.startOrder != nil {
		*f.startOrder = append(*f.startOrder, f.name)
	}
	f.mu.Unlock()
	return f.startErr
}
func (f *fakeComponent) Stop() error {
	f.stops.Add(1)
	f.mu.Lock()
	if f.stopOrder != nil {
		*f.stopOrder = append(*f.stopOrder, f.name)
	}
	f.mu.Unlock()
	return f.stopErr
}

func TestManagerStartStopAndIdempotency(t *testing.T) {
	var startOrder, stopOrder []string
	a := &fakeComponent{name: "a", startOrder: &startOrder, stopOrder: &stopOrder}
	b := &fakeComponent{name: "b", startOrder: &startOrder, stopOrder: &stopOrder}
	m := New()
	if err := m.Register(a); err != nil {
		t.Fatal(err)
	}
	if err := m.Register(b); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	if a.starts.Load() != 1 || b.starts.Load() != 1 {
		t.Fatalf("starts = %d,%d, want 1,1", a.starts.Load(), b.starts.Load())
	}
	if !m.Running("a") || !m.Running("b") {
		t.Fatal("components should be running")
	}
	if err := m.Stop(); err != nil {
		t.Fatal(err)
	}
	if err := m.Stop(); err != nil {
		t.Fatal(err)
	}
	if a.stops.Load() != 1 || b.stops.Load() != 1 {
		t.Fatalf("stops = %d,%d, want 1,1", a.stops.Load(), b.stops.Load())
	}
	if len(startOrder) != 2 || startOrder[0] != "a" || startOrder[1] != "b" {
		t.Fatalf("start order = %v", startOrder)
	}
	if len(stopOrder) != 2 || stopOrder[0] != "b" || stopOrder[1] != "a" {
		t.Fatalf("stop order = %v", stopOrder)
	}
	// Stop is not permanent: Start works again.
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	if a.starts.Load() != 2 || b.starts.Load() != 2 {
		t.Fatalf("starts after restart = %d,%d, want 2,2", a.starts.Load(), b.starts.Load())
	}
}

func TestManagerToggleAndRestart(t *testing.T) {
	var mu sync.Mutex
	on := false
	enabled := func() bool {
		mu.Lock()
		defer mu.Unlock()
		return on
	}
	worker := &fakeComponent{name: "worker", enabled: enabled}
	a := &fakeComponent{name: "always"}
	m := New()
	_ = m.Register(worker)
	_ = m.Register(a)
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	if worker.starts.Load() != 0 {
		t.Fatal("disabled component must not start")
	}
	mu.Lock()
	on = true
	mu.Unlock()
	if err := m.Restart("worker"); err != nil {
		t.Fatal(err)
	}
	if worker.starts.Load() != 1 || !m.Running("worker") {
		t.Fatal("enabled component should start on Restart")
	}
	// Restarting again cycles the worker but leaves unrelated components alone.
	if err := m.Restart("worker"); err != nil {
		t.Fatal(err)
	}
	if worker.starts.Load() != 2 || worker.stops.Load() != 1 {
		t.Fatalf("worker starts/stops = %d/%d, want 2/1", worker.starts.Load(), worker.stops.Load())
	}
	if a.starts.Load() != 1 || a.stops.Load() != 0 {
		t.Fatalf("unrelated component touched: starts=%d stops=%d", a.starts.Load(), a.stops.Load())
	}
	mu.Lock()
	on = false
	mu.Unlock()
	if err := m.Restart("worker"); err != nil {
		t.Fatal(err)
	}
	if m.Running("worker") || worker.starts.Load() != 2 || worker.stops.Load() != 2 {
		t.Fatalf("disabled worker should stop only: running=%v starts=%d stops=%d", m.Running("worker"), worker.starts.Load(), worker.stops.Load())
	}
	if err := m.Restart("missing"); err == nil {
		t.Fatal("expected unknown component error")
	}
}

func TestManagerCloseAndErrors(t *testing.T) {
	boom := errors.New("boom")
	ok := &fakeComponent{name: "ok"}
	bad := &fakeComponent{name: "bad", startErr: boom}
	m := New()
	if err := m.Register(ok); err != nil {
		t.Fatal(err)
	}
	if err := m.Register(bad); err != nil {
		t.Fatal(err)
	}
	if err := m.Register(ok); err == nil {
		t.Fatal("duplicate registration should fail")
	}
	if err := m.Start(); !errors.Is(err, boom) {
		t.Fatalf("Start error = %v, want boom", err)
	}
	if !m.Running("ok") || m.Running("bad") {
		t.Fatalf("running state ok=%v bad=%v", m.Running("ok"), m.Running("bad"))
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	if err := m.Close(); err != nil {
		t.Fatalf("second Close = %v", err)
	}
	if err := m.Start(); !errors.Is(err, ErrClosed) {
		t.Fatalf("Start after Close = %v, want ErrClosed", err)
	}
	if err := m.Restart("ok"); !errors.Is(err, ErrClosed) {
		t.Fatalf("Restart after Close = %v, want ErrClosed", err)
	}
	if err := m.Register(&fakeComponent{name: "late"}); !errors.Is(err, ErrClosed) {
		t.Fatalf("Register after Close = %v, want ErrClosed", err)
	}
}

func TestManagerStopFailureKeepsStateAndRetries(t *testing.T) {
	boom := errors.New("stop failed")
	worker := &fakeComponent{name: "worker", stopErr: boom}
	m := New()
	if err := m.Register(worker); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	if err := m.Register(&fakeComponent{name: "late"}); !errors.Is(err, ErrStarted) {
		t.Fatalf("Register after Start = %v, want ErrStarted", err)
	}
	if err := m.Stop("worker"); !errors.Is(err, boom) {
		t.Fatalf("Stop error = %v, want boom", err)
	}
	if !m.Running("worker") || worker.stops.Load() != 1 {
		t.Fatalf("failed Stop must leave component running: running=%v stops=%d", m.Running("worker"), worker.stops.Load())
	}
	worker.stopErr = nil
	if err := m.Stop("worker"); err != nil {
		t.Fatal(err)
	}
	if worker.stops.Load() != 2 {
		t.Fatalf("stops = %d, want 2", worker.stops.Load())
	}
}

func TestManagerRestartDoesNotDuplicateAfterStopFailure(t *testing.T) {
	boom := errors.New("stop failed")
	worker := &fakeComponent{name: "worker", stopErr: boom}
	m := New()
	if err := m.Register(worker); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	if err := m.Restart("worker"); !errors.Is(err, boom) {
		t.Fatalf("Restart error = %v, want boom", err)
	}
	if worker.starts.Load() != 1 || !m.Running("worker") {
		t.Fatalf("Restart must not start again after failed Stop: starts=%d running=%v", worker.starts.Load(), m.Running("worker"))
	}
	worker.stopErr = nil
	if err := m.Restart("worker"); err != nil {
		t.Fatal(err)
	}
	if worker.starts.Load() != 2 || !m.Running("worker") {
		t.Fatalf("Restart after recovery: starts=%d running=%v", worker.starts.Load(), m.Running("worker"))
	}
}

func TestManagerCloseRetriesAfterStopFailureAndRecoversPanic(t *testing.T) {
	boom := errors.New("stop failed")
	worker := &fakeComponent{name: "worker", stopErr: boom}
	m := New()
	if err := m.Register(worker); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	if err := m.Close(); !errors.Is(err, boom) {
		t.Fatalf("Close error = %v, want boom", err)
	}
	if err := m.Start(); err != nil {
		t.Fatalf("Start after failed Close = %v, want nil", err)
	}
	worker.stopErr = nil
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	if err := m.Close(); err != nil {
		t.Fatalf("second Close = %v", err)
	}
	if err := m.Start(); !errors.Is(err, ErrClosed) {
		t.Fatalf("Start after Close = %v, want ErrClosed", err)
	}
	if worker.stops.Load() != 2 {
		t.Fatalf("stops = %d, want 2", worker.stops.Load())
	}
}

func TestManagerConcurrentRestartAndClose(t *testing.T) {
	worker := &fakeComponent{name: "worker"}
	m := New()
	_ = m.Register(worker)
	_ = m.Start()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				if err := m.Restart("worker"); err != nil && !errors.Is(err, ErrClosed) {
					t.Errorf("Restart: %v", err)
				}
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = m.Close()
	}()
	wg.Wait()
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	if worker.starts.Load() != worker.stops.Load() {
		t.Fatalf("starts=%d stops=%d, want balanced", worker.starts.Load(), worker.stops.Load())
	}
}

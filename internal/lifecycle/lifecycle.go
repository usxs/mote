// Package lifecycle provides a small manager for long-running background
// components. It centralizes start/stop/restart ordering and makes Close
// idempotent and safe for concurrent callers.
package lifecycle

import (
	"errors"
	"fmt"
	"sort"
	"sync"
)

// ErrClosed is returned when a manager is started or restarted after Close.
var ErrClosed = errors.New("lifecycle: manager is closed")

// ErrStarted is returned when a component is registered after Start.
var ErrStarted = errors.New("lifecycle: manager already started")

// Component is a long-running background worker. Start and Stop must be safe to
// call repeatedly from the manager; Stop must not return until the worker has
// stopped using its dependencies.
type Component interface {
	Name() string
	Start() error
	Stop() error
}

// Toggle is an optional interface for components whose running state follows
// dynamic configuration. When Enabled returns false, Manager.Start and
// Manager.Restart stop the component instead of starting it.
type Toggle interface {
	Enabled() bool
}

type entry struct {
	component Component
	order     int
	running   bool
}

// Manager owns a set of lifecycle components. Its zero value is ready to use.
type Manager struct {
	mu      sync.Mutex
	entries []*entry
	byName  map[string]*entry
	started bool
	closed  bool
}

// New returns an empty Manager.
func New() *Manager {
	return &Manager{}
}

// Register adds a component. It must be called before Start; registering after
// the manager has started is rejected to avoid inconsistent runtime state.
func (m *Manager) Register(component Component) error {
	if component == nil {
		return errors.New("lifecycle: nil component")
	}
	name := component.Name()
	if name == "" {
		return errors.New("lifecycle: component name is required")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return ErrClosed
	}
	if m.started {
		return ErrStarted
	}
	if m.byName == nil {
		m.byName = make(map[string]*entry)
	}
	if _, exists := m.byName[name]; exists {
		return fmt.Errorf("lifecycle: duplicate component %q", name)
	}
	e := &entry{component: component, order: len(m.entries)}
	m.entries = append(m.entries, e)
	m.byName[name] = e
	return nil
}

// Start starts every registered component whose Enabled (if implemented) is
// true. Already-running components are left untouched.
func (m *Manager) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return ErrClosed
	}
	m.started = true
	var errs []error
	for _, e := range m.entries {
		if err := m.startEntryLocked(e); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Stop stops the named components, or every running component when no names
// are supplied, in reverse registration order. It is idempotent and does not
// permanently close the manager.
func (m *Manager) Stop(names ...string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(names) == 0 {
		return m.stopAllLocked()
	}
	selected, err := m.selectLocked(names)
	if err != nil {
		return err
	}
	return m.stopEntriesLocked(selected)
}

// Close permanently stops all components. Subsequent Start and Restart calls
// fail with ErrClosed; repeated Close calls are no-ops.
func (m *Manager) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil
	}
	if err := m.stopAllLocked(); err != nil {
		return err
	}
	m.closed = true
	return nil
}

// Restart stops and starts the named components (or every component when no
// names are supplied). Components that are disabled after the restart are only
// stopped. Calls are serialized with Start/Stop/Close.
func (m *Manager) Restart(names ...string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return ErrClosed
	}
	selected, err := m.selectLocked(names)
	if err != nil {
		return err
	}
	m.started = true
	var errs []error
	failed := make(map[*entry]bool)
	for i := len(selected) - 1; i >= 0; i-- {
		e := selected[i]
		if err := m.stopEntryLocked(e); err != nil {
			failed[e] = true
			errs = append(errs, err)
		}
	}
	for _, e := range selected {
		if failed[e] {
			continue
		}
		if err := m.startEntryLocked(e); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// selectLocked resolves a component name list into entries. An empty list
// selects every registered component.
func (m *Manager) selectLocked(names []string) ([]*entry, error) {
	if len(names) == 0 {
		return m.entries, nil
	}
	selected := make([]*entry, 0, len(names))
	seen := make(map[string]struct{}, len(names))
	for _, name := range names {
		e, ok := m.byName[name]
		if !ok {
			return nil, fmt.Errorf("lifecycle: unknown component %q", name)
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		selected = append(selected, e)
	}
	sort.Slice(selected, func(i, j int) bool { return selected[i].order < selected[j].order })
	return selected, nil
}

// stopEntriesLocked stops the selected entries in reverse registration order.
func (m *Manager) stopEntriesLocked(selected []*entry) error {
	var errs []error
	for i := len(selected) - 1; i >= 0; i-- {
		if err := m.stopEntryLocked(selected[i]); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Running reports whether the named component is currently running. It is
// primarily useful for diagnostics and tests.
func (m *Manager) Running(name string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.byName[name]
	return ok && e.running
}

func (m *Manager) startEntryLocked(e *entry) error {
	if toggle, ok := e.component.(Toggle); ok && !toggle.Enabled() {
		if e.running {
			return m.stopEntryLocked(e)
		}
		return nil
	}
	if e.running {
		return nil
	}
	if err := callSafely(e.component.Start); err != nil {
		return fmt.Errorf("lifecycle: start %s: %w", e.component.Name(), err)
	}
	e.running = true
	return nil
}

func (m *Manager) stopEntryLocked(e *entry) error {
	if !e.running {
		return nil
	}
	if err := callSafely(e.component.Stop); err != nil {
		return fmt.Errorf("lifecycle: stop %s: %w", e.component.Name(), err)
	}
	e.running = false
	return nil
}

// callSafely converts a component panic into an error so a failing Stop does
// not leave the manager holding stale running state or crash the process.
func callSafely(fn func() error) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("panic: %v", recovered)
		}
	}()
	return fn()
}

func (m *Manager) stopAllLocked() error {
	var errs []error
	for i := len(m.entries) - 1; i >= 0; i-- {
		if err := m.stopEntryLocked(m.entries[i]); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

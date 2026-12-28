package authn

import (
	"sync"
	"time"
)

// Entry is one short-lived server-side authentication challenge. The stored
// payload is JSON (WebAuthn SessionData) or empty (TOTP second step).
type Entry struct {
	ID      string
	Kind    string
	AdminID int64
	Name    string
	Data    []byte
	Expires time.Time
	// Attempts counts failed verifications for challenges that allow retries
	// (the TOTP second step). WebAuthn challenges are single-use.
	Attempts int
}

// Challenges keeps authentication challenges in memory. Challenges are short
// lived (minutes) and tied to one server process, which is appropriate for
// Mote's single-backend-binary deployment model.
type Challenges struct {
	mu    sync.Mutex
	items map[string]*Entry
}

// NewChallenges constructs an empty challenge store.
func NewChallenges() *Challenges {
	return &Challenges{items: make(map[string]*Entry)}
}

// Put stores a challenge without a display name.
func (c *Challenges) Put(kind string, adminID int64, data []byte, ttl time.Duration) string {
	return c.PutWithName(kind, adminID, "", data, ttl)
}

// PutWithName stores a challenge with an optional display name and returns its
// opaque identifier.
func (c *Challenges) PutWithName(kind string, adminID int64, name string, data []byte, ttl time.Duration) string {
	id := RandomHex(24)
	entry := &Entry{
		ID:      id,
		Kind:    kind,
		AdminID: adminID,
		Name:    name,
		Data:    data,
		Expires: time.Now().Add(ttl),
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.items) > 4096 {
		now := time.Now()
		for key, item := range c.items {
			if now.After(item.Expires) {
				delete(c.items, key)
			}
		}
	}
	c.items[id] = entry
	return id
}

// Get returns a challenge without consuming it. Expired entries are removed.
func (c *Challenges) Get(id, kind string) (*Entry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.items[id]
	if !ok || entry.Kind != kind {
		return nil, false
	}
	if time.Now().After(entry.Expires) {
		delete(c.items, id)
		return nil, false
	}
	return entry, true
}

// Consume atomically removes and returns a challenge.
func (c *Challenges) Consume(id, kind string) (*Entry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.items[id]
	if !ok || entry.Kind != kind {
		return nil, false
	}
	if time.Now().After(entry.Expires) {
		delete(c.items, id)
		return nil, false
	}
	delete(c.items, id)
	return entry, true
}

// Verify atomically validates and consumes a challenge with retry support.
// The verify callback runs while the challenge is exclusively locked, so two
// concurrent requests cannot both succeed for the same challenge. It returns
// the consumed entry (nil when the challenge is unknown or expired), the
// attempt count after a failed verification (limit when expired) and whether
// verification succeeded.
func (c *Challenges) Verify(id, kind string, limit int, verify func() bool) (*Entry, int, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.items[id]
	if !ok || entry.Kind != kind {
		return nil, limit, false
	}
	if time.Now().After(entry.Expires) {
		delete(c.items, id)
		return nil, limit, false
	}
	if verify() {
		delete(c.items, id)
		return entry, 0, true
	}
	entry.Attempts++
	if entry.Attempts >= limit {
		delete(c.items, id)
	}
	return entry, entry.Attempts, false
}

// Fail records a failed attempt and returns the new attempt count. When the
// limit is reached the challenge is discarded.
func (c *Challenges) Fail(id, kind string, limit int) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.items[id]
	if !ok || entry.Kind != kind {
		return limit
	}
	entry.Attempts++
	if entry.Attempts >= limit {
		delete(c.items, id)
	}
	return entry.Attempts
}

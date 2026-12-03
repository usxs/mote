package server

import (
	"sync"
	"time"
)

// challengeEntry is one short-lived server-side authentication challenge. The
// stored payload is JSON (WebAuthn SessionData) or empty (TOTP second step).
type challengeEntry struct {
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

// challengeStore keeps authentication challenges in memory. Challenges are
// short lived (minutes) and tied to one server process, which is appropriate
// for Mote's single-binary deployment model.
type challengeStore struct {
	mu    sync.Mutex
	items map[string]*challengeEntry
}

func newChallengeStore() *challengeStore {
	return &challengeStore{items: make(map[string]*challengeEntry)}
}

func (c *challengeStore) put(kind string, adminID int64, data []byte, ttl time.Duration) string {
	return c.putWithName(kind, adminID, "", data, ttl)
}

func (c *challengeStore) putWithName(kind string, adminID int64, name string, data []byte, ttl time.Duration) string {
	id := randomHex(24)
	entry := &challengeEntry{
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

// get returns a challenge without consuming it. Expired entries are removed.
func (c *challengeStore) get(id, kind string) (*challengeEntry, bool) {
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

// consume atomically removes and returns a challenge.
func (c *challengeStore) consume(id, kind string) (*challengeEntry, bool) {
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

// fail records a failed attempt and returns the new attempt count. When the
// limit is reached the challenge is discarded.
func (c *challengeStore) fail(id, kind string, limit int) int {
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

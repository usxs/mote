package authn

import (
	"sort"
	"sync"
	"time"
)

const (
	maxRateLimiterEntries = 5000
	rateLimiterStaleAge   = 30 * time.Minute
	rateLimiterEvictBatch = 500
)

type rateEntry struct {
	tokens float64
	last   time.Time
}

// RateLimiter is an in-memory token-bucket limiter keyed by an arbitrary
// string. perMinute sets the sustained refill rate and burst sets the bucket
// capacity.
type RateLimiter struct {
	mu      sync.Mutex
	entries map[string]*rateEntry
	perSec  float64
	burst   float64
}

// NewRateLimiter constructs a limiter that refills perMinute tokens per minute
// up to burst tokens.
func NewRateLimiter(perMinute, burst float64) *RateLimiter {
	return &RateLimiter{
		entries: map[string]*rateEntry{},
		perSec:  perMinute / 60.0,
		burst:   burst,
	}
}

// Allow reports whether key may consume one token now.
func (l *RateLimiter) Allow(key string) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	e, ok := l.entries[key]
	if !ok {
		if len(l.entries) >= maxRateLimiterEntries {
			l.makeRoomLocked(now)
		}
		l.entries[key] = &rateEntry{tokens: l.burst - 1, last: now}
		return true
	}
	e.tokens += now.Sub(e.last).Seconds() * l.perSec
	if e.tokens > l.burst {
		e.tokens = l.burst
	}
	e.last = now
	if e.tokens < 1 {
		return false
	}
	e.tokens--
	return true
}

// makeRoomLocked keeps the keyed map bounded: it first drops stale buckets and,
// if the table is still full, evicts the oldest batch so a flood of unique keys
// cannot grow memory without bound or force a full scan on every request.
func (l *RateLimiter) makeRoomLocked(now time.Time) {
	for k, e := range l.entries {
		if now.Sub(e.last) > rateLimiterStaleAge {
			delete(l.entries, k)
		}
	}
	if len(l.entries) < maxRateLimiterEntries {
		return
	}
	type entryAge struct {
		key  string
		last time.Time
	}
	ages := make([]entryAge, 0, len(l.entries))
	for k, e := range l.entries {
		ages = append(ages, entryAge{key: k, last: e.last})
	}
	sort.Slice(ages, func(i, j int) bool { return ages[i].last.Before(ages[j].last) })
	evict := rateLimiterEvictBatch
	if evict > len(ages) {
		evict = len(ages)
	}
	for _, item := range ages[:evict] {
		delete(l.entries, item.key)
	}
}

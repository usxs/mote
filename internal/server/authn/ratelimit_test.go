package authn

import (
	"fmt"
	"testing"
)

func TestRateLimiterBoundsUniqueKeys(t *testing.T) {
	l := NewRateLimiter(1000, 1000)
	for i := 0; i < maxRateLimiterEntries+1500; i++ {
		if !l.Allow(fmt.Sprintf("ip:%d", i)) {
			t.Fatalf("fresh key %d was unexpectedly limited", i)
		}
	}
	l.mu.Lock()
	n := len(l.entries)
	l.mu.Unlock()
	if n > maxRateLimiterEntries {
		t.Fatalf("rate limiter entries = %d, want <= %d", n, maxRateLimiterEntries)
	}
}

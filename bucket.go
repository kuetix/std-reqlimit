package reqlimit

import (
	"sync"
	"sync/atomic"
	"time"
)

// bucket is a standard token bucket: capacity `burst`, refilling at `rate`
// tokens/sec, one token spent per admitted request. Lazy refill - tokens
// are topped up on each Allow() call based on elapsed wall time, so an idle
// bucket costs nothing between requests (no background goroutine per
// bucket).
type bucket struct {
	mu     sync.Mutex
	tokens float64
	rate   float64
	burst  float64
	last   time.Time

	// lastUsed is read/written outside mu (via atomic) so the sweeper can
	// check idleness without taking the per-bucket lock on every pass.
	lastUsedUnixNano atomic.Int64
}

func newBucket(rate float64, burst int) *bucket {
	b := &bucket{
		tokens: float64(burst),
		rate:   rate,
		burst:  float64(burst),
		last:   time.Now(),
	}
	b.lastUsedUnixNano.Store(time.Now().UnixNano())
	return b
}

// allow reports whether one token is available right now, consuming it if
// so.
func (b *bucket) allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	now := time.Now()
	elapsed := now.Sub(b.last).Seconds()
	b.last = now
	if elapsed > 0 {
		b.tokens += elapsed * b.rate
		if b.tokens > b.burst {
			b.tokens = b.burst
		}
	}

	b.lastUsedUnixNano.Store(now.UnixNano())

	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

func (b *bucket) idleSince(now time.Time) time.Duration {
	return now.Sub(time.Unix(0, b.lastUsedUnixNano.Load()))
}

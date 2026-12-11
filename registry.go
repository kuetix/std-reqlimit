package reqlimit

import (
	"sync"
	"time"
)

// registry holds one token bucket per caller key, bounded in two
// independent ways so memory can't grow without limit:
//
//   - a single background sweeper (one ticker for the whole registry, not
//     one goroutine per bucket) evicts buckets idle longer than ttl.
//   - once the registry holds maxEntries buckets, new keys fall back to a
//     single shared bucket instead of growing the map further. That makes
//     rate limiting coarser under a flood of distinct callers (e.g. an IP
//     fallback key under a spoofed-source attack) rather than letting the
//     map, and the memory behind it, grow unbounded.
type registry struct {
	rate  float64
	burst int
	ttl   time.Duration
	max   int

	mu      sync.RWMutex
	buckets map[string]*bucket

	fallbackOnce sync.Once
	fallback     *bucket

	stop chan struct{}
	done chan struct{}
}

func newRegistry(rate float64, burst int, ttl time.Duration, max int) *registry {
	r := &registry{
		rate:    rate,
		burst:   burst,
		ttl:     ttl,
		max:     max,
		buckets: make(map[string]*bucket),
		stop:    make(chan struct{}),
		done:    make(chan struct{}),
	}
	go r.sweepLoop()
	return r
}

// get returns the bucket for key, creating one if the registry has room,
// or the shared fallback bucket once the registry is at capacity.
func (r *registry) get(key string) *bucket {
	r.mu.RLock()
	b, ok := r.buckets[key]
	full := len(r.buckets) >= r.max
	r.mu.RUnlock()
	if ok {
		return b
	}
	if full {
		return r.sharedFallback()
	}

	r.mu.Lock()
	if b, ok := r.buckets[key]; ok {
		r.mu.Unlock()
		return b
	}
	if len(r.buckets) >= r.max {
		r.mu.Unlock()
		return r.sharedFallback()
	}
	b = newBucket(r.rate, r.burst)
	r.buckets[key] = b
	r.mu.Unlock()
	return b
}

func (r *registry) sharedFallback() *bucket {
	r.fallbackOnce.Do(func() {
		r.fallback = newBucket(r.rate, r.burst)
	})
	return r.fallback
}

// allow is the one call sites need: resolve key's bucket and consume a
// token.
func (r *registry) allow(key string) bool {
	return r.get(key).allow()
}

func (r *registry) size() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.buckets)
}

func (r *registry) sweepLoop() {
	defer close(r.done)
	interval := r.ttl / 2
	if interval < time.Second {
		interval = time.Second
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-r.stop:
			return
		case now := <-t.C:
			r.sweep(now)
		}
	}
}

func (r *registry) sweep(now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for k, b := range r.buckets {
		if b.idleSince(now) > r.ttl {
			delete(r.buckets, k)
		}
	}
}

// Close stops the sweeper goroutine. Tests use this to avoid leaking
// goroutines across many short-lived registries; production registries
// live for the process lifetime and never call it.
func (r *registry) Close() {
	close(r.stop)
	<-r.done
}

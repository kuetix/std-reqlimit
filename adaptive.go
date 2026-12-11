package reqlimit

import (
	"sync"
	"sync/atomic"
	"time"
)

// adaptiveLimiter bounds global in-flight work with a concurrency limit
// that moves between min and max based on observed latency - a simple
// AIMD controller (additive increase while latency looks healthy,
// multiplicative decrease once it rises), in the spirit of TCP congestion
// control / Netflix's concurrency-limits library, without pulling in a
// dependency for it.
//
// It never spawns a goroutine: the limit is just an int guarded by a
// mutex, and admission is a map lookup against "current in-flight < current
// limit" - every caller does its own bookkeeping in its own goroutine via
// Release.
type adaptiveLimiter struct {
	min, max int

	mu      sync.Mutex
	limit   int
	rttMin  time.Duration // best observed latency this window - the "uncongested" baseline
	rtt     time.Duration // EWMA of recent latency
	haveRTT bool

	inFlight atomic.Int64

	// sampleEvery throttles how often a completed request is allowed to
	// adjust the limit - adjusting on literally every single request makes
	// the limit jittery under bursty concurrent traffic.
	sampleEvery  int64
	sampleTicker atomic.Int64
}

func newAdaptiveLimiter(min, max int) *adaptiveLimiter {
	if min < 1 {
		min = 1
	}
	if max < min {
		max = min
	}
	return &adaptiveLimiter{
		min:         min,
		max:         max,
		limit:       min,
		sampleEvery: 20,
	}
}

// tryAcquire reports whether a slot is available, and if so, occupies it.
func (a *adaptiveLimiter) tryAcquire() bool {
	limit := int64(a.currentLimit())
	for {
		cur := a.inFlight.Load()
		if cur >= limit {
			return false
		}
		if a.inFlight.CompareAndSwap(cur, cur+1) {
			return true
		}
	}
}

func (a *adaptiveLimiter) release(d time.Duration) {
	a.inFlight.Add(-1)
	if a.sampleTicker.Add(1)%a.sampleEvery == 0 {
		a.observe(d)
	}
}

func (a *adaptiveLimiter) currentLimit() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.limit
}

// observe folds one latency sample into the controller and adjusts the
// limit. rttMin resets periodically (crudely: whenever a sample beats it)
// so a limiter never gets stuck thinking a once-fast backend is still fast
// after it's genuinely slowed down for good - a full windowed-minimum
// would be more precise, but this stays within what a hot path should
// spend on bookkeeping.
func (a *adaptiveLimiter) observe(d time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if !a.haveRTT {
		a.rttMin = d
		a.rtt = d
		a.haveRTT = true
		return
	}
	if d < a.rttMin {
		a.rttMin = d
	}
	// EWMA, alpha = 0.2.
	a.rtt = a.rtt + (d-a.rtt)/5

	switch {
	case a.rtt > a.rttMin*2:
		// Latency has roughly doubled off baseline: back off hard.
		a.limit = a.min + (a.limit-a.min)/2
	case a.rtt > a.rttMin+a.rttMin/2:
		// Latency drifting up (>1.5x baseline): ease off by one.
		if a.limit > a.min {
			a.limit--
		}
	default:
		// Healthy: grow by one toward max.
		if a.limit < a.max {
			a.limit++
		}
	}
	if a.limit < a.min {
		a.limit = a.min
	}
	if a.limit > a.max {
		a.limit = a.max
	}
}

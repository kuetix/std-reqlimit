package reqlimit

import (
	"sync"
	"testing"
	"time"
)

func TestAdaptiveLimiterStartsAtMin(t *testing.T) {
	a := newAdaptiveLimiter(4, 100)
	if got := a.currentLimit(); got != 4 {
		t.Fatalf("expected initial limit = min (4), got %d", got)
	}
}

func TestAdaptiveLimiterNeverExceedsMax(t *testing.T) {
	a := newAdaptiveLimiter(1, 3)
	a.sampleEvery = 1 // adjust on every sample for a deterministic test
	for i := 0; i < 50; i++ {
		a.observe(time.Millisecond) // consistently healthy latency
	}
	if got := a.currentLimit(); got > 3 {
		t.Fatalf("limit exceeded max (3): got %d", got)
	}
}

func TestAdaptiveLimiterNeverBelowMin(t *testing.T) {
	a := newAdaptiveLimiter(5, 100)
	a.sampleEvery = 1
	a.observe(time.Millisecond) // establish rttMin baseline
	for i := 0; i < 20; i++ {
		a.observe(100 * time.Millisecond) // wildly degraded latency
	}
	if got := a.currentLimit(); got < 5 {
		t.Fatalf("limit fell below min (5): got %d", got)
	}
}

func TestAdaptiveLimiterGrowsWhenHealthy(t *testing.T) {
	a := newAdaptiveLimiter(1, 100)
	a.sampleEvery = 1
	a.observe(time.Millisecond)
	start := a.currentLimit()
	for i := 0; i < 10; i++ {
		a.observe(time.Millisecond)
	}
	if got := a.currentLimit(); got <= start {
		t.Fatalf("expected limit to grow from %d under healthy latency, got %d", start, got)
	}
}

func TestAdaptiveLimiterBacksOffUnderDegradedLatency(t *testing.T) {
	a := newAdaptiveLimiter(1, 100)
	a.sampleEvery = 1
	a.observe(time.Millisecond)
	for i := 0; i < 10; i++ {
		a.observe(time.Millisecond) // grow well above min first
	}
	grown := a.currentLimit()
	if grown <= 1 {
		t.Fatalf("setup failed: expected limit to have grown above 1, got %d", grown)
	}

	for i := 0; i < 5; i++ {
		a.observe(50 * time.Millisecond) // latency roughly 50x baseline
	}
	if got := a.currentLimit(); got >= grown {
		t.Fatalf("expected limit to back off from %d under degraded latency, got %d", grown, got)
	}
}

func TestAdaptiveLimiterTryAcquireRespectsLimit(t *testing.T) {
	a := newAdaptiveLimiter(2, 2) // fixed at 2
	if !a.tryAcquire() || !a.tryAcquire() {
		t.Fatal("expected the first two acquires to succeed")
	}
	if a.tryAcquire() {
		t.Fatal("expected a third acquire to fail at the limit")
	}
	a.release(time.Millisecond)
	if !a.tryAcquire() {
		t.Fatal("expected an acquire to succeed after a release")
	}
}

func TestAdaptiveLimiterConcurrentAcquireIsRaceSafe(t *testing.T) {
	a := newAdaptiveLimiter(10, 10)
	var wg sync.WaitGroup
	var mu sync.Mutex
	acquired := 0
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if a.tryAcquire() {
				mu.Lock()
				acquired++
				mu.Unlock()
				a.release(time.Microsecond)
			}
		}()
	}
	wg.Wait()
	if acquired == 0 {
		t.Fatal("expected at least some concurrent acquires to succeed")
	}
}

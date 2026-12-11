package reqlimit

import (
	"sync"
	"testing"
	"time"
)

func TestRegistryPerKeyIsolation(t *testing.T) {
	r := newRegistry(1, 1, time.Minute, 100)
	defer r.Close()

	if !r.allow("alice") {
		t.Fatal("alice's first call should be allowed")
	}
	if r.allow("alice") {
		t.Fatal("alice's second call should be rejected (burst 1)")
	}
	if !r.allow("bob") {
		t.Fatal("bob should have his own independent bucket")
	}
}

func TestRegistrySweepsIdleBuckets(t *testing.T) {
	if testing.Short() {
		t.Skip("sweeper tick floor is 1s; skipped under -short")
	}

	// sweepLoop clamps its tick interval to a 1s floor regardless of ttl,
	// so this needs a ttl under that floor and a sleep past the first tick.
	r := newRegistry(1, 1, 500*time.Millisecond, 100)
	defer r.Close()

	r.allow("alice")
	if r.size() != 1 {
		t.Fatalf("expected 1 tracked bucket, got %d", r.size())
	}

	time.Sleep(1200 * time.Millisecond) // past both the ttl and the first 1s tick
	if r.size() != 0 {
		t.Fatalf("expected idle bucket to be swept, still tracking %d", r.size())
	}
}

func TestRegistryFallsBackWhenFull(t *testing.T) {
	r := newRegistry(1, 1, time.Minute, 2)
	defer r.Close()

	r.allow("a")
	r.allow("b")
	if r.size() != 2 {
		t.Fatalf("expected 2 tracked buckets, got %d", r.size())
	}

	// A third distinct key should not grow the map past max - it shares
	// the fallback bucket instead.
	r.allow("c")
	if r.size() != 2 {
		t.Fatalf("expected registry to stay capped at 2, got %d", r.size())
	}
}

func TestRegistryConcurrentGetIsRaceSafe(t *testing.T) {
	r := newRegistry(1e6, 1000, time.Minute, 10_000)
	defer r.Close()

	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		key := "k"
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.allow(key)
		}()
	}
	wg.Wait()
}

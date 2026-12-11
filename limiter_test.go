package reqlimit

import (
	"sync"
	"testing"
	"time"
)

func testConfig() Config {
	return Config{
		Enabled:         true,
		PerUserRate:     1,
		PerUserBurst:    2,
		MinConcurrency:  2,
		MaxConcurrency:  4,
		BucketTTL:       time.Minute,
		MaxTrackedUsers: 1000,
	}
}

func TestLimiterDisabledAlwaysAdmits(t *testing.T) {
	cfg := testConfig()
	cfg.Enabled = false
	l := New(cfg)
	defer l.Close()

	for i := 0; i < 10; i++ {
		reason, done := l.Admit("same-key")
		if reason != Admitted {
			t.Fatalf("call %d: expected Admitted when disabled, got %v", i, reason)
		}
		done() // must not panic on a disabled Limiter's no-op Done
	}
}

func TestLimiterRejectsOverUserBurst(t *testing.T) {
	l := New(testConfig())
	defer l.Close()

	for i := 0; i < 2; i++ {
		reason, done := l.Admit("alice")
		if reason != Admitted {
			t.Fatalf("call %d: expected Admitted within burst, got %v", i, reason)
		}
		done()
	}
	if reason, _ := l.Admit("alice"); reason != RejectedUser {
		t.Fatalf("expected RejectedUser once burst exhausted, got %v", reason)
	}
	// A different caller has their own, untouched bucket.
	if reason, done := l.Admit("bob"); reason != Admitted {
		t.Fatalf("expected bob to be admitted independently, got %v", reason)
	} else {
		done()
	}
}

func TestLimiterRejectsOverGlobalConcurrency(t *testing.T) {
	cfg := testConfig()
	cfg.PerUserBurst = 100 // isolate the global limit from the per-user one
	l := New(cfg)
	defer l.Close()

	// The adaptive limiter starts at MinConcurrency and only grows once
	// release() has fed it enough latency samples to raise the cap - with
	// no observations yet, MinConcurrency is the effective ceiling here.
	var dones []Done
	for i := 0; i < cfg.MinConcurrency; i++ {
		reason, done := l.Admit("same-key")
		if reason != Admitted {
			t.Fatalf("call %d: expected Admitted up to MinConcurrency, got %v", i, reason)
		}
		dones = append(dones, done)
	}

	if reason, _ := l.Admit("same-key"); reason != RejectedGlobal {
		t.Fatalf("expected RejectedGlobal once at the current concurrency limit, got %v", reason)
	}

	dones[0]()
	if reason, done := l.Admit("same-key"); reason != Admitted {
		t.Fatalf("expected a slot to free up after a release, got %v", reason)
	} else {
		done()
	}
	for _, d := range dones[1:] {
		d()
	}
}

func TestLimiterDoneIsIdempotent(t *testing.T) {
	l := New(testConfig())
	defer l.Close()

	_, done := l.Admit("alice")
	done()
	done() // must not double-release the concurrency slot
	done()

	snap := l.Snapshot()
	if snap.ActiveRequests != 0 {
		t.Fatalf("expected ActiveRequests back to 0 after idempotent Done, got %d", snap.ActiveRequests)
	}
}

func TestLimiterTokenRoundTrip(t *testing.T) {
	cfg := testConfig()
	cfg.PerUserBurst = 100
	l := New(cfg)
	defer l.Close()

	reason, token := l.AdmitToken("alice")
	if reason != Admitted {
		t.Fatalf("expected Admitted, got %v", reason)
	}
	if token == "" {
		t.Fatal("expected a non-empty release token on admission")
	}
	if snap := l.Snapshot(); snap.ActiveRequests != 1 {
		t.Fatalf("expected 1 active request after AdmitToken, got %d", snap.ActiveRequests)
	}

	l.ReleaseToken(token)
	if snap := l.Snapshot(); snap.ActiveRequests != 0 {
		t.Fatalf("expected 0 active requests after ReleaseToken, got %d", snap.ActiveRequests)
	}
}

func TestLimiterReleaseTokenIgnoresGarbage(t *testing.T) {
	l := New(testConfig())
	defer l.Close()

	l.ReleaseToken("")             // from a rejected AdmitToken
	l.ReleaseToken("not-a-number") // defensively malformed input
	// Must not panic and must not touch metrics.
	if snap := l.Snapshot(); snap.ActiveRequests != 0 {
		t.Fatalf("expected garbage ReleaseToken to be a no-op, got %+v", snap)
	}
}

func TestLimiterSnapshotReflectsRejections(t *testing.T) {
	l := New(testConfig())
	defer l.Close()

	l.Admit("alice")
	l.Admit("alice")
	l.Admit("alice") // rejected: over burst

	snap := l.Snapshot()
	if snap.RejectedByUser != 1 {
		t.Fatalf("expected 1 user rejection, got %d", snap.RejectedByUser)
	}
	if snap.TrackedUsers != 1 {
		t.Fatalf("expected 1 tracked user, got %d", snap.TrackedUsers)
	}
}

func TestLimiterConcurrentAdmitIsRaceSafe(t *testing.T) {
	cfg := testConfig()
	cfg.PerUserBurst = 1000
	cfg.MaxConcurrency = 1000
	l := New(cfg)
	defer l.Close()

	var wg sync.WaitGroup
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reason, done := l.Admit("shared-key")
			if reason == Admitted {
				time.Sleep(time.Microsecond)
				done()
			}
		}(i)
	}
	wg.Wait()

	snap := l.Snapshot()
	if snap.ActiveRequests != 0 {
		t.Fatalf("expected all concurrent admits to be released, got %d active", snap.ActiveRequests)
	}
}

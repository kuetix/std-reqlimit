package reqlimit

import (
	"sync"
	"testing"
	"time"
)

func TestBucketAllowsBurstThenBlocks(t *testing.T) {
	b := newBucket(1, 3) // 1 token/sec, burst of 3

	for i := 0; i < 3; i++ {
		if !b.allow() {
			t.Fatalf("call %d: expected allow within burst", i)
		}
	}
	if b.allow() {
		t.Fatal("expected burst to be exhausted")
	}
}

func TestBucketRefillsOverTime(t *testing.T) {
	b := newBucket(1000, 1) // fast refill so the test doesn't sleep long
	if !b.allow() {
		t.Fatal("expected first call to be allowed")
	}
	if b.allow() {
		t.Fatal("expected bucket to be empty immediately after")
	}

	time.Sleep(5 * time.Millisecond) // >> 1/1000s needed for one token
	if !b.allow() {
		t.Fatal("expected a token to have refilled")
	}
}

func TestBucketNeverExceedsBurstCapacity(t *testing.T) {
	b := newBucket(1000, 2)
	time.Sleep(20 * time.Millisecond) // plenty of time to overfill if unbounded
	count := 0
	for b.allow() {
		count++
		if count > 2 {
			t.Fatalf("bucket allowed more than its burst capacity (2): got %d", count)
		}
	}
	if count != 2 {
		t.Fatalf("expected exactly 2 tokens available, got %d", count)
	}
}

func TestBucketConcurrentAllowIsRaceSafe(t *testing.T) {
	b := newBucket(1e6, 1000)
	var wg sync.WaitGroup
	var mu sync.Mutex
	allowed := 0
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if b.allow() {
				mu.Lock()
				allowed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if allowed == 0 {
		t.Fatal("expected at least some concurrent calls to be allowed")
	}
}

package reqlimit

import (
	"strconv"
	"testing"
	"time"
)

func BenchmarkBucketAllow(b *testing.B) {
	bk := newBucket(1e9, 1e6) // effectively never exhausted, isolates allow()'s own cost
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		bk.allow()
	}
}

func BenchmarkRegistryAllowSameKey(b *testing.B) {
	r := newRegistry(1e9, 1e6, time.Minute, 10_000)
	defer r.Close()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.allow("same-key")
	}
}

func BenchmarkRegistryAllowDistinctKeys(b *testing.B) {
	r := newRegistry(1e9, 1e6, time.Minute, 1_000_000)
	defer r.Close()
	keys := make([]string, 1024)
	for i := range keys {
		keys[i] = "key-" + strconv.Itoa(i)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.allow(keys[i%len(keys)])
	}
}

func BenchmarkLimiterAdmitRelease(b *testing.B) {
	cfg := Config{
		Enabled:         true,
		PerUserRate:     1e9,
		PerUserBurst:    1e6,
		MinConcurrency:  10_000,
		MaxConcurrency:  10_000,
		BucketTTL:       time.Minute,
		MaxTrackedUsers: 1_000_000,
	}
	l := New(cfg)
	defer l.Close()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, done := l.Admit("bench-key")
		done()
	}
}

func BenchmarkLimiterAdmitReleaseParallel(b *testing.B) {
	cfg := Config{
		Enabled:         true,
		PerUserRate:     1e9,
		PerUserBurst:    1e6,
		MinConcurrency:  10_000,
		MaxConcurrency:  10_000,
		BucketTTL:       time.Minute,
		MaxTrackedUsers: 1_000_000,
	}
	l := New(cfg)
	defer l.Close()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			_, done := l.Admit("bench-key")
			done()
		}
	})
}

func BenchmarkAdaptiveLimiterTryAcquireRelease(b *testing.B) {
	a := newAdaptiveLimiter(10_000, 10_000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a.tryAcquire()
		a.release(time.Microsecond)
	}
}

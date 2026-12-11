package reqlimit

import (
	"strconv"
	"sync"
	"time"
)

// Reason identifies why Admit refused a request.
type Reason int

const (
	// Admitted means the request was let through.
	Admitted Reason = iota
	// RejectedUser means the caller's own token bucket was empty.
	RejectedUser
	// RejectedGlobal means the global adaptive concurrency limit was full.
	RejectedGlobal
)

// Limiter is the protocol-independent core: Request -> per-user limiter ->
// adaptive/global limiter -> application handler. Both the HTTP middleware
// and the Cue UDP/WebSocket handler call Admit with whatever identity they
// can cheaply establish for that protocol (a session/bearer token or
// client IP for HTTP, the envelope's securityKey for Cue) and get back a
// single Reason plus (on admission) a Done func to call when the request
// finishes, which both releases the concurrency slot and feeds the
// latency sample that drives the adaptive controller.
//
// A zero-value Limiter is not usable - construct with New.
type Limiter struct {
	cfg      Config
	users    *registry
	global   *adaptiveLimiter
	m        metrics
	closeAll sync.Once
}

// Done is returned by Admit on success; callers must call it exactly once
// when the admitted request finishes.
type Done func()

// New builds a Limiter from cfg. Safe for concurrent use. Most hosts want
// Default instead: New is for a host that deliberately needs more than one
// independently-configured Limiter in the same process (e.g. a tighter
// limit around one specific expensive route), or for tests.
func New(cfg Config) *Limiter {
	return &Limiter{
		cfg:    cfg,
		users:  newRegistry(cfg.PerUserRate, cfg.PerUserBurst, cfg.BucketTTL, cfg.MaxTrackedUsers),
		global: newAdaptiveLimiter(cfg.MinConcurrency, cfg.MaxConcurrency),
	}
}

var (
	defaultOnce    sync.Once
	defaultLimiter *Limiter
)

// Default returns the process-wide Limiter, built from DefaultConfig() on
// first use. Every entry point a host wires up - an HTTPMiddleware call, a
// direct Admit for a non-HTTP transport, and the reqlimit/limiter WSL
// transitions - should go through Default rather than each constructing
// its own New(DefaultConfig()), otherwise they silently end up as
// independent limiters splitting the same traffic instead of sharing one
// set of buckets and counters.
func Default() *Limiter {
	defaultOnce.Do(func() { defaultLimiter = New(DefaultConfig()) })
	return defaultLimiter
}

// Admit checks userKey's rate limit, then the global adaptive concurrency
// limit, in that order (a caller already over their own limit shouldn't
// consume a scarce global slot just to be told no). When cfg.Enabled is
// false, Admit always admits - a disabled Limiter costs one bool check on
// the hot path.
func (l *Limiter) Admit(userKey string) (Reason, Done) {
	reason, start, ok := l.admit(userKey)
	if !ok {
		return reason, nil
	}
	var once sync.Once
	done := func() {
		once.Do(func() { l.finish(start) })
	}
	return Admitted, done
}

// AdmitToken is Admit's WSL-friendly twin: a workflow engine has no way to
// hold a Go closure across states, so instead of a Done func this returns
// an opaque string token a later, separate ReleaseToken call hands back.
// Every Admit/AdmitToken that returns Admitted must be matched by exactly
// one Done()/ReleaseToken call.
func (l *Limiter) AdmitToken(userKey string) (Reason, string) {
	reason, start, ok := l.admit(userKey)
	if !ok {
		return reason, ""
	}
	return Admitted, strconv.FormatInt(start.UnixNano(), 10)
}

// ReleaseToken finishes the admission AdmitToken started. A malformed or
// empty token (e.g. from a disabled Limiter, which mints no real token) is
// silently ignored - same "never let limiter bookkeeping break the real
// request" posture as the rest of this package.
func (l *Limiter) ReleaseToken(token string) {
	nanos, err := strconv.ParseInt(token, 10, 64)
	if err != nil {
		return
	}
	l.finish(time.Unix(0, nanos))
}

// admit runs the shared per-user + global checks. ok=false means the
// request was rejected (reason explains why); ok=true returns the start
// time the caller must hand back to finish via Done/ReleaseToken.
func (l *Limiter) admit(userKey string) (reason Reason, start time.Time, ok bool) {
	if !l.cfg.Enabled {
		return Admitted, time.Time{}, true
	}

	if !l.users.allow(userKey) {
		l.m.rejectedUser.Add(1)
		return RejectedUser, time.Time{}, false
	}

	if !l.global.tryAcquire() {
		l.m.rejectedGlobal.Add(1)
		return RejectedGlobal, time.Time{}, false
	}

	l.m.activeRequests.Add(1)
	return Admitted, time.Now(), true
}

// finish releases the concurrency slot acquired by admit and feeds the
// adaptive controller + latency metrics. A zero start (a disabled
// Limiter's Admit never acquired a slot) is a no-op.
func (l *Limiter) finish(start time.Time) {
	if start.IsZero() {
		return
	}
	d := time.Since(start)
	l.global.release(d)
	l.m.activeRequests.Add(-1)
	l.m.recordLatency(d.Nanoseconds())
}

// Snapshot returns the current observability view.
// Enabled reports whether this Limiter is actively enforcing (Config.
// Enabled) - useful for an observability view to show "off" rather than a
// misleadingly healthy-looking all-zero snapshot.
func (l *Limiter) Enabled() bool { return l.cfg.Enabled }

func (l *Limiter) Snapshot() Snapshot {
	count := l.m.latencyCount.Load()
	var avgMs float64
	if count > 0 {
		avgMs = float64(l.m.latencySumNanos.Load()) / float64(count) / 1e6
	}
	return Snapshot{
		CurrentConcurrencyLimit: l.global.currentLimit(),
		ActiveRequests:          l.m.activeRequests.Load(),
		TrackedUsers:            l.users.size(),
		RejectedByUser:          l.m.rejectedUser.Load(),
		RejectedGlobal:          l.m.rejectedGlobal.Load(),
		LatencyAvgMs:            avgMs,
		LatencyMaxMs:            float64(l.m.latencyMaxNanos.Load()) / 1e6,
	}
}

// Close stops the Limiter's background sweeper. Only needed by tests that
// create many short-lived Limiters; a process-lifetime Limiter never calls
// it.
func (l *Limiter) Close() {
	l.closeAll.Do(func() {
		l.users.Close()
	})
}

package reqlimit

import "sync/atomic"

// metrics is a small set of lock-free counters/gauges, read on demand by
// the observability endpoint - same "cheap increment, read on request"
// convention as protocol/metrics.go's pipeline counters, just kept in
// process memory instead of Redis since this subsystem is itself
// per-process and in-memory by design.
type metrics struct {
	activeRequests  atomic.Int64
	rejectedUser    atomic.Int64
	rejectedGlobal  atomic.Int64
	latencySumNanos atomic.Int64
	latencyCount    atomic.Int64
	latencyMaxNanos atomic.Int64
}

func (m *metrics) recordLatency(nanos int64) {
	m.latencySumNanos.Add(nanos)
	m.latencyCount.Add(1)
	for {
		cur := m.latencyMaxNanos.Load()
		if nanos <= cur || m.latencyMaxNanos.CompareAndSwap(cur, nanos) {
			return
		}
	}
}

// Snapshot is the observability-facing view, exposed through
// GET /stats/system's rateLimiter block.
type Snapshot struct {
	CurrentConcurrencyLimit int     `json:"currentConcurrencyLimit"`
	ActiveRequests          int64   `json:"activeRequests"`
	TrackedUsers            int     `json:"trackedUsers"`
	RejectedByUser          int64   `json:"rejectedByUser"`
	RejectedGlobal          int64   `json:"rejectedGlobal"`
	LatencyAvgMs            float64 `json:"latencyAvgMs"`
	LatencyMaxMs            float64 `json:"latencyMaxMs"`
}

// Package transitions exposes github.com/kuetix/reqlimit as WSL-callable
// actions: `reqlimit/limiter.Admit`, `.Release`, `.Snapshot`. This is the
// opt-in path for a workflow that wants rate limiting around one specific
// action; a host that wants blanket protection on every HTTP request
// should use reqlimit.HTTPMiddleware directly in Go instead (see the
// top-level package doc) - per-workflow Admit/Release calls only protect
// the states between them, and a workflow author has to remember to call
// Release on every exit path, which a Go middleware's defer doesn't
// require.
package transitions

import (
	"fmt"
	"net/http"

	"github.com/kuetix/engine/engine/domain"
	"github.com/kuetix/engine/engine/domain/interfaces"
	"github.com/kuetix/engine/engine/workflow"

	"github.com/kuetix/reqlimit"
)

// shared is the process-wide Limiter (reqlimit.Default()) - the same
// instance a host's Go code gets from calling reqlimit.Default() directly
// (e.g. for HTTPMiddleware), so a host mixing both (Go middleware on the
// HTTP path, WSL Admit/Release on one specific workflow) shares a single
// set of buckets/counters, not two independent limiters silently
// splitting the same traffic.
var shared = reqlimit.Default()

type limiterTransitions struct {
	workflow.BaseServiceTransition
}

func NewLimiterTransitions() interfaces.ServiceTransitions {
	return &limiterTransitions{}
}

// Admit checks key (a session token, account id, IP - whatever identity
// the calling workflow has in scope) against the shared limiter. On
// admission, Response.releaseToken must be passed to Release exactly once
// when the workflow reaches an end state - every path, success or failure.
// On rejection, Error is set (so `on fail` branches the same way
// auth/bff.ResolveSession's failure does) and Response.reason is "user" or
// "global".
func (t *limiterTransitions) Admit(key string) (r domain.FlowStepResult) {
	reason, token := shared.AdmitToken(key)
	switch reason {
	case reqlimit.RejectedUser:
		r.Error = fmt.Errorf("rate limit exceeded")
		r.StatusCode = http.StatusTooManyRequests
		r.Response = map[string]interface{}{"admitted": false, "reason": "user"}
		return
	case reqlimit.RejectedGlobal:
		r.Error = fmt.Errorf("server busy")
		r.StatusCode = http.StatusServiceUnavailable
		r.Response = map[string]interface{}{"admitted": false, "reason": "global"}
		return
	}

	r.Success = true
	r.StatusCode = http.StatusOK
	r.Response = map[string]interface{}{"admitted": true, "releaseToken": token}
	return
}

// Release finishes the admission Admit started, given the releaseToken it
// returned. A blank or already-released token is a harmless no-op - a
// rejected Admit never produced one, so a workflow's cleanup state can
// call Release unconditionally (e.g. with $admit.releaseToken) without
// first checking whether Admit actually admitted.
func (t *limiterTransitions) Release(releaseToken string) (r domain.FlowStepResult) {
	shared.ReleaseToken(releaseToken)
	r.Success = true
	r.StatusCode = http.StatusOK
	// A non-nil Response is required here, not optional decoration: a WSL
	// state binding $result.value to a nil FlowStepResult.Response fails
	// arg resolution ("missed arguments: [value]") rather than passing
	// through an empty value.
	r.Response = map[string]interface{}{"released": true}
	return
}

// Snapshot reports this process's current rate-limiter state - current
// adaptive concurrency limit, active/rejected counts, latency - see
// reqlimit.Snapshot's own doc. Not platform-wide: in a multi-instance
// deployment it only reflects whichever instance handled this call.
func (t *limiterTransitions) Snapshot() (r domain.FlowStepResult) {
	s := shared.Snapshot()
	r.Success = true
	r.StatusCode = http.StatusOK
	r.Response = map[string]interface{}{
		"currentConcurrencyLimit": s.CurrentConcurrencyLimit,
		"activeRequests":          s.ActiveRequests,
		"trackedUsers":            s.TrackedUsers,
		"rejectedByUser":          s.RejectedByUser,
		"rejectedGlobal":          s.RejectedGlobal,
		"latencyAvgMs":            s.LatencyAvgMs,
		"latencyMaxMs":            s.LatencyMaxMs,
	}
	return
}

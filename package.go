// Package reqlimit is a protocol-independent, in-memory rate limiting and
// overload-protection core: a per-caller token bucket plus a global
// adaptive concurrency limiter, meant to sit in front of any transport -
// HTTP, a UDP/WebSocket protocol server, gRPC, whatever calls Admit with a
// caller identity it can cheaply establish.
//
// It holds no external state: every bucket and counter lives in process
// memory, is thread-safe, and is scoped to one process. That's a
// deliberate trade-off - it protects a single process from being
// overwhelmed (by one noisy caller, or by a global traffic spike) without
// adding a dependency or a network round-trip to the hot path. It does not
// enforce a cluster-wide quota; a host that needs that layers it on top
// (e.g. a Redis-backed per-plan quota) rather than from this package.
//
// The root package is a plain Go library: HTTPMiddleware (or a direct
// Admit/Done call) in front of an HTTP handler chain, and a direct
// Admit/Done call at whatever single point a non-HTTP protocol server
// decides "yes, handle this frame." github.com/kuetix/reqlimit/modules
// additionally exposes the same core as WSL-callable
// reqlimit/limiter.Admit/.Release/.Snapshot transitions, for a workflow
// that wants rate limiting around one specific action rather than (or in
// addition to) blanket Go-level middleware. Both paths should go through
// Default() so they share one process-wide Limiter instead of silently
// splitting traffic across two independent ones.
package reqlimit

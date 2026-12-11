# kuetix/reqlimit

Protocol-independent rate limiting and overload protection, in-memory,
thread-safe, zero external dependencies (no Redis/Valkey).

```
Request -> per-caller token bucket -> global adaptive concurrency limiter -> application handler
```

## Why two limiters

- **Per-caller token bucket** stops one noisy caller (a user, a connection,
  an IP) from hogging capacity. Configurable rate + burst.
- **Global adaptive concurrency limiter** protects the process itself: it
  caps total in-flight work and moves that cap between `min` and `max`
  based on observed latency (AIMD-style: ease up while latency looks
  healthy, back off hard once it rises) - the same idea as TCP congestion
  control or Netflix's concurrency-limits library, without the dependency.

Both run per-process, in memory. This package enforces single-process
overload protection; it is not a substitute for a cluster-wide quota
(layer that separately if you need one).

## Usage (Go)

```go
lim := reqlimit.Default() // process-wide singleton, reads REQLIMIT_* env vars

// HTTP
handler = lim.HTTPMiddleware(myKeyFunc)(handler)

// any other transport (UDP, WebSocket, ...): call Admit at the one point
// where you decide "yes, process this"
reason, done := lim.Admit(callerKey)
switch reason {
case reqlimit.RejectedUser:
    // this caller is over their own rate limit
case reqlimit.RejectedGlobal:
    // process is at its adaptive concurrency cap
default:
    defer done() // releases the concurrency slot and feeds the adaptive controller
    // ... handle the request ...
}
```

Use `reqlimit.New(cfg)` instead of `Default()` only when a host deliberately
wants more than one independently-configured Limiter in the same process
(e.g. a tighter limit around one specific expensive route) or in tests -
otherwise always go through `Default()`, including from WSL (see below), so
every entry point shares one set of buckets/counters instead of silently
splitting traffic across independent limiters.

`reqlimit.Config.Enabled` gates the whole subsystem (default off); when
disabled, `Admit` always admits at the cost of one bool check.

## Usage (WSL)

`github.com/kuetix/reqlimit/modules` exposes the same `Default()` Limiter as
WSL-callable transitions - `reqlimit/limiter.Admit`, `.Release`,
`.Snapshot` - for a workflow that wants rate limiting around one specific
action instead of (or alongside) the Go-level `HTTPMiddleware`. Enable it
like any other kuetix package:

```go
import reqlimitModules "github.com/kuetix/reqlimit/modules"

func Enable() {
    reqlimitModules.Enable()
    // ...
}
```

Then from a workflow (see `workflows/reqlimit/admit.wsl` and `release.wsl`
for the full state-machine form):

```
action reqlimit/limiter.Admit(key: $args.userId) as admit
on success -> DoWork   // $admit.releaseToken to hand to Release later
on fail -> Rejected    // $error has StatusCode 429 (user) or 503 (global)
```

A WSL workflow has no `defer`, so every exit path DoWork can take - success
or failure - must call `reqlimit/limiter.Release(releaseToken: $admit.releaseToken)`
itself; a Go `HTTPMiddleware` caller gets this for free via `defer done()`
instead. Prefer the Go middleware for blanket protection across every
request; reach for the WSL transitions only when gating one specific
workflow and the per-exit-path `Release` bookkeeping is acceptable.
`reqlimit/limiter.Release` on a blank or already-used token is a no-op, so
a cleanup state can call it unconditionally without first checking whether
Admit actually admitted.

## Environment variables

| Var | Default | Meaning |
|---|---|---|
| `REQLIMIT_ENABLED` | `false` | Master on/off switch |
| `REQLIMIT_USER_RATE_PER_SEC` | `10` | Per-caller token bucket refill rate |
| `REQLIMIT_USER_BURST` | `20` | Per-caller token bucket capacity |
| `REQLIMIT_MIN_CONCURRENCY` | `16` | Floor for the adaptive limiter |
| `REQLIMIT_MAX_CONCURRENCY` | `512` | Ceiling for the adaptive limiter |
| `REQLIMIT_BUCKET_TTL` | `10m` | How long an idle per-caller bucket survives |
| `REQLIMIT_MAX_TRACKED_USERS` | `100000` | Cap on distinct per-caller buckets held at once |

## Observability

`Limiter.Snapshot()` returns current concurrency limit, active requests,
tracked-caller count, rejection counts (per-user vs global), and latency
stats - wire it into whatever stats/metrics endpoint your host already
exposes.

## Safety properties

- Bounded memory: idle per-caller buckets are swept by a single background
  goroutine (not one per bucket); once the tracked-caller cap is hit, new
  callers share a fallback bucket instead of growing memory further.
- No unbounded goroutine creation: the adaptive limiter is a counter + a
  mutex, not a worker pool.
- Race-safe: every shared field is behind a mutex or an atomic.

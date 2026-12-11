package reqlimit

import (
	"net"
	"net/http"
	"strconv"
)

// KeyFunc extracts the caller identity a request's token bucket should be
// keyed on - e.g. a session/bearer token, falling back to client IP for
// anonymous requests. It's deliberately just a string: HTTPMiddleware
// doesn't care whether that string is a verified user id or an opaque
// token, only that the same caller produces the same key.
type KeyFunc func(r *http.Request) string

// RemoteAddrKey is the simplest KeyFunc: one bucket per client IP as
// net/http sees it (the port is stripped - keeping it would give every new
// TCP connection its own bucket on non-keep-alive HTTP/1.1 traffic,
// silently defeating the per-caller limit for exactly the anonymous
// callers it exists to protect against). A reasonable default for a host
// with no auth-aware key yet, or as the fallback half of a smarter
// KeyFunc - but note this is the *direct peer* address: a host sitting
// behind a reverse proxy sees the proxy's IP for every client here, and
// needs its own KeyFunc reading X-Forwarded-For/X-Real-IP instead.
func RemoteAddrKey(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr // already just a host (e.g. in tests), or unparseable - use as-is
	}
	return host
}

// HTTPMiddleware wraps next with per-caller + global admission control. On
// rejection it writes 429 with a Retry-After header and never calls next -
// matching standard HTTP rate-limiting semantics (RFC 6585).
//
// The Retry-After value is a fixed, small hint rather than a value derived
// from the token bucket's exact refill time: the bucket doesn't expose "time
// until next token" (it recomputes lazily), and a precise value isn't worth
// the extra bookkeeping on the hot path - clients should treat it as "back
// off briefly," not as a scheduling guarantee.
func (l *Limiter) HTTPMiddleware(key KeyFunc) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			reason, done := l.Admit(key(r))
			switch reason {
			case RejectedUser:
				w.Header().Set("Retry-After", "1")
				http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
				return
			case RejectedGlobal:
				w.Header().Set("Retry-After", strconv.Itoa(5))
				http.Error(w, "server busy, try again shortly", http.StatusTooManyRequests)
				return
			}
			defer done()
			next.ServeHTTP(w, r)
		})
	}
}

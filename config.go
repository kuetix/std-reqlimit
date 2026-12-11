package reqlimit

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds every tunable, all overridable via environment variables so
// deploys can tune without a rebuild - same convention as
// SEND_LIMITS_ENFORCED and friends in internal/ratelimit and internal/tiers.
type Config struct {
	// Enabled gates the whole subsystem. Off by default so this can land
	// and be rolled out independently, same convention as
	// internal/ratelimit.Enforced(). When off, Admit always allows and
	// costs one bool check.
	Enabled bool

	// Per-caller token bucket.
	PerUserRate  float64 // tokens/sec
	PerUserBurst int     // bucket capacity

	// Global adaptive concurrency.
	MinConcurrency int
	MaxConcurrency int

	// BucketTTL is how long a per-caller bucket may sit idle before the
	// sweeper reclaims it (bounds memory under churn - many distinct
	// callers, most seen once).
	BucketTTL time.Duration

	// MaxTrackedUsers caps how many per-caller buckets are held at once,
	// independent of TTL (bounds memory under a sustained burst of distinct
	// callers, before the sweeper has had a chance to run).
	MaxTrackedUsers int
}

// DefaultConfig returns the tunables read from the environment, falling
// back to conservative defaults for anything unset or unparsable.
func DefaultConfig() Config {
	return Config{
		Enabled:         envBool("REQLIMIT_ENABLED", false),
		PerUserRate:     envFloat("REQLIMIT_USER_RATE_PER_SEC", 10),
		PerUserBurst:    envInt("REQLIMIT_USER_BURST", 20),
		MinConcurrency:  envInt("REQLIMIT_MIN_CONCURRENCY", 16),
		MaxConcurrency:  envInt("REQLIMIT_MAX_CONCURRENCY", 512),
		BucketTTL:       envDuration("REQLIMIT_BUCKET_TTL", 10*time.Minute),
		MaxTrackedUsers: envInt("REQLIMIT_MAX_TRACKED_USERS", 100_000),
	}
}

func envBool(key string, def bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	return strings.EqualFold(v, "true") || v == "1"
}

func envInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return def
	}
	return n
}

func envFloat(key string, def float64) float64 {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f <= 0 {
		return def
	}
	return f
}

func envDuration(key string, def time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return def
	}
	return d
}

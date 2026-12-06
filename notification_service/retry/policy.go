package retry

import (
	"math"
	"math/rand"
	"time"
)

// Policy holds configuration for exponential backoff retry behaviour.
type Policy struct {
	MaxRetries int
	BaseDelay  time.Duration
	MaxDelay   time.Duration
	Jitter     bool // if true, applies full jitter to prevent the thundering herd problem
}

// ShouldRetry returns true if another attempt is allowed.
// retryCount is the number of attempts already made.
func (p *Policy) ShouldRetry(retryCount int) bool {
	return retryCount < p.MaxRetries
}

// GetBackoffDelay computes how long to wait before the next attempt.
//
// Without jitter:  cap = min(BaseDelay * 2^retryCount, MaxDelay)
// With full jitter: delay = random(0, cap)
//
// retryCount should already be incremented before calling, so the first retry
// uses retryCount=1. This ensures at least a brief pause instead of a zero delay.
//
// Full jitter spreads retries randomly across [0, cap] so that many concurrent
// clients do not all retry at the exact same moment (the thundering herd problem).
func (p *Policy) GetBackoffDelay(retryCount int) time.Duration {
	exp := math.Pow(2, float64(retryCount))
	// backoffCap is the ceiling for this attempt before jitter is applied.
	// Named backoffCap (not cap) to avoid shadowing Go's built-in cap() function.
	backoffCap := min(time.Duration(float64(p.BaseDelay)*exp), p.MaxDelay)

	if !p.Jitter {
		return backoffCap
	}

	// rand.Int63n(n) returns [0, n), so +1 makes backoffCap itself reachable.
	return time.Duration(rand.Int63n(int64(backoffCap) + 1))
}

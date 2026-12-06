package main

// RateLimitResult is an immutable value object returned by every Limiter.
// It packages three pieces of information the caller needs:
//
//   - Allowed:      can this request proceed?
//   - Remaining:    how many more requests can be made in this window?
//   - RetryAfterMs: if denied, how many milliseconds to wait before retrying.
//                   nil when allowed (no need to retry).
//
// Using a struct instead of returning three separate values keeps the API clean
// and prevents callers from accidentally ignoring parts of the response.
//
// The "Ms" suffix in RetryAfterMs is intentional: it eliminates ambiguity about
// whether the unit is milliseconds, seconds, or an absolute Unix timestamp.
//
// RetryAfterMs is a pointer to int64 (*int64), not a plain int64.
// This lets us represent "no retry needed" as nil rather than using a sentinel
// value like 0 or -1, which could be confused with "retry immediately."
type RateLimitResult struct {
	Allowed      bool
	Remaining    int
	RetryAfterMs *int64 // nil when allowed; positive milliseconds when denied
}

// newAllowed constructs a successful result.
func newAllowed(remaining int) RateLimitResult {
	return RateLimitResult{Allowed: true, Remaining: remaining}
}

// newDenied constructs a rejected result with a retry hint.
// Go automatically moves retryAfterMs to the heap when we take its address here,
// so the pointer remains valid after this function returns.
func newDenied(retryAfterMs int64) RateLimitResult {
	return RateLimitResult{Allowed: false, Remaining: 0, RetryAfterMs: &retryAfterMs}
}

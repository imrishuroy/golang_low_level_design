package main

import (
	"sync"
	"time"
)

// FixedWindowCounterLimiter implements Fixed Window Counter rate limiting.
//
// HOW IT WORKS:
// Time is divided into fixed, aligned windows of `windowMs` milliseconds.
// All windows start at the same boundary (e.g., with windowMs=60000, windows
// start at t=0s, t=60s, t=120s regardless of when the first request arrives).
// Each client gets a request counter that resets to zero at each window boundary.
//
//   if count < maxRequests : allow, increment counter
//   if count >= maxRequests: deny until the next window starts
//
// Window boundary formula:
//   windowStart = (now / windowMs) * windowMs
// Integer division truncates, so this always gives the floor of the nearest boundary.
//
// Example: maxRequests=5, windowMs=60000 (60 seconds)
//   Window 1: t=0s to t=59.999s. Up to 5 requests allowed.
//   Window 2: t=60s to t=119.999s. Counter resets; 5 requests allowed again.
//
// THE BOUNDARY EFFECT (main weakness):
// Because windows are hard-edged and not rolling, a client can effectively
// double their rate across a boundary:
//
//   t=59.9s : 5 requests (end of window 1, counter=5, hits limit)
//   t=60.1s : 5 requests (start of window 2, counter resets to 0)
//   Result  : 10 requests in 0.2 seconds (2x the intended rate)
//
// This is the reason Sliding Window Counter and Sliding Window Log exist.
// Fixed Window Counter is best when: (a) simplicity matters more than precision,
// (b) the boundary effect is acceptable (e.g., short windows), or (c) you just
// need something fast to implement in an interview.
//
// MEMORY: 2 numbers per client (count, windowStart). Constant regardless of traffic.
//
// THREAD SAFETY: Same two-level locking as TokenBucketLimiter. See that file for
// a full explanation of why both bucketsLock and window.mu are needed.
type FixedWindowCounterLimiter struct {
	maxRequests int
	windowMs    int64
	windows     map[string]*fixedWindow
	windowsLock sync.RWMutex
}

// fixedWindow holds the per-client state: how many requests have been made in
// the current window, and when that window started.
type fixedWindow struct {
	mu          sync.Mutex
	count       int
	windowStart int64 // Unix ms of the start of the current window
}

func NewFixedWindowCounterLimiter(maxRequests int, windowMs int64) *FixedWindowCounterLimiter {
	return &FixedWindowCounterLimiter{
		maxRequests: maxRequests,
		windowMs:    windowMs,
		windows:     make(map[string]*fixedWindow),
	}
}

func (f *FixedWindowCounterLimiter) Allow(key string) RateLimitResult {
	window := f.getOrCreateWindow(key)
	window.mu.Lock()
	defer window.mu.Unlock()

	now := time.Now().UnixMilli()

	// Which window does this request fall in?
	// Integer division truncates, so (75100 / 60000) * 60000 = 1 * 60000 = 60000.
	// Every request in [60000, 119999] gets the same windowStart = 60000.
	windowStart := (now / f.windowMs) * f.windowMs

	// If this request is in a newer window than what we stored, reset the counter.
	// Using != (not >) handles both "one window forward" and "many windows forward"
	// (e.g., client was inactive for several windows; both cases just reset to 0).
	if windowStart != window.windowStart {
		window.count = 0
		window.windowStart = windowStart
	}

	if window.count < f.maxRequests {
		window.count++
		remaining := f.maxRequests - window.count
		return newAllowed(remaining)
	}

	// Denied. Tell the client exactly when the current window ends.
	// At that moment the counter resets and they can try again.
	retryAfterMs := (window.windowStart + f.windowMs) - now
	return newDenied(retryAfterMs)
}

func (f *FixedWindowCounterLimiter) getOrCreateWindow(key string) *fixedWindow {
	f.windowsLock.RLock()
	window, exists := f.windows[key]
	f.windowsLock.RUnlock()
	if exists {
		return window
	}

	f.windowsLock.Lock()
	defer f.windowsLock.Unlock()
	if window, exists := f.windows[key]; exists {
		return window
	}

	now := time.Now().UnixMilli()
	window = &fixedWindow{
		windowStart: (now / f.windowMs) * f.windowMs,
	}
	f.windows[key] = window
	return window
}

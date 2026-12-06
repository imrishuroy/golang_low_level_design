package main

import (
	"sync"
	"time"
)

// SlidingWindowLogLimiter implements Sliding Window Log rate limiting.
//
// HOW IT WORKS:
// For each client, we keep an exact log of request timestamps within the window.
// When a new request arrives:
//  1. Remove timestamps older than (now - windowMs): they are outside the rolling window.
//  2. Count how many timestamps remain (these represent recent requests).
//  3. If count < maxRequests: allow, record "now" in the log.
//  4. If count >= maxRequests: deny, tell the client when the oldest entry expires.
//
// Example: maxRequests=5, windowMs=60000 (60 seconds)
//   - A client who made 5 requests in the past 60 seconds must wait.
//   - They can retry the moment the oldest of those 5 requests is more than 60s old.
//
// TRADE-OFF vs Token Bucket:
//   - Token Bucket: 2 numbers per client (tokens, lastRefillTime). Constant memory.
//     Allows controlled bursts. Models throughput as a continuous rate; does not
//     count exact requests within a fixed time window.
//   - Sliding Window Log: stores every timestamp in the window per client.
//     Counts exact requests within a strict rolling window. Memory grows with
//     request volume (1000 req/min = 1000 timestamps stored per client).
//
// THREAD SAFETY:
// Uses the exact same two-level locking pattern as TokenBucketLimiter:
//   - logsLock (RWMutex) guards the logs MAP (which clients have entries).
//   - log.mu (Mutex) guards a single client's timestamp slice.
// See token_bucket_limiter.go for a detailed explanation of why both locks are needed
// and why we use the double-checked locking pattern in getOrCreateLog.
type SlidingWindowLogLimiter struct {
	maxRequests int
	windowMs    int64
	logs        map[string]*requestLog
	logsLock    sync.RWMutex // guards the logs MAP (not individual log contents)
}

// requestLog holds the timestamp history for one client.
// The slice is kept in chronological order: oldest timestamp at index 0.
//
// WHY A SLICE (not a linked list)?
// Go slices have excellent cache locality. The re-slice trick
//   log.timestamps = log.timestamps[idx:]
// trims the front in O(1) time (it just moves the slice header's start pointer).
// A linked list uses more memory per element (pointer overhead) and has worse
// cache behavior. For interview purposes, a slice is simpler and fast enough.
type requestLog struct {
	mu         sync.Mutex // guards timestamps for this specific client
	timestamps []int64
}

func NewSlidingWindowLogLimiter(maxRequests int, windowMs int64) *SlidingWindowLogLimiter {
	return &SlidingWindowLogLimiter{
		maxRequests: maxRequests,
		windowMs:    windowMs,
		logs:        make(map[string]*requestLog),
	}
}

func (l *SlidingWindowLogLimiter) Allow(key string) RateLimitResult {
	log := l.getOrCreateLog(key)

	// Lock only this client's log, not the entire map.
	// Two clients with different keys proceed concurrently.
	log.mu.Lock()
	defer log.mu.Unlock()

	now := time.Now().UnixMilli()
	cutoff := now - l.windowMs

	// Step 1: Remove stale timestamps from the front of the slice.
	// Because timestamps are in order, we scan left until we find one inside the window.
	//
	// Example: windowMs=60000, now=100000, cutoff=40000
	//   timestamps = [10000, 25000, 55000, 90000]
	//               ^^^^^^  ^^^^^^ outside cutoff (< 40000), remove these two
	//   after trim: [55000, 90000]
	//
	// MEMORY NOTE: re-slicing (log.timestamps[idx:]) moves the slice header's start
	// pointer but keeps the original backing array alive. The trimmed elements are
	// unreachable but their memory is not freed until the slice grows and Go allocates
	// a new backing array. For high-throughput clients with periodic quiet periods,
	// this can hold more memory than needed. A production system would copy the
	// remaining elements into a fresh slice (or use a ring buffer) to reclaim memory.
	// For interview scope, this trade-off is acceptable and worth mentioning.
	idx := 0
	for idx < len(log.timestamps) && log.timestamps[idx] < cutoff {
		idx++
	}
	if idx > 0 {
		log.timestamps = log.timestamps[idx:]
	}

	// Step 2: If under the limit, allow and record this request.
	if len(log.timestamps) < l.maxRequests {
		log.timestamps = append(log.timestamps, now)
		remaining := l.maxRequests - len(log.timestamps)
		return newAllowed(remaining)
	}

	// Step 3: At the limit. Calculate when the oldest timestamp exits the window.
	//
	// The oldest timestamp is timestamps[0]. It exits the window at timestamps[0] + windowMs.
	// The client can retry at that exact moment.
	//
	// Example: windowMs=60000, now=100000, oldest=50000
	//   retryAfterMs = (50000 + 60000) - 100000 = 10000ms (10 seconds from now)
	oldest := log.timestamps[0]
	retryAfterMs := (oldest + l.windowMs) - now
	return newDenied(retryAfterMs)
}

// getOrCreateLog retrieves or creates the request log for a client.
// Uses the same double-checked locking pattern as TokenBucketLimiter.getOrCreateBucket.
// See token_bucket_limiter.go for a full explanation.
func (l *SlidingWindowLogLimiter) getOrCreateLog(key string) *requestLog {
	l.logsLock.RLock()
	log, exists := l.logs[key]
	l.logsLock.RUnlock()

	if exists {
		return log
	}

	l.logsLock.Lock()
	defer l.logsLock.Unlock()

	// Double-check: another goroutine may have created the log between
	// our RUnlock and our Lock acquisition.
	if log, exists := l.logs[key]; exists {
		return log
	}

	log = &requestLog{timestamps: []int64{}}
	l.logs[key] = log
	return log
}

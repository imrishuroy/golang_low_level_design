package main

import (
	"math"
	"sync"
	"time"
)

// SlidingWindowCounterLimiter implements Sliding Window Counter rate limiting.
//
// HOW IT WORKS:
// This algorithm approximates Sliding Window Log with O(1) memory per client.
// Instead of storing every request timestamp, it keeps just two window counts:
//
//   prevCount: how many requests were made in the previous fixed window
//   currCount: how many requests have been made in the current fixed window
//
// The key insight: a rolling window that ends at "now" overlaps with BOTH the
// previous fixed window and the current fixed window. How much of the previous
// window is visible depends on where we are within the current window.
//
//   prevWeight = 1.0 - (elapsed / windowMs)
//
// At the very start of the current window (elapsed=0), prevWeight=1.0: the
// previous window is fully visible. At the end (elapsed=windowMs), prevWeight=0:
// the previous window has fully scrolled out of view.
//
//   estimate = prevCount * prevWeight + currCount
//
// If estimate < maxRequests: allow. Otherwise: deny.
//
// WORKED EXAMPLE: maxRequests=10, windowMs=60s
//
//   Previous window: 8 requests.
//   Current window: 3 requests so far. We are 30s into the window (halfway).
//
//   prevWeight = 1.0 - 30/60 = 0.5
//   estimate   = 8*0.5 + 3 = 7.0  (under limit, request allowed)
//
//   This says: "in the rolling 60s window ending now, there were approximately
//   7 requests." (The 8 from the previous window count at half-weight because
//   they were 30s+ago, some of them more than 60s ago.)
//
// WHY IT'S AN APPROXIMATION:
// The prevWeight calculation assumes requests in the previous window were
// distributed uniformly. In reality they might all be clustered at the end.
// The error is bounded, and in practice smaller than you'd expect.
//
// MEMORY: 3 numbers per client (prevCount, currCount, windowStart). Constant.
// ACCURACY: Near-perfect for most traffic patterns. Slightly over-counts bursty
//           previous-window traffic at window boundaries.
//
// THREAD SAFETY: Same two-level locking as TokenBucketLimiter.
type SlidingWindowCounterLimiter struct {
	maxRequests  int
	windowMs     int64
	counters     map[string]*slidingCounter
	countersLock sync.RWMutex
}

// slidingCounter holds the per-client state for Sliding Window Counter.
type slidingCounter struct {
	mu          sync.Mutex
	prevCount   int   // request count in the previous fixed window
	currCount   int   // request count in the current fixed window
	windowStart int64 // Unix ms of the start of the current fixed window
}

func NewSlidingWindowCounterLimiter(maxRequests int, windowMs int64) *SlidingWindowCounterLimiter {
	return &SlidingWindowCounterLimiter{
		maxRequests: maxRequests,
		windowMs:    windowMs,
		counters:    make(map[string]*slidingCounter),
	}
}

func (s *SlidingWindowCounterLimiter) Allow(key string) RateLimitResult {
	counter := s.getOrCreateCounter(key)
	counter.mu.Lock()
	defer counter.mu.Unlock()

	now := time.Now().UnixMilli()
	windowStart := (now / s.windowMs) * s.windowMs

	// Handle window transitions.
	if windowStart != counter.windowStart {
		if windowStart == counter.windowStart+s.windowMs {
			// Moved forward by exactly one window: current becomes previous.
			// Example: if we were tracking window [60s,120s), we're now in [120s,180s).
			// The 120s window's count becomes our prevCount for weighting.
			counter.prevCount = counter.currCount
		} else {
			// Multiple windows have passed since the last request.
			// The previous window is no longer within our rolling window, so
			// prevCount carries no weight and we can safely drop it.
			counter.prevCount = 0
		}
		counter.currCount = 0
		counter.windowStart = windowStart
	}

	// Calculate the weighted estimate of requests in the rolling window.
	//
	// elapsedMs: how many milliseconds have passed since the current window started.
	// prevWeight: fraction of the previous window still "visible" in our rolling window.
	//
	// Visual:
	//   |--- prev window ---|--- curr window ---|
	//                       ^--windowStart      ^--now
	//                       |<-- elapsedMs -->  |
	//   |<------ windowMs -->|
	//   The rolling window [now-windowMs, now] covers the right portion of prev and all of curr.
	//   prevWeight is how much of prev falls within the rolling window.
	elapsedMs := float64(now - counter.windowStart)
	prevWeight := 1.0 - elapsedMs/float64(s.windowMs)
	estimate := float64(counter.prevCount)*prevWeight + float64(counter.currCount)

	if estimate < float64(s.maxRequests) {
		counter.currCount++
		// After incrementing, the new estimate is approximately estimate+1.
		// Remaining is how many more requests fit before hitting the limit.
		newEstimate := estimate + 1
		remaining := s.maxRequests - int(math.Ceil(newEstimate))
		if remaining < 0 {
			remaining = 0
		}
		return newAllowed(remaining)
	}

	// Denied. Find when the estimate will drop below maxRequests.
	//
	// CASE 1: prevCount > 0.
	// Solve: prevCount*(1 - t/windowMs) + currCount < maxRequests for t (ms from windowStart).
	//   prevCount*t/windowMs > prevCount + currCount - maxRequests
	//   t > (prevCount + currCount - maxRequests) * windowMs / prevCount
	// First integer t where estimate is strictly under: floor(threshold) + 1.
	//
	// CASE 2: prevCount == 0.
	// estimate = currCount (independent of time). Must wait for next window, where
	// prevCount will be currCount and we can solve for decay time there.
	elapsedMsInt := int64(elapsedMs)
	timeToWindowEnd := (counter.windowStart + s.windowMs) - now
	var retryAfterMs int64

	if counter.prevCount > 0 {
		surplus := float64(counter.prevCount + counter.currCount - s.maxRequests)
		tFromWindowStart := int64(surplus*float64(s.windowMs)/float64(counter.prevCount)) + 1
		if tFromWindowStart <= s.windowMs {
			// Retry point falls within the current window.
			retryAfterMs = tFromWindowStart - elapsedMsInt
			if retryAfterMs < 1 {
				retryAfterMs = 1
			}
		} else {
			// Even at window end, estimate >= maxRequests. Use next-window calculation.
			retryAfterMs = timeToWindowEnd + slidingCounterNextWindowWait(counter.currCount, s.maxRequests, s.windowMs)
		}
	} else {
		// prevCount == 0: estimate = currCount >= maxRequests at all times in this window.
		retryAfterMs = timeToWindowEnd + slidingCounterNextWindowWait(counter.currCount, s.maxRequests, s.windowMs)
	}

	return newDenied(retryAfterMs)
}

// slidingCounterNextWindowWait computes how many ms into the NEXT window the client
// must wait before the estimate drops below maxRequests.
//
// At the start of the next window: prevCount = currCount (old), currCount = 0.
// Estimate = currCount * (1 - t/windowMs) + 0.
// We solve: currCount*(1 - t/windowMs) < maxRequests
//           t > (currCount - maxRequests) * windowMs / currCount
//
// This handles the case where currCount > maxRequests (the client grossly exceeded
// the limit), which requires waiting into the next window for the prevCount to decay.
func slidingCounterNextWindowWait(currCount, maxRequests int, windowMs int64) int64 {
	if currCount <= maxRequests {
		// At the very start of the next window, prevCount=currCount and estimate=currCount.
		// If currCount < maxRequests, we can retry immediately (but we won't be here).
		// If currCount == maxRequests, estimate equals (not less than) maxRequests at t=0,
		// so wait 1ms for prevWeight to tick down just enough.
		return 1
	}
	// currCount > maxRequests: need prevWeight to decay below maxRequests/currCount.
	// t > (currCount - maxRequests) * windowMs / currCount
	surplus := float64(currCount - maxRequests)
	return int64(surplus*float64(windowMs)/float64(currCount)) + 1
}

func (s *SlidingWindowCounterLimiter) getOrCreateCounter(key string) *slidingCounter {
	s.countersLock.RLock()
	counter, exists := s.counters[key]
	s.countersLock.RUnlock()
	if exists {
		return counter
	}

	s.countersLock.Lock()
	defer s.countersLock.Unlock()
	if counter, exists := s.counters[key]; exists {
		return counter
	}

	now := time.Now().UnixMilli()
	counter = &slidingCounter{
		windowStart: (now / s.windowMs) * s.windowMs,
	}
	s.counters[key] = counter
	return counter
}

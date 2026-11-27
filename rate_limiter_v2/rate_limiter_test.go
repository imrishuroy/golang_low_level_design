package main

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

// --------------------------------------------------------------------
// Token Bucket Tests
// --------------------------------------------------------------------

// Burst capacity allows the first N requests instantly.
func TestTokenBucket_BurstThenDeny(t *testing.T) {
	limiter := NewTokenBucketLimiter(5, 1) // capacity=5, refill=1/sec

	for i := 0; i < 5; i++ {
		result := limiter.Allow("user1")
		if !result.Allowed {
			t.Errorf("request %d: expected allowed, got denied", i+1)
		}
	}

	result := limiter.Allow("user1")
	if result.Allowed {
		t.Error("request 6: expected denied after bucket exhausted")
	}
	if result.RetryAfterMs == nil || *result.RetryAfterMs <= 0 {
		t.Error("denied result must have a positive RetryAfterMs")
	}
}

// Remaining decrements by 1 on each allowed request.
func TestTokenBucket_RemainingCount(t *testing.T) {
	limiter := NewTokenBucketLimiter(3, 1)

	cases := []struct {
		want int
	}{
		{2}, // after 1st request: 2 tokens left
		{1}, // after 2nd request: 1 token left
		{0}, // after 3rd request: 0 tokens left
	}

	for i, tc := range cases {
		r := limiter.Allow("user1")
		if !r.Allowed {
			t.Fatalf("request %d should be allowed", i+1)
		}
		if r.Remaining != tc.want {
			t.Errorf("request %d: remaining=%d, want %d", i+1, r.Remaining, tc.want)
		}
	}
}

// Exhausting one client's bucket must not affect another client.
func TestTokenBucket_ClientsAreIndependent(t *testing.T) {
	limiter := NewTokenBucketLimiter(2, 1)

	limiter.Allow("user1")
	limiter.Allow("user1")
	denied := limiter.Allow("user1")
	if denied.Allowed {
		t.Fatal("user1 should be denied after exhausting bucket")
	}

	result := limiter.Allow("user2")
	if !result.Allowed {
		t.Error("user2 should be allowed: they have a fresh independent bucket")
	}
}

// After waiting for enough time, tokens refill and requests succeed again.
func TestTokenBucket_RefillAfterWait(t *testing.T) {
	// capacity=1, refill=2/sec means 1 token accumulates every 500ms.
	limiter := NewTokenBucketLimiter(1, 2)

	r1 := limiter.Allow("user1")
	if !r1.Allowed {
		t.Fatal("first request should be allowed")
	}

	r2 := limiter.Allow("user1")
	if r2.Allowed {
		t.Fatal("immediate second request should be denied (bucket empty)")
	}

	// Wait for 1 token to refill (at 2/sec that takes 500ms; we wait 600ms to be safe).
	time.Sleep(600 * time.Millisecond)

	r3 := limiter.Allow("user1")
	if !r3.Allowed {
		t.Error("request after refill wait should be allowed")
	}
}

// RetryAfterMs should reflect exactly how long until 1 token accumulates.
func TestTokenBucket_RetryAfterMs(t *testing.T) {
	// capacity=1, refill=1/sec. After using the token, retry in ~1000ms.
	limiter := NewTokenBucketLimiter(1, 1)
	limiter.Allow("user1") // consume the single token

	result := limiter.Allow("user1")
	if result.Allowed {
		t.Fatal("should be denied")
	}

	// Should suggest retrying in roughly 1000ms (allow 50ms tolerance for test timing).
	if *result.RetryAfterMs < 950 || *result.RetryAfterMs > 1050 {
		t.Errorf("retryAfterMs=%d, expected ~1000ms", *result.RetryAfterMs)
	}
}

// --------------------------------------------------------------------
// Sliding Window Log Tests
// --------------------------------------------------------------------

// First maxRequests are allowed; the next one is denied.
func TestSlidingWindowLog_MaxRequestsThenDeny(t *testing.T) {
	limiter := NewSlidingWindowLogLimiter(3, 60000)

	for i := 0; i < 3; i++ {
		r := limiter.Allow("user1")
		if !r.Allowed {
			t.Errorf("request %d: expected allowed", i+1)
		}
	}

	denied := limiter.Allow("user1")
	if denied.Allowed {
		t.Error("4th request should be denied")
	}
	if denied.RetryAfterMs == nil || *denied.RetryAfterMs <= 0 {
		t.Error("denied result must have a positive RetryAfterMs")
	}
}

// Once the oldest timestamp slides out of the window, exactly one more request
// is allowed -- even though the more-recent timestamps are still within the window.
// This tests the "sliding" property: only the oldest needs to expire, not all of them.
func TestSlidingWindowLog_WindowSlides(t *testing.T) {
	// 3 requests per 300ms window.
	limiter := NewSlidingWindowLogLimiter(3, 300)

	// t=0: 1 request (timestamp ~0).
	limiter.Allow("user1")

	// t=150ms: 2 more requests (timestamps ~150ms).
	// At this point the window [now-300ms, now] = [-150ms, 150ms] contains all 3 timestamps.
	time.Sleep(150 * time.Millisecond)
	limiter.Allow("user1")
	limiter.Allow("user1")

	// 4th request at t=150ms: window has [0, 150, 150] = 3 timestamps -> denied.
	denied := limiter.Allow("user1")
	if denied.Allowed {
		t.Fatal("4th request at t=150ms should be denied: window full")
	}

	// Wait 170ms more (now t=320ms).
	// Window is [320-300, 320] = [20ms, 320ms].
	// Timestamp 0 (age 320ms) is now outside the window.
	// Timestamps ~150ms (age ~170ms) are still inside (170 < 300).
	// Result: 2 timestamps in window, which is < 3 -> one slot opens.
	time.Sleep(170 * time.Millisecond)

	r := limiter.Allow("user1")
	if !r.Allowed {
		t.Error("oldest timestamp slid out; 2 recent timestamps remain in window; should be allowed")
	}

	// Window now has [150, 150, 320] = 3 timestamps -> full again.
	denied2 := limiter.Allow("user1")
	if denied2.Allowed {
		t.Error("window is full again after the new request; should be denied")
	}
}

// Remaining count is maxRequests minus the number of timestamps in the window.
func TestSlidingWindowLog_RemainingCount(t *testing.T) {
	limiter := NewSlidingWindowLogLimiter(3, 60000)

	r1 := limiter.Allow("user1")
	if r1.Remaining != 2 {
		t.Errorf("after 1st request: remaining=%d, want 2", r1.Remaining)
	}
	r2 := limiter.Allow("user1")
	if r2.Remaining != 1 {
		t.Errorf("after 2nd request: remaining=%d, want 1", r2.Remaining)
	}
	r3 := limiter.Allow("user1")
	if r3.Remaining != 0 {
		t.Errorf("after 3rd request: remaining=%d, want 0", r3.Remaining)
	}
}

// --------------------------------------------------------------------
// RateLimit (orchestrator) Tests
// --------------------------------------------------------------------

// Requests to unconfigured endpoints fall back to the default limiter.
func TestRateLimiter_FallbackToDefault(t *testing.T) {
	configs := []map[string]any{
		{
			"endpoint":  "/known",
			"algorithm": "TokenBucket",
			"algoConfig": map[string]any{"capacity": 1, "refillRatePerSecond": 1},
		},
	}
	defaultConfig := map[string]any{
		"algorithm": "TokenBucket",
		"algoConfig": map[string]any{"capacity": 100, "refillRatePerSecond": 10},
	}

	rl := NewRateLimit(configs, defaultConfig)
	result := rl.Allow("user1", "/unknown")
	if !result.Allowed {
		t.Error("unknown endpoint should use default limiter and be allowed (capacity=100)")
	}
}

// Each endpoint uses its own independently configured Limiter.
func TestRateLimiter_EndpointsAreIndependent(t *testing.T) {
	configs := []map[string]any{
		{
			"endpoint":  "/tight",
			"algorithm": "TokenBucket",
			"algoConfig": map[string]any{"capacity": 1, "refillRatePerSecond": 1},
		},
		{
			"endpoint":  "/loose",
			"algorithm": "TokenBucket",
			"algoConfig": map[string]any{"capacity": 100, "refillRatePerSecond": 10},
		},
	}
	defaultConfig := map[string]any{
		"algorithm": "TokenBucket",
		"algoConfig": map[string]any{"capacity": 10, "refillRatePerSecond": 1},
	}

	rl := NewRateLimit(configs, defaultConfig)

	// Exhaust /tight for user1.
	rl.Allow("user1", "/tight")
	tightResult := rl.Allow("user1", "/tight")
	if tightResult.Allowed {
		t.Error("/tight should be denied after 1 request (capacity=1)")
	}

	// /loose should still have plenty of capacity for the same user.
	looseResult := rl.Allow("user1", "/loose")
	if !looseResult.Allowed {
		t.Error("/loose should be allowed (capacity=100)")
	}
}

// --------------------------------------------------------------------
// Concurrency Tests (run with: go test -race ./...)
// --------------------------------------------------------------------

// No data races under concurrent access from many goroutines.
func TestTokenBucket_ConcurrentAccess(t *testing.T) {
	limiter := NewTokenBucketLimiter(100, 100)

	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			limiter.Allow(fmt.Sprintf("user%d", i%10))
		}(i)
	}
	wg.Wait()
}

func TestSlidingWindowLog_ConcurrentAccess(t *testing.T) {
	limiter := NewSlidingWindowLogLimiter(100, 60000)

	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			limiter.Allow(fmt.Sprintf("user%d", i%10))
		}(i)
	}
	wg.Wait()
}

// Concurrent requests for the same client must respect the bucket capacity.
// With capacity=3 and 10 goroutines, exactly 3 should be allowed.
func TestTokenBucket_ConcurrentSameClient(t *testing.T) {
	limiter := NewTokenBucketLimiter(3, 1)

	var mu sync.Mutex
	allowedCount := 0
	var wg sync.WaitGroup

	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			result := limiter.Allow("sharedClient")
			if result.Allowed {
				mu.Lock()
				allowedCount++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	if allowedCount != 3 {
		t.Errorf("exactly 3 requests should be allowed (capacity=3), got %d", allowedCount)
	}
}

// --------------------------------------------------------------------
// Fixed Window Counter Tests
// --------------------------------------------------------------------

// First maxRequests are allowed; the next one is denied until the window resets.
func TestFixedWindowCounter_BurstThenDeny(t *testing.T) {
	limiter := NewFixedWindowCounterLimiter(3, 60000) // 3 per 60s

	for i := 0; i < 3; i++ {
		r := limiter.Allow("user1")
		if !r.Allowed {
			t.Errorf("request %d: expected allowed", i+1)
		}
	}

	denied := limiter.Allow("user1")
	if denied.Allowed {
		t.Error("4th request should be denied: limit reached")
	}
	// retryAfterMs = (windowStart + 60000) - now. Since we are near the start of
	// the window, this should be close to 60000ms. Allow ample tolerance for timing.
	if denied.RetryAfterMs == nil || *denied.RetryAfterMs <= 0 || *denied.RetryAfterMs > 60000 {
		t.Errorf("retryAfterMs=%v should be in (0, 60000]", denied.RetryAfterMs)
	}
}

// Remaining decrements by 1 each allowed request.
func TestFixedWindowCounter_RemainingCount(t *testing.T) {
	limiter := NewFixedWindowCounterLimiter(3, 60000)

	r1 := limiter.Allow("user1")
	if r1.Remaining != 2 {
		t.Errorf("after 1st: remaining=%d, want 2", r1.Remaining)
	}
	r2 := limiter.Allow("user1")
	if r2.Remaining != 1 {
		t.Errorf("after 2nd: remaining=%d, want 1", r2.Remaining)
	}
	r3 := limiter.Allow("user1")
	if r3.Remaining != 0 {
		t.Errorf("after 3rd: remaining=%d, want 0", r3.Remaining)
	}
}

// Counter resets when the window expires.
func TestFixedWindowCounter_WindowReset(t *testing.T) {
	limiter := NewFixedWindowCounterLimiter(2, 200) // 2 per 200ms

	limiter.Allow("user1")
	limiter.Allow("user1")
	denied := limiter.Allow("user1")
	if denied.Allowed {
		t.Fatal("3rd request should be denied")
	}

	// Wait for the fixed window to roll over (200ms window).
	time.Sleep(250 * time.Millisecond)

	result := limiter.Allow("user1")
	if !result.Allowed {
		t.Error("first request in new window should be allowed: counter reset")
	}
}

// The boundary effect: a client can exceed the rate across a window boundary.
// This test documents the KNOWN WEAKNESS of Fixed Window Counter.
func TestFixedWindowCounter_BoundaryEffect(t *testing.T) {
	// 3 requests per 200ms window.
	// After the window resets, the client gets a fresh 3 immediately.
	// This means up to 6 requests can land in a short span around a window boundary.
	limiter := NewFixedWindowCounterLimiter(3, 200)

	// Use all 3 slots in the first window.
	for i := 0; i < 3; i++ {
		r := limiter.Allow("user1")
		if !r.Allowed {
			t.Fatalf("request %d in window 1 should be allowed", i+1)
		}
	}

	// Window resets after 200ms.
	time.Sleep(250 * time.Millisecond)

	// Use all 3 slots in the second window.
	// Combined with the 3 from just before the boundary, that is 6 requests
	// in roughly 250ms -- well above the intended rate of 3 per 200ms.
	for i := 0; i < 3; i++ {
		r := limiter.Allow("user1")
		if !r.Allowed {
			t.Fatalf("request %d in window 2 should be allowed: counter reset", i+1)
		}
	}
	// If this test passes, it confirms the boundary effect exists.
}

// No data races under concurrent access.
func TestFixedWindowCounter_ConcurrentAccess(t *testing.T) {
	limiter := NewFixedWindowCounterLimiter(100, 60000)

	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			limiter.Allow(fmt.Sprintf("user%d", i%10))
		}(i)
	}
	wg.Wait()
}

// Concurrent requests for the same client must respect the window counter atomically.
func TestFixedWindowCounter_ConcurrentSameClient(t *testing.T) {
	limiter := NewFixedWindowCounterLimiter(3, 60000)

	var mu sync.Mutex
	allowedCount := 0
	var wg sync.WaitGroup

	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := limiter.Allow("sharedClient")
			if r.Allowed {
				mu.Lock()
				allowedCount++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	if allowedCount != 3 {
		t.Errorf("exactly 3 requests should be allowed (maxRequests=3), got %d", allowedCount)
	}
}

// --------------------------------------------------------------------
// Sliding Window Counter Tests
// --------------------------------------------------------------------

// First maxRequests are allowed; exceeding the estimate causes denial.
func TestSlidingWindowCounter_MaxRequestsThenDeny(t *testing.T) {
	limiter := NewSlidingWindowCounterLimiter(5, 60000)

	for i := 0; i < 5; i++ {
		r := limiter.Allow("user1")
		if !r.Allowed {
			t.Errorf("request %d: expected allowed", i+1)
		}
	}

	denied := limiter.Allow("user1")
	if denied.Allowed {
		t.Error("6th request should be denied: estimate at limit")
	}
	// currCount=5 == maxRequests=5, prevCount=0.
	// Wait = timeToWindowEnd + 1ms (slidingCounterNextWindowWait(5,5,60000)=1).
	// So retryAfterMs is in (0, 60001].
	if denied.RetryAfterMs == nil || *denied.RetryAfterMs <= 0 || *denied.RetryAfterMs > 60001 {
		t.Errorf("retryAfterMs=%v should be in (0, 60001]", denied.RetryAfterMs)
	}
}

// With no previous-window count, the algorithm behaves like Fixed Window Counter.
func TestSlidingWindowCounter_NoPrevWindow(t *testing.T) {
	limiter := NewSlidingWindowCounterLimiter(3, 60000)

	r1 := limiter.Allow("user1")
	if r1.Remaining != 2 {
		t.Errorf("after 1st: remaining=%d, want 2", r1.Remaining)
	}
}

// The window transition: currCount becomes prevCount, and the weighted estimate
// reflects traffic from the previous window.
func TestSlidingWindowCounter_WindowTransition(t *testing.T) {
	// 5 per 200ms window.
	limiter := NewSlidingWindowCounterLimiter(5, 200)

	// Fill the current window completely (5 requests).
	for i := 0; i < 5; i++ {
		r := limiter.Allow("user1")
		if !r.Allowed {
			t.Fatalf("request %d in window 1 should be allowed", i+1)
		}
	}
	// 6th is denied (estimate = 5 >= maxRequests = 5).
	if limiter.Allow("user1").Allowed {
		t.Fatal("6th request in window 1 should be denied")
	}

	// Advance into the next window (wait 220ms so the window boundary passes).
	// Now prevCount=5, currCount=0.
	// At the very start of the new window: estimate = 5*1.0 + 0 = 5.0 >= 5 -> denied.
	// But a few ms in, prevWeight < 1 and estimate < 5 -> allowed.
	// We wait 220ms total; the new window started ~200ms ago, so elapsed~20ms.
	// prevWeight = 1 - 20/200 = 0.9; estimate = 5*0.9 + 0 = 4.5 < 5 -> allowed.
	time.Sleep(220 * time.Millisecond)

	r := limiter.Allow("user1")
	if !r.Allowed {
		t.Error("in new window with 20ms elapsed, weighted estimate should be < maxRequests")
	}
}

// Different clients have independent counters.
func TestSlidingWindowCounter_ClientsAreIndependent(t *testing.T) {
	limiter := NewSlidingWindowCounterLimiter(2, 60000)

	// Exhaust user1's allowance.
	limiter.Allow("user1")
	limiter.Allow("user1")
	denied := limiter.Allow("user1")
	if denied.Allowed {
		t.Fatal("user1 should be denied")
	}

	// user2 is a fresh client and should be unaffected.
	r := limiter.Allow("user2")
	if !r.Allowed {
		t.Error("user2 has an independent counter; should be allowed")
	}
}

// No data races under concurrent access.
func TestSlidingWindowCounter_ConcurrentAccess(t *testing.T) {
	limiter := NewSlidingWindowCounterLimiter(100, 60000)

	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			limiter.Allow(fmt.Sprintf("user%d", i%10))
		}(i)
	}
	wg.Wait()
}

// Concurrent requests for the same client must not exceed maxRequests.
func TestSlidingWindowCounter_ConcurrentSameClient(t *testing.T) {
	limiter := NewSlidingWindowCounterLimiter(3, 60000)

	var mu sync.Mutex
	allowedCount := 0
	var wg sync.WaitGroup

	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := limiter.Allow("sharedClient")
			if r.Allowed {
				mu.Lock()
				allowedCount++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	if allowedCount != 3 {
		t.Errorf("exactly 3 requests should be allowed (maxRequests=3), got %d", allowedCount)
	}
}

// --------------------------------------------------------------------
// Leaky Bucket Tests
// --------------------------------------------------------------------

// First capacity requests fill the bucket; the next one overflows.
func TestLeakyBucket_FillThenOverflow(t *testing.T) {
	limiter := NewLeakyBucketLimiter(3, 1) // capacity=3, leak=1/sec

	for i := 0; i < 3; i++ {
		r := limiter.Allow("user1")
		if !r.Allowed {
			t.Errorf("request %d: expected allowed (filling bucket)", i+1)
		}
	}

	overflow := limiter.Allow("user1")
	if overflow.Allowed {
		t.Error("4th request should be denied: bucket full")
	}
	if overflow.RetryAfterMs == nil || *overflow.RetryAfterMs <= 0 {
		t.Error("denied result must have a positive RetryAfterMs")
	}
}

// RetryAfterMs reflects how long until 1 unit drains.
func TestLeakyBucket_RetryAfterMs(t *testing.T) {
	// capacity=1, leakRate=1/sec -> after overflow, need to wait ~1000ms.
	limiter := NewLeakyBucketLimiter(1, 1)
	limiter.Allow("user1") // fill the single slot

	r := limiter.Allow("user1")
	if r.Allowed {
		t.Fatal("bucket is full, should be denied")
	}
	// leakNeeded = fullness - capacity + 1 = 1 - 1 + 1 = 1 unit
	// retryAfterMs = ceil(1 * 1000 / 1) = 1000ms
	if *r.RetryAfterMs < 950 || *r.RetryAfterMs > 1050 {
		t.Errorf("retryAfterMs=%d, expected ~1000ms", *r.RetryAfterMs)
	}
}

// After waiting for enough drain time, requests succeed again.
func TestLeakyBucket_DrainThenAllow(t *testing.T) {
	// capacity=1, leakRate=2/sec -> 1 unit drains every 500ms.
	limiter := NewLeakyBucketLimiter(1, 2)

	r1 := limiter.Allow("user1")
	if !r1.Allowed {
		t.Fatal("first request should fill the bucket and be allowed")
	}

	r2 := limiter.Allow("user1")
	if r2.Allowed {
		t.Fatal("bucket is full, second request should be denied")
	}

	// Wait for the single unit to drain (at 2/sec that takes 500ms; we wait 600ms).
	time.Sleep(600 * time.Millisecond)

	r3 := limiter.Allow("user1")
	if !r3.Allowed {
		t.Error("bucket has drained; request should be allowed again")
	}
}

// Different clients have independent buckets.
func TestLeakyBucket_ClientsAreIndependent(t *testing.T) {
	limiter := NewLeakyBucketLimiter(1, 1)

	limiter.Allow("user1") // fill user1's bucket
	overflow := limiter.Allow("user1")
	if overflow.Allowed {
		t.Fatal("user1's bucket should be full")
	}

	r := limiter.Allow("user2")
	if !r.Allowed {
		t.Error("user2 has an independent empty bucket; should be allowed")
	}
}

// No data races under concurrent access.
func TestLeakyBucket_ConcurrentAccess(t *testing.T) {
	limiter := NewLeakyBucketLimiter(100, 100)

	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			limiter.Allow(fmt.Sprintf("user%d", i%10))
		}(i)
	}
	wg.Wait()
}

// Concurrent requests for the same client must not exceed capacity.
func TestLeakyBucket_ConcurrentSameClient(t *testing.T) {
	limiter := NewLeakyBucketLimiter(3, 1)

	var mu sync.Mutex
	allowedCount := 0
	var wg sync.WaitGroup

	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := limiter.Allow("sharedClient")
			if r.Allowed {
				mu.Lock()
				allowedCount++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	if allowedCount != 3 {
		t.Errorf("exactly 3 requests should be allowed (capacity=3), got %d", allowedCount)
	}
}

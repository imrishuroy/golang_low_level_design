package main

import (
	"fmt"
	"sync"
)

func main() {
	// Config follows the format from the problem statement.
	// "endpoint"  : the route this rule applies to
	// "algorithm" : which Limiter implementation to use
	// "algoConfig": algorithm-specific parameters (varies per algorithm)
	configs := []map[string]any{
		{
			"endpoint":  "/search",
			"algorithm": "TokenBucket",
			"algoConfig": map[string]any{
				"capacity":            10, // burst up to 10 requests
				"refillRatePerSecond": 1,  // then 1 request per second steady-state
			},
		},
		{
			"endpoint":  "/upload",
			"algorithm": "SlidingWindowLog",
			"algoConfig": map[string]any{
				"maxRequests": 5,
				"windowMs":    int64(60000), // 5 requests per 60-second rolling window
			},
		},
		{
			"endpoint":  "/login",
			"algorithm": "FixedWindowCounter",
			"algoConfig": map[string]any{
				"maxRequests": 3,
				"windowMs":    int64(10000), // 3 login attempts per 10-second window
			},
		},
		{
			"endpoint":  "/feed",
			"algorithm": "SlidingWindowCounter",
			"algoConfig": map[string]any{
				"maxRequests": 5,
				"windowMs":    int64(10000), // 5 requests per rolling 10-second window
			},
		},
		{
			"endpoint":  "/stream",
			"algorithm": "LeakyBucket",
			"algoConfig": map[string]any{
				"capacity":          4, // allow burst of up to 4 requests
				"leakRatePerSecond": 2, // drain 2 units per second in steady state
			},
		},
	}

	// Any endpoint not in configs falls back to this default rule.
	defaultConfig := map[string]any{
		"algorithm": "TokenBucket",
		"algoConfig": map[string]any{
			"capacity":            100,
			"refillRatePerSecond": 10,
		},
	}

	rl := NewRateLimit(configs, defaultConfig)

	// -----------------------------------------------------------------
	// Demo 1: Token Bucket burst behavior
	// First 10 requests succeed immediately (we have 10 tokens).
	// Requests 11 and 12 are denied; the bucket is empty.
	// -----------------------------------------------------------------
	fmt.Println("=== Token Bucket: /search (capacity=10, refill=1/sec) ===")
	for i := 1; i <= 12; i++ {
		result := rl.Allow("alice", "/search")
		printResult(fmt.Sprintf("Request %2d", i), result)
	}

	// -----------------------------------------------------------------
	// Demo 2: Sliding Window Log
	// First 5 requests succeed. 6th is denied; must wait for the oldest
	// of the 5 timestamps to slide outside the 60-second window.
	// -----------------------------------------------------------------
	fmt.Println("\n=== Sliding Window Log: /upload (max=5 per 60s) ===")
	for i := 1; i <= 7; i++ {
		result := rl.Allow("bob", "/upload")
		printResult(fmt.Sprintf("Request %2d", i), result)
	}

	// -----------------------------------------------------------------
	// Demo 3: Fixed Window Counter
	// 3 requests per 10-second window. The window boundary resets the counter.
	// The 4th request is denied; the client must wait until the window ends.
	//
	// Known weakness: a client can send 3 more immediately after the window
	// resets, so 6 requests can land in a short span around a boundary.
	// -----------------------------------------------------------------
	fmt.Println("\n=== Fixed Window Counter: /login (max=3 per 10s) ===")
	for i := 1; i <= 5; i++ {
		result := rl.Allow("alice", "/login")
		printResult(fmt.Sprintf("Request %2d", i), result)
	}

	// -----------------------------------------------------------------
	// Demo 4: Sliding Window Counter
	// 5 requests per rolling 10-second window using the weighted estimate.
	// Memory footprint: 3 numbers (prevCount, currCount, windowStart).
	// -----------------------------------------------------------------
	fmt.Println("\n=== Sliding Window Counter: /feed (max=5 per 10s) ===")
	for i := 1; i <= 7; i++ {
		result := rl.Allow("bob", "/feed")
		printResult(fmt.Sprintf("Request %2d", i), result)
	}

	// -----------------------------------------------------------------
	// Demo 5: Leaky Bucket
	// Bucket capacity=4, leak rate=2/sec. Burst up to 4, then throttle.
	// RetryAfterMs tells the client exactly when enough has drained.
	// -----------------------------------------------------------------
	fmt.Println("\n=== Leaky Bucket: /stream (capacity=4, leak=2/sec) ===")
	for i := 1; i <= 6; i++ {
		result := rl.Allow("carol", "/stream")
		printResult(fmt.Sprintf("Request %2d", i), result)
	}

	// -----------------------------------------------------------------
	// Demo 6: Fallback to default limiter for an unconfigured endpoint
	// -----------------------------------------------------------------
	fmt.Println("\n=== Default limiter: /unknown ===")
	printResult("Request  1", rl.Allow("dave", "/unknown"))

	// -----------------------------------------------------------------
	// Demo 7: Different clients are truly independent
	// alice's /search bucket is depleted from Demo 1.
	// eve is a new client and has a full bucket.
	// -----------------------------------------------------------------
	fmt.Println("\n=== Client independence: alice (depleted) vs eve (fresh) ===")
	printResult("alice /search", rl.Allow("alice", "/search"))
	printResult("eve   /search", rl.Allow("eve", "/search"))

	// -----------------------------------------------------------------
	// Demo 8: Concurrent access (thread safety)
	//
	// 20 goroutines race to call Allow on the same endpoint.
	// With per-key locking:
	//   - Different clients (user0..user3) can proceed simultaneously.
	//   - Two requests from the SAME client serialize on that client's lock.
	//
	// Each client has capacity=3 and 5 goroutines, so at most 3 of their
	// 5 goroutines will be allowed. Run with `go test -race` to verify no
	// data races.
	// -----------------------------------------------------------------
	fmt.Println("\n=== Concurrent requests (thread safety) ===")
	concurrentRL := NewRateLimit([]map[string]any{
		{
			"endpoint":  "/api",
			"algorithm": "TokenBucket",
			"algoConfig": map[string]any{
				"capacity":            3,
				"refillRatePerSecond": 1,
			},
		},
	}, defaultConfig)

	type outcome struct {
		client string
		result RateLimitResult
	}

	outcomes := make([]outcome, 20)
	var wg sync.WaitGroup

	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			clientID := fmt.Sprintf("user%d", i%4) // 4 distinct clients, 5 goroutines each
			outcomes[i] = outcome{
				client: clientID,
				result: concurrentRL.Allow(clientID, "/api"),
			}
		}(i)
	}
	wg.Wait()

	// Tally allowed vs denied per client.
	allowedCount := map[string]int{}
	deniedCount := map[string]int{}
	for _, o := range outcomes {
		if o.result.Allowed {
			allowedCount[o.client]++
		} else {
			deniedCount[o.client]++
		}
	}
	for _, client := range []string{"user0", "user1", "user2", "user3"} {
		fmt.Printf("  %-8s: allowed=%d, denied=%d (capacity was 3, 5 goroutines raced)\n",
			client, allowedCount[client], deniedCount[client])
	}
}

func printResult(label string, r RateLimitResult) {
	if r.Allowed {
		fmt.Printf("  %s: ALLOWED  (remaining=%d)\n", label, r.Remaining)
	} else {
		fmt.Printf("  %s: DENIED   (retryAfterMs=%d)\n", label, *r.RetryAfterMs)
	}
}

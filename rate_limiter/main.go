package main

import (
	"fmt"
	"time"
)

func printResult(clientID string, allowed bool) {
	status := "ALLOWED"
	if !allowed {
		status = "DENIED "
	}
	fmt.Printf("  %-20s -> %s\n", clientID, status)
}

func main() {
	// -----------------------------------------------------------------------
	// Section 1: Token Bucket -- 3 requests per 200ms
	// -----------------------------------------------------------------------
	fmt.Println("=== Token Bucket (3 req / 200ms) ===")
	tbLimiter, _ := NewRateLimiter(
		Rule{MaxRequests: 3, Window: 200 * time.Millisecond},
		NewTokenBucket(),
	)

	// Requests 1-3: alice starts with a full bucket of 3 tokens; all allowed.
	printResult("api-key-alice [req 1]", tbLimiter.Allow("api-key-alice"))
	printResult("api-key-alice [req 2]", tbLimiter.Allow("api-key-alice"))
	printResult("api-key-alice [req 3]", tbLimiter.Allow("api-key-alice"))
	// Request 4: bucket is empty; denied.
	printResult("api-key-alice [req 4]", tbLimiter.Allow("api-key-alice"))

	// Sleep 150ms: refill rate is 15 tokens/s, so ~2.25 tokens accumulate.
	// At least 1 token is available again.
	time.Sleep(150 * time.Millisecond)
	// Request 5: token refilled; allowed.
	printResult("api-key-alice [req 5 after 150ms]", tbLimiter.Allow("api-key-alice"))

	// -----------------------------------------------------------------------
	// Section 2: Sliding Window Log -- 3 requests per 300ms
	// -----------------------------------------------------------------------
	fmt.Println("\n=== Sliding Window Log (3 req / 300ms) ===")
	swLimiter, _ := NewRateLimiter(
		Rule{MaxRequests: 3, Window: 300 * time.Millisecond},
		NewSlidingWindowLog(),
	)

	// Requests 1-3: window is empty; all allowed.
	printResult("api-key-bob [req 1]", swLimiter.Allow("api-key-bob"))
	printResult("api-key-bob [req 2]", swLimiter.Allow("api-key-bob"))
	printResult("api-key-bob [req 3]", swLimiter.Allow("api-key-bob"))
	// Request 4: 3 timestamps still in the 300ms window; denied.
	printResult("api-key-bob [req 4]", swLimiter.Allow("api-key-bob"))

	// Sleep 350ms: the initial 3 timestamps slide out of the 300ms window.
	time.Sleep(350 * time.Millisecond)
	// Request 5: window is empty again; allowed.
	printResult("api-key-bob [req 5 after 350ms]", swLimiter.Allow("api-key-bob"))

	// -----------------------------------------------------------------------
	// Section 3: Fixed Window Counter -- boundary artifact demonstration
	// -----------------------------------------------------------------------
	fmt.Println("\n=== Fixed Window Counter -- boundary artifact (3 req / 200ms) ===")
	fwLimiter, _ := NewRateLimiter(
		Rule{MaxRequests: 3, Window: 200 * time.Millisecond},
		NewFixedWindowCounter(),
	)

	// Requests 1-3: fill window N entirely.
	printResult("api-key-carol [req 1]", fwLimiter.Allow("api-key-carol"))
	printResult("api-key-carol [req 2]", fwLimiter.Allow("api-key-carol"))
	printResult("api-key-carol [req 3]", fwLimiter.Allow("api-key-carol"))

	// Sleep 210ms: window N expires, window N+1 begins.
	time.Sleep(210 * time.Millisecond)

	// Requests 4-6: window resets; 3 more allowed in the new window.
	// 6 requests landed in ~210ms -- the boundary double-spend artifact.
	// A sliding window log would have blocked requests 4-6 at this pace.
	printResult("api-key-carol [req 4 new window]", fwLimiter.Allow("api-key-carol"))
	printResult("api-key-carol [req 5 new window]", fwLimiter.Allow("api-key-carol"))
	printResult("api-key-carol [req 6 new window]", fwLimiter.Allow("api-key-carol"))
	fmt.Println("  ^ 6 requests in ~210ms: this is the fixed window boundary artifact")

	// -----------------------------------------------------------------------
	// Section 4: Multiple clients with Sliding Window Log
	// -----------------------------------------------------------------------
	fmt.Println("\n=== Multiple Clients (Sliding Window, 2 req / 500ms) ===")
	multiLimiter, _ := NewRateLimiter(
		Rule{MaxRequests: 2, Window: 500 * time.Millisecond},
		NewSlidingWindowLog(),
	)

	// client-X fills its window.
	printResult("client-X [req 1]", multiLimiter.Allow("client-X"))
	printResult("client-X [req 2]", multiLimiter.Allow("client-X"))
	// client-X is now rate-limited.
	printResult("client-X [req 3]", multiLimiter.Allow("client-X"))

	// client-Y is tracked independently; its window is empty.
	printResult("client-Y [req 1]", multiLimiter.Allow("client-Y"))
	printResult("client-Y [req 2]", multiLimiter.Allow("client-Y"))
}

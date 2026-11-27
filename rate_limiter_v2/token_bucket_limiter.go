package main

import (
	"math"
	"sync"
	"time"
)

// TokenBucketLimiter implements Token Bucket rate limiting.
//
// HOW IT WORKS:
// Each client has a "bucket" that holds tokens (up to `capacity`).
// Each request consumes 1 token. Tokens refill at `refillRatePerSecond`.
// If the bucket is empty, the request is denied.
//
// Example: capacity=10, refillRate=1/sec
//   - A client can burst 10 requests instantly (using all 10 tokens).
//   - After that, they can make 1 request per second as tokens trickle back in.
//   - Clients like Stripe use this because it naturally handles bursty API traffic.
//
// ON-DEMAND REFILL (no background goroutine):
// We do NOT run a timer that refills all buckets on a schedule. Instead, refilling
// happens lazily when a request arrives: we calculate how many tokens have
// accumulated since the last request and add them. This avoids waking goroutines
// for idle clients and is what production systems actually do.
//
// -------------------------------------------------------------------------
// THREAD SAFETY: TWO-LEVEL LOCKING
// -------------------------------------------------------------------------
// Q: "How are the two locks (bucketsLock vs bucket.mu) different?"
//
// bucketsLock (sync.RWMutex) lives on TokenBucketLimiter and guards the BUCKETS MAP.
// We need this because reading or writing a Go map from multiple goroutines without
// synchronization causes a data race panic. It is a RWMutex (not a plain Mutex)
// so that many goroutines can look up existing buckets simultaneously.
//
// bucket.mu (sync.Mutex) lives on each TokenBucket and guards that BUCKET'S STATE
// (Tokens and LastRefillTime). We need this because two concurrent requests from
// the same client could both read tokens=1, both decide to allow, both decrement,
// and we would have served two requests when we only had capacity for one.
//
// KEY INSIGHT: once you have a pointer to a bucket, you release bucketsLock and
// only hold bucket.mu. This means Client A and Client B check their limits
// simultaneously (different buckets, different locks). Only requests from the
// SAME client block each other. This is per-key locking.
// -------------------------------------------------------------------------
type TokenBucketLimiter struct {
	capacity            int
	refillRatePerSecond int
	buckets             map[string]*TokenBucket
	bucketsLock         sync.RWMutex // guards the buckets MAP (not individual bucket state)
}

func NewTokenBucketLimiter(capacity int, refillRatePerSecond int) *TokenBucketLimiter {
	return &TokenBucketLimiter{
		capacity:            capacity,
		refillRatePerSecond: refillRatePerSecond,
		buckets:             make(map[string]*TokenBucket),
	}
}

func (t *TokenBucketLimiter) Allow(key string) RateLimitResult {
	bucket := t.getOrCreateBucket(key)

	// Lock only this client's bucket, not the entire map.
	// Other clients' requests proceed concurrently in their own buckets.
	bucket.mu.Lock()
	defer bucket.mu.Unlock()

	// Step 1: Refill tokens based on elapsed time since last request.
	//
	// Formula: tokensToAdd = elapsed_ms * refillRatePerSecond / 1000
	//
	// Example: elapsed=500ms, refillRate=2/sec
	//   tokensToAdd = (500 * 2) / 1000 = 1.0 token
	//
	// We cap at capacity because a bucket cannot hold more than its maximum.
	now := time.Now().UnixMilli()
	elapsed := float64(now - bucket.LastRefillTime)
	tokensToAdd := (elapsed * float64(t.refillRatePerSecond)) / 1000
	bucket.Tokens = math.Min(float64(t.capacity), bucket.Tokens+tokensToAdd)
	bucket.LastRefillTime = now // reset the clock regardless of allow/deny

	// Step 2: Check if we have at least 1 token to consume.
	if bucket.Tokens >= 1 {
		bucket.Tokens -= 1
		// Floor the remaining count: 1.7 tokens means 1 full request available.
		return newAllowed(int(math.Floor(bucket.Tokens)))
	}

	// Step 3: Denied. Calculate how long until 1 full token accumulates.
	//
	// Example: bucket has 0.3 tokens, refillRate=1/sec
	//   tokensNeeded = 1 - 0.3 = 0.7
	//   retryAfterMs = ceil(0.7 * 1000 / 1) = ceil(700) = 700ms
	//
	// We use ceil so the client does not retry too early (0.699 seconds would
	// still not have enough tokens; we tell them to wait the full 700ms).
	tokensNeeded := 1 - bucket.Tokens
	retryAfterMs := int64(math.Ceil((tokensNeeded * 1000) / float64(t.refillRatePerSecond)))
	return newDenied(retryAfterMs)
}

// getOrCreateBucket retrieves the bucket for a client, creating it on first access.
//
// Q: "Why two locks? First RLock here, then Lock again below?"
//
// FIRST LOCK (RLock): We want to read the map to check if the bucket exists.
//   - RLock allows CONCURRENT reads: 1000 goroutines can all hold RLock at the same time.
//   - The common case (bucket already exists for a returning client) never needs exclusive access.
//   - We release RLock before trying to create, because you cannot "upgrade" an RLock to a Lock.
//
// SECOND LOCK (Lock): The bucket does not exist. Creating it modifies the map,
// which requires exclusive write access. No other goroutine can read or write
// the map while we hold Lock.
//
// DOUBLE-CHECK inside the write lock:
// Consider this race between two goroutines both trying to create "alice"'s bucket:
//
//   Goroutine A: RLock -> "alice" not found -> RUnlock
//   Goroutine B: RLock -> "alice" not found -> RUnlock
//   Goroutine A: Lock  -> (about to create alice's bucket)
//   Goroutine B: blocked waiting for Lock...
//   Goroutine A: creates bucket -> Unlock
//   Goroutine B: Lock acquired -> WITHOUT double-check: creates a SECOND bucket,
//                overwriting A's bucket and resetting alice's token count!
//
// The double-check "if bucket, exists := t.buckets[key]; exists { return bucket }"
// prevents Goroutine B from overwriting Goroutine A's freshly created bucket.
func (t *TokenBucketLimiter) getOrCreateBucket(key string) *TokenBucket {
	// First lock: READ lock to check if bucket already exists.
	t.bucketsLock.RLock()
	bucket, exists := t.buckets[key]
	t.bucketsLock.RUnlock()

	if exists {
		return bucket
	}

	// Second lock: WRITE lock to create the bucket.
	t.bucketsLock.Lock()
	defer t.bucketsLock.Unlock()

	// Double-check: another goroutine may have created the bucket between
	// our RUnlock and our Lock acquisition above.
	if bucket, exists := t.buckets[key]; exists {
		return bucket
	}

	// First-time client: start with a full bucket.
	bucket = &TokenBucket{
		Tokens:         float64(t.capacity),
		LastRefillTime: time.Now().UnixMilli(),
	}
	t.buckets[key] = bucket
	return bucket
}

// TokenBucket holds the per-client state for Token Bucket rate limiting.
// Each client key gets exactly one TokenBucket instance, created lazily.
type TokenBucket struct {
	mu             sync.Mutex // guards this bucket's Tokens and LastRefillTime
	Tokens         float64    // current token count; float64 to handle fractional accumulation
	LastRefillTime int64      // Unix milliseconds of last refill calculation
}

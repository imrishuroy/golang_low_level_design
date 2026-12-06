package main

import (
	"math"
	"sync"
	"time"
)

// LeakyBucketLimiter implements Leaky Bucket rate limiting (counter-based variant).
//
// HOW IT WORKS:
// Think of requests as water being poured into a bucket. The bucket has a fixed
// capacity. Water leaks out at a constant rate (leakRatePerSecond requests/sec).
// If the bucket is already full when a new request arrives, it overflows (denied).
//
//   On each request:
//     1. Drain (leak) water based on elapsed time since last request.
//     2. If fullness + 1 <= capacity: allow, add 1 unit of water.
//     3. Otherwise: deny, tell client when enough has leaked for one more unit.
//
// The bucket STARTS EMPTY. The first `capacity` requests fill it up gradually
// (or all at once if they arrive simultaneously), then further requests are denied
// until the bucket drains.
//
// LEAKY BUCKET vs TOKEN BUCKET:
//
//   Both start by allowing a burst of `capacity` requests and then throttle at
//   `rate` requests per second in steady state.
//
//   The conceptual difference is the DIRECTION:
//     Token Bucket: tokens (permits) accumulate in the bucket. Requests CONSUME tokens.
//     Leaky Bucket: requests (water) accumulate in the bucket. Time DRAINS them.
//
//   They are mathematically equivalent in this counter-based approximation.
//   The important distinction only appears in the QUEUE-BASED Leaky Bucket:
//     Queue-based Leaky Bucket: requests are queued and drained at a fixed rate.
//       No request is immediately denied; they wait in line. This guarantees a
//       perfectly smooth output rate even under a sudden burst.
//     Token Bucket / Counter-based Leaky Bucket: burst requests are either allowed
//       immediately (if capacity remains) or denied (overflow). No queuing.
//
//   In an interview: implement the counter-based variant for simplicity. Mention that
//   the queue-based variant enforces a strict output rate and requires a per-client
//   goroutine and channel (or a priority queue), which is impractical in-memory for
//   millions of clients.
//
// THREAD SAFETY: Same two-level locking as TokenBucketLimiter.
type LeakyBucketLimiter struct {
	capacity          int
	leakRatePerSecond int
	buckets           map[string]*leakyBucket
	bucketsLock       sync.RWMutex
}

// leakyBucket holds the per-client state: how full the bucket is and when we
// last calculated the leak. The bucket starts empty (fullness=0).
type leakyBucket struct {
	mu       sync.Mutex
	fullness float64 // current water level; 0 = empty, capacity = completely full
	lastLeak int64   // Unix ms when we last performed a leak calculation
}

func NewLeakyBucketLimiter(capacity int, leakRatePerSecond int) *LeakyBucketLimiter {
	return &LeakyBucketLimiter{
		capacity:          capacity,
		leakRatePerSecond: leakRatePerSecond,
		buckets:           make(map[string]*leakyBucket),
	}
}

func (l *LeakyBucketLimiter) Allow(key string) RateLimitResult {
	bucket := l.getOrCreateBucket(key)
	bucket.mu.Lock()
	defer bucket.mu.Unlock()

	now := time.Now().UnixMilli()
	elapsed := float64(now - bucket.lastLeak)

	// Step 1: Drain water proportional to elapsed time.
	//
	// Formula: leaked = elapsed_ms * leakRatePerSecond / 1000
	// Example: elapsed=500ms, leakRate=2/sec -> leaked = 0.5 * 2 = 1.0 unit
	//
	// math.Max(0, ...) ensures fullness never goes negative (no over-draining).
	leaked := elapsed * float64(l.leakRatePerSecond) / 1000
	bucket.fullness = math.Max(0, bucket.fullness-leaked)
	bucket.lastLeak = now

	// Step 2: Can we fit one more unit of water?
	// We need fullness + 1 <= capacity (not strict less-than, because adding exactly
	// 1 unit to a bucket with 1 slot remaining exactly fills it, which is fine).
	if bucket.fullness+1 <= float64(l.capacity) {
		bucket.fullness++
		remaining := int(math.Floor(float64(l.capacity) - bucket.fullness))
		return newAllowed(remaining)
	}

	// Step 3: Bucket is full (or close enough that adding 1 would overflow).
	// How long until 1 unit leaks out, creating room for the next request?
	//
	// We need: (fullness - leaked_during_wait) + 1 <= capacity
	//          leaked_during_wait >= fullness - capacity + 1
	//          wait_ms >= (fullness - capacity + 1) * 1000 / leakRatePerSecond
	//
	// Example: fullness=5.0, capacity=5, leakRate=1/sec
	//   leakNeeded = 5.0 - 5.0 + 1 = 1.0 unit
	//   retryAfterMs = ceil(1.0 * 1000 / 1) = 1000ms
	//
	// Example: fullness=4.5, capacity=5, leakRate=2/sec
	//   leakNeeded = 4.5 - 5.0 + 1 = 0.5 units
	//   retryAfterMs = ceil(0.5 * 1000 / 2) = ceil(250) = 250ms
	leakNeeded := bucket.fullness - float64(l.capacity) + 1
	retryAfterMs := int64(math.Ceil(leakNeeded * 1000 / float64(l.leakRatePerSecond)))
	return newDenied(retryAfterMs)
}

func (l *LeakyBucketLimiter) getOrCreateBucket(key string) *leakyBucket {
	l.bucketsLock.RLock()
	bucket, exists := l.buckets[key]
	l.bucketsLock.RUnlock()
	if exists {
		return bucket
	}

	l.bucketsLock.Lock()
	defer l.bucketsLock.Unlock()
	if bucket, exists := l.buckets[key]; exists {
		return bucket
	}

	bucket = &leakyBucket{
		fullness: 0, // bucket starts empty; first capacity requests succeed immediately
		lastLeak: time.Now().UnixMilli(),
	}
	l.buckets[key] = bucket
	return bucket
}

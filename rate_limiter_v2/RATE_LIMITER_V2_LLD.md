# Rate Limiter LLD

## Understanding the Problem

A rate limiter controls how many requests a client can make to a service within a time window. When the limit is exceeded, the limiter denies the request and tells the client how long to wait. The challenge is that many clients make requests concurrently, different endpoints may have different limits, and the choice of algorithm involves real trade-offs between memory, precision, and burst tolerance.

---

## Requirements

### Clarifying Questions

**Q: What is the unit being rate-limited — a client ID, an IP address, something else?**
A: A string key. The caller decides what it represents (client ID, IP, user tier, etc.). The limiter is agnostic.

**Q: Can different endpoints have different rules?**
A: Yes. Per-endpoint configuration, with a default rule for endpoints that have no specific config.

**Q: What should a denied response include?**
A: Whether the request is allowed, how many requests remain in the current window, and — when denied — how many milliseconds to wait before retrying.

**Q: Is this in-process (single node) or distributed?**
A: In-process. Each node holds its own state. Distributed coordination (Redis, etc.) is out of scope but the design should allow swapping in a distributed implementation without changing the caller.

**Q: Which algorithm?**
A: Pluggable. The system supports Token Bucket, Sliding Window Log, Sliding Window Counter, Fixed Window Counter, and Leaky Bucket. The caller picks via config.

```
Final Requirements:
1. Rate-limit requests by a string key (clientID, IP, etc.).
2. Per-endpoint configuration; default limiter for unconfigured endpoints.
3. Return: Allowed bool, Remaining int, RetryAfterMs *int64 (nil when allowed).
4. Thread-safe: requests from different clients must not block each other.
5. Pluggable algorithm: injected at construction time via config map.
6. Adding a new algorithm must not modify existing code.
```

---

## Core Entities and Relationships

| Entity | Type | Responsibility |
|--------|------|----------------|
| `Limiter` | Interface | Contract every algorithm must satisfy: `Allow(key) RateLimitResult` |
| `RateLimitResult` | Value object | Immutable result: `Allowed`, `Remaining`, `RetryAfterMs` |
| `RateLimit` | Facade | Routes requests by endpoint; owns a map of `Limiter` instances |
| `LimiterFactory` | Factory | Creates the right `Limiter` from a `map[string]any` config |
| `TokenBucketLimiter` | Concrete | Per-client bucket; burst-friendly, O(1) memory |
| `SlidingWindowLogLimiter` | Concrete | Exact rolling window via per-client timestamp log |
| `SlidingWindowCounterLimiter` | Concrete | Approximate rolling window using two counters; O(1) memory |
| `FixedWindowCounterLimiter` | Concrete | Aligned fixed windows; simplest but has boundary effect |
| `LeakyBucketLimiter` | Concrete | Requests fill the bucket; constant drain rate |
| `TokenBucket` | Per-client state | `Tokens float64`, `LastRefillTime int64` |

```
+------------------+      creates      +------------------+
|  LimiterFactory  |------------------>|   Limiter        |
|  (factory)       |                   |   (interface)    |
+------------------+                   +------------------+
                                               ^
                                               | implements
                              +----------------+------------------+--------+
                              |                |                  |        |
                    TokenBucket         SlidingWindowLog    FixedWindow  Leaky
                    Limiter             Limiter             Counter      Bucket
                                        SlidingWindowCounter            Limiter

+------------------+      owns map of  +------------------+
|   RateLimit      |------------------>|   Limiter        |
|   (facade)       |  (by endpoint)    |   (interface)    |
+------------------+                   +------------------+
   + Allow(clientID, endpoint)
            |
            v
   finds Limiter for endpoint (or defaultLimiter)
   calls limiter.Allow(clientID)
            |
            v
      RateLimitResult
      { Allowed, Remaining, RetryAfterMs* }
```

---

## Class Design

### RateLimitResult

**State derivation:**

| Field | Type | Why |
|-------|------|-----|
| `Allowed` | `bool` | The primary decision |
| `Remaining` | `int` | Useful for callers to surface quota headers (X-RateLimit-Remaining) |
| `RetryAfterMs` | `*int64` | Pointer, not plain int64, so "no retry needed" is nil — no sentinel value confusion |

> **Bad:** `return allowed bool, remaining int, retryAfterMs int64` — three return values callers can ignore individually; 0 is ambiguous for RetryAfterMs ("retry immediately" vs "not denied").
>
> **Good:** `RateLimitResult{Allowed, Remaining, RetryAfterMs *int64}` — a single value the caller must handle as a unit; nil RetryAfterMs unambiguously means "request was allowed."

```
// Two constructor helpers prevent building invalid results.
newAllowed(remaining int) RateLimitResult   -- sets Allowed=true, RetryAfterMs=nil
newDenied(retryAfterMs int64) RateLimitResult -- sets Allowed=false, Remaining=0
```

### Limiter Interface

```go
type Limiter interface {
    Allow(key string) RateLimitResult
}
```

**Why an interface and not a base struct?**

Each algorithm needs completely different per-client state:

| Algorithm | Per-client state | Memory |
|-----------|-----------------|--------|
| Token Bucket | `tokens float64`, `lastRefillTime int64` | 2 numbers |
| Sliding Window Log | `timestamps []int64` | O(requests in window) |
| Fixed Window Counter | `count int`, `windowStart int64` | 2 numbers |
| Sliding Window Counter | `prevCount`, `currCount`, `windowStart` | 3 numbers |
| Leaky Bucket | `fullness float64`, `lastLeak int64` | 2 numbers |

There is no shared state worth extracting. An interface keeps the contract minimal without forcing artificial commonality.

### Algorithm Comparison

| Algorithm | Memory per client | Precision | Burst | Best for |
|-----------|------------------|-----------|-------|----------|
| Token Bucket | O(1) — 2 numbers | Continuous rate; models flow, not exact counts | Yes — up to `capacity` | APIs with bursty traffic; Stripe-style |
| Sliding Window Log | O(n) — grows with request volume | Exact rolling window | No | Strict compliance; low-volume endpoints |
| Sliding Window Counter | O(1) — 3 numbers | Near-exact (approximation; assumes uniform distribution) | No | High-volume; best O(1) accuracy trade-off |
| Fixed Window Counter | O(1) — 2 numbers | Aligned windows; boundary doubling effect | No | Simple use-cases; short windows |
| Leaky Bucket (counter) | O(1) — 2 numbers | Same as Token Bucket (mathematically equivalent) | Yes — up to `capacity` | Smooth throughput; equivalent to Token Bucket in this variant |

**Fixed Window Counter — The Boundary Effect:**
```
maxRequests=5, windowMs=60s.
t=59.9s : 5 requests (end of window 1, counter=5, hits limit).
t=60.1s : 5 requests (start of window 2, counter resets to 0).
Result  : 10 requests in 0.2 seconds — 2x the intended rate.
```
Sliding Window Counter and Log exist specifically to fix this.

**Leaky Bucket vs Token Bucket:**
- Token Bucket: tokens (permits) accumulate; requests consume them.
- Leaky Bucket (counter): requests (water) accumulate; time drains them.
- Counter-based: mathematically equivalent. The queue-based variant is different — it queues requests and drains at a fixed rate, guaranteeing smooth output but requiring per-client goroutines (impractical for millions of clients in memory).

### Two-Level Locking Pattern

Every algorithm uses the same two-lock structure. Token Bucket's implementation is the reference.

**The two locks:**

```
bucketsLock  sync.RWMutex   -- guards the BUCKETS MAP
bucket.mu    sync.Mutex      -- guards ONE BUCKET's state (Tokens, LastRefillTime)
```

**Why both are needed:**

```
bucketsLock protects the map:
  A Go map accessed concurrently without synchronization panics with a data race.
  It is a RWMutex (not a plain Mutex) so that all goroutines looking up an
  EXISTING bucket can hold RLock simultaneously — no blocking on the common path.
  Only creating a NEW bucket requires Lock (exclusive write).

bucket.mu protects one client's state:
  Without it, two goroutines for the same client "alice" could both read tokens=1,
  both decide to allow, both decrement to 0, and return Allowed=true twice.
  We would have served two requests on one token.

KEY INSIGHT: once we have a pointer to a bucket, we release bucketsLock and
hold only bucket.mu. Client A and Client B proceed in parallel (they have
different buckets, different locks). Only requests from the SAME client block
each other. This is per-key locking.
```

**Why the double-check in getOrCreateBucket:**

```
getOrCreateBucket:
  RLock  -> check if bucket exists -> RUnlock
  // Gap here: other goroutine can create "alice"
  Lock   -> double-check if bucket exists
          -> create only if still missing
  Unlock
```

Without the double-check, Goroutine B (arriving just after Goroutine A) would overwrite A's freshly created bucket and reset Alice's token count to full — effectively giving Alice a free burst.

### Token Bucket: Allow — Step by Step

```
func Allow(key):
    bucket = getOrCreateBucket(key)
    lock bucket.mu

    // Refill: tokens accumulated since the last request.
    now           = currentTimeMs()
    elapsed       = now - bucket.LastRefillTime
    tokensToAdd   = elapsed * refillRatePerSecond / 1000
    bucket.Tokens = min(capacity, bucket.Tokens + tokensToAdd)
    bucket.LastRefillTime = now   // reset the clock regardless of allow/deny

    if bucket.Tokens >= 1:
        bucket.Tokens -= 1
        return newAllowed(floor(bucket.Tokens))

    tokensNeeded = 1 - bucket.Tokens
    retryAfterMs = ceil(tokensNeeded * 1000 / refillRatePerSecond)
    return newDenied(retryAfterMs)
```

**Why LastRefillTime resets on every call (not just on allow):**
If we only reset it on success, rapid denied calls would not advance the clock. On the next allowed request, the refill math would see a large elapsed time and add tokens that never rightfully accumulated — giving the client more capacity than intended.

**Why we floor Remaining:**
`bucket.Tokens` is a float64 (e.g., 1.7). `floor(1.7) = 1` correctly tells the caller "1 full request available" — not 1.7, which isn't a meaningful request count.

### Sliding Window Log: Allow — Key Logic

```
now    = currentTimeMs()
cutoff = now - windowMs

// Trim timestamps older than the rolling window.
idx = first index where timestamps[idx] >= cutoff
log.timestamps = log.timestamps[idx:]

if len(log.timestamps) < maxRequests:
    log.timestamps = append(log.timestamps, now)
    return newAllowed(maxRequests - len(log.timestamps))

// Denied: oldest entry exits the window at oldest + windowMs.
oldest       = log.timestamps[0]
retryAfterMs = (oldest + windowMs) - now
return newDenied(retryAfterMs)
```

**Memory note:** The re-slice `log.timestamps[idx:]` moves the header pointer but does not free the backing array. For high-volume clients, a production system would copy to a fresh slice or use a ring buffer to reclaim memory. Worth mentioning in an interview.

### Sliding Window Counter: Allow — Key Logic

```
elapsedMs  = now - windowStart
prevWeight = 1.0 - elapsedMs / windowMs
estimate   = prevCount * prevWeight + currCount

if estimate < maxRequests:
    currCount++
    return newAllowed(...)

// Denied: calculate when estimate decays below maxRequests.
...
return newDenied(retryAfterMs)
```

**Why it's an approximation:** `prevWeight` assumes requests in the previous window were distributed uniformly. If they were all clustered at the end of that window, `prevWeight` over-counts them (they were all recent). In practice, the error is bounded and negligible for most traffic patterns.

### Fixed Window Counter: Allow — Key Logic

```
windowStart = (now / windowMs) * windowMs   // integer truncation = floor to boundary

if windowStart != window.windowStart:
    window.count = 0
    window.windowStart = windowStart

if window.count < maxRequests:
    window.count++
    return newAllowed(maxRequests - window.count)

retryAfterMs = (window.windowStart + windowMs) - now
return newDenied(retryAfterMs)
```

**Why `!=` and not `>`:** Both "one window forward" and "many windows forward" should reset the counter. `!=` handles both without a separate "multiple windows elapsed" check.

### Leaky Bucket: Allow — Key Logic

```
elapsed          = now - bucket.lastLeak
leaked           = elapsed * leakRatePerSecond / 1000
bucket.fullness  = max(0, bucket.fullness - leaked)
bucket.lastLeak  = now

if bucket.fullness + 1 <= capacity:
    bucket.fullness++
    return newAllowed(floor(capacity - bucket.fullness))

// Denied: how long until 1 unit drains?
// Need: fullness - leaked_during_wait + 1 <= capacity
// => leaked_during_wait >= fullness - capacity + 1
leakNeeded   = bucket.fullness - capacity + 1
retryAfterMs = ceil(leakNeeded * 1000 / leakRatePerSecond)
return newDenied(retryAfterMs)
```

**Bucket starts empty:** The first `capacity` requests succeed immediately, filling the bucket. This is the same burst behavior as Token Bucket. The conceptual direction is reversed but the math is equivalent.

### RateLimit Facade

```go
type RateLimit struct {
    limiters       map[string]Limiter  // keyed by endpoint string
    defaultLimiter Limiter
}

func (r *RateLimit) Allow(clientID, endpoint string) RateLimitResult {
    limiter, ok := r.limiters[endpoint]
    if !ok {
        limiter = r.defaultLimiter
    }
    return limiter.Allow(clientID)
}
```

**Eager vs lazy instantiation:** All `Limiter` instances are created upfront in `NewRateLimit`, not on the first request. Eager creation means the `Allow` hot path is a single map lookup and a delegate call. Lazy creation would require double-checked locking inside `Allow` itself, adding complexity for negligible benefit at typical scales (dozens to hundreds of endpoints, not millions).

**Missing-config endpoints get the default limiter, not unlimited access.** An unconfigured endpoint that bypassed the limiter would be a security gap if that endpoint is ever exposed.

### LimiterFactory

```go
func (f *LimiterFactory) Create(config map[string]any) Limiter {
    algorithm := config["algorithm"].(string)
    algoConfig := config["algoConfig"].(map[string]any)

    switch algorithm {
    case "TokenBucket":           return NewTokenBucketLimiter(capacity, refillRate)
    case "SlidingWindowLog":      return NewSlidingWindowLogLimiter(maxReq, windowMs)
    case "FixedWindowCounter":    return NewFixedWindowCounterLimiter(maxReq, windowMs)
    case "SlidingWindowCounter":  return NewSlidingWindowCounterLimiter(maxReq, windowMs)
    case "LeakyBucket":           return NewLeakyBucketLimiter(capacity, leakRate)
    default:                      panic("unknown algorithm: " + algorithm)
    }
}
```

**Open/Closed Principle:** Adding a new algorithm requires one new file implementing `Limiter` and one new `case` in the factory switch. `RateLimit`, all existing `Limiter` implementations, and all callers are unchanged.

**Why panic on unknown algorithm:** A silent no-op would allow all requests through without any limiting. A startup-time panic surfaces the misconfiguration before serving real traffic.

**Why `toInt`/`toInt64` helpers:** JSON unmarshalling in Go represents all numbers as `float64`. Config arriving from JSON has `"capacity": float64(1000)`, not `int(1000)`. The helpers handle all numeric types safely.

### Final Class Design

```
+----------------------------------------------+
| Limiter (interface)                          |
+----------------------------------------------+
|   + Allow(key string) RateLimitResult        |
+----------------------------------------------+

+----------------------------------------------+
| RateLimitResult (value object)               |
+----------------------------------------------+
|   + Allowed      bool                        |
|   + Remaining    int                         |
|   + RetryAfterMs *int64                      |
+----------------------------------------------+

+----------------------------------------------+
| RateLimit (facade)                           |
+----------------------------------------------+
|   - limiters       map[string]Limiter        |
|   - defaultLimiter Limiter                   |
+----------------------------------------------+
|   + NewRateLimit(configs, defaultCfg) *RL    |
|   + Allow(clientID, endpoint) Result         |
+----------------------------------------------+

+----------------------------------------------+
| LimiterFactory                               |
+----------------------------------------------+
|   + Create(config map[string]any) Limiter    |
+----------------------------------------------+

+----------------------------------------------+
| TokenBucketLimiter                           |
+----------------------------------------------+
|   - capacity            int                  |
|   - refillRatePerSecond int                  |
|   - buckets             map[string]*Bucket   |
|   - bucketsLock         sync.RWMutex         |
+----------------------------------------------+
|   + Allow(key) RateLimitResult               |
|   - getOrCreateBucket(key) *TokenBucket      |
+----------------------------------------------+

+----------------------------------------------+
| TokenBucket (per-client state)               |
+----------------------------------------------+
|   - mu             sync.Mutex                |
|   - Tokens         float64                   |
|   - LastRefillTime int64                     |
+----------------------------------------------+
```

(SlidingWindowLogLimiter, FixedWindowCounterLimiter, SlidingWindowCounterLimiter,
and LeakyBucketLimiter follow the same two-lock structure with algorithm-specific state.)

---

## Implementation

### Token Bucket Allow — Ordering is Load-bearing

1. Acquire `bucket.mu` before reading `Tokens` or `LastRefillTime`.
2. Refill first, based on elapsed time since `LastRefillTime`.
3. Update `LastRefillTime` unconditionally — before the allow/deny decision.
4. Check if `Tokens >= 1`. If yes, decrement and allow.
5. If denied, compute `retryAfterMs` from fractional tokens remaining.

Swapping steps 3 and 4 (updating LastRefillTime only on success) would cause rapid denied calls to not advance the clock, eventually over-counting tokens on the next allowed request.

### Token Bucket Refill Formula

```
tokensToAdd   = elapsed_ms * refillRatePerSecond / 1000
bucket.Tokens = min(capacity, bucket.Tokens + tokensToAdd)
```

Example: `elapsed=500ms`, `refillRate=2/sec` → `tokensToAdd = (500 * 2) / 1000 = 1.0`.

### Token Bucket Retry Hint Formula

```
tokensNeeded = 1 - bucket.Tokens   // e.g., 0.7 if bucket has 0.3 tokens
retryAfterMs = ceil(tokensNeeded * 1000 / refillRatePerSecond)
```

We use `ceil` so the client does not retry too early. `0.7 seconds` would not yet have accumulated 0.7 tokens at a refill rate of 1/sec; `ceil(700) = 700ms` guarantees enough time has passed.

---

## Verification

Token Bucket: `capacity=3`, `refillRatePerSecond=1`.

```
t=0:     Alice created. Tokens=3.
         Allow("alice") -> elapsed=0, tokensToAdd=0, Tokens=3. 3>=1 -> ALLOW. Tokens=2. Remaining=2.

t=100ms: elapsed=100ms, tokensToAdd=0.1, Tokens=min(3, 2.1)=2.1.
         2.1>=1 -> ALLOW. Tokens=1.1. Remaining=1.

t=200ms: elapsed=100ms, tokensToAdd=0.1, Tokens=min(3, 1.2)=1.2.
         1.2>=1 -> ALLOW. Tokens=0.2. Remaining=0.

t=300ms: elapsed=100ms, tokensToAdd=0.1, Tokens=min(3, 0.3)=0.3.
         0.3 < 1 -> DENY.
         tokensNeeded=0.7, retryAfterMs=ceil(700/1)=700ms.

t=1000ms: elapsed=700ms, tokensToAdd=0.7, Tokens=min(3, 0.3+0.7)=1.0.
          1.0>=1 -> ALLOW. Tokens=0. Remaining=0.

Bob: unaffected. Bob's bucket is created on first request with Tokens=3.

Facade:
  Allow("alice", "/api/search") -> limiters["/api/search"].Allow("alice") -- specific rule.
  Allow("bob", "/unknown")      -> defaultLimiter.Allow("bob")            -- fallback.
```

---

## Extensibility

**Q: How would you add a new algorithm?**
A: Implement `Limiter` in a new file. Add one `case` to `LimiterFactory.Create`. Everything else — `RateLimit`, all existing algorithms, all tests — is unchanged. This is the Open/Closed Principle.

**Q: How would you support distributed rate limiting across nodes?**
A: Implement the `Limiter` interface backed by Redis (using atomic INCR + EXPIRE for Fixed Window, or a Redis sorted set for Sliding Window Log). Wire it in `NewRateLimit` via config. The facade, the caller, and all in-memory algorithms are unchanged.

**Q: How would you support per-user-tier limits?**
A: Create one `Limiter` per tier at construction time and select the right one before calling `Allow`. The `Limiter` interface is unchanged.

**Q: How would you expose standard rate-limit headers?**
A: `RateLimitResult` already carries `Remaining` and `RetryAfterMs`. The HTTP handler maps them to `X-RateLimit-Remaining` and `Retry-After`. No change to the core.

**Q: How would you reset a client's quota (e.g., billing cycle reset)?**
A: Add `Reset(key string)` to the `Limiter` interface. Each implementation clears its per-client state for that key. Callers invoke it via `RateLimit` on billing events.

**Q: Sliding Window Log memory is O(requests). How do you fix that?**
A: Swap the algorithm to `SlidingWindowCounter` in config — same rolling-window semantics, O(1) memory, slight approximation. The caller never changes.

---

## What is Expected at Each Level

**Junior:** Implements a single hardcoded check: a global counter per client, reset on a fixed schedule. Likely uses a single global mutex (all clients block each other). No concept of different algorithms. Returns only allowed/denied.

**Mid-level (SDE2):** Separates `Limiter` as an interface from at least one concrete implementation (Token Bucket or Fixed Window Counter). Uses two-level locking: `RWMutex` on the map, `Mutex` per client. Introduces `RateLimitResult` as a struct. Implements `getOrCreateBucket` with the double-check pattern. Writes tests that verify allow, deny, and the retry hint. Explains why `LastRefillTime` resets unconditionally.

**Senior:** All of the above, plus: names the Strategy pattern for `Limiter` and explains that the interface choice (vs base struct) follows from the absence of shared state. Explains the two-level locking design with the concurrent-write-to-same-client scenario. Knows the trade-offs between all five algorithms and can justify picking Token Bucket for burst tolerance or Sliding Window Counter for O(1) precision. Introduces the Factory with Open/Closed reasoning — "add a case here, nothing else changes." Proactively asks about burst tolerance before picking an algorithm. Mentions distributed extension (Redis-backed `Limiter`) without being asked.

---

## Class Diagram

```mermaid
classDiagram
    class RateLimit {
        -limiters map[string]Limiter
        -defaultLimiter Limiter
        +NewRateLimit(configs []map, defaultConfig map) *RateLimit
        +Allow(clientID string, endpoint string) RateLimitResult
    }

    class Limiter {
        <<interface>>
        +Allow(key string) RateLimitResult
    }

    class RateLimitResult {
        +Allowed bool
        +Remaining int
        +RetryAfterMs *int64
    }

    class LimiterFactory {
        +Create(config map) Limiter
    }

    class TokenBucketLimiter {
        -capacity int
        -refillRatePerSecond int
        -buckets map[string]*TokenBucket
        -bucketsLock sync.RWMutex
        +Allow(key string) RateLimitResult
        -getOrCreateBucket(key string) *TokenBucket
    }

    class TokenBucket {
        -mu sync.Mutex
        +Tokens float64
        +LastRefillTime int64
    }

    class SlidingWindowLogLimiter {
        -maxRequests int
        -windowMs int64
        -logs map[string]*requestLog
        -logsLock sync.RWMutex
        +Allow(key string) RateLimitResult
    }

    class SlidingWindowCounterLimiter {
        -maxRequests int
        -windowMs int64
        -counters map[string]*slidingCounter
        -countersLock sync.RWMutex
        +Allow(key string) RateLimitResult
    }

    class FixedWindowCounterLimiter {
        -maxRequests int
        -windowMs int64
        -windows map[string]*fixedWindow
        -windowsLock sync.RWMutex
        +Allow(key string) RateLimitResult
    }

    class LeakyBucketLimiter {
        -capacity int
        -leakRatePerSecond int
        -buckets map[string]*leakyBucket
        -bucketsLock sync.RWMutex
        +Allow(key string) RateLimitResult
    }

    RateLimit --> Limiter : routes to
    RateLimit --> LimiterFactory : created by
    Limiter <|.. TokenBucketLimiter
    Limiter <|.. SlidingWindowLogLimiter
    Limiter <|.. SlidingWindowCounterLimiter
    Limiter <|.. FixedWindowCounterLimiter
    Limiter <|.. LeakyBucketLimiter
    TokenBucketLimiter --> TokenBucket : per-client state
    Limiter --> RateLimitResult : returns
```

---

## Complete Implementation

### limiter.go

```go
package main

type Limiter interface {
	Allow(key string) RateLimitResult
}
```

### rate_limiting_result.go

```go
package main

type RateLimitResult struct {
	Allowed      bool
	Remaining    int
	RetryAfterMs *int64
}

func newAllowed(remaining int) RateLimitResult {
	return RateLimitResult{Allowed: true, Remaining: remaining}
}

func newDenied(retryAfterMs int64) RateLimitResult {
	return RateLimitResult{Allowed: false, Remaining: 0, RetryAfterMs: &retryAfterMs}
}
```

### rate_limiter.go

```go
package main

// RateLimit is the facade. External code only ever calls Allow(clientID, endpoint).
// It routes each request to the right per-endpoint Limiter, falling back to
// defaultLimiter for unconfigured endpoints (still rate-limited, not unlimited).
type RateLimit struct {
	limiters       map[string]Limiter
	defaultLimiter Limiter
}

func NewRateLimit(configs []map[string]any, defaultConfig map[string]any) *RateLimit {
	factory := LimiterFactory{}
	limiters := make(map[string]Limiter)
	for _, config := range configs {
		endpointValue, ok := config["endpoint"]
		if !ok {
			continue
		}
		endpoint, ok := endpointValue.(string)
		if !ok || endpoint == "" {
			continue
		}
		limiters[endpoint] = factory.Create(config)
	}
	return &RateLimit{
		limiters:       limiters,
		defaultLimiter: factory.Create(defaultConfig),
	}
}

func (r *RateLimit) Allow(clientID string, endpoint string) RateLimitResult {
	limiter, ok := r.limiters[endpoint]
	if !ok {
		limiter = r.defaultLimiter
	}
	return limiter.Allow(clientID)
}
```

### limiter_factory.go

```go
package main

import "fmt"

// LimiterFactory creates Limiter instances from raw config maps.
// To add a new algorithm: implement Limiter, add one case here. Nothing else changes.
type LimiterFactory struct{}

func (f *LimiterFactory) Create(config map[string]any) Limiter {
	algorithm, _ := config["algorithm"].(string)
	algoConfig, _ := config["algoConfig"].(map[string]any)
	if algoConfig == nil {
		algoConfig = map[string]any{}
	}

	switch algorithm {
	case "TokenBucket":
		return NewTokenBucketLimiter(toInt(algoConfig["capacity"]), toInt(algoConfig["refillRatePerSecond"]))
	case "SlidingWindowLog":
		return NewSlidingWindowLogLimiter(toInt(algoConfig["maxRequests"]), toInt64(algoConfig["windowMs"]))
	case "FixedWindowCounter":
		return NewFixedWindowCounterLimiter(toInt(algoConfig["maxRequests"]), toInt64(algoConfig["windowMs"]))
	case "SlidingWindowCounter":
		return NewSlidingWindowCounterLimiter(toInt(algoConfig["maxRequests"]), toInt64(algoConfig["windowMs"]))
	case "LeakyBucket":
		return NewLeakyBucketLimiter(toInt(algoConfig["capacity"]), toInt(algoConfig["leakRatePerSecond"]))
	default:
		panic(fmt.Sprintf("unknown algorithm: %s", algorithm))
	}
}

func toInt(value any) int {
	switch v := value.(type) {
	case int:
		return v
	case int32:
		return int(v)
	case int64:
		return int(v)
	case float64:
		return int(v)
	default:
		return 0
	}
}

func toInt64(value any) int64 {
	switch v := value.(type) {
	case int:
		return int64(v)
	case int32:
		return int64(v)
	case int64:
		return v
	case float64:
		return int64(v)
	default:
		return 0
	}
}
```

### token_bucket_limiter.go

```go
package main

import (
	"math"
	"sync"
	"time"
)

// TokenBucketLimiter allows bursts up to capacity, then throttles at refillRatePerSecond.
// Tokens refill lazily on each request (no background goroutine).
// Two-level locking: bucketsLock (RWMutex) guards the map; bucket.mu guards per-client state.
type TokenBucketLimiter struct {
	capacity            int
	refillRatePerSecond int
	buckets             map[string]*TokenBucket
	bucketsLock         sync.RWMutex
}

type TokenBucket struct {
	mu             sync.Mutex
	Tokens         float64
	LastRefillTime int64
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
	bucket.mu.Lock()
	defer bucket.mu.Unlock()

	now := time.Now().UnixMilli()
	elapsed := float64(now - bucket.LastRefillTime)
	tokensToAdd := (elapsed * float64(t.refillRatePerSecond)) / 1000
	bucket.Tokens = math.Min(float64(t.capacity), bucket.Tokens+tokensToAdd)
	bucket.LastRefillTime = now

	if bucket.Tokens >= 1 {
		bucket.Tokens -= 1
		return newAllowed(int(math.Floor(bucket.Tokens)))
	}

	tokensNeeded := 1 - bucket.Tokens
	retryAfterMs := int64(math.Ceil((tokensNeeded * 1000) / float64(t.refillRatePerSecond)))
	return newDenied(retryAfterMs)
}

func (t *TokenBucketLimiter) getOrCreateBucket(key string) *TokenBucket {
	t.bucketsLock.RLock()
	bucket, exists := t.buckets[key]
	t.bucketsLock.RUnlock()
	if exists {
		return bucket
	}
	t.bucketsLock.Lock()
	defer t.bucketsLock.Unlock()
	if bucket, exists := t.buckets[key]; exists {
		return bucket
	}
	bucket = &TokenBucket{Tokens: float64(t.capacity), LastRefillTime: time.Now().UnixMilli()}
	t.buckets[key] = bucket
	return bucket
}
```

### sliding_window_log_limiter.go

```go
package main

import (
	"sync"
	"time"
)

// SlidingWindowLogLimiter counts exact requests in a rolling window using a timestamp log.
// Memory: O(maxRequests) per client. Accuracy: exact.
type SlidingWindowLogLimiter struct {
	maxRequests int
	windowMs    int64
	logs        map[string]*requestLog
	logsLock    sync.RWMutex
}

type requestLog struct {
	mu         sync.Mutex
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
	log.mu.Lock()
	defer log.mu.Unlock()

	now := time.Now().UnixMilli()
	cutoff := now - l.windowMs

	idx := 0
	for idx < len(log.timestamps) && log.timestamps[idx] < cutoff {
		idx++
	}
	if idx > 0 {
		log.timestamps = log.timestamps[idx:]
	}

	if len(log.timestamps) < l.maxRequests {
		log.timestamps = append(log.timestamps, now)
		return newAllowed(l.maxRequests - len(log.timestamps))
	}

	retryAfterMs := (log.timestamps[0] + l.windowMs) - now
	return newDenied(retryAfterMs)
}

func (l *SlidingWindowLogLimiter) getOrCreateLog(key string) *requestLog {
	l.logsLock.RLock()
	log, exists := l.logs[key]
	l.logsLock.RUnlock()
	if exists {
		return log
	}
	l.logsLock.Lock()
	defer l.logsLock.Unlock()
	if log, exists := l.logs[key]; exists {
		return log
	}
	log = &requestLog{timestamps: []int64{}}
	l.logs[key] = log
	return log
}
```

### sliding_window_counter_limiter.go

```go
package main

import (
	"math"
	"sync"
	"time"
)

// SlidingWindowCounterLimiter approximates the sliding window using two fixed-window counts.
// estimate = prevCount * (1 - elapsed/windowMs) + currCount
// Memory: O(1) per client (3 numbers). Accuracy: near-exact for uniform traffic.
type SlidingWindowCounterLimiter struct {
	maxRequests  int
	windowMs     int64
	counters     map[string]*slidingCounter
	countersLock sync.RWMutex
}

type slidingCounter struct {
	mu          sync.Mutex
	prevCount   int
	currCount   int
	windowStart int64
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

	if windowStart != counter.windowStart {
		if windowStart == counter.windowStart+s.windowMs {
			counter.prevCount = counter.currCount
		} else {
			counter.prevCount = 0
		}
		counter.currCount = 0
		counter.windowStart = windowStart
	}

	elapsedMs := float64(now - counter.windowStart)
	prevWeight := 1.0 - elapsedMs/float64(s.windowMs)
	estimate := float64(counter.prevCount)*prevWeight + float64(counter.currCount)

	if estimate < float64(s.maxRequests) {
		counter.currCount++
		newEstimate := estimate + 1
		remaining := s.maxRequests - int(math.Ceil(newEstimate))
		if remaining < 0 {
			remaining = 0
		}
		return newAllowed(remaining)
	}

	elapsedMsInt := int64(elapsedMs)
	timeToWindowEnd := (counter.windowStart + s.windowMs) - now
	var retryAfterMs int64

	if counter.prevCount > 0 {
		surplus := float64(counter.prevCount + counter.currCount - s.maxRequests)
		tFromWindowStart := int64(surplus*float64(s.windowMs)/float64(counter.prevCount)) + 1
		if tFromWindowStart <= s.windowMs {
			retryAfterMs = tFromWindowStart - elapsedMsInt
			if retryAfterMs < 1 {
				retryAfterMs = 1
			}
		} else {
			retryAfterMs = timeToWindowEnd + slidingCounterNextWindowWait(counter.currCount, s.maxRequests, s.windowMs)
		}
	} else {
		retryAfterMs = timeToWindowEnd + slidingCounterNextWindowWait(counter.currCount, s.maxRequests, s.windowMs)
	}

	return newDenied(retryAfterMs)
}

func slidingCounterNextWindowWait(currCount, maxRequests int, windowMs int64) int64 {
	if currCount <= maxRequests {
		return 1
	}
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
	counter = &slidingCounter{windowStart: (now / s.windowMs) * s.windowMs}
	s.counters[key] = counter
	return counter
}
```

### fixed_window_counter_limiter.go

```go
package main

import (
	"sync"
	"time"
)

// FixedWindowCounterLimiter counts requests in hard-edged aligned windows.
// Simple and O(1) memory, but allows 2x burst at window boundaries.
type FixedWindowCounterLimiter struct {
	maxRequests int
	windowMs    int64
	windows     map[string]*fixedWindow
	windowsLock sync.RWMutex
}

type fixedWindow struct {
	mu          sync.Mutex
	count       int
	windowStart int64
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
	windowStart := (now / f.windowMs) * f.windowMs

	if windowStart != window.windowStart {
		window.count = 0
		window.windowStart = windowStart
	}

	if window.count < f.maxRequests {
		window.count++
		return newAllowed(f.maxRequests - window.count)
	}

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
	window = &fixedWindow{windowStart: (now / f.windowMs) * f.windowMs}
	f.windows[key] = window
	return window
}
```

### leaky_bucket_limiter.go

```go
package main

import (
	"math"
	"sync"
	"time"
)

// LeakyBucketLimiter (counter-based): requests fill the bucket; time drains it.
// Mathematically equivalent to Token Bucket in this variant.
// The queue-based variant enforces strict output rate but requires per-client goroutines.
type LeakyBucketLimiter struct {
	capacity          int
	leakRatePerSecond int
	buckets           map[string]*leakyBucket
	bucketsLock       sync.RWMutex
}

type leakyBucket struct {
	mu       sync.Mutex
	fullness float64
	lastLeak int64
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
	leaked := elapsed * float64(l.leakRatePerSecond) / 1000
	bucket.fullness = math.Max(0, bucket.fullness-leaked)
	bucket.lastLeak = now

	if bucket.fullness+1 <= float64(l.capacity) {
		bucket.fullness++
		remaining := int(math.Floor(float64(l.capacity) - bucket.fullness))
		return newAllowed(remaining)
	}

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
	bucket = &leakyBucket{fullness: 0, lastLeak: time.Now().UnixMilli()}
	l.buckets[key] = bucket
	return bucket
}
```

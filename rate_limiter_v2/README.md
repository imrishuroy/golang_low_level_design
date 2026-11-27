# Rate Limiter (LLD Interview)

A production-style in-memory rate limiter implemented in Go, based on the
[Hello Interview Rate Limiter breakdown](https://www.hellointerview.com/learn/low-level-design/problem-breakdowns/rate-limiter).

---

## What is a Rate Limiter?

A rate limiter controls how many requests a client can make to an API within a time
window. When a request comes in, the rate limiter checks if the client has exceeded
their quota. If they are under the limit, the request proceeds. If they have hit the
cap, the request is rejected with a hint about when to retry.

This protects APIs from abuse and ensures fair resource allocation across clients.

---

## Requirements

```
1. Configuration is provided at startup (loaded once).
2. Each request arrives with (clientID string, endpoint string).
3. Each endpoint has a configuration specifying:
     - Which algorithm to use (TokenBucket, SlidingWindowLog, etc.)
     - Algorithm-specific parameters (capacity, windowMs, etc.)
4. System enforces rate limits by checking clientID against the endpoint's config.
5. Return a structured result: (allowed bool, remaining int, retryAfterMs *int64).
6. If endpoint has no config, use a default limit.

Out of scope:
  - Distributed rate limiting (Redis, coordination across servers)
  - Hot-reload of config while running
  - Metrics and monitoring
```

---

## Architecture

```
                 Allow(clientID, endpoint)
                        |
                   RateLimit           <- facade, routes to the right Limiter
                   /   |   \
          Limiter  Limiter  Limiter    <- one per configured endpoint
             |
     [Token Bucket | Sliding Window Log | ...]
             |
      per-client state (bucket / timestamp log)
```

### Core Entities

| Entity | Responsibility |
|--------|---------------|
| `RateLimit` | Facade and entry point. Receives (clientID, endpoint), looks up the right Limiter, delegates. Owns the map of Limiter instances. |
| `Limiter` | Interface with one method: `Allow(key string) RateLimitResult`. Every algorithm implements this. |
| `LimiterFactory` | Reads raw config data, picks the right Limiter type, constructs it. |
| `RateLimitResult` | Immutable value object: allowed, remaining, retryAfterMs. |

### Design Patterns Used

**Factory Pattern (LimiterFactory)**
Config arrives as a heterogeneous map with an "algorithm" discriminator field. The
factory reads that field and constructs the right Limiter type. Without the factory,
this switch statement would be scattered everywhere limiters are created. To add a
new algorithm: implement `Limiter` in a new file, add one case to the factory. The
orchestrator (`RateLimit`) does not change at all.

**Strategy Pattern (Limiter interface)**
Each algorithm is a separate struct that implements the `Limiter` interface. `RateLimit`
calls `limiter.Allow(clientID)` without knowing which algorithm it is talking to. This
is the Strategy pattern: the algorithm is selected at startup and swapped in without
changing the calling code.

**Value Object (RateLimitResult)**
`RateLimitResult` is immutable. Once created it never changes. It packages three
related values together so callers cannot accidentally ignore parts of the response.
The `*int64` for `RetryAfterMs` lets us express "no retry needed" as `nil` rather
than a confusing sentinel like `-1` or `0`.

---

## Algorithms

### Token Bucket

Each client has a "bucket" that holds tokens (up to `capacity`). Each request
consumes 1 token. Tokens refill at `refillRatePerSecond`.

```
Tokens refill continuously at rate/sec
     [ . . . . . ] <- capacity = 5
       each request removes one dot
       if empty -> deny
```

**State per client:** `tokens float64`, `lastRefillTime int64`

**On-demand refill (no background goroutine):**
Refilling happens lazily only when a request arrives:
```
tokensToAdd = elapsed_ms * refillRatePerSecond / 1000
bucket.tokens = min(capacity, bucket.tokens + tokensToAdd)
```
This avoids waking goroutines for idle clients and is what production systems use.

**When denied:**
```
tokensNeeded  = 1 - bucket.tokens
retryAfterMs  = ceil(tokensNeeded * 1000 / refillRatePerSecond)
```

**Example:** capacity=10, refill=1/sec
- Client can burst 10 requests instantly.
- After that: 1 request per second steady-state.
- Burst at t=0 uses all 10 tokens. At t=500ms, 0.5 tokens have refilled.
  One more request at t=1000ms (1 full token available).

**Used by:** Stripe, AWS API Gateway. Great for bursty traffic.

---

### Sliding Window Log

For each client, we keep an exact log of request timestamps within a rolling window.

```
windowMs = 60000ms (60 seconds)
maxRequests = 5

5 requests arrive close together:
  t=50s  [X]
  t=60s  [X]
  t=70s  [X]
  t=80s  [X]
  t=90s  [X]

At t=100s a new request arrives:
  Window is [40s, 100s]. All 5 timestamps (50,60,70,80,90) fall inside it.
  len(timestamps)=5 is NOT < maxRequests=5  ->  DENIED
  oldest = t=50s, exits window at t=50+60 = t=110s
  retryAfterMs = 110s - 100s = 10 seconds

At t=111s (after oldest expires):
  Window is [51s, 111s]. t=50s is now outside it.
  After trimming: [60,70,80,90] = 4 timestamps, which is < 5  ->  ALLOWED
```

**State per client:** `timestamps []int64` (sorted oldest-first, works as a FIFO queue)

**When a request arrives:**
1. Remove timestamps older than `now - windowMs` from the front.
2. If `len(timestamps) < maxRequests`: allow, append `now`.
3. Otherwise: deny, calculate `(timestamps[0] + windowMs) - now`.

**When denied:**
```
oldest       = timestamps[0]
retryAfterMs = (oldest + windowMs) - now
```

**Trade-off vs Token Bucket:**
- Token Bucket: 2 numbers per client regardless of traffic. Allows controlled bursts. Models throughput as a continuous rate rather than counting exact requests within a window.
- Sliding Window Log: stores every timestamp in the window. Counts exact requests within a strict rolling window. Memory grows proportionally with traffic volume.

---

### Fixed Window Counter

Time is sliced into fixed, aligned windows (e.g., every 60 seconds starting at t=0s, t=60s, t=120s).
Each client gets a counter that resets to zero at each boundary.

```
windowMs = 10000ms (10 seconds), maxRequests = 3

Window 1: [0s, 10s)      Window 2: [10s, 20s)
  t=1s  ALLOWED (1/3)      t=11s ALLOWED (1/3)   <- counter resets!
  t=2s  ALLOWED (2/3)      t=12s ALLOWED (2/3)
  t=3s  ALLOWED (3/3)      t=13s ALLOWED (3/3)
  t=4s  DENIED             t=14s DENIED

Boundary effect: 3 at t=9.9s + 3 at t=10.1s = 6 requests in 0.2 seconds (2x rate)
```

**Window boundary formula:**
```
windowStart = (now_ms / windowMs) * windowMs
```
Integer division truncates, so every request in `[60000, 119999]` gets `windowStart = 60000`.

**State per client:** `count int`, `windowStart int64` -- just two numbers.

**When denied:**
```
retryAfterMs = (windowStart + windowMs) - now
```

**The boundary effect (main weakness):** Because windows hard-reset, a client can exceed
the intended rate near a boundary. If a client uses all 3 slots at t=9.9s, the window
resets at t=10s and they immediately get 3 more -- 6 requests in 0.2 seconds. This is why
Sliding Window Counter and Sliding Window Log exist.

**When to use:** When simplicity matters more than precision. Short windows reduce boundary
impact. The easiest algorithm to implement in an interview under time pressure.

---

### Sliding Window Counter

Approximates Sliding Window Log with O(1) memory per client. Instead of storing every
timestamp, it keeps two counts: how many requests landed in the previous fixed window
(`prevCount`) and the current window (`currCount`).

```
windowMs = 60000ms (60s), maxRequests = 10

Previous window: 8 requests.
Current window: 3 requests so far. We are 30 seconds in (halfway).

prevWeight = 1.0 - 30/60 = 0.5
estimate   = 8 * 0.5 + 3 = 7.0  -> ALLOWED

Intuition: the rolling [now-60s, now] window covers the right half of the
previous window (those 8 requests count at half-weight) plus all of the
current window.
```

**Weighted estimate formula:**
```
elapsedMs  = now - windowStart
prevWeight = 1.0 - (elapsedMs / windowMs)
estimate   = prevCount * prevWeight + currCount
```

**Window transition:** when the window rolls forward, `currCount` becomes `prevCount`
and `currCount` resets to 0. If multiple windows have passed without activity, `prevCount`
drops to 0 (too old to be in the rolling window).

**State per client:** `prevCount int`, `currCount int`, `windowStart int64` -- three numbers.

**When denied (retry calculation):**
When `prevCount > 0`, we solve for when the weighted estimate will drop below `maxRequests`:
```
estimate(t) = prevCount * (1 - t/windowMs) + currCount < maxRequests
t > (prevCount + currCount - maxRequests) * windowMs / prevCount
```
If that point is beyond the window end, we calculate the wait into the next window instead.

**The approximation:** this assumes requests in the previous window were uniformly
distributed. In practice, they might all cluster at the end. The error is bounded and
small for most real-world traffic patterns.

**When to use:** when you need something better than Fixed Window Counter but cannot
afford the memory of Sliding Window Log. Best balance of accuracy vs memory efficiency.
Used widely in production (e.g., Cloudflare's implementation).

---

### Leaky Bucket

Think of requests as water being poured into a bucket. The bucket has a fixed capacity.
Water leaks out at a constant rate. If the bucket is full when water arrives, it overflows
(request denied).

```
capacity = 4, leakRatePerSecond = 2 (1 unit drains every 500ms)

t=0:   Request 1 -> fullness: 0 + 1 = 1.0  ALLOWED (remaining=3)
t=0:   Request 2 -> fullness: 1 + 1 = 2.0  ALLOWED (remaining=2)
t=0:   Request 3 -> fullness: 2 + 1 = 3.0  ALLOWED (remaining=1)
t=0:   Request 4 -> fullness: 3 + 1 = 4.0  ALLOWED (remaining=0)
t=0:   Request 5 -> fullness: 4 + 1 = 5.0 > 4 -> DENIED
         leakNeeded = 4 - 4 + 1 = 1 unit
         retryAfterMs = ceil(1 * 1000 / 2) = 500ms

t=0.5: 1 unit has drained: fullness = 4 - 1 = 3.0
       Request 5 -> fullness: 3 + 1 = 4.0  ALLOWED
```

**On each request:**
1. Drain: `fullness = max(0, fullness - elapsed_ms * leakRate / 1000)`
2. If `fullness + 1 <= capacity`: allow, `fullness++`
3. Otherwise: deny, calculate retry

**State per client:** `fullness float64`, `lastLeak int64` -- two numbers.

**When denied:**
```
leakNeeded   = fullness - capacity + 1
retryAfterMs = ceil(leakNeeded * 1000 / leakRatePerSecond)
```

**Counter-based vs Queue-based Leaky Bucket:**
This implementation is counter-based: requests are either allowed immediately or denied.

The queue-based variant is fundamentally different: requests that arrive when the bucket
is full go into a queue instead of being denied. The queue drains at the fixed leak rate.
This guarantees a perfectly smooth output rate even under a sudden burst -- no request is
ever denied outright (as long as the queue is not exhausted). It requires a per-client
goroutine and channel, making it impractical for millions of clients in a single process.

**When to use:** when you need smooth, uniform throughput (e.g., a downstream service
that cannot handle even brief bursts). The counter-based variant (implemented here) is
mathematically equivalent to Token Bucket for allow/deny decisions.

---

### Algorithm Comparison

| Algorithm | Memory per client | Accuracy | Burst behavior | Main weakness |
|-----------|------------------|----------|----------------|---------------|
| Token Bucket | O(1) -- 2 numbers | High (continuous rate model) | Allows burst up to capacity | None; most practical choice |
| Sliding Window Log | O(n) -- n = requests in window | Exact | Strictly bounded | Memory grows with traffic |
| Fixed Window Counter | O(1) -- 2 numbers | Low near boundaries | Allows burst at boundary | 2x rate possible at window edge |
| Sliding Window Counter | O(1) -- 3 numbers | High (approximation) | No distinct burst | Assumes uniform previous distribution |
| Leaky Bucket (counter) | O(1) -- 2 numbers | High | Allows burst up to capacity | Cannot enforce strict constant-rate output; requires queue-based variant for that |

**TL;DR for interviews:**
- Default choice: **Token Bucket** (simple, well-understood, allows bursts, used by Stripe/AWS)
- Need exact request counting: **Sliding Window Log** (at the cost of memory)
- Need memory efficiency with good accuracy: **Sliding Window Counter** (the smart middle ground)
- Simplest possible: **Fixed Window Counter** (fastest to code, weakest accuracy)
- Need smooth output rate: **Leaky Bucket** (mention queue-based variant for full marks)

---

## Thread Safety (Extension 3)

### The Problem

Without synchronization, two goroutines could race on the same client's data:

```
Goroutine A reads  bucket.tokens = 1
Goroutine B reads  bucket.tokens = 1
Goroutine A sees tokens >= 1, decides to allow
Goroutine B sees tokens >= 1, decides to allow
Goroutine A decrements: bucket.tokens = 0
Goroutine B decrements: bucket.tokens = 0
Result: 2 requests allowed when only 1 token existed.
```

### The Solution: Two-Level Locking (Per-Key Locking)

We use two separate locks at two different levels of granularity.

**Level 1: `bucketsLock sync.RWMutex` on the Limiter struct**

Protects the BUCKETS MAP (the collection of clients). We need this because reading
or writing a Go map from multiple goroutines without synchronization causes a panic.

It is a `sync.RWMutex` (not a plain `sync.Mutex`) because:
- Reads (looking up an existing client's bucket): can be CONCURRENT. Many goroutines
  can hold `RLock` at the same time.
- Writes (creating a new bucket for a first-time client): need EXCLUSIVE access.

The common case (returning client) only acquires `RLock`, so it never blocks
other returning clients.

**Level 2: `mu sync.Mutex` on each individual Bucket**

Protects a single client's STATE (tokens and lastRefillTime / timestamps).

Once we have a pointer to a bucket, we release `bucketsLock` and lock only `bucket.mu`.
This means Client A and Client B check their limits simultaneously (different buckets,
different locks). Only two requests from the SAME client block each other.

```
                 bucketsLock (RWMutex)
                 guards the MAP
                       |
              +---------+---------+
              |                   |
         alice's bucket       bob's bucket
            bucket.mu           bucket.mu
            (Mutex)             (Mutex)
         alice requests       bob requests
         can be concurrent    can be concurrent
         with bob's           with alice's
```

### Double-Checked Locking (Why We Check Twice)

In `getOrCreateBucket` / `getOrCreateLog`, we check for the key twice:

```go
// First check: fast read path (concurrent with others).
t.bucketsLock.RLock()
bucket, exists := t.buckets[key]
t.bucketsLock.RUnlock()
if exists { return bucket }

// Second check: inside the write lock.
t.bucketsLock.Lock()
defer t.bucketsLock.Unlock()
if bucket, exists := t.buckets[key]; exists { return bucket }  // <-- double-check
// ... create bucket
```

Without the double-check, consider this race:

```
Goroutine A: RLock -> "alice" not found -> RUnlock
Goroutine B: RLock -> "alice" not found -> RUnlock
Goroutine A: Lock  -> creates alice's bucket -> Unlock
Goroutine B: Lock  -> WITHOUT double-check: overwrites alice's bucket!
                       alice's tokens reset to full capacity, state lost.
```

The double-check prevents Goroutine B from overwriting Goroutine A's fresh bucket.

### In Go: Why We Lock on the Bucket Object

We synchronize on the bucket object itself rather than keeping a separate `map[string]*sync.Mutex`.
The bucket provides a stable synchronization point: once stored in the map (behind a `sync.RWMutex`),
the bucket pointer never changes, so its embedded mutex is always reachable.

---

## Extensibility

### 1. Adding a New Algorithm

This repo already implements five algorithms: Token Bucket, Sliding Window Log, Fixed Window
Counter, Sliding Window Counter, and Leaky Bucket. To add another (e.g., a Redis-backed
distributed limiter), the pattern is:

```go
// Step 1: implement the interface in a new file
type DistributedTokenBucket struct { ... }
func (d *DistributedTokenBucket) Allow(key string) RateLimitResult { ... }

// Step 2: register in the factory -- one new case
case "DistributedTokenBucket":
    capacity   := toInt(algoConfig["capacity"])
    refillRate := toInt(algoConfig["refillRatePerSecond"])
    redisAddr  := algoConfig["redisAddr"].(string)
    return NewDistributedTokenBucket(capacity, refillRate, redisAddr)
```

`RateLimit` and all existing limiters are unchanged.

### 2. Dynamic Config Updates (Two Approaches)

**Simple: reload and replace**
Add a `ReloadConfig(configs, defaultConfig)` method to `RateLimit` that creates all
new Limiter instances and swaps the maps atomically. Simple to implement. Downside:
all per-client state (token counts, timestamp logs) is lost on reload.

**Better: atomic update with state preservation**
Add `UpdateConfig(algoConfig)` to the `Limiter` interface. Each algorithm updates
its parameters without clearing per-client state. Token Bucket can adjust capacity
and refill rate; Sliding Window Log can change `maxRequests` and `windowMs`. More
complex, but clients do not get a free pass when limits are tightened.

### 3. Memory Growth (Eviction Policy)

As more unique client IDs make requests, the `buckets` and `logs` maps grow without
bound. For a system with millions of users:

- **LRU Cache:** Add a `lastAccessTime` to each bucket/log. A background goroutine
  periodically scans and evicts entries not accessed in, say, 1 hour.
- **Fixed-capacity LRU:** Use an LRU cache with a max size. When the cache is full,
  the least-recently-used client's data is evicted. Active clients are never evicted.
- **External store with TTL:** Use Redis with TTLs. Each key expires automatically.
  Eviction logic is built into Redis.

When a client's state is evicted, their next request looks like a first-time request
(full burst capacity again). This is acceptable for inactive clients.

---

## Running

```bash
# Run the demo
go run .

# Run tests
go test ./...

# Run tests with race detector (recommended)
go test -race ./...

# Run a specific test
go test -run TestTokenBucket_BurstThenDeny -v
```

---

## Interview Tips

**Order of explanation:**
1. Confirm scope: single-process in-memory, config loaded at startup.
2. Identify entities: `RateLimit` (facade), `Limiter` (interface), `LimiterFactory`, `RateLimitResult`.
3. Explain the Factory: heterogeneous config, single switch, easy to extend.
4. Walk through one algorithm step-by-step (Token Bucket is the classic choice).
5. Mention the other algorithms and their trade-offs using the comparison table.
6. Discuss thread safety: two-level locking, double-checked locking.

**Common follow-up: "Which algorithm would you use?"**
Say: "Token Bucket by default -- it is simple, allows controlled bursts, and is used by
Stripe and AWS. If the product team needs strict request counting within an exact window,
I'd use Sliding Window Log. If memory is a concern at scale, Sliding Window Counter gives
comparable accuracy with O(1) memory. I would avoid Fixed Window Counter in production
because of the boundary effect -- but it's fine as a starting point in an interview."

**Common follow-up questions:**

"Why is `Limiter` an interface?"
Different algorithms need fundamentally different per-key state. There is no shared
state to pull into a base struct. An interface without a base struct is cleaner.

"Why a factory?"
Config arrives as a heterogeneous map. The factory centralizes the creation switch.
To add a new algorithm: add one case. Everything else stays the same.

"Why not add `getConfig` or `updateConfig` methods to `RateLimit`?"
YAGNI. The requirements say config is loaded once at startup. Adding update methods
before they are needed violates the minimum-required-interface principle.

"How would you make this thread-safe?"
Per-key locking: `sync.RWMutex` for the map, embedded `sync.Mutex` per bucket.
Different clients check their limits concurrently; only the same client serializes.

"How would you scale this to multiple servers?"
Move per-client state to Redis. Use Redis atomic operations (INCR with TTL for
Fixed Window, Lua scripts for Token Bucket) to ensure consistency across instances.
This becomes the distributed rate limiting problem.

---

## What is Expected at Each Interview Level

| Level | Expectation |
|-------|-------------|
| Junior | Build a working system. Implement the factory and one algorithm correctly. Handle the allowed/denied return type. |
| Mid | Clean separation of concerns without guidance. Justify design decisions when asked. Handle edge cases. Discuss one extension. |
| Senior | Proactive discussion of trade-offs: on-demand vs background refill, eager vs lazy instantiation, per-key locking vs global lock. Discuss distributed extension. Consider memory growth. |

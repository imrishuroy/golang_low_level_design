# Rate Limiter Whiteboard

This is what you write on the board in a 45-minute LLD interview. No running code. No imports. Pure whiteboard marks.

---

## Step 1 - Requirements (~5 min)

```
REQUIREMENTS

1. Rate-limit requests per client key (e.g., clientID or IP address).
2. Per-endpoint configuration: different endpoints may have different limits.
3. Fall back to a default limiter for endpoints with no specific rule.
4. Return: allowed/denied, remaining capacity, and retry-after hint when denied.
5. Thread-safe: concurrent requests from different clients must not block each other.
6. Pluggable algorithm: caller picks Token Bucket, Sliding Window Log, etc.

Out of scope:
- Persistence / distributed coordination across nodes
- Authentication / API key management
- Request queuing (queue-based Leaky Bucket variant)
- Metrics/observability pipeline

Say: Two extensibility signals I caught:
  1. "Different algorithms for different endpoints" -> Strategy pattern.
     The algorithm is a plug-in to the limiter, not hardcoded into the facade.
  2. "Per-endpoint config" -> Factory pattern.
     Config arrives as a map[string]any. A factory centralizes the
     switch-on-algorithm logic so the facade never touches it.
```

---

## Step 2 - Entities (~3 min)

```
FILTER TEST:
  Does it own changing state or enforce a rule? -> class
  Is it just data attached to something else?  -> field or value object

Nouns from requirements:
  Limiter          -> interface (the behavior that varies; one struct per algorithm)
  TokenBucket      -> class (per-client state: tokens + lastRefillTime)
  RateLimitResult  -> value object (Allowed, Remaining, RetryAfterMs)
  RateLimit        -> class / facade (routes by endpoint, owns map of Limiters)
  LimiterFactory   -> class (creates the right Limiter from config map)
  clientID         -> string key (not a class; just the key passed to Allow)
  endpoint         -> string key (routing discriminator in RateLimit)

Algorithm variants (all implement Limiter):
  TokenBucketLimiter          -- burst-friendly, O(1) memory
  SlidingWindowLogLimiter     -- exact, O(requests) memory
  SlidingWindowCounterLimiter -- approximate, O(1) memory
  FixedWindowCounterLimiter   -- simplest, boundary effect weakness
  LeakyBucketLimiter          -- smooth drain, mathematically = Token Bucket (counter variant)
```

**Why interface and not a base struct:**

```
Each algorithm needs completely different per-client state:
  Token Bucket:         tokens (float64), lastRefillTime (int64)         -- 2 numbers
  Sliding Window Log:   timestamps []int64                               -- O(n) slice
  Fixed Window Counter: count (int), windowStart (int64)                 -- 2 numbers
  Sliding Window Counter: prevCount, currCount, windowStart              -- 3 numbers

No shared fields => no base struct worth extracting.
An interface with no shared state keeps the contract minimal.
"An abstract base class with no fields and no shared methods is just an
 interface with extra ceremony."
```

---

## Step 3 - Relationships (~3 min)

```
+------------------+      creates      +------------------+
|  LimiterFactory  |------------------>|   Limiter        |
|  (factory)       |                   |   (interface)    |
+------------------+                   +------------------+
                                               ^
                                               | implements
                              +----------------+------------------+
                              |                |                  |
                    TokenBucket         SlidingWindowLog    FixedWindow
                    Limiter             Limiter             CounterLimiter
                    (+ 2 more)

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

Say: RateLimit only ROUTES. It has zero knowledge of how any algorithm works.
     Every algorithm only LIMITS. It has zero knowledge of endpoints.
     LimiterFactory only CREATES. The switch-on-algorithm lives here, nowhere else.

---

## Step 4 - Class Outlines (~10 min)

```
Convention: + = public    - = private
```

```
+----------------------------------------------+
| Limiter (interface)                          |
+----------------------------------------------+
|   + Allow(key string) RateLimitResult        |
+----------------------------------------------+

+----------------------------------------------+
| RateLimitResult (value object)               |
+----------------------------------------------+
|  + Allowed      bool                         |
|  + Remaining    int                          |
|  + RetryAfterMs *int64   (nil = no retry)    |
+----------------------------------------------+

+----------------------------------------------+
| RateLimit (facade)                           |
+----------------------------------------------+
|  - limiters       map[string]Limiter         |
|  - defaultLimiter Limiter                    |
+----------------------------------------------+
|  + NewRateLimit(configs, defaultConfig) *RL  |
|  + Allow(clientID, endpoint) RateLimitResult |
+----------------------------------------------+
```

Say for `limiters` (private): Map is built once at construction and never mutated
afterward. Keeping it private ensures no caller can inject or replace a limiter
mid-flight, which would cause a data race on the map.

```
+----------------------------------------------+
| TokenBucketLimiter                           |
+----------------------------------------------+
|  - capacity            int                   |
|  - refillRatePerSecond int                   |
|  - buckets             map[string]*TokenBucket|
|  - bucketsLock         sync.RWMutex          |
+----------------------------------------------+
|  + NewTokenBucketLimiter(cap, rate)          |
|  + Allow(key string) RateLimitResult         |
|  - getOrCreateBucket(key) *TokenBucket       |
+----------------------------------------------+

+----------------------------------------------+
| TokenBucket (per-client state)               |
+----------------------------------------------+
|  - mu             sync.Mutex                 |
|  - Tokens         float64                    |
|  - LastRefillTime int64  (Unix ms)           |
+----------------------------------------------+
```

Say for two-level locking:
  bucketsLock (RWMutex) guards the MAP.
    -> Many goroutines can read (RLock) simultaneously.
    -> Only one goroutine writes (Lock) when creating a new bucket.
  bucket.mu (Mutex) guards ONE BUCKET's state (Tokens, LastRefillTime).
    -> Two concurrent requests from Alice would both read tokens=1, both allow,
       both decrement. We'd serve 2 requests when only 1 token existed.
  KEY INSIGHT: once you have a pointer to a bucket, you release bucketsLock
  and lock only bucket.mu. Client A and Client B proceed in parallel.
  Only requests from the SAME client block each other.

```
+----------------------------------------------+
| LimiterFactory                               |
+----------------------------------------------+
|  + Create(config map[string]any) Limiter     |
+----------------------------------------------+
  switch config["algorithm"]:
    "TokenBucket"           -> NewTokenBucketLimiter(capacity, refillRate)
    "SlidingWindowLog"      -> NewSlidingWindowLogLimiter(maxReq, windowMs)
    "FixedWindowCounter"    -> NewFixedWindowCounterLimiter(maxReq, windowMs)
    "SlidingWindowCounter"  -> NewSlidingWindowCounterLimiter(maxReq, windowMs)
    "LeakyBucket"           -> NewLeakyBucketLimiter(capacity, leakRate)
    default                 -> panic("unknown algorithm: ...")
```

Say for the panic on unknown algorithm: Silently returning a no-op limiter
would be worse. All requests would pass through without any limiting applied.
Fail fast with a clear error so the misconfiguration is caught at startup.

---

## Step 5 - Pseudocode (~10 min)

### Token Bucket: Allow

```
func Allow(key):
    bucket = getOrCreateBucket(key)
    lock bucket.mu

    // Step 1: Refill based on elapsed time since last request.
    now        = currentTimeMs()
    elapsed    = now - bucket.LastRefillTime
    tokensToAdd = elapsed * refillRatePerSecond / 1000
    bucket.Tokens = min(capacity, bucket.Tokens + tokensToAdd)
    bucket.LastRefillTime = now   // reset clock regardless of allow/deny

    // Step 2: Consume one token if available.
    if bucket.Tokens >= 1:
        bucket.Tokens -= 1
        return allowed(floor(bucket.Tokens))

    // Step 3: Denied. Tell client when 1 full token accumulates.
    tokensNeeded  = 1 - bucket.Tokens
    retryAfterMs  = ceil(tokensNeeded * 1000 / refillRatePerSecond)
    return denied(retryAfterMs)
```

Say: The refill happens on-demand (not on a timer). We calculate how many
tokens accumulated since the last request, add them, then cap at capacity.
This avoids waking goroutines for idle clients — production systems work this way.

Say: We update LastRefillTime before the allow/deny check. If we only updated
it on success, an idle client would accumulate phantom tokens between denied
calls, allowing them to burst more than capacity. Resetting the clock on every
call keeps the math correct.

### getOrCreateBucket (double-checked locking)

```
func getOrCreateBucket(key):
    bucketsLock.RLock()
    bucket, exists = buckets[key]
    bucketsLock.RUnlock()
    if exists: return bucket

    // Bucket not found. Need write lock to create it.
    bucketsLock.Lock()
    defer bucketsLock.Unlock()

    // Double-check: another goroutine may have created it between our
    // RUnlock and our Lock acquisition.
    if bucket, exists = buckets[key]: return bucket

    bucket = TokenBucket{Tokens: capacity, LastRefillTime: now}
    buckets[key] = bucket
    return bucket
```

Say: The double-check prevents two goroutines from both deciding the bucket
doesn't exist, both acquiring the write lock, and the second one overwriting
the first's newly created bucket — resetting the token count mid-flight.

### RateLimit: Allow (facade routing)

```
func Allow(clientID, endpoint):
    limiter = limiters[endpoint]
    if limiter == nil:
        limiter = defaultLimiter
    return limiter.Allow(clientID)
```

---

## Step 6 - Verification Trace (~3 min)

Token Bucket: capacity=3, refillRatePerSecond=1 (1 token/sec = 1ms/token).

```
t=0:    Alice: bucket created, Tokens=3.
        Allow("alice") -> elapsed=0, tokensToAdd=0, Tokens=3. 3>=1 -> ALLOW. Tokens=2. Remaining=2.
t=100ms Alice: elapsed=100ms, tokensToAdd=0.1, Tokens=min(3, 2+0.1)=2.1.
        2.1>=1 -> ALLOW. Tokens=1.1. Remaining=1.
t=200ms Alice: elapsed=100ms, tokensToAdd=0.1, Tokens=min(3, 1.1+0.1)=1.2.
        1.2>=1 -> ALLOW. Tokens=0.2. Remaining=0.
t=300ms Alice: elapsed=100ms, tokensToAdd=0.1, Tokens=min(3, 0.2+0.1)=0.3.
        0.3 < 1 -> DENY.
        tokensNeeded=0.7, retryAfterMs=ceil(0.7*1000/1)=700ms.
t=1000ms Alice: elapsed=700ms, tokensToAdd=0.7, Tokens=min(3, 0.3+0.7)=1.0.
        1.0>=1 -> ALLOW. Tokens=0. Remaining=0.

Bob is not affected. Bob's bucket has never been touched -> Tokens=3 when first accessed.
Facade check: Allow("alice", "/api/search") -> finds "/api/search" limiter -> delegates.
              Allow("bob", "/unknown") -> no specific limiter -> defaultLimiter.Allow("bob").
```

---

## Step 7 - Extensibility (~5 min)

| Follow-up | What changes | What stays the same |
|-----------|-------------|---------------------|
| New algorithm (e.g., Leaky Bucket) | Add one file + one case in LimiterFactory.Create | All existing Limiters, RateLimit, tests |
| Different limit per user tier | Inject a Limiter-per-tier at construction time | All Limiter implementations |
| Distributed rate limiting (Redis) | Replace in-memory Limiter with Redis-backed impl | Limiter interface, RateLimit, factory |
| Per-IP instead of per-clientID | Pass IP as the key string to Allow | Nothing in the core |
| Quota reset on billing cycle | Add Reset(key) to the interface; each impl clears its state | Caller doesn't care which algorithm |
| Sliding Window Log -> Log memory growth | Swap algorithm in config to SlidingWindowCounter | Caller, RateLimit, factory untouched |

---

## Whiteboard Summary

What is physically on the board when time is called:

```
LEFT COLUMN                CENTER                      RIGHT COLUMN
-----------                ------                      ------------
REQUIREMENTS               RELATIONSHIPS               PSEUDOCODE (Token Bucket)
1. Per-client limiting                                 getOrCreateBucket:
2. Per-endpoint config     RateLimit -----> Limiter(i)  RLock -> check
3. Default fallback          | facade         ^          RUnlock
4. Allowed/Remaining/Retry   |          implements       Lock -> double-check
5. Thread-safe               v               |           create if missing
6. Pluggable algo         Limiter    TB | SWL | FWC      Unlock

                                                       Allow(key):
Out of scope:              LimiterFactory               refill tokens
- persistence               switch "algorithm"          if tokens>=1: allow, decrement
- auth                      -> new*Limiter(...)         else: deny, retryAfterMs

ENTITIES                                              TWO-LEVEL LOCKING
Limiter     -> interface   ALGO LANDSCAPE             bucketsLock: guards the MAP
RateLimitResult -> value   Token Bucket: burst OK       (RWMutex, shared reads)
RateLimit   -> facade        O(1) mem, continuous      bucket.mu: guards ONE client
LimiterFactory -> factory  Sliding Window Log:           (Mutex, exclusive)
TokenBucket -> per-client    exact, O(n) mem           Per-client isolation:
  -Tokens, -LastRefill     Fixed Window Counter:         A and B proceed in parallel
                             simple, boundary effect     only same-client blocks
```

---

## Phrases to have ready

| Moment | What to say |
|--------|-------------|
| Before picking an algorithm | "What matters most: simplicity, burst tolerance, or exact precision? Token Bucket is burst-friendly and O(1) memory — it's what I'll implement. I can discuss the trade-offs of the others." |
| Explaining the Limiter interface | "Each algorithm needs completely different per-client state, so there's no shared state worth pulling into a base struct. An interface keeps the contract clean without forcing artificial commonality." |
| Explaining two locks | "bucketsLock protects the map — a Go map concurrent write without synchronization panics. bucket.mu protects one client's state — without it, two goroutines for the same client could both read tokens=1, both allow, and both decrement, serving two requests on one token." |
| On the double-check | "Between releasing RLock and acquiring Lock, another goroutine might have created the same bucket. Without a double-check, Goroutine B overwrites Goroutine A's fresh bucket and resets the token count." |
| Why LastRefillTime resets on every call | "If we only reset it on success, a client making rapid denied calls wouldn't advance the clock. The refill math would over-count accumulated tokens on the next allowed request." |
| When asked 'what about distributed rate limiting?' | "In-memory state lives per-node. For distributed: replace each in-memory Limiter with a Redis-backed implementation. The Limiter interface and RateLimit facade are unchanged — only the implementation swaps." |
| Why panic on unknown algorithm | "Silently returning a no-op Limiter would let all requests through unchecked. A panic at startup surfaces the misconfiguration immediately, before serving any real traffic." |
| When time runs out | "I've implemented Token Bucket with two-level locking and the RateLimit facade. The other algorithms follow the same pattern: same two locks, same getOrCreate structure, only the allow/deny logic differs." |

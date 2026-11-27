# Rate Limiter - Whiteboard Session

This document shows exactly what lands on the board during a 45-minute LLD interview.
No running code. No Go syntax. Pure whiteboard marks - boxes, arrows, pseudocode - plus
the one or two sentences to say out loud at each step.

Use `RATE_LIMITER_LLD.md` for the full explanation of *why* each decision was made.
Use this doc to practice the *what* and *how fast*.

---

## Step 1 - Requirements (~5 min)

Write these verbatim. Mark out-of-scope explicitly - it signals discipline.

```
Requirements:
1. Allow(clientID string) → bool: true if within limit, false if denied.
2. clientID is an opaque string; empty clientID is always denied.
3. Support at least three algorithms: Token Bucket, Sliding Window Log, Fixed Window Counter.
4. Algorithms are interchangeable at runtime via SetStrategy.
5. The rate limit rule (MaxRequests, Window) is updatable at runtime via UpdateRule.
6. All public methods are safe for concurrent use.
7. Constructor validates inputs; returns a descriptive error on invalid configuration.

Out of scope:
- Persistent storage
- Distributed rate limiting (multiple nodes)
- HTTP middleware wiring
- Retry-after delay calculation
- Per-client custom rules (mention as extension)
```

**Say:** "My clarifying questions: What identifies a client - IP, API key, user ID? Can the
algorithm be swapped at runtime? Will multiple goroutines call Allow simultaneously?
Can the limit change mid-flight without a restart? Each answer changes the design."

---

## Step 2 - Entities (~3 min)

Scan requirements for meaningful nouns. Apply the filter test.

```
Filter test:
  Does it own changing state or enforce a rule? → class
  Is it just data attached to something else?   → field on that class

Nouns:
  rate limiter → class  (RateLimiter - orchestrator: rule + algorithm swap)
  rule         → struct (Rule - value object: MaxRequests, Window. Validates itself.)
  algorithm    → interface (Strategy - the main extensibility point)
  token bucket → class  (TokenBucket - Strategy implementation: burst-aware)
  sliding log  → class  (SlidingWindowLog - Strategy implementation: most accurate)
  fixed window → class  (FixedWindowCounter - Strategy implementation: cheapest)
  client state → NOT a class (private struct inside each Strategy)

Design pattern trigger:
  "Support multiple interchangeable algorithms" → Strategy Pattern
```

**Key insight - Strategy is the pivot:**
"Without a Strategy interface, every new algorithm adds an if/else branch inside
RateLimiter.Allow. The switch grows indefinitely, and fixing a bug in one branch
risks breaking the others. With Strategy, adding LeakyBucket is a new file. RateLimiter
never changes. That is the Open/Closed Principle."

---

## Step 3 - Relationships (~3 min)

```
Caller
  │
  ▼
┌─────────────────────────────────────────────────┐
│                   RateLimiter                   │
│  rule: Rule,  strategy: Strategy,  mu: RWMutex  │
└──────┬──────────────────────────────────────────┘
       │ delegates Allow to
       ▼
  ┌────────────────┐    «interface»
  │    Strategy    │◄────────────────────────────────────┐
  └────────────────┘                                     │
         ▲                                               │
         │ implements                                    │
   ┌─────┴──────────────────────────────────────┐        │
   │             │                              │        │
┌──────────┐ ┌───────────────────┐ ┌──────────────────┐ │
│ Token    │ │ SlidingWindowLog  │ │ FixedWindow      │ │
│ Bucket   │ │                   │ │ Counter          │ │
│ per-client│ │ per-client        │ │ per-client       │ │
│ bucket   │ │ timestamp log     │ │ counter          │ │
└──────────┘ └───────────────────┘ └──────────────────┘ │
                                                         │
Extension: RedisStrategy ──────────────────────────────► ┘
           (distributed - new file, nothing else changes)

Two-level locking:
  RateLimiter.mu (RWMutex) → guards rule and strategy swaps only
  Strategy.mu (Mutex)      → guards per-client state inside each algorithm
```

**Algorithm trade-off table (draw this):**

```
Algorithm          | Accuracy    | Memory (per client) | Known trade-off
───────────────────|─────────────|─────────────────────|─────────────────
Token Bucket       | Good        | O(1)                | Burst allowed up to MaxRequests
Sliding Window Log | Exact       | O(MaxRequests)      | Memory per active client
Fixed Window       | Approximate | O(1)                | Boundary artifact (2× burst)
```

**Say:** "Fixed window boundary artifact: a client can send MaxRequests at the end
of one window and MaxRequests at the start of the next - 2× effective rate.
The other two algorithms eliminate this but cost more in memory or complexity."

---

## Step 4 - Class Outlines (~10 min)

```
┌──────────────────────────────────────────────────────────┐
│ RateLimiter  (orchestrator)                              │
│ ─────────────────────────────────────────────────────── │
│ State:                                                   │
│   rule     → Rule      (active limit configuration)      │
│   strategy → Strategy  (active algorithm - interface)    │
│   mu       → RWMutex   (guards rule + strategy swaps)    │
│ ─────────────────────────────────────────────────────── │
│ Behavior:                                                │
│   NewRateLimiter(rule, strategy) → (*RateLimiter, error)  │
│   Allow(clientID) → bool                                 │
│   SetStrategy(strategy) → error                          │
│   UpdateRule(rule) → error                               │
└──────────────────────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────┐
│ Rule  (value object - configuration only)                │
│ ─────────────────────────────────────────────────────── │
│ State:                                                   │
│   MaxRequests → int            (must be > 0)             │
│   Window      → Duration       (must be > 0)             │
│ ─────────────────────────────────────────────────────── │
│ Behavior:                                                │
│   validate() → error   (unexported; called by RateLimiter)│
└──────────────────────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────┐
│ «interface» Strategy  (the extensibility point)          │
│ ─────────────────────────────────────────────────────── │
│   Allow(clientID, rule, now) → bool                      │
└──────────────────────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────┐
│ TokenBucket  (burst-aware)                               │
│ ─────────────────────────────────────────────────────── │
│ State:                                                   │
│   states → map[clientID → *{tokens: float, lastRefill: Time}]│
│   mu     → Mutex                                         │
│   NOTE: map values are POINTERS (*tokenBucketState).     │
│         Value types would copy on lookup - mutations     │
│         would not persist back to the map.               │
│ ─────────────────────────────────────────────────────── │
│ Behavior:                                                │
│   NewTokenBucket() → *TokenBucket                        │
│   Allow(clientID, rule, now) → bool                      │
└──────────────────────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────┐
│ SlidingWindowLog  (most accurate)                        │
│ ─────────────────────────────────────────────────────── │
│ State:                                                   │
│   logs → map[clientID → []Time]                          │
│   mu   → Mutex                                           │
│ ─────────────────────────────────────────────────────── │
│ Behavior:                                                │
│   NewSlidingWindowLog() → *SlidingWindowLog               │
│   Allow(clientID, rule, now) → bool                      │
└──────────────────────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────┐
│ FixedWindowCounter  (simplest - O(1) state)              │
│ ─────────────────────────────────────────────────────── │
│ State:                                                   │
│   states → map[clientID → *{count: int, windowStart: Time}]│
│   mu     → Mutex                                         │
│   NOTE: map values are POINTERS (*fixedWindowState).     │
│         Same reason as TokenBucket - mutations via       │
│         state.count++ only persist through a pointer.    │
│ ─────────────────────────────────────────────────────── │
│ Behavior:                                                │
│   NewFixedWindowCounter() → *FixedWindowCounter          │
│   Allow(clientID, rule, now) → bool                      │
└──────────────────────────────────────────────────────────┘
```

---

## Step 5 - Pseudocode (~10 min)

Implement 3 key methods. Write in plain pseudocode - no types, no imports.
Happy path first, then edge cases.

### RateLimiter.Allow

```
Allow(clientID):
    // Empty clientID is always denied - no identity, nothing to track.
    // Silently allowing it would let any caller bypass the limiter.
    if clientID == "":
        return false

    // Copy strategy and rule under RLock, then release BEFORE calling Allow.
    // Why release first: if we held RLock during the strategy call,
    // a concurrent SetStrategy (write lock) would block for the entire
    // duration of the per-client lock inside the strategy. Releasing first
    // means SetStrategy is never blocked by in-flight Allow calls.
    RLock mu
    strategy = self.strategy
    rule     = self.rule
    RUnlock mu

    return strategy.Allow(clientID, rule, timeNow())

Edge cases:
  - Empty clientID    → denied before any lock
  - Strategy nil      → cannot happen: constructor + SetStrategy both validate
  - Concurrent swap   → safe: local copy of strategy used; old strategy
                        completes normally even after swap
```

---

### TokenBucket.Allow

```
Allow(clientID, rule, now):
    Lock

    state = states[clientID]
    if state does not exist:
        // New client starts with MaxRequests-1 tokens (full bucket minus this request).
        // Why MaxRequests-1 not MaxRequests: the first request consumes one token
        // before returning true. Storing MaxRequests-1 avoids a separate consume step.
        states[clientID] = {tokens: MaxRequests-1, lastRefill: now}
        Unlock
        return true

    // Refill - only if time has moved forward.
    // Guard elapsed > 0 (not >= 0) to protect against clock skew:
    // a backward NTP correction would make elapsed negative,
    // draining tokens and setting lastRefill to an earlier time.
    refillRate = MaxRequests / Window.seconds()
    elapsed = (now - state.lastRefill).seconds()
    if elapsed > 0:
        state.tokens += elapsed * refillRate
        if state.tokens > MaxRequests:
            state.tokens = MaxRequests     // cap - excess tokens are discarded
        state.lastRefill = now

    if state.tokens < 1:
        Unlock
        return false

    state.tokens--
    Unlock
    return true

Edge cases:
  - Clock skew (now < lastRefill) → elapsed < 0: guard (elapsed > 0) rejects it, tokens unchanged
  - Same instant (now == lastRefill) → elapsed == 0: also skipped; 0 tokens would be added anyway
  - Long idle period               → tokens would exceed MaxRequests without the cap
  - MaxRequests=1                  → bucket empties immediately; next request must
                                     wait an entire Window for 1 token to accumulate
```

---

### SlidingWindowLog.Allow

```
Allow(clientID, rule, now):
    Lock
    cutoff = now - Window

    // Full scan (not prefix skip) for two reasons:
    // 1. NTP clock corrections can insert an out-of-order timestamp at the end,
    //    so the slice is not guaranteed to be monotonically increasing.
    // 2. A prefix skip (timestamps[start:]) creates a sub-slice that keeps
    //    the original backing array alive in memory - a GC alias.
    timestamps = logs[clientID]
    valid = []
    for each t in timestamps:
        if t > cutoff:
            valid.append(t)

    if len(valid) >= MaxRequests:
        logs[clientID] = valid   // store pruned slice to reclaim old memory
        Unlock
        return false

    logs[clientID] = append(valid, now)
    Unlock
    return true

Edge cases:
  - All old timestamps  → valid is empty; request always allowed
  - MaxRequests=1       → at most one timestamp kept; each request must wait Window
  - Clock skew          → out-of-order timestamp stays in valid if still > cutoff;
                          full scan handles it correctly unlike prefix skip
```

---

### FixedWindowCounter.Allow (bonus - if time allows)

```
Allow(clientID, rule, now):
    Lock

    state = states[clientID]
    if state does not exist:
        states[clientID] = {count: 1, windowStart: now}
        Unlock
        return true

    if (now - state.windowStart) >= Window:
        // Advance windowStart by the number of complete elapsed windows -
        // NOT reset to now. Resetting to now lets a slow attacker perpetually
        // push the boundary forward (one request per expiry keeps window fresh).
        n = floor((now - state.windowStart) / Window)
        state.windowStart += n * Window
        state.count = 1
        Unlock
        return true

    if state.count >= MaxRequests:
        Unlock
        return false

    state.count++
    Unlock
    return true

Edge cases:
  - First request ever     → no state; falls into the new-state branch
  - Exactly at boundary    → (now - windowStart) == Window: resets correctly
  - Slow attacker pushing  → windowStart advances by n windows (not reset to now)
```

---

## Step 6 - Verification Trace (~3 min)

Setup: TokenBucket, Rule{MaxRequests:3, Window:1s}, client "alice", 4 rapid requests then 1 at t=500ms.

```
State notation: tokens=T, lastRefill=R

t=0ms, Request 1:
  No state for "alice".
  → initialize {tokens: 2 (3-1), lastRefill: 0ms}. Return true.
  State: T=2, R=0ms.

t=0ms, Request 2 (clock frozen):
  elapsed = 0 → no refill (guard: elapsed > 0 not met).
  tokens=2 ≥ 1 → tokens--=1. Return true.
  State: T=1, R=0ms.

t=0ms, Request 3:
  elapsed = 0 → no refill.
  tokens=1 ≥ 1 → tokens--=0. Return true.
  State: T=0, R=0ms.

t=0ms, Request 4:
  elapsed = 0 → no refill.
  tokens=0 < 1 → Return false.
  State: T=0, R=0ms.  ← DENIED

t=500ms, Request 5:
  elapsed = 0.5s > 0 → refill.
  refillRate = 3/1 = 3 tokens/s.
  tokens += 0.5 * 3 = 1.5 → tokens=1.5. lastRefill=500ms.
  tokens=1.5 ≥ 1 → tokens--=0.5. Return true.
  State: T=0.5, R=500ms.

Final state: alice → tokens=0.5, lastRefill=500ms.
Next allow: need 0.5 more tokens → after another 0.5/3 ≈ 167ms.
```

**Check:** "New client starts with MaxRequests-1 tokens. ✓
Frozen clock contributes zero refill. ✓
Partial refill restores fractional tokens. ✓
Floor check (tokens < 1) gates correctly. ✓
Request 4 denied: bucket empty at t=0. ✓"

---

## Step 7 - Extensibility (~5 min)

| Follow-up | What changes | What stays the same |
|---|---|---|
| Add Leaky Bucket algorithm | New file implementing `Strategy.Allow`. Leaky bucket drains at a fixed rate, smoothing bursts. | RateLimiter, Rule, all existing strategies unchanged. |
| Per-client custom limits | Replace `Rule` in RateLimiter with `RuleResolver interface { Resolve(clientID) Rule }`. GlobalRuleResolver returns same rule for all. | Strategy interface unchanged - it already receives a Rule per call. |
| Distributed rate limiting | New `RedisStrategy` implementing `Strategy`. Calls Redis INCR/EXPIRE (fixed window) or Lua script (sliding window). | RateLimiter unchanged - it only calls `strategy.Allow`. |
| Fire a callback on rate limit | Add `LimitObserver interface { OnLimitExceeded(clientID, rule) }` to RateLimiter. After `strategy.Allow` returns false, copy observer list under RLock, release, then notify (copy-before-notify prevents deadlock). | Strategy implementations unchanged. |
| Sliding window counter (hybrid) | New file. Weights previous window's count by overlap fraction. O(1) state like fixed window, near-sliding accuracy. | Nothing else changes. |
| Rate limit by multiple dimensions | Compose compound key at call site: `Allow("user:alice|endpoint:/search")`. Or wrap in MultiDimensionLimiter holding one RateLimiter per dimension. | Underlying RateLimiter and strategies unchanged. |

---

## Step 8 - Interviewer Follow-up Questions

| Follow-up | Expected discussion |
|---|---|
| What if we need per-client custom limits? | Replace `Rule` with `RuleResolver interface { Resolve(clientID) Rule }`. `GlobalRuleResolver` returns the same rule for all. `MapRuleResolver` looks up per-client overrides. Strategy interface already receives a `Rule` per call - no strategy changes needed. |
| What if we need a leaky bucket algorithm? | New file implementing `Strategy.Allow`. Leaky bucket drains at a fixed rate regardless of timing, smoothing bursts. `RateLimiter` and `Rule` unchanged - OCP. |
| What if we need distributed rate limiting? | New `RedisStrategy` implementing `Strategy`. Uses `INCR`/`EXPIRE` (fixed window) or a Lua script (sliding window) on Redis. `RateLimiter` unchanged - it only calls `strategy.Allow`. Local strategies remain for single-node deploys. |
| What if the algorithm must switch at runtime without resetting client state? | Per-client state lives in the Strategy; swapping strategies does discard per-client state (by design). To preserve state: serialize it out of the old strategy and seed the new one - `Strategy` interface would gain `Dump()` and `Load()` methods. |
| What if we need to fire a callback when a client is rate-limited? | `LimitObserver interface { OnLimitExceeded(clientID, rule) }`. After `strategy.Allow` returns false, copy observer list under RLock, release, then notify (copy-before-notify prevents deadlock). Strategies unchanged. |
| What if we need to rate limit by multiple dimensions (user AND endpoint)? | Compose a compound key at the call site: `Allow("user:alice|endpoint:/search")`. Or wrap in a `MultiDimensionLimiter` holding one `RateLimiter` per dimension - returns false if any dimension denies. |
| What if millions of requests arrive per second? | Current bottleneck: all clients in one Strategy share one `sync.Mutex` - serialized. Fix: shard per-client state across N mutexes by `hash(clientID) % N`. Reduces contention N-fold with no interface change. |
| What if Redis goes down in the distributed case? | Fallback to a local in-process strategy (circuit breaker pattern). The `Strategy` interface makes it trivial: swap to `TokenBucket` on Redis failure, back to `RedisStrategy` on recovery. |

---

## Step 9 - The Most Important Extension: Concurrency

The design already has two levels of locking. Understand both when they're acquired and why.

```
// Level 1: RateLimiter guards rule and strategy swaps - brief, low-contention
type RateLimiter struct {
    mu       sync.RWMutex
    rule     Rule
    strategy Strategy
}

// Level 2: each Strategy guards per-client state - longer-held but separate
type TokenBucket struct {
    mu     sync.Mutex
    states map[string]*tokenBucketState
}
```

- **`Allow`:** `RLock` to copy rule+strategy → release → call `strategy.Allow`. Releasing before the strategy call means a concurrent `SetStrategy` is never blocked for the full duration of a per-client lock acquisition.
- **`SetStrategy` / `UpdateRule`:** `Lock` - brief swap, no per-client state involved.
- **Each strategy's Mutex:** serializes all clients through one mutex - a known scalability limit for high-throughput APIs.

**Scaling beyond one mutex - shard by client:**

```
// Sharded TokenBucket: N mutexes, reduces contention N-fold
type ShardedTokenBucket struct {
    shards [N]struct {
        mu     sync.Mutex
        states map[string]*tokenBucketState
    }
}

Allow(clientID, rule, now):
    shard = hash(clientID) % N
    shards[shard].mu.Lock()
    // ... same TokenBucket logic ...
    shards[shard].mu.Unlock()
```

- With N=64 shards, up to 64 clients can be served in parallel (assuming uniform hash distribution; collisions serialize within a shard).
- `Strategy` interface is unchanged - `ShardedTokenBucket` just implements `Allow`.
- Downside: `Dump()`/`Load()` for state migration becomes N map merges instead of one.

---

## Whiteboard Summary (what's on the board when time is called)

```
  REQUIREMENTS           ENTITIES + RELATIONSHIPS        CLASS OUTLINES
  ─────────────          ──────────────────────────      ─────────────────
  1-7 bullet list        RateLimiter → Rule              State + Behavior per class
  Out-of-scope list      RateLimiter → Strategy          Two-level lock called out
                         3 concrete Strategies           Algorithm trade-off table

  PSEUDOCODE                     VERIFICATION TRACE
  ─────────────                  ──────────────────
  RateLimiter.Allow              5 requests against TokenBucket
    (copy-then-release RLock)    Frozen clock: 3 through, 1 denied
  TokenBucket.Allow              Clock advance: partial refill, allowed
    (elapsed>0 guard, cap)       Token floor check demonstrated
  SlidingWindowLog.Allow
    (full scan rationale)
  FixedWindowCounter.Allow
    (advance windowStart, not reset)
```

---

## Phrases to have ready

| Moment | What to say |
|---|---|
| Before drawing entities | "Four meaningful entities: RateLimiter (orchestrator), Rule (configuration), Strategy (interface - the pivot), and three concrete algorithms." |
| Introducing Strategy interface | "The trigger was 'support multiple interchangeable algorithms.' Without Strategy, each new algorithm adds an if/else to RateLimiter.Allow indefinitely. With Strategy, adding LeakyBucket is a new file. RateLimiter is closed to modification - OCP." |
| Explaining two-level locking | "Two separate mutexes: RateLimiter's RWMutex guards rule and strategy swaps - brief, low-contention operations. Each Strategy's Mutex guards per-client state inside the algorithm - longer-held but separate from the outer lock." |
| Releasing RLock before strategy call | "I copy strategy and rule under RLock, then release before calling Allow. If I held RLock during the strategy call, a concurrent SetStrategy would block for the entire duration of the per-client lock inside the strategy. Releasing first means SetStrategy is never blocked by in-flight Allow calls." |
| Explaining full scan in SlidingWindowLog | "I do a full scan rather than a prefix skip for two reasons: NTP corrections can insert out-of-order timestamps, so the slice isn't guaranteed to be sorted; and a sub-slice alias keeps the old backing array alive in memory, which is a subtle GC leak." |
| FixedWindow windowStart advance | "I advance windowStart by the number of complete windows elapsed, not reset to now. Resetting to now lets a slow attacker keep the window fresh forever by making exactly one request per expiry." |
| Describing algorithm trade-offs | "Token bucket allows burst - good for user-facing APIs. Sliding window log is exact - good for billing or compliance. Fixed window is cheapest - good for coarse traffic shaping where the boundary artifact is acceptable." |
| When time runs out | "I haven't implemented SetStrategy or UpdateRule. SetStrategy validates nil and write-locks before swapping. UpdateRule validates the Rule then write-locks. Both are under a minute to write." |

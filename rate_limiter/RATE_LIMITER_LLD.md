# Rate Limiter -- Low Level Design

## Understanding the Problem

Design a rate limiter that controls how many requests a client (identified by an API key, user ID, or IP address) can make within a rolling time window. When a client exceeds its limit the system rejects the request immediately. The system must support multiple interchangeable rate limiting algorithms and must be safe to use from concurrent goroutines.

The core design challenge is threefold. First, different algorithms offer different accuracy and memory trade-offs: a fixed window counter is O(1) per client but has a known boundary artifact; a sliding window log is perfectly accurate but stores a timestamp per request; a token bucket allows controlled bursting. No single algorithm is best for every use case, so the design must make it easy to swap algorithms without changing the orchestrator. Second, in a real API gateway every incoming HTTP request arrives on its own goroutine, so per-client state must be guarded against concurrent reads and writes. Third, rate limits must be updatable at runtime (the product team tightens limits mid-deployment without a restart), so the design cannot bake rule values into algorithm state.

---

## Requirements

### Clarifying Questions

**You:** "What is the core operation the system needs to support? Is it just 'is this request allowed?' or does it also need to return a retry-after time?"

**Interviewer:** "Just a boolean: allowed or denied. Retry-after is a nice-to-have but out of scope for now."

**You:** "What identifies a client? An IP address, an API key, a user ID?"

**Interviewer:** "Treat it as an opaque string -- could be any of those. The caller supplies the identifier; the limiter does not parse it."

**You:** "Should the system support one fixed algorithm, or should it be possible to swap algorithms?"

**Interviewer:** "We want to be able to try different algorithms without touching the core logic. Support at least token bucket and sliding window log."

**You:** "Will multiple goroutines call Allow on the same limiter simultaneously?"

**Interviewer:** "Yes. The limiter lives as a singleton in an API gateway handling thousands of requests per second."

**You:** "Can the rate limit be changed at runtime, or is it fixed at startup?"

**Interviewer:** "It needs to be updatable at runtime. The ops team dials it without restarting the service."

**You:** "Should the system support per-client custom limits, or is there one global limit?"

**Interviewer:** "One global limit for now. Per-client overrides are a future extension."

**You:** "What is explicitly out of scope?"

**Interviewer:** "Persistent storage, distributed rate limiting across multiple nodes, HTTP middleware wiring, and retry-after headers."

### Final Requirements

```
Requirements:
1. Allow(clientID string) bool: returns true if the request is within the limit, false otherwise.
2. The client identifier is an opaque string supplied by the caller.
3. An empty client identifier is always denied.
4. Support at least three algorithms: Token Bucket, Sliding Window Log, Fixed Window Counter.
5. Algorithms are interchangeable at runtime via SetStrategy.
6. The rate limit rule (MaxRequests, Window) is updatable at runtime via UpdateRule.
7. All public methods are safe to call from multiple goroutines simultaneously.
8. Constructor validates inputs and returns a descriptive error on invalid configuration.

Out of scope:
- Persistent storage of request history
- Distributed rate limiting (multiple nodes sharing state)
- HTTP middleware integration
- Retry-after delay calculation
- Per-client custom rules
```

---

## Core Entities and Relationships

| Entity | Responsibility |
|---|---|
| `RateLimiter` | Orchestrator. Owns the rule and the current algorithm. Delegates per-client decisions to the Strategy. |
| `Rule` | Configuration value: MaxRequests allowed per Window duration. Validates itself. |
| `Strategy` | Interface. Each concrete implementation tracks per-client state and answers Allow. |
| `TokenBucket` | Strategy. Allows burst. Refills tokens over time at a fixed rate. |
| `SlidingWindowLog` | Strategy. Most accurate. Stores a timestamp per request; prunes old ones. |
| `FixedWindowCounter` | Strategy. Cheapest. Resets a counter at the start of each fixed window. |

```
Caller
  |
  v
RateLimiter  ---owns---> Rule (MaxRequests, Window)
  |
  |--delegates Allow to--> Strategy (interface)
                               |
                     +---------+-----------+
                     |         |           |
               TokenBucket  SlidingWindowLog  FixedWindowCounter
               (per-client  (per-client      (per-client
                bucket)      timestamp log)   counter)
```

The main extensibility point is `Strategy`. Adding a new algorithm (leaky bucket, sliding window counter) requires only a new file implementing `Strategy.Allow`. `RateLimiter` and `Rule` do not change.

---

## Class Design

### RateLimiter

RateLimiter is the only entry point for callers. It knows the current rule and the current algorithm, and it coordinates concurrent access to both. It deliberately does not know how any algorithm tracks state internally; that knowledge belongs in the algorithm's own struct.

| Field | Type | Purpose |
|---|---|---|
| `rule` | `Rule` | The active rate limit configuration |
| `strategy` | `Strategy` | The active algorithm |
| `mu` | `sync.RWMutex` | Guards swaps of rule and strategy; each Strategy has its own lock for per-client state |

| Requirement | Method |
|---|---|
| Check a request | `Allow(clientID string) bool` |
| Swap algorithm at runtime | `SetStrategy(strategy Strategy) error` |
| Update rule at runtime | `UpdateRule(rule Rule) error` |

```
class RateLimiter:
    - rule: Rule
    - strategy: Strategy
    - mu: RWMutex

    + NewRateLimiter(rule, strategy) (RateLimiter, error)
    + Allow(clientID) bool
    + SetStrategy(strategy) error
    + UpdateRule(rule) error
```

### Rule

Rule is a plain value struct. It knows how to validate itself, but it deliberately does not know which algorithm it configures or how the limiter uses it.

| Field | Type | Purpose |
|---|---|---|
| `MaxRequests` | `int` | Maximum requests allowed in Window |
| `Window` | `time.Duration` | The rolling time window |

| Requirement | Method |
|---|---|
| Self-validate | `validate() error` (unexported) |

### Strategy (interface -- the main extensibility point)

**The Strategy pattern** applied here:

The BAD alternative (without Strategy):

```
// Every new algorithm requires editing RateLimiter -- violates OCP.
func (rl *RateLimiter) Allow(clientID string) bool {
    switch rl.algorithmType {
    case "token_bucket":
        // token bucket logic inline
    case "sliding_window":
        // sliding window logic inline
    case "fixed_window":
        // fixed window logic inline
    default:
        return false
    }
}
```

Each new algorithm adds a case. The if/else grows indefinitely. A bug fix in one branch risks breaking others. Testing requires exercising the entire Allow method, not just the algorithm under test.

**With Strategy:**

```
type Strategy interface:
    + Allow(clientID string, rule Rule, now time.Time) bool
```

Each algorithm is an isolated file. `RateLimiter.Allow` never changes. Tests for `TokenBucket` need no `RateLimiter`. Adding `LeakyBucket` is a new file with no edits to existing files -- this is Open/Closed Principle.

### TokenBucket

TokenBucket models a bucket of tokens. Tokens accumulate at a fixed rate (MaxRequests per Window) up to a maximum (MaxRequests). Each allowed request consumes one token. A quiet client accumulates burst capacity. It knows nothing about the rule values until `Allow` is called with a `Rule`.

| Field | Type | Purpose |
|---|---|---|
| `states` | `map[string]*tokenBucketState` | Per-client bucket (tokens remaining, last refill time) |
| `mu` | `sync.Mutex` | Guards the states map |

| Requirement | Method |
|---|---|
| Check and consume a token | `Allow(clientID, rule, now) bool` |

```
class TokenBucket:
    - states: map[string -> tokenBucketState]
    - mu: Mutex

    + NewTokenBucket() TokenBucket
    + Allow(clientID, rule, now) bool
```

### SlidingWindowLog

SlidingWindowLog stores every request timestamp for each client and counts only those within the last `Window` duration. It is the most accurate algorithm and has no boundary artifacts. The trade-off is memory proportional to MaxRequests per active client.

| Field | Type | Purpose |
|---|---|---|
| `logs` | `map[string][]time.Time` | Per-client list of request timestamps |
| `mu` | `sync.Mutex` | Guards the logs map |

```
class SlidingWindowLog:
    - logs: map[string -> []Time]
    - mu: Mutex

    + NewSlidingWindowLog() SlidingWindowLog
    + Allow(clientID, rule, now) bool
```

### FixedWindowCounter

FixedWindowCounter is the simplest algorithm. It keeps one integer per client and resets it when the fixed window expires. O(1) state per client. Its boundary artifact (a client can fire 2 x MaxRequests in a brief period straddling a window boundary) is a known, documented trade-off.

| Field | Type | Purpose |
|---|---|---|
| `states` | `map[string]*fixedWindowState` | Per-client counter and window start time |
| `mu` | `sync.Mutex` | Guards the states map |

```
class FixedWindowCounter:
    - states: map[string -> fixedWindowState]
    - mu: Mutex

    + NewFixedWindowCounter() FixedWindowCounter
    + Allow(clientID, rule, now) bool
```

---

## Implementation

### RateLimiter.Allow

**Core logic:**
1. Reject empty clientID immediately (no lock needed; the check is stateless).
2. Read-lock `mu`, copy `strategy` and `rule` into locals, release lock.
3. Delegate to `strategy.Allow(clientID, rule, timeNow())`.

**Edge cases:**
- Empty clientID: return false before acquiring any lock.
- Strategy is nil after construction: cannot happen because constructor validates it and SetStrategy validates before swapping.

**Why copy strategy and rule under RLock then release before calling Allow?**  
If we held the RLock during the strategy call, a concurrent SetStrategy call (which needs a write lock) would block for the entire duration of the strategy's per-client lock acquisition. By releasing the RLock first we pay a tiny risk of using a strategy that was just swapped out -- which is fine, because SetStrategy is a best-effort runtime swap, not a transactional operation.

```
Allow(clientID):
    if clientID == "":
        return false
    RLock mu
    strategy = self.strategy
    rule = self.rule
    RUnlock mu
    return strategy.Allow(clientID, rule, timeNow())
```

### TokenBucket.Allow

**Core logic:**
1. Lock.
2. If new client: initialize state with `MaxRequests - 1` tokens and `lastRefill = now`, return true.
3. Compute elapsed = now - lastRefill.
4. refillRate = MaxRequests / Window.Seconds().
5. tokens += elapsed * refillRate; cap at MaxRequests.
6. Update lastRefill = now.
7. If tokens < 1: return false.
8. tokens--; return true.

**Edge cases:**
- Clock skew (now before lastRefill): elapsed is negative, tokens decreases. This is an edge case with fake clocks in tests; real wall-clock time never goes backward.
- Very long idle period: tokens would exceed MaxRequests without the cap.

```
Allow(clientID, rule, now):
    Lock
    state = states[clientID]
    if state is nil:
        states[clientID] = {tokens: MaxRequests - 1, lastRefill: now}
        Unlock
        return true
    elapsed = (now - state.lastRefill).seconds()
    state.tokens += elapsed * (MaxRequests / Window.seconds())
    if state.tokens > MaxRequests: state.tokens = MaxRequests
    state.lastRefill = now
    if state.tokens < 1:
        Unlock
        return false
    state.tokens--
    Unlock
    return true
```

### SlidingWindowLog.Allow

**Core logic:**
1. Lock.
2. cutoff = now - Window.
3. Find the first timestamp strictly after cutoff (linear scan from front; timestamps are in ascending order).
4. valid = timestamps[firstValidIndex:].
5. If len(valid) >= MaxRequests: store pruned slice, return false.
6. Append now; return true.

**Edge cases:**
- All timestamps are old: valid is empty; request is always allowed.
- All timestamps are fresh: scan terminates immediately at index 0.
- MaxRequests is 1: exactly one timestamp is kept; each request must wait Window duration before the next.

```
Allow(clientID, rule, now):
    Lock
    cutoff = now - Window
    timestamps = logs[clientID]
    start = 0
    while start < len(timestamps) and timestamps[start] <= cutoff:
        start++
    valid = timestamps[start:]
    if len(valid) >= MaxRequests:
        logs[clientID] = valid  // reclaim pruned prefix memory
        Unlock
        return false
    logs[clientID] = append(valid, now)
    Unlock
    return true
```

### FixedWindowCounter.Allow

**Core logic:**
1. Lock.
2. If no state OR (now - windowStart) >= Window: reset state (count=1, windowStart=now), return true.
3. If count >= MaxRequests: return false.
4. count++; return true.

**Edge cases:**
- First request ever: no state exists; falls into the reset branch, count starts at 1.
- Exactly at the window boundary: now - windowStart equals Window; resets correctly.

```
Allow(clientID, rule, now):
    Lock
    state = states[clientID]
    if state is nil or (now - state.windowStart) >= Window:
        states[clientID] = {count: 1, windowStart: now}
        Unlock
        return true
    if state.count >= MaxRequests:
        Unlock
        return false
    state.count++
    Unlock
    return true
```

---

## Verification

**Scenario:** Token Bucket, Rule{MaxRequests: 3, Window: 1s}, client "alice", 4 rapid requests then 1 after 500ms.

**Step 1 -- Request 1 at t=0**
- clientID "alice" is not empty, proceeds.
- No state for "alice": initialize {tokens: 2 (3-1), lastRefill: t=0}, return true.
- State after: tokens=2, lastRefill=0s.

**Step 2 -- Request 2 at t=0 (frozen clock)**
- state exists. elapsed = 0s. refillRate = 3/1 = 3 tokens/s.
- tokens += 0 * 3 = 0. tokens remains 2. lastRefill stays 0s.
- tokens >= 1: tokens-- = 1. Return true.
- State after: tokens=1, lastRefill=0s.

**Step 3 -- Request 3 at t=0**
- Same calculation. tokens -- = 0. Return true.
- State after: tokens=0, lastRefill=0s.

**Step 4 -- Request 4 at t=0**
- tokens=0 < 1. Return false.
- State after: tokens=0, lastRefill=0s.

**Step 5 -- Advance clock to t=500ms, Request 5**
- elapsed = 0.5s. tokens += 0.5 * 3 = 1.5. tokens = 1.5.
- 1.5 >= 1: tokens-- = 0.5. Return true.
- State after: tokens=0.5, lastRefill=500ms.

**Final state:**
- alice: tokens=0.5, lastRefill=500ms.

**Invariants verified:**
- A new client starts with MaxRequests-1 tokens (full bucket minus the first request).
- A frozen clock contributes zero refill, so the bucket only drains.
- Partial refill restores fractional tokens; the floor check (tokens < 1) gates the next request correctly.

---

## Extensibility

**1. How would you add a leaky bucket algorithm?**

Create `leaky_bucket.go` implementing `Strategy.Allow`. The leaky bucket drains at a fixed rate regardless of request timing, smoothing bursts. `RateLimiter`, `Rule`, and all existing strategies do not change. This is OCP in action.

**2. How would you support per-client custom rules (not just a global rule)?**

Replace `Rule` in `RateLimiter` with a `RuleResolver` interface:
```go
type RuleResolver interface {
    Resolve(clientID string) Rule
}
```
A `GlobalRuleResolver` returns the same rule for all clients. A `MapRuleResolver` looks up clientID in a map and falls back to a default. The strategy interface already receives a `Rule` per call, so strategies do not change.

**3. How would you add distributed rate limiting across multiple nodes?**

Introduce a `RedisStrategy` that implements `Strategy`. Instead of an in-process map it calls `INCR`/`EXPIRE` (fixed window) or a Lua script (sliding window) on Redis. The `RateLimiter` orchestrator does not change because it only calls `strategy.Allow`. Local strategies remain available for single-node deployments.

**4. How would you fire a callback when a client is rate-limited?**

Add an `Observer` interface and a list of observers to `RateLimiter`:
```go
type LimitObserver interface {
    OnLimitExceeded(clientID string, rule Rule)
}
```
In `Allow`, after `strategy.Allow` returns false, copy the observer slice under RLock, release, then iterate and call each observer outside the lock (copy-before-notify to avoid deadlock). `Strategy` implementations do not change.

**5. How would you add a sliding window counter (hybrid algorithm)?**

Create `sliding_window_counter.go`. The algorithm divides time into fixed windows but weights the previous window's count by how much of it overlaps the current window. This gives near-sliding-window accuracy with O(1) state. Only a new file is needed; nothing else changes.

**6. How would you rate limit by multiple dimensions (per-user AND per-endpoint)?**

Compose a compound clientID at the call site: `Allow("user:alice|endpoint:/search")`. Each combination gets its own bucket. If per-dimension limits are needed, wrap `RateLimiter` in a `MultiDimensionLimiter` that holds one `RateLimiter` per dimension and returns false if any dimension denies the request. The underlying `RateLimiter` and strategies do not change.

---

## Design Patterns Used

### Strategy

**Where:** `Strategy` interface in `strategy.go`. Concrete implementations: `TokenBucket`, `SlidingWindowLog`, `FixedWindowCounter`.

**Why:** The interviewer asked for multiple interchangeable algorithms. Without Strategy, each new algorithm would add an if/else branch to `RateLimiter.Allow`, growing indefinitely and mixing orchestration logic with algorithm logic.

**Interview signal:** "Support multiple X algorithms" or "swap the algorithm at runtime" is the trigger. Any time behavior varies by a type parameter and new types must be addable, Strategy is the right pattern.

### Observer (extension point, not implemented)

**Where:** `LimitObserver` interface on `RateLimiter` (described in Extensibility #4).

**Why:** Alerting, logging, and billing systems all need to react to rate limit events. Having `RateLimiter` call each one directly would couple it to those systems. Observer decouples source from listeners.

**Interview signal:** "Notify system X when Y happens" is the trigger.

---

## OOP Principles Applied

**Single Responsibility Principle:** `RateLimiter` only coordinates. It does not implement any algorithm. Each strategy only tracks per-client state for one algorithm. `Rule` only holds and validates configuration. Each class has exactly one reason to change.

**Open/Closed Principle:** Adding `LeakyBucket` requires only a new file. `RateLimiter`, `Rule`, and existing strategies are closed to modification. The `Strategy` interface is the open extension point.

**Dependency Inversion Principle:** `RateLimiter` depends on the `Strategy` interface, not on `*TokenBucket` or any other concrete type. Callers inject any implementation at construction time, including test doubles.

**Encapsulation:** Per-client state maps (`TokenBucket.states`, `SlidingWindowLog.logs`, `FixedWindowCounter.states`) are unexported fields. Callers cannot read or write them directly. The owning struct is the single authority on what state transitions are valid, enforcing the check-then-act invariant under its own lock.

---

## What is Expected at Each Level

### Junior

A junior candidate is expected to identify the core operation (`Allow`) and the main entity (`RateLimiter`) without guidance. They should implement at least one algorithm (usually fixed window counter, as it is the simplest) correctly for the happy path, explain what a rate limiter does and why it matters, and handle the basic invalid-input cases in the constructor. Concurrency is optional at this level but earns points if mentioned.

### Mid-Level

A mid-level candidate is expected to introduce the Strategy interface unprompted and explain why it is preferable to a switch statement. They should implement two algorithms and correctly describe the trade-off (accuracy versus memory) between them. They should identify the shared mutable state (the per-client maps) and propose a mutex, ideally noting that the map lock and the RateLimiter lock serve different purposes. They should handle at least two edge cases: empty clientID and runtime rule update.

### Senior

A senior candidate drives the requirements conversation: they ask about concurrency, runtime configurability, per-client rules, and distributed scope before writing a single class. They design the Strategy interface so that distribution is an extension (a RedisStrategy), not a rewrite. They identify the TOCTOU concern in check-then-act (why the refill and consume must happen under the same lock) and explain copy-before-notify for the Observer extension. They articulate the boundary artifact of fixed window counter, the memory trade-off of sliding window log, and the burst behavior of token bucket, and they can recommend the right algorithm given a stated SLA or traffic pattern.

---

## Class Diagram

```mermaid
classDiagram
    class RateLimiter {
        -rule Rule
        -strategy Strategy
        -mu sync.RWMutex
        +Allow(clientID string) bool
        +SetStrategy(strategy Strategy) error
        +UpdateRule(rule Rule) error
    }
    class Strategy {
        <<interface>>
        +Allow(clientID string, rule Rule, now time.Time) bool
    }
    class Rule {
        +MaxRequests int
        +Window time.Duration
        +validate() error
    }
    class TokenBucket {
        -mu sync.Mutex
        -states map~string~tokenBucketState
        +Allow(clientID string, rule Rule, now time.Time) bool
    }
    class SlidingWindowLog {
        -mu sync.Mutex
        -logs map~string~[]time.Time
        +Allow(clientID string, rule Rule, now time.Time) bool
    }
    class FixedWindowCounter {
        -mu sync.Mutex
        -states map~string~fixedWindowState
        +Allow(clientID string, rule Rule, now time.Time) bool
    }
    RateLimiter --> Strategy : delegates to
    RateLimiter --> Rule : owns
    TokenBucket ..|> Strategy : implements
    SlidingWindowLog ..|> Strategy : implements
    FixedWindowCounter ..|> Strategy : implements
```

---

## Complete Implementation

### clock.go
```go
package main

import (
	"sync"
	"time"
)

var (
	clockMu sync.RWMutex
	clockFn func() time.Time = time.Now
)

// timeNow returns the current time through a swappable function so tests can
// substitute a fake clock. The RWMutex makes the swap race-free when tests
// run concurrently: readers (strategy calls) take a read lock; the test
// helper takes a write lock only during the brief swap, not during the test body.
func timeNow() time.Time {
	clockMu.RLock()
	fn := clockFn
	clockMu.RUnlock()
	return fn()
}

// setClockFn replaces the clock function and returns the previous one so the
// caller can restore it. Only used by tests.
func setClockFn(fn func() time.Time) func() time.Time {
	clockMu.Lock()
	old := clockFn
	clockFn = fn
	clockMu.Unlock()
	return old
}
```

### errors.go
```go
package main

import "errors"

// Sentinel errors let callers use errors.Is for exact comparison instead of
// parsing error strings, which breaks when messages change.
var (
	ErrInvalidMaxRequests = errors.New("MaxRequests must be a positive integer")
	ErrInvalidWindow      = errors.New("Window must be a positive duration")
	ErrNilStrategy        = errors.New("strategy must not be nil")
)
```

### fixed_window.go
```go
package main

import (
	"sync"
	"time"
)

// FixedWindowCounter is the simplest algorithm: O(1) state per client.
// Its known trade-off is a boundary artifact where a client can double their
// effective rate by sending MaxRequests at the end of one window and MaxRequests
// at the start of the next.
type fixedWindowState struct {
	count       int
	windowStart time.Time
}

type FixedWindowCounter struct {
	mu     sync.Mutex
	states map[string]*fixedWindowState
}

func NewFixedWindowCounter() *FixedWindowCounter {
	return &FixedWindowCounter{states: make(map[string]*fixedWindowState)}
}

func (fw *FixedWindowCounter) Allow(clientID string, rule Rule, now time.Time) bool {
	fw.mu.Lock()
	defer fw.mu.Unlock()

	state, exists := fw.states[clientID]

	// Reset-before-check: a new window resets the counter before anything else
	// so the first request of a fresh window is never blocked by a full previous window.
	if !exists {
		fw.states[clientID] = &fixedWindowState{count: 1, windowStart: now}
		return true
	}
	if now.Sub(state.windowStart) >= rule.Window {
		// Advance windowStart by the number of complete windows that have elapsed
		// rather than resetting to now. This keeps window boundaries fixed relative
		// to the client's first request, so a slow attacker cannot perpetually push
		// the boundary forward by making exactly one request per expiry interval.
		n := int(now.Sub(state.windowStart) / rule.Window)
		state.windowStart = state.windowStart.Add(time.Duration(n) * rule.Window)
		state.count = 1
		return true
	}

	if state.count >= rule.MaxRequests {
		return false
	}
	state.count++
	return true
}
```

### main.go
```go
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
```

### rate_limiter.go
```go
package main

import "sync"

// RateLimiter is the orchestrator. It owns the rule and the current algorithm,
// and delegates per-client decisions to the Strategy. It knows nothing about
// how any algorithm tracks state internally.
type RateLimiter struct {
	rule     Rule
	strategy Strategy
	// mu guards rule and strategy swaps. Each Strategy has a single internal
	// mutex covering all clients, so Allow calls on different clients within
	// the same strategy are serialized at the strategy level.
	mu sync.RWMutex
}

// NewRateLimiter validates inputs at construction so the returned RateLimiter
// is always in a usable state.
func NewRateLimiter(rule Rule, strategy Strategy) (*RateLimiter, error) {
	if err := rule.validate(); err != nil {
		return nil, err
	}
	if strategy == nil {
		return nil, ErrNilStrategy
	}
	return &RateLimiter{rule: rule, strategy: strategy}, nil
}

// Allow returns true if the request from clientID is within the rate limit.
// An empty clientID always returns false: without an identity there is nothing
// to track, and silently allowing it would let any caller bypass the limiter.
func (rl *RateLimiter) Allow(clientID string) bool {
	if clientID == "" {
		return false
	}
	rl.mu.RLock()
	strategy := rl.strategy
	rule := rl.rule
	rl.mu.RUnlock()
	return strategy.Allow(clientID, rule, timeNow())
}

// SetStrategy swaps the algorithm at runtime. Per-client state from the old
// algorithm is discarded because each Strategy owns its own state map.
func (rl *RateLimiter) SetStrategy(strategy Strategy) error {
	if strategy == nil {
		return ErrNilStrategy
	}
	rl.mu.Lock()
	defer rl.mu.Unlock()
	rl.strategy = strategy
	return nil
}

// UpdateRule changes the limit threshold without restarting the limiter.
// Existing per-client state in the strategy continues from where it was;
// only the MaxRequests and Window thresholds change on the next Allow call.
func (rl *RateLimiter) UpdateRule(rule Rule) error {
	if err := rule.validate(); err != nil {
		return err
	}
	rl.mu.Lock()
	defer rl.mu.Unlock()
	rl.rule = rule
	return nil
}
```

### rule.go
```go
package main

import "time"

// Rule is the configuration for a rate limiter: how many requests are allowed
// in a given time window.
type Rule struct {
	MaxRequests int
	Window      time.Duration
}

// validate is unexported because only RateLimiter should enforce it.
// Callers supply a Rule literal; validation at construction prevents invalid
// state from ever entering the system.
func (r Rule) validate() error {
	if r.MaxRequests <= 0 {
		return ErrInvalidMaxRequests
	}
	if r.Window <= 0 {
		return ErrInvalidWindow
	}
	return nil
}
```

### sliding_window.go
```go
package main

import (
	"sync"
	"time"
)

// SlidingWindowLog implements the sliding window log algorithm. It stores a
// timestamp for every request and counts only those within the last Window
// duration. This is the most accurate algorithm but uses memory proportional
// to MaxRequests per active client.
type SlidingWindowLog struct {
	mu   sync.Mutex
	logs map[string][]time.Time
}

func NewSlidingWindowLog() *SlidingWindowLog {
	return &SlidingWindowLog{logs: make(map[string][]time.Time)}
}

func (sw *SlidingWindowLog) Allow(clientID string, rule Rule, now time.Time) bool {
	sw.mu.Lock()
	defer sw.mu.Unlock()

	cutoff := now.Add(-rule.Window)

	// Full scan rather than a prefix scan: we cannot assume timestamps are
	// monotonically increasing (a backward NTP correction can insert an
	// out-of-order entry at the end). A full scan also guarantees that the
	// resulting slice is a fresh allocation, so the GC can collect the old
	// backing array instead of keeping it alive via the sub-slice alias that
	// a prefix-skip (`timestamps[start:]`) would create.
	timestamps := sw.logs[clientID]
	var valid []time.Time
	for _, t := range timestamps {
		if t.After(cutoff) {
			valid = append(valid, t)
		}
	}

	if len(valid) >= rule.MaxRequests {
		sw.logs[clientID] = valid
		return false
	}

	sw.logs[clientID] = append(valid, now)
	return true
}
```

### strategy.go
```go
package main

import "time"

// Strategy is the Strategy pattern applied to rate limiting algorithms.
//
// OCP: adding a new algorithm (leaky bucket, sliding window counter) requires
// only a new file implementing this interface. RateLimiter never changes.
//
// DIP: RateLimiter depends on this interface, not on any concrete type.
//
// Interview signal: "What if we want to support multiple rate limiting
// algorithms?" is the trigger. Without this interface, every new algorithm
// would add an if/else branch inside RateLimiter, violating OCP.
type Strategy interface {
	Allow(clientID string, rule Rule, now time.Time) bool
}
```

### token_bucket.go
```go
package main

import (
	"sync"
	"time"
)

// TokenBucket implements the token bucket algorithm. Tokens accumulate at a
// fixed rate up to a maximum (the bucket capacity), and each request consumes
// one token. A quiet client builds up a burst allowance over time.
type tokenBucketState struct {
	tokens     float64
	lastRefill time.Time
}

type TokenBucket struct {
	mu     sync.Mutex
	states map[string]*tokenBucketState
}

func NewTokenBucket() *TokenBucket {
	return &TokenBucket{states: make(map[string]*tokenBucketState)}
}

func (tb *TokenBucket) Allow(clientID string, rule Rule, now time.Time) bool {
	tb.mu.Lock()
	defer tb.mu.Unlock()

	state, exists := tb.states[clientID]
	if !exists {
		// A new client starts with a full bucket so the first MaxRequests
		// requests always succeed without having to wait for accumulation.
		tb.states[clientID] = &tokenBucketState{
			tokens:     float64(rule.MaxRequests) - 1,
			lastRefill: now,
		}
		return true
	}

	// Refill and consume happen under the same lock so check-then-act is atomic.
	// Guard against a backward clock (NTP correction or test with decreasing time):
	// a negative elapsed would drain tokens and set lastRefill to an earlier
	// time, causing a cascade of denials until the clock catches back up.
	refillRate := float64(rule.MaxRequests) / rule.Window.Seconds()
	elapsed := now.Sub(state.lastRefill).Seconds()
	if elapsed > 0 {
		state.tokens += elapsed * refillRate
		if state.tokens > float64(rule.MaxRequests) {
			// The bucket allows burst up to MaxRequests; excess tokens are discarded.
			state.tokens = float64(rule.MaxRequests)
		}
		state.lastRefill = now
	}

	if state.tokens < 1 {
		return false
	}
	state.tokens--
	return true
}
```

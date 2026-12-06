# Leaderboard LLD

## Understanding the Problem

Design an in-memory leaderboard that supports registering players, updating their scores, and retrieving the top K players or a specific player's rank. The system must keep rankings consistent at all times and handle concurrent reads and writes.

The core design challenge is choosing a data structure that makes score updates and ranked queries both efficient. A naive sorted list requires O(N log N) to re-sort after every update. An unsorted map requires O(N log N) to retrieve top K. The interesting design move is to separate the player registry (a hash map for O(1) score lookup) from the ranking index (a sorted structure for O(K) top-K retrieval), and to define the ranking index as an interface so the backing structure can be replaced without touching the leaderboard's public API.

---

## Requirements

### Clarifying Questions

**You:** "When a player's score is updated, is the new value added to the existing score or does it replace it?"
**Interviewer:** "Both. You should support AddScore for cumulative updates and SetScore for absolute overrides."

**You:** "Can scores go negative? For example, can a penalty reduce a player's total below zero?"
**Interviewer:** "Yes, treat the score as a signed integer. A score can decrease."

**You:** "What happens when two players have the same score? How should their rank be determined?"
**Interviewer:** "The player who was registered first should rank higher. That is the tie-breaker."

**You:** "Should GetTopK return fewer than K entries if there are fewer than K registered players?"
**Interviewer:** "Yes, clamp to however many players exist. Do not error."

**You:** "Do we need to handle concurrent score updates? For example, two game servers updating the same player simultaneously?"
**Interviewer:** "Yes, the leaderboard will be called from multiple goroutines. It must be thread-safe."

**You:** "Is persistence or distribution in scope? For example, should the leaderboard survive a restart?"
**Interviewer:** "No, in-memory only. Treat persistence and Redis as a follow-up discussion."

**You:** "Should GetRank return an error if the player does not exist, or return a sentinel value like zero?"
**Interviewer:** "Return an error. The caller should know whether the player is unknown."

```
Requirements:
1. RegisterPlayer(id, name): add a new player with score zero; error if already registered.
2. AddScore(id, delta): increment a player's score by delta (may be negative).
3. SetScore(id, score): replace a player's score with an absolute value.
4. GetScore(id): return the player's current score; O(1).
5. GetTopK(k): return the top k players by score, highest first; clamp k to player count.
6. GetRank(id): return the player's 1-based rank; error if player not found.
7. All operations must be thread-safe.
8. Tie-breaking: equal scores are ordered by registration time, earlier first.

Out of scope:
- Persistence or crash recovery.
- Distributed leaderboard across multiple servers.
- Regional or segmented leaderboards.
- Score history or audit log.
- Player deletion or deregistration.
```

---

## Core Entities and Relationships

Scan the requirements for meaningful nouns and apply the filter: does this thing maintain state or enforce rules?

| Entity | Responsibility |
|---|---|
| Player | Holds identity (ID, Name), score, and registration timestamp. No behavior. |
| Leaderboard | Owns the player registry and delegates ranking to rankingIndex. Enforces all business rules. |
| rankingIndex | Keeps players sorted by score. Encapsulates the choice of data structure. |
| sortedSliceIndex | Concrete rankingIndex backed by a sorted slice. Default implementation. |

**Relationship diagram:**

```
Leaderboard
  |-- players: map[string]Player   (hash map, O(1) score lookup)
  |-- index:   rankingIndex        (interface, ranking queries)
                    |
                    v
           sortedSliceIndex        (concrete, can be replaced by treap)
                    |
                    v
              []Player             (sorted descending by score)
```

The main extensibility point is the `rankingIndex` interface. The leaderboard's public API never changes when you swap `sortedSliceIndex` for a treap or skiplist. This is the Open/Closed Principle applied directly.

---

## Class Design

### Player

Player is a data container. It holds identity and score only. It does not know its rank, and it does not know that a leaderboard exists. This keeps Player reusable and free of business logic.

`registeredAt` is unexported. It is a leaderboard-internal tie-breaker and has no meaning to external callers. Keeping it unexported prevents callers from accidentally depending on its value.

| Field | Type | Purpose |
|---|---|---|
| ID | string | Unique player identifier, used as map key. |
| Name | string | Display name shown in leaderboard output. |
| Score | int64 | Current score; signed to support decrements. |
| registeredAt | int64 | Unix nanosecond timestamp for tie-breaking. |

No methods. Player is a plain struct.

```
class Player:
    - ID:           string
    - Name:         string
    - Score:        int64
    - registeredAt: int64
```

### rankingIndex (interface)

```
interface rankingIndex:
    + Insert(p Player)
    + Remove(id string)
    + TopK(k int) []Player
    + Rank(id string) int
```

This interface follows the Dependency Inversion Principle. Leaderboard depends on the abstraction `rankingIndex`, not on the concrete `sortedSliceIndex`. The result is that you can replace the entire ranking data structure by writing a new type that satisfies this four-method interface, with zero changes to Leaderboard.

The pattern here is Strategy: the ranking algorithm is an interchangeable behavior injected at construction time.

**BAD alternative (no interface):**

```go
// Hard-coded implementation means you must edit Leaderboard to change data structure.
type Leaderboard struct {
    players []Player // sorted slice embedded directly
}

func (l *Leaderboard) AddScore(id string, delta int64) error {
    // remove, update, re-sort -- all inlined here, no way to swap
}
```

**Why the interface is better:** When the interviewer asks "what if you have 10 million players and need O(log N) updates?", you say "I replace sortedSliceIndex with a treap that satisfies rankingIndex. Leaderboard does not change." Without the interface, you would need to rewrite Leaderboard itself.

### sortedSliceIndex

Maintains a `[]Player` in descending score order. Insert finds the correct position with binary search (O(log N) for the search, O(N) for the shift), then slices the element in. Remove scans linearly for the player ID and splices them out (O(N)). TopK returns a defensive copy of the first k entries (O(K)). Rank scans linearly (O(N)).

| Field | Type | Purpose |
|---|---|---|
| players | []Player | Sorted slice, descending score, ties broken by registeredAt ascending. |

| Requirement | Method |
|---|---|
| Insert a player at the correct rank | Insert(p Player) |
| Remove a player before score update | Remove(id string) |
| Return top k players | TopK(k int) []Player |
| Return 1-based rank of a player | Rank(id string) int |

```
class sortedSliceIndex:
    - players: []Player

    + Insert(p Player):
        idx = binarySearch where players[i] should come after p
        splice p into players at idx

    + Remove(id string):
        for i, p in players:
            if p.ID == id: splice out i; return

    + TopK(k int) []Player:
        clamp k to len(players)
        return copy of players[:k]

    + Rank(id string) int:
        for i, p in players:
            if p.ID == id: return i + 1
        return 0
```

### Leaderboard

Leaderboard is the top-level type. It owns the player registry (a hash map for O(1) score reads) and delegates all ranking to the index. It enforces all validation and thread safety.

`mu` guards both `players` and `index` together. A score update must atomically remove, modify, and reinsert. If the lock guarded only one of them, a concurrent reader could see a player with a new score but their old rank position, which is an inconsistency.

| Field | Type | Purpose |
|---|---|---|
| mu | sync.RWMutex | Guards players and index together for atomic score updates. |
| players | map[string]Player | O(1) score lookup and existence checks. |
| index | rankingIndex | Maintains sorted order; can be swapped. |

| Requirement | Method |
|---|---|
| Register a new player | RegisterPlayer(id, name string) error |
| Add a score delta | AddScore(id string, delta int64) error |
| Set an absolute score | SetScore(id string, score int64) error |
| Read a player's score | GetScore(id string) (int64, error) |
| Get the top k players | GetTopK(k int) ([]Player, error) |
| Get a player's rank | GetRank(id string) (int, error) |
| Count registered players | PlayerCount() int |

```
class Leaderboard:
    - mu:      RWMutex
    - players: map[string]Player
    - index:   rankingIndex

    + NewLeaderboard() Leaderboard:
        players = empty map
        index   = newSortedSliceIndex()

    + RegisterPlayer(id, name):
        validate id and name not empty
        lock
        if id exists: return ErrPlayerAlreadyExists
        p = Player{ID: id, Name: name, Score: 0, registeredAt: now}
        players[id] = p
        index.Insert(p)

    + AddScore(id, delta):
        lock
        p = players[id] or error
        index.Remove(id)
        p.Score += delta
        players[id] = p
        index.Insert(p)

    + GetTopK(k):
        validate k > 0
        rlock
        return index.TopK(k)

    + GetRank(id):
        rlock
        if id not in players: error
        return index.Rank(id)
```

---

## Implementation

### AddScore

**Core logic:**

1. Acquire write lock (score update and index change must be atomic).
2. Look up player in the hash map. Return ErrPlayerNotFound if absent.
3. Remove the player from the index BEFORE changing the score. The index stores a copy of the player; removing by ID while the score is still the old value ensures we find and delete the correct entry.
4. Increment the score on the map copy.
5. Write the updated player back to the map.
6. Insert the updated player into the index at the new rank position.
7. Release the lock.

**Edge cases:**

- Player not found: return error immediately, before touching the index.
- Negative delta: subtract score, then reinsert at a lower rank. The index has no concept of "valid" scores.
- Delta of zero: functionally a no-op, but still removes and reinserts. Acceptable for correctness; can short-circuit as an optimization.

```
AddScore(id, delta):
    lock()
    defer unlock()
    p = players[id]
    if not found: return ErrPlayerNotFound
    index.Remove(id)       // remove at old score position
    p.Score += delta
    players[id] = p        // write back updated copy
    index.Insert(p)        // insert at new score position
```

### Insert (sortedSliceIndex)

**Core logic:**

1. Use `sort.Search` to find the first index i where the existing player should come after the new player p.
2. An existing player comes after p when their score is lower, or their score is equal but their registeredAt is higher (registered later = lower rank on tie).
3. Grow the slice by one, shift elements right from the insertion point, and place p at the insertion point.

**Edge cases:**

- Empty slice: `sort.Search` returns 0, insertion places p at index 0. Correct.
- New highest score: `sort.Search` returns 0 (no element is "after" p). p goes at the front. Correct.
- New lowest score: `sort.Search` returns len(players). Append at end. Correct.
- Tie on score: registeredAt tie-breaker determines position. Earlier timestamp gets the lower index (higher rank).

```
Insert(p):
    idx = sort.Search(len(players), func(i):
        if players[i].Score != p.Score:
            return players[i].Score < p.Score
        return players[i].registeredAt > p.registeredAt
    )
    players = append(players, zero)
    copy(players[idx+1:], players[idx:])
    players[idx] = p
```

### GetTopK

**Core logic:**

1. Validate k is positive. Return ErrInvalidInput if not.
2. Acquire read lock (concurrent reads are safe; write lock is not needed).
3. Clamp k to `len(players)` if the request exceeds the total player count.
4. Return a defensive copy of `players[:k]`. Returning a slice of the internal array would let callers mutate the index through the returned slice.

**Edge cases:**

- k = 0: return ErrInvalidInput. Zero is not a meaningful request.
- k > player count: clamp and return all players. This is more useful than an error.
- Concurrent AddScore while GetTopK runs: the read lock prevents observing a mid-update state.

```
GetTopK(k):
    if k <= 0: return ErrInvalidInput
    rlock()
    defer runlock()
    if k > len(players): k = len(players)
    result = make([]Player, k)
    copy(result, players[:k])
    return result
```

---

## Verification

**Setup:** Register four players in order: Alice (p1), Bob (p2), Charlie (p3), Diana (p4).

**Step 1:** `AddScore("p2", 250)` -- Bob scores 250.

- Validation: p2 exists. Pass.
- Remove Bob from index (at position 0, score 0).
- Bob.Score = 250.
- Insert Bob at position 0 (highest score).
- Index: [Bob:250, Alice:0, Charlie:0, Diana:0].
- Wait: Alice, Charlie, Diana all have score 0. Tie-breaking by registeredAt: Alice registered first (rank 2), then Charlie (rank 3), then Diana (rank 4).
- Index: [Bob:250, Alice:0, Charlie:0, Diana:0].

**Step 2:** `AddScore("p3", 150)` -- Charlie scores 150.

- Remove Charlie from index (position 2, score 0).
- Charlie.Score = 150.
- Insert: 150 > 0 so Charlie goes after Bob (250) but before Alice (0).
- Index: [Bob:250, Charlie:150, Alice:0, Diana:0].

**Step 3:** `AddScore("p4", 200)` -- Diana scores 200.

- Remove Diana (position 3, score 0).
- Diana.Score = 200.
- Insert: 200 > 150, 200 < 250. Diana goes after Bob, before Charlie.
- Index: [Bob:250, Diana:200, Charlie:150, Alice:0].

**Step 4:** `AddScore("p1", 100)` -- Alice scores 100.

- Remove Alice (position 2, score 0).
- Alice.Score = 100.
- Insert: 100 < 150. Alice goes after Charlie.
- Index: [Bob:250, Diana:200, Charlie:150, Alice:100].

**Step 5:** `GetTopK(2)` returns [Bob:250, Diana:200]. GetRank("p1") returns 4.

**Step 6:** `AddScore("p1", 250)` -- Alice scores +250 (total 350).

- Remove Alice (position 3, score 100).
- Alice.Score = 350.
- Insert: 350 > 250. Alice goes before Bob.
- Index: [Alice:350, Bob:250, Diana:200, Charlie:150].

**Step 7:** `AddScore("p2", -100)` -- Bob loses 100 (total 150).

- Remove Bob (position 1, score 250).
- Bob.Score = 150. Now ties with Charlie.
- Tie-break: Bob.registeredAt < Charlie.registeredAt (Bob registered first). Bob ranks higher.
- Insert: Bob goes before Charlie.
- Index: [Alice:350, Diana:200, Bob:150, Charlie:150].

**Final state:**

```
Rank 1: Alice   350
Rank 2: Diana   200
Rank 3: Bob     150
Rank 4: Charlie 150
```

**Invariants this trace verifies:**

- After every AddScore the index reflects the new score immediately (no stale reads).
- Tie-breaking by registeredAt is stable across score changes.
- GetRank returns consistent results with GetTopK ordering.
- A score decrease moves the player down without corrupting the other entries.

---

## Extensibility

**What if scores can decrease?**

Already handled. `AddScore` accepts a signed `int64` delta. A negative delta decrements the score. The remove-then-reinsert pattern in `sortedSliceIndex` works identically regardless of the direction of change: the old position is removed before the score is mutated, then the player is reinserted at the new (lower) position. No structural change is needed.

```go
lb.AddScore("p2", -100) // Bob loses 100 points; moves down in ranking
```

**What if two players have equal scores?**

Handled by the tie-breaker in `sortedSliceIndex.Insert`. When two players have the same score, the player who registered earlier (lower `registeredAt` nanosecond timestamp) ranks higher. The `sort.Search` comparator returns true (meaning "this existing player should come after the new player") when the existing player has the same score but was registered later. This makes ties deterministic and stable across all future score changes.

```go
// Inside sortedSliceIndex.Insert:
if s.players[i].Score != p.Score {
    return s.players[i].Score < p.Score
}
return s.players[i].registeredAt > p.registeredAt // later registration = lower rank
```

**How do you get a player's rank? (Augmented balanced BST)**

`GetRank` currently scans the sorted slice linearly, which is O(N). The upgrade path is a treap (or any augmented balanced BST) where each node stores the size of its subtree.

The treap uses score as the BST key in the standard ascending order (left child has a lower score, right child has a higher score). For a given node, all players with **higher** scores live in the right subtree. Since rank 1 goes to the highest score, the 1-based rank of a node equals the number of players with a higher score, plus one:

```
rank(node) = subtreeSize(node.right) + 1
```

For the highest-score node: right subtree is empty, so rank = 0 + 1 = 1. Correct.
For the lowest-score node: right subtree holds everyone else, so rank = N - 1 + 1 = N. Correct.

```go
// Each node stores the count of players in its subtree for O(1) size queries.
type treapNode struct {
    player   Player
    priority uint64
    size     int
    left     *treapNode
    right    *treapNode
}

// Rank of a node = size of its right subtree + 1 (ascending BST key, descending rank).
func rank(node *treapNode, id string) int {
    if node == nil { return 0 }
    if node.player.ID == id {
        return subtreeSize(node.right) + 1
    }
    // recurse left or right based on (score, registeredAt) comparison
}
```

Only `sortedSliceIndex` is replaced by `treapIndex`. Leaderboard and its public API do not change.

**What if we need only the top 100 and do not need arbitrary rank queries?**

If the access pattern is "read the top K frequently, update scores frequently, never ask for a specific player's rank", a max-heap is a reasonable alternative. A heap gives O(log N) inserts and O(K log N) top-K extraction, but arbitrary removal (needed on score update) requires an additional position map, which complicates the implementation. The tradeoff:

| Structure | Update | TopK | GetRank |
|---|---|---|---|
| Sorted slice | O(N) | O(K) | O(N) |
| Treap | O(log N) | O(log N + K) | O(log N) |
| Max-heap + position map | O(log N) | O(K log N) | O(N) |

For a game leaderboard where top-100 reads vastly outnumber individual rank queries, the heap is acceptable. For a leaderboard that also needs `GetRank`, the treap is strictly better. In an interview, stating this tradeoff explicitly is the signal the interviewer is looking for.

**How do you make it thread-safe?**

Leaderboard uses `sync.RWMutex`. Write operations (RegisterPlayer, AddScore, SetScore) call `Lock()`. Read operations (GetScore, GetTopK, GetRank) call `RLock()`, which allows multiple concurrent readers.

The critical point: `mu` guards both `players` (the map) and `index` together as a single unit. A score update is a three-step sequence (remove from index, mutate score in map, reinsert into index). If the lock covered only the map or only the index, a concurrent reader could observe a player with a new score in the map but their old rank position in the index. Locking both together ensures that any reader sees either the fully old state or the fully new state, never a half-updated one.

```go
// AddScore: write lock covers all three steps atomically.
l.mu.Lock()
defer l.mu.Unlock()
l.index.Remove(id)   // step 1: remove at old score
p.Score += delta     // step 2: mutate
l.index.Insert(p)    // step 3: reinsert at new score

// GetTopK: read lock allows concurrent readers.
l.mu.RLock()
defer l.mu.RUnlock()
return l.index.TopK(k), nil
```

**What if millions of score updates arrive per second?**

Two complementary approaches:

1. **Efficient ranking index:** Replace `sortedSliceIndex` with a treap to bring updates from O(N) to O(log N). With 10 million players, O(N) is catastrophic; O(log N) is about 23 operations.

2. **Batching:** Instead of updating the index on every event, accumulate deltas in a buffer and flush the index periodically (e.g. every 100ms). During a flush, apply all buffered deltas in one pass. This trades real-time accuracy for throughput. The leaderboard is eventually consistent: a player's rank reflects their score as of the last flush, not the last event.

```go
type batchedLeaderboard struct {
    lb     *Leaderboard
    buffer map[string]int64 // playerID -> accumulated delta since last flush
    mu     sync.Mutex
}

func (b *batchedLeaderboard) AddScore(id string, delta int64) {
    b.mu.Lock()
    b.buffer[id] += delta
    b.mu.Unlock()
}

func (b *batchedLeaderboard) flush() {
    b.mu.Lock()
    snapshot := b.buffer
    b.buffer = make(map[string]int64)
    b.mu.Unlock()
    for id, delta := range snapshot {
        _ = b.lb.AddScore(id, delta)
    }
}
```

**What if the service runs on multiple servers?**

Use Redis Sorted Sets as the ranking index. The four `rankingIndex` methods map directly to Redis commands:

| Method | Redis command |
|---|---|
| Insert / update score | `ZADD leaderboard <score> <playerID>` |
| Remove player | `ZREM leaderboard <playerID>` |
| TopK | `ZRANGE leaderboard 0 K-1 BYSCORE REV WITHSCORES` |
| Rank | `ZREVRANK leaderboard <playerID>` |

Write a `redisIndex` that wraps a Redis client and satisfies `rankingIndex`. Leaderboard's public API and business rules do not change. All servers share the same Redis instance so the ranking is globally consistent.

```go
type redisIndex struct { client *redis.Client; key string }

func (r *redisIndex) Insert(p Player) {
    r.client.ZAdd(ctx, r.key, redis.Z{Score: float64(p.Score), Member: p.ID})
}
func (r *redisIndex) TopK(k int) []Player {
    // ZRANGE ... REV is the modern form; ZRevRangeWithScores is the legacy alias.
    members, _ := r.client.ZRangeWithScores(ctx, r.key, 0, int64(k-1)).Result()
    // ... reverse the slice and convert to []Player
}
```

**What if Redis goes down?**

Three layers of defense:

1. **Persistence:** Enable Redis AOF (Append-Only File) so every write is logged to disk. On restart, Redis replays the log and recovers the full sorted set. RDB snapshots are faster to load but may lose the last few seconds of updates.

2. **Replication:** Run a Redis replica alongside the primary. If the primary fails, promote the replica. Redis Sentinel automates detection and failover.

3. **Application-level fallback:** The service maintains an in-memory `sortedSliceIndex` as a hot standby. If the Redis call returns an error, the service falls back to the local index for reads. Writes are queued and replayed when Redis recovers. This requires reconciling any drift that accumulated during the outage.

The `rankingIndex` interface makes the fallback clean: swap `redisIndex` for `sortedSliceIndex` at runtime when health checks fail, then swap back when Redis recovers.

**What if score updates are duplicated?**

Add an `eventID` parameter to `AddScore`. Player stores the ID of the last event it processed. If the incoming `eventID` matches the stored one, skip the update and return nil (idempotent). The score and rank are unchanged. Only `Player` and `AddScore` change; the index and ranking logic are unaffected.

```go
type Player struct {
    ID           string
    Name         string
    Score        int64
    registeredAt int64
    lastEventID  string // skip updates with this ID; prevents double-counting
}

func (l *Leaderboard) AddScoreIdempotent(id, eventID string, delta int64) error {
    l.mu.Lock()
    defer l.mu.Unlock()
    p := l.players[id]
    if p.lastEventID == eventID {
        return nil // already processed; score unchanged
    }
    l.index.Remove(id)
    p.Score += delta
    p.lastEventID = eventID
    l.players[id] = p
    l.index.Insert(p)
    return nil
}
```

**What if we need global and regional rankings?**

Leaderboard does not change. A `SegmentedLeaderboard` holds one Leaderboard per region plus one global Leaderboard. `AddScore` routes to both. `GetTopK` can query either. Each Leaderboard is independently consistent.

```go
type SegmentedLeaderboard struct {
    global  *Leaderboard
    regions map[string]*Leaderboard
}

func (s *SegmentedLeaderboard) AddScore(region, playerID string, delta int64) error {
    if err := s.global.AddScore(playerID, delta); err != nil {
        return err
    }
    return s.regions[region].AddScore(playerID, delta)
}

func (s *SegmentedLeaderboard) GetTopK(region string, k int) ([]Player, error) {
    if region == "global" {
        return s.global.GetTopK(k)
    }
    return s.regions[region].GetTopK(k)
}
```

---

## Design Patterns Used

### Strategy

**Where:** `rankingIndex` interface and `sortedSliceIndex` struct.

**Why:** The ranking data structure is a decision that may change as scale requirements grow. Encapsulating it as a strategy means the leaderboard's public behavior is decoupled from the choice of sorted slice, treap, or Redis. The sortedSliceIndex is a sensible default; the treap is a performance upgrade.

**Interview signal:** When a problem lets you describe an operation abstractly but requires different implementations for different scale or performance requirements, that is a Strategy signal.

### Repository (via registry pattern)

**Where:** `players map[string]Player` inside Leaderboard.

**Why:** The hash map acts as an in-memory repository that provides O(1) lookup by ID. By keeping the map separate from the index, reads of a player's score do not require traversing the sorted structure. The map is the authoritative source of truth for player data; the index is a derived, sorted projection.

**Interview signal:** Whenever you need O(1) lookup on one field (ID) and O(K) range queries on another (score), you need two separate structures. That separation often surfaces as a repository plus an index.

---

## OOP Principles Applied

**Single Responsibility Principle:** Player holds identity and score only. sortedSliceIndex handles sorted order only. Leaderboard orchestrates the two and enforces validation. No type does more than one thing.

**Open/Closed Principle:** Leaderboard is closed for modification but open for extension through `rankingIndex`. Replacing the backing structure requires writing a new type, not editing existing code. This is the most important design decision in this problem.

**Dependency Inversion Principle:** Leaderboard depends on the `rankingIndex` interface, not on `sortedSliceIndex` directly. High-level business logic (register, score, rank) is decoupled from the low-level data structure.

**Encapsulation:** `registeredAt` is unexported. `mu` is unexported. `players` and `index` are unexported. External callers use the public API; they cannot corrupt internal state directly.

**Composition over Inheritance:** Leaderboard composes a rankingIndex rather than inheriting from a base class. This avoids the fragile base-class problem and makes the dependency explicit.

---

## What is Expected at Each Level

### Junior

A junior candidate is expected to implement RegisterPlayer, AddScore, and GetTopK using a sorted slice or by sorting the map values on each query. They should recognize that two data structures (map and sorted list) are needed and explain why. Error handling should cover the common cases (player not found, duplicate registration). Concurrency is not required at this level but mentioning it is a positive signal.

### Mid-level

A mid-level candidate is expected to define the rankingIndex interface, recognize that the sorted slice is a starting point and explain how to upgrade it, and correctly implement tie-breaking. They should handle concurrency with a RWMutex and explain why both the map and index must be locked together. GetRank should be implemented and correct. Error messages should be specific and use sentinel errors so callers can distinguish failure modes with errors.Is.

### Senior

A senior candidate is expected to design the full system end-to-end, articulate the complexity of each operation before writing a line of code, and voluntarily discuss when to upgrade to a treap and what that change costs in development time. They should lead the conversation toward the distributed design (Redis Sorted Sets, event sourcing for idempotency, segment partitioning) and explain the tradeoffs of each. The interview signal for a senior is that they treat the in-memory implementation as a stepping stone to the HLD discussion, not the final answer.

---

## Class Diagram

```mermaid
classDiagram
    class Leaderboard {
        -mu sync.RWMutex
        -players map~string~Player
        -index rankingIndex
        +NewLeaderboard() Leaderboard
        +RegisterPlayer(id string, name string) error
        +AddScore(id string, delta int64) error
        +SetScore(id string, score int64) error
        +GetScore(id string) int64
        +GetTopK(k int) []Player
        +GetRank(id string) int
        +PlayerCount() int
    }

    class Player {
        +ID string
        +Name string
        +Score int64
        -registeredAt int64
    }

    class rankingIndex {
        <<interface>>
        +Insert(p Player)
        +Remove(id string)
        +TopK(k int) []Player
        +Rank(id string) int
    }

    class sortedSliceIndex {
        -players []Player
        +Insert(p Player)
        +Remove(id string)
        +TopK(k int) []Player
        +Rank(id string) int
    }

    Leaderboard "1" --> "1" rankingIndex : delegates ranking
    Leaderboard --> Player : stores
    sortedSliceIndex ..|> rankingIndex : implements
```

---

## Complete Implementation

```go
// --- errors.go ---
// errors.go defines sentinel errors for the leaderboard package.
// Callers use errors.Is to match these without coupling to error message strings.
package main

import "errors"

var (
	// ErrPlayerAlreadyExists is returned when RegisterPlayer is called with an ID
	// that is already in the registry.
	ErrPlayerAlreadyExists = errors.New("player already exists")

	// ErrPlayerNotFound is returned when an operation references an unknown player ID.
	ErrPlayerNotFound = errors.New("player not found")

	// ErrInvalidInput is returned when a caller passes a logically invalid argument
	// (empty ID, non-positive k, etc.).
	ErrInvalidInput = errors.New("invalid input")
)

// --- player.go ---
// player.go defines the Player value object.
// Player holds identity and score only. All ranking logic lives in rankingIndex.
package main

// Player is a data container. The leaderboard owns ranking; Player does not know its rank.
// registeredAt is unexported because it is a leaderboard-internal tie-breaker,
// not a meaningful field for external callers.
type Player struct {
	ID           string
	Name         string
	Score        int64
	registeredAt int64 // nanosecond Unix timestamp; lower = registered earlier = higher rank on tie
}

// --- ranking_index.go ---
// ranking_index.go defines the rankingIndex interface and its default implementation.
// This is the primary extensibility point: swap sortedSliceIndex for a treap or
// skiplist to get O(log N) updates without changing Leaderboard at all.
package main

import "sort"

// rankingIndex abstracts the data structure that keeps players sorted by score.
// It demonstrates the Open/Closed Principle: Leaderboard is open for extension
// (new index implementations) but closed for modification.
type rankingIndex interface {
	// Insert adds or re-inserts a player in sorted order.
	Insert(p Player)
	// Remove deletes the player with the given ID from the index.
	Remove(id string)
	// TopK returns up to k players starting from the highest score.
	TopK(k int) []Player
	// Rank returns a 1-based rank for the given player ID; 0 means not found.
	Rank(id string) int
}

// sortedSliceIndex maintains a slice in descending score order.
// Insert and Remove are O(N); TopK is O(K) because the slice is pre-sorted.
// Use this for small-to-medium leaderboards or as a baseline in interviews.
type sortedSliceIndex struct {
	players []Player
}

// newSortedSliceIndex returns an empty sortedSliceIndex ready for use.
func newSortedSliceIndex() *sortedSliceIndex {
	return &sortedSliceIndex{players: make([]Player, 0)}
}

// Insert finds the correct position with binary search, then shifts to insert.
// Binary search is O(log N) but the subsequent shift is O(N), so overall is O(N).
// Tie-breaking: a player registered earlier (smaller registeredAt) ranks higher.
func (s *sortedSliceIndex) Insert(p Player) {
	idx := sort.Search(len(s.players), func(i int) bool {
		if s.players[i].Score != p.Score {
			return s.players[i].Score < p.Score
		}
		return s.players[i].registeredAt > p.registeredAt
	})

	s.players = append(s.players, Player{})
	copy(s.players[idx+1:], s.players[idx:])
	s.players[idx] = p
}

// Remove scans linearly for the player and splices them out. O(N).
func (s *sortedSliceIndex) Remove(id string) {
	for i, p := range s.players {
		if p.ID == id {
			s.players = append(s.players[:i], s.players[i+1:]...)
			return
		}
	}
}

// TopK returns a defensive copy of the top k entries so callers cannot mutate the index.
// If k exceeds the number of registered players, all players are returned.
func (s *sortedSliceIndex) TopK(k int) []Player {
	if k > len(s.players) {
		k = len(s.players)
	}
	result := make([]Player, k)
	copy(result, s.players[:k])
	return result
}

// Rank scans linearly and returns a 1-based rank. O(N).
// Returns 0 if the player is not found in the index.
func (s *sortedSliceIndex) Rank(id string) int {
	for i, p := range s.players {
		if p.ID == id {
			return i + 1
		}
	}
	return 0
}

// --- leaderboard.go ---
// leaderboard.go is the public API and orchestration layer.
// It owns the player registry and delegates all ranking to a rankingIndex.
// When requirements change (e.g. switch to treap), only the index changes, not this file.
package main

import (
	"fmt"
	"sync"
	"time"
)

// Leaderboard is the top-level type external callers interact with.
// mu guards both players and index together because a score update must
// atomically remove, modify, and reinsert — a partial update would corrupt the index.
type Leaderboard struct {
	mu      sync.RWMutex
	players map[string]Player
	index   rankingIndex
}

// NewLeaderboard returns a Leaderboard backed by the default sortedSliceIndex.
func NewLeaderboard() *Leaderboard {
	return &Leaderboard{
		players: make(map[string]Player),
		index:   newSortedSliceIndex(),
	}
}

// newLeaderboardWithIndex allows injecting a custom index in tests or benchmarks.
func newLeaderboardWithIndex(idx rankingIndex) *Leaderboard {
	return &Leaderboard{
		players: make(map[string]Player),
		index:   idx,
	}
}

// RegisterPlayer adds a new player with score zero.
// registeredAt is captured here so tie-breaking is determined by registration order.
func (l *Leaderboard) RegisterPlayer(id, name string) error {
	if id == "" || name == "" {
		return fmt.Errorf("%w: id and name must not be empty", ErrInvalidInput)
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if _, exists := l.players[id]; exists {
		return fmt.Errorf("%w: player %q is already registered", ErrPlayerAlreadyExists, id)
	}

	p := Player{
		ID:           id,
		Name:         name,
		Score:        0,
		registeredAt: time.Now().UnixNano(),
	}
	l.players[id] = p
	l.index.Insert(p)
	return nil
}

// AddScore increments a player's score by delta (may be negative to decrease).
// The index is updated atomically: remove old position, then insert new position.
func (l *Leaderboard) AddScore(id string, delta int64) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	p, exists := l.players[id]
	if !exists {
		return fmt.Errorf("%w: %q", ErrPlayerNotFound, id)
	}

	// Remove before mutating so the index is never in an inconsistent state.
	l.index.Remove(id)
	p.Score += delta
	l.players[id] = p
	l.index.Insert(p)
	return nil
}

// SetScore replaces a player's score with an absolute value.
func (l *Leaderboard) SetScore(id string, score int64) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	p, exists := l.players[id]
	if !exists {
		return fmt.Errorf("%w: %q", ErrPlayerNotFound, id)
	}

	l.index.Remove(id)
	p.Score = score
	l.players[id] = p
	l.index.Insert(p)
	return nil
}

// GetScore returns the current score. O(1) because the map is the source of truth.
func (l *Leaderboard) GetScore(id string) (int64, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()

	p, exists := l.players[id]
	if !exists {
		return 0, fmt.Errorf("%w: %q", ErrPlayerNotFound, id)
	}
	return p.Score, nil
}

// GetTopK returns the top k players by score, highest first.
// Returns ErrInvalidInput if k is not positive.
func (l *Leaderboard) GetTopK(k int) ([]Player, error) {
	if k <= 0 {
		return nil, fmt.Errorf("%w: k must be positive, got %d", ErrInvalidInput, k)
	}

	l.mu.RLock()
	defer l.mu.RUnlock()

	return l.index.TopK(k), nil
}

// GetRank returns a player's 1-based rank (rank 1 = highest score).
func (l *Leaderboard) GetRank(id string) (int, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()

	if _, exists := l.players[id]; !exists {
		return 0, fmt.Errorf("%w: %q", ErrPlayerNotFound, id)
	}
	rank := l.index.Rank(id)
	if rank == 0 {
		return 0, fmt.Errorf("internal: player %q is in registry but missing from index", id)
	}
	return rank, nil
}

// PlayerCount returns the total number of registered players.
func (l *Leaderboard) PlayerCount() int {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return len(l.players)
}

// --- main.go ---
// main.go is the composition root and demo entry point.
package main

import (
	"errors"
	"fmt"
)

func main() {
	lb := NewLeaderboard()

	// register is a helper that prints success or the error.
	register := func(id, name string) {
		if err := lb.RegisterPlayer(id, name); err != nil {
			fmt.Printf("REGISTER FAILED %s: %v\n", id, err)
		} else {
			fmt.Printf("Registered: %s (%s)\n", name, id)
		}
	}

	// addScore is a helper that applies a score delta and prints the new total.
	addScore := func(id string, delta int64, label string) {
		if err := lb.AddScore(id, delta); err != nil {
			fmt.Printf("ADD SCORE FAILED (%s, %+d): %v\n", id, delta, err)
		} else {
			score, _ := lb.GetScore(id)
			fmt.Printf("%s scored %+d | total: %d\n", label, delta, score)
		}
	}

	// printTop prints the current top-k leaderboard.
	printTop := func(k int) {
		players, _ := lb.GetTopK(k)
		fmt.Printf("\n--- Top %d ---\n", k)
		for i, p := range players {
			fmt.Printf("  %d. %-10s %d pts\n", i+1, p.Name, p.Score)
		}
	}

	// printRank prints a single player's current rank.
	printRank := func(id, name string) {
		rank, err := lb.GetRank(id)
		if err != nil {
			fmt.Printf("RANK FAILED (%s): %v\n", name, err)
		} else {
			fmt.Printf("%s is currently rank %d\n", name, rank)
		}
	}

	fmt.Println("=== Leaderboard Demo ===")

	// Register four players. All start with score zero.
	register("p1", "Alice")
	register("p2", "Bob")
	register("p3", "Charlie")
	register("p4", "Diana")

	// Duplicate registration must fail.
	register("p1", "Alice Clone")

	// Add scores to produce a clear ranking.
	fmt.Println()
	addScore("p2", 250, "Bob")     // Bob:     250
	addScore("p3", 150, "Charlie") // Charlie: 150
	addScore("p4", 200, "Diana")   // Diana:   200
	addScore("p1", 100, "Alice")   // Alice:   100

	printTop(4)

	// Alice overtakes everyone with +250 (total 350).
	fmt.Println()
	addScore("p1", 250, "Alice") // Alice: 350
	printTop(4)

	// Bob loses 100 (total 150), tying Charlie.
	// Bob registered before Charlie, so Bob ranks above Charlie on tie.
	fmt.Println()
	addScore("p2", -100, "Bob") // Bob: 150, ties with Charlie (150)
	printTop(4)

	fmt.Println()
	printRank("p1", "Alice")
	printRank("p2", "Bob")
	printRank("p3", "Charlie")

	// Query a non-existent player — must return ErrPlayerNotFound.
	fmt.Println()
	_, err := lb.GetRank("ghost")
	if errors.Is(err, ErrPlayerNotFound) {
		fmt.Printf("Expected failure: GetRank(ghost) -> %v\n", err)
	}

	// GetTopK with k larger than player count returns all players (clamped).
	players, _ := lb.GetTopK(10)
	fmt.Printf("\nGetTopK(10) with 4 players returns %d entries (clamped correctly)\n", len(players))
}
```

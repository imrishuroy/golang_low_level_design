# Leaderboard - Whiteboard Session

This document shows exactly what lands on the board during a 45-minute LLD interview.
No running code. No Go syntax. Pure whiteboard marks - boxes, arrows, pseudocode - plus
the one or two sentences to say out loud at each step.

Use `LEADERBOARD_LLD.md` for the full explanation of *why* each decision was made.
Use this doc to practice the *what* and *how fast*.

---

## Step 1 - Requirements (~5 min)

Write these verbatim. Mark out-of-scope explicitly - it signals discipline.

```
Clarifying questions:
  - AddScore: cumulative (+=) or replace (=)?   → Both. Need AddScore and SetScore.
  - Can scores go negative?                     → Yes. Signed integer.
  - Tie-breaking?                               → Earlier registration ranks higher.
  - GetTopK with fewer than K players?          → Clamp to player count. No error.
  - Thread safety?                              → Yes. Multiple goroutines.
  - GetRank for unknown player?                 → Return error (not 0).

Requirements:
1. RegisterPlayer(id, name): add player with score 0; error if already registered.
2. AddScore(id, delta): increment score by delta (may be negative).
3. SetScore(id, score): replace score with absolute value.
4. GetScore(id): return player's score; O(1); error if not found.
5. GetTopK(k): top k by score, highest first; clamp to player count.
6. GetRank(id): 1-based rank; error if player not found.
7. All operations thread-safe.
8. Tie-breaking: equal scores ordered by registration time, earlier first.

Out of scope:
- Persistence / crash recovery
- Distributed leaderboard (mention Redis Sorted Sets as extension)
- Regional / segmented leaderboards (mention as extension)
- Score history / audit log
- Player deletion
```

**Say:** "My two design signals: (1) I need O(1) score reads AND O(K) top-K reads -
one data structure can't do both. I'll use two: a hash map for O(1) lookup and a
sorted index for ranking. (2) The ranking data structure should be swappable as scale
grows - that's the Strategy Pattern / rankingIndex interface."

---

## Step 2 - Entities (~3 min)

Scan requirements for meaningful nouns. Apply the filter test.

```
Filter test:
  Does it own changing state or enforce a rule? → class
  Is it just data attached to something else?   → field on that class

Nouns:
  leaderboard  → class  (Leaderboard - orchestrator, enforces all rules)
  player       → class  (Player - data holder: id, name, score, registeredAt)
  ranking      → NOT a class (a derived view, not a first-class entity)
  score        → NOT a class (an int64 field on Player)

Additional design entities:
  rankingIndex → interface  (the pluggable ranked data structure)
  sortedSliceIndex → class  (default implementation: sorted slice)
```

**Key insight - two data structures:**
"One data structure cannot serve both access patterns.
  - GetScore needs O(1) lookup by ID → hash map (players map).
  - GetTopK needs O(K) range scan → sorted index.
When two operations need fundamentally different access patterns, that's the signal
to separate them. The map is the source of truth for scores; the index is a derived
sorted projection."

**Key insight - rankingIndex as interface:**
"I'll define rankingIndex as a 4-method interface. When the interviewer asks 'what if
you have 10 million players?', I say: replace sortedSliceIndex with a treap. Leaderboard
doesn't change. That's Open/Closed applied directly."

---

## Step 3 - Relationships (~3 min)

```
┌──────────────────────────────────────────────────┐
│                   Leaderboard                    │
│  mu      → RWMutex  (guards both map+index)      │
│  players → map[id → Player]                      │
│  index   → rankingIndex  ← interface             │
└───────────────┬──────────────────────────────────┘
                │ composes-a                │ has-many
                ▼                           ▼
       ┌────────────────┐           ┌────────┐
       │  rankingIndex  │           │ Player │
       │  «interface»   │           │        │
       └────────┬───────┘           └────────┘
                │ implements
                ▼
       ┌────────────────────┐
       │  sortedSliceIndex  │
       │  players → []Player│  sorted descending by score
       │  (tie: registeredAt│  ascending - earlier = higher rank)
       └────────────────────┘

Extension: treapIndex implements rankingIndex   ← O(log N) all ops
Extension: redisIndex implements rankingIndex   ← distributed
```

**Say:** "The leaderboard locks both the map and the index together as one unit.
A score update is three steps: remove from index, mutate score in map, reinsert.
If I locked them separately, a concurrent reader could see a new score with an old rank.
That's a correctness bug, not just a race condition."

---

## Step 4 - Class Outlines (~10 min)

Write State + Behavior for each class. Use plain notation.

```
┌──────────────────────────────────────────────────────────┐
│ Leaderboard  (orchestrator)                              │
│ ──────────────────────────────────────────────────────── │
│ State:                                                   │
│   mu      → RWMutex  (guards players + index atomically) │
│   players → map[id → Player]  ← O(1) score lookup       │
│   index   → rankingIndex      ← swappable interface     │
│ ──────────────────────────────────────────────────────── │
│ Behavior:                                                │
│   NewLeaderboard() → *Leaderboard                        │
│   RegisterPlayer(id, name) → error                       │
│   AddScore(id, delta) → error                            │
│   SetScore(id, score) → error                            │
│   GetScore(id) → (int64, error)                          │
│   GetTopK(k) → ([]Player, error)                         │
│   GetRank(id) → (int, error)                             │
│   PlayerCount() → int                                   │
└──────────────────────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────┐
│ «interface» rankingIndex                                 │
│ ──────────────────────────────────────────────────────── │
│   Insert(player)                                         │
│   Remove(id)                                             │
│   TopK(k) → []Player                                     │
│   Rank(id) → int   ← 1-based; returns 0 if not found    │
│ ──────────────────────────────────────────────────────── │
│ Implementations:                                         │
│   sortedSliceIndex  → []Player sorted desc  O(N) updates │
│   (treapIndex)      → augmented BST         O(log N) all │
│   (redisIndex)      → Redis Sorted Sets     distributed  │
└──────────────────────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────┐
│ sortedSliceIndex                                         │
│ ──────────────────────────────────────────────────────── │
│ State:                                                   │
│   players → []Player  sorted: desc score, asc registeredAt│
│ ──────────────────────────────────────────────────────── │
│ Behavior:                                                │
│   Insert(p)    → binary search position + slice shift    │
│   Remove(id)   → linear scan + splice                    │
│   TopK(k)      → clamp k, copy players[:k]  O(K)        │
│   Rank(id)     → linear scan, return i+1  O(N)          │
└──────────────────────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────┐
│ Player  (data holder - no game logic)                    │
│ ──────────────────────────────────────────────────────── │
│ State:                                                   │
│   ID           → string  (map key, unique)               │
│   Name         → string  (display)                       │
│   Score        → int64   (signed - allows decrements)    │
│   registeredAt → int64   (nanoseconds; unexported)       │
│ ──────────────────────────────────────────────────────── │
│ Behavior: none. Pure data record.                        │
└──────────────────────────────────────────────────────────┘
```

**Say for registeredAt unexported:** "It's a leaderboard-internal tie-breaker. External
callers have no business depending on registration timestamps. Unexported = encapsulated."

---

## Step 5 - Pseudocode (~10 min)

Implement 3 key methods. Write in plain pseudocode - no types, no imports.
Happy path first, then edge cases.

### Leaderboard.AddScore  (the core update - most important)

```
AddScore(id, delta):
    lock()                           // write lock - covers map + index together
    // defer unlock - releases on ALL return paths, including the early error return
    p = players[id]
    if not found: return ErrPlayerNotFound

    index.Remove(id)                 // remove BEFORE mutating - prevents duplicate entry in index
    p.Score += delta                 // mutate the copy
    players[id] = p                  // write back to map
    index.Insert(p)                  // insert at new score position
    unlock()
```

**Edge cases to say out loud:**
- Player not found → error before touching index. No partial update.
- Negative delta → score decreases; reinserted at lower rank. Same code path.
- Delta zero → no-op in practice, but still remove+reinsert. Acceptable; could short-circuit.

**Why remove BEFORE mutating:**
"The critical invariant is: exactly one entry per player in the index at all times.
Remove, then insert - never two inserts. If I forgot the Remove, the player would have
two entries: the old score position AND the new one. The index's Remove finds by ID,
not by score, so it works correctly regardless of when the score changes in the map.
The score value at removal time doesn't matter - only the ID matters for finding the entry."

---

### sortedSliceIndex.Insert  (binary search + tie-breaking)

```
Insert(p):
    // Find the first position where the existing player should rank BELOW p.
    // "Below" = lower score, or same score but registered LATER (higher registeredAt).
    idx = binarySearch(len(players), func(i):
        if players[i].Score != p.Score:
            return players[i].Score < p.Score          // strictly lower score → after p
        return players[i].registeredAt > p.registeredAt // same score, later registration → after p
    )
    // Insert p at idx: shift everything from idx rightward by one
    append zero to players
    copy players[idx+1:] from players[idx:]
    players[idx] = p
```

**Say:** "Binary search gives me the insertion point in O(log N). The slice shift is O(N),
so total Insert is O(N). For 10 million players that's unacceptable - that's when I'd
swap to a treap with O(log N) insert. The interface means that swap touches zero Leaderboard code."

**Tie-breaking note:** "Earlier registeredAt = lower timestamp value = ranks HIGHER.
My comparator returns true when an existing player should come AFTER p. Same score,
later registration (higher registeredAt) → that player ranks lower → returns true (should come after p)."

---

### Leaderboard.GetTopK  (read path - defensive copy)

```
GetTopK(k):
    if k <= 0: return ErrInvalidInput
    rlock()                           // read lock - concurrent reads safe
    result = index.TopK(k)            // clamping lives inside TopK, not here
    runlock()
    return result, nil

// sortedSliceIndex.TopK (the implementation that does the actual clamping):
TopK(k):
    if k > len(players): k = len(players)   // clamp - Leaderboard doesn't do this
    result = make([]Player, k)
    copy(result, players[:k])
    return result
```

**Edge cases to say out loud:**
- k=0 → error immediately (before acquiring lock).
- k > player count → clamp to available players. No error.
- Concurrent AddScore → write lock in AddScore blocks concurrent rlock until done.

**Why defensive copy in TopK:**
"I return a copy, not a slice of the internal array. Returning the internal slice would
let callers mutate the index through the slice - breaking encapsulation and causing
silent data corruption. Copy is cheap for small K."

---

## Step 6 - Verification Trace (~3 min)

Setup: register 4 players in order: Alice (p1), Bob (p2), Charlie (p3), Diana (p4). All start at score 0.
Initial index: [Alice:0, Bob:0, Charlie:0, Diana:0]  (tie-broken by registration order)

```
Step 1: AddScore("p2", 250)  → Bob score=250
  Remove Bob (from pos 1, score 0).
  Bob.Score = 250.
  Insert: 250 > 0 → Bob goes before all 0-score players.
  Index: [Bob:250, Alice:0, Charlie:0, Diana:0]

Step 2: AddScore("p3", 150)  → Charlie score=150
  Remove Charlie (from pos 2, score 0).
  Charlie.Score = 150.
  Insert: 150 > 0, 150 < 250 → Charlie between Bob and Alice.
  Index: [Bob:250, Charlie:150, Alice:0, Diana:0]

Step 3: AddScore("p4", 200)  → Diana score=200
  Remove Diana (from pos 3, score 0).
  Diana.Score = 200.
  Insert: 200 > 150, 200 < 250 → Diana between Bob and Charlie.
  Index: [Bob:250, Diana:200, Charlie:150, Alice:0]

Step 4: AddScore("p1", 100)  → Alice score=100
  Remove Alice (from pos 3, score 0).
  Alice.Score = 100.
  Insert: 100 < 150 → Alice after Charlie.
  Index: [Bob:250, Diana:200, Charlie:150, Alice:100]

Step 5: GetTopK(2) → [Bob:250, Diana:200]. GetRank("p1") → 4.

Step 6: AddScore("p2", -100)  → Bob score=150. Ties with Charlie.
  Remove Bob (from pos 0, score 250).
  Bob.Score = 150.
  Tie-break: Bob.registeredAt < Charlie.registeredAt (Bob registered first) → Bob ranks higher.
  Insert: Bob goes before Charlie.
  Index: [Diana:200, Bob:150, Charlie:150, Alice:100]
```

**Check:** "Remove-before-insert kept index consistent through every update. ✓
Negative delta (Step 6) moved Bob down without corrupting other entries. ✓
Tie-break: Bob registered before Charlie → Bob rank 2, Charlie rank 3. ✓
GetTopK(2) would return [Diana:200, Bob:150] after Step 6. ✓"

---

## Step 7 - Extensibility (~5 min)

| Follow-up | What changes | What stays the same |
|---|---|---|
| Replace sorted slice with treap (O(log N)) | New `treapIndex` struct implementing `rankingIndex`. Pass to `NewLeaderboard`. | Leaderboard, all public API, all business rules unchanged. |
| Distributed leaderboard (Redis Sorted Sets) | New `redisIndex` wrapping Redis client, satisfying `rankingIndex`. ZADD/ZREM/ZRANGE/ZREVRANK map 1:1. | Leaderboard unchanged. |
| Regional / segmented leaderboard | `SegmentedLeaderboard` holds one Leaderboard per region + one global. AddScore routes to both. | Each Leaderboard is independent. No changes inside. |
| Idempotent score updates (prevent double-counting) | Add `lastEventID` to Player and check in AddScore. Only Player and AddScore change. | Index logic unchanged. |
| Score decrease (already supported) | Already handled - `AddScore` accepts negative delta. Remove-then-reinsert works identically. | Nothing changes. |
| Complexity upgrade table | Insert/Remove: O(N) → O(log N) with treap. GetRank: O(N) → O(log N) with augmented BST. TopK: O(K) stays O(K). | All complexity improvements are behind the rankingIndex interface. |

**Data structure tradeoff to have ready:**

| Structure | Update | TopK | GetRank | When to use |
|---|---|---|---|---|
| Sorted slice | O(N) | O(K) | O(N) | < 100K players |
| Treap / skiplist | O(log N) | O(K) | O(log N) | 100K–10M players |
| Redis Sorted Set | O(log N) | O(K) | O(log N) | Multiple servers |
| Max-heap + position map | O(log N) | O(K log N) | O(N) | High TopK reads, rare GetRank |

---

## Step 8 - Interviewer Follow-up Questions

| Follow-up | Expected discussion |
|---|---|
| What if scores can decrease? | No change needed. `AddScore` accepts negative deltas. Remove old position, decrement score, reinsert at new (lower) rank. Same code path. |
| What if two players have equal scores? | Deterministic tie-breaker already built in. Earlier registration ranks higher - implemented via `registeredAt` comparison in `sortedSliceIndex.Insert`. |
| How do you get a player's rank? | `GetRank(id)` does a linear scan of the sorted index. For O(log N) rank queries, replace `sortedSliceIndex` with an augmented balanced BST (each node stores subtree size). |
| What if we need top 100 only and have millions of players? | For batch top-K queries: a max-heap of size K gives O(N log K). The current sorted index is O(K) for top-K reads (copy first K entries) but O(N) inserts (linear scan). Choose based on update-to-read ratio. |
| How do you make it thread-safe? | Already done: `sync.RWMutex` on `Leaderboard`. Write lock for `RegisterPlayer`, `AddScore`, `SetScore`. Read lock for `GetScore`, `GetTopK`, `GetRank`, `PlayerCount`. Map + index are both guarded by the same lock - they must move together. |
| What if millions of score updates arrive? | Batch updates: collect deltas in a queue; apply in bulk under one write lock. Or shard the leaderboard by player-ID prefix. For extreme scale, use Redis Sorted Sets (ZADD/ZRANGE). |
| What if the service runs on multiple servers? | Redis Sorted Sets with `ZADD` (upsert) and `ZREVRANGE` (top-K). The in-process design becomes a cache layer or a single-shard fallback. |
| What if Redis goes down? | Persistence: RDB snapshots or AOF logging. Replication: sentinel or cluster mode. Recovery: re-seed from the persistent log on restart. |
| What if score updates are duplicated (at-least-once delivery)? | Simple approach: add `lastEventID` to `Player`; `AddScore` skips if the incoming ID matches. Handles single-producer dedup. Robust approach: a global processed-ID set handles out-of-order multi-producer delivery but uses more memory. |
| What if we need global and regional rankings? | Separate `Leaderboard` instances per region. A `GlobalLeaderboard` aggregates by merging sorted indices or by running a merge-sort across region top-Ks. |

---

## Step 9 - The Most Important Extension: Concurrency

For an in-memory Go implementation, the first improvement is a `sync.RWMutex`.

```
type Leaderboard struct {
    mu      sync.RWMutex
    players map[string]Player
    index   rankingIndex   // sortedSliceIndex or future treap/BST
}
```

- **`AddScore` and `SetScore`:** `Lock()` - covers existence check, Remove from index, score mutation, map write-back, Insert to index. All five steps under one lock so a concurrent reader never sees a player with a new score but an old rank.
- **`RegisterPlayer`:** `Lock()` - inserts into both map and index atomically.
- **`GetScore`, `GetTopK`, `GetRank`, `PlayerCount`:** `RLock()` - multiple goroutines can read in parallel.
- **Why lock map + index together:** a concurrent `GetTopK` between Remove and Insert would see the player missing from the index entirely. The lock must span the full Remove → mutate → Insert sequence.
- **Scaling beyond one mutex:** shard by `hash(playerID) % N`. Each shard has its own `Leaderboard` instance. `GetTopK` merges the top-K from each shard with a min-heap - O(K log N_shards).

---

## Whiteboard Summary (what's on the board when time is called)

```
  REQUIREMENTS          ENTITIES + RELATIONSHIPS       CLASS OUTLINES
  ─────────────         ──────────────────────────     ─────────────────
  8 bullet list         Leaderboard → map+index        State + Behavior per class
  Out-of-scope list     rankingIndex «interface»        Complexity per method
  Clarifying questions  sortedSliceIndex (default)     RWMutex noted + why

  PSEUDOCODE                VERIFICATION TRACE
  ─────────────             ──────────────────
  AddScore (core update)    4 players, 6 steps
  sortedSliceIndex.Insert   Tie-break verification
  GetTopK (read path)       Negative delta trace
```

---

## Phrases to have ready

| Moment | What to say |
|---|---|
| Opening | "Before drawing: AddScore = cumulative or replace? Can scores go negative? How does tie-breaking work? Do I need thread safety? Each answer changes the class design." |
| Explaining two data structures | "One structure can't serve both. GetScore needs O(1) by ID - that's a hash map. GetTopK needs a sorted scan - that's the index. When two operations need fundamentally different access patterns, that's the signal to separate them." |
| Introducing rankingIndex interface | "I'll define rankingIndex as a 4-method interface. When you ask 'what about 10 million players?', I say: replace sortedSliceIndex with a treap. Leaderboard doesn't change. That's the Open/Closed Principle applied directly." |
| Why RWMutex guards both map and index | "A score update is three steps: remove from index, mutate in map, reinsert into index. If I locked them separately, a concurrent reader could see a new score in the map but the old rank position in the index. That's a correctness bug. Lock both together - readers see either the fully old state or the fully new state." |
| Remove before insert in AddScore | "I remove before mutating so the index never has two entries for the same player. The index's Remove scans linearly for the player's ID - it does not use the score value at all, so the removal is correct regardless of when the score field changes in the map. The invariant is: remove first, insert once at the new position. If I forgot Remove, the player would have two sorted entries." |
| Binary search tie-breaking | "My comparator returns true when an existing player should come AFTER the new one. Same score, later registration (higher nanosecond timestamp) → lower rank → returns true. Earlier registration ranks higher - the first registered player wins ties." |
| Defensive copy in TopK | "I return a copy of the first K entries. Returning the internal slice would let callers mutate the index through the returned slice - breaking encapsulation. For small K, the copy is negligible." |
| Treap upgrade | "GetRank on the sorted slice is O(N) - a linear scan. With an augmented treap, each node stores its subtree size. Rank = subtreeSize(rightChild) + 1. That gives O(log N) rank without changing any public API." |
| Redis extension | "Redis Sorted Sets map 1:1: ZADD for insert/update, ZREM for remove, ZRANGE BYSCORE REV for TopK, ZREVRANK for GetRank. I'd write a redisIndex that satisfies rankingIndex. Leaderboard and all business logic are untouched." |
| When time runs out | "I haven't implemented SetScore or the full treap. SetScore is identical to AddScore except the mutation is `p.Score = score` instead of `p.Score += delta` - same remove/insert pattern. The treap upgrade is behind the interface: add a treapIndex struct and pass it at construction. No other code changes." |

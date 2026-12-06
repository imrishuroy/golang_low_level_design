# LRU Cache with TTL LLD

## Understanding the Problem

An LRU (Least Recently Used) Cache is a fixed-capacity key-value store. When the cache is full and a new entry must be inserted, the entry that was least recently read or written is evicted. TTL (time-to-live) adds expiry: an entry older than its TTL is treated as absent, regardless of its LRU position.

The challenge is making every operation — Get, Put, eviction — O(1). A map alone is O(1) for lookup but O(n) to find and remove the LRU entry. The solution is to combine a hash map with a doubly linked list that keeps entries ordered by recency.

---

## Requirements

### Clarifying Questions

**Q: What happens to LRU ordering on a Get?**
A: A hit promotes the entry to most-recently-used (MRU). A miss (including an expired entry) does not affect ordering.

**Q: What happens on a Put for a key that already exists?**
A: The entry is updated in place and promoted to MRU. The TTL is reset to the new value.

**Q: What happens when the cache is full and a new key is inserted?**
A: The least recently used entry is evicted before the new entry is inserted.

**Q: How is TTL enforced?**
A: Lazily in Get (the entry is removed when first accessed after expiry) and proactively by an optional background goroutine that scans for expired entries at a configurable interval.

**Q: Does the cache need to be thread-safe?**
A: Yes. Concurrent Gets and Puts must not corrupt the map or the linked list.

**Q: What are the key/value type constraints?**
A: Keys must be `comparable` (required to use as map keys). Values can be any type.

```
Final Requirements:
1. Fixed capacity; evict the LRU entry when full.
2. Get(key) returns the value and promotes the entry to MRU. Expired entries are misses.
3. Put(key, value, ttl) inserts or updates. Update promotes to MRU and resets TTL.
4. TTL is per-entry. Zero or negative TTL means the entry never expires.
5. Optional background cleanup removes entries that expire without being read.
6. Thread-safe for concurrent access.
7. Generic: LRUCache[K comparable, V any].
```

---

## Core Entities and Relationships

| Entity | Type | Responsibility |
|--------|------|----------------|
| `LRUCache[K, V]` | Struct (exported) | Owns capacity, map, list; enforces eviction and TTL |
| `node[K, V]` | Struct (unexported) | One list node: stores key, value, expiry, and list pointers |
| `K` | Type parameter | Cache key; must be `comparable` for map use |
| `V` | Type parameter | Cache value; unconstrained |

```
+---------------------------------------+
|         LRUCache[K, V]               |
|  - mu        sync.Mutex              |
|  - cap       int                     |
|  - closeOnce sync.Once               |
|  - items     map[K]*node[K,V]        |
|  - head      *node   (sentinel, MRU) |
|  - tail      *node   (sentinel, LRU) |
|  - done      chan struct{}            |
+---------------------------------------+
              |
              | items map stores pointers to list nodes
              v
+---------------------------------------+
|           node[K, V]                 |
|  - key    K                          |
|  - value  V                          |
|  - expiry time.Time                  |
|  - prev   *node[K, V]                |
|  - next   *node[K, V]                |
+---------------------------------------+

Invariant: head.next is MRU. tail.prev is LRU.
           head <-> [MRU] <-> ... <-> [LRU] <-> tail
```

The map and the list are two views of the same set of entries. Every node in the list has a corresponding map entry pointing to it, and every map entry has a corresponding list node. They are always in sync.

---

## Class Design

### node[K, V]

**State derivation:**

| Field | Why it exists |
|-------|--------------|
| `key K` | Stored so that `evictLRU` can delete the map entry in O(1) without scanning the map |
| `value V` | The cached data |
| `expiry time.Time` | Zero value (`time.Time{}`) means no expiry. `isExpired` returns false when expiry is zero, so no extra boolean flag is needed |
| `prev, next *node` | Doubly linked list pointers for O(1) insert, remove, and reorder |

```go
func (n *node[K, V]) isExpired() bool {
    return !n.expiry.IsZero() && time.Now().After(n.expiry)
}
```

> **Design insight:** The zero value of `time.Time` is January 1, year 1. `IsZero()` is the natural way to express "no expiry" without a separate boolean. If you used `expiry int64` (Unix milliseconds), you'd need a sentinel value like `-1` to mean "no expiry" and document that convention. The zero value of `time.Time` is self-documenting.

### LRUCache[K, V]

**State derivation:**

| Field | Access | Why |
|-------|--------|-----|
| `mu sync.Mutex` | Private | Guards both `items` and the list; they must stay in sync, so one lock covers both |
| `cap int` | Private | Capacity is fixed at construction; callers never read it directly |
| `closeOnce sync.Once` | Private | Prevents double-close panic on the `done` channel |
| `items map[K]*node[K,V]` | Private | Direct write would let callers insert a node without updating the list, corrupting the invariant |
| `head *node[K,V]` | Private | Sentinel; must never be unlinked or overwritten by a caller |
| `tail *node[K,V]` | Private | Sentinel; same reason |
| `done chan struct{}` | Private | Shutdown signal between `New` and `Close`; callers must not close it directly |

> **Bad:** `type LRUCache struct { Items map[string]interface{} }` — public map lets callers insert keys without touching the list, breaking LRU ordering silently.
>
> **Good:** All fields private; Get and Put are the only entry points. The map and list invariant is maintained inside every method.

**Sentinel nodes — why they matter:**

> **Bad:** Tracking `head` and `tail` as the actual first and last real nodes. Every insert must check "is this the first node?" and every remove must check "is this the last node?" — four special cases.
>
> **Good:** Two permanent dummy nodes (`head` and `tail`) that never hold data. Every real node always has a `prev` and a `next`. `pushFront` and `unLink` need zero nil checks. The list is never truly empty — it always has at least `head <-> tail`.

**Method derivation:**

| Method | Signature | Why |
|--------|-----------|-----|
| `New` | `(capacity int, cleanUpInterval time.Duration) *LRUCache[K,V]` | Constructor validates capacity; sets up sentinels and optional background cleaner |
| `Get` | `(key K) (V, bool)` | Returns value + found; promotes to MRU; lazy expiry on miss |
| `Put` | `(key K, value V, ttl time.Duration)` | Insert or update; evicts LRU if full |
| `Delete` | `(key K)` | Explicit removal; no-op if absent |
| `Len` | `() int` | Current entry count (may include expired entries not yet cleaned) |
| `Close` | `()` | Stops the background goroutine; safe to call multiple times |
| `pushFront` | `(n *node)` | Private; inserts `n` right after `head` (MRU) |
| `unLink` | `(n *node)` | Private; detaches `n` from the list; does not touch the map |
| `evictLRU` | `()` | Private; removes `tail.prev` from list and map |
| `deleteExpired` | `()` | Private; full scan for expired entries; called by background goroutine |

> **Design insight:** `evictLRU` is called by `Put` before inserting the new node, not after. If you inserted first and then evicted, a buggy eviction could remove the node you just inserted. Evict first; the new node is never at risk.

**Two-lock question — why not separate locks for map and list?**

The map and the list must always be in sync. If you acquired map-lock and list-lock separately, the window between the two acquisitions would allow another goroutine to see inconsistent state (node in list but not in map, or vice versa). One mutex covering both eliminates that window entirely.

### Final Class Design

```
+----------------------------------------------+
| LRUCache[K comparable, V any]               |
+----------------------------------------------+
| - mu        sync.Mutex                       |
| - cap       int                              |
| - closeOnce sync.Once                        |
| - items     map[K]*node[K, V]                |
| - head      *node[K, V]                      |
| - tail      *node[K, V]                      |
| - done      chan struct{}                     |
+----------------------------------------------+
| + New(capacity, cleanUpInterval) *LRUCache   |
| + Get(key K) (V, bool)                       |
| + Put(key K, value V, ttl time.Duration)     |
| + Delete(key K)                              |
| + Len() int                                  |
| + Close()                                    |
| - pushFront(n *node[K, V])                   |
| - unLink(n *node[K, V])                      |
| - evictLRU()                                 |
| - deleteExpired()                            |
+----------------------------------------------+

+----------------------------------------------+
| node[K, V]  (unexported)                    |
+----------------------------------------------+
| - key    K                                   |
| - value  V                                   |
| - expiry time.Time                           |
| - prev   *node[K, V]                         |
| - next   *node[K, V]                         |
+----------------------------------------------+
| - isExpired() bool                           |
+----------------------------------------------+
```

---

## Implementation

### O(1) proof

Every public operation is O(1):

| Operation | Map step | List step | Total |
|-----------|----------|-----------|-------|
| Get (hit) | O(1) lookup | O(1) unLink + O(1) pushFront | O(1) |
| Get (miss / expired) | O(1) lookup + O(1) delete | O(1) unLink (expired) | O(1) |
| Put (existing key) | O(1) lookup | O(1) unLink + O(1) pushFront | O(1) |
| Put (new key, not full) | O(1) insert | O(1) pushFront | O(1) |
| Put (new key, full) | O(1) delete + O(1) insert | O(1) unLink (evict) + O(1) pushFront | O(1) |

The O(1) guarantee depends on the sentinel invariant. Without sentinels, unLink for the first or last node requires special-case pointer updates — still O(1) but with branch complexity that is easy to get wrong.

### Get step-by-step

The ordering of operations in `Get` matters:

1. Acquire the lock — prevents any concurrent Put from modifying the list between lookup and promote.
2. Look up `items[key]` — O(1) map access.
3. If not found, return immediately — no list work needed.
4. If found but expired: `unLink` the node, `delete items[key]`, return miss. This is lazy expiry — the entry is cleaned up at the first access after expiry.
5. If found and valid: `unLink` the node (remove from current position), `pushFront` (re-insert at MRU). Return value.

```
// Get -- labeled pseudocode
func Get(key):
    lock mu
    defer unlock mu

    node = items[key]
    if not found: return zero, false

    if node.isExpired():
        unLink(node)
        delete items[key]
        return zero, false       // lazy expiry

    unLink(node)
    pushFront(node)              // promote to MRU
    return node.value, true
```

### Put step-by-step

1. Acquire the lock.
2. Check if key already exists. If so, update the node in place (value, expiry), unLink, pushFront. Return. This avoids creating a new node and leaking the old one.
3. If key is new and cache is at capacity: `evictLRU()` first, then insert.
4. Create new node, insert into `items` map, `pushFront`.

```
// Put -- labeled pseudocode
func Put(key, value, ttl):
    lock mu
    defer unlock mu

    if key in items:
        n = items[key]
        n.value = value
        n.expiry = now + ttl if ttl > 0 else zero
        unLink(n)
        pushFront(n)
        return

    if len(items) >= cap:
        evictLRU()

    node = {key, value, expiry: now+ttl if ttl>0 else zero}
    items[key] = node
    pushFront(node)
```

### TTL design — lazy vs. proactive

Two complementary strategies:

**Lazy (in Get):** When a key is accessed and found to be expired, it is silently removed and a miss is returned. Zero extra work for entries that are still valid. Stale entries accumulate if they are never read.

**Proactive (background goroutine):** `deleteExpired` scans every entry and removes expired ones. It holds `mu` for the entire scan (O(n)), which blocks all other operations briefly. This is acceptable for typical cache sizes. The goroutine runs at the interval passed to `New`; pass `0` to disable it entirely.

> **Why both?** Lazy expiry alone is sufficient for correctness, but stale entries that are never read consume memory indefinitely. The background cleaner is a memory-management optimization, not a correctness requirement.

### Close and sync.Once

```go
func (l *LRUCache[K, V]) Close() {
    l.closeOnce.Do(func() {
        close(l.done)
    })
}
```

`close(ch)` panics if called on an already-closed channel. `sync.Once` guarantees the closure runs exactly once, making `Close` safe to call from multiple goroutines or multiple times without risk. The background goroutine's select loop exits when `done` is closed:

```
select {
case <-ticker.C:
    deleteExpired()
case <-l.done:
    ticker.Stop()
    return
}
```

---

## Verification

Trace with capacity = 3, entries "a", "b", "c", "d":

```
Put("a", 1, 10s) -> head <-> a <-> tail
Put("b", 2, 10s) -> head <-> b <-> a <-> tail
Put("c", 3, 10s) -> head <-> c <-> b <-> a <-> tail  (full)

Get("a")  -> a promoted to MRU
           head <-> a <-> c <-> b <-> tail

Put("d", 4, 10s) -> full: evictLRU removes b (tail.prev)
                   delete items["b"]
                   head <-> d <-> a <-> c <-> tail

Get("b")  -> not in items -> (zero, false)   CORRECT (evicted)
Get("d")  -> (4, true)                       CORRECT (MRU)

TTL check:
Put("tmp", 99, 50ms) -> head <-> tmp <-> d <-> a <-> tail  (c evicted)
sleep 100ms
Get("tmp") -> isExpired() == true
           -> unLink(tmp), delete items["tmp"]
           -> (zero, false)                  CORRECT (expired)

Update existing:
Put("a", 100, 10s) -> a found in items; update value=100, reset TTL
                     unLink(a), pushFront(a)
                     head <-> a <-> d <-> tail  (MRU after update)

Check: map and list are always in sync after every operation.
       evictLRU always removes tail.prev (true LRU) using the stored key for map delete.
       Expired entries are removed at first access; background cleaner handles the rest.
```

---

## Extensibility

**Q: How would you support a maximum memory budget (bytes) instead of entry count?**
A: Add a `maxBytes int64` field and a `sizeOf func(K, V) int64` callback. Track `currentBytes`. `evictLRU` loops until `currentBytes <= maxBytes`. Everything else is unchanged.

**Q: How would you support LFU eviction instead of LRU?**
A: Introduce an `EvictionPolicy` interface with `Touch(key)`, `Evict() key`, `Add(key)`, and `Remove(key)` methods. `LRUPolicy` wraps the doubly linked list. `LFUPolicy` uses a min-heap or frequency buckets. `LRUCache` delegates all ordering decisions to the policy.

**Q: How would you notify callers when an entry is evicted?**
A: Add an `onEvict func(K, V)` field to `LRUCache`, set via a constructor option. `evictLRU` calls it after removing the node. The callback runs with the lock held, so it must be fast (or dispatch to a channel).

**Q: How would you make the cleanup scan non-blocking?**
A: Scan in batches: each background tick removes at most N expired entries, then releases the lock. This bounds the time `mu` is held by the cleaner. Remaining expired entries are cleaned on the next tick.

**Q: How would you add a Get that renews the TTL on access?**
A: `Get` already has the node. Add a `renewOnAccess bool` flag to `LRUCache`. If set, update `node.expiry = time.Now().Add(ttl)` after promoting to MRU. The challenge is knowing what `ttl` to renew with — store the original TTL on the node.

---

## What is Expected at Each Level

**Junior:** Implements a map-only cache. `Get` is O(1) but `Put` eviction is O(n) (iterate the map to find the oldest entry). No TTL. No thread safety. Uses a timestamp field on the value struct to approximate "oldest", but misses that "oldest by insertion" is not the same as "least recently used".

**Mid-level (SDE2):** Combines a map with a doubly linked list. Gets O(1) eviction. Uses a mutex for thread safety. Handles TTL with per-entry expiry timestamps. Introduces lazy expiry in Get. Writes tests for eviction order, TTL expiry, concurrent access. Can explain why the node stores its key.

**Senior:** All of the above, plus: names the sentinel node pattern and explains why it eliminates special cases. Explains the two-strategy TTL design (lazy + proactive) and the trade-off between background scan granularity and lock hold time. Discusses the `sync.Once` necessity for `Close`. Proposes the `EvictionPolicy` interface abstraction when asked about LFU. Asks the clarifying question about whether capacity is by count or by bytes before designing the struct.
---

## Class Diagram

```mermaid
classDiagram
    class LRUCache~K comparable V any~ {
        -mu sync.Mutex
        -cap int
        -closeOnce sync.Once
        -items map~K~ node~K V~
        -head node~K V~
        -tail node~K V~
        -done chan struct
        +Get(key K) (V, bool)
        +Put(key K, value V, ttl Duration)
        +Delete(key K)
        +Len() int
        +Close()
        -unLink(n node)
        -pushFront(n node)
        -evictLRU()
        -startCleanUp(interval Duration)
        -deleteExpired()
    }
    class node~K comparable V any~ {
        +key K
        +value V
        +expiry time.Time
        +prev node~K V~
        +next node~K V~
        +isExpired() bool
    }
    LRUCache~K V~ "1" --> "0..*" node~K V~ : items map + doubly-linked list
```

---

## Complete Implementation

### cache/lru_cache.go
```go
package cache

import (
	"sync"
	"time"
)

// node is one entry in the cache. It is also one link in a doubly linked list
// that keeps entries ordered by how recently they were used.
//
// Generics let the same code work with any key and value type.
// K must be `comparable` because it is used as a map key (needs ==).
type node[K comparable, V any] struct {
	key    K // stored so that on eviction we know which map entry to delete
	value  V
	expiry time.Time // zero value means no expiry
	prev   *node[K, V]
	next   *node[K, V]
}

// isExpired reports whether the entry has passed its TTL.
// An entry with a zero expiry was stored without a TTL, so it never expires.
func (n *node[K, V]) isExpired() bool {
	return !n.expiry.IsZero() && time.Now().After(n.expiry)
}

// LRUCache is a thread-safe cache that evicts the least recently used entry
// when full, and optionally expires entries after a TTL.
//
// How it works: the map gives O(1) lookup by key, and the linked list gives
// O(1) "move to most recently used" and "remove least recently used".
// Together they make every operation O(1).
type LRUCache[K comparable, V any] struct {
	mu        sync.Mutex // guards items and the list; every public method takes it
	cap       int
	closeOnce sync.Once // prevent double close panic on c.done
	items     map[K]*node[K, V]
	head      *node[K, V]   // dummy node: MRU
	tail      *node[K, V]   // dummy node: LRU
	done      chan struct{} // closed by Close() to tell the cleanup goroutine to stop
}

// New creates a cache holding at most `capacity` entries.
// If cleanUpInterval > 0, a background goroutine removes expired entries
// at that interval; call Close() when done to stop it.
func New[K comparable, V any](capacity int, cleanUpInterval time.Duration) *LRUCache[K, V] {
	if capacity <= 0 {
		panic("cache capacity should be positive")
	}

	// head and tail are dummy (sentinel) nodes that never hold data.
	// They guarantee every real node always has a prev and a next, so
	// insert/remove code needs no special cases for "first" or "last" node.
	//
	//   head <-> [most recent] <-> ... <-> [least recent] <-> tail
	head := &node[K, V]{}
	tail := &node[K, V]{}

	head.next = tail
	tail.prev = head

	l := &LRUCache[K, V]{
		cap:   capacity,
		items: make(map[K]*node[K, V]),
		head:  head,
		tail:  tail,
		done:  make(chan struct{}),
	}

	if cleanUpInterval > 0 {
		l.startCleanUp(cleanUpInterval)
	}

	return l
}

// unLink detaches n from the list by connecting its neighbours to each other.
// It does not touch the map. Callers must hold l.mu.
func (l *LRUCache[K, V]) unLink(n *node[K, V]) {
	next := n.next
	prev := n.prev

	prev.next = next
	next.prev = prev
}

// pushFront inserts n right after head, making it the most recently used.
// Callers must hold l.mu.
func (l *LRUCache[K, V]) pushFront(n *node[K, V]) {
	next := l.head.next
	l.head.next = n
	n.prev = l.head

	n.next = next
	next.prev = n
}

// evictLRU removes the least recently used entry, which always sits
// just before tail. Callers must hold l.mu.
func (l *LRUCache[K, V]) evictLRU() {
	lru := l.tail.prev
	if lru == l.head { // empty list, nothing to evict
		return
	}
	l.unLink(lru)
	delete(l.items, lru.key) // this is why node stores its key
}

// Get returns the value for key. A hit counts as a "use", so the entry
// becomes the most recently used. Returns (zero, false) on a miss or if the
// entry has expired.
func (l *LRUCache[K, V]) Get(key K) (V, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	node, ok := l.items[key]
	if !ok {
		var zero V
		return zero, false
	}

	// Lazy expiry: we only notice an entry is stale when someone asks for it,
	// and remove it then. The background cleaner handles entries nobody reads.
	if node.isExpired() {
		l.unLink(node)
		delete(l.items, key)
		var zero V
		return zero, false

	}

	l.unLink(node)
	l.pushFront(node) // move the item to MRU

	return node.value, true
}

// Put stores value under key. If key already exists it is updated in place;
// otherwise a new entry is added, evicting the LRU entry first if the cache
// is full. A ttl <= 0 means the entry never expires.
func (l *LRUCache[K, V]) Put(key K, value V, ttl time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	// Key already exists: update it instead of adding a duplicate.
	// Writing counts as a use, so it also moves to the front.
	if n, ok := l.items[key]; ok {
		n.value = value // it will also update value in map as both have same ref
		if ttl > 0 {
			n.expiry = time.Now().Add(ttl)
		} else {
			n.expiry = time.Time{}
		}
		l.unLink(n)
		l.pushFront(n)
		return
	}

	// New key and cache is full: make room by dropping the LRU entry.
	if len(l.items) >= l.cap {
		l.evictLRU()
	}

	node := &node[K, V]{
		key:   key,
		value: value,
	}
	if ttl > 0 {
		node.expiry = time.Now().Add(ttl)
	} else {
		node.expiry = time.Time{}
	}

	l.items[key] = node
	l.pushFront(node)
}

// Delete removes key from the cache. It does nothing if key is absent.
func (l *LRUCache[K, V]) Delete(key K) {
	l.mu.Lock()
	defer l.mu.Unlock()

	n, ok := l.items[key]
	if !ok { // the key doen't exists
		return
	}
	l.unLink(n)
	delete(l.items, key)
}

// Len returns the number of stored entries. It can also count expired entries
// that have not been removed yet (by Get or the background cleaner).
func (l *LRUCache[K, V]) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()

	return len(l.items)
}

// startCleanUp launches a goroutine that removes expired entries every
// `interval`. Without it, an expired entry that is never read again would
// sit in memory until evicted by capacity pressure.
func (l *LRUCache[K, V]) startCleanUp(interval time.Duration) {
	ticker := time.NewTicker(interval)

	go func() {
		for {
			select {
			case <-ticker.C:
				l.deleteExpired()
			case <-l.done: // Close() was called: stop the ticker and exit the goroutine
				ticker.Stop()
				return
			}
		}
	}()
}

// deleteExpired scans every entry and removes the expired ones.
// It holds the lock for the whole scan (O(n)), which blocks other callers.
func (l *LRUCache[K, V]) deleteExpired() {
	l.mu.Lock()
	defer l.mu.Unlock()

	// Deleting from a map while ranging over it is safe in Go.
	for key, n := range l.items {
		if n.isExpired() {
			l.unLink(n)
			delete(l.items, key)
		}
	}
}

// Close stops the background cleanup goroutine. Call it when the cache is no
// longer needed to avoid leaking the goroutine. Safe to call more than once.
func (l *LRUCache[K, V]) Close() {
	l.closeOnce.Do(func() {
		close(l.done)
	})
}
```

### main.go
```go
package main

import (
	"fmt"
	"lru_cache_with_ttl/cache"
	"time"
)

func main() {
	c := cache.New[string, string](3, 5*time.Second)
	defer c.Close()

	c.Put("user:1", "Alice", 10*time.Second)
	c.Put("user:2", "Bob", 10*time.Second)
	c.Put("user:3", "Carol", 10*time.Second)

	c.Get("user:1") // user:1 is now MRU; user:2 is now LRU

	// Cache is at capacity. user:4 triggers eviction of user:2 (LRU).
	c.Put("user:4", "Dave", 10*time.Second)

	if _, ok := c.Get("user:2"); !ok {
		fmt.Println("user:2 evicted (was LRU)") // prints
	}
	if v, ok := c.Get("user:1"); ok {
		fmt.Println("user:1 still present:", v) // prints: Alice
	}

	// TTL expiry.
	c.Put("temp", "short-lived", 100*time.Millisecond)
	time.Sleep(150 * time.Millisecond)
	if _, ok := c.Get("temp"); !ok {
		fmt.Println("temp expired") // prints
	}
}
```

# LRU Cache with TTL Whiteboard

This is what you write on the board in a 45-minute LLD interview. No running code. No imports. Pure whiteboard marks.

---

## Step 1 - Requirements (~5 min)

```
REQUIREMENTS

1. Fixed-capacity cache; evict the least recently used entry when full.
2. Get(key) -> (value, found). A hit counts as a "use" (promotes to MRU).
3. Put(key, value, ttl). If key exists, update in place and promote to MRU.
4. TTL: entries expire after their TTL. A Get on an expired entry is a miss.
5. Background cleanup removes expired entries that are never read again.
6. Thread-safe: concurrent Gets and Puts must not corrupt state.
7. Generics: key type must be comparable; value type can be anything.

Out of scope:
- Persistence / disk storage
- Distributed cache / replication
- Max memory in bytes (capacity is by count)
- LFU or other eviction policies

Say: Two extensibility signals I caught:
  1. "Eviction policy is LRU" -> abstraction signal.
     The LRU eviction policy could become an interface so LFU or ARC are one new struct.
  2. "Background cleanup interval" -> already a parameter in New().
     Callers choose 0 (no background cleanup) or any duration. The policy is not baked in.
```

---

## Step 2 - Entities (~3 min)

```
FILTER TEST:
  Does it own changing state or enforce a rule? -> class
  Is it just data attached to something else?  -> field or value object

Nouns from requirements:
  cache          -> class (owns capacity, map, list; enforces eviction and TTL)
  entry / node   -> internal value object (key, value, expiry, list pointers)
  key            -> type parameter K (comparable)
  value          -> type parameter V (any)
  ttl            -> time.Duration (parameter to Put; not a class)
  cleanup ticker -> internal detail inside cache (not an entity)
```

**Why each design entity exists:**

Rule 1 - Single Responsibility: LRUCache enforces capacity + LRU ordering + TTL.
Rule 2 - Information Hiding: node is unexported. Callers never touch list pointers directly.

```
node - Why not just store (key, value, expiry) in the map?
  A map alone is O(1) lookup but O(n) for "move to MRU" and O(n) for "find LRU".
  A doubly linked list makes both O(1). The map stores pointers to list nodes,
  so lookup + promote is two O(1) steps. That is the core LRU Cache data structure insight.

head/tail sentinels - Why two dummy nodes instead of nil?
  With nil ends, every insert and remove must ask "is this the first node?" and
  "is this the last node?" and handle those as special cases. Sentinels mean
  every real node always has a prev and a next. Zero special cases.
```

---

## Step 3 - Relationships (~3 min)

```
+---------------------------------------+
|         LRUCache[K, V]               |
|  - mu      sync.Mutex                |
|  - cap     int                       |
|  - items   map[K]*node[K,V]          |
|  - head    *node   (sentinel, MRU)   |
|  - tail    *node   (sentinel, LRU)   |
|  - done    chan struct{}              |
+---------------------------------------+
              |
              | stores pointers to
              v
+---------------------------------------+
|           node[K, V]                 |
|  - key    K                          |
|  - value  V                          |
|  - expiry time.Time (zero = no TTL)  |
|  - prev   *node                      |
|  - next   *node                      |
+---------------------------------------+

Invariant: head.next is always MRU. tail.prev is always LRU.
           head <-> [MRU] <-> ... <-> [LRU] <-> tail
```

Say: The map and the list are two views of the same data. The map gives O(1) lookup.
The list gives O(1) promote-to-front and O(1) evict-LRU. Without the list, promoting
to MRU would require a full map scan: O(n).

---

## Step 4 - Class Outlines (~10 min)

```
Convention: + = public (accessible from outside)
            - = private (accessible only within this package)
Why it matters: private fields force callers to use the API.
You can change list to a skip-list or a heap without breaking any caller.
```

```
+----------------------------------------------+
| LRUCache[K comparable, V any]               |
+----------------------------------------------+
| State:                                       |
|  - mu        sync.Mutex                      |
|  - cap       int                             |
|  - closeOnce sync.Once                       |
|  - items     map[K]*node[K, V]               |
|  - head      *node[K, V]  (sentinel, MRU)   |
|  - tail      *node[K, V]  (sentinel, LRU)   |
|  - done      chan struct{}                   |
+----------------------------------------------+
| Behavior:                                    |
|  + New(capacity, cleanUpInterval) *LRUCache  |
|  + Get(key K) (V, bool)                      |
|  + Put(key K, value V, ttl time.Duration)    |
|  + Delete(key K)                             |
|  + Len() int                                 |
|  + Close()                                   |
|  - pushFront(n *node)                        |
|  - unLink(n *node)                           |
|  - evictLRU()                                |
|  - deleteExpired()                           |
+----------------------------------------------+
```

Say for items (private): If the map were public, a caller could write
`cache.items["x"] = someNode` without updating the linked list, corrupting the invariant
that map and list are always in sync. The only way in is through Put.

Say for head/tail (private): Sentinel pointers must never be removed from the list.
Making them private prevents a caller from calling unLink on them.

Say for done (private): It is a shutdown signal between New and Close.
No caller outside the cache should be able to close it.

Say for closeOnce (why sync.Once): `close(ch)` panics if called twice.
sync.Once guarantees the channel is closed exactly once no matter how many goroutines
call Close() concurrently.

```
+----------------------------------------------+
| node[K, V]  (unexported)                    |
+----------------------------------------------+
|  - key    K                                  |
|  - value  V                                  |
|  - expiry time.Time                          |
|  - prev   *node[K, V]                        |
|  - next   *node[K, V]                        |
+----------------------------------------------+
|  - isExpired() bool                          |
+----------------------------------------------+
```

Say for key stored on node: When evictLRU removes the LRU node from the list,
it must also delete the corresponding map entry. Without the key stored on the node,
it would need to scan the entire map to find which key points to that node: O(n).
Storing the key on the node makes the map delete O(1).

Say for expiry zero value: `time.Time{}` is Go's zero value. isExpired returns false
when expiry is zero, so Put with ttl <= 0 means the entry never expires without any
extra boolean flag.

---

## Step 5 - Pseudocode (~10 min)

### Get

```
func Get(key):
    lock mu
    defer unlock mu

    node = items[key]
    if not found:
        return zero, false

    if node.isExpired():
        unLink(node)
        delete items[key]
        return zero, false       // lazy expiry: remove on first miss

    unLink(node)
    pushFront(node)              // promote to MRU

    return node.value, true
```

Say: "Lazy expiry" means we don't scan for expired entries on every Get.
We check only the entry we're already looking at. The background cleaner
handles entries that expire but are never read again.

### Put

```
func Put(key, value, ttl):
    lock mu
    defer unlock mu

    if key already in items:
        n = items[key]
        n.value = value
        n.expiry = now + ttl     // reset TTL on update
        unLink(n)
        pushFront(n)             // update counts as a use
        return

    if len(items) >= cap:
        evictLRU()               // make room before inserting

    node = new node{key, value, expiry: now + ttl}
    items[key] = node
    pushFront(node)
```

Say: The key-exists branch avoids creating a new node. We update in place and
move to MRU. This is important: if you create a new node and add it, you have a
dangling pointer in the map (old node still there if you forgot to remove it),
and you waste memory. Update in place.

Say for evict-before-insert ordering: We evict BEFORE adding the new node, not after.
If we added first and then evicted, we could evict the node we just added if the
eviction logic had a bug. Evict first; the new node is never at risk.

### evictLRU

```
func evictLRU():
    // Caller holds mu.
    lru = tail.prev
    if lru == head:              // empty list
        return
    unLink(lru)
    delete items[lru.key]        // lru.key is why node stores its key
```

### pushFront

```
func pushFront(n):
    // Caller holds mu. Inserts n right after head (MRU position).
    next = head.next
    head.next = n
    n.prev = head
    n.next = next
    next.prev = n
```

Say: Because head and tail are sentinels, `head.next` is always a valid pointer
(it's tail when the list is empty). pushFront and unLink never need a nil check.

---

## Step 6 - Verification Trace (~3 min)

Cache capacity = 3.

```
Initial state: head <-> tail  (empty)

Put("a", 1, 10s) -> head <-> a <-> tail
Put("b", 2, 10s) -> head <-> b <-> a <-> tail
Put("c", 3, 10s) -> head <-> c <-> b <-> a <-> tail

Get("a")         -> a promoted to MRU
                   head <-> a <-> c <-> b <-> tail

Put("d", 4, 10s) -> cache full, evict LRU (b)
                   delete items["b"]
                   head <-> d <-> a <-> c <-> tail

Get("b")         -> not in items -> return zero, false  CORRECT

TTL check:
Put("temp", 99, 50ms)
  -> head <-> temp <-> d <-> a <-> tail  (c evicted)
sleep 100ms
Get("temp")
  -> temp.isExpired() == true
  -> unLink(temp), delete items["temp"]
  -> return zero, false  CORRECT

Concurrent safety:
  Goroutine 1: Get("a")  -- acquires mu, promotes a, releases mu
  Goroutine 2: Put("x")  -- blocks on mu until G1 releases
  Result: no corruption, no data race
```

---

## Step 7 - Extensibility (~5 min)

| Follow-up | What changes | What stays the same |
|-----------|-------------|---------------------|
| LFU eviction policy | Introduce `EvictionPolicy` interface; `LRUPolicy` and `LFUPolicy` implement it | `LRUCache` Get/Put contract |
| Max memory in bytes instead of count | Add `maxBytes`, track size per entry in node | List + map structure |
| Evict callback (on-evict hook) | Add `onEvict func(K, V)` to LRUCache; call in evictLRU | Everything else |
| Distributed cache | Add `RemoteCache` adapter implementing same Get/Put interface | All local logic |
| Per-key TTL renewal | Put already resets TTL; Get could optionally extend TTL (add renewOnAccess bool) | List + map, eviction |

---

## Whiteboard Summary

What is physically on the board when time is called:

```
LEFT COLUMN                CENTER                      RIGHT COLUMN
-----------                ------                      ------------
REQUIREMENTS               RELATIONSHIPS               PSEUDOCODE
1. Fixed capacity          head <-> [MRU]...           Get:
2. Get promotes to MRU           ...[LRU] <-> tail      lock mu
3. Put inserts/updates                                   if expired: remove, miss
4. TTL expiry              items map[K]*node             unLink + pushFront
5. Background cleanup                                    return value, true
6. Thread-safe             node: key,val,                
                           expiry,prev,next            Put:
Out of scope:                                           lock mu
- persistence              CLASS OUTLINES               if exists: update + front
- distributed              LRUCache:                    if full: evictLRU
                            -mu -cap -items             new node, pushFront
ENTITIES                    -head -tail -done
node   -> internal         +Get +Put +Close            evictLRU:
LRUCache -> class                                       lru = tail.prev
K, V   -> type params      Sentinel invariant:          unLink(lru)
                           head.next = MRU              delete items[lru.key]
                           tail.prev = LRU
```

---

## Phrases to have ready

| Moment | What to say |
|--------|-------------|
| Before drawing entities | "The core insight here is that a map alone gives O(1) lookup but O(n) for LRU eviction. A doubly linked list gives O(1) for both. I'll combine them: map for lookup, list for ordering." |
| Introducing sentinel nodes | "I'll use two sentinel nodes, head and tail, that never hold data. They mean every real node always has a prev and next, so pushFront and unLink need zero nil checks." |
| Why node stores its key | "On eviction I remove the LRU node from the list, but I also need to delete its map entry. Without the key stored on the node I'd need an O(n) map scan. Storing the key makes it O(1)." |
| Explaining lazy expiry | "TTL expiry is lazy in Get: I check only the entry I'm already looking at, not every entry in the cache. The background goroutine handles entries that expire but are never read again." |
| Concurrency question | "One mutex guards the map and the list together. They must stay in sync — a node in the list must always have a matching map entry and vice versa. Splitting into two locks would require careful two-lock ordering to avoid deadlock, with no meaningful gain here." |
| sync.Once in Close | "close(ch) panics on a double call. sync.Once guarantees the channel is closed exactly once regardless of how many goroutines call Close concurrently." |
| When time runs out | "I have Get with lazy expiry, Put with evict-before-insert, and evictLRU. The remaining methods — Delete, Len, deleteExpired — follow the same lock-then-operate pattern. Shall I walk through the background cleaner verbally?" |

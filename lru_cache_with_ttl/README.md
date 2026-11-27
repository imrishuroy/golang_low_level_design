# LRU Cache with TTL (Go)

A thread-safe, generic LRU cache with per-entry TTL, built as a low-level design / machine-coding interview practice problem.

## Problem Statement

Design an in-memory cache that:

- Stores key-value pairs up to a fixed **capacity**.
- Evicts the **Least Recently Used** entry when full.
- Supports an optional **TTL** per entry (expired entries are never returned).
- Is **safe for concurrent use**.
- Works with **any key/value types**.

## API

```go
c := cache.New[string, int](capacity, cleanupInterval)
defer c.Close()

c.Put("a", 1, 10*time.Second) // ttl <= 0 means the entry never expires
v, ok := c.Get("a")           // ok == false on miss or expired entry
c.Delete("a")
n := c.Len()                  // may include expired entries not yet removed
```

| Method | Description | Complexity |
| --- | --- | --- |
| `New[K, V](capacity, cleanupInterval)` | Creates a cache. Panics if `capacity <= 0`. `cleanupInterval <= 0` disables the background cleaner. | O(1) |
| `Put(key, value, ttl)` | Inserts or updates; resets TTL and marks as MRU. Evicts LRU if full. | O(1) |
| `Get(key)` | Returns the value and marks it as MRU. Lazily removes the entry if expired. | O(1) |
| `Delete(key)` | Removes the key if present. | O(1) |
| `Len()` | Number of stored entries. | O(1) |
| `Close()` | Stops the cleanup goroutine. Safe to call multiple times. | O(1) |

## Design

### Data structures

- **`map[K]*node`**: O(1) key lookup.
- **Doubly linked list** with dummy `head` (MRU side) and `tail` (LRU side) nodes: O(1) move-to-front and eviction, with no nil checks at the edges.
- Each node stores `key` (needed to delete from the map on eviction), `value`, and `expiry`.

```
head <-> [MRU] <-> ... <-> [LRU] <-> tail
```

### Expiry strategy

1. **Lazy expiry**: `Get` checks the entry's expiry and removes it if stale.
2. **Active expiry**: an optional background goroutine periodically sweeps the map and removes expired entries, so memory is reclaimed even for keys never read again.

A zero `expiry` time means "never expires".

### Concurrency

- A single `sync.Mutex` guards the map and list. `Get` mutates the list (move to front), so a read-write lock gives no benefit.
- `Close()` uses `sync.Once` to avoid a double-close panic on the `done` channel.
- Go generics (`K comparable, V any`) make the cache reusable for any types.

## Project Structure

```
lru_cache_with_ttl/
├── cache/lru_cache.go   # cache implementation
├── main.go              # usage demo
├── main_test.go         # tests
└── go.mod
```

## Running

```bash
go run .
go test ./... -v -race
```

> Tests live in the root package, so use `./...` (not `./cache/...`).

## Trade-offs and Possible Extensions

Good follow-up discussion points for interviews:

- **Sweep cost**: `deleteExpired` is O(n) while holding the lock. Alternatives: a min-heap keyed by expiry, a timing wheel, or sampling (as Redis does).
- **Lock contention**: shard the cache by key hash, each shard with its own lock and LRU list.
- **Injectable clock**: replace `time.Now()` with an interface to make TTL tests deterministic without `time.Sleep`.
- **Eviction policies**: extract an `EvictionPolicy` interface (LRU, LFU, FIFO) using the strategy pattern.
- **Observability**: hit/miss/eviction counters, and an eviction callback.
- **Expired entries and capacity**: expired entries still occupy slots until removed, so a live entry may be evicted before an expired one. Evicting expired entries first would avoid this.

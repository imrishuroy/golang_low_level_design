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

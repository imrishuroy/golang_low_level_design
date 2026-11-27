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

package cache

import (
	"fmt"

	"sync"
	"testing"
	"time"
)

func TestGetPut(t *testing.T) {
	c := New[string, int](2, 0)
	defer c.Close()

	c.Put("a", 1, 0)
	v, ok := c.Get("a")
	if !ok || v != 1 {
		t.Fatalf("want (1, true), got (%d, %v)", v, ok)
	}
}

func TestMissReturnsZero(t *testing.T) {
	c := New[string, int](2, 0)
	defer c.Close()

	v, ok := c.Get("missing")
	if ok || v != 0 {
		t.Fatalf("want (0, false), got (%d, %v)", v, ok)
	}
}

func TestLRUEviction(t *testing.T) {
	c := New[string, int](2, 0)
	defer c.Close()

	c.Put("a", 1, 0)
	c.Put("b", 2, 0)
	c.Get("a")       // a is now MRU, b is LRU
	c.Put("c", 3, 0) // b should be evicted

	if _, ok := c.Get("b"); ok {
		t.Fatal("b should have been evicted (LRU)")
	}
	if _, ok := c.Get("a"); !ok {
		t.Fatal("a should still be present (MRU at eviction time)")
	}
	if _, ok := c.Get("c"); !ok {
		t.Fatal("c should be present (just inserted)")
	}
}

func TestTTLExpiry(t *testing.T) {
	c := New[string, int](10, 0)
	defer c.Close()

	c.Put("x", 42, 50*time.Millisecond)
	if _, ok := c.Get("x"); !ok {
		t.Fatal("x should be present before expiry")
	}
	time.Sleep(100 * time.Millisecond)
	if _, ok := c.Get("x"); ok {
		t.Fatal("x should have expired")
	}
}

func TestNoTTLNeverExpires(t *testing.T) {
	c := New[string, int](10, 0)
	defer c.Close()

	c.Put("permanent", 99, 0)
	time.Sleep(50 * time.Millisecond)
	if _, ok := c.Get("permanent"); !ok {
		t.Fatal("entry with no TTL should not expire")
	}
}

func TestUpdateResetsTTL(t *testing.T) {
	c := New[string, int](10, 0)
	defer c.Close()

	c.Put("k", 1, 50*time.Millisecond)
	time.Sleep(30 * time.Millisecond)
	c.Put("k", 2, 100*time.Millisecond) // extend TTL and change value
	time.Sleep(60 * time.Millisecond)   // 90ms total, within new 100ms TTL

	v, ok := c.Get("k")
	if !ok || v != 2 {
		t.Fatalf("want (2, true) after TTL extension, got (%d, %v)", v, ok)
	}
	if c.Len() != 1 {
		t.Fatalf("update should not create a duplicate entry, got Len %d", c.Len())
	}
}

func TestCleanupClearsExpired(t *testing.T) {
	c := New[string, int](100, 30*time.Millisecond)
	defer c.Close()

	for i := 0; i < 10; i++ {
		c.Put(fmt.Sprintf("k%d", i), i, 20*time.Millisecond)
	}
	if c.Len() != 10 {
		t.Fatalf("want 10 entries, got %d", c.Len())
	}

	time.Sleep(120 * time.Millisecond) // entries expire, cleanup goroutine runs

	if c.Len() != 0 {
		t.Fatalf("cleanup goroutine should have cleared all expired entries, got %d", c.Len())
	}
}

func TestConcurrentAccess(t *testing.T) {
	c := New[int, int](100, 0)
	defer c.Close()

	var wg sync.WaitGroup
	for i := 0; i < 1000; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			c.Put(n%50, n, time.Minute)
			c.Get(n % 50)
			c.Delete(n % 25)
		}(i)
	}
	wg.Wait()
	// Run with go test -race to verify no data races.
}

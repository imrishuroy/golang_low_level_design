# Pub/Sub Message Bus LLD

## Understanding the Problem

A publish/subscribe message bus decouples producers from consumers. Publishers send messages to named topics without knowing who is listening. Subscribers register interest in a topic and receive every message published after they subscribe. The bus routes each message to all current subscribers of that topic.

---

## Requirements

### Clarifying Questions

**Q: Can multiple publishers send to the same topic concurrently?**
A: Yes. The bus must be fully thread-safe; concurrent publishers and subscribers must not corrupt internal state.

**Q: Does a subscriber receive messages published before it subscribed?**
A: No. A subscriber only receives messages published after `Subscribe` returns.

**Q: What happens if a subscriber is slow and cannot keep up with the publisher?**
A: The caller controls backpressure via a `bufferSize` parameter on `Subscribe`. A `bufferSize` of zero means the publisher blocks until the subscriber is ready. A positive `bufferSize` queues up to that many messages before the publisher blocks.

**Q: Can a subscriber unsubscribe while a publish is in flight?**
A: Yes. Unsubscribing must not cause a panic or deadlock. In-flight messages to that subscriber are dropped; messages to other subscribers on the same topic are unaffected.

**Q: Do we need persistence or replay of past messages?**
A: No. In-memory only. Messages not read are dropped when the subscription is closed.

**Q: Does the bus need a close/shutdown mechanism?**
A: Out of scope for the core design, but the architecture should not prevent adding one later.

```
Final Requirements:
1. Publishers send messages to named topics.
2. Multiple subscribers per topic; each receives an independent copy of every message.
3. Subscribers control their own buffer size; zero means synchronous delivery.
4. Thread-safe: concurrent publish and subscribe operations must not corrupt state.
5. Subscribers can unsubscribe at any time; in-flight messages to them are safely dropped.
6. No persistence: in-memory delivery only.
```

---

## Core Entities and Relationships

| Entity | Type | Responsibility |
|--------|------|----------------|
| `Bus` | Service | Owns the topic registry; routes published messages to current subscribers |
| `Subscription` | Class | Owns a single consumer's channel and cancellation signal |
| `Message` | Value object | Carries the topic name and an opaque payload to the subscriber |

```
+-------------------+        +-------------------+
|       Bus         |------->|   Subscription    |
| (router/registry) |  1..*  | (per-consumer)    |
+-------------------+        +-------------------+
   |                              |
   | - topics map[string][]*Sub   | - ch    chan Message  (buffered or not)
   | - mu     sync.RWMutex        | - done  chan struct{} (closed on Unsubscribe)
   | - closed bool                | - once  sync.Once
   |                              | + C()   <-chan Message
   |                              | + Done() <-chan struct{}
   |                              | + Unsubscribe()
   |
   uses
   Message (value object)
     + Topic   string
     + Payload any
```

---

## Class Design

### Message

A pure value object — no behavior, no methods. `Payload any` keeps the bus generic; the subscriber casts to the expected type.

> **Bad:** `type Message struct { data string }` — forces every payload to be a string; callers serialize/deserialize on every publish.
>
> **Good:** `type Message struct { Topic string; Payload any }` — the bus is payload-agnostic. A typed wrapper or generic variant can layer on top without changing the routing logic.

### Bus

**State derivation:**

| Field | Access | Why |
|-------|--------|-----|
| `mu sync.RWMutex` | Private | Guards topics and closed; callers never lock directly |
| `closed bool` | Private | Callers cannot set it without the lock; controlled via a future Close() method |
| `topics map[string][]*Subscription` | Private | Direct writes would bypass the mutex; Subscribe is the only entry point |

**Why RWMutex instead of Mutex:**

`Subscribe` and a future `Close` need exclusive write access. `Publish` only reads the map — it needs to look up the subscriber list, then copy it, but never modifies it. With `sync.RWMutex`, many goroutines can call `Publish` concurrently (all take `RLock`) while `Subscribe` takes a full write lock. Under high publish throughput this is a meaningful improvement over a plain `Mutex`.

> **Bad:** `sync.Mutex` for everything — only one publisher can read the subscriber list at a time, even though reads never conflict with each other.
>
> **Good:** `sync.RWMutex` — concurrent publishers all hold `RLock` simultaneously; `Subscribe` takes `Lock` only while appending to the slice.

**Method derivation:**

| Method | Signature | Why |
|--------|-----------|-----|
| `New` | `() *Bus` | Initializes the map; callers must not use a zero-value Bus |
| `Subscribe` | `(topic string, bufferSize int) *Subscription` | Returns the subscription handle so the caller can read and unsubscribe |
| `Publish` | `(topic string, payload any) bool` | Returns false when the bus is closed; boolean is the cheapest signal |

**The snapshot pattern in Publish:**

```
// Publish -- labeled pseudocode
func Publish(topic, payload):
    mu.RLock()
    if closed:
        mu.RUnlock()
        return false
    snapshot = copy(topics[topic])   // copy the slice under the lock
    mu.RUnlock()                     // release BEFORE sending anything

    msg = Message{Topic: topic, Payload: payload}
    for each sub in snapshot:
        // Priority check: if done is already closed, skip without racing.
        // A plain select { ch <- msg; <-done } picks randomly when both are
        // ready (buffered ch with space + done closed). The outer non-blocking
        // select on done gives it explicit priority.
        select:
            case <-sub.done:   // subscriber unsubscribed; skip
            default:
                select:
                    case sub.ch <- msg:   // deliver
                    case <-sub.done:      // unsubscribed between snapshot and send
    return true
```

> **Design insight:** The snapshot is the core correctness decision. If `Publish` held the lock while sending, a single slow subscriber (whose channel is full) would block every other subscriber on the topic — and `Subscribe` calls on any topic would queue behind the blocked sender. The snapshot releases the lock before sending, so routing and delivery are fully decoupled.

### Subscription

**State derivation:**

| Field | Access | Why |
|-------|--------|-----|
| `ch chan Message` | Private | Exposed as a receive-only channel via `C()`; prevents any caller from sending on it |
| `done chan struct{}` | Private | Exposed as a receive-only channel via `Done()`; prevents any caller from closing it except `Unsubscribe` |
| `once sync.Once` | Private | Ensures `close(done)` runs exactly once; not part of the public API |
| `topic string` | Private | Stored for future use (e.g., automatic cleanup from Bus); not needed by the subscriber |

**Why `done` is a channel, not a bool:**

`Publish` uses `select { case sub.ch <- msg; case <-sub.done }`. A closed channel is instantly selectable without acquiring a lock. If `done` were a bool, `Publish` would need to lock before reading it — and that lock would serialize all publishers trying to skip the same unsubscribed subscriber.

> **Bad:** `type Subscription struct { active bool; mu sync.Mutex }` — Publish must lock to read active; contention on a single subscriber's lock affects all publishers on that topic.
>
> **Good:** `type Subscription struct { done chan struct{} }` — a closed channel is a zero-cost broadcast signal; `select` picks `<-done` with no lock taken.

**Why `C()` returns `<-chan Message` (receive-only):**

If `C()` returned a bidirectional `chan Message`, any caller could send on it, injecting messages that bypassed the bus entirely. Returning a receive-only channel makes Bus the exclusive sender at compile time.

**Why `sync.Once` in `Unsubscribe`:**

Closing a channel twice panics. `sync.Once` ensures `close(done)` runs exactly once regardless of how many goroutines call `Unsubscribe` concurrently. It is cheaper and safer than a mutex protecting a bool.

```
// Unsubscribe -- labeled pseudocode
func (sub) Unsubscribe():
    once.Do(func():
        close(done)   // idempotent: second call is a no-op via sync.Once
    )
```

### Final Class Design

```
+----------------------------------------------+
| Bus                                          |
+----------------------------------------------+
| - mu     sync.RWMutex                        |
| - closed bool                                |
| - topics map[string][]*Subscription          |
+----------------------------------------------+
| + New() *Bus                                 |
| + Subscribe(topic, bufSize) *Subscription    |
| + Publish(topic, payload) bool               |
+----------------------------------------------+

+----------------------------------------------+
| Subscription                                 |
+----------------------------------------------+
| - topic  string                              |
| - ch     chan Message                        |
| - done   chan struct{}                        |
| - once   sync.Once                           |
+----------------------------------------------+
| + C()           <-chan Message               |
| + Done()        <-chan struct{}              |
| + Unsubscribe()                              |
+----------------------------------------------+

+----------------------------------------------+
| Message (value object)                       |
+----------------------------------------------+
| + Topic   string                             |
| + Payload any                                |
+----------------------------------------------+
```

---

## Implementation

### Subscribe

The channel is allocated before the lock is taken — no heap allocation under the lock:

```go
sub := &Subscription{
    topic: topic,
    ch:    make(chan Message, bufferSize),
    done:  make(chan struct{}),
}
b.mu.Lock()
b.topics[topic] = append(b.topics[topic], sub)
b.mu.Unlock()
return sub
```

### Publish ordering

The ordering of operations in `Publish` is load-bearing:

1. Take `RLock` and check `closed` first — prevents any delivery after the bus shuts down.
2. Copy the subscriber slice under `RLock` — the snapshot is consistent with the locked state.
3. Release `RLock` **before** sending — this is what prevents slow subscribers from blocking new subscriptions or other publishes.
4. For each subscriber, use `select { case ch <- msg; case <-done }` — a subscriber that unsubscribed between snapshot and delivery is skipped without blocking.

### Backpressure

The `bufferSize` parameter is the caller's choice of delivery contract:

| `bufferSize` | Behaviour |
|-------------|-----------|
| `0` | Unbuffered: `Publish` blocks until the subscriber reads from `C()`. Guarantees the subscriber has received the message before `Publish` returns for that subscriber. |
| `> 0` | Buffered: `Publish` queues the message immediately if space is available. The subscriber can process at its own pace up to the buffer limit. |

### Subscriber receive loop

The idiomatic pattern for a subscriber:

```go
sub := bus.Subscribe("orders", 64)
defer sub.Unsubscribe()

for {
    select {
    case msg := <-sub.C():
        handle(msg.Payload)
    case <-sub.Done():
        return
    }
}
```

`sub.Done()` fires if the caller itself calls `Unsubscribe` from another goroutine, or if a future `Bus.Close()` closes all subscriber done channels as a shutdown signal.

---

## Verification

Trace a 2-subscriber, 2-message scenario where sub2 unsubscribes between messages:

```
Setup:
  bus  = New()
  sub1 = bus.Subscribe("orders", 2)   // buffered
  sub2 = bus.Subscribe("orders", 0)   // unbuffered

Publish("orders", "order-1"):
  snapshot = [sub1, sub2]
  send to sub1.ch: buffered, queues immediately.
  send to sub2.ch: blocks until sub2 reads (unbuffered).
  sub2 reads from sub2.C() -> receives "order-1".
  Publish returns true.

sub2.Unsubscribe():
  once.Do: close(sub2.done).

Publish("orders", "order-2"):
  snapshot = [sub1, sub2]   // sub2 still in the map; cleanup is not automatic
  send to sub1.ch: queues immediately.
  send to sub2:
    outer non-blocking select on done:
      case <-sub2.done: done is closed -> immediately selected. sub2 skipped.
    (Without the outer check, a plain select { case ch <- msg; case <-done } picks
     randomly when both are ready — buffered ch with space + done closed. The
     double-select pattern gives done explicit priority.)
  sub2 skipped. Publish returns true.

sub1 drains sub1.C() -> "order-1", "order-2".

Checks:
  sub2 receives exactly one message despite being in the snapshot for the second publish.
  sub1 is unaffected by sub2's state at every step.
  No goroutine blocks permanently.
  No lock is held during delivery.
```

---

## Extensibility

**Q: How would you support wildcard subscriptions, e.g., subscribing to "orders.*"?**
A: Add a `matchTopic(pattern, topic string) bool` function and change `Publish` to iterate all subscriptions whose pattern matches the topic, not just exact-key lookups. `Bus` gains a second slice for wildcard subscriptions. `Subscription` and `Message` are unchanged.

**Q: How would you replay past messages to a new subscriber?**
A: Add a `MessageStore` interface with `Append(Message)` and `Since(topic, t time.Time) []Message`. Wire a concrete `InMemoryStore` in `New`. `Subscribe` accepts an optional `replayFrom` time; `Bus.Subscribe` replays matching messages into the channel before returning. The publish path is unchanged.

**Q: How would you shut down the bus gracefully?**
A: Add `Bus.Close()`: set `closed = true` under the write lock, then iterate all subscriptions and call `Unsubscribe()` on each. This closes every `done` channel, unblocking any subscriber receive loop that is selecting on `Done()`. Future `Publish` calls return false immediately.

**Q: How would you support per-message TTL or expiry?**
A: Add an `ExpiresAt time.Time` field to `Message`. In `Publish`, skip sending to a subscriber if `time.Now().After(msg.ExpiresAt)`. The subscriber never sees the message; the publisher controls the TTL at the callsite.

**Q: How would you route messages by content, not just topic?**
A: Add a `Filter func(Message) bool` to `Subscription`. In `Publish`, after the snapshot loop, check `sub.filter == nil || sub.filter(msg)` before sending. `Bus` and other subscribers are unchanged; filtering is per-subscription.

---

## What is Expected at Each Level

**Junior:** Implements a Bus with a map of topic to channel slices. Publishes by ranging over the slice and sending directly on each channel. No mutex; concurrent calls corrupt the map. No unsubscribe mechanism. Buffer size is hardcoded. Delivery blocks forever if any subscriber's channel is full.

**Mid-level (SDE2):** Separates `Bus` and `Subscription`. Protects the map with a `sync.Mutex`. Implements unsubscribe by removing the subscription from the map. Handles the closed bus case. Writes basic tests for subscribe, publish, and unsubscribe. May miss the snapshot pattern — still holds the lock during delivery, limiting concurrency.

**Senior:** All of the above, plus: introduces `sync.RWMutex` and explains why reads can be concurrent. Implements the snapshot pattern and explains that holding the lock during delivery creates head-of-line blocking. Uses `select { case ch <- msg; case <-done }` and explains why `done` is a channel rather than a bool. Uses `sync.Once` in `Unsubscribe` and explains the double-close panic risk. Proactively asks about backpressure before implementing. Names the trade-offs: snapshot means a briefly-unsubscribed subscriber may still appear in one more delivery cycle, and explains why that is acceptable (the select catches it).

---

## Class Diagram

```mermaid
classDiagram
    class Bus {
        -mu sync.RWMutex
        -closed bool
        -topics map~string~[]Subscription
        +Subscribe(topic, bufSize) Subscription
        +Publish(topic, payload) bool
        +Close()
    }
    class Subscription {
        -topic string
        -ch chan Message
        -done chan struct
        -once sync.Once
        +C() chan Message
        +Done() chan struct
        +Unsubscribe()
    }
    class Message {
        +Topic string
        +Payload any
    }
    Bus "1" --> "*" Subscription : manages
    Bus ..> Message : publishes
    Subscription ..> Message : receives
```

---

## Complete Implementation

### bus.go
```go
package main

import "sync"

// Bus is a thread-safe in-memory publish/subscribe message bus.
type Bus struct {
	mu     sync.RWMutex
	closed bool
	topics map[string][]*Subscription
}

// New creates a ready-to-use Bus.
func New() *Bus {
	return &Bus{
		topics: make(map[string][]*Subscription),
	}
}

// Subscribe registers a subscription for the given topic.
// bufSize controls how many messages can queue in the subscription's channel
// before the publisher blocks. Use 0 for an unbuffered subscription.
// The bufSize parameter is important. A buffer of zero means the publisher blocks until the subscriber is ready to receive.
func (b *Bus) Subscribe(topic string, bufferSize int) *Subscription {
	sub := &Subscription{
		topic: topic,
		ch:    make(chan Message, bufferSize),
		done:  make(chan struct{}),
	}

	b.mu.Lock()
	b.topics[topic] = append(b.topics[topic], sub)
	b.mu.Unlock()

	return sub
}

// Publish delivers a message to all current subscribers of topic.
// Returns false if the bus has been closed.
// Blocks until every subscriber's channel accepts the message or the
// subscriber has called Unsubscribe.
func (b *Bus) Publish(topic string, payload any) bool {
	b.mu.RLock()
	if b.closed {
		b.mu.RUnlock()
		return false
	}
	snapshot := make([]*Subscription, len(b.topics[topic]))
	copy(snapshot, b.topics[topic])
	b.mu.RUnlock()

	msg := Message{Topic: topic, Payload: payload}
	for _, sub := range snapshot {
		// Priority check: if done is already closed, skip delivery without racing.
		// A plain select { case ch <- msg; case <-done } picks randomly when both
		// are ready (buffered channel with space + done closed). The outer non-blocking
		// select on done ensures an unsubscribed subscriber is always skipped.
		select {
		case <-sub.done:
		default:
			select {
			case sub.ch <- msg:
			case <-sub.done:
			}
		}
	}
	return true
}

// sub := bus.Subscribe("user.created", 64)
// defer bus.Unsubscribe("user.created", sub)

// for {
//     select {
//     case msg := <-sub.C():
//         handleSignup(msg.Payload.(User))
//     case <-sub.Done():
//         return // bus signaled us to stop
//     }
// }
```

### main.go
```go
package main

import (
	"fmt"
	"sync"
	"time"
)

func main() {
	bus := New()

	// Two subscribers on "orders", one on "payments".
	// Buffered (size 4) so Publish never blocks in this demo.
	orders1 := bus.Subscribe("orders", 4)
	orders2 := bus.Subscribe("orders", 4)
	payments := bus.Subscribe("payments", 4)

	var wg sync.WaitGroup

	// orders1 goroutine: receives until Done.
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case msg := <-orders1.C():
				fmt.Printf("[orders1] received: %v\n", msg.Payload)
			case <-orders1.Done():
				fmt.Println("[orders1] unsubscribed, stopping")
				return
			}
		}
	}()

	// orders2 goroutine: receives until Done.
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case msg := <-orders2.C():
				fmt.Printf("[orders2] received: %v\n", msg.Payload)
			case <-orders2.Done():
				fmt.Println("[orders2] unsubscribed, stopping")
				return
			}
		}
	}()

	// payments goroutine: receives until Done.
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case msg := <-payments.C():
				fmt.Printf("[payments] received: %v\n", msg.Payload)
			case <-payments.Done():
				fmt.Println("[payments] unsubscribed, stopping")
				return
			}
		}
	}()

	// Publish two orders — both orders1 and orders2 receive each.
	bus.Publish("orders", "order-001")
	bus.Publish("orders", "order-002")

	// Publish one payment — only the payments subscriber receives it.
	bus.Publish("payments", "payment-100")

	// Let goroutines drain the buffered channels before we start signalling Done.
	// In a real app goroutines run indefinitely; here we give them a moment to
	// process the queued messages before we shut down.
	time.Sleep(10 * time.Millisecond)

	// Unsubscribe orders2 first. Its goroutine exits via Done().
	orders2.Unsubscribe()

	// Publish another order — only orders1 receives it now (orders2 is done).
	bus.Publish("orders", "order-003")

	// Let orders1 and payments drain their channels before shutting down.
	time.Sleep(10 * time.Millisecond)

	// Shut down the remaining subscribers.
	orders1.Unsubscribe()
	payments.Unsubscribe()

	wg.Wait()
	fmt.Println("done")
}
```

### message.go
```go
package main

// Message is the unit delivered to every subscriber when a topic is published.
type Message struct {
	Topic   string
	Payload any
}
```

### subscription.go
```go
package main

import "sync"

type Subscription struct {
	topic string
	ch    chan Message
	done  chan struct{}
	once  sync.Once
}

// C returns the message channel. Read from it in a select loop.
func (s *Subscription) C() <-chan Message {
	return s.ch
}

// Done returns a channel that closes when Unsubscribe is called.
// Use it as an exit signal in your receive loop.
func (s *Subscription) Done() <-chan struct{} {
	return s.done
}

// Unsubscribe signals the bus to stop delivering messages to this subscription.
// Safe to call multiple times.
func (s *Subscription) Unsubscribe() {
	s.once.Do(func() {
		close(s.done)
	})
}
```

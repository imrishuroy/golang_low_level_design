# Pub/Sub Message Bus Whiteboard

This is what you write on the board in a 45-minute LLD interview. No running code. No imports. Pure whiteboard marks.

---

## Step 1 - Requirements (~5 min)

```
REQUIREMENTS

1. Publishers send messages to named topics.
2. Subscribers register interest in a topic and receive all messages published after subscribing.
3. Multiple subscribers per topic; each gets an independent copy of every message.
4. Subscribers can unsubscribe at any time; in-flight messages to that subscriber are dropped.
5. Thread-safe: concurrent publishers and subscribers must not corrupt state.
6. Backpressure: caller controls per-subscriber buffer size; unbuffered means publisher blocks.

Out of scope:
- Persistence / replay of past messages
- Authentication / access control
- Distributed / networked messaging (Kafka, NATS)
- At-least-once or exactly-once delivery guarantees
- Dead-letter queues

Say: Two extensibility signals I caught:
  1. "Backpressure" is variable -- the problem says subscribers should be able to control
     buffering. Buffer size on Subscribe is a parameter, not a constant.
     Zero-buffer means synchronous delivery; large buffer means async.
  2. "Message payload" is opaque -- the problem does not say what a message contains.
     Payload as `any` (interface{}) lets callers pass any type. If we need structured
     routing (e.g., headers, priority), we extend Message, not Bus.
```

---

## Step 2 - Entities (~3 min)

```
FILTER TEST:
  Does it own changing state or enforce a rule? -> class
  Is it just data attached to something else?  -> field or value object

Nouns from requirements:
  bus          -> class (owns topic -> subscribers map; enforces closed/open state)
  subscription -> class (owns its own channel and done signal; unsubscribe is its method)
  message      -> value object (Topic string + Payload any; pure data, no behavior)
  topic        -> field on Bus (string key; not its own class -- just a name)
```

**Why each design entity exists:**

Rule 1 - Single Responsibility: every class has exactly one reason to change.
Rule 2 - Separation of concerns: Bus manages routing, Subscription manages a single consumer.

```
Bus - Why not embed channels directly in Bus?
  Bus would then own the lifecycle of every subscriber's channel.
  If a subscriber blocks, Bus (and all other subscribers on the same topic) would deadlock.
  Separating into Subscription lets each consumer own its channel and buffer size.

Subscription.done channel - Why a channel instead of a bool?
  A bool requires a lock to check. A closed channel can be selected on without a lock.
  Bus.Publish uses: select { case ch <- msg; case <-done }
  This is non-blocking: if done is closed, Publish skips the subscriber in O(1) without
  acquiring any lock.
```

---

## Step 3 - Relationships (~3 min)

```
+-------------------+        +-------------------+
|       Bus         |------->|   Subscription    |
| (router/registry) |  1..*  | (per-consumer)    |
+-------------------+        +-------------------+
   |                              |
   | - topics map[string][]*Sub   | - ch    chan Message
   | - mu     RWMutex             | - done  chan struct{}
   | - closed bool                | + C()   <-chan Message
   |                              | + Done() <-chan struct{}
   |                              | + Unsubscribe()
   |
   uses
   Message (value object)
     + Topic   string
     + Payload any
```

Say: The key design is that Bus holds only *pointers* to Subscriptions. Publish reads
the pointer to send on sub.ch; Unsubscribe closes sub.done. The two operations never
race on the same lock because Publish uses a select on done -- it checks the signal,
not any shared mutable field.

---

## Step 4 - Class Outlines (~10 min)

```
Convention: + = public (accessible from outside)
            - = private (accessible only within this class)
Why it matters: private fields force callers to use the API.
You can change the internal representation without breaking any caller.
```

```
+----------------------------------------------+
| Bus                                          |
+----------------------------------------------+
| State:                                       |
|  - mu     sync.RWMutex                       |
|  - closed bool                               |
|  - topics map[string][]*Subscription         |
+----------------------------------------------+
| Behavior:                                    |
|  + New() *Bus                                |
|  + Subscribe(topic, bufSize) *Subscription   |
|  + Publish(topic, payload) bool              |
+----------------------------------------------+
```

Say for topics (private): If topics were public, a caller could write
`bus.topics["x"] = nil` and delete all subscribers, bypassing the mutex.
The only entry points are Subscribe and Publish, both of which acquire the lock.

Say for closed (private): A caller setting `bus.closed = true` without the lock
would race with Publish. The Bus controls its own shutdown via its lock.

Say for mu (RWMutex not Mutex): Subscribe and Close write; Publish reads.
Multiple goroutines can Publish concurrently (all take RLock). Only Subscribe
takes a full write lock. This matters at high publish throughput.

```
+----------------------------------------------+
| Subscription                                 |
+----------------------------------------------+
| State:                                       |
|  - topic string                              |
|  - ch    chan Message                        |
|  - done  chan struct{}                        |
|  - once  sync.Once                           |
+----------------------------------------------+
| Behavior:                                    |
|  + C()           <-chan Message              |
|  + Done()        <-chan struct{}             |
|  + Unsubscribe()                            |
+----------------------------------------------+
```

Say for ch (private): If ch were public, any goroutine could send on it, injecting
messages that did not go through Bus. C() exposes a receive-only channel,
so only Bus can publish to it.

Say for once (sync.Once): Unsubscribe calls `close(done)`. Closing a channel twice
panics. sync.Once ensures close runs at most once regardless of how many goroutines
call Unsubscribe simultaneously.

---

## Step 5 - Pseudocode (~10 min)

### Subscribe

```
func Subscribe(topic, bufferSize):
    sub = Subscription{
        topic: topic,
        ch:    make(chan Message, bufferSize),
        done:  make(chan struct{}),
    }
    mu.Lock()
    topics[topic] = append(topics[topic], sub)
    mu.Unlock()
    return sub
```

Say: We hold the write lock only while appending to the slice.
The channel is allocated before we take the lock -- no allocation under the lock.

### Publish

```
func Publish(topic, payload):
    mu.RLock()
    if closed:
        mu.RUnlock()
        return false
    snapshot = copy(topics[topic])
    mu.RUnlock()

    msg = Message{Topic: topic, Payload: payload}
    for each sub in snapshot:
        select:                    // non-blocking priority check on done
            case <-sub.done:       // already unsubscribed; skip entirely
            default:
                select:
                    case sub.ch <- msg:    // normal delivery
                    case <-sub.done:       // unsubscribed between snapshot and send
    return true
```

Say: The snapshot is the critical pattern. We copy the subscriber slice under RLock,
then release the lock before we start sending. Without the snapshot, every send would
hold the lock and prevent new subscriptions during delivery -- and if any subscriber's
channel is full (unbuffered or slow), every other subscriber on the same topic blocks too.
With the snapshot, the lock is free as soon as we have our list.

Say for the select: `case <-sub.done` handles a subscriber that unsubscribed between
when we took the snapshot and when we tried to send. The select is non-blocking once
done is closed, so a departed subscriber never stalls Publish.

### Unsubscribe (on Subscription)

```
func (sub) Unsubscribe():
    once.Do(func():
        close(done)
    )
```

Say: We close `done`, not `ch`. Closing `ch` from the subscriber side would race with
Bus sending on it, causing a panic. The subscriber side only closes `done`;
Bus is the only writer on `ch`.

---

## Step 6 - Verification Trace (~3 min)

Two subscribers on "orders". Publisher sends two messages.
Sub2 unsubscribes before the second message.

```
Setup: bus = New()
       sub1 = bus.Subscribe("orders", 2)
       sub2 = bus.Subscribe("orders", 0)   // unbuffered

Publish("orders", "order-1"):
  snapshot = [sub1, sub2]
  send to sub1.ch -> ok (buffered, queues immediately)
  send to sub2.ch -> blocks until sub2 reads (unbuffered)
  sub2 reads from sub2.C() -> "order-1" received
  returns true

sub2.Unsubscribe():
  once.Do: close(sub2.done)

Publish("orders", "order-2"):
  snapshot = [sub1, sub2]   // sub2 still in map -- not cleaned up yet
  send to sub1.ch -> ok
  send to sub2.ch:
    select:
      case sub2.ch <- msg: sub2.done is closed but channel isn't full yet -- wait
      case <-sub2.done:    done is closed -> takes this branch, skips sub2
  returns true

sub1 reads sub1.C() twice -> "order-1", "order-2" received.

Check: sub2 never receives "order-2" despite still being in the map.
       No deadlock; Publish moves on when it sees sub2.done closed.
       sub1 is unaffected by sub2's state.
```

---

## Step 7 - Extensibility (~5 min)

| Follow-up | What changes | What stays the same |
|-----------|-------------|---------------------|
| Wildcard subscriptions ("orders.*") | Topic matching logic in Publish | Bus API, Subscription, Message |
| Persistent / replay messages | Add MessageStore interface; wire in New() | Publish path, Subscription |
| Priority subscribers | Add priority int to Subscribe; sort snapshot before send | Bus lock, Subscription channels |
| Close / shutdown the bus | Add Close() that sets closed=true and closes all sub channels | Subscribe, Publish logic |
| Fan-out to N workers per subscription | Subscriber creates a worker pool reading from C() | Bus, Subscription unchanged |

---

## Whiteboard Summary

What is physically on the board when time is called:

```
LEFT COLUMN                CENTER                      RIGHT COLUMN
-----------                ------                      ------------
REQUIREMENTS               RELATIONSHIPS               PSEUDOCODE
1. Named topics                                        Subscribe:
2. Multiple subscribers    Bus ----------> *Sub[]       allocate ch, done
3. Per-subscriber buffer     |               |          lock, append, unlock
4. Unsubscribe anytime       | -topics map  | -ch chan
5. Thread-safe               | -mu RWMutex  | -done chan Publish:
6. Backpressure              | -closed bool | +C()       RLock; if closed: false
                                            | +Done()    snapshot = copy(subs)
Out of scope:               Message         | +Unsub()   RUnlock
- persistence               +Topic string              for sub in snapshot:
- distributed               +Payload any                 select ch<-msg
- auth                                                        <-done

ENTITIES                   CLASS OUTLINES             Unsubscribe:
bus       -> class         Bus: -topics, -mu, -closed  once.Do: close(done)
sub       -> class           +Subscribe, +Publish
message   -> value obj     Sub: -ch, -done, -once
                             +C, +Done, +Unsubscribe
```

---

## Phrases to have ready

| Moment | What to say |
|--------|-------------|
| Before drawing entities | "Let me find the nouns and apply the filter test: does it own changing state, or is it just data attached to something else?" |
| Deciding Bus vs Subscription separation | "Bus knows about routing -- which subscribers belong to which topic. Subscription knows about delivery -- its own channel and whether it has been cancelled. If I merged them, Bus would need to manage per-consumer channel lifecycle and I'd get a deadlock whenever a slow subscriber blocks." |
| Introducing the snapshot pattern | "I cannot hold the lock while sending. If I do, a slow or blocked subscriber holds the lock for every other subscriber on the same topic. The snapshot pattern copies the list under the lock, releases it, then sends to each subscriber independently." |
| When asked about the select in Publish | "The select has two cases: send on ch, or observe that done is closed. If a subscriber unsubscribed between when I took the snapshot and when I try to send, the done channel is already closed. The select picks that branch immediately and moves on. No blocked goroutines, no dropped messages to still-active subscribers." |
| When asked about sync.Once | "Unsubscribe closes a channel. Closing a channel twice panics. sync.Once guarantees the close runs exactly once even if ten goroutines call Unsubscribe simultaneously. It is cheaper and safer than a mutex around a bool." |
| When time runs out | "I have Bus, Subscription, Message, and the core Subscribe/Publish/Unsubscribe paths. The remaining extension points -- Close(), wildcard topics, persistence -- follow the same lock-snapshot-release pattern. Shall I walk through Close() verbally?" |

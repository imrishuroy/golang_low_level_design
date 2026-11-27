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

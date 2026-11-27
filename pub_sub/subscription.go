package main

import "sync"

// Subscription represents a single consumer registered on a topic.
// Each subscriber gets its own buffered channel and a done signal it can close to opt out.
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

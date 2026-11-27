package main

import (
	"sync"
	"time"
)

// FixedWindowCounter is the simplest algorithm: O(1) state per client.
// Its known trade-off is a boundary artifact where a client can double their
// effective rate by sending MaxRequests at the end of one window and MaxRequests
// at the start of the next.
type fixedWindowState struct {
	count       int
	windowStart time.Time
}

// FixedWindowCounter holds per-client window state.
// mu serializes all Allow calls; a sync.Map would not help here because
// we need an atomic read-modify-write on the state struct.
type FixedWindowCounter struct {
	mu     sync.Mutex
	states map[string]*fixedWindowState
}

// NewFixedWindowCounter returns an empty FixedWindowCounter ready for use.
func NewFixedWindowCounter() *FixedWindowCounter {
	return &FixedWindowCounter{states: make(map[string]*fixedWindowState)}
}

// Allow returns true if the client is within the rate limit for the current window.
// A new client always succeeds on their first request (count=1 at window open).
func (fw *FixedWindowCounter) Allow(clientID string, rule Rule, now time.Time) bool {
	fw.mu.Lock()
	defer fw.mu.Unlock()

	state, exists := fw.states[clientID]

	// Reset-before-check: a new window resets the counter before anything else
	// so the first request of a fresh window is never blocked by a full previous window.
	if !exists {
		fw.states[clientID] = &fixedWindowState{count: 1, windowStart: now}
		return true
	}
	if now.Sub(state.windowStart) >= rule.Window {
		// Advance windowStart by the number of complete windows that have elapsed
		// rather than resetting to now. This keeps window boundaries fixed relative
		// to the client's first request, so a slow attacker cannot perpetually push
		// the boundary forward by making exactly one request per expiry interval.
		n := int(now.Sub(state.windowStart) / rule.Window)
		state.windowStart = state.windowStart.Add(time.Duration(n) * rule.Window)
		state.count = 1
		return true
	}

	if state.count >= rule.MaxRequests {
		return false
	}
	state.count++
	return true
}

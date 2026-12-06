package main

import (
	"sync"
	"time"
)

// TokenBucket implements the token bucket algorithm. Tokens accumulate at a
// fixed rate up to a maximum (the bucket capacity), and each request consumes
// one token. A quiet client builds up a burst allowance over time.
type tokenBucketState struct {
	tokens     float64
	lastRefill time.Time
}

// TokenBucket holds per-client token state indexed by client ID.
type TokenBucket struct {
	mu     sync.Mutex
	states map[string]*tokenBucketState
}

// NewTokenBucket returns an empty TokenBucket ready for use.
func NewTokenBucket() *TokenBucket {
	return &TokenBucket{states: make(map[string]*tokenBucketState)}
}

// Allow refills tokens proportional to elapsed time, then consumes one token.
// Returns false if the bucket is empty. Refill and consume happen under the
// same lock so the check-then-act is atomic and race-free.
func (tb *TokenBucket) Allow(clientID string, rule Rule, now time.Time) bool {
	tb.mu.Lock()
	defer tb.mu.Unlock()

	state, exists := tb.states[clientID]
	if !exists {
		// A new client starts with a full bucket so the first MaxRequests
		// requests always succeed without having to wait for accumulation.
		tb.states[clientID] = &tokenBucketState{
			tokens:     float64(rule.MaxRequests) - 1,
			lastRefill: now,
		}
		return true
	}

	// Refill and consume happen under the same lock so check-then-act is atomic.
	// Guard against a backward clock (NTP correction or test with decreasing time):
	// a negative elapsed would drain tokens and set lastRefill to an earlier
	// time, causing a cascade of denials until the clock catches back up.
	refillRate := float64(rule.MaxRequests) / rule.Window.Seconds()
	elapsed := now.Sub(state.lastRefill).Seconds()
	if elapsed > 0 {
		state.tokens += elapsed * refillRate
		if state.tokens > float64(rule.MaxRequests) {
			// The bucket allows burst up to MaxRequests; excess tokens are discarded.
			state.tokens = float64(rule.MaxRequests)
		}
		state.lastRefill = now
	}

	if state.tokens < 1 {
		return false
	}
	state.tokens--
	return true
}

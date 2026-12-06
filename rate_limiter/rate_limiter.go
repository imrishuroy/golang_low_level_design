package main

import "sync"

// RateLimiter is the orchestrator. It owns the rule and the current algorithm,
// and delegates per-client decisions to the Strategy. It knows nothing about
// how any algorithm tracks state internally.
type RateLimiter struct {
	rule     Rule
	strategy Strategy
	// mu guards rule and strategy swaps. Each Strategy has a single internal
	// mutex covering all clients, so Allow calls on different clients within
	// the same strategy are serialized at the strategy level.
	mu sync.RWMutex
}

// NewRateLimiter validates inputs at construction so the returned RateLimiter
// is always in a usable state.
func NewRateLimiter(rule Rule, strategy Strategy) (*RateLimiter, error) {
	if err := rule.validate(); err != nil {
		return nil, err
	}
	if strategy == nil {
		return nil, ErrNilStrategy
	}
	return &RateLimiter{rule: rule, strategy: strategy}, nil
}

// Allow returns true if the request from clientID is within the rate limit.
// An empty clientID always returns false: without an identity there is nothing
// to track, and silently allowing it would let any caller bypass the limiter.
func (rl *RateLimiter) Allow(clientID string) bool {
	if clientID == "" {
		return false
	}
	rl.mu.RLock()
	strategy := rl.strategy
	rule := rl.rule
	rl.mu.RUnlock()
	return strategy.Allow(clientID, rule, timeNow())
}

// SetStrategy swaps the algorithm at runtime. Per-client state from the old
// algorithm is discarded because each Strategy owns its own state map.
func (rl *RateLimiter) SetStrategy(strategy Strategy) error {
	if strategy == nil {
		return ErrNilStrategy
	}
	rl.mu.Lock()
	defer rl.mu.Unlock()
	rl.strategy = strategy
	return nil
}

// UpdateRule changes the limit threshold without restarting the limiter.
// Existing per-client state in the strategy continues from where it was;
// only the MaxRequests and Window thresholds change on the next Allow call.
func (rl *RateLimiter) UpdateRule(rule Rule) error {
	if err := rule.validate(); err != nil {
		return err
	}
	rl.mu.Lock()
	defer rl.mu.Unlock()
	rl.rule = rule
	return nil
}

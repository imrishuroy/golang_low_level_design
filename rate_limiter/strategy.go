package main

import "time"

// Strategy is the Strategy pattern applied to rate limiting algorithms.
//
// OCP: adding a new algorithm (leaky bucket, sliding window counter) requires
// only a new file implementing this interface. RateLimiter never changes.
//
// DIP: RateLimiter depends on this interface, not on any concrete type.
//
// Interview signal: "What if we want to support multiple rate limiting
// algorithms?" is the trigger. Without this interface, every new algorithm
// would add an if/else branch inside RateLimiter, violating OCP.
type Strategy interface {
	Allow(clientID string, rule Rule, now time.Time) bool
}

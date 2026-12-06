package main

// Limiter is the contract that every rate-limiting algorithm must satisfy.
// It answers one question: "should this key's request be allowed right now?"
//
// Why an interface instead of a base struct?
// Each algorithm needs fundamentally different per-key state:
//
//	Token Bucket:        tokens (float64), lastRefillTime (int64)
//	Sliding Window Log:  timestamps []int64
//	Fixed Window Counter: count (int), windowStart (int64)
//
// There is no shared state worth pulling into a base struct. An interface
// keeps the contract clean without forcing artificial commonality where none exists.
//
// In interviews, this question often comes up: "Why not an abstract base class?"
// Answer: an abstract base class with no fields and no shared methods is just
// an interface with extra ceremony. Use an interface.
type Limiter interface {
	Allow(key string) RateLimitResult
}

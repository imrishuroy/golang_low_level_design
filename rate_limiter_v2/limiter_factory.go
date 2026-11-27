package main

import "fmt"

// LimiterFactory creates the right Limiter implementation from raw config data.
//
// WHY A FACTORY?
// Config arrives as a heterogeneous map (map[string]any). The "algorithm" field
// is a discriminator that tells us which Limiter type to instantiate. Without a
// factory, this switch statement would be scattered everywhere we need to build
// a limiter. The factory centralizes creation logic in one place.
//
// HOW TO ADD A NEW ALGORITHM:
//  1. Implement the Limiter interface in a new file (e.g., fixed_window_limiter.go).
//  2. Add one new case to the switch below that extracts its parameters from algoConfig.
//  3. The RateLimit orchestrator and all existing Limiter implementations are unchanged.
//
// This is the Open/Closed Principle: the system is open for extension (new algorithms)
// but closed for modification (existing code stays the same).
//
// INTERVIEW TIP: Interviewers often ask "what if you need a new algorithm?" Point to the
// factory and say: "Add a case here, nothing else changes." That answer impresses.
type LimiterFactory struct{}

func (f *LimiterFactory) Create(config map[string]any) Limiter {
	algorithm, _ := config["algorithm"].(string)
	algoConfig, _ := config["algoConfig"].(map[string]any)
	if algoConfig == nil {
		algoConfig = map[string]any{}
	}

	switch algorithm {
	case "TokenBucket":
		capacity := toInt(algoConfig["capacity"])
		refillRate := toInt(algoConfig["refillRatePerSecond"])
		return NewTokenBucketLimiter(capacity, refillRate)

	case "SlidingWindowLog":
		maxRequests := toInt(algoConfig["maxRequests"])
		windowMs := toInt64(algoConfig["windowMs"])
		return NewSlidingWindowLogLimiter(maxRequests, windowMs)

	case "FixedWindowCounter":
		maxRequests := toInt(algoConfig["maxRequests"])
		windowMs := toInt64(algoConfig["windowMs"])
		return NewFixedWindowCounterLimiter(maxRequests, windowMs)

	case "SlidingWindowCounter":
		maxRequests := toInt(algoConfig["maxRequests"])
		windowMs := toInt64(algoConfig["windowMs"])
		return NewSlidingWindowCounterLimiter(maxRequests, windowMs)

	case "LeakyBucket":
		capacity := toInt(algoConfig["capacity"])
		leakRate := toInt(algoConfig["leakRatePerSecond"])
		return NewLeakyBucketLimiter(capacity, leakRate)

	default:
		// Fail fast with a clear error. Silently returning a no-op limiter would
		// be worse: requests would pass through without any rate limiting applied.
		panic(fmt.Sprintf("unknown algorithm: %s", algorithm))
	}
}

// toInt safely converts any to int, returning 0 for unrecognized types.
// This is needed because JSON unmarshalling in Go represents all numbers as float64
// by default, so a JSON config value "capacity": 1000 arrives as float64(1000).
func toInt(value any) int {
	switch v := value.(type) {
	case int:
		return v
	case int32:
		return int(v)
	case int64:
		return int(v)
	case float64:
		return int(v)
	default:
		return 0
	}
}

func toInt64(value any) int64 {
	switch v := value.(type) {
	case int:
		return int64(v)
	case int32:
		return int64(v)
	case int64:
		return v
	case float64:
		return int64(v)
	default:
		return 0
	}
}

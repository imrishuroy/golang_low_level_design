package main

// RateLimit is the facade (entry point) for the entire rate-limiting system.
// External code only ever calls Allow(clientID, endpoint).
//
// DESIGN DECISION: RateLimit owns a map of Limiter instances, one per configured
// endpoint. When a request arrives for an endpoint with no specific rule, we fall
// back to defaultLimiter rather than rejecting outright. Missing-config endpoints
// are still rate-limited (by the default rule), not given unlimited access.
//
// EAGER vs LAZY instantiation:
// All Limiter instances are created upfront in NewRateLimit, not on the first request.
// Eager creation is simpler: the Allow hot path is just a map lookup + delegate.
// Lazy creation would require double-checked locking in Allow itself, which adds
// complexity for minimal benefit at typical scales (dozens to hundreds of endpoints).
type RateLimit struct {
	limiters       map[string]Limiter
	defaultLimiter Limiter // fallback for endpoints without a specific rule
}

// NewRateLimit builds a RateLimit from a list of endpoint configs and a default config.
//
// Each entry in configs must look like:
//
//	{
//	  "endpoint":  "/search",
//	  "algorithm": "TokenBucket",
//	  "algoConfig": {"capacity": 1000, "refillRatePerSecond": 10},
//	}
//
// Configs with a missing or empty "endpoint" key are silently skipped.
// All requests to unconfigured endpoints use defaultConfig.
//
// Note: this is a package-level constructor function, not a method.
// In Go the standard pattern is NewTypeName(...) *TypeName.
func NewRateLimit(configs []map[string]any, defaultConfig map[string]any) *RateLimit {
	factory := LimiterFactory{}
	limiters := make(map[string]Limiter)

	for _, config := range configs {
		endpointValue, ok := config["endpoint"]
		if !ok {
			continue
		}
		endpoint, ok := endpointValue.(string)
		if !ok || endpoint == "" {
			continue
		}
		limiters[endpoint] = factory.Create(config)
	}

	return &RateLimit{
		limiters:       limiters,
		defaultLimiter: factory.Create(defaultConfig),
	}
}

// Allow checks whether clientID's request to endpoint should proceed.
// It is the only public method on RateLimit, keeping the API surface minimal.
//
// Flow:
//  1. Look up the endpoint-specific Limiter.
//  2. If none exists, fall back to defaultLimiter.
//  3. Delegate to the Limiter with clientID as the per-client key.
//
// The Limiter, not RateLimit, owns per-client state. RateLimit only routes.
func (r *RateLimit) Allow(clientID string, endpoint string) RateLimitResult {
	limiter, ok := r.limiters[endpoint]
	if !ok {
		limiter = r.defaultLimiter
	}
	return limiter.Allow(clientID)
}

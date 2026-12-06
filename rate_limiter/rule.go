package main

import "time"

// Rule is the configuration for a rate limiter: how many requests are allowed
// in a given time window.
type Rule struct {
	MaxRequests int
	Window      time.Duration
}

// validate is unexported because only RateLimiter should enforce it.
// Callers supply a Rule literal; validation at construction prevents invalid
// state from ever entering the system.
func (r Rule) validate() error {
	if r.MaxRequests <= 0 {
		return ErrInvalidMaxRequests
	}
	if r.Window <= 0 {
		return ErrInvalidWindow
	}
	return nil
}

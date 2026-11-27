package main

import (
	"sync"
	"time"
)

// SlidingWindowLog implements the sliding window log algorithm. It stores a
// timestamp for every request and counts only those within the last Window
// duration. This is the most accurate algorithm but uses memory proportional
// to MaxRequests per active client.
type SlidingWindowLog struct {
	mu   sync.Mutex
	logs map[string][]time.Time
}

// NewSlidingWindowLog returns an empty SlidingWindowLog ready for use.
func NewSlidingWindowLog() *SlidingWindowLog {
	return &SlidingWindowLog{logs: make(map[string][]time.Time)}
}

// Allow returns true if fewer than MaxRequests timestamps fall within the last Window.
// Timestamps older than the cutoff are pruned on every call to bound memory usage.
func (sw *SlidingWindowLog) Allow(clientID string, rule Rule, now time.Time) bool {
	sw.mu.Lock()
	defer sw.mu.Unlock()

	cutoff := now.Add(-rule.Window)

	// Full scan rather than a prefix scan: we cannot assume timestamps are
	// monotonically increasing (a backward NTP correction can insert an
	// out-of-order entry at the end). A full scan also guarantees that the
	// resulting slice is a fresh allocation, so the GC can collect the old
	// backing array instead of keeping it alive via the sub-slice alias that
	// a prefix-skip (`timestamps[start:]`) would create.
	timestamps := sw.logs[clientID]
	var valid []time.Time
	for _, t := range timestamps {
		if t.After(cutoff) {
			valid = append(valid, t)
		}
	}

	if len(valid) >= rule.MaxRequests {
		sw.logs[clientID] = valid
		return false
	}

	sw.logs[clientID] = append(valid, now)
	return true
}

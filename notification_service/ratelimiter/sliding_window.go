package ratelimiter

import (
	"fmt"
	"sync"
	"time"

	"notification_service/notification"
)

// rateLimitInfo holds the sliding-window counter state for one userID:channel key.
// Unexported -- only SlidingWindowRateLimiter uses this directly.
//
// Sliding window counter keeps two values:
//   PrevCount: how many sends happened in the completed window before this one.
//   CurrCount: how many sends have happened so far in the current window.
//
// The estimated count at any point is:
//   PrevCount * (1 - elapsedFraction) + CurrCount
// This interpolates between the two windows, giving a smooth rolling limit
// without storing individual timestamps (unlike the sliding window log).
type rateLimitInfo struct {
	PrevCount   int
	CurrCount   int
	MaxCount    int
	WindowStart time.Time
	WindowSize  time.Duration
}

// estimatedCount returns the interpolated send count over the rolling window.
// Called only when the window is current (not expired), so elapsedFraction is in [0, 1).
func (r *rateLimitInfo) estimatedCount() float64 {
	elapsed := time.Since(r.WindowStart)
	elapsedFraction := float64(elapsed) / float64(r.WindowSize)
	return float64(r.PrevCount)*(1-elapsedFraction) + float64(r.CurrCount)
}

func (r *rateLimitInfo) isWithinLimit() bool {
	return r.estimatedCount() < float64(r.MaxCount)
}

func (r *rateLimitInfo) isExpired() bool {
	return time.Since(r.WindowStart) >= r.WindowSize
}

// advanceWindow moves the counter forward by one window.
// The current window's count becomes the previous window's count,
// and a fresh current window begins. Called in a loop from AllowSend
// so that multiple fully expired windows are drained correctly.
func (r *rateLimitInfo) advanceWindow() {
	r.PrevCount = r.CurrCount
	r.CurrCount = 0
	r.WindowStart = r.WindowStart.Add(r.WindowSize)
}

func (r *rateLimitInfo) increment() {
	r.CurrCount++
}

// SlidingWindowRateLimiter is an in-memory sliding-window counter implementation
// of the RateLimiter interface.
//
// Locking strategy:
//   mu (sync.RWMutex): guards the limits and keyLocks maps. Many goroutines read
//   concurrently; writes happen only on first access per key.
//
//   per-key mutex (keyLocks[key]): serializes check+advance within AllowSend and
//   increment within RecordSend for the same user+channel key. Different keys
//   are fully independent and proceed in parallel.
type SlidingWindowRateLimiter struct {
	limits   map[string]*rateLimitInfo
	keyLocks map[string]*sync.Mutex
	mu       sync.RWMutex

	defaultMaxCount   int
	defaultWindowSize time.Duration
}

func NewSlidingWindowRateLimiter(maxCount int, windowSize time.Duration) *SlidingWindowRateLimiter {
	return &SlidingWindowRateLimiter{
		limits:            make(map[string]*rateLimitInfo),
		keyLocks:          make(map[string]*sync.Mutex),
		defaultMaxCount:   maxCount,
		defaultWindowSize: windowSize,
	}
}

func (r *SlidingWindowRateLimiter) AllowSend(userID string, ct notification.ChannelType) bool {
	key := buildKey(userID, string(ct))
	mu := r.getOrCreateKeyLock(key)
	mu.Lock()
	defer mu.Unlock()

	info := r.getOrCreateInfo(key)

	// Loop (not if) so that multiple fully elapsed windows are all advanced.
	// A single advance still leaves the window expired when 2+ windows have passed,
	// and estimatedCount() would then produce a negative value that incorrectly
	// allows sends.
	for info.isExpired() {
		info.advanceWindow()
	}

	return info.isWithinLimit()
}

func (r *SlidingWindowRateLimiter) RecordSend(userID string, ct notification.ChannelType) {
	key := buildKey(userID, string(ct))
	mu := r.getOrCreateKeyLock(key)
	mu.Lock()
	defer mu.Unlock()

	r.mu.RLock()
	info, exists := r.limits[key]
	r.mu.RUnlock()

	if !exists {
		return
	}
	info.increment()
}

// getOrCreateInfo returns the rateLimitInfo for key, creating it if needed.
// Uses double-checked locking: fast path under RLock, slow path under Lock.
func (r *SlidingWindowRateLimiter) getOrCreateInfo(key string) *rateLimitInfo {
	r.mu.RLock()
	info, exists := r.limits[key]
	r.mu.RUnlock()
	if exists {
		return info
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if info, exists = r.limits[key]; exists {
		return info
	}
	info = &rateLimitInfo{
		MaxCount:    r.defaultMaxCount,
		WindowStart: time.Now(),
		WindowSize:  r.defaultWindowSize,
	}
	r.limits[key] = info
	return info
}

// getOrCreateKeyLock returns the per-key mutex for key, creating it if needed.
// Uses double-checked locking the same way as getOrCreateInfo.
func (r *SlidingWindowRateLimiter) getOrCreateKeyLock(key string) *sync.Mutex {
	r.mu.RLock()
	mu, exists := r.keyLocks[key]
	r.mu.RUnlock()
	if exists {
		return mu
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if mu, exists = r.keyLocks[key]; exists {
		return mu
	}
	mu = &sync.Mutex{}
	r.keyLocks[key] = mu
	return mu
}

func buildKey(userID string, channel string) string {
	return fmt.Sprintf("%s:%s", userID, channel)
}

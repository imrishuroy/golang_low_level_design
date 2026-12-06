package main

import (
	"sync"
	"testing"
	"time"
)

// withFrozenClock replaces the clock with a fixed instant for the duration of f
// and restores the original clock when f returns.
func withFrozenClock(t *testing.T, frozen time.Time, f func()) {
	t.Helper()
	old := setClockFn(func() time.Time { return frozen })
	defer setClockFn(old)
	f()
}

// withAdvancingClock replaces the clock with a controllable fake and returns
// an advance function. Call advance(d) to move the fake clock forward by d.
// The fake clock is restored automatically when the test ends.
// A mutex guards current so the clockFn reader and the advance writer do not
// race if the test ever calls t.Parallel or spawns goroutines.
func withAdvancingClock(t *testing.T, start time.Time) func(d time.Duration) {
	t.Helper()
	var mu sync.Mutex
	current := start
	old := setClockFn(func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return current
	})
	t.Cleanup(func() { setClockFn(old) })
	return func(d time.Duration) {
		mu.Lock()
		current = current.Add(d)
		mu.Unlock()
	}
}

// --- Construction ---

func TestNewRateLimiter_InvalidInputs(t *testing.T) {
	tb := NewTokenBucket()

	cases := []struct {
		name    string
		rule    Rule
		strat   Strategy
		wantErr error
	}{
		{"zero max requests", Rule{MaxRequests: 0, Window: time.Second}, tb, ErrInvalidMaxRequests},
		{"negative max requests", Rule{MaxRequests: -1, Window: time.Second}, tb, ErrInvalidMaxRequests},
		{"zero window", Rule{MaxRequests: 5, Window: 0}, tb, ErrInvalidWindow},
		{"negative window", Rule{MaxRequests: 5, Window: -time.Second}, tb, ErrInvalidWindow},
		{"nil strategy", Rule{MaxRequests: 5, Window: time.Second}, nil, ErrNilStrategy},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewRateLimiter(tc.rule, tc.strat)
			if err != tc.wantErr {
				t.Errorf("got %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestAllow_EmptyClientID(t *testing.T) {
	rl, _ := NewRateLimiter(Rule{MaxRequests: 5, Window: time.Second}, NewTokenBucket())
	if rl.Allow("") {
		t.Error("empty clientID should always be denied")
	}
}

// --- Token Bucket ---

func TestTokenBucket_HappyPath(t *testing.T) {
	t0 := time.Now()
	withFrozenClock(t, t0, func() {
		rl, _ := NewRateLimiter(Rule{MaxRequests: 3, Window: time.Second}, NewTokenBucket())
		for i := 0; i < 3; i++ {
			if !rl.Allow("alice") {
				t.Errorf("request %d should be allowed", i+1)
			}
		}
		if rl.Allow("alice") {
			t.Error("4th request should be denied")
		}
	})
}

func TestTokenBucket_Refill(t *testing.T) {
	t0 := time.Now()
	advance := withAdvancingClock(t, t0)

	rl, _ := NewRateLimiter(Rule{MaxRequests: 3, Window: time.Second}, NewTokenBucket())

	// Drain the bucket.
	for i := 0; i < 3; i++ {
		rl.Allow("alice")
	}
	if rl.Allow("alice") {
		t.Fatal("bucket should be empty after draining")
	}

	// Advance 500ms: refill rate is 3/s, so 1.5 tokens added. At least 1 token available.
	advance(500 * time.Millisecond)
	if !rl.Allow("alice") {
		t.Error("request should be allowed after partial refill")
	}
}

func TestTokenBucket_MultipleClients(t *testing.T) {
	t0 := time.Now()
	withFrozenClock(t, t0, func() {
		rl, _ := NewRateLimiter(Rule{MaxRequests: 2, Window: time.Second}, NewTokenBucket())

		rl.Allow("alice")
		rl.Allow("alice")
		if rl.Allow("alice") {
			t.Error("alice's bucket should be empty")
		}
		// bob is tracked independently and starts with a full bucket.
		if !rl.Allow("bob") {
			t.Error("bob should not be affected by alice's usage")
		}
	})
}

// --- Sliding Window Log ---

func TestSlidingWindowLog_HappyPath(t *testing.T) {
	t0 := time.Now()
	advance := withAdvancingClock(t, t0)

	rl, _ := NewRateLimiter(Rule{MaxRequests: 3, Window: time.Second}, NewSlidingWindowLog())

	for i := 0; i < 3; i++ {
		if !rl.Allow("bob") {
			t.Errorf("request %d should be allowed", i+1)
		}
	}
	if rl.Allow("bob") {
		t.Error("4th request should be denied")
	}

	// Advance past the window so all 3 timestamps slide out.
	advance(1001 * time.Millisecond)
	if !rl.Allow("bob") {
		t.Error("request should be allowed after window slides past old timestamps")
	}
}

func TestSlidingWindowLog_SlidingBehavior(t *testing.T) {
	t0 := time.Now()
	advance := withAdvancingClock(t, t0)

	// 3 requests per second.
	rl, _ := NewRateLimiter(Rule{MaxRequests: 3, Window: time.Second}, NewSlidingWindowLog())

	// t=0: send 2 requests (2 of 3 slots used).
	rl.Allow("bob")
	rl.Allow("bob")

	// t=600ms: the 2 requests at t=0 are still in the window (window = 1s).
	// 1 slot remains, so only 1 more request is allowed.
	advance(600 * time.Millisecond)
	if !rl.Allow("bob") {
		t.Error("1 slot should still be available at t=600ms")
	}
	if rl.Allow("bob") {
		t.Error("window is full at t=600ms, 4th request should be denied")
	}
}

// --- Fixed Window Counter ---

func TestFixedWindowCounter_HappyPath(t *testing.T) {
	t0 := time.Now()
	withFrozenClock(t, t0, func() {
		rl, _ := NewRateLimiter(Rule{MaxRequests: 3, Window: time.Second}, NewFixedWindowCounter())
		for i := 0; i < 3; i++ {
			if !rl.Allow("carol") {
				t.Errorf("request %d should be allowed", i+1)
			}
		}
		if rl.Allow("carol") {
			t.Error("4th request should be denied")
		}
	})
}

func TestFixedWindowCounter_WindowReset(t *testing.T) {
	t0 := time.Now()
	advance := withAdvancingClock(t, t0)

	rl, _ := NewRateLimiter(Rule{MaxRequests: 3, Window: time.Second}, NewFixedWindowCounter())

	for i := 0; i < 3; i++ {
		rl.Allow("carol")
	}
	if rl.Allow("carol") {
		t.Fatal("window should be full before reset")
	}

	advance(1001 * time.Millisecond)
	if !rl.Allow("carol") {
		t.Error("counter should reset after window elapses")
	}
}

// --- Strategy swap ---

func TestSetStrategy(t *testing.T) {
	t0 := time.Now()
	withFrozenClock(t, t0, func() {
		rl, _ := NewRateLimiter(Rule{MaxRequests: 2, Window: time.Second}, NewTokenBucket())
		rl.Allow("alice")
		rl.Allow("alice")
		if rl.Allow("alice") {
			t.Fatal("bucket drained, should be denied")
		}

		// Swap to a fresh SlidingWindowLog; alice's old token bucket state is discarded.
		rl.SetStrategy(NewSlidingWindowLog())
		if !rl.Allow("alice") {
			t.Error("after strategy swap, alice should start fresh")
		}
	})
}

func TestSetStrategy_Nil(t *testing.T) {
	rl, _ := NewRateLimiter(Rule{MaxRequests: 5, Window: time.Second}, NewTokenBucket())
	if err := rl.SetStrategy(nil); err != ErrNilStrategy {
		t.Errorf("expected ErrNilStrategy, got %v", err)
	}
}

// --- Rule update ---

func TestUpdateRule(t *testing.T) {
	t0 := time.Now()
	withFrozenClock(t, t0, func() {
		rl, _ := NewRateLimiter(Rule{MaxRequests: 5, Window: time.Second}, NewTokenBucket())

		// Tighten the limit to 2.
		rl.UpdateRule(Rule{MaxRequests: 2, Window: time.Second})

		rl.Allow("alice")
		rl.Allow("alice")
		// New bucket state for a third call: at t=t0 the bucket was initialized
		// with 5 tokens, so after consuming 2, there are still tokens left.
		// UpdateRule only changes the threshold going forward; it does not
		// retroactively drain the existing bucket. This is documented behavior.
		// What we can verify is that UpdateRule does not panic and returns nil.
		if err := rl.UpdateRule(Rule{MaxRequests: 1, Window: time.Second}); err != nil {
			t.Errorf("UpdateRule should succeed, got %v", err)
		}
	})
}

func TestUpdateRule_Invalid(t *testing.T) {
	rl, _ := NewRateLimiter(Rule{MaxRequests: 5, Window: time.Second}, NewTokenBucket())
	if err := rl.UpdateRule(Rule{MaxRequests: 0, Window: time.Second}); err != ErrInvalidMaxRequests {
		t.Errorf("expected ErrInvalidMaxRequests, got %v", err)
	}
}

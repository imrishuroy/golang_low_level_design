package retry

// Tests run with: go test ./retry/... -v

import (
	"testing"
	"time"
)

// ---- ShouldRetry ----

func TestShouldRetry_UnderLimit_ReturnsTrue(t *testing.T) {
	p := &Policy{MaxRetries: 3}
	for i := 0; i < 3; i++ {
		if !p.ShouldRetry(i) {
			t.Errorf("expected ShouldRetry(retryCount=%d) to return true with MaxRetries=3", i)
		}
	}
}

func TestShouldRetry_AtLimit_ReturnsFalse(t *testing.T) {
	p := &Policy{MaxRetries: 3}
	if p.ShouldRetry(3) {
		t.Error("expected ShouldRetry(3) to return false when MaxRetries=3")
	}
}

func TestShouldRetry_AboveLimit_ReturnsFalse(t *testing.T) {
	p := &Policy{MaxRetries: 3}
	if p.ShouldRetry(10) {
		t.Error("expected ShouldRetry(10) to return false when MaxRetries=3")
	}
}

func TestShouldRetry_ZeroMaxRetries_AlwaysFalse(t *testing.T) {
	p := &Policy{MaxRetries: 0}
	if p.ShouldRetry(0) {
		t.Error("expected no retries when MaxRetries=0")
	}
}

// ---- GetBackoffDelay (no jitter) ----

func TestGetBackoffDelay_NoJitter_ExponentialGrowth(t *testing.T) {
	p := &Policy{
		BaseDelay:  1 * time.Second,
		MaxDelay:   60 * time.Second,
		Jitter:     false,
	}
	cases := []struct {
		retryCount int
		want       time.Duration
	}{
		{1, 2 * time.Second},  // 1s * 2^1
		{2, 4 * time.Second},  // 1s * 2^2
		{3, 8 * time.Second},  // 1s * 2^3
		{4, 16 * time.Second}, // 1s * 2^4
	}
	for _, tc := range cases {
		got := p.GetBackoffDelay(tc.retryCount)
		if got != tc.want {
			t.Errorf("retryCount=%d: got %v, want %v", tc.retryCount, got, tc.want)
		}
	}
}

func TestGetBackoffDelay_NoJitter_CapsAtMaxDelay(t *testing.T) {
	p := &Policy{
		BaseDelay: 1 * time.Second,
		MaxDelay:  10 * time.Second,
		Jitter:    false,
	}
	// retryCount=6: 1s * 2^6 = 64s, which exceeds MaxDelay=10s.
	got := p.GetBackoffDelay(6)
	if got != 10*time.Second {
		t.Errorf("expected delay capped at MaxDelay=10s, got %v", got)
	}
}

// ---- GetBackoffDelay (with jitter) ----

func TestGetBackoffDelay_WithJitter_InRange(t *testing.T) {
	p := &Policy{
		BaseDelay: 1 * time.Second,
		MaxDelay:  60 * time.Second,
		Jitter:    true,
	}
	// retryCount=3: cap = 1s * 2^3 = 8s. Jitter gives [0, 8s].
	for range 100 {
		got := p.GetBackoffDelay(3)
		if got < 0 || got > 8*time.Second {
			t.Errorf("jitter delay out of [0, 8s] range: %v", got)
		}
	}
}

func TestGetBackoffDelay_WithJitter_CapsAtMaxDelay(t *testing.T) {
	p := &Policy{
		BaseDelay: 1 * time.Second,
		MaxDelay:  5 * time.Second,
		Jitter:    true,
	}
	// retryCount=10: uncapped would be 1024s, capped to 5s. Jitter gives [0, 5s].
	for range 100 {
		got := p.GetBackoffDelay(10)
		if got < 0 || got > 5*time.Second {
			t.Errorf("jittered delay exceeds MaxDelay=5s: %v", got)
		}
	}
}

func TestGetBackoffDelay_ZeroBaseDelay_ReturnsZero(t *testing.T) {
	p := &Policy{BaseDelay: 0, MaxDelay: 0, Jitter: false}
	got := p.GetBackoffDelay(5)
	if got != 0 {
		t.Errorf("expected zero delay with BaseDelay=MaxDelay=0, got %v", got)
	}
}

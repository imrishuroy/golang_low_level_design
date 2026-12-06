package ratelimiter

// Tests run with: go test ./ratelimiter/... -race -v

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"notification_service/notification"
)

// ---- AllowSend basic behavior ----

func TestAllowSend_FirstCall_ReturnsTrue(t *testing.T) {
	rl := NewSlidingWindowRateLimiter(5, time.Minute)
	if !rl.AllowSend("user1", notification.ChannelEmail) {
		t.Error("expected allow on the very first call")
	}
}

func TestAllowSend_UnderLimit_ReturnsTrue(t *testing.T) {
	rl := NewSlidingWindowRateLimiter(5, time.Minute)
	for i := range 4 {
		if !rl.AllowSend("user1", notification.ChannelEmail) {
			t.Fatalf("expected allow on call %d (limit 5)", i+1)
		}
		rl.RecordSend("user1", notification.ChannelEmail)
	}
	if !rl.AllowSend("user1", notification.ChannelEmail) {
		t.Error("expected allow at count 4 with limit 5")
	}
}

func TestAllowSend_AtLimit_ReturnsFalse(t *testing.T) {
	rl := NewSlidingWindowRateLimiter(3, time.Minute)
	for i := range 3 {
		if !rl.AllowSend("user1", notification.ChannelEmail) {
			t.Fatalf("expected allow on call %d", i+1)
		}
		rl.RecordSend("user1", notification.ChannelEmail)
	}
	if rl.AllowSend("user1", notification.ChannelEmail) {
		t.Error("expected denial when count equals limit")
	}
}

// ---- Key independence ----

func TestAllowSend_DifferentUser_IsIndependent(t *testing.T) {
	rl := NewSlidingWindowRateLimiter(1, time.Minute)
	rl.AllowSend("user1", notification.ChannelEmail)
	rl.RecordSend("user1", notification.ChannelEmail)
	// user1:EMAIL is at the limit, user2:EMAIL should not be affected
	if !rl.AllowSend("user2", notification.ChannelEmail) {
		t.Error("different user should not be rate limited")
	}
}

func TestAllowSend_DifferentChannel_IsIndependent(t *testing.T) {
	rl := NewSlidingWindowRateLimiter(1, time.Minute)
	rl.AllowSend("user1", notification.ChannelEmail)
	rl.RecordSend("user1", notification.ChannelEmail)
	// user1:EMAIL is at the limit, user1:SMS should not be affected
	if !rl.AllowSend("user1", notification.ChannelSMS) {
		t.Error("different channel for the same user should not be rate limited")
	}
}

// ---- Window advancement ----

// TestAllowSend_WindowExpired_ResetsCount verifies that after a window elapses
// the counter resets and sends are allowed again.
// White-box: sets WindowStart directly to avoid sleeping.
func TestAllowSend_WindowExpired_ResetsCount(t *testing.T) {
	rl := NewSlidingWindowRateLimiter(2, time.Hour)

	// Fill to limit.
	for range 2 {
		rl.AllowSend("u1", notification.ChannelEmail)
		rl.RecordSend("u1", notification.ChannelEmail)
	}
	if rl.AllowSend("u1", notification.ChannelEmail) {
		t.Fatal("expected denial at limit before window expiry")
	}

	// Backdate the window start by 2 hours to simulate expiry.
	key := buildKey("u1", string(notification.ChannelEmail))
	rl.mu.Lock()
	rl.limits[key].WindowStart = time.Now().Add(-2 * time.Hour)
	rl.mu.Unlock()

	if !rl.AllowSend("u1", notification.ChannelEmail) {
		t.Error("expected allow after window expiry")
	}
}

// TestAllowSend_MultipleWindowsExpired verifies that the for-loop in AllowSend
// drains all expired windows, not just one.
// Without the loop, estimatedCount() would receive elapsedFraction > 1 and
// produce a negative value, incorrectly allowing sends.
func TestAllowSend_MultipleWindowsExpired_ResetsCount(t *testing.T) {
	rl := NewSlidingWindowRateLimiter(2, time.Hour)

	for range 2 {
		rl.AllowSend("u1", notification.ChannelEmail)
		rl.RecordSend("u1", notification.ChannelEmail)
	}
	if rl.AllowSend("u1", notification.ChannelEmail) {
		t.Fatal("expected denial at limit")
	}

	// Backdate by 5 hours (5 full windows expired).
	key := buildKey("u1", string(notification.ChannelEmail))
	rl.mu.Lock()
	rl.limits[key].WindowStart = time.Now().Add(-5 * time.Hour)
	rl.mu.Unlock()

	if !rl.AllowSend("u1", notification.ChannelEmail) {
		t.Error("expected allow after multiple window expiry (loop fix)")
	}
}

// ---- RecordSend behavior ----

func TestRecordSend_WithoutPriorAllowSend_DoesNotPanic(t *testing.T) {
	rl := NewSlidingWindowRateLimiter(3, time.Minute)
	// RecordSend on a key that has no entry yet should be a silent no-op.
	rl.RecordSend("brand-new-user", notification.ChannelEmail)
}

func TestRecordSend_IncreasesCount(t *testing.T) {
	rl := NewSlidingWindowRateLimiter(2, time.Minute)
	for range 2 {
		rl.AllowSend("u1", notification.ChannelEmail)
		rl.RecordSend("u1", notification.ChannelEmail)
	}
	// Count is now 2 which equals the limit, so AllowSend should be false.
	if rl.AllowSend("u1", notification.ChannelEmail) {
		t.Error("expected denial: RecordSend should have incremented count to limit")
	}
}

// ---- Concurrency ----

// TestConcurrency_NoDataRace confirms that concurrent AllowSend+RecordSend
// for different users does not cause data races.
// Run with: go test -race ./ratelimiter/...
func TestConcurrency_NoDataRace(t *testing.T) {
	rl := NewSlidingWindowRateLimiter(50, time.Minute)
	var wg sync.WaitGroup
	for i := range 100 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			userID := fmt.Sprintf("user%d", i%10) // 10 different users
			if rl.AllowSend(userID, notification.ChannelEmail) {
				rl.RecordSend(userID, notification.ChannelEmail)
			}
		}(i)
	}
	wg.Wait()
}

// TestConcurrency_SameKey_NoDataRace confirms that concurrent access to the
// same user+channel key is serialized correctly by the per-key lock.
func TestConcurrency_SameKey_NoDataRace(t *testing.T) {
	const limit = 10
	rl := NewSlidingWindowRateLimiter(limit, time.Minute)
	var wg sync.WaitGroup
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if rl.AllowSend("shareduser", notification.ChannelEmail) {
				rl.RecordSend("shareduser", notification.ChannelEmail)
			}
		}()
	}
	wg.Wait()
}

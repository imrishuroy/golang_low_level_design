package batch

// Tests run with: go test ./batch/... -race -v

import (
	"sync"
	"testing"
	"time"

	"notification_service/notification"
)

// makeNotif returns a minimal Notification for the given user and channel.
func makeNotif(userID string, ct notification.ChannelType) notification.Notification {
	return notification.Notification{
		UserID:      userID,
		ChannelType: ct,
	}
}

// ---- Size trigger ----

func TestAdd_BelowMaxSize_DoesNotFlush(t *testing.T) {
	flushed := make(chan []notification.Notification, 1)
	p := NewProcessor(2, time.Minute, func(ns []notification.Notification) {
		flushed <- ns
	})

	p.Add(makeNotif("u1", notification.ChannelEmail))

	select {
	case <-flushed:
		t.Error("expected no flush after adding 1 notification with maxBatchSize=2")
	default:
		// correct: nothing flushed yet
	}
}

func TestAdd_ReachesMaxSize_FlushesImmediately(t *testing.T) {
	flushed := make(chan []notification.Notification, 1)
	p := NewProcessor(2, time.Minute, func(ns []notification.Notification) {
		flushed <- ns
	})

	p.Add(makeNotif("u1", notification.ChannelEmail)) // batch has 1
	p.Add(makeNotif("u1", notification.ChannelEmail)) // batch has 2 -> flush

	select {
	case ns := <-flushed:
		if len(ns) != 2 {
			t.Errorf("expected 2 notifications in flush, got %d", len(ns))
		}
	case <-time.After(200 * time.Millisecond):
		t.Fatal("size-triggered flush did not fire within 200ms")
	}
}

func TestAdd_SeparateKeys_AreIndependent(t *testing.T) {
	// Two user+channel combos: u1:EMAIL and u2:EMAIL are separate batches.
	// With maxBatchSize=2, adding 1 to each should not trigger a flush.
	flushed := make(chan []notification.Notification, 2)
	p := NewProcessor(2, time.Minute, func(ns []notification.Notification) {
		flushed <- ns
	})

	p.Add(makeNotif("u1", notification.ChannelEmail))
	p.Add(makeNotif("u2", notification.ChannelEmail))

	select {
	case <-flushed:
		t.Error("expected no flush: each key has only 1 item, maxBatchSize=2")
	default:
	}
}

// ---- Manual Flush / FlushAll ----

func TestFlush_ManuallyFlushesBatch(t *testing.T) {
	flushed := make(chan []notification.Notification, 1)
	p := NewProcessor(100, time.Minute, func(ns []notification.Notification) {
		flushed <- ns
	})

	p.Add(makeNotif("u1", notification.ChannelEmail))

	key := buildKey("u1", notification.ChannelEmail)
	p.Flush(key)

	select {
	case ns := <-flushed:
		if len(ns) != 1 {
			t.Errorf("expected 1 notification, got %d", len(ns))
		}
	case <-time.After(200 * time.Millisecond):
		t.Fatal("Flush() did not deliver notifications within 200ms")
	}
}

func TestFlush_EmptyBatch_DoesNotCallFlushFn(t *testing.T) {
	called := false
	p := NewProcessor(10, time.Minute, func(ns []notification.Notification) {
		called = true
	})
	key := buildKey("nobody", notification.ChannelEmail)
	p.Flush(key) // key doesn't exist, should be a no-op
	time.Sleep(20 * time.Millisecond)
	if called {
		t.Error("flushFn should not be called for a non-existent batch")
	}
}

func TestFlushAll_FlushesPendingBatches(t *testing.T) {
	var mu sync.Mutex
	var total int
	done := make(chan struct{})

	p := NewProcessor(100, time.Minute, func(ns []notification.Notification) {
		mu.Lock()
		total += len(ns)
		if total >= 3 {
			close(done)
		}
		mu.Unlock()
	})

	p.Add(makeNotif("u1", notification.ChannelEmail))
	p.Add(makeNotif("u2", notification.ChannelEmail))
	p.Add(makeNotif("u1", notification.ChannelSMS))
	// Three separate batches (u1:EMAIL, u2:EMAIL, u1:SMS), each with 1 item.

	p.FlushAll()

	select {
	case <-done:
		// All 3 notifications were flushed.
	case <-time.After(300 * time.Millisecond):
		mu.Lock()
		got := total
		mu.Unlock()
		t.Errorf("FlushAll: expected 3 notifications flushed, got %d", got)
	}
}

// ---- Time trigger ----

func TestStart_TimeTrigger_FlushesBatch(t *testing.T) {
	flushed := make(chan []notification.Notification, 1)
	// 20ms window so the test completes quickly.
	p := NewProcessor(100, 20*time.Millisecond, func(ns []notification.Notification) {
		flushed <- ns
	})
	p.Start()
	defer p.Stop()

	p.Add(makeNotif("u1", notification.ChannelEmail))

	select {
	case ns := <-flushed:
		if len(ns) != 1 {
			t.Errorf("expected 1 notification in time-triggered flush, got %d", len(ns))
		}
	case <-time.After(300 * time.Millisecond):
		t.Fatal("time-triggered flush did not fire within 300ms")
	}
}

// ---- Stop idempotency ----

func TestStop_CalledTwice_DoesNotPanic(t *testing.T) {
	p := NewProcessor(10, time.Minute, func(_ []notification.Notification) {})
	p.Start()
	p.Stop()
	p.Stop() // second Stop must not panic (sync.Once guard)
}

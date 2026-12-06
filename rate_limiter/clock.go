package main

import (
	"sync"
	"time"
)

var (
	clockMu sync.RWMutex
	clockFn func() time.Time = time.Now
)

// timeNow returns the current time through a swappable function so tests can
// substitute a fake clock. The RWMutex makes the swap race-free when tests
// run concurrently: readers (strategy calls) take a read lock; the test
// helper takes a write lock only during the brief swap, not during the test body.
func timeNow() time.Time {
	clockMu.RLock()
	fn := clockFn
	clockMu.RUnlock()
	return fn()
}

// setClockFn replaces the clock function and returns the previous one so the
// caller can restore it. Only used by tests.
func setClockFn(fn func() time.Time) func() time.Time {
	clockMu.Lock()
	old := clockFn
	clockFn = fn
	clockMu.Unlock()
	return old
}

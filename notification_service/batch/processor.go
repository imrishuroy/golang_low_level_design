package batch

import (
	"fmt"
	"sync"
	"time"

	"notification_service/notification"
)

// Processor accumulates notifications by user+channel key and flushes them
// on a size trigger (batch full) or a time trigger (window elapsed).
//
// flushFn is a callback -- the service passes its own send logic here,
// keeping Processor decoupled from channels and everything else.
//
// Note: flush runs flushFn in a new goroutine so a slow channel send does not
// block the processor. This means FlushAll during shutdown may return before
// all in-flight sends complete. For a demo this is acceptable; production code
// would use a WaitGroup to drain them before exiting.
type Processor struct {
	batches        map[string]*notification.NotificationBatch
	mu             sync.Mutex // mixed read+write; plain Mutex is correct here
	maxBatchSize   int
	windowDuration time.Duration
	flushFn        func([]notification.Notification)
	stopCh         chan struct{}
	stopOnce       sync.Once // prevents double-close panic if Stop is called twice
}

func NewProcessor(
	maxBatchSize int,
	windowDuration time.Duration,
	flushFn func([]notification.Notification),
) *Processor {
	return &Processor{
		batches:        make(map[string]*notification.NotificationBatch),
		maxBatchSize:   maxBatchSize,
		windowDuration: windowDuration,
		flushFn:        flushFn,
		stopCh:         make(chan struct{}),
	}
}

// Add appends a notification to its batch.
// Triggers an immediate flush if the batch reaches maxBatchSize.
func (p *Processor) Add(n notification.Notification) {
	key := buildKey(n.UserID, n.ChannelType)

	p.mu.Lock()
	defer p.mu.Unlock()

	batch, exists := p.batches[key]
	if !exists {
		batch = &notification.NotificationBatch{
			BatchKey:  key,
			CreatedAt: time.Now(),
		}
		p.batches[key] = batch
	}

	batch.Notifications = append(batch.Notifications, n)

	if len(batch.Notifications) >= p.maxBatchSize {
		p.flush(key)
	}
}

// Flush sends all notifications in the named batch and removes it.
func (p *Processor) Flush(key string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.flush(key)
}

// FlushAll flushes every pending batch. Used on shutdown.
func (p *Processor) FlushAll() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for key := range p.batches {
		p.flush(key)
	}
}

// flush is the internal (lock-already-held) flush. Never call without holding mu.
func (p *Processor) flush(key string) {
	batch, exists := p.batches[key]
	if !exists || len(batch.Notifications) == 0 {
		return
	}

	// Copy before deleting so the goroutine holds a snapshot, not a live reference.
	notifications := make([]notification.Notification, len(batch.Notifications))
	copy(notifications, batch.Notifications)
	delete(p.batches, key)

	go p.flushFn(notifications)
}

// Start launches the background ticker for time-based flushing.
func (p *Processor) Start() {
	ticker := time.NewTicker(p.windowDuration)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				p.sweepExpiredBatches()
			case <-p.stopCh:
				return
			}
		}
	}()
}

// Stop shuts down the background ticker.
// Safe to call multiple times -- the sync.Once prevents a double-close panic.
func (p *Processor) Stop() {
	p.stopOnce.Do(func() {
		close(p.stopCh)
	})
}

func (p *Processor) sweepExpiredBatches() {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	for key, batch := range p.batches {
		if now.Sub(batch.CreatedAt) >= p.windowDuration {
			p.flush(key)
		}
	}
}

func buildKey(userID string, ct notification.ChannelType) string {
	return fmt.Sprintf("%s:%s", userID, string(ct))
}

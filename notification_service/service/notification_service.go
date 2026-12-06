package service

import (
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"notification_service/batch"
	"notification_service/channel"
	"notification_service/notification"
	"notification_service/preferences"
	"notification_service/ratelimiter"
	"notification_service/retry"
	"notification_service/template"
)

// notifIDCounter generates unique notification IDs.
// time.Now().UnixNano() collides when multiple goroutines call it in the same
// nanosecond (common in SendBulkNotifications), causing history overwrites.
// An atomic counter guarantees uniqueness without locks.
var notifIDCounter atomic.Int64

// NotificationService is the facade -- the single entry point for all callers.
// It coordinates every subsystem: preferences, rate limiting, template rendering,
// channel selection, and retry. Callers never touch any subsystem directly.
type NotificationService struct {
	rateLimiter     ratelimiter.RateLimiter
	templateManager template.Manager
	userPrefs       preferences.Manager
	channelFactory  *channel.Factory
	batchProcessor  *batch.Processor
	retryPolicy     *retry.Policy
	history         sync.Map // notificationID -> NotificationResult
}

func NewNotificationService(
	rl ratelimiter.RateLimiter,
	tm template.Manager,
	up preferences.Manager,
	cf *channel.Factory,
	rp *retry.Policy,
	maxBatchSize int,
	batchWindow time.Duration,
) *NotificationService {
	svc := &NotificationService{
		rateLimiter:     rl,
		templateManager: tm,
		userPrefs:       up,
		channelFactory:  cf,
		retryPolicy:     rp,
	}
	svc.batchProcessor = batch.NewProcessor(maxBatchSize, batchWindow, svc.flushBatch)
	svc.batchProcessor.Start()
	return svc
}

// SendNotification is the main entry point.
// Flow: validate preferences -> route by priority -> render -> send -> retry if needed.
func (s *NotificationService) SendNotification(n notification.Notification) notification.NotificationResult {
	n.ID = generateID()
	n.Status = notification.StatusPending
	n.CreatedAt = time.Now()

	if !s.isChannelEnabled(n.UserID, n.ChannelType) {
		return s.failResult(n.ID, "channel not enabled for this user")
	}

	if !s.userPrefs.IsOptedIn(n.UserID, n.Type) {
		return s.failResult(n.ID, fmt.Sprintf("user opted out of notification type %q", n.Type))
	}

	switch n.Priority {

	case notification.PriorityUrgent:
		// URGENT skips both rate limiting and batching -- send immediately.
		return s.renderAndSend(n)

	case notification.PriorityHigh:
		// HIGH skips batching but respects the rate limit.
		if !s.rateLimiter.AllowSend(n.UserID, n.ChannelType) {
			return s.failResult(n.ID, "rate limit exceeded")
		}
		return s.renderAndSend(n)

	default: // LOW, MEDIUM
		if !s.rateLimiter.AllowSend(n.UserID, n.ChannelType) {
			return s.failResult(n.ID, "rate limit exceeded")
		}

		ch, err := s.channelFactory.CreateChannel(n.ChannelType)
		if err != nil {
			return s.failResult(n.ID, err.Error())
		}
		if ch.SupportsBatching() {
			// Accepted for batching -- will be sent when the batch flushes.
			// Return PENDING so the caller knows the notification is queued, not dropped.
			s.batchProcessor.Add(n)
			return notification.NotificationResult{
				NotificationID: n.ID,
				Success:        true,
				Status:         notification.StatusPending,
				SentAt:         time.Now(),
			}
		}

		return s.renderAndSend(n)
	}
}

// SendBulkNotifications sends to multiple users concurrently.
func (s *NotificationService) SendBulkNotifications(ns []notification.Notification) []notification.NotificationResult {
	results := make([]notification.NotificationResult, len(ns))
	var wg sync.WaitGroup

	for i, n := range ns {
		wg.Add(1)
		go func(idx int, notif notification.Notification) {
			defer wg.Done()
			results[idx] = s.SendNotification(notif)
		}(i, n)
	}

	wg.Wait()
	return results
}

// GetNotificationStatus looks up a past result by notification ID.
func (s *NotificationService) GetNotificationStatus(id string) (notification.NotificationResult, bool) {
	val, ok := s.history.Load(id)
	if !ok {
		return notification.NotificationResult{}, false
	}
	return val.(notification.NotificationResult), true
}

// Stop flushes all pending batches and shuts down the batch processor.
// Call this during graceful shutdown.
func (s *NotificationService) Stop() {
	s.batchProcessor.FlushAll()
	s.batchProcessor.Stop()
}

// renderAndSend renders the template (if any) then sends via the channel with retry.
func (s *NotificationService) renderAndSend(n notification.Notification) notification.NotificationResult {
	if n.TemplateID != "" {
		msg, err := s.templateManager.RenderTemplate(n.TemplateID, n.Variables)
		if err != nil {
			return s.failResult(n.ID, err.Error())
		}
		n.Message = msg
	}

	ch, err := s.channelFactory.CreateChannel(n.ChannelType)
	if err != nil {
		return s.failResult(n.ID, err.Error())
	}

	return s.sendWithRetry(n, ch)
}

// sendWithRetry sends via the channel and retries on failure with exponential backoff.
// RecordSend is called only on success so failed attempts do not count against the limit.
func (s *NotificationService) sendWithRetry(n notification.Notification, ch channel.Channel) notification.NotificationResult {
	for {
		result := ch.Send(n)

		if result.Success {
			// URGENT bypasses rate limiting entirely -- skip RecordSend too.
			if n.Priority != notification.PriorityUrgent {
				s.rateLimiter.RecordSend(n.UserID, n.ChannelType)
			}
			s.history.Store(n.ID, result)
			return result
		}

		if !s.retryPolicy.ShouldRetry(n.RetryCount) {
			result.Status = notification.StatusFailed
			s.history.Store(n.ID, result)
			return result
		}

		n.RetryCount++
		delay := s.retryPolicy.GetBackoffDelay(n.RetryCount)
		time.Sleep(delay)
	}
}

// flushBatch is passed as the callback to BatchProcessor.
// Called in a goroutine by the processor when a batch is ready to send.
func (s *NotificationService) flushBatch(notifications []notification.Notification) {
	for _, n := range notifications {
		s.renderAndSend(n)
	}
}

func (s *NotificationService) isChannelEnabled(userID string, ct notification.ChannelType) bool {
	return slices.Contains(s.userPrefs.GetEnabledChannels(userID), ct)
}

func (s *NotificationService) failResult(id string, reason string) notification.NotificationResult {
	result := notification.NotificationResult{
		NotificationID: id,
		Success:        false,
		Error:          reason,
		Status:         notification.StatusFailed,
		SentAt:         time.Now(),
	}
	s.history.Store(id, result)
	return result
}

func generateID() string {
	return fmt.Sprintf("notif-%d", notifIDCounter.Add(1))
}

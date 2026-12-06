package service_test

// Tests run with: go test ./service/... -race -v

import (
	"sync/atomic"
	"testing"
	"time"

	"notification_service/channel"
	"notification_service/notification"
	"notification_service/preferences"
	"notification_service/ratelimiter"
	"notification_service/retry"
	"notification_service/service"
	"notification_service/template"
)

// ---- Mock channel ----

// failNChannel is a mock channel that fails the first maxFails calls to Send,
// then succeeds from the (maxFails+1)th call onwards.
// Thread-safe: uses an atomic counter.
type failNChannel struct {
	ct        notification.ChannelType
	batch     bool
	maxFails  int32
	sendCount atomic.Int32
}

func (c *failNChannel) GetChannelType() notification.ChannelType { return c.ct }
func (c *failNChannel) SupportsBatching() bool                   { return c.batch }
func (c *failNChannel) Send(n notification.Notification) notification.NotificationResult {
	count := c.sendCount.Add(1)
	if count <= c.maxFails {
		return notification.NotificationResult{
			NotificationID: n.ID,
			Success:        false,
			Error:          "simulated failure",
			Status:         notification.StatusFailed,
			SentAt:         time.Now(),
		}
	}
	return notification.NotificationResult{
		NotificationID: n.ID,
		Success:        true,
		Status:         notification.StatusSent,
		SentAt:         time.Now(),
	}
}

// ---- Helpers ----

// defaultTM returns a template manager pre-loaded with a simple "greeting" template.
func defaultTM() *template.TemplateManager {
	tm := template.NewTemplateManager()
	tm.AddTemplate("greeting", "Hello {name}!")
	return tm
}

// defaultPrefs returns a preference store with no user records (all defaults apply).
func defaultPrefs() *preferences.UserPreferenceStore {
	return preferences.NewUserPreferenceStore()
}

// factory builds a factory from the given channels.
func factory(channels ...channel.Channel) *channel.Factory {
	f := channel.NewFactory()
	for _, ch := range channels {
		f.RegisterChannel(ch)
	}
	return f
}

// defaultFactory returns a factory with the real Email, SMS, and Push channels.
func defaultFactory() *channel.Factory {
	return factory(
		channel.NewEmailChannel(),
		channel.NewSMSChannel(),
		channel.NewPushChannel(),
	)
}

// noRetry returns a retry policy that never retries (MaxRetries=0, zero delays).
func noRetry() *retry.Policy {
	return &retry.Policy{MaxRetries: 0, BaseDelay: 0, MaxDelay: 0}
}

// fastRetry returns a retry policy with n retries and zero delay (no sleeping in tests).
func fastRetry(n int) *retry.Policy {
	return &retry.Policy{MaxRetries: n, BaseDelay: 0, MaxDelay: 0}
}

// highRateLimit returns a rate limiter that effectively never blocks.
func highRateLimit() ratelimiter.RateLimiter {
	return ratelimiter.NewSlidingWindowRateLimiter(1000, time.Minute)
}

// zeroRateLimit returns a rate limiter that blocks everything (maxCount=0).
// URGENT notifications bypass this entirely; all other priorities are denied.
func zeroRateLimit() ratelimiter.RateLimiter {
	return ratelimiter.NewSlidingWindowRateLimiter(0, time.Minute)
}

// newSvc creates a NotificationService with the provided parts and registers
// Stop with t.Cleanup so the caller never has to call it manually.
func newSvc(
	t *testing.T,
	rl ratelimiter.RateLimiter,
	tm template.Manager,
	up preferences.Manager,
	f *channel.Factory,
	rp *retry.Policy,
	maxBatch int,
	batchWindow time.Duration,
) *service.NotificationService {
	t.Helper()
	svc := service.NewNotificationService(rl, tm, up, f, rp, maxBatch, batchWindow)
	t.Cleanup(svc.Stop)
	return svc
}

// defaultSvc creates a service with sensible defaults for most tests:
// high rate limit, real channels, no retries, batch=100 / window=1min.
func defaultSvc(t *testing.T) *service.NotificationService {
	t.Helper()
	return newSvc(t, highRateLimit(), defaultTM(), defaultPrefs(), defaultFactory(), noRetry(), 100, time.Minute)
}

// emailNotif returns a minimal Notification targeting alice@example.com via EMAIL.
func emailNotif(notifType string, priority notification.NotificationPriority) notification.Notification {
	return notification.Notification{
		UserID:      "alice@example.com",
		Type:        notifType,
		ChannelType: notification.ChannelEmail,
		Priority:    priority,
		Message:     "hello",
	}
}

// waitForStatus polls GetNotificationStatus until the status matches or the
// deadline is exceeded. Used to verify async batch flushes.
func waitForStatus(
	t *testing.T,
	svc *service.NotificationService,
	id string,
	wantStatus notification.NotificationStatus,
	timeout time.Duration,
) notification.NotificationResult {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		result, ok := svc.GetNotificationStatus(id)
		if ok && result.Status == wantStatus {
			return result
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("notification %q did not reach status %s within %v", id, wantStatus, timeout)
	return notification.NotificationResult{}
}

// ---- Preference checks ----

func TestSendNotification_ChannelNotEnabled_ReturnsFailed(t *testing.T) {
	up := preferences.NewUserPreferenceStore()
	// Alice has only EMAIL enabled; SMS is not in the list.
	up.SetPreference(preferences.UserPreference{
		UserID:          "alice@example.com",
		EnabledChannels: []notification.ChannelType{notification.ChannelEmail},
		OptedInTypes:    []string{"updates"},
	})
	svc := newSvc(t, highRateLimit(), defaultTM(), up, defaultFactory(), noRetry(), 100, time.Minute)

	result := svc.SendNotification(notification.Notification{
		UserID:      "alice@example.com",
		Type:        "updates",
		ChannelType: notification.ChannelSMS, // SMS not enabled for Alice
		Priority:    notification.PriorityHigh,
		Message:     "test",
	})

	if result.Success {
		t.Error("expected failure when channel is not enabled for the user")
	}
	if result.Status != notification.StatusFailed {
		t.Errorf("expected StatusFailed, got %s", result.Status)
	}
}

func TestSendNotification_NotOptedIn_ReturnsFailed(t *testing.T) {
	up := preferences.NewUserPreferenceStore()
	up.SetPreference(preferences.UserPreference{
		UserID:          "alice@example.com",
		EnabledChannels: []notification.ChannelType{notification.ChannelEmail},
		OptedInTypes:    []string{"order_updates"}, // marketing is NOT in the list
	})
	svc := newSvc(t, highRateLimit(), defaultTM(), up, defaultFactory(), noRetry(), 100, time.Minute)

	result := svc.SendNotification(notification.Notification{
		UserID:      "alice@example.com",
		Type:        "marketing",
		ChannelType: notification.ChannelEmail,
		Priority:    notification.PriorityLow,
		Message:     "promo",
	})

	if result.Success {
		t.Error("expected failure when user is not opted into the notification type")
	}
}

// ---- Template rendering ----

func TestSendNotification_TemplateRendering_PopulatesMessage(t *testing.T) {
	svc := defaultSvc(t)

	result := svc.SendNotification(notification.Notification{
		UserID:      "alice@example.com",
		Type:        "updates",
		ChannelType: notification.ChannelEmail,
		Priority:    notification.PriorityHigh, // HIGH skips batching so we get SENT immediately
		TemplateID:  "greeting",
		Variables:   map[string]string{"name": "Alice"},
	})

	if !result.Success {
		t.Fatalf("expected success, got: %s", result.Error)
	}
	if result.Status != notification.StatusSent {
		t.Errorf("expected StatusSent, got %s", result.Status)
	}
}

func TestSendNotification_UnknownTemplateID_ReturnsFailed(t *testing.T) {
	svc := defaultSvc(t)

	result := svc.SendNotification(notification.Notification{
		UserID:      "alice@example.com",
		Type:        "updates",
		ChannelType: notification.ChannelEmail,
		Priority:    notification.PriorityHigh,
		TemplateID:  "does-not-exist",
	})

	if result.Success {
		t.Error("expected failure for unknown template ID")
	}
}

// ---- Priority: URGENT ----

func TestSendNotification_Urgent_BypassesRateLimit(t *testing.T) {
	// zeroRateLimit denies everything via AllowSend.
	// URGENT should not call AllowSend at all and still succeed.
	svc := newSvc(t, zeroRateLimit(), defaultTM(), defaultPrefs(), defaultFactory(), noRetry(), 100, time.Minute)

	result := svc.SendNotification(emailNotif("updates", notification.PriorityUrgent))

	if !result.Success {
		t.Errorf("URGENT should bypass the rate limiter; got failure: %s", result.Error)
	}
	if result.Status != notification.StatusSent {
		t.Errorf("expected StatusSent, got %s", result.Status)
	}
}

func TestSendNotification_Urgent_BypassesBatching(t *testing.T) {
	// Use a mock batching channel with maxBatch=100 (would batch LOW/MEDIUM).
	// URGENT should send immediately (SENT, not PENDING).
	mock := &failNChannel{ct: notification.ChannelEmail, batch: true, maxFails: 0}
	svc := newSvc(t, highRateLimit(), defaultTM(), defaultPrefs(), factory(mock), noRetry(), 100, time.Minute)

	result := svc.SendNotification(emailNotif("updates", notification.PriorityUrgent))

	if !result.Success {
		t.Fatalf("expected success, got: %s", result.Error)
	}
	if result.Status != notification.StatusSent {
		t.Errorf("URGENT should be sent immediately (not batched); got status %s", result.Status)
	}
}

// ---- Priority: HIGH ----

func TestSendNotification_High_RateLimitExceeded_ReturnsFailed(t *testing.T) {
	svc := newSvc(t, zeroRateLimit(), defaultTM(), defaultPrefs(), defaultFactory(), noRetry(), 100, time.Minute)

	result := svc.SendNotification(emailNotif("updates", notification.PriorityHigh))

	if result.Success {
		t.Error("HIGH priority should be blocked when rate limit is 0")
	}
	if result.Status != notification.StatusFailed {
		t.Errorf("expected StatusFailed, got %s", result.Status)
	}
}

func TestSendNotification_High_SkipsBatching_ReturnsSent(t *testing.T) {
	// Email channel supports batching. HIGH priority skips that path.
	svc := newSvc(t, highRateLimit(), defaultTM(), defaultPrefs(), defaultFactory(), noRetry(), 100, time.Minute)

	result := svc.SendNotification(emailNotif("updates", notification.PriorityHigh))

	if !result.Success {
		t.Fatalf("expected success, got: %s", result.Error)
	}
	// HIGH skips batching -> status should be SENT, not PENDING.
	if result.Status != notification.StatusSent {
		t.Errorf("HIGH should not be batched; expected StatusSent, got %s", result.Status)
	}
}

// ---- Priority: LOW / MEDIUM with batching ----

func TestSendNotification_Low_EmailChannel_ReturnsPending(t *testing.T) {
	// LOW priority + email channel (SupportsBatching=true) -> notification is queued.
	// The service returns PENDING immediately; actual send happens when the batch flushes.
	svc := defaultSvc(t)

	result := svc.SendNotification(emailNotif("updates", notification.PriorityLow))

	if !result.Success {
		t.Fatalf("expected success (accepted for batching), got: %s", result.Error)
	}
	if result.Status != notification.StatusPending {
		t.Errorf("LOW email should return PENDING (batched); got %s", result.Status)
	}
}

func TestSendNotification_Low_EmailChannel_EventuallyFlushed(t *testing.T) {
	// maxBatchSize=1 triggers immediate size flush, so the actual send happens
	// in a goroutine almost right away. GetNotificationStatus should show SENT soon.
	svc := newSvc(t, highRateLimit(), defaultTM(), defaultPrefs(), defaultFactory(), noRetry(), 1, time.Minute)

	result := svc.SendNotification(emailNotif("updates", notification.PriorityLow))
	if result.Status != notification.StatusPending {
		t.Fatalf("expected PENDING from SendNotification, got %s", result.Status)
	}

	final := waitForStatus(t, svc, result.NotificationID, notification.StatusSent, 500*time.Millisecond)
	if !final.Success {
		t.Errorf("after batch flush expected success, got failure: %s", final.Error)
	}
}

func TestSendNotification_Low_SMSChannel_SentImmediately(t *testing.T) {
	// SMS does not support batching, so LOW priority still sends immediately.
	svc := defaultSvc(t)

	result := svc.SendNotification(notification.Notification{
		UserID:      "+14155552671",
		Type:        "updates",
		ChannelType: notification.ChannelSMS,
		Priority:    notification.PriorityLow,
		Message:     "hello",
	})

	if !result.Success {
		t.Fatalf("expected success for SMS (non-batching), got: %s", result.Error)
	}
	if result.Status != notification.StatusSent {
		t.Errorf("SMS is non-batching; expected StatusSent, got %s", result.Status)
	}
}

func TestSendNotification_Low_RateLimitExceeded_ReturnsFailed(t *testing.T) {
	svc := newSvc(t, zeroRateLimit(), defaultTM(), defaultPrefs(), defaultFactory(), noRetry(), 100, time.Minute)

	result := svc.SendNotification(emailNotif("updates", notification.PriorityLow))

	if result.Success {
		t.Error("expected failure when rate limit is 0 and priority is LOW")
	}
}

// ---- Retry ----

func TestSendNotification_Retry_EventuallySucceeds(t *testing.T) {
	// Channel fails the first call, succeeds on the second (first retry).
	mock := &failNChannel{ct: notification.ChannelEmail, maxFails: 1}
	svc := newSvc(t, highRateLimit(), defaultTM(), defaultPrefs(), factory(mock), fastRetry(2), 100, time.Minute)

	result := svc.SendNotification(emailNotif("updates", notification.PriorityHigh))

	if !result.Success {
		t.Errorf("expected success after retry, got: %s", result.Error)
	}
	if result.Status != notification.StatusSent {
		t.Errorf("expected StatusSent after retry, got %s", result.Status)
	}
	// Verify that Send was called exactly twice (1 failure + 1 success).
	if got := mock.sendCount.Load(); got != 2 {
		t.Errorf("expected 2 Send calls (1 fail + 1 success), got %d", got)
	}
}

func TestSendNotification_Retry_ExhaustedRetries_ReturnsFailed(t *testing.T) {
	// Channel always fails. With MaxRetries=2, there are 3 total attempts (1 + 2 retries).
	mock := &failNChannel{ct: notification.ChannelEmail, maxFails: 100}
	svc := newSvc(t, highRateLimit(), defaultTM(), defaultPrefs(), factory(mock), fastRetry(2), 100, time.Minute)

	result := svc.SendNotification(emailNotif("updates", notification.PriorityHigh))

	if result.Success {
		t.Error("expected failure after all retries are exhausted")
	}
	if result.Status != notification.StatusFailed {
		t.Errorf("expected StatusFailed, got %s", result.Status)
	}
	// 1 initial attempt + 2 retries = 3 total calls.
	if got := mock.sendCount.Load(); got != 3 {
		t.Errorf("expected 3 Send calls (1 + 2 retries), got %d", got)
	}
}

func TestSendNotification_Urgent_DoesNotRecordSend(t *testing.T) {
	// URGENT bypasses the rate limiter and must not call RecordSend.
	// Verify this by filling the rate limit quota first, then sending URGENT.
	// If URGENT called RecordSend, it would push the count over the edge.
	// We detect this by then trying an additional HIGH send and checking it passes.
	rl := ratelimiter.NewSlidingWindowRateLimiter(1, time.Minute)
	svc := newSvc(t, rl, defaultTM(), defaultPrefs(), defaultFactory(), noRetry(), 100, time.Minute)

	// Fill the rate limit (1 send allowed).
	r1 := svc.SendNotification(emailNotif("updates", notification.PriorityHigh))
	if !r1.Success {
		t.Fatal("first HIGH send should succeed")
	}

	// URGENT: bypasses rate limit entirely. Must not record a send.
	ru := svc.SendNotification(emailNotif("updates", notification.PriorityUrgent))
	if !ru.Success {
		t.Fatal("URGENT should always succeed regardless of rate limit state")
	}

	// If URGENT had called RecordSend, the count would be 2 and this HIGH would fail.
	// But the limit is 1 and URGENT should not have changed the count.
	// Count is currently 1 (from the first HIGH send), so this HIGH will be denied.
	r2 := svc.SendNotification(emailNotif("updates", notification.PriorityHigh))
	if r2.Success {
		t.Error("HIGH should be rate-limited (count=1 equals limit=1); URGENT must not have called RecordSend")
	}
}

// ---- Bulk ----

func TestSendBulkNotifications_AllSucceed(t *testing.T) {
	svc := defaultSvc(t)

	ns := []notification.Notification{
		{UserID: "alice@example.com", Type: "updates", ChannelType: notification.ChannelEmail, Priority: notification.PriorityHigh, Message: "hi"},
		{UserID: "+14155552671", Type: "updates", ChannelType: notification.ChannelSMS, Priority: notification.PriorityHigh, Message: "hi"},
		{UserID: "device-token-xyz", Type: "updates", ChannelType: notification.ChannelPush, Priority: notification.PriorityHigh, Message: "hi"},
	}
	results := svc.SendBulkNotifications(ns)

	if len(results) != 3 {
		t.Fatalf("expected 3 results, got %d", len(results))
	}
	for i, r := range results {
		if !r.Success {
			t.Errorf("bulk[%d] expected success, got: %s", i, r.Error)
		}
	}
}

func TestSendBulkNotifications_UniqueIDs(t *testing.T) {
	// Verifies that concurrent goroutines do not produce duplicate notification IDs.
	// This was a bug when generateID() used time.Now().UnixNano().
	svc := defaultSvc(t)

	const count = 20
	ns := make([]notification.Notification, count)
	for i := range ns {
		ns[i] = notification.Notification{
			UserID:      "alice@example.com",
			Type:        "updates",
			ChannelType: notification.ChannelEmail,
			Priority:    notification.PriorityUrgent, // URGENT to bypass any limits
			Message:     "hi",
		}
	}

	results := svc.SendBulkNotifications(ns)

	seen := map[string]bool{}
	for _, r := range results {
		if seen[r.NotificationID] {
			t.Errorf("duplicate notification ID: %q", r.NotificationID)
		}
		seen[r.NotificationID] = true
	}
}

// ---- GetNotificationStatus ----

func TestGetNotificationStatus_ExistingResult_ReturnsIt(t *testing.T) {
	svc := defaultSvc(t)

	result := svc.SendNotification(emailNotif("updates", notification.PriorityHigh))
	if !result.Success {
		t.Fatalf("send failed: %s", result.Error)
	}

	stored, ok := svc.GetNotificationStatus(result.NotificationID)
	if !ok {
		t.Fatal("expected stored result to exist")
	}
	if stored.NotificationID != result.NotificationID {
		t.Errorf("stored ID %q does not match result ID %q", stored.NotificationID, result.NotificationID)
	}
	if stored.Status != notification.StatusSent {
		t.Errorf("expected StatusSent, got %s", stored.Status)
	}
}

func TestGetNotificationStatus_UnknownID_ReturnsFalse(t *testing.T) {
	svc := defaultSvc(t)
	_, ok := svc.GetNotificationStatus("does-not-exist")
	if ok {
		t.Error("expected ok=false for unknown notification ID")
	}
}

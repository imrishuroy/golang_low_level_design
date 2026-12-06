package notification

import "time"

// ChannelType identifies which delivery channel a notification uses.
type ChannelType string

const (
	ChannelEmail ChannelType = "EMAIL"
	ChannelSMS   ChannelType = "SMS"
	ChannelPush  ChannelType = "PUSH"
)

// NotificationPriority is an int so priorities are orderable: LOW < MEDIUM < HIGH < URGENT.
// Higher value = more urgent. URGENT bypasses both rate limiting and batching.
type NotificationPriority int

const (
	PriorityLow    NotificationPriority = iota // rate limited + batched
	PriorityMedium                             // rate limited + batched
	PriorityHigh                               // rate limited, skips batching
	PriorityUrgent                             // skips both rate limit AND batching
)

// NotificationStatus tracks where in its lifecycle a notification is.
type NotificationStatus string

const (
	StatusPending   NotificationStatus = "PENDING"
	StatusSent      NotificationStatus = "SENT"
	StatusDelivered NotificationStatus = "DELIVERED" // requires a delivery receipt from the provider
	StatusFailed    NotificationStatus = "FAILED"
)

// Notification is the core value object that flows through the entire system.
// It is passed by value -- callers own their copy, the service stamps ID/Status/CreatedAt.
type Notification struct {
	ID          string
	UserID      string
	Type        string            // notification category, e.g. "order_updates", "security_alerts"
	ChannelType ChannelType
	Priority    NotificationPriority
	TemplateID  string
	Variables   map[string]string // placeholder values for template rendering
	Message     string            // filled in by the service after template rendering
	Status      NotificationStatus
	RetryCount  int
	CreatedAt   time.Time
}

// NotificationResult is returned from every send attempt.
type NotificationResult struct {
	NotificationID string
	Success        bool
	Error          string
	Status         NotificationStatus
	SentAt         time.Time
}

// NotificationBatch groups notifications sharing the same user+channel key.
// Owned by BatchProcessor; callers never construct these directly.
//
// Defined here rather than in the batch package to avoid a circular import:
// batch imports notification, so notification cannot import batch.
type NotificationBatch struct {
	BatchKey      string         // "userID:CHANNEL"
	Notifications []Notification
	CreatedAt     time.Time
}

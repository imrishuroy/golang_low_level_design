package ratelimiter

import "notification_service/notification"

// RateLimiter is the interface NotificationService depends on.
// AllowSend and RecordSend are kept separate so the service only
// records a send after the channel confirms success, not before.
type RateLimiter interface {
	AllowSend(userID string, ct notification.ChannelType) bool
	RecordSend(userID string, ct notification.ChannelType)
}

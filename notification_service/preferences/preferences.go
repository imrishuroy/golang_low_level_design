package preferences

import "notification_service/notification"

// UserPreference holds all preference settings for one user.
type UserPreference struct {
	UserID          string
	EnabledChannels []notification.ChannelType
	OptedInTypes    []string                         // e.g. "order_updates", "security_alerts"
	FrequencyLimits map[notification.ChannelType]int // user-defined max sends per day per channel
}

// Manager is the interface NotificationService depends on for user preference decisions.
// It answers two questions before every send:
//  1. Has this user enabled this channel?
//  2. Has this user opted into this notification type?
type Manager interface {
	SetPreference(pref UserPreference)
	GetEnabledChannels(userID string) []notification.ChannelType
	IsOptedIn(userID string, notifType string) bool
}

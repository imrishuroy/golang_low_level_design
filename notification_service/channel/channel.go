package channel

import "notification_service/notification"

// Channel is the Strategy interface -- the contract every delivery channel must satisfy.
// NotificationService calls Send() without knowing whether it is talking to email, SMS, or push.
// Adding a new channel means implementing this interface and registering it in Factory.
//
// Note: within this package the type is called Channel. Outside the package it is
// referenced as channel.Channel. This is idiomatic Go -- the package name provides
// the namespace so repeating "Notification" in the type name is not necessary.
type Channel interface {
	Send(n notification.Notification) notification.NotificationResult
	GetChannelType() notification.ChannelType
	SupportsBatching() bool
}

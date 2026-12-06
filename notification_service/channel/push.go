package channel

import (
	"fmt"
	"time"

	"notification_service/notification"
)

// PushChannel delivers notifications via FCM (Android) or APNS (iOS).
// Stateless singleton.
//
// In this demo, UserID doubles as the device token.
// In a real system, the service would look up the token from a device registry.
type PushChannel struct{}

func NewPushChannel() *PushChannel {
	return &PushChannel{}
}

func (p *PushChannel) GetChannelType() notification.ChannelType {
	return notification.ChannelPush
}

// SupportsBatching returns false because push notifications are always delivered individually.
// FCM and APNS do not support sending multiple independent payloads as a single call.
func (p *PushChannel) SupportsBatching() bool {
	return false
}

func (p *PushChannel) Send(n notification.Notification) notification.NotificationResult {
	if err := p.validateRecipient(n.UserID); err != nil {
		return notification.NotificationResult{
			NotificationID: n.ID,
			Success:        false,
			Error:          err.Error(),
			Status:         notification.StatusFailed,
			SentAt:         time.Now(),
		}
	}

	fmt.Printf("[PushChannel] to=%s | msg=%q\n", n.UserID, n.Message)

	return notification.NotificationResult{
		NotificationID: n.ID,
		Success:        true,
		Status:         notification.StatusSent,
		SentAt:         time.Now(),
	}
}

// validateRecipient checks that a device token is present.
// FCM and APNS reject requests with an empty or missing token immediately.
func (p *PushChannel) validateRecipient(userID string) error {
	if userID == "" {
		return fmt.Errorf("device token cannot be empty")
	}
	return nil
}

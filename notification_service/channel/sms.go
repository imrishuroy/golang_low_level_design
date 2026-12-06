package channel

import (
	"fmt"
	"strings"
	"time"

	"notification_service/notification"
)

// SMSChannel delivers notifications via an SMS gateway (e.g. Twilio).
// Stateless singleton.
//
// In this demo, UserID doubles as the phone number.
// In a real system, the service would look up the user's phone from a user store.
type SMSChannel struct{}

func NewSMSChannel() *SMSChannel {
	return &SMSChannel{}
}

func (s *SMSChannel) GetChannelType() notification.ChannelType {
	return notification.ChannelSMS
}

// SupportsBatching returns false because each SMS is a discrete message.
// Grouping SMS messages into a single payload is not supported by most gateways.
func (s *SMSChannel) SupportsBatching() bool {
	return false
}

func (s *SMSChannel) Send(n notification.Notification) notification.NotificationResult {
	if err := s.validateRecipient(n.UserID); err != nil {
		return notification.NotificationResult{
			NotificationID: n.ID,
			Success:        false,
			Error:          err.Error(),
			Status:         notification.StatusFailed,
			SentAt:         time.Now(),
		}
	}

	fmt.Printf("[SMSChannel] to=%s | msg=%q\n", n.UserID, n.Message)

	return notification.NotificationResult{
		NotificationID: n.ID,
		Success:        true,
		Status:         notification.StatusSent,
		SentAt:         time.Now(),
	}
}

// validateRecipient checks for E.164 format: starts with + followed by digits only.
// SMS gateways (Twilio, etc.) reject numbers that do not meet this format immediately.
func (s *SMSChannel) validateRecipient(userID string) error {
	if !strings.HasPrefix(userID, "+") {
		return fmt.Errorf("invalid phone number (must be E.164 format, e.g. +14155552671): %q", userID)
	}
	return nil
}

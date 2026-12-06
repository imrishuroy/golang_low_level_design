package channel

import (
	"fmt"
	"strings"
	"time"

	"notification_service/notification"
)

// EmailChannel delivers notifications via SMTP.
// Stateless -- holds no per-request data, safe to use as a singleton.
//
// In this demo, UserID doubles as the email address for simplicity.
// In a real system, the service would look up the user's email from a user store.
type EmailChannel struct{}

func NewEmailChannel() *EmailChannel {
	return &EmailChannel{}
}

func (e *EmailChannel) GetChannelType() notification.ChannelType {
	return notification.ChannelEmail
}

// SupportsBatching returns true because emails can be grouped into a digest.
func (e *EmailChannel) SupportsBatching() bool {
	return true
}

func (e *EmailChannel) Send(n notification.Notification) notification.NotificationResult {
	if err := e.validateRecipient(n.UserID); err != nil {
		return notification.NotificationResult{
			NotificationID: n.ID,
			Success:        false,
			Error:          err.Error(),
			Status:         notification.StatusFailed,
			SentAt:         time.Now(),
		}
	}

	fmt.Printf("[EmailChannel] to=%s | msg=%q\n", n.UserID, n.Message)

	return notification.NotificationResult{
		NotificationID: n.ID,
		Success:        true,
		Status:         notification.StatusSent,
		SentAt:         time.Now(),
	}
}

// validateRecipient checks that the address contains "@" as a basic email format guard.
func (e *EmailChannel) validateRecipient(userID string) error {
	if !strings.Contains(userID, "@") {
		return fmt.Errorf("invalid email address: %q", userID)
	}
	return nil
}

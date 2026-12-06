package channel_test

// Tests run with: go test ./channel/... -race -v

import (
	"testing"

	"notification_service/channel"
	"notification_service/notification"
)

// helper: build a minimal Notification with the given userID and channel type.
func notif(userID string, ct notification.ChannelType) notification.Notification {
	return notification.Notification{
		ID:          "test-id",
		UserID:      userID,
		ChannelType: ct,
		Message:     "test message",
	}
}

// ---- EmailChannel ----

func TestEmailChannel_GetChannelType(t *testing.T) {
	ch := channel.NewEmailChannel()
	if ch.GetChannelType() != notification.ChannelEmail {
		t.Errorf("expected EMAIL, got %s", ch.GetChannelType())
	}
}

func TestEmailChannel_SupportsBatching_True(t *testing.T) {
	ch := channel.NewEmailChannel()
	if !ch.SupportsBatching() {
		t.Error("EmailChannel should support batching")
	}
}

func TestEmailChannel_Send_ValidEmail_ReturnsSuccess(t *testing.T) {
	ch := channel.NewEmailChannel()
	result := ch.Send(notif("alice@example.com", notification.ChannelEmail))
	if !result.Success {
		t.Errorf("expected success for valid email, got error: %s", result.Error)
	}
	if result.Status != notification.StatusSent {
		t.Errorf("expected StatusSent, got %s", result.Status)
	}
	if result.NotificationID != "test-id" {
		t.Errorf("NotificationID not propagated: got %q", result.NotificationID)
	}
}

func TestEmailChannel_Send_InvalidEmail_ReturnsFailed(t *testing.T) {
	ch := channel.NewEmailChannel()
	result := ch.Send(notif("not-an-email", notification.ChannelEmail))
	if result.Success {
		t.Error("expected failure for address without @")
	}
	if result.Status != notification.StatusFailed {
		t.Errorf("expected StatusFailed, got %s", result.Status)
	}
	if result.Error == "" {
		t.Error("expected non-empty error message")
	}
}

// ---- SMSChannel ----

func TestSMSChannel_GetChannelType(t *testing.T) {
	ch := channel.NewSMSChannel()
	if ch.GetChannelType() != notification.ChannelSMS {
		t.Errorf("expected SMS, got %s", ch.GetChannelType())
	}
}

func TestSMSChannel_SupportsBatching_False(t *testing.T) {
	ch := channel.NewSMSChannel()
	if ch.SupportsBatching() {
		t.Error("SMSChannel should not support batching")
	}
}

func TestSMSChannel_Send_ValidE164_ReturnsSuccess(t *testing.T) {
	ch := channel.NewSMSChannel()
	result := ch.Send(notif("+14155552671", notification.ChannelSMS))
	if !result.Success {
		t.Errorf("expected success for valid E.164 number, got: %s", result.Error)
	}
	if result.Status != notification.StatusSent {
		t.Errorf("expected StatusSent, got %s", result.Status)
	}
}

func TestSMSChannel_Send_MissingPlus_ReturnsFailed(t *testing.T) {
	ch := channel.NewSMSChannel()
	result := ch.Send(notif("14155552671", notification.ChannelSMS)) // missing leading +
	if result.Success {
		t.Error("expected failure for phone number without + prefix")
	}
	if result.Status != notification.StatusFailed {
		t.Errorf("expected StatusFailed, got %s", result.Status)
	}
}

// ---- PushChannel ----

func TestPushChannel_GetChannelType(t *testing.T) {
	ch := channel.NewPushChannel()
	if ch.GetChannelType() != notification.ChannelPush {
		t.Errorf("expected PUSH, got %s", ch.GetChannelType())
	}
}

func TestPushChannel_SupportsBatching_False(t *testing.T) {
	ch := channel.NewPushChannel()
	if ch.SupportsBatching() {
		t.Error("PushChannel should not support batching")
	}
}

func TestPushChannel_Send_ValidToken_ReturnsSuccess(t *testing.T) {
	ch := channel.NewPushChannel()
	result := ch.Send(notif("device-token-abc123", notification.ChannelPush))
	if !result.Success {
		t.Errorf("expected success for non-empty device token, got: %s", result.Error)
	}
	if result.Status != notification.StatusSent {
		t.Errorf("expected StatusSent, got %s", result.Status)
	}
}

func TestPushChannel_Send_EmptyToken_ReturnsFailed(t *testing.T) {
	ch := channel.NewPushChannel()
	result := ch.Send(notif("", notification.ChannelPush))
	if result.Success {
		t.Error("expected failure for empty device token")
	}
	if result.Status != notification.StatusFailed {
		t.Errorf("expected StatusFailed, got %s", result.Status)
	}
}

// ---- Factory ----

func TestFactory_CreateChannel_ReturnsRegisteredChannel(t *testing.T) {
	f := channel.NewFactory()
	email := channel.NewEmailChannel()
	f.RegisterChannel(email)

	ch, err := f.CreateChannel(notification.ChannelEmail)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ch.GetChannelType() != notification.ChannelEmail {
		t.Errorf("expected EMAIL channel, got %s", ch.GetChannelType())
	}
}

func TestFactory_CreateChannel_UnregisteredType_ReturnsError(t *testing.T) {
	f := channel.NewFactory()
	_, err := f.CreateChannel(notification.ChannelSMS) // nothing registered
	if err == nil {
		t.Error("expected error for unregistered channel type")
	}
}

func TestFactory_RegisterChannel_UsesGetChannelType(t *testing.T) {
	// RegisterChannel uses ch.GetChannelType() as the key, not a manually supplied type.
	// This test verifies the self-reporting mechanism by registering all three channels
	// and then retrieving each by its own type.
	f := channel.NewFactory()
	f.RegisterChannel(channel.NewEmailChannel())
	f.RegisterChannel(channel.NewSMSChannel())
	f.RegisterChannel(channel.NewPushChannel())

	for _, want := range []notification.ChannelType{
		notification.ChannelEmail,
		notification.ChannelSMS,
		notification.ChannelPush,
	} {
		ch, err := f.CreateChannel(want)
		if err != nil {
			t.Fatalf("CreateChannel(%s): unexpected error: %v", want, err)
		}
		if ch.GetChannelType() != want {
			t.Errorf("CreateChannel(%s): got channel type %s", want, ch.GetChannelType())
		}
	}
}

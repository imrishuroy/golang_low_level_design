package preferences

// Tests run with: go test ./preferences/... -race -v

import (
	"sync"
	"testing"

	"notification_service/notification"
)

// ---- Default behavior (no preference record) ----

func TestGetEnabledChannels_NoRecord_ReturnsAllChannels(t *testing.T) {
	s := NewUserPreferenceStore()
	channels := s.GetEnabledChannels("unknown-user")
	if len(channels) != 3 {
		t.Errorf("expected 3 default channels, got %d", len(channels))
	}
}

func TestIsOptedIn_NoRecord_ReturnsTrue(t *testing.T) {
	s := NewUserPreferenceStore()
	if !s.IsOptedIn("unknown-user", "any_type") {
		t.Error("expected opt-in by default when no preference record exists")
	}
}

// ---- SetPreference / GetEnabledChannels ----

func TestGetEnabledChannels_ReturnsConfiguredChannels(t *testing.T) {
	s := NewUserPreferenceStore()
	s.SetPreference(UserPreference{
		UserID:          "alice",
		EnabledChannels: []notification.ChannelType{notification.ChannelEmail, notification.ChannelPush},
		OptedInTypes:    []string{"order_updates"},
	})
	channels := s.GetEnabledChannels("alice")
	if len(channels) != 2 {
		t.Fatalf("expected 2 enabled channels, got %d", len(channels))
	}
	found := map[notification.ChannelType]bool{}
	for _, c := range channels {
		found[c] = true
	}
	if !found[notification.ChannelEmail] {
		t.Error("expected EMAIL in enabled channels")
	}
	if !found[notification.ChannelPush] {
		t.Error("expected PUSH in enabled channels")
	}
}

func TestSetPreference_Overwrites_ExistingRecord(t *testing.T) {
	s := NewUserPreferenceStore()
	s.SetPreference(UserPreference{
		UserID:          "bob",
		EnabledChannels: []notification.ChannelType{notification.ChannelEmail},
		OptedInTypes:    []string{"marketing"},
	})
	s.SetPreference(UserPreference{
		UserID:          "bob",
		EnabledChannels: []notification.ChannelType{notification.ChannelSMS},
		OptedInTypes:    []string{"order_updates"},
	})
	channels := s.GetEnabledChannels("bob")
	if len(channels) != 1 || channels[0] != notification.ChannelSMS {
		t.Errorf("expected SMS only after overwrite, got %v", channels)
	}
}

// ---- IsOptedIn ----

func TestIsOptedIn_OptedInType_ReturnsTrue(t *testing.T) {
	s := NewUserPreferenceStore()
	s.SetPreference(UserPreference{
		UserID:       "alice",
		OptedInTypes: []string{"order_updates", "security_alerts"},
	})
	if !s.IsOptedIn("alice", "order_updates") {
		t.Error("expected opt-in for 'order_updates'")
	}
}

func TestIsOptedIn_NotOptedInType_ReturnsFalse(t *testing.T) {
	s := NewUserPreferenceStore()
	s.SetPreference(UserPreference{
		UserID:       "alice",
		OptedInTypes: []string{"order_updates"},
	})
	if s.IsOptedIn("alice", "marketing") {
		t.Error("expected opt-out for 'marketing'")
	}
}

func TestIsOptedIn_EmptyOptedInTypes_ReturnsFalse(t *testing.T) {
	s := NewUserPreferenceStore()
	// User exists but has no opted-in types at all.
	s.SetPreference(UserPreference{
		UserID:       "carol",
		OptedInTypes: []string{},
	})
	if s.IsOptedIn("carol", "anything") {
		t.Error("expected false when OptedInTypes is empty")
	}
}

// ---- Concurrency ----

// TestConcurrency_ReadsAndWrites confirms no data race when preferences are
// read and written simultaneously.
// Run with: go test -race ./preferences/...
func TestConcurrency_ReadsAndWrites(t *testing.T) {
	s := NewUserPreferenceStore()
	s.SetPreference(UserPreference{
		UserID:          "shared",
		EnabledChannels: []notification.ChannelType{notification.ChannelEmail},
		OptedInTypes:    []string{"updates"},
	})

	var wg sync.WaitGroup
	// 50 concurrent reads
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = s.GetEnabledChannels("shared")
			_ = s.IsOptedIn("shared", "updates")
		}()
	}
	// 10 concurrent writes
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.SetPreference(UserPreference{
				UserID:          "shared",
				EnabledChannels: []notification.ChannelType{notification.ChannelEmail},
				OptedInTypes:    []string{"updates"},
			})
		}()
	}
	wg.Wait()
}

package preferences

import (
	"slices"
	"sync"

	"notification_service/notification"
)

// UserPreferenceStore is the in-memory implementation of Manager.
// Read-heavy: preferences are checked on every notification send.
// RWMutex lets concurrent reads proceed without blocking each other.
type UserPreferenceStore struct {
	prefs map[string]UserPreference // keyed by userID
	mu    sync.RWMutex
}

func NewUserPreferenceStore() *UserPreferenceStore {
	return &UserPreferenceStore{
		prefs: make(map[string]UserPreference),
	}
}

func (s *UserPreferenceStore) SetPreference(pref UserPreference) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prefs[pref.UserID] = pref
}

// GetEnabledChannels returns the channels the user has enabled.
// If no preference record exists, all channels are returned (default is fully opted in).
func (s *UserPreferenceStore) GetEnabledChannels(userID string) []notification.ChannelType {
	s.mu.RLock()
	pref, exists := s.prefs[userID]
	s.mu.RUnlock()

	if !exists {
		return []notification.ChannelType{
			notification.ChannelEmail,
			notification.ChannelSMS,
			notification.ChannelPush,
		}
	}
	return pref.EnabledChannels
}

// IsOptedIn returns true if the user accepts the given notification type.
// If no preference record exists, the user is considered opted in by default.
func (s *UserPreferenceStore) IsOptedIn(userID string, notifType string) bool {
	s.mu.RLock()
	pref, exists := s.prefs[userID]
	s.mu.RUnlock()

	if !exists {
		return true
	}

	return slices.Contains(pref.OptedInTypes, notifType)
}

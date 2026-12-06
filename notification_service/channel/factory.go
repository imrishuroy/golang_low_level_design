package channel

import (
	"fmt"

	"notification_service/notification"
)

// Factory creates and holds channel singletons.
// Channels are registered once at startup and reused on every send.
//
// RegisterChannel is called only during startup (single-threaded),
// so no lock is needed there. CreateChannel is a pure map read after startup
// and is safe for concurrent goroutines because the map is never written again.
// If channels could be registered at runtime, a sync.RWMutex would be required.
type Factory struct {
	registry map[notification.ChannelType]Channel
}

func NewFactory() *Factory {
	return &Factory{
		registry: make(map[notification.ChannelType]Channel),
	}
}

// RegisterChannel adds a channel to the registry.
// The channel self-reports its type via GetChannelType(), which prevents
// a mismatch between the key and the channel stored under it.
func (f *Factory) RegisterChannel(ch Channel) {
	f.registry[ch.GetChannelType()] = ch
}

// CreateChannel returns the singleton channel for the given type.
// Returns an error if no channel has been registered for that type.
func (f *Factory) CreateChannel(ct notification.ChannelType) (Channel, error) {
	ch, ok := f.registry[ct]
	if !ok {
		return nil, fmt.Errorf("no channel registered for type %q", ct)
	}
	return ch, nil
}

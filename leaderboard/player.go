// player.go defines the Player value object.
// Player holds identity and score only. All ranking logic lives in rankingIndex.
package main

// Player is a data container. The leaderboard owns ranking; Player does not know its rank.
// registeredAt is unexported because it is a leaderboard-internal tie-breaker,
// not a meaningful field for external callers.
type Player struct {
	ID           string
	Name         string
	Score        int64
	registeredAt int64 // nanosecond timestamp; lower value = registered earlier = higher rank on tie
}

// leaderboard.go is the public API and orchestration layer.
// It owns the player registry and delegates all ranking to a rankingIndex.
// When requirements change (e.g. switch to treap), only the index changes, not this file.
package main

import (
	"fmt"
	"sync"
	"time"
)

// Leaderboard is the top-level type external callers interact with.
// mu guards both players and index together because a score update must
// atomically remove, modify, and reinsert -- a partial update would corrupt the index.
type Leaderboard struct {
	mu      sync.RWMutex
	players map[string]Player
	index   rankingIndex
}

// NewLeaderboard returns a Leaderboard backed by the default sortedSliceIndex.
func NewLeaderboard() *Leaderboard {
	return &Leaderboard{
		players: make(map[string]Player),
		index:   newSortedSliceIndex(),
	}
}

// newLeaderboardWithIndex allows injecting a custom index in tests or benchmarks.
func newLeaderboardWithIndex(idx rankingIndex) *Leaderboard {
	return &Leaderboard{
		players: make(map[string]Player),
		index:   idx,
	}
}

// RegisterPlayer adds a new player with score zero.
// registeredAt is captured here so tie-breaking is determined by registration order.
func (l *Leaderboard) RegisterPlayer(id, name string) error {
	if id == "" || name == "" {
		return fmt.Errorf("%w: id and name must not be empty", ErrInvalidInput)
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if _, exists := l.players[id]; exists {
		return fmt.Errorf("%w: player %q is already registered", ErrPlayerAlreadyExists, id)
	}

	p := Player{
		ID:           id,
		Name:         name,
		Score:        0,
		registeredAt: time.Now().UnixNano(),
	}
	l.players[id] = p
	l.index.Insert(p)
	return nil
}

// AddScore increments a player's score by the given delta.
// Negative deltas are allowed, which lets scores decrease.
// The index is updated atomically: remove old position, then insert new position.
func (l *Leaderboard) AddScore(id string, delta int64) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	p, exists := l.players[id]
	if !exists {
		return fmt.Errorf("%w: %q", ErrPlayerNotFound, id)
	}

	// Remove before mutating so the index is never in an inconsistent state.
	l.index.Remove(id)
	p.Score += delta
	l.players[id] = p
	l.index.Insert(p)
	return nil
}

// SetScore replaces a player's score with an absolute value.
func (l *Leaderboard) SetScore(id string, score int64) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	p, exists := l.players[id]
	if !exists {
		return fmt.Errorf("%w: %q", ErrPlayerNotFound, id)
	}

	l.index.Remove(id)
	p.Score = score
	l.players[id] = p
	l.index.Insert(p)
	return nil
}

// GetScore returns the current score. O(1) because the map is the source of truth.
func (l *Leaderboard) GetScore(id string) (int64, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()

	p, exists := l.players[id]
	if !exists {
		return 0, fmt.Errorf("%w: %q", ErrPlayerNotFound, id)
	}
	return p.Score, nil
}

// GetTopK returns the top k players by score, highest first.
func (l *Leaderboard) GetTopK(k int) ([]Player, error) {
	if k <= 0 {
		return nil, fmt.Errorf("%w: k must be positive, got %d", ErrInvalidInput, k)
	}

	l.mu.RLock()
	defer l.mu.RUnlock()

	return l.index.TopK(k), nil
}

// GetRank returns a player's 1-based rank. Rank 1 is the highest score.
func (l *Leaderboard) GetRank(id string) (int, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()

	if _, exists := l.players[id]; !exists {
		return 0, fmt.Errorf("%w: %q", ErrPlayerNotFound, id)
	}
	rank := l.index.Rank(id)
	if rank == 0 {
		// Guard against map/index diverging due to a programming error.
		return 0, fmt.Errorf("internal: player %q is in registry but missing from index", id)
	}
	return rank, nil
}

// PlayerCount returns the total number of registered players.
func (l *Leaderboard) PlayerCount() int {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return len(l.players)
}

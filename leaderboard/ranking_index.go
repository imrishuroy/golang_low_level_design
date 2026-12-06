// ranking_index.go defines the rankingIndex interface and its default implementation.
// This is the primary extensibility point: swap sortedSliceIndex for a treap or
// skiplist to get O(log N) updates without changing Leaderboard at all.
package main

import "sort"

// rankingIndex abstracts the data structure that keeps players sorted by score.
// It demonstrates the Open/Closed Principle: Leaderboard is open for extension
// (new index implementations) but closed for modification.
type rankingIndex interface {
	Insert(p Player)
	Remove(id string)
	TopK(k int) []Player
	Rank(id string) int // 1-based; returns 0 if not found
}

// sortedSliceIndex maintains a slice in descending score order.
// Insert and Remove are O(N) due to slice shifting.
// TopK is O(K) because the slice is already sorted.
// Use this for small-to-medium leaderboards or as a baseline in interviews.
type sortedSliceIndex struct {
	players []Player
}

// newSortedSliceIndex returns an empty sortedSliceIndex ready for use.
func newSortedSliceIndex() *sortedSliceIndex {
	return &sortedSliceIndex{players: make([]Player, 0)}
}

// Insert finds the correct position with binary search, then shifts to insert.
// Binary search is O(log N) but the subsequent shift is O(N), so overall is O(N).
func (s *sortedSliceIndex) Insert(p Player) {
	// Find the first index where the existing player should come after p.
	// An existing player comes after p when it has a lower score, or the same
	// score but was registered later (larger timestamp = later = lower rank).
	idx := sort.Search(len(s.players), func(i int) bool {
		if s.players[i].Score != p.Score {
			return s.players[i].Score < p.Score
		}
		return s.players[i].registeredAt > p.registeredAt
	})

	s.players = append(s.players, Player{})
	copy(s.players[idx+1:], s.players[idx:])
	s.players[idx] = p
}

// Remove scans linearly for the player and splices them out. O(N).
func (s *sortedSliceIndex) Remove(id string) {
	for i, p := range s.players {
		if p.ID == id {
			s.players = append(s.players[:i], s.players[i+1:]...)
			return
		}
	}
}

// TopK returns a defensive copy of the top k entries so callers cannot mutate the index.
func (s *sortedSliceIndex) TopK(k int) []Player {
	if k > len(s.players) {
		k = len(s.players)
	}
	result := make([]Player, k)
	copy(result, s.players[:k])
	return result
}

// Rank scans linearly and returns a 1-based rank. O(N).
func (s *sortedSliceIndex) Rank(id string) int {
	for i, p := range s.players {
		if p.ID == id {
			return i + 1
		}
	}
	return 0
}

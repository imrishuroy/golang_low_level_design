// Board owns the grid. All cell-level rules (boundaries, obstacles, coins) live here.
// No other class reads or writes cells directly -- encapsulation is enforced by keeping
// the cells slice unexported and routing all access through Board methods.
package main

import (
	"errors"
	"sync"
)

// Board owns the NxN grid. All cell-level reads and writes go through Board methods;
// the cells slice is unexported so no caller can bypass the RWMutex or the
// obstacle/bounds invariants that Board enforces.
type Board struct {
	Size  int
	cells [][]Cell // unexported: callers use IsObstacle, HasCoin, etc.
	mu    sync.RWMutex
}

// NewBoard allocates an empty NxN grid. Returns an error if size < 2.
func NewBoard(size int) (*Board, error) {
	if size < 2 {
		return nil, errors.New("board size must be at least 2")
	}

	cells := make([][]Cell, size)
	for i := range cells {
		cells[i] = make([]Cell, size)
	}

	return &Board{
		Size:  size,
		cells: cells,
	}, nil
}

// IsValid checks bounds only. It does not lock because Size never changes after construction.
func (b *Board) IsValid(p Position) bool {
	return p.Row >= 0 && p.Row < b.Size && p.Col >= 0 && p.Col < b.Size
}

func (b *Board) IsObstacle(p Position) bool {
	if !b.IsValid(p) {
		return false
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.cells[p.Row][p.Col].IsObstacle
}

func (b *Board) HasCoin(p Position) bool {
	if !b.IsValid(p) {
		return false
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.cells[p.Row][p.Col].HasCoin
}

func (b *Board) SetObstacle(p Position) error {
	if !b.IsValid(p) {
		return errors.New("position out of bounds")
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	b.cells[p.Row][p.Col].IsObstacle = true
	return nil
}

func (b *Board) PlaceCoin(p Position) error {
	if !b.IsValid(p) {
		return errors.New("position out of bounds")
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	// Take a pointer to the slice element so we can mutate it in place.
	// Assigning to a local copy (cell := b.cells[r][c]) would not update the slice.
	cell := &b.cells[p.Row][p.Col]
	if cell.IsObstacle {
		return errors.New("cannot place coin on obstacle")
	}

	cell.HasCoin = true
	return nil
}

func (b *Board) RemoveCoin(p Position) {
	if !b.IsValid(p) {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.cells[p.Row][p.Col].HasCoin = false
}

// AvailableCells returns all positions that are neither obstacles nor coins.
// CoinSpawnStrategy uses this instead of accessing cells directly, preserving encapsulation.
func (b *Board) AvailableCells() []Position {
	b.mu.RLock()
	defer b.mu.RUnlock()

	var positions []Position
	for r := 0; r < b.Size; r++ {
		for c := 0; c < b.Size; c++ {
			cell := b.cells[r][c]
			if !cell.IsObstacle && !cell.HasCoin {
				positions = append(positions, Position{Row: r, Col: c})
			}
		}
	}
	return positions
}

// models.go holds all data-only types. No behavior lives here; that belongs in Board and Game.
package main

// GameStatus is a typed constant instead of bool; adding Paused or Draw is one new constant, not a new field.
type GameStatus int

const (
	InProgress GameStatus = iota
	Finished
)

// Player tracks position on the board. Position 0 means off the board (before first move).
// Winning position is board.Size * board.Size.
type Player struct {
	ID       string
	Name     string
	Position int
}

// Snake connects a head (higher cell) to a tail (lower cell). Head > Tail always.
type Snake struct {
	Head int
	Tail int
}

// Ladder connects a bottom (lower cell) to a top (higher cell). Bottom < Top always.
type Ladder struct {
	Bottom int
	Top    int
}

package main

// Position and Cell are value objects: simple data structs with no behavior.
// Keeping them free of logic means they can be used across all layers without
// creating circular dependencies.

type Position struct {
	Row int
	Col int
}

// Cell is the smallest unit of the board. IsObstacle and HasCoin are mutually exclusive:
// PlaceCoin returns an error when called on an obstacle cell.
type Cell struct {
	IsObstacle bool
	HasCoin    bool
}

// Player is a data container. Game rules (movement, coin collection) live in
// the service layer, not here. This keeps Player decoupled from the board.
type Player struct {
	ID       string
	Position Position
	Score    int
}

// Direction is an enumeration of the four cardinal movement directions.
// Defining it as a typed int (not a plain int) lets the compiler reject
// arbitrary integers where a Direction is expected.
type Direction int

const (
	Up Direction = iota
	Down
	Left
	Right
)

// Delta returns the row and column offset for a direction.
// Defined on Direction so movement rules do not need a separate lookup table.
func (d Direction) Delta() (int, int) {
	switch d {
	case Up:
		return -1, 0
	case Down:
		return 1, 0
	case Left:
		return 0, -1
	case Right:
		return 0, 1
	default:
		return 0, 0
	}
}

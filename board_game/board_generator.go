// BoardGenerator is used once at startup to place obstacles and coins.
// Separating construction from gameplay means you can change how boards are set up
// (read from a file, generate randomly, load from a template) without touching
// any class that runs during gameplay.
package main

// BoardGenerator places the initial obstacles and coins on a board.
// It is used once at startup; separating it from Board keeps board.go focused on
// per-turn operations (read, write cells) rather than setup.
type BoardGenerator struct {
	Board *Board
}

// NewBoardGenerator wraps board so callers can call Generate without accessing
// Board's unexported cell slice directly.
func NewBoardGenerator(board *Board) *BoardGenerator {
	return &BoardGenerator{Board: board}
}

// Generate places each obstacle and coin on the board in order, returning the first
// error encountered (e.g. position out of bounds, or coin on an obstacle cell).
func (g *BoardGenerator) Generate(obstacles []Position, coins []Position) error {
	for _, p := range obstacles {
		if err := g.Board.SetObstacle(p); err != nil {
			return err
		}
	}

	for _, p := range coins {
		if err := g.Board.PlaceCoin(p); err != nil {
			return err
		}
	}

	return nil
}

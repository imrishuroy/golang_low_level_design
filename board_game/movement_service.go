// MovementService owns all movement rules. If movement logic changes (add diagonal moves,
// add a push mechanic, add cooldowns), only this file changes. This is SRP in practice.
package main

import "errors"

// MovementService owns all movement validation for a single player action.
// Keeping movement rules here (not in Game or Player) means changing the rules —
// adding diagonals, adding push mechanics — requires touching only this file.
type MovementService struct {
	Board *Board
}

// NewMovementService creates a MovementService that validates moves against the given board.
func NewMovementService(board *Board) *MovementService {
	return &MovementService{Board: board}
}

// Move attempts to advance player one cell in direction, returning an error if the
// target cell is out-of-bounds or is an obstacle. On success the player's Position is updated.
func (m *MovementService) Move(player *Player, direction Direction) error {
	dr, dc := direction.Delta() // using Direction's own method avoids a duplicate lookup table

	next := Position{
		Row: player.Position.Row + dr,
		Col: player.Position.Col + dc,
	}

	if !m.Board.IsValid(next) {
		return errors.New("move is outside the board")
	}

	if m.Board.IsObstacle(next) {
		return errors.New("cannot move onto an obstacle")
	}

	player.Position = next
	return nil
}

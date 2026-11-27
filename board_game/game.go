// Game is the top-level orchestrator. External callers only interact with Game.
// It knows who is playing, whose turn it is, and whether the game is active.
// It does not know how movement is validated or how coins work -- that is GameService's job.
package main

import (
	"errors"
	"fmt"
)

// GameStatus is a typed constant (enum equivalent) instead of boolean flags like isOver.
// An enum makes the state machine explicit and extensible: adding "Paused" or "Draw"
// is one new constant, not a new combination of booleans.
type GameStatus int

const (
	InProgress GameStatus = iota
	Finished
)

// Game is the top-level match orchestrator. It tracks who is playing, whose turn it is,
// and the overall game status. All rule enforcement is delegated to GameService.
type Game struct {
	Board       *Board
	Players     []*Player
	service     *GameService // unexported: callers use PlayTurn, not service directly
	currentTurn int          // index into Players; unexported to prevent external mutation
	Status      GameStatus
}

// NewGame wires a Board and GameService together, places the two players at opposite
// corners, and validates that neither starting cell is an obstacle.
func NewGame(board *Board, service *GameService) (*Game, error) {
	p1Pos := Position{Row: 0, Col: 0}
	p2Pos := Position{Row: board.Size - 1, Col: board.Size - 1}

	if board.IsObstacle(p1Pos) {
		return nil, errors.New("P1 starting position (0,0) is an obstacle")
	}
	if board.IsObstacle(p2Pos) {
		return nil, fmt.Errorf("P2 starting position (%d,%d) is an obstacle", p2Pos.Row, p2Pos.Col)
	}

	players := []*Player{
		{ID: "P1", Position: p1Pos},
		{ID: "P2", Position: p2Pos},
	}

	return &Game{
		Board:   board,
		Players: players,
		service: service,
		Status:  InProgress,
	}, nil
}

// CurrentPlayer returns the player whose turn it currently is.
func (g *Game) CurrentPlayer() *Player {
	return g.Players[g.currentTurn]
}

// PlayTurn attempts to move the current player in the given direction.
// If the move succeeds the turn advances to the next player.
// If the move fails (obstacle or out-of-bounds) the turn does NOT advance so the
// same player can retry with a different direction.
func (g *Game) PlayTurn(direction Direction) error {
	if g.Status == Finished {
		return errors.New("game is already finished")
	}

	player := g.CurrentPlayer()

	// moved=false means the move itself failed; the player can retry on the same turn.
	// moved=true means the player moved; advance the turn even if coin respawn errored.
	moved, err := g.service.MovePlayer(player, direction)
	if moved {
		g.currentTurn = (g.currentTurn + 1) % len(g.Players)
	}
	return err
}

// PrintScores prints each player's current score and position to stdout.
func (g *Game) PrintScores() {
	for _, p := range g.Players {
		fmt.Printf("Player %s | Score: %d | Position: (%d,%d)\n",
			p.ID, p.Score, p.Position.Row, p.Position.Col)
	}
}

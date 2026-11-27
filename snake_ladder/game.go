// game.go is the top-level orchestrator. It knows who is playing and whose turn it is;
// it does not know how the dice works or how cell transformations are computed.
package main

import (
	"fmt"
	"strings"
)

// Game orchestrates a Snake and Ladder match. Board, Players, and Status are public
// so callers can inspect them; dice and internal bookkeeping are private so Game
// controls all state transitions through RollAndMove.
type Game struct {
	Board       *Board
	Players     []*Player
	Status      GameStatus
	dice        Dice
	currentTurn int
	winner      *Player
}

// NewGame validates inputs and returns a ready Game. Players start at position 0 (off-board).
func NewGame(board *Board, players []*Player, dice Dice) (*Game, error) {
	if board == nil {
		return nil, fmt.Errorf("board must not be nil")
	}
	if len(players) == 0 {
		return nil, fmt.Errorf("at least one player is required")
	}
	if dice == nil {
		return nil, fmt.Errorf("dice must not be nil")
	}
	return &Game{
		Board:   board,
		Players: players,
		dice:    dice,
		Status:  InProgress,
	}, nil
}

// CurrentPlayer returns the player whose turn it is.
func (g *Game) CurrentPlayer() *Player {
	return g.Players[g.currentTurn]
}

// RollAndMove advances the current player: rolls the dice, moves the player (applying any
// snake or ladder), checks for a win, then passes the turn to the next player.
// Returns the dice roll and an error if the game is already finished.
func (g *Game) RollAndMove() (int, error) {
	if g.Status == Finished {
		return 0, fmt.Errorf("game is already finished")
	}

	player := g.CurrentPlayer()
	roll := g.dice.Roll()
	newPos := player.Position + roll

	if newPos > g.Board.MaxPosition() {
		// Overshoot: player stays put; no snake or ladder applies.
		newPos = player.Position
	} else {
		newPos = g.Board.ApplyCell(newPos)
	}

	player.Position = newPos

	if player.Position == g.Board.MaxPosition() {
		g.Status = Finished
		g.winner = player
	}

	g.currentTurn = (g.currentTurn + 1) % len(g.Players)
	return roll, nil
}

// GetWinner returns the winning player, or nil if the game is still in progress.
func (g *Game) GetWinner() *Player {
	return g.winner
}

// PrintBoard renders the board grid with player initials in their current cells.
// Players on the same cell appear side by side. Empty cells show ".".
func (g *Game) PrintBoard() {
	max := g.Board.MaxPosition()
	// Map position -> player initials.
	occupants := make(map[int][]string)
	for _, p := range g.Players {
		if p.Position > 0 && len(p.Name) > 0 {
			initial := string([]rune(p.Name)[0])
			occupants[p.Position] = append(occupants[p.Position], initial)
		}
	}

	size := g.Board.Size
	// Print rows from top (max row) to bottom (row 1).
	for row := size; row >= 1; row-- {
		start := (row-1)*size + 1
		end := row * size
		var cells []string
		for col := start; col <= end; col++ {
			pos := col
			if pos > max {
				break
			}
			if names, ok := occupants[pos]; ok {
				cells = append(cells, fmt.Sprintf("[%s]", strings.Join(names, "")))
			} else {
				cells = append(cells, " . ")
			}
		}
		// Odd rows go left-to-right, even rows right-to-left (classic snakes and ladders board).
		if row%2 == 0 {
			for i, j := 0, len(cells)-1; i < j; i, j = i+1, j-1 {
				cells[i], cells[j] = cells[j], cells[i]
			}
		}
		fmt.Println(strings.Join(cells, ""))
	}
}

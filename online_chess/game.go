// game.go - Game is the top-level orchestrator.
// It manages turn order, validates move legality (including check avoidance),
// and determines game-ending conditions. It delegates spatial questions to Board
// and movement geometry to Piece -- Game itself knows neither.
package main

import (
	"errors"
	"fmt"
)

// Game is the top-level orchestrator for a chess match. It owns the board, the two
// players, and the alternating turn. All move validation — including check, pin, and
// promotion — runs through MakeMove; nothing else mutates game state.
type Game struct {
	board       *Board
	players     [2]*Player
	currentTurn Color // alternates after every legal move
	Status      GameStatus
	MoveHistory []Move
}

// NewGame creates a new match with the standard starting position and White to move first.
func NewGame() *Game {
	return &Game{
		board: NewBoard(),
		players: [2]*Player{
			{ID: "White", Color: White},
			{ID: "Black", Color: Black},
		},
		currentTurn: White,
		Status:      InProgress,
	}
}

// CurrentPlayer returns the player whose turn it is to move.
func (g *Game) CurrentPlayer() *Player {
	return g.players[g.currentTurn]
}

// MakeMove is the single entry point for all player actions.
// Order of checks matters: validate first, simulate second, commit third.
// This prevents any state mutation on illegal moves.
func (g *Game) MakeMove(from, to Position) error {
	if g.Status != InProgress {
		return errors.New("game is already over")
	}
	if !g.board.IsInBounds(from) || !g.board.IsInBounds(to) {
		return fmt.Errorf("position out of bounds: %s -> %s", from, to)
	}
	if from == to {
		return fmt.Errorf("from and to positions are identical: %s", from)
	}

	piece := g.board.GetPiece(from)
	if piece == nil {
		return fmt.Errorf("no piece at %s", from)
	}
	if piece.Color() != g.currentTurn {
		return fmt.Errorf("%s piece at %s cannot move on %s's turn", piece.Color(), from, g.currentTurn)
	}

	dest := g.board.GetPiece(to)
	if dest != nil && dest.Color() == g.currentTurn {
		return fmt.Errorf("cannot capture own %s at %s", dest.Type(), to)
	}
	if !piece.IsValidMove(from, to, g.board) {
		return fmt.Errorf("%s cannot move from %s to %s", piece.Type(), from, to)
	}

	// Simulate the move; reject if the current player's king ends up in check.
	// This catches both moving a pinned piece and moving the king into an attacked square.
	g.board.ApplyMove(from, to)
	if g.board.IsInCheck(g.currentTurn) {
		g.board.UndoMove(from, to, piece, dest)
		return fmt.Errorf("move leaves %s king in check", g.currentTurn)
	}

	// Auto-promote pawn reaching the last rank to a queen (most common choice).
	if piece.Type() == PawnType {
		if (piece.Color() == White && to.Row == 0) || (piece.Color() == Black && to.Row == 7) {
			g.board.SetPiece(to, NewPiece(QueenType, piece.Color()))
		}
	}

	g.MoveHistory = append(g.MoveHistory, Move{from, to})

	// Check opponent status after the move is committed.
	opponent := g.currentTurn.Opponent()
	if g.board.IsInCheck(opponent) {
		if !g.hasAnyValidMove(opponent) {
			// Checkmate: opponent is in check with no legal escape.
			if g.currentTurn == White {
				g.Status = WhiteWon
			} else {
				g.Status = BlackWon
			}
		}
	} else if !g.hasAnyValidMove(opponent) {
		g.Status = Draw // stalemate: not in check but no legal moves
	}

	g.currentTurn = opponent
	return nil
}

// hasAnyValidMove returns true if the given color has at least one legal move.
// A legal move passes the piece's geometric check AND does not leave the
// moving side's king in check. This is used for checkmate and stalemate detection.
func (g *Game) hasAnyValidMove(color Color) bool {
	for row := 0; row < 8; row++ {
		for col := 0; col < 8; col++ {
			piece := g.board.squares[row][col]
			if piece == nil || piece.Color() != color {
				continue
			}
			from := Position{row, col}
			for toRow := 0; toRow < 8; toRow++ {
				for toCol := 0; toCol < 8; toCol++ {
					to := Position{toRow, toCol}
					dest := g.board.GetPiece(to)
					// Skip own-piece captures and geometrically invalid moves.
					if dest != nil && dest.Color() == color {
						continue
					}
					if !piece.IsValidMove(from, to, g.board) {
						continue
					}
					// Simulate to test self-check.
					g.board.ApplyMove(from, to)
					inCheck := g.board.IsInCheck(color)
					g.board.UndoMove(from, to, piece, dest)
					if !inCheck {
						return true
					}
				}
			}
		}
	}
	return false
}

// PrintBoard renders the current board state to stdout using algebraic notation.
func (g *Game) PrintBoard() {
	g.board.Print()
}

// StatusString returns a human-readable description of the current game result.
func (g *Game) StatusString() string {
	switch g.Status {
	case WhiteWon:
		return "White wins by checkmate"
	case BlackWon:
		return "Black wins by checkmate"
	case Draw:
		return "Draw by stalemate"
	default:
		return "In progress"
	}
}

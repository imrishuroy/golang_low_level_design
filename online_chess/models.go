// models.go - Value objects and enumerations shared across all layers.
// These types carry no game logic; they change only when the data model changes.
package main

import "fmt"

type Position struct {
	Row int
	Col int
}

func (p Position) String() string {
	return fmt.Sprintf("(%d,%d)", p.Row, p.Col)
}

type Color int

const (
	White Color = iota
	Black
)

func (c Color) String() string {
	if c == White {
		return "White"
	}
	return "Black"
}

// Opponent eliminates every if/else branch that switches between the two colors.
func (c Color) Opponent() Color {
	if c == White {
		return Black
	}
	return White
}

type PieceType int

const (
	PawnType PieceType = iota
	RookType
	KnightType
	BishopType
	QueenType
	KingType
)

func (pt PieceType) String() string {
	switch pt {
	case PawnType:
		return "Pawn"
	case RookType:
		return "Rook"
	case KnightType:
		return "Knight"
	case BishopType:
		return "Bishop"
	case QueenType:
		return "Queen"
	case KingType:
		return "King"
	default:
		return "Unknown"
	}
}

type GameStatus int

const (
	InProgress GameStatus = iota
	WhiteWon
	BlackWon
	Draw
)

// Player is a data container. Game rules live in Game and Piece, not here.
type Player struct {
	ID    string
	Color Color
}

// Move records a completed turn for history. Not used by game logic directly.
type Move struct {
	From Position
	To   Position
}

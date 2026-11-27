// board.go - Board owns the 8x8 grid and all spatial operations.
// It knows where pieces are and whether paths are clear; it does not know
// whose turn it is or whether a move is legal -- that is Game's responsibility.
package main

import "fmt"

type Board struct {
	squares [8][8]Piece // nil means the square is empty
}

// NewBoard creates the standard chess starting position.
func NewBoard() *Board {
	b := &Board{}
	b.setup()
	return b
}

// setup places all pieces in the standard chess starting position.
// Called once by NewBoard; not exported because callers must not reset mid-game.
func (b *Board) setup() {
	// Back rank piece order follows standard chess layout.
	backRank := []PieceType{RookType, KnightType, BishopType, QueenType, KingType, BishopType, KnightType, RookType}
	for col, pt := range backRank {
		b.squares[0][col] = NewPiece(pt, Black)
		b.squares[7][col] = NewPiece(pt, White)
	}
	for col := 0; col < 8; col++ {
		b.squares[1][col] = NewPiece(PawnType, Black)
		b.squares[6][col] = NewPiece(PawnType, White)
	}
}

// GetPiece returns the piece at pos, or nil if the square is empty.
func (b *Board) GetPiece(pos Position) Piece {
	return b.squares[pos.Row][pos.Col]
}

// SetPiece places piece at pos, overwriting whatever was there. Passing nil clears the square.
func (b *Board) SetPiece(pos Position, piece Piece) {
	b.squares[pos.Row][pos.Col] = piece
}

// IsInBounds reports whether pos falls within the 8x8 board.
func (b *Board) IsInBounds(pos Position) bool {
	return pos.Row >= 0 && pos.Row < 8 && pos.Col >= 0 && pos.Col < 8
}

// IsPathClear checks every square strictly between from and to.
// Assumes from and to lie on the same rank, file, or diagonal (the caller guarantees this).
// Used by sliding pieces (Rook, Bishop, Queen) but not by Knight, which jumps.
func (b *Board) IsPathClear(from, to Position) bool {
	rowDir := sign(to.Row - from.Row)
	colDir := sign(to.Col - from.Col)
	row := from.Row + rowDir
	col := from.Col + colDir
	for row != to.Row || col != to.Col {
		if b.squares[row][col] != nil {
			return false
		}
		row += rowDir
		col += colDir
	}
	return true
}

// FindKing locates the king of the given color. Called by IsInCheck on every move.
// Returns (-1,-1) only if the king has been captured, which signals game over.
func (b *Board) FindKing(color Color) Position {
	for row := 0; row < 8; row++ {
		for col := 0; col < 8; col++ {
			p := b.squares[row][col]
			if p != nil && p.Color() == color && p.Type() == KingType {
				return Position{row, col}
			}
		}
	}
	return Position{-1, -1}
}

// IsInCheck returns true if any opponent piece can legally capture the king of color.
// Each opponent piece's IsValidMove is called with kingPos as the destination;
// this correctly handles pawn diagonal attacks, knight jumps, and sliding-piece paths.
func (b *Board) IsInCheck(color Color) bool {
	kingPos := b.FindKing(color)
	if kingPos.Row == -1 {
		return false
	}
	opponent := color.Opponent()
	for row := 0; row < 8; row++ {
		for col := 0; col < 8; col++ {
			p := b.squares[row][col]
			if p != nil && p.Color() == opponent {
				if p.IsValidMove(Position{row, col}, kingPos, b) {
					return true
				}
			}
		}
	}
	return false
}

// ApplyMove moves the piece at from to to, overwriting any captured piece.
// The caller must save the captured piece before calling and restore it with UndoMove
// if the move turns out to be illegal (puts own king in check).
func (b *Board) ApplyMove(from, to Position) {
	b.squares[to.Row][to.Col] = b.squares[from.Row][from.Col]
	b.squares[from.Row][from.Col] = nil
}

// UndoMove reverses a previously applied move. Used by Game to test legality
// without permanently altering board state.
func (b *Board) UndoMove(from, to Position, fromPiece, toPiece Piece) {
	b.squares[from.Row][from.Col] = fromPiece
	b.squares[to.Row][to.Col] = toPiece
}

// Print renders the board with ranks (8..1) on the left and files (a..h) on top and bottom.
func (b *Board) Print() {
	fmt.Println("  a b c d e f g h")
	for row := 0; row < 8; row++ {
		fmt.Printf("%d ", 8-row)
		for col := 0; col < 8; col++ {
			p := b.squares[row][col]
			if p == nil {
				fmt.Print(". ")
			} else {
				fmt.Printf("%s ", p.Symbol())
			}
		}
		fmt.Printf("%d\n", 8-row)
	}
	fmt.Println("  a b c d e f g h")
}

// sign returns -1, 0, or 1 depending on whether n is negative, zero, or positive.
// Used by IsPathClear to compute the direction of travel along a rank, file, or diagonal.
func sign(n int) int {
	if n > 0 {
		return 1
	} else if n < 0 {
		return -1
	}
	return 0
}

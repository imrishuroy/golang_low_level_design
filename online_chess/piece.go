// piece.go - Piece interface and all concrete piece types.
// Each piece encodes its own movement geometry (Strategy pattern).
// Adding a new piece type requires only a new struct here; Game and Board never change.
package main

// Piece is the Strategy interface for chess piece movement.
// IsValidMove checks only geometric rules. Bounds, turn ownership, self-capture,
// and self-check are all validated in Game.MakeMove before IsValidMove is called.
type Piece interface {
	Color() Color
	Type() PieceType
	// IsValidMove returns true if the piece can physically reach `to` from `from`
	// given the current board state (path clearance, capture direction for pawns).
	IsValidMove(from, to Position, board *Board) bool
	Symbol() string
}

// NewPiece is a Factory: callers never construct concrete piece types directly.
// This keeps the concrete types unexported and swappable.
func NewPiece(pt PieceType, color Color) Piece {
	switch pt {
	case PawnType:
		return &pawn{color: color}
	case RookType:
		return &rook{color: color}
	case KnightType:
		return &knight{color: color}
	case BishopType:
		return &bishop{color: color}
	case QueenType:
		return &queen{color: color}
	case KingType:
		return &king{color: color}
	default:
		return nil
	}
}

// --- pawn ---

type pawn struct{ color Color }

func (p *pawn) Color() Color    { return p.color }
func (p *pawn) Type() PieceType { return PawnType }
func (p *pawn) Symbol() string {
	if p.color == White {
		return "P"
	}
	return "p"
}

// Pawn movement is asymmetric: direction depends on color, and capture differs from advance.
// White moves toward row 0; black moves toward row 7.
func (p *pawn) IsValidMove(from, to Position, board *Board) bool {
	dir := -1    // white advances toward lower row indices
	startRow := 6 // white pawns start at row 6
	if p.color == Black {
		dir = 1
		startRow = 1
	}
	rowDiff := to.Row - from.Row
	colDiff := to.Col - from.Col
	dest := board.GetPiece(to)

	// Forward one square: destination must be empty.
	if rowDiff == dir && colDiff == 0 {
		return dest == nil
	}
	// Forward two squares from starting row: intermediate and destination must be empty.
	if rowDiff == 2*dir && colDiff == 0 && from.Row == startRow {
		mid := Position{from.Row + dir, from.Col}
		return dest == nil && board.GetPiece(mid) == nil
	}
	// Diagonal capture: destination must hold an opponent piece.
	if rowDiff == dir && abs(colDiff) == 1 {
		return dest != nil && dest.Color() != p.color
	}
	return false
}

// --- rook ---

type rook struct{ color Color }

func (r *rook) Color() Color    { return r.color }
func (r *rook) Type() PieceType { return RookType }
func (r *rook) Symbol() string {
	if r.color == White {
		return "R"
	}
	return "r"
}

func (r *rook) IsValidMove(from, to Position, board *Board) bool {
	if from.Row != to.Row && from.Col != to.Col {
		return false // must stay on the same rank or file
	}
	return board.IsPathClear(from, to)
}

// --- knight ---

type knight struct{ color Color }

func (k *knight) Color() Color    { return k.color }
func (k *knight) Type() PieceType { return KnightType }
func (k *knight) Symbol() string {
	if k.color == White {
		return "N"
	}
	return "n"
}

// Knight jumps in an L-shape and is the only piece that can skip over others.
func (k *knight) IsValidMove(from, to Position, board *Board) bool {
	rowDiff := abs(to.Row - from.Row)
	colDiff := abs(to.Col - from.Col)
	return (rowDiff == 2 && colDiff == 1) || (rowDiff == 1 && colDiff == 2)
}

// --- bishop ---

type bishop struct{ color Color }

func (b *bishop) Color() Color    { return b.color }
func (b *bishop) Type() PieceType { return BishopType }
func (b *bishop) Symbol() string {
	if b.color == White {
		return "B"
	}
	return "b"
}

func (b *bishop) IsValidMove(from, to Position, board *Board) bool {
	if abs(to.Row-from.Row) != abs(to.Col-from.Col) {
		return false // must move diagonally (equal row and column distance)
	}
	return board.IsPathClear(from, to)
}

// --- queen ---

type queen struct{ color Color }

func (q *queen) Color() Color    { return q.color }
func (q *queen) Type() PieceType { return QueenType }
func (q *queen) Symbol() string {
	if q.color == White {
		return "Q"
	}
	return "q"
}

// Queen combines rook and bishop movement rules, so its IsValidMove delegates to both checks.
func (q *queen) IsValidMove(from, to Position, board *Board) bool {
	rowDiff := abs(to.Row - from.Row)
	colDiff := abs(to.Col - from.Col)
	if from.Row == to.Row || from.Col == to.Col {
		return board.IsPathClear(from, to) // rook-like
	}
	if rowDiff == colDiff {
		return board.IsPathClear(from, to) // bishop-like
	}
	return false
}

// --- king ---

type king struct{ color Color }

func (k *king) Color() Color    { return k.color }
func (k *king) Type() PieceType { return KingType }
func (k *king) Symbol() string {
	if k.color == White {
		return "K"
	}
	return "k"
}

// King moves one square in any direction. Whether the destination is attacked
// is checked by Game.MakeMove via simulate-then-IsInCheck, not here.
func (k *king) IsValidMove(from, to Position, board *Board) bool {
	rowDiff := abs(to.Row - from.Row)
	colDiff := abs(to.Col - from.Col)
	return rowDiff <= 1 && colDiff <= 1 && (rowDiff+colDiff > 0)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

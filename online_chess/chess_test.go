package main

import "testing"

func sqt(col byte, rank int) Position {
	return Position{Row: 8 - rank, Col: int(col - 'a')}
}

func mustMove(t *testing.T, g *Game, col1 byte, rank1 int, col2 byte, rank2 int) {
	t.Helper()
	if err := g.MakeMove(sqt(col1, rank1), sqt(col2, rank2)); err != nil {
		t.Fatalf("expected move %c%d->%c%d to succeed, got: %v", col1, rank1, col2, rank2, err)
	}
}

func mustFail(t *testing.T, g *Game, col1 byte, rank1 int, col2 byte, rank2 int) {
	t.Helper()
	if err := g.MakeMove(sqt(col1, rank1), sqt(col2, rank2)); err == nil {
		t.Fatalf("expected move %c%d->%c%d to fail, but it succeeded", col1, rank1, col2, rank2)
	}
}

func TestGame_NewGame(t *testing.T) {
	g := NewGame()
	if g.CurrentPlayer().Color != White {
		t.Fatal("expected White to move first")
	}
	if g.Status != InProgress {
		t.Fatalf("expected InProgress, got %v", g.Status)
	}
}

func TestGame_MakeMove_IllegalTurn(t *testing.T) {
	g := NewGame()
	// Black tries to move first
	mustFail(t, g, 'e', 7, 'e', 5)
}

func TestGame_MakeMove_NoPiece(t *testing.T) {
	g := NewGame()
	mustFail(t, g, 'e', 4, 'e', 5) // e4 is empty at game start
}

func TestGame_MakeMove_SelfCapture(t *testing.T) {
	g := NewGame()
	// White queen at d1 tries to capture White pawn at e2
	mustFail(t, g, 'd', 1, 'e', 2)
}

func TestGame_MakeMove_PawnAdvanceOne(t *testing.T) {
	g := NewGame()
	mustMove(t, g, 'e', 2, 'e', 3)
	if g.CurrentPlayer().Color != Black {
		t.Fatal("expected Black to move after White's move")
	}
}

func TestGame_MakeMove_PawnAdvanceTwo(t *testing.T) {
	g := NewGame()
	mustMove(t, g, 'e', 2, 'e', 4)
}

func TestGame_MakeMove_PawnCannotGoBack(t *testing.T) {
	g := NewGame()
	mustMove(t, g, 'e', 2, 'e', 4) // White
	mustMove(t, g, 'e', 7, 'e', 5) // Black
	// White pawn at e4 tries to go back to e3
	mustFail(t, g, 'e', 4, 'e', 3)
}

func TestGame_MakeMove_BlockedPath(t *testing.T) {
	g := NewGame()
	mustMove(t, g, 'e', 2, 'e', 4) // White pawn to e4
	mustMove(t, g, 'e', 7, 'e', 5) // Black pawn to e5
	// White pawn at e4 tries two-square jump (not on starting row)
	mustFail(t, g, 'e', 4, 'e', 6)
}

func TestGame_MakeMove_KnightJump(t *testing.T) {
	g := NewGame()
	// White knight g1 -> f3 (jumps over pawns)
	mustMove(t, g, 'g', 1, 'f', 3)
}

func TestGame_MakeMove_SelfCheck(t *testing.T) {
	// Set up a real bishop pin:
	// 1.e4 d6  -- Black clears d7 so the b5-e8 diagonal is unobstructed
	// 2.d4 e5
	// 3.d5 Nc6  -- Black knight lands on c6
	// 4.Bb5     -- White bishop pins Nc6 against e8 king (d7 is now empty)
	// Nc6->d4 would leave Black king exposed to Bb5 on the b5->c6->d7->e8 diagonal.
	g := NewGame()
	mustMove(t, g, 'e', 2, 'e', 4)
	mustMove(t, g, 'd', 7, 'd', 6) // clears d7
	mustMove(t, g, 'd', 2, 'd', 4)
	mustMove(t, g, 'e', 7, 'e', 5)
	mustMove(t, g, 'd', 4, 'd', 5)
	mustMove(t, g, 'b', 8, 'c', 6)
	mustMove(t, g, 'f', 1, 'b', 5) // Bb5 pins Nc6 (d7 vacant)
	// Moving the pinned knight exposes the Black king on e8 to the bishop
	mustFail(t, g, 'c', 6, 'd', 4)
}

func TestGame_ScholarsMate(t *testing.T) {
	g := NewGame()
	mustMove(t, g, 'e', 2, 'e', 4)
	mustMove(t, g, 'e', 7, 'e', 5)
	mustMove(t, g, 'f', 1, 'c', 4)
	mustMove(t, g, 'b', 8, 'c', 6)
	mustMove(t, g, 'd', 1, 'h', 5)
	mustMove(t, g, 'g', 8, 'f', 6)
	mustMove(t, g, 'h', 5, 'f', 7)

	if g.Status != WhiteWon {
		t.Fatalf("expected WhiteWon after Scholar's Mate, got status=%v", g.Status)
	}
}

func TestGame_AlreadyOver(t *testing.T) {
	g := NewGame()
	mustMove(t, g, 'e', 2, 'e', 4)
	mustMove(t, g, 'e', 7, 'e', 5)
	mustMove(t, g, 'f', 1, 'c', 4)
	mustMove(t, g, 'b', 8, 'c', 6)
	mustMove(t, g, 'd', 1, 'h', 5)
	mustMove(t, g, 'g', 8, 'f', 6)
	mustMove(t, g, 'h', 5, 'f', 7)

	if g.Status != WhiteWon {
		t.Fatalf("prerequisite: expected WhiteWon, got %v", g.Status)
	}
	mustFail(t, g, 'a', 7, 'a', 6)
}

func TestGame_MoveHistory(t *testing.T) {
	g := NewGame()
	mustMove(t, g, 'e', 2, 'e', 4)
	mustMove(t, g, 'e', 7, 'e', 5)
	if len(g.MoveHistory) != 2 {
		t.Fatalf("expected 2 moves in history, got %d", len(g.MoveHistory))
	}
	if g.MoveHistory[0].From != sqt('e', 2) {
		t.Fatalf("expected first move from e2, got %v", g.MoveHistory[0].From)
	}
	if g.MoveHistory[0].To != sqt('e', 4) {
		t.Fatalf("expected first move to e4, got %v", g.MoveHistory[0].To)
	}
}

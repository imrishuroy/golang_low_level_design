package main

import (
	"testing"
)

// fixedSpawnStrategy always returns a predetermined position for deterministic tests.
type fixedSpawnStrategy struct {
	pos Position
}

func (f *fixedSpawnStrategy) Spawn(_ *Board) (Position, error) {
	return f.pos, nil
}

func newTestGame(t *testing.T, size int, obstacles, coins []Position) (*Game, *Board) {
	t.Helper()
	board, err := NewBoard(size)
	if err != nil {
		t.Fatalf("NewBoard(%d): %v", size, err)
	}
	gen := NewBoardGenerator(board)
	if err := gen.Generate(obstacles, coins); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	movement := NewMovementService(board)
	coinService := NewCoinService(board, NewRandomCoinSpawnStrategy())
	gameService := NewGameService(movement, coinService)
	game, err := NewGame(board, gameService)
	if err != nil {
		t.Fatalf("NewGame: %v", err)
	}
	return game, board
}

// 1. NewBoard rejects size < 2
func TestNewBoard_InvalidSize(t *testing.T) {
	_, err := NewBoard(1)
	if err == nil {
		t.Fatal("expected error for size=1, got nil")
	}
}

// 2. NewBoard accepts valid size
func TestNewBoard_ValidSize(t *testing.T) {
	b, err := NewBoard(5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if b == nil {
		t.Fatal("expected non-nil board")
	}
	if b.Size != 5 {
		t.Fatalf("expected Size=5, got %d", b.Size)
	}
}

// 3. SetObstacle marks the cell as an obstacle
func TestBoard_SetObstacle(t *testing.T) {
	b, _ := NewBoard(5)
	pos := Position{Row: 2, Col: 3}
	if err := b.SetObstacle(pos); err != nil {
		t.Fatalf("SetObstacle: %v", err)
	}
	if !b.IsObstacle(pos) {
		t.Fatal("expected IsObstacle=true after SetObstacle")
	}
}

// 4. PlaceCoin on an obstacle returns an error
func TestBoard_PlaceCoin_OnObstacle(t *testing.T) {
	b, _ := NewBoard(5)
	pos := Position{Row: 1, Col: 1}
	b.SetObstacle(pos)
	if err := b.PlaceCoin(pos); err == nil {
		t.Fatal("expected error placing coin on obstacle")
	}
}

// 5. RemoveCoin: HasCoin returns false after removal
func TestBoard_RemoveCoin(t *testing.T) {
	b, _ := NewBoard(5)
	pos := Position{Row: 2, Col: 2}
	b.PlaceCoin(pos)
	if !b.HasCoin(pos) {
		t.Fatal("expected HasCoin=true after PlaceCoin")
	}
	b.RemoveCoin(pos)
	if b.HasCoin(pos) {
		t.Fatal("expected HasCoin=false after RemoveCoin")
	}
}

// 6. IsValid: in-bounds true, out-of-bounds false
func TestBoard_IsValid(t *testing.T) {
	b, _ := NewBoard(5)
	if !b.IsValid(Position{0, 0}) {
		t.Error("(0,0) should be valid")
	}
	if !b.IsValid(Position{4, 4}) {
		t.Error("(4,4) should be valid")
	}
	if b.IsValid(Position{-1, 0}) {
		t.Error("(-1,0) should be invalid")
	}
	if b.IsValid(Position{5, 0}) {
		t.Error("(5,0) should be invalid")
	}
}

// 7. MovementService: valid move updates player position
func TestMovementService_MoveValid(t *testing.T) {
	b, _ := NewBoard(5)
	ms := NewMovementService(b)
	player := &Player{ID: "P1", Position: Position{0, 0}}
	if err := ms.Move(player, Right); err != nil {
		t.Fatalf("Move Right: %v", err)
	}
	want := Position{0, 1}
	if player.Position != want {
		t.Fatalf("expected %v, got %v", want, player.Position)
	}
}

// 8. MovementService: blocked by obstacle
func TestMovementService_MoveObstacle(t *testing.T) {
	b, _ := NewBoard(5)
	b.SetObstacle(Position{0, 1})
	ms := NewMovementService(b)
	player := &Player{ID: "P1", Position: Position{0, 0}}
	if err := ms.Move(player, Right); err == nil {
		t.Fatal("expected error moving onto obstacle")
	}
	if player.Position != (Position{0, 0}) {
		t.Fatal("player position should not change on blocked move")
	}
}

// 9. MovementService: move off the edge
func TestMovementService_MoveOOB(t *testing.T) {
	b, _ := NewBoard(5)
	ms := NewMovementService(b)
	player := &Player{ID: "P1", Position: Position{0, 0}}
	if err := ms.Move(player, Up); err == nil {
		t.Fatal("expected error moving out of bounds")
	}
	if player.Position != (Position{0, 0}) {
		t.Fatal("player position should not change on OOB move")
	}
}

// 10. CoinService.Collect: no coin, score stays 0
func TestCoinService_Collect_NoCoin(t *testing.T) {
	b, _ := NewBoard(5)
	cs := NewCoinService(b, &fixedSpawnStrategy{pos: Position{4, 4}})
	player := &Player{ID: "P1", Position: Position{0, 0}}
	if err := cs.Collect(player); err != nil {
		t.Fatalf("Collect (no coin): %v", err)
	}
	if player.Score != 0 {
		t.Fatalf("expected score=0, got %d", player.Score)
	}
}

// 11. CoinService.Collect: on a coin, score increments and coin respawns
func TestCoinService_Collect_WithCoin(t *testing.T) {
	b, _ := NewBoard(5)
	coinPos := Position{0, 1}
	spawnPos := Position{4, 4}
	b.PlaceCoin(coinPos)
	cs := NewCoinService(b, &fixedSpawnStrategy{pos: spawnPos})
	player := &Player{ID: "P1", Position: coinPos}
	if err := cs.Collect(player); err != nil {
		t.Fatalf("Collect (with coin): %v", err)
	}
	if player.Score != 1 {
		t.Fatalf("expected score=1, got %d", player.Score)
	}
	if b.HasCoin(coinPos) {
		t.Fatal("original coin should be removed")
	}
	if !b.HasCoin(spawnPos) {
		t.Fatal("coin should have respawned at spawn position")
	}
}

// 12. NewGame: correct starting positions and status
func TestGame_NewGame(t *testing.T) {
	game, _ := newTestGame(t, 5, nil, nil)
	if game.Status != InProgress {
		t.Fatalf("expected InProgress, got %v", game.Status)
	}
	p1 := game.Players[0]
	if p1.Position != (Position{0, 0}) {
		t.Fatalf("P1 should start at (0,0), got %v", p1.Position)
	}
	p2 := game.Players[1]
	if p2.Position != (Position{4, 4}) {
		t.Fatalf("P2 should start at (4,4), got %v", p2.Position)
	}
}

// 13. PlayTurn: valid move advances current player
func TestGame_PlayTurn_ValidMove(t *testing.T) {
	game, _ := newTestGame(t, 5, nil, nil)
	p1 := game.CurrentPlayer()
	if p1.ID != "P1" {
		t.Fatalf("expected P1 first, got %s", p1.ID)
	}
	if err := game.PlayTurn(Right); err != nil {
		t.Fatalf("PlayTurn Right: %v", err)
	}
	if game.CurrentPlayer().ID != "P2" {
		t.Fatalf("expected P2 after P1 moves, got %s", game.CurrentPlayer().ID)
	}
	if p1.Position != (Position{0, 1}) {
		t.Fatalf("P1 should be at (0,1), got %v", p1.Position)
	}
}

// 14. PlayTurn: blocked move does not advance the turn
func TestGame_PlayTurn_ObstacleBlocked(t *testing.T) {
	game, _ := newTestGame(t, 5, []Position{{0, 1}}, nil)
	// P1 is at (0,0); obstacle at (0,1) blocks Right
	p1 := game.CurrentPlayer()
	origPos := p1.Position
	err := game.PlayTurn(Right)
	if err == nil {
		t.Fatal("expected error for blocked move")
	}
	if game.CurrentPlayer().ID != "P1" {
		t.Fatal("turn should not advance on blocked move")
	}
	if p1.Position != origPos {
		t.Fatalf("position should not change, got %v", p1.Position)
	}
}

// 15. PlayTurn: turns alternate correctly over multiple moves
func TestGame_PlayTurn_AlternatingTurns(t *testing.T) {
	game, _ := newTestGame(t, 5, nil, nil)
	// P1 moves Right, P2 moves Up, back to P1
	if err := game.PlayTurn(Right); err != nil {
		t.Fatalf("P1 Right: %v", err)
	}
	if game.CurrentPlayer().ID != "P2" {
		t.Fatalf("expected P2, got %s", game.CurrentPlayer().ID)
	}
	if err := game.PlayTurn(Up); err != nil {
		t.Fatalf("P2 Up: %v", err)
	}
	if game.CurrentPlayer().ID != "P1" {
		t.Fatalf("expected P1, got %s", game.CurrentPlayer().ID)
	}
}

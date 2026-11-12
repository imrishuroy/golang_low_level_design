package main

import "testing"

func TestBoardApplySnake(t *testing.T) {
	b, err := NewBoard(10, []Snake{{Head: 50, Tail: 20}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b.ApplyCell(50) != 20 {
		t.Errorf("snake: want 20, got %d", b.ApplyCell(50))
	}
	if b.ApplyCell(30) != 30 {
		t.Errorf("plain cell: want 30, got %d", b.ApplyCell(30))
	}
}

func TestBoardApplyLadder(t *testing.T) {
	b, err := NewBoard(10, nil, []Ladder{{Bottom: 10, Top: 60}})
	if err != nil {
		t.Fatal(err)
	}
	if b.ApplyCell(10) != 60 {
		t.Errorf("ladder: want 60, got %d", b.ApplyCell(10))
	}
}

func TestBoardSnakeValidation(t *testing.T) {
	_, err := NewBoard(10, []Snake{{Head: 20, Tail: 50}}, nil)
	if err == nil {
		t.Error("snake head below tail should error")
	}
	_, err = NewBoard(10, []Snake{{Head: 150, Tail: 20}}, nil)
	if err == nil {
		t.Error("out-of-bounds snake should error")
	}
	// Duplicate snake heads.
	_, err = NewBoard(10, []Snake{{Head: 50, Tail: 20}, {Head: 50, Tail: 10}}, nil)
	if err == nil {
		t.Error("duplicate snake head should error")
	}
}

func TestBoardLadderValidation(t *testing.T) {
	_, err := NewBoard(10, nil, []Ladder{{Bottom: 60, Top: 10}})
	if err == nil {
		t.Error("ladder bottom above top should error")
	}
	_, err = NewBoard(10, nil, []Ladder{{Bottom: 150, Top: 200}})
	if err == nil {
		t.Error("out-of-bounds ladder should error")
	}
	// Duplicate ladder bottoms.
	_, err = NewBoard(10, nil, []Ladder{{Bottom: 10, Top: 60}, {Bottom: 10, Top: 70}})
	if err == nil {
		t.Error("duplicate ladder bottom should error")
	}
}

func TestBoardOverlapValidation(t *testing.T) {
	_, err := NewBoard(10, []Snake{{Head: 50, Tail: 20}}, []Ladder{{Bottom: 50, Top: 80}})
	if err == nil {
		t.Error("snake head == ladder bottom should error")
	}
}

func TestBoardSnakeAtMaxPosition(t *testing.T) {
	_, err := NewBoard(10, []Snake{{Head: 100, Tail: 50}}, nil)
	if err == nil {
		t.Error("snake at final cell (100) should be rejected")
	}
}

func TestBoardNoChaining(t *testing.T) {
	// Snake tail lands on a ladder bottom: ApplyCell is NOT called again.
	b, err := NewBoard(10,
		[]Snake{{Head: 80, Tail: 30}},
		[]Ladder{{Bottom: 30, Top: 70}})
	if err != nil {
		t.Fatal(err)
	}
	// Landing on 80 applies snake -> 30. No further transformation.
	if b.ApplyCell(80) != 30 {
		t.Errorf("snake should take to 30, got %d", b.ApplyCell(80))
	}
	// Landing on 30 directly triggers ladder.
	if b.ApplyCell(30) != 70 {
		t.Errorf("ladder should take to 70, got %d", b.ApplyCell(30))
	}
}

func TestBoardMaxPosition(t *testing.T) {
	b, _ := NewBoard(10, nil, nil)
	if b.MaxPosition() != 100 {
		t.Errorf("want 100, got %d", b.MaxPosition())
	}
}

func TestStandardDiceRange(t *testing.T) {
	d := NewStandardDice(42)
	for i := 0; i < 200; i++ {
		v := d.Roll()
		if v < 1 || v > 6 {
			t.Fatalf("roll %d out of range [1,6]", v)
		}
	}
}

func TestMultiDiceSum(t *testing.T) {
	d := NewMultiDice(NewStandardDice(1), NewStandardDice(2))
	for i := 0; i < 200; i++ {
		v := d.Roll()
		if v < 2 || v > 12 {
			t.Fatalf("multi-dice roll %d out of range [2,12]", v)
		}
	}
}

// fixedDice always returns the same value, used for deterministic snake/ladder tests.
type fixedDice struct{ val int }

func (d *fixedDice) Roll() int { return d.val }

func makeBoard(t *testing.T) *Board {
	t.Helper()
	b, err := NewBoard(10, []Snake{{Head: 50, Tail: 20}}, []Ladder{{Bottom: 10, Top: 60}})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestCurrentPlayer(t *testing.T) {
	b := makeBoard(t)
	p1 := &Player{ID: "1", Name: "P1"}
	p2 := &Player{ID: "2", Name: "P2"}
	g, err := NewGame(b, []*Player{p1, p2}, NewStandardDice(1))
	if err != nil {
		t.Fatal(err)
	}
	if g.CurrentPlayer() != p1 {
		t.Error("first turn should be P1")
	}
}

func TestRollAndMoveAdvancesTurn(t *testing.T) {
	b, _ := NewBoard(10, nil, nil)
	p1 := &Player{ID: "1", Name: "P1"}
	p2 := &Player{ID: "2", Name: "P2"}
	g, _ := NewGame(b, []*Player{p1, p2}, NewStandardDice(99))
	g.RollAndMove()
	if g.CurrentPlayer() != p2 {
		t.Error("turn should advance to P2 after P1 moves")
	}
}

func TestRollAndMoveOvershoot(t *testing.T) {
	b, _ := NewBoard(10, nil, nil)
	// Position 98, roll 5 -> 103 > 100 -> must stay at 98.
	p1 := &Player{ID: "1", Name: "P1", Position: 98}
	g, _ := NewGame(b, []*Player{p1}, &fixedDice{val: 5})
	g.RollAndMove()
	if g.Status == Finished {
		t.Fatal("player should not win on an overshoot")
	}
	if p1.Position != 98 {
		t.Errorf("overshoot: want position 98, got %d", p1.Position)
	}
}

func TestSnakeApplied(t *testing.T) {
	b, _ := NewBoard(10, []Snake{{Head: 50, Tail: 20}}, nil)
	p1 := &Player{ID: "1", Name: "P1", Position: 44}
	// dice returns 6 -> position becomes 50 -> snake -> 20
	g, _ := NewGame(b, []*Player{p1}, &fixedDice{val: 6})
	g.RollAndMove()
	if p1.Position != 20 {
		t.Errorf("snake: want 20, got %d", p1.Position)
	}
}

func TestLadderApplied(t *testing.T) {
	b, _ := NewBoard(10, nil, []Ladder{{Bottom: 10, Top: 60}})
	p1 := &Player{ID: "1", Name: "P1", Position: 4}
	// dice returns 6 -> position becomes 10 -> ladder -> 60
	g, _ := NewGame(b, []*Player{p1}, &fixedDice{val: 6})
	g.RollAndMove()
	if p1.Position != 60 {
		t.Errorf("ladder: want 60, got %d", p1.Position)
	}
}

func TestWinCondition(t *testing.T) {
	b, _ := NewBoard(10, nil, nil)
	p1 := &Player{ID: "1", Name: "P1", Position: 94}
	g, _ := NewGame(b, []*Player{p1}, &fixedDice{val: 6})
	g.RollAndMove()
	if g.Status != Finished {
		t.Error("game should be finished")
	}
	if g.GetWinner() != p1 {
		t.Error("P1 should be the winner")
	}
}

func TestGameAlreadyFinished(t *testing.T) {
	b, _ := NewBoard(10, nil, nil)
	p1 := &Player{ID: "1", Name: "P1", Position: 94}
	g, _ := NewGame(b, []*Player{p1}, &fixedDice{val: 6})
	g.RollAndMove()
	_, err := g.RollAndMove()
	if err == nil {
		t.Error("expected error after game is finished")
	}
}

func TestNewGameValidation(t *testing.T) {
	b, _ := NewBoard(10, nil, nil)
	_, err := NewGame(b, []*Player{}, NewStandardDice(1))
	if err == nil {
		t.Error("expected error for zero players")
	}
	_, err = NewGame(nil, []*Player{{ID: "1"}}, NewStandardDice(1))
	if err == nil {
		t.Error("expected error for nil board")
	}
	_, err = NewGame(b, []*Player{{ID: "1"}}, nil)
	if err == nil {
		t.Error("expected error for nil dice")
	}
}

func TestPrintBoardNoPanic(t *testing.T) {
	b, _ := NewBoard(10, nil, nil)
	p1 := &Player{ID: "1", Name: "Alice", Position: 0}  // off-board
	p2 := &Player{ID: "2", Name: "Bob", Position: 50}
	p3 := &Player{ID: "3", Name: "Eve", Position: 50}   // same cell as Bob
	g, _ := NewGame(b, []*Player{p1, p2, p3}, NewStandardDice(1))
	// Should not panic for any of: player at 0, two players on same cell.
	g.PrintBoard()
}

func TestTwoPlayersOnSameCell(t *testing.T) {
	b, _ := NewBoard(10, nil, nil)
	p1 := &Player{ID: "1", Name: "P1", Position: 50}
	p2 := &Player{ID: "2", Name: "P2", Position: 50}
	g, _ := NewGame(b, []*Player{p1, p2}, NewStandardDice(1))
	for i := 0; i < 4 && g.Status == InProgress; i++ {
		g.RollAndMove()
	}
	// No panic = test passes
}

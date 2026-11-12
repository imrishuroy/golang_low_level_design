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
	_, err = NewBoard(10, []Snake{{Head: 100, Tail: 50}}, nil)
	if err == nil {
		t.Error("snake at max position should error")
	}
	_, err = NewBoard(10, []Snake{{Head: 150, Tail: 20}}, nil)
	if err == nil {
		t.Error("out-of-bounds snake should error")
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

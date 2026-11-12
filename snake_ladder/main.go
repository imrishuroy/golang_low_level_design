// main.go is the composition root. All concrete types are wired here.
package main

import "fmt"

func main() {
	// Classic 10x10 board with 4 snakes and 4 ladders.
	board, err := NewBoard(10,
		[]Snake{
			{Head: 99, Tail: 10},
			{Head: 70, Tail: 30},
			{Head: 52, Tail: 25},
			{Head: 36, Tail: 6},
		},
		[]Ladder{
			{Bottom: 4, Top: 56},
			{Bottom: 14, Top: 72},
			{Bottom: 22, Top: 58},
			{Bottom: 41, Top: 79},
		},
	)
	if err != nil {
		panic(err)
	}

	alice := &Player{ID: "1", Name: "Alice"}
	bob := &Player{ID: "2", Name: "Bob"}

	// Seed 42 gives a deterministic, finite game.
	game, err := NewGame(board, []*Player{alice, bob}, NewStandardDice(42))
	if err != nil {
		panic(err)
	}

	fmt.Println("--- Snake and Ladder: Alice vs Bob ---")
	turn := 0
	for game.Status == InProgress {
		turn++
		player := game.CurrentPlayer()
		before := player.Position

		roll, err := game.RollAndMove()
		if err != nil {
			panic(err)
		}

		after := player.Position
		line := fmt.Sprintf("Turn %2d: %s rolled %d: %d -> %d", turn, player.Name, roll, before, after)

		rawLand := before + roll
		if rawLand <= board.MaxPosition() && rawLand != after {
			if after < rawLand {
				line += " (snake!)"
			} else {
				line += " (ladder!)"
			}
		} else if rawLand > board.MaxPosition() {
			line += " (overshoot, stay)"
		}

		fmt.Println(line)
	}

	fmt.Printf("\nWinner: %s\n", game.GetWinner().Name)
}

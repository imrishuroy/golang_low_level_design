// main.go - Composition root and demo.
// All dependencies are created and wired here. Everything else depends on interfaces
// or accepts injected dependencies -- this is the Dependency Injection principle.
package main

import "fmt"

// sq converts standard algebraic notation (e.g. 'e', 2) to an internal Position.
// col: 'a' = 0, 'b' = 1, ..., 'h' = 7
// row: chess rank 1 = array row 7, rank 8 = array row 0
func sq(col byte, rank int) Position {
	return Position{Row: 8 - rank, Col: int(col - 'a')}
}

func main() {
	game := NewGame()
	fmt.Println("=== Online Chess: Scholar's Mate Demo ===")
	fmt.Println("Demonstrates moves, rejection, retry, and checkmate detection.")
	fmt.Println()
	game.PrintBoard()
	fmt.Println()

	play := func(col1 byte, rank1 int, col2 byte, rank2 int, comment string) {
		from := sq(col1, rank1)
		to := sq(col2, rank2)
		player := game.CurrentPlayer()
		fmt.Printf("[%s] %c%d -> %c%d  (%s)\n", player.ID, col1, rank1, col2, rank2, comment)
		if err := game.MakeMove(from, to); err != nil {
			fmt.Printf("  REJECTED: %v\n\n", err)
		} else {
			fmt.Printf("  OK -- game status: %s\n\n", game.StatusString())
		}
	}

	// Turn 1 -- White: e2 -> e4 (pawn advances two squares from starting rank)
	play('e', 2, 'e', 4, "pawn advances two squares")

	// Turn 1 -- Black: e7 -> e5 (symmetric pawn response)
	play('e', 7, 'e', 5, "pawn advances two squares")

	// Turn 2 -- White: f1 -> c4 (bishop develops, aiming at the f7 weakness)
	play('f', 1, 'c', 4, "bishop develops toward f7")

	// Turn 2 -- Black: b8 -> c6 (knight develops)
	play('b', 8, 'c', 6, "knight develops")

	// Turn 3 -- White: tries c1 -> e3 but the d2 pawn blocks the diagonal path
	play('c', 1, 'e', 3, "INVALID: d2 pawn blocks diagonal path")

	// Turn 3 -- White retries: d1 -> h5 (queen swings out, threatening Qxf7#)
	play('d', 1, 'h', 5, "queen to h5, threatening checkmate on f7")

	// Turn 3 -- Black: g8 -> f6 (developing the knight -- this is a blunder)
	// Correct response is g7 -> g6 to push the queen back.
	play('g', 8, 'f', 6, "knight develops to f6 (blunder -- should play g6)")

	// Turn 4 -- White: h5 -> f7 (queen captures f7 pawn: Scholar's Mate)
	// The bishop on c4 covers e6; the queen on f7 covers d7, e7, e8 diagonal, and f8.
	// Black king cannot move to any adjacent square. Checkmate.
	play('h', 5, 'f', 7, "queen captures f7 -- Scholar's Mate")

	fmt.Println("=== Final Board ===")
	game.PrintBoard()
	fmt.Printf("\nResult: %s\n", game.StatusString())
}

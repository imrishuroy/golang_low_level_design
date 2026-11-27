// main is the composition root. All dependencies are created and wired here.
// This is the only place that knows about all concrete types. Everything else
// depends on interfaces or accepts injected dependencies -- this is Dependency Injection.
package main

import "fmt"

func main() {
	board, err := NewBoard(5)
	if err != nil {
		panic(err)
	}

	generator := NewBoardGenerator(board)
	err = generator.Generate(
		[]Position{{Row: 1, Col: 1}, {Row: 2, Col: 2}}, // obstacles
		[]Position{{Row: 0, Col: 1}, {Row: 3, Col: 3}}, // coins
	)
	if err != nil {
		panic(err)
	}

	movementService := NewMovementService(board)
	coinService := NewCoinService(board, NewRandomCoinSpawnStrategy())
	gameService := NewGameService(movementService, coinService)

	game, err := NewGame(board, gameService)
	if err != nil {
		panic(err)
	}

	playMove := func(dir Direction, label string) {
		player := game.CurrentPlayer()
		fmt.Printf("%s moves %s... ", player.ID, label)
		if err := game.PlayTurn(dir); err != nil {
			fmt.Printf("FAILED: %v\n", err)
		} else {
			fmt.Printf("now at (%d,%d), score=%d\n",
				player.Position.Row, player.Position.Col, player.Score)
		}
	}

	// Turn 1: P1 moves Right (0,0)->(0,1). Coin at (0,1) collected. P1 score=1.
	playMove(Right, "Right")
	// Turn 2: P2 moves Up (4,4)->(3,4). No coin.
	playMove(Up, "Up")
	// Turn 3: P1 moves Down (0,1)->(1,1). Obstacle -- FAIL. Turn stays P1.
	playMove(Down, "Down")
	// Turn 4: P1 retries Right (0,1)->(0,2). No coin. Move succeeds.
	playMove(Right, "Right")
	// Turn 5: P2 moves Left (3,4)->(3,3). Coin at (3,3) collected. P2 score=1.
	playMove(Left, "Left")

	fmt.Println("\n--- Final Scores ---")
	game.PrintScores()
}

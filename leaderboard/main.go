// main.go is the composition root and demo entry point.
// It wires dependencies and runs a scenario that shows happy paths, failures, and tie-breaking.
package main

import (
	"errors"
	"fmt"
)

// main demonstrates the leaderboard API: register, score updates, tie-breaking, and error paths.
func main() {
	lb := NewLeaderboard()

	register := func(id, name string) {
		if err := lb.RegisterPlayer(id, name); err != nil {
			fmt.Printf("REGISTER FAILED %s: %v\n", id, err)
		} else {
			fmt.Printf("Registered: %s (%s)\n", name, id)
		}
	}

	addScore := func(id string, delta int64, label string) {
		if err := lb.AddScore(id, delta); err != nil {
			fmt.Printf("ADD SCORE FAILED (%s, %+d): %v\n", id, delta, err)
		} else {
			score, _ := lb.GetScore(id)
			fmt.Printf("%s scored %+d | total: %d\n", label, delta, score)
		}
	}

	printTop := func(k int) {
		players, _ := lb.GetTopK(k)
		fmt.Printf("\n--- Top %d ---\n", k)
		for i, p := range players {
			fmt.Printf("  %d. %-10s %d pts\n", i+1, p.Name, p.Score)
		}
	}

	printRank := func(id, name string) {
		rank, err := lb.GetRank(id)
		if err != nil {
			fmt.Printf("RANK FAILED (%s): %v\n", name, err)
		} else {
			fmt.Printf("%s is currently rank %d\n", name, rank)
		}
	}

	fmt.Println("=== Leaderboard Demo ===")
	fmt.Println()

	// Register four players. All start with score zero.
	register("p1", "Alice")
	register("p2", "Bob")
	register("p3", "Charlie")
	register("p4", "Diana")

	// Duplicate registration -- must fail.
	register("p1", "Alice Clone")

	// Add scores to produce a clear ranking.
	fmt.Println()
	addScore("p2", 250, "Bob")     // Bob:     250
	addScore("p3", 150, "Charlie") // Charlie: 150
	addScore("p4", 200, "Diana")   // Diana:   200
	addScore("p1", 100, "Alice")   // Alice:   100

	// Ranking is: Bob(250) > Diana(200) > Charlie(150) > Alice(100)
	printTop(4)

	// Score update: Alice overtakes everyone with +250 (total 350).
	fmt.Println()
	addScore("p1", 250, "Alice") // Alice: 350

	// Ranking is: Alice(350) > Bob(250) > Diana(200) > Charlie(150)
	printTop(4)

	// Score can decrease: Bob loses 100 (total 150), tying Charlie.
	// Bob registered before Charlie, so Bob should rank above Charlie on tie.
	fmt.Println()
	addScore("p2", -100, "Bob") // Bob: 150, ties with Charlie (150)

	// Ranking is: Alice(350) > Diana(200) > Bob(150) > Charlie(150)
	// Bob beats Charlie on tie because Bob registered first.
	printTop(4)

	// Individual rank queries.
	fmt.Println()
	printRank("p1", "Alice")
	printRank("p2", "Bob")
	printRank("p3", "Charlie")

	// Query a player that does not exist -- must fail with ErrPlayerNotFound.
	fmt.Println()
	_, err := lb.GetRank("ghost")
	if errors.Is(err, ErrPlayerNotFound) {
		fmt.Printf("Expected failure: GetRank(ghost) -> %v\n", err)
	}

	// GetTopK with k larger than player count -- returns all players.
	players, _ := lb.GetTopK(10)
	fmt.Printf("\nGetTopK(10) with 4 players returns %d entries (clamped correctly)\n", len(players))
}

// main is the composition root. All dependencies are created and wired here.
// This is the only file that knows all concrete types -- Dependency Injection.
package main

import (
	"fmt"
	"sort"
)

func main() {
	sw := NewSplitwise()

	alice := sw.AddUser("Alice", "alice@example.com")
	bob := sw.AddUser("Bob", "bob@example.com")
	charlie := sw.AddUser("Charlie", "charlie@example.com")

	trip, err := sw.CreateGroup("Weekend Trip", []string{alice.ID, bob.ID, charlie.ID})
	if err != nil {
		panic(err)
	}

	// Expense 1: Bob pays $90 for dinner; split equally -> Alice $30, Charlie $30 (Bob's own share skipped).
	err = sw.AddExpense(trip.ID, bob.ID, "dinner", 90,
		NewEqualSplitStrategy(),
		[]string{alice.ID, bob.ID, charlie.ID}, nil)
	if err != nil {
		panic(err)
	}

	// Expense 2: Alice pays $50 for the hotel room; exact split -> Bob $20, Charlie $30.
	err = sw.AddExpense(trip.ID, alice.ID, "hotel", 50,
		NewExactSplitStrategy(),
		[]string{bob.ID, charlie.ID}, []float64{20, 30})
	if err != nil {
		panic(err)
	}

	// Expense 3: Charlie pays $100 for activities; percent split -> Alice 40% = $40, Bob 60% = $60.
	err = sw.AddExpense(trip.ID, charlie.ID, "activities", 100,
		NewPercentSplitStrategy(),
		[]string{alice.ID, bob.ID}, []float64{40, 60})
	if err != nil {
		panic(err)
	}

	fmt.Println("--- Balances after all expenses ---")
	printBalances(sw, []*User{alice, bob, charlie})

	// Alice settles her net $10 debt with Bob (Alice owes Bob $30 gross, Bob owes Alice $20 gross).
	fmt.Println("\n--- Alice settles $10 with Bob ---")
	if err := sw.Settle(alice.ID, bob.ID, 10); err != nil {
		panic(err)
	}

	fmt.Println("\n--- Balances after settlement ---")
	printBalances(sw, []*User{alice, bob, charlie})

	fmt.Println("\n--- Simplified debts for the group ---")
	settlements, err := sw.SimplifyDebts(trip.ID)
	if err != nil {
		panic(err)
	}
	names := map[string]string{alice.ID: "Alice", bob.ID: "Bob", charlie.ID: "Charlie"}
	if len(settlements) == 0 {
		fmt.Println("All debts are settled.")
	}
	for _, s := range settlements {
		fmt.Printf("  %s pays %s $%.2f\n", names[s.FromUserID], names[s.ToUserID], s.Amount)
	}

	// Demonstrate validation: trying to settle more than owed returns an error.
	fmt.Println("\n--- Attempting to settle $999 (should fail) ---")
	err = sw.Settle(charlie.ID, alice.ID, 999)
	if err != nil {
		fmt.Printf("  REJECTED: %v\n", err)
	}
}

func printBalances(sw *Splitwise, users []*User) {
	names := make(map[string]string)
	for _, u := range users {
		names[u.ID] = u.Name
	}
	for _, u := range users {
		bal, _ := sw.GetBalance(u.ID)
		// Sort counterparty IDs for deterministic output.
		counterIDs := make([]string, 0, len(bal))
		for id := range bal {
			counterIDs = append(counterIDs, id)
		}
		sort.Strings(counterIDs)
		for _, counterID := range counterIDs {
			amount := bal[counterID]
			name := names[counterID]
			if name == "" {
				name = counterID
			}
			if amount > 0.001 {
				fmt.Printf("  %s is owed $%.2f by %s\n", u.Name, amount, name)
			} else if amount < -0.001 {
				fmt.Printf("  %s owes $%.2f to %s\n", u.Name, -amount, name)
			}
		}
	}
}

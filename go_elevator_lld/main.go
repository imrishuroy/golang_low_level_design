package main

import (
	"fmt"
	"sort"
	"strings"
)

// main runs a demonstration of the elevator simulation.
//
// What to watch for as you read the output:
//
//  1. IDLE → UP/DOWN transition (Tick 1):
//     All elevators start Idle. The moment Step() is called, each elevator
//     with a request picks a direction toward its nearest request.
//
//  2. Stop without movement (a tick where the floor does not change):
//     When the elevator reaches a requested floor, it stops and removes
//     the request. It does NOT also move that tick — one action per tick.
//     You will see the floor stay the same for one tick, then resume moving.
//
//  3. Direction-aware passing (elevator reaches a floor but does not stop):
//     Elevator 1 has a DESTINATION at floor 8 and a PICKUP_UP at floor 2.
//     It will stop at floor 2 going Up (PICKUP_UP matches), continue to
//     floor 8 (DESTINATION always matches), then reverse to Down.
//
//  4. Reversal (direction flips from UP to DOWN or vice versa):
//     After serving the highest request, the elevator has nothing above.
//     hasRequestsAhead returns false. The elevator reverses direction.
//     The floor does not change that tick — reversal costs one full tick.
//
//  5. The PICKUP_DOWN at floor 7 waiting for a Down-direction elevator:
//     No elevator is dispatched going Down initially. The floor 7 request
//     waits until one of the elevators reverses and sweeps back down.
func main() {
	ctrl := NewElevatorController()

	// ── Set up the scenario ───────────────────────────────────────────────────
	//
	// Three hall calls arrive at the building's hall panels:

	// Floor 2, going Up: someone in the lobby-area wants to go higher.
	// The dispatcher will find the best elevator for this.
	ctrl.RequestElevator(2, PICKUP_UP)

	// Floor 7, going Down: someone near the top wants to descend.
	// This will NOT be served by an Up-sweeping elevator — the elevator
	// will pass floor 7 going Up and only stop on the return Down sweep.
	ctrl.RequestElevator(7, PICKUP_DOWN)

	// Floor 5, going Up: a mid-building request.
	ctrl.RequestElevator(5, PICKUP_UP)

	// Two passengers are already inside their elevators and press floor buttons.
	// PressDestination adds a DESTINATION request directly to a specific elevator.
	// In a real building this is triggered when the in-car panel button is pressed.

	// Passenger in elevator 0 wants to go to floor 8.
	ctrl.PressDestination(0, 8)

	// Passenger in elevator 1 wants to go to floor 3.
	ctrl.PressDestination(1, 3)

	fmt.Println("=== Elevator Simulation Start ===")
	fmt.Println()
	fmt.Println("Initial setup:")
	fmt.Println("  Hall calls : Floor 2 Up | Floor 7 Down | Floor 5 Up")
	fmt.Println("  Elevator 1 : Destination floor 8 (passenger already inside)")
	fmt.Println("  Elevator 2 : Destination floor 3 (passenger already inside)")
	fmt.Println("  Elevator 3 : No requests yet")
	fmt.Println()

	// ── Run the simulation ────────────────────────────────────────────────────
	for tick := 1; tick <= 20; tick++ {
		fmt.Printf("─── Tick %d ───\n", tick)

		// Advance every elevator one unit of time.
		ctrl.Step()

		// Print one status line per elevator.
		for i, e := range ctrl.elevators {
			fmt.Printf(
				"  Elevator %d | Floor: %2d | Dir: %-4s | Queue: [%s]\n",
				i+1,
				e.GetCurrentFloor(),
				e.GetDirection(),
				formatQueue(e.requests),
			)
		}
		fmt.Println()
	}

	fmt.Println("=== Simulation Complete ===")
}

// formatQueue converts the request map to a sorted, human-readable string.
//
// Why sort? Map iteration in Go is deliberately randomized. Without sorting,
// the queue display would change order between runs, making it hard to follow
// the simulation across ticks. Sorting by floor then by type gives a stable,
// predictable output.
func formatQueue(requests map[Request]struct{}) string {
	if len(requests) == 0 {
		return "empty"
	}

	// Collect all requests into a slice so we can sort them.
	reqs := make([]Request, 0, len(requests))
	for req := range requests {
		reqs = append(reqs, req)
	}

	// Sort by floor ascending, then by RequestType ascending for ties.
	// This makes the queue display stable and easy to read across ticks.
	sort.Slice(reqs, func(i, j int) bool {
		if reqs[i].Floor != reqs[j].Floor {
			return reqs[i].Floor < reqs[j].Floor
		}
		return reqs[i].Type < reqs[j].Type
	})

	parts := make([]string, 0, len(reqs))
	for _, req := range reqs {
		parts = append(parts, fmt.Sprintf("{floor:%d %s}", req.Floor, req.Type))
	}
	return strings.Join(parts, ", ")
}

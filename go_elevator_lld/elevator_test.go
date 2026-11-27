package main

// elevator_test.go — tests for the elevator simulation.
//
// Why tick-based simulations are naturally testable:
//   - No goroutines, no timers, no external dependencies.
//   - Completely deterministic: the same sequence of Step() calls always
//     produces the same result. No mocking needed.
//   - You can freeze time: call Step() exactly N times and assert the state.
//     You can never do this with real-time systems.
//
// Run all tests:        go test ./...
// Run with race check:  go test -race ./...
// Run one test by name: go test -run TestSingleDestination
//
// Tick-counting rule — critical for writing correct assertions:
//   Every action (arrive, stop, reverse) costs exactly ONE tick.
//   "Arrive at floor N" and "stop at floor N" are two separate ticks.
//   Pattern: traveling N floors takes N ticks. Stopping adds 1 more.
//   Example: floor 0 → floor 4 → stop → Idle = 4 (travel) + 1 (stop) = 5 ticks.

import "testing"

// TestSingleDestination verifies basic movement: one elevator, one destination.
//
// Elevator starts at floor 0, destination at floor 4.
// Tick-by-tick walkthrough:
//   Tick 1: Phase 2 picks direction Up. Phase 5 moves to floor 1.
//   Tick 2: Move to floor 2.
//   Tick 3: Move to floor 3.
//   Tick 4: Move to floor 4.  ← arrived but NOT yet stopped
//   Tick 5: Phase 3 finds DESTINATION at floor 4. Stop. Queue empties → Idle.
//
// After 5 ticks: floor 4, direction Idle.
func TestSingleDestination(t *testing.T) {
	ctrl := NewElevatorController()
	e := ctrl.elevators[0]

	e.AddRequest(NewRequest(4, DESTINATION))

	// 4 ticks to travel from floor 0 to floor 4, plus 1 tick to stop.
	for i := 0; i < 5; i++ {
		ctrl.Step()
	}

	if e.GetCurrentFloor() != 4 {
		t.Errorf("expected floor 4 after 5 ticks, got floor %d", e.GetCurrentFloor())
	}
	if e.GetDirection() != Idle {
		t.Errorf("expected Idle after queue empties, got %s", e.GetDirection())
	}
}

// TestDirectionAwareStop verifies the core direction-awareness of Step().
//
// Scenario: elevator goes Up from floor 0 with:
//   - DESTINATION at floor 8  (serves regardless of direction)
//   - PICKUP_DOWN at floor 5  (must ONLY be served going Down)
//
// The elevator must pass floor 5 going Up WITHOUT stopping for PICKUP_DOWN.
// Stopping there would trap the passenger on an Up-bound car — the exact
// problem the Request.Type field was introduced to prevent.
//
// After reaching floor 8, the elevator reverses to Down and MUST stop at
// floor 5 on the return trip.
func TestDirectionAwareStop(t *testing.T) {
	ctrl := NewElevatorController()
	e := ctrl.elevators[0]

	e.AddRequest(NewRequest(8, DESTINATION))
	e.AddRequest(NewRequest(5, PICKUP_DOWN))

	// Run 9 ticks: enough to travel to floor 8 (8 ticks) and stop there (1 tick).
	// During the up sweep check that PICKUP_DOWN at floor 5 is NOT consumed.
	incorrectlyStoppedAtFive := false
	for i := 0; i < 9; i++ {
		ctrl.Step()
		// At floor 5 going Up: if PICKUP_DOWN has been removed, the elevator
		// stopped for the wrong request type while going the wrong direction.
		if e.GetCurrentFloor() == 5 && e.GetDirection() == Up {
			if _, exists := e.requests[NewRequest(5, PICKUP_DOWN)]; !exists {
				incorrectlyStoppedAtFive = true
			}
		}
	}

	if incorrectlyStoppedAtFive {
		t.Error("elevator consumed PICKUP_DOWN at floor 5 while going Up — " +
			"direction-aware stopping is broken")
	}

	// Run up to 10 more ticks for the elevator to reverse and come back Down.
	// Timeline from tick 10 onward:
	//   Tick 10: no match at floor 8, nothing ahead going Up → reverse to Down.
	//   Tick 11: move to floor 7.
	//   Tick 12: move to floor 6.
	//   Tick 13: move to floor 5.
	//   Tick 14: Phase 3 finds PICKUP_DOWN at floor 5. Stop. Queue empties → Idle.
	//
	// Assertion: at floor 5 with PICKUP_DOWN gone — the request was served.
	// We do NOT require direction == Down here: on the very tick the elevator
	// stops, the direction transitions to Idle (because the queue empties).
	// Checking for direction == Down would miss that tick.
	servedOnReturnTrip := false
	for i := 0; i < 10; i++ {
		ctrl.Step()
		if e.GetCurrentFloor() == 5 {
			if _, exists := e.requests[NewRequest(5, PICKUP_DOWN)]; !exists {
				servedOnReturnTrip = true
				break
			}
		}
	}

	if !servedOnReturnTrip {
		t.Error("elevator did not stop at floor 5 on the Down sweep — " +
			"PICKUP_DOWN was never served on the return trip")
	}
}

// TestDispatchPrefersIdle verifies the three-tier dispatch correctly sends
// a hall call to an Idle elevator over a moving one (when the moving one
// is not committed to the requested floor).
//
// Setup:
//   Elevator 0 — manually placed at floor 9, given DESTINATION at floor 0,
//                then stepped once so it is moving Down.
//   Elevators 1 and 2 — still Idle at floor 0.
//
// Hall call: PICKUP_UP at floor 5.
//
// Tier 1 check: needs direction==Up. Elevator 0 is going Down → skip.
//               No committed Up elevators.
// Tier 2 check: Elevators 1 and 2 are Idle → one of them should be picked.
//
// If the dispatcher ignores Idle status and blindly picks the nearest (Tier 3),
// it would pick elevator 0 (at floor 8 after one step, distance 3 from floor 5)
// over elevators 1 and 2 (at floor 0, distance 5). This test catches that mistake.
func TestDispatchPrefersIdle(t *testing.T) {
	ctrl := NewElevatorController()

	// Place elevator 0 near the top and send it downward.
	// Directly setting the unexported field is valid in a same-package test.
	ctrl.elevators[0].currentFloor = 9
	ctrl.elevators[0].AddRequest(NewRequest(0, DESTINATION))
	ctrl.Step() // elevator 0 picks Down, moves to floor 8

	if ctrl.elevators[0].GetDirection() != Down {
		t.Fatal("test setup error: elevator 0 should be going Down after one tick")
	}
	if ctrl.elevators[1].GetDirection() != Idle {
		t.Fatal("test setup error: elevator 1 should still be Idle")
	}

	// Dispatch PICKUP_UP at floor 5.
	// Elevator 0 is going Down — it fails Tier 1 (wrong direction for PICKUP_UP).
	// Elevators 1 and 2 are Idle — one of them should win at Tier 2.
	ctrl.RequestElevator(5, PICKUP_UP)

	_, e0HasIt := ctrl.elevators[0].requests[NewRequest(5, PICKUP_UP)]
	_, e1HasIt := ctrl.elevators[1].requests[NewRequest(5, PICKUP_UP)]
	_, e2HasIt := ctrl.elevators[2].requests[NewRequest(5, PICKUP_UP)]

	if e0HasIt {
		t.Error("dispatch gave PICKUP_UP to a Down-moving elevator — " +
			"Tier 2 (idle) should win over Tier 3 (nearest regardless of direction)")
	}
	if !e1HasIt && !e2HasIt {
		t.Error("neither idle elevator received the request — Tier 2 dispatch is broken")
	}
}

// TestIdleToMovingTransition verifies that a fresh elevator picks a direction
// on the very first tick after receiving a request.
//
// This tests that IDLE is correctly the "parked" state, not a permanent one.
// The elevator must transition to Up within one Step() call when the request
// is above it.
func TestIdleToMovingTransition(t *testing.T) {
	ctrl := NewElevatorController()
	e := ctrl.elevators[0]

	if e.GetDirection() != Idle {
		t.Fatal("elevator should start in Idle state")
	}

	// Request above current floor → direction must become Up.
	e.AddRequest(NewRequest(5, DESTINATION))
	ctrl.Step()

	// After one tick, Phase 2 of Step() sets direction based on nearest request.
	// Floor 5 is above floor 0, so direction becomes Up.
	// The elevator also moves to floor 1 in Phase 5 of the same tick.
	if e.GetDirection() == Idle {
		t.Error("elevator is still Idle after receiving a request and stepping — " +
			"Phase 2 of Step() is not picking a direction")
	}
	if e.GetDirection() != Up {
		t.Errorf("expected Up direction toward floor 5, got %s", e.GetDirection())
	}
	if e.GetCurrentFloor() != 1 {
		t.Errorf("expected floor 1 after one tick, got floor %d", e.GetCurrentFloor())
	}
}

// TestMovementScenarios is a table-driven test covering multiple movement scenarios.
//
// Table-driven tests are the standard Go pattern for testing multiple related cases.
// Define all cases as a struct slice, loop with t.Run(), and each case becomes a
// named sub-test. When a case fails, the output names it precisely:
//
//	TestMovementScenarios/two_destinations_sweeps_up_serving_both
//
// The tc := tc capture (line inside the loop) is required before Go 1.22:
// the loop variable is reused on each iteration, so without capturing it,
// all t.Run closures would reference the same tc — holding the last value.
//
// Tick-counting for each case:
//   single destination above:  3 floors up + 1 stop = 4 ticks
//   single destination below:  3 floors down + 1 stop = 4 ticks
//   two destinations (4 and 7): 4 up + 1 stop + 3 up + 1 stop = 9 ticks
//   hall call pickup (floor 6): 6 floors up + 1 stop = 7 ticks
func TestMovementScenarios(t *testing.T) {
	type testCase struct {
		name          string
		startFloor    int
		requests      []Request
		ticks         int
		expectedFloor int
		expectedDir   Direction
	}

	cases := []testCase{
		{
			name:          "single destination above",
			startFloor:    0,
			requests:      []Request{{Floor: 3, Type: DESTINATION}},
			ticks:         4, // 3 floors travel + 1 stop
			expectedFloor: 3,
			expectedDir:   Idle,
		},
		{
			// Elevator starts ABOVE the destination — must go Down.
			name:          "single destination below",
			startFloor:    5,
			requests:      []Request{{Floor: 2, Type: DESTINATION}},
			ticks:         4, // 3 floors travel + 1 stop
			expectedFloor: 2,
			expectedDir:   Idle,
		},
		{
			// LOOK algorithm: sweeps Up, stops at floor 4, continues to floor 7.
			// Floor 4 is served first (nearer from floor 0), then floor 7.
			// Tick trace: move×4, stop at 4, move×3, stop at 7. Total: 9.
			name:       "two destinations sweeps up serving both",
			startFloor: 0,
			requests: []Request{
				{Floor: 4, Type: DESTINATION},
				{Floor: 7, Type: DESTINATION},
			},
			ticks:         9, // 4 up + 1 stop + 3 up + 1 stop
			expectedFloor: 7,
			expectedDir:   Idle,
		},
		{
			// Hall call: the elevator must stop for PICKUP_UP going Up.
			name:          "hall call pickup",
			startFloor:    0,
			requests:      []Request{{Floor: 6, Type: PICKUP_UP}},
			ticks:         7, // 6 floors travel + 1 stop
			expectedFloor: 6,
			expectedDir:   Idle,
		},
	}

	for _, tc := range cases {
		tc := tc // capture range variable for closure correctness (pre-Go 1.22)
		t.Run(tc.name, func(t *testing.T) {
			ctrl := NewElevatorController()
			e := ctrl.elevators[0]

			// Directly set the starting floor. Test files in the same package
			// (package main) have access to unexported fields — this is intentional
			// and avoids the complexity of adding a test-only constructor.
			e.currentFloor = tc.startFloor

			for _, req := range tc.requests {
				e.AddRequest(req)
			}

			for i := 0; i < tc.ticks; i++ {
				ctrl.Step()
			}

			if e.GetCurrentFloor() != tc.expectedFloor {
				t.Errorf("after %d ticks from floor %d: expected floor %d, got %d",
					tc.ticks, tc.startFloor, tc.expectedFloor, e.GetCurrentFloor())
			}
			if e.GetDirection() != tc.expectedDir {
				t.Errorf("expected direction %s, got %s",
					tc.expectedDir, e.GetDirection())
			}
		})
	}
}

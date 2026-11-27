package main

// ElevatorController is the Facade: the single entry point for all external code.
//
// The Facade pattern provides a simplified interface over a complex subsystem.
// External callers interact with exactly two public methods:
//   - RequestElevator() — submit a hall call
//   - Step()            — advance the simulation one tick
//
// They never construct an Elevator directly, never call elevator.Step() themselves,
// and never read elevator internals. This means you can change how elevators work
// internally — new movement algorithm, different storage format — without touching
// any calling code. The controller is the stable surface; elevators are the internals.
//
// The controller itself is stateless beyond the elevator list. It does not buffer
// pending requests. When a hall call arrives, it picks the best elevator immediately
// and adds the request to that elevator's queue (immediate dispatch). This simplicity
// has a tradeoff: a smarter system could wait to see whether a better elevator
// becomes available in the next tick (deferred dispatch). For an interview, immediate
// dispatch is the right default — it is simple, correct, and easy to explain.
type ElevatorController struct {
	elevators []*Elevator
}

// NewElevatorController constructs the system with three elevators, all at floor 0.
//
// Three is a hardcoded constant here. Chapter 9 of the guide shows how to make
// this configurable via a parameter — it is a straightforward mechanical change
// once the core design is working.
func NewElevatorController() *ElevatorController {
	return &ElevatorController{
		elevators: []*Elevator{
			NewElevator(),
			NewElevator(),
			NewElevator(),
		},
	}
}

// RequestElevator handles a hall call from any floor.
//
// A hall call is pressed on the panel outside the elevator (the "hall panel").
// The caller says: "I am on floor X and I want to go UP" (or DOWN).
// The controller picks the best elevator and adds the request to its queue.
//
// Why does this reject DESTINATION type?
// DESTINATION requests come from inside the elevator — a passenger already aboard
// pressing a floor button. They reach the elevator through a different path
// (PressDestination below). The hall panel only knows about going UP or DOWN;
// it has no concept of where the passenger ultimately wants to go.
//
// Returns true  → request successfully queued on an elevator
// Returns false → floor out of range, type is DESTINATION, or no elevator available
func (c *ElevatorController) RequestElevator(floor int, requestType RequestType) bool {
	if floor < 0 || floor > 9 {
		return false
	}
	if requestType == DESTINATION {
		// Destinations must be added via PressDestination, not via hall calls.
		return false
	}

	request := NewRequest(floor, requestType)
	best := c.selectBestElevator(request)
	if best != nil {
		return best.AddRequest(request)
	}
	return false
}

// PressDestination simulates a passenger inside elevator [index] pressing
// a floor button. Destination requests have no direction — the elevator stops
// at the destination floor regardless of which way it is currently sweeping.
//
// In a real system, this would be called automatically when a passenger
// boards and presses a button on the in-car panel. In this simulation,
// the demo calls it manually to set up interesting scenarios.
//
// elevatorIndex is 0-based (elevator 0, 1, or 2).
func (c *ElevatorController) PressDestination(elevatorIndex int, floor int) bool {
	if elevatorIndex < 0 || elevatorIndex >= len(c.elevators) {
		return false
	}
	return c.elevators[elevatorIndex].AddRequest(NewRequest(floor, DESTINATION))
}

// Step advances every elevator by one tick of the simulation.
//
// This is the simulation clock. Each call represents one unit of time passing:
// every elevator moves one floor, stops at a floor, or reverses direction.
//
// Elevators advance in slice order (0, 1, 2). For a deterministic simulation
// this is fine — the order is consistent across every run.
//
// Notice how simple this is: the controller does not know HOW elevators move.
// It just tells each one "your turn." All movement logic lives in Elevator.Step().
// That is the payoff of the Single Responsibility Principle.
func (c *ElevatorController) Step() {
	for _, e := range c.elevators {
		e.Step()
	}
}

// ─── Dispatch Algorithm ───────────────────────────────────────────────────────
//
// selectBestElevator implements a three-tier priority cascade.
// The tiers are ordered from "best experience" to "last resort":
//
//   Tier 1 — Committed elevator:
//     An elevator already traveling in the right direction AND positioned
//     to reach the requested floor before it reverses. Adding one more stop
//     to its existing sweep is nearly free — it is passing through anyway.
//
//   Tier 2 — Idle elevator:
//     No passengers, no current direction. It was going to move for someone
//     eventually. Pick the closest one.
//
//   Tier 3 — Any nearest elevator (fallback):
//     Every elevator is busy. Accept some inefficiency and pick the closest
//     one regardless of direction. The elevator will add the stop to its queue
//     and serve it on the appropriate sweep.
//
// This cascade is the Strategy pattern in action: the three strategies are
// independent and interchangeable. You could add a fourth tier or reorder them
// without touching any other part of the system.
func (c *ElevatorController) selectBestElevator(request Request) *Elevator {
	// Tier 1: prefer elevators already committed to this floor
	if best := c.findCommittedToFloor(request); best != nil {
		return best
	}
	// Tier 2: prefer idle elevators (no competing passengers)
	if best := c.findNearestIdle(request.Floor); best != nil {
		return best
	}
	// Tier 3: fallback — nearest elevator regardless of state
	return c.findNearest(request.Floor)
}

// findCommittedToFloor finds an elevator that is already sweeping toward the
// requested floor in the right direction AND whose existing stops will actually
// carry it to or past that floor before it reverses.
//
// Three conditions must ALL be true for an elevator to qualify:
//  1. Direction matches the request type (Up for PICKUP_UP, Down for PICKUP_DOWN)
//  2. The elevator is on the correct side of the requested floor
//     (not already past it in the direction it's traveling)
//  3. The elevator's existing queue has stops at or beyond the requested floor
//     (hasRequestsAtOrBeyond — see elevator.go for the full explanation)
//
// Condition 3 is the subtle one. Without it, we could dispatch to an elevator
// that looks committed (going Up, below the requested floor) but will actually
// reverse before reaching it because its only remaining stop is close by.
func (c *ElevatorController) findCommittedToFloor(request Request) *Elevator {
	floor := request.Floor

	// Determine which direction we need: Up for PICKUP_UP, Down for PICKUP_DOWN.
	// Note: we do not use DESTINATION here — destinations are added directly to
	// elevators, they never go through the hall-call dispatch path.
	direction := Up
	if request.Type != PICKUP_UP {
		direction = Down
	}

	var nearest *Elevator
	minDistance := int(^uint(0) >> 1) // MaxInt

	for _, e := range c.elevators {
		// Condition 1: elevator must be traveling in the right direction.
		if e.GetDirection() != direction {
			continue
		}

		// Condition 2: elevator must be on the correct side of the requested floor.
		// An Up elevator that has already passed the requested floor cannot serve it
		// on this sweep — it will not reverse back. Skip it.
		if (direction == Up && e.GetCurrentFloor() > floor) ||
			(direction == Down && e.GetCurrentFloor() < floor) {
			continue
		}

		// Condition 3: the elevator's existing queue must extend to or past the
		// requested floor. An elevator with only one stop at floor 4 going Up
		// does NOT commit to floor 7 — it will reverse at 4 and leave floor 7 waiting.
		if !e.hasRequestsAtOrBeyond(floor, direction) {
			continue
		}

		distance := abs(e.GetCurrentFloor() - floor)
		if distance < minDistance {
			minDistance = distance
			nearest = e
		}
	}
	return nearest // nil if no elevator qualifies
}

// findNearestIdle finds the closest elevator that is currently Idle.
// Idle elevators are the second-best choice: they have no competing passengers,
// so dispatching to one does not delay anyone already aboard.
func (c *ElevatorController) findNearestIdle(floor int) *Elevator {
	var nearest *Elevator
	minDistance := int(^uint(0) >> 1)

	for _, e := range c.elevators {
		if e.GetDirection() != Idle {
			continue
		}
		distance := abs(e.GetCurrentFloor() - floor)
		if distance < minDistance {
			minDistance = distance
			nearest = e
		}
	}
	return nearest // nil if no elevator is Idle
}

// findNearest finds the closest elevator regardless of direction or idle status.
// This is the last-resort fallback: every elevator has passengers, so we just
// pick the one that will arrive soonest (approximated by current distance).
//
// Starts from elevators[0] to guarantee a non-nil return — there is always at
// least one elevator in the system.
func (c *ElevatorController) findNearest(floor int) *Elevator {
	nearest := c.elevators[0]
	minDistance := abs(c.elevators[0].GetCurrentFloor() - floor)

	for _, e := range c.elevators {
		distance := abs(e.GetCurrentFloor() - floor)
		if distance < minDistance {
			minDistance = distance
			nearest = e
		}
	}
	return nearest
}

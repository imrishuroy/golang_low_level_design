// Package main implements a tick-based elevator control simulation.
//
// The simulation advances time in discrete steps — each call to
// ElevatorController.Step() represents one unit of time (one floor of movement).
// This makes the system deterministic and easy to test: no goroutines, no timers,
// no external dependencies. The same sequence of calls always produces the same result.
//
// System overview:
//
//	ElevatorController  — the single public entry point (Facade pattern).
//	                      Dispatches hall calls and advances the clock.
//	Elevator            — one car in the building. Knows how to move, stop, and reverse.
//	Request             — a Value Object: (floor, type) pair that tells the elevator
//	                      exactly why it should stop at a given floor.
package main

// RequestType describes the reason an elevator must stop at a floor.
//
// Why does this exist instead of just storing a floor number?
//
// Consider an elevator going UP that arrives at floor 6. Without a type,
// it cannot tell whether the person waiting there wants to go UP or DOWN.
// If it stops and the person wanted to go DOWN, they board a car heading
// the wrong direction — a bad passenger experience.
//
// With RequestType, the elevator applies direction-aware stopping:
//   - Going UP  → stop only for PICKUP_UP  and DESTINATION at this floor
//   - Going DOWN → stop only for PICKUP_DOWN and DESTINATION at this floor
//
// A PICKUP_DOWN request at floor 6 stays in the queue while the elevator
// sweeps upward. The elevator passes floor 6 without opening doors for
// that request, then serves it on the return downward trip.
type RequestType int

const (
	// PICKUP_UP is a hall call from a passenger who wants to travel upward.
	// The elevator only stops for this request while its direction is UP.
	PICKUP_UP RequestType = iota // 0

	// PICKUP_DOWN is a hall call from a passenger who wants to travel downward.
	// The elevator only stops for this request while its direction is DOWN.
	PICKUP_DOWN // 1

	// DESTINATION is a button press from inside the elevator.
	// The passenger is already aboard and heading somewhere specific.
	// No direction constraint — the elevator stops regardless of its sweep direction.
	DESTINATION // 2
)

// String makes RequestType print as a human-readable name.
// Without this, fmt.Printf("%v", PICKUP_UP) would print "0".
// Any type that implements String() string satisfies fmt.Stringer,
// and fmt functions call it automatically.
func (r RequestType) String() string {
	switch r {
	case PICKUP_UP:
		return "PickupUp"
	case PICKUP_DOWN:
		return "PickupDown"
	case DESTINATION:
		return "Destination"
	default:
		return "Unknown"
	}
}

// Request is a Value Object: a small, immutable struct defined entirely
// by its field values. Two Requests with the same Floor and Type are
// interchangeable — there is no meaningful difference between them.
//
// Why is this a struct and not just an int?
// See the RequestType comment above. The floor alone is not enough context
// for the elevator to decide whether to stop.
//
// Why can this be used as a map key?
// In Go, a struct is usable as a map key when ALL its fields are comparable.
// Comparable types include int, string, bool, and structs whose fields are all
// comparable. Both fields here are int underneath (Floor is int, Type is
// type RequestType int), so Request is comparable automatically.
//
// This gives us set semantics for free:
//
//	requests := make(map[Request]struct{})
//	requests[Request{Floor: 5, Type: PICKUP_UP}] = struct{}{}
//	// adding the same key again is a no-op — exactly what a set needs
//
// In Java you would override equals() + hashCode(). In Python __eq__ + __hash__.
// Go gives you this for free when all fields are comparable.
type Request struct {
	Floor int
	Type  RequestType
}

// NewRequest is the constructor for Request.
//
// Go has no constructor syntax. The convention is a function named
// NewTypeName() that returns a properly initialized value. For a Value Object
// like Request, we return a value (not a pointer) because it is small,
// immutable in practice, and should be copied freely — there is no benefit
// to sharing a Request by pointer.
func NewRequest(floor int, requestType RequestType) Request {
	return Request{
		Floor: floor,
		Type:  requestType,
	}
}

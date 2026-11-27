package main

// CompartmentStatus models the physical/operational state of a Compartment.
//
// The article this project is based on starts with a simple `occupied bool`
// on Compartment, then asks: "what about a compartment whose door is
// broken?". A bool can only ever say yes/no, so it can't represent a third
// state. We go straight to the three-state enum version so the same field
// that tracks occupancy can also take a compartment out of the allocation
// pool for maintenance, without adding a second flag that could contradict
// the first (e.g. "occupied=false" but "outOfService=true" -- which one
// wins?).
type CompartmentStatus int

const (
	// Available means a package can be deposited here right now.
	Available CompartmentStatus = iota
	// Occupied means a package (or an in-progress reservation, see
	// Locker.ReserveCompartment) currently has this compartment.
	Occupied
	// OutOfService means staff pulled this compartment out of rotation,
	// e.g. a broken lock. It is never handed out, even if nothing is
	// physically inside it.
	OutOfService
)

func (s CompartmentStatus) String() string {
	switch s {
	case Available:
		return "Available"
	case Occupied:
		return "Occupied"
	case OutOfService:
		return "OutOfService"
	default:
		return "Unknown"
	}
}

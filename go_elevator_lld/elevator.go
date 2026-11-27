package main

// Direction represents the three states an elevator can be in.
//
// This is the State pattern in practice: the same Step() call produces
// completely different behavior depending on which Direction value the
// elevator currently holds.
//
// We use string constants instead of iota integers here so that
// Direction values print human-readably without needing a String() method.
// Both approaches are valid; strings cost slightly more memory but
// make debug output and test failures easier to read.
type Direction string

const (
	// Up means the elevator is sweeping toward higher floor numbers.
	// It stops only for PICKUP_UP and DESTINATION requests at each floor.
	Up Direction = "UP"

	// Down means the elevator is sweeping toward lower floor numbers.
	// It stops only for PICKUP_DOWN and DESTINATION requests at each floor.
	Down Direction = "DOWN"

	// Idle means the elevator is stationary with nothing to do.
	// It stays Idle until a new request arrives, then picks a direction
	// toward the nearest request and starts moving.
	//
	// Why is Idle necessary? Without it, an elevator with an empty queue
	// has no defined direction. It would fall through to the movement logic
	// and drift forever. Idle is the explicit representation of "not moving."
	Idle Direction = "IDLE"
)

// Elevator represents one car in the building.
//
// It is the only actor responsible for its own movement. It does not know
// how many other elevators exist, who dispatched the request, or what the
// building's total floor count is. Its single responsibility: given a queue
// of requests, figure out how to move one floor at a time.
//
// This separation — elevator handles movement, controller handles dispatch —
// is the Single Responsibility Principle. Each type has one reason to change:
// the elevator changes when the movement algorithm improves; the controller
// changes when the dispatch algorithm improves.
type Elevator struct {
	currentFloor int

	// direction is the elevator's current state in the State machine.
	// It drives the entire behavior of Step(). Same method, three outcomes.
	direction Direction

	// requests is a set of (floor, type) pairs the elevator must stop for.
	//
	// Why a map and not a slice?
	//   - O(1) lookup: "does a request for this floor+type exist?" is instant
	//   - Automatic deduplication: adding the same Request twice is a no-op
	//     because map keys must be unique. No manual duplicate-checking needed.
	//
	// Why map[Request]struct{} and not map[Request]bool?
	//   - struct{} is a zero-byte type. It communicates clearly that only
	//     membership matters — there is no meaningful "false" state for a set.
	//   - map[Request]bool works too, but carries false precision.
	requests map[Request]struct{}
}

// NewElevator constructs an Elevator at the ground floor, in Idle state,
// with an empty request queue.
//
// Why return *Elevator (pointer) instead of Elevator (value)?
// Elevator is a mutable actor. All callers must share the same instance —
// the controller holds a slice of pointers so that when it calls AddRequest
// or Step, the changes persist on the real object, not a copy.
//
// If we returned a value, Go would copy the struct into the slice and the
// original would be discarded. The controller would hold a copy that shares
// no state with anything else.
func NewElevator() *Elevator {
	return &Elevator{
		currentFloor: 0,
		direction:    Idle,
		// make() is required for maps — a nil map panics on write.
		requests: make(map[Request]struct{}),
	}
}

// AddRequest enqueues a stop for this elevator.
//
// It is intentionally simple: validate the floor, check for duplicates,
// add to the set. The elevator does not immediately change direction when
// a request arrives — direction is updated at the start of the next Step().
// This keeps the API clean and avoids partial-state surprises.
//
// Returns true  → request accepted (or already at this floor, so served immediately)
// Returns false → floor out of range, or request already queued (idempotent rejection)
func (e *Elevator) AddRequest(request Request) bool {
	// Boundary validation: floors outside [0, 9] are impossible in this building.
	// Reject at the edge so invalid input never reaches the movement algorithm.
	if request.Floor < 0 || request.Floor > 9 {
		return false
	}

	// If the elevator is already at the requested floor, the request is
	// immediately satisfied — no need to queue it. Return true to signal
	// "will be fulfilled" (it already is).
	if request.Floor == e.currentFloor {
		return true
	}

	// Duplicate check: if this (floor, type) pair is already in the set,
	// adding it again would do nothing. Return false to let the caller know
	// the request was not newly accepted (already pending).
	if _, exists := e.requests[request]; exists {
		return false
	}

	e.requests[request] = struct{}{}
	return true
}

// Step advances the elevator by one tick of the simulation.
//
// This is the heart of the LOOK algorithm. The elevator sweeps in one direction,
// picking up all matching requests along the way, then reverses when nothing
// remains ahead. Think of it like a broom: all the way in one direction, then
// all the way back.
//
// Entry conditions: requests may be empty or non-empty; direction is Idle, Up, or Down.
//
// Exit guarantee: exactly ONE action was taken this tick. The elevator never
// both stops at a floor AND moves in the same tick. It never both reverses AND
// moves in the same tick. Each action costs one full tick. Early returns enforce this.
//
// Why one action per tick? It models real elevator behavior: when the doors open
// at a floor (one tick), the car does not simultaneously travel to the next floor.
func (e *Elevator) Step() {
	// ── Phase 1: Nothing to do ──────────────────────────────────────────────
	// If the queue is empty, the elevator has no purpose moving. Go Idle and
	// return immediately. Without this guard, an empty-queue elevator would fall
	// through to Phase 2 and crash trying to find a "nearest" request in an
	// empty map.
	if len(e.requests) == 0 {
		e.direction = Idle
		return
	}

	// ── Phase 2: Choose a direction when Idle ───────────────────────────────
	// A new request just arrived (queue was empty last tick, now it is not).
	// Pick a direction toward the nearest request. After this block, direction
	// is guaranteed to be Up or Down — Phase 3 can safely check for stops.
	//
	// Tiebreaker: if two requests are equidistant, choose the lower floor.
	// This MUST be deterministic. Go map iteration is deliberately randomized,
	// so without an explicit tiebreaker, two runs with the same state could
	// pick different directions — making bugs unreproducible and tests flaky.
	if e.direction == Idle {
		nextFloor := e.nearestRequestFloor()
		if nextFloor > e.currentFloor {
			e.direction = Up
		} else {
			e.direction = Down
		}
	}

	// ── Phase 3: Stop at the current floor if a matching request exists ─────
	// Direction-aware stopping is the core insight of this design.
	//
	// STOPPING is direction-sensitive:
	//   Going Up   → stop for PICKUP_UP and DESTINATION at this floor
	//   Going Down → stop for PICKUP_DOWN and DESTINATION at this floor
	//
	// A PICKUP_DOWN at the current floor while going Up is intentionally
	// ignored here. It stays in the queue. The elevator passes without
	// opening doors for that request and serves it on the return downward trip.
	// This is what the direction indicator on a real elevator signals:
	// "I'm going UP — only board if you're also going up."
	//
	// TRAVELING is NOT direction-sensitive (see hasRequestsAhead):
	// The elevator moves toward ALL requests regardless of type, because it
	// needs to reach PICKUP_DOWN requests too — just on the return trip.
	pickupType := PICKUP_UP
	if e.direction == Down {
		pickupType = PICKUP_DOWN
	}
	pickupReq := NewRequest(e.currentFloor, pickupType)
	destReq := NewRequest(e.currentFloor, DESTINATION)

	_, hasPickup := e.requests[pickupReq]
	_, hasDest := e.requests[destReq]

	if hasPickup || hasDest {
		// Serve both the directional pickup and any destination at this floor
		// in a single stop. A passenger boarding (pickup) and one already aboard
		// pressing this floor (destination) are both served simultaneously.
		delete(e.requests, pickupReq)
		delete(e.requests, destReq)

		// If the queue is now empty, go Idle immediately rather than waiting
		// for the next tick. Avoids a wasted tick with a non-Idle direction
		// but nothing to do.
		if len(e.requests) == 0 {
			e.direction = Idle
		}

		// Early return: do NOT move on the same tick we stop.
		// One action per tick — this tick's action was "stop at floor."
		return
	}

	// ── Phase 4: Reverse if nothing ahead ───────────────────────────────────
	// hasRequestsAhead checks whether ANY request (of any type) lies beyond
	// the current floor in the current direction. If none exist, the elevator
	// has served everything in this sweep and must turn around.
	//
	// Why check any type, not just matching types?
	// The elevator must travel toward PICKUP_DOWN requests even when going Up,
	// because those requests are still in the queue and need to be served on
	// the return trip. If we only checked PICKUP_UP requests, the elevator
	// would reverse too early and never reach a PICKUP_DOWN above it.
	//
	// After reversing, return immediately. The next tick will re-enter Phase 3
	// and check for stops at the current floor in the new direction. This
	// prevents the elevator from missing a stop at the exact reversal point.
	if !e.hasRequestsAhead(e.direction) {
		e.toggleDirection()
		return // one action: reverse. Movement happens next tick.
	}

	// ── Phase 5: Move one floor ─────────────────────────────────────────────
	// We have not stopped and have not reversed. There are requests ahead.
	// Advance one floor in the current direction.
	// One floor per tick models real elevator speed constraints.
	if e.direction == Up {
		e.currentFloor++
	} else if e.direction == Down {
		e.currentFloor--
	}
}

// hasRequestsAhead reports whether any request (of any type) lies beyond
// the current floor in the given direction.
//
// Critically, this is TYPE-AGNOSTIC. It returns true for PICKUP_DOWN requests
// above the current floor even when the elevator is going Up — because the
// elevator must travel to those floors to eventually serve them going Down.
//
// Contrast with the stopping logic in Step(), which IS type-aware:
//   - Travel toward all requests (hasRequestsAhead is type-agnostic)
//   - Stop only for direction-matching requests (Step Phase 3 is type-aware)
func (e *Elevator) hasRequestsAhead(dir Direction) bool {
	for req := range e.requests {
		if dir == Up && req.Floor > e.currentFloor {
			return true
		}
		if dir == Down && req.Floor < e.currentFloor {
			return true
		}
	}
	return false
}

// hasRequestsAtOrBeyond checks whether this elevator's EXISTING queue has
// stops it will actually SERVE (not just travel through) at or past the
// given floor in the given direction.
//
// Used by the dispatcher to avoid treating an elevator as "committed" when
// its existing queue will cause it to reverse BEFORE reaching the requested floor.
//
// Example of the bug this prevents:
//   Elevator at floor 3, going Up, single stop: Request{Floor:4, PICKUP_UP}.
//   Hall call arrives at floor 7 for PICKUP_UP.
//   Without this check: elevator looks "committed" (going Up, below floor 7).
//   But it will stop at floor 4, have nothing above, and REVERSE before floor 7.
//   The floor 7 passenger waits a very long time.
//   With this check: hasRequestsAtOrBeyond(7, Up) → false (only stop is at 4).
//   The dispatcher skips this elevator and picks a better one.
//
// Why check only PICKUP_UP and DESTINATION for dir==Up (not PICKUP_DOWN)?
// A PICKUP_DOWN at floor 9 does NOT mean the elevator will stop at floor 7
// going Up — it means the elevator travels to floor 9 but only stops there
// going Down. So PICKUP_DOWN above does not "commit" the elevator to serving
// a PICKUP_UP at a lower floor on the upward sweep.
func (e *Elevator) hasRequestsAtOrBeyond(floor int, dir Direction) bool {
	for req := range e.requests {
		if dir == Up && req.Floor >= floor {
			// only PICKUP_UP and DESTINATION are served while going Up
			if req.Type == PICKUP_UP || req.Type == DESTINATION {
				return true
			}
		}
		if dir == Down && req.Floor <= floor {
			// only PICKUP_DOWN and DESTINATION are served while going Down
			if req.Type == PICKUP_DOWN || req.Type == DESTINATION {
				return true
			}
		}
	}
	return false
}

// toggleDirection flips between Up and Down.
// Called when the elevator has nothing ahead and needs to reverse.
// Has no effect when direction is Idle (Idle elevators pick direction in Phase 2).
func (e *Elevator) toggleDirection() {
	if e.direction == Up {
		e.direction = Down
	} else if e.direction == Down {
		e.direction = Up
	}
}

// nearestRequestFloor returns the floor of the request closest to currentFloor.
//
// Tiebreaker rule: when two requests are equidistant, choose the lower floor.
// This MUST be explicit and consistent because Go map iteration is randomized.
// Relying on map order for tiebreaking would make behavior differ between runs,
// producing unreproducible bugs and flaky tests.
//
// The lower-floor tiebreaker gives the elevator a predictable bias: when
// equidistant from two options, prefer serving the lower floor first.
func (e *Elevator) nearestRequestFloor() int {
	var nearest *Request
	// int(^uint(0) >> 1) is the idiomatic Go way to express MaxInt without
	// importing the math package. ^uint(0) is all bits set (max uint).
	// Right-shifting by 1 clears the sign bit, giving max positive signed int.
	minDistance := int(^uint(0) >> 1)

	for req := range e.requests {
		r := req // capture loop variable before taking its address
		distance := abs(r.Floor - e.currentFloor)
		if distance < minDistance ||
			(distance == minDistance && (nearest == nil || r.Floor < nearest.Floor)) {
			minDistance = distance
			nearest = &r
		}
	}

	if nearest != nil {
		return nearest.Floor
	}
	return 0
}

// GetCurrentFloor exposes the elevator's position to the controller.
// The controller uses this to calculate distances during dispatch.
// Exported so the controller can read it without accessing the field directly
// (respecting encapsulation even within the same package).
func (e *Elevator) GetCurrentFloor() int {
	return e.currentFloor
}

// GetDirection exposes the elevator's current state to the controller.
// The controller uses this to find idle elevators and direction-matched ones.
func (e *Elevator) GetDirection() Direction {
	return e.direction
}

// abs returns the absolute value of an integer.
// Defined here rather than importing math to keep the dependency footprint minimal.
func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

# Elevator - Whiteboard Session

This document shows exactly what lands on the board during a 45-minute LLD interview.
No running code. No Go syntax. Pure whiteboard marks - boxes, arrows, pseudocode - plus
the one or two sentences to say out loud at each step.

Use `ELEVATOR_LLD_GUIDE.md` for the full explanation of *why* each decision was made.
Use this doc to practice the *what* and *how fast*.

---

## Step 1 - Requirements (~5 min)

Write these verbatim. Mark out-of-scope explicitly - it signals discipline.

```
Clarifying questions first:
  - How many elevators and floors? (Scale determines algorithm complexity)
  - Simple up/down hall buttons or destination panel?
  - Can passengers press multiple floors inside?
  - Simulation (Step() controls time) or real hardware interface?
  - Handle capacity, doors, emergency stops?

Requirements (after clarifying):
1. 3 elevators, 10 floors (0–9). Fixed for now.
2. Hall calls from any floor: UP or DOWN button.
3. System dispatches the best elevator intelligently.
4. Hall calls carry direction (UP or DOWN).
5. Destination presses (inside elevator) have no direction.
6. Invalid floors (out of range) are rejected; return false.
7. Requests for the floor already occupied are immediately satisfied.
8. Simulation advances one tick at a time via Step().

Out of scope:
- Door mechanics (requires nested state machine - 30 min extra for no algorithmic insight)
- Passenger capacity / weight limits
- Emergency stops / fault detection
- Configurable floors / elevator count (mention as extension)
- Dynamic re-routing once dispatched
```

**Say:** "My design signal: the elevator has completely different behavior depending on
whether it's idle, going up, or going down. That's the State Pattern. The dispatch
algorithm should be swappable without touching the elevator - that's the Strategy Pattern.
And this is a simulation: I control time with Step(), not real timers."

---

## Step 2 - Entities (~3 min)

Scan requirements for meaningful nouns. Apply the filter test.

```
Filter test:
  Does it own changing state or enforce a rule? → class
  Is it just data attached to something else?   → field on that class

Nouns:
  controller   → class  (ElevatorController - Facade, dispatch, clock)
  elevator     → class  (Elevator - movement algorithm, state machine)
  request      → class  (Request - Value Object: floor + type)
  floor        → NOT a class (a plain int - no behavior, no changing state)
  hall call    → subtype of request (PICKUP_UP or PICKUP_DOWN)
  destination  → subtype of request (DESTINATION - pressed inside)
  direction    → NOT a class (Direction enum: Idle/Up/Down)

Enums:
  Direction    → {Idle, Up, Down}
  RequestType  → {PICKUP_UP, PICKUP_DOWN, DESTINATION}
```

**Key insight - Request earns its own struct:**
"Floor alone is not enough context. An elevator going UP at floor 6 doesn't know
whether to stop unless it knows whether the waiting passenger wants to go UP or DOWN.
Request bundles floor + type together, enabling direction-aware stopping."

**Key insight - Floor stays an int:**
"Floor doesn't have behavior. It doesn't maintain state. It's a position on a scale.
Promoting it to a Floor type adds zero capability and 100% boilerplate."

**Key insight - Request is a Value Object (comparable map key):**
"Request has two int fields - both comparable. In Go, that makes it usable as a map
key automatically. I get a set of requests with no extra code, and duplicate requests
are silently ignored - exactly what I want."

---

## Step 3 - Relationships (~3 min)

```
┌──────────────────────────────────────────┐
│          ElevatorController  (Facade)     │
│  elevators → []*Elevator                 │
└──────────────────┬───────────────────────┘
                   │ has-many
                   ▼
            ┌────────────┐
            │  Elevator  │  × 3
            │            │
            │ currentFloor → int         │
            │ direction    → Direction   │
            │ requests     → set<Request>│
            └────────────┘
                   │ holds-many
                   ▼
            ┌────────────┐
            │  Request   │  (Value Object)
            │ Floor int  │
            │ Type  enum │
            └────────────┘

Extension (not in current code - describe verbally):
  ElevatorController ──could use──► «interface» DispatchStrategy
                                     SelectElevator(elevators, req) → Elevator
  Currently: dispatch is 3 private methods on ElevatorController (not a pluggable interface)
```

### State Machine (Elevator.direction)

```
  ┌────────┐  Step() called,       ┌────┐
  │  Idle  │  queue non-empty,     │ Up │
  │        │  nearest is above    ►└──┬─┘   hasRequestsAhead=false → toggleDirection
  │        │                          │               │
  │        │  Step() called,          │               ▼
  │        │  nearest is below ──────►┌──┐  ◄── toggleDirection ──► Up
  └────────┘                          │Down│
       ▲                              └──┬─┘
       └────── queue empties ────────────┘  (Phase 1 or after stop)
```

Note: direction is chosen in Phase 2 of Step(), not when AddRequest is called.
AddRequest never changes direction - it only enqueues the request.

**Say:** "Three states, not two booleans. `Idle` is not optional - without it, an elevator
with an empty queue has no defined direction and drifts forever. Direction is picked on the
next Step() call, not at insertion time."

---

## Step 4 - Class Outlines (~10 min)

Write State + Behavior for each class. Use plain notation.

```
┌──────────────────────────────────────────────────────────┐
│ ElevatorController  (Facade - single public entry point) │
│ ──────────────────────────────────────────────────────── │
│ State:                                                   │
│   elevators → []*Elevator  (3 instances)                 │
│ ──────────────────────────────────────────────────────── │
│ Behavior:                                                │
│   NewElevatorController() → *Controller                  │
│   RequestElevator(floor, type) → bool   ← hall call in  │
│   PressDestination(elevatorIdx, floor) → bool ← inside  │
│   Step()                                ← advance clock  │
│   selectBestElevator(req) → Elevator    ← 3-tier dispatch│
│   findCommittedToFloor(req) → Elevator  ← tier 1        │
│   findNearestIdle(floor) → Elevator     ← tier 2        │
│   findNearest(floor) → Elevator         ← tier 3        │
└──────────────────────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────┐
│ Elevator  (State Pattern - direction drives Step() behavior)│
│ ──────────────────────────────────────────────────────── │
│ State:                                                   │
│   currentFloor → int                                     │
│   direction    → Direction  {Idle | Up | Down}           │
│   requests     → map[Request]struct{}  ← set, O(1) dedup │
│ ──────────────────────────────────────────────────────── │
│ Behavior:                                                │
│   NewElevator() → *Elevator                              │
│   AddRequest(req) → bool                                 │
│   Step()                           ← 5-phase LOOK algo   │
│   hasRequestsAhead(dir) → bool     ← type-agnostic      │
│   hasRequestsAtOrBeyond(floor, dir) → bool  ← tier-1 check│
│   nearestRequestFloor() → int      ← with deterministic tiebreaker│
│   GetCurrentFloor() → int                                │
│   GetDirection() → Direction                             │
└──────────────────────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────┐
│ Request  (Value Object - no behavior)                    │
│ ──────────────────────────────────────────────────────── │
│ State:                                                   │
│   Floor → int                                            │
│   Type  → RequestType  {PICKUP_UP | PICKUP_DOWN | DESTINATION}│
│ ──────────────────────────────────────────────────────── │
│ Behavior: none - pure data. Identity = field values.     │
│   NewRequest(floor, type) → Request  (factory/constructor)│
└──────────────────────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────┐
│ DispatchStrategy  (aspirational - not in current code)   │
│ Dispatch is currently 3 private methods on Controller.   │
│ ──────────────────────────────────────────────────────── │
│ To make it pluggable, extract to interface:              │
│   SelectElevator(elevators, req) → *Elevator             │
│ ──────────────────────────────────────────────────────── │
│ Possible implementations:                                │
│   NearestFirstStrategy → closest elevator, ignore direction│
│   LOOKDispatchStrategy → 3-tier committed/idle/nearest   │
│                                                          │
│ Say: "I have this as a private method now. If you want   │
│ to swap algorithms, I'd extract it into a               │
│ DispatchStrategy interface - that's the Strategy Pattern."│
└──────────────────────────────────────────────────────────┘
```

---

## Step 5 - Pseudocode (~10 min)

Implement 3 key methods. Write in plain pseudocode - no types, no imports.
Happy path first, then edge cases.

### Elevator.Step  (the LOOK algorithm - most important)

```
Step():
    // Phase 1: nothing to do
    if requests is empty:
        direction = Idle
        return

    // Phase 2: pick direction if Idle
    if direction == Idle:
        nearest = nearestRequestFloor()   // lower floor wins on tie (deterministic)
        direction = (nearest > currentFloor) ? Up : Down

    // Phase 3: direction-aware stop at current floor
    pickupType = (direction == Up) ? PICKUP_UP : PICKUP_DOWN
    hasPickup = requests contains (currentFloor, pickupType)
    hasDest   = requests contains (currentFloor, DESTINATION)

    if hasPickup or hasDest:
        remove (currentFloor, pickupType) from requests
        remove (currentFloor, DESTINATION) from requests
        if requests is empty: direction = Idle
        return   // ← one action per tick: stop costs one full tick

    // Phase 4: reverse if nothing ahead
    if not hasRequestsAhead(direction):
        toggleDirection()
        return   // ← one action per tick: reverse costs one full tick

    // Phase 5: move one floor
    currentFloor += (direction == Up) ? +1 : -1
```

**Edge cases to say out loud:**
- Empty queue → go Idle, never reach movement logic.
- Idle with requests → Phase 2 picks direction before Phase 3 checks for stop.
- PICKUP_DOWN at current floor going Up → NOT served (stays in queue for return trip).
- Stop → return before Phase 4/5. Never stop AND move in same tick.
- Reverse → return before Phase 5. Never reverse AND move in same tick.

**hasRequestsAhead is type-agnostic:**
"I travel toward ALL requests regardless of type, because I need to reach PICKUP_DOWN
requests on the return trip. If I only checked direction-matching requests, I'd reverse
too early and never reach them."

---

### ElevatorController.RequestElevator  (dispatch entry point)

```
RequestElevator(floor, requestType):
    if floor < 0 or floor > 9: return false     // boundary check
    if requestType == DESTINATION: return false  // hall panel doesn't dispatch destinations

    req = NewRequest(floor, requestType)
    best = selectBestElevator(req)
    return best.AddRequest(req)

selectBestElevator(req):
    // Tier 1: committed elevator - going same direction, correct side, extends to floor
    best = findCommittedToFloor(req)
    if best != nil: return best

    // Tier 2: idle elevator nearest to floor
    best = findNearestIdle(req.floor)
    if best != nil: return best

    // Tier 3: nearest elevator, any state (fallback - always returns something)
    return findNearest(req.floor)
```

**Say:** "Three tiers. Committed elevators are passing through anyway - adding one stop
is nearly free. Idle elevators have no competing passengers. Nearest is the last resort.
I can implement nearest-first in 2 minutes, then describe the full 3-tier logic verbally."

**findCommittedToFloor check (hasRequestsAtOrBeyond):**
"An elevator going Up, below the requested floor looks committed - but if its only stop
is floor 4 and I need floor 7, it'll reverse at floor 4 before reaching me.
hasRequestsAtOrBeyond(7, Up) catches this: I only count PICKUP_UP and DESTINATION at or
above 7 - not PICKUP_DOWN (elevator passes those without stopping going Up)."

---

### Elevator.AddRequest  (set insertion with validation)

```
AddRequest(request):
    if request.floor < 0 or > 9: return false   // reject at boundary
    if request.floor == currentFloor: return true  // already here - immediately satisfied
    if requests contains request: return false      // duplicate - idempotent, no-op

    requests.add(request)
    return true
```

**Say:** "The map gives me free deduplication. Two passengers on floor 5 both pressing UP
adds the same Request key twice - the second is a no-op. I don't need any manual set logic."

---

## Step 6 - Verification Trace (~3 min)

Setup: 3 elevators (E1, E2, E3), all at floor 0, Idle. 10-floor building.

```
Event: RequestElevator(5, PICKUP_UP)
  selectBestElevator: no committed (all Idle), findNearestIdle → all at 0, E1 wins (first).
  E1.AddRequest({5, PICKUP_UP}) → added. E1.requests = [{5,PICKUP_UP}].

Tick 1: ElevatorController.Step()
  E1.Step():
    Phase 1: queue non-empty.
    Phase 2: Idle → nearestRequestFloor()=5 > 0 → direction=Up.
    Phase 3: check {0,PICKUP_UP} → not in queue. check {0,DESTINATION} → not in queue.
    Phase 4: hasRequestsAhead(Up): floor 5 > 0 → true. No reverse.
    Phase 5: currentFloor = 1.

[Ticks 2-4: E1 moves 1→2→3→4 (same logic, phases 3+4+5 each tick)]

Tick 5: E1 at floor 4.
  Phase 3: check {4,PICKUP_UP} → not in queue. check {4,DESTINATION} → not in queue.
  Phase 5: currentFloor = 5.

Tick 6: E1 at floor 5.
  Phase 3: check {5,PICKUP_UP} → IN queue! Remove it. queue now empty → direction=Idle.
  Return (stop). E1 at floor 5, Idle, queue empty.

Event: RequestElevator(5, PICKUP_DOWN)  [different passenger on floor 5]
  findCommittedToFloor: E1 is Idle. No committed.
  findNearestIdle: E1 is Idle at floor 5 (distance 0). → E1.
  E1.AddRequest({5, PICKUP_DOWN}) → floor == currentFloor → return true (immediately served).
  No queue entry added.

Final: E1 at floor 5, Idle, queue empty. PICKUP_DOWN was at E1's current floor - served instantly.
```

**Check:** "Direction picked correctly from Idle on first tick. ✓
Elevator moved exactly 5 ticks to reach floor 5 (one floor per tick). ✓
Stop served in one tick (no movement same tick). ✓
PICKUP_DOWN at current floor treated as immediately satisfied. ✓"

---

## Step 7 - Extensibility (~5 min)

| Follow-up | What changes | What stays the same |
|---|---|---|
| Add new dispatch algorithm (e.g. zone-based) | New struct implementing `DispatchStrategy.SelectElevator`. Inject at construction. | ElevatorController, Elevator, all movement logic unchanged. |
| Configurable floors/elevators | Pass numFloors/numElevators to `NewElevatorController`. Parameterize the boundary `0..9`. | All algorithms unchanged - they use the parameter. |
| Add door mechanics | Add Doors state machine inside Elevator (Open/Closed/Opening/Closing). Door open costs 1 tick. | No other class changes. |
| Add elevator priorities / VIP floor | Extend DispatchStrategy to weight floors. | Elevator.Step, AddRequest unchanged. |
| Add destination button (from inside car) | Expose `PressDestination(elevatorID, floor)` on controller. Creates Request{floor, DESTINATION}. | Elevator already handles DESTINATION type. |
| Make algorithm SCAN instead of LOOK | Change `hasRequestsAhead` to check building endpoints (floor 0 / floor 9) instead of queue contents. | Everything else unchanged. |
| Add concurrent goroutines per elevator | Add `sync.Mutex` to Elevator. Lock around requests map reads/writes. | Public API unchanged - Step and AddRequest are still the only entry points. |

---

## Step 8 - Interviewer Follow-up Questions

| Follow-up | Expected discussion |
|---|---|
| What if an elevator breaks down? | Add `MarkOutOfService(elevatorIdx)` to `ElevatorController`. Remove it from the dispatch pool. Requests to it are drained or re-routed. |
| What if two people press the same floor simultaneously? | `AddRequest` is idempotent - `Elevator.requests` is a `map[Request]struct{}`. Duplicate inserts are no-ops. No double-serving. |
| How does LOOK differ from SCAN? | SCAN reverses at building endpoints (floor 0 or top). LOOK reverses when no requests remain ahead - fewer wasted trips. `hasRequestsAhead` checks the queue, not building limits. |
| What if someone presses a floor button while the elevator is already committed? | `AddRequest` appends to the same map. The existing direction logic picks it up on the next `Step()`. |
| How would you add dispatch as a pluggable strategy? | Introduce `DispatchStrategy interface { Select(req, elevators) *Elevator }`. Current 3-tier logic becomes `LOOKDispatchStrategy`. A simpler `NearestFirstStrategy` (closest, ignores direction) is a second implementation for comparison. New strategies (zone-based, weighted) are new files. |
| What if you need to prioritize emergency requests? | Add a new `RequestType` (e.g., `EMERGENCY`). Phase 3 of `Step()` checks EMERGENCY before PICKUP - always stops if the floor matches, regardless of direction. |
| How would you test multi-elevator dispatch? | Inject a fake clock (tick counter) and drive `Step()` manually. Assert floor positions after N ticks. The tick-based design makes this deterministic. |
| What if the building has 100 floors and 20 elevators? | Dispatch still runs in O(E) where E = number of elevators. `Step()` per elevator is O(R) where R = outstanding requests. Both are small in practice. |

---

## Step 9 - The Most Important Extension: Concurrency

The current design is tick-based: a single goroutine calls `Step()` on each elevator in a simulation loop. In a real deployment, `AddRequest` arrives from multiple goroutines (button presses on each floor) while `Step()` runs on a dedicated clock goroutine.

**What needs a mutex:**

```
type Elevator struct {
    mu           sync.Mutex         // guards requests + direction + currentFloor
    currentFloor int
    direction    Direction
    requests     map[Request]struct{}
}
```

- **`AddRequest`:** `mu.Lock()` - mutates the requests map.
- **`Step()`:** `mu.Lock()` - reads and writes requests map, currentFloor, direction across all 5 phases. All 5 phases must run under a single lock acquisition so an `AddRequest` from another goroutine cannot inject a request between Phase 1 and Phase 3.
- **`ElevatorController.RequestElevator`:** reads `elevators` slice and calls `findCommittedToFloor` / `findNearestIdle` / `findNearest`. If elevators can be added or removed at runtime, wrap the slice in an `RWMutex` on `ElevatorController`.

**Lock ordering (avoid deadlock):**
- Never hold `Elevator.mu` while calling anything that acquires `ElevatorController.mu`.
- `RequestElevator` → `elevator.AddRequest` is safe because `AddRequest` only takes the per-elevator mutex (not a controller mutex).

---

## Whiteboard Summary (what's on the board when time is called)

```
  REQUIREMENTS          ENTITIES + STATE MACHINE       CLASS OUTLINES
  ─────────────         ──────────────────────────     ─────────────────
  8 bullet list         ElevatorController             State + Behavior per class
  Out-of-scope list       has-many → Elevator          Request as Value Object
  Clarifying questions    has-many → Request           DispatchStrategy interface
                        Direction state machine        "one action per tick" rule
                        (Idle/Up/Down + transitions)

  PSEUDOCODE                VERIFICATION TRACE
  ─────────────             ──────────────────
  Elevator.Step (5 phases)  Hall call dispatch
  RequestElevator + 3-tier  Idle→Up→move→stop trace
  AddRequest (set insert)   PICKUP at current floor
```

---

## Phrases to have ready

| Moment | What to say |
|---|---|
| Opening clarification | "Before drawing anything: how many floors and elevators? And are we building a simulation where I call Step(), or modeling real hardware? That answer changes the entire shape of the code." |
| Introducing Request struct | "Floor alone isn't enough. An elevator going UP doesn't know whether to stop at floor 6 for a DOWN passenger. Request bundles floor + type, enabling direction-aware stopping." |
| Explaining map[Request]struct{} | "Both fields are int underneath, so Request is automatically comparable in Go - usable as a map key with no extra code. Two passengers pressing the same floor becomes one map entry. Deduplication for free." |
| Explaining the State Pattern | "Three states: Idle, Up, Down. The same Step() call produces three completely different behaviors. Without an explicit Idle state, an elevator with an empty queue has no defined direction and drifts forever." |
| LOOK vs SCAN | "My algorithm is actually LOOK, not SCAN. SCAN reverses at the building endpoints regardless. LOOK reverses as soon as there are no more requests ahead - it only travels as far as needed. More efficient." |
| Traveling vs stopping | "Traveling is NOT direction-sensitive: I move toward ALL requests regardless of type. Stopping IS: I only open doors for direction-matching requests. This keeps PICKUP_DOWN in the queue for the return trip." |
| hasRequestsAtOrBeyond check | "An elevator going Up, below my floor, looks committed - but if its only stop is floor 4 and I need floor 7, it reverses before reaching me. hasRequestsAtOrBeyond catches this: it only counts stops the elevator will actually serve on this sweep." |
| Dispatch strategy | "I'll implement nearest-first dispatch in two minutes to unblock the movement algorithm - which is the more interesting part. I'll then describe the full 3-tier committed/idle/nearest dispatch verbally. It's the Strategy Pattern: extracting the algorithm into a DispatchStrategy interface means swapping algorithms without touching the controller." |
| One action per tick | "The elevator never stops AND moves in the same tick. Each early return in Step() enforces this. It models real behavior: doors open for one full tick, and the car doesn't simultaneously travel a floor." |
| When time runs out | "I haven't finished the full 3-tier dispatch or hasRequestsAtOrBeyond. The movement algorithm is complete and direction-aware. The dispatch falls back to nearest, which is correct. I'd add committed-elevator detection next: check direction matches, elevator is on the correct side, and hasRequestsAtOrBeyond confirms the existing queue extends to the requested floor." |

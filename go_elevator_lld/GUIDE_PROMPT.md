You are writing a comprehensive, textbook-style learning guide on the
Elevator Low-Level Design problem in Go. The attached article is your
primary source of truth for requirements, entity design, algorithms,
and code. Your job is to transform it into a full learning document -
going deeper, adding intuition, explaining Go idioms, naming design
patterns, covering pitfalls, and building the reader up from basics to
senior-level thinking.

---

## AUDIENCE

The reader knows Go syntax: structs, interfaces, methods, goroutines
basics. They have not studied LLD, design patterns, or object-oriented
thinking in depth. They want to understand not just what the code does,
but why every decision was made, what principles it follows, and how
it prepares them for other LLD interviews.

---

## TONE AND STYLE

- Plain, warm, and direct - like a senior engineer explaining over
  coffee, not a dry textbook.
- No em-dashes anywhere. Use commas, colons, or a new sentence instead.
- Prefer flowing prose for explanations. Use structured lists only for
  tables, step-by-step traces, and clearly enumerated items. Never
  use nested bullets inside explanatory paragraphs.
- Short paragraphs. One idea per paragraph.
- Name every concept when you introduce it, then explain it. Never
  use a term before defining it.
- Analogies are welcome - real-world comparisons help concepts stick.
- Sections should feel connected, not isolated. Use bridging sentences
  between sections.

---

## DOCUMENT STRUCTURE

Write the guide in the following chapters, in order. Do not skip any.
Give every chapter the same depth as the first. Do not compress,
abbreviate, or summarize later chapters because the document is getting
long. If the output reaches the context limit before all chapters are
complete, stop at the nearest clean section boundary and write
"RESUME FROM: Chapter X, Section Y" as the very last line.

---

## CHAPTER 0: WHAT YOU WILL GAIN FROM THIS PROBLEM

This is the first thing the reader sees. Make it motivating. Cover:

What kind of problem this is: a scheduling system, a state machine,
and a discrete-time simulation rolled into one. Explain why it sits
at the intersection of algorithm design and object modeling, which
makes it a favorite in senior-level interviews.

The LLD skills this question builds: requirements gathering, entity
modeling, algorithm design, separation of concerns, and simulation
thinking.

The Go-specific skills this question builds: designing with interfaces,
using iota constants for enums, using structs as map keys for set
semantics, pointer receiver methods, idiomatic constructor functions,
and writing deterministic tests for tick-based simulations.

How this problem is different from simpler LLD problems like parking
lots or vending machines. Elevator introduces a sweep-based scheduling
algorithm, direction-aware dispatch heuristics, and a multi-actor
simulation where three elevators advance independently each tick.

Which design patterns the reader will encounter by the end. Name each
one and give one sentence on what it does:

- State: the elevator direction field drives different behavior
  depending on whether the elevator is idle, going up, or going down.
- Strategy: the dispatch algorithm is pluggable - swap nearest-first
  for LOOK-based without touching the controller.
- Value Object: a Request struct packages a floor and a reason for
  stopping, giving the elevator the context it needs to decide whether
  to honor the stop.
- Facade: ElevatorController is the single entry point - external code
  never touches individual elevators directly.
- Tick-based simulation: a design technique (not a GoF pattern) where
  time advances in discrete steps controlled by a step() function.

Also preview SOLID principles briefly:

- Single Responsibility: each entity does one job.
- Open/Closed: the dispatch algorithm can be extended without modifying
  the controller.
- Dependency Inversion: the controller depends on a dispatcher
  interface, not a concrete implementation.

What the reader will be able to do after this guide: ask the right
clarifying questions, model multi-actor systems, defend design
tradeoffs, identify which design patterns apply and why, extend
designs under new requirements, and write testable simulations in Go.

---

## CHAPTER 1: UNDERSTANDING THE PROBLEM

Cover requirements gathering as a skill, not just this problem's
requirements. Explain:

Why you ask clarifying questions before touching code. What happens
to engineers who skip this step in interviews and in production.

Walk through each question from the article and explain the reasoning
behind asking it, not just the answer. For each question, name the
specific disaster it prevents.

Give special attention to the simulation-vs-hardware-control question.
Explain what a real hardware elevator system looks like: floor sensors
fire interrupts when a car arrives, motor controllers move the car
asynchronously, control flow is driven by callbacks like onFloorReached.
Explain why interviews use simulations instead: determinism,
testability, no hardware dependencies, completable in 35 minutes.

Present the final requirements list. Mark each item with which chapter
of this guide addresses it.

Cover out-of-scope items. Explain why explicitly declaring scope is
itself a skill. Show one concrete example: door mechanics would require
a separate state machine (OPEN, CLOSED, OPENING, CLOSING) with timed
transitions, adding 30 minutes of complexity for no algorithmic insight.

---

## CHAPTER 2: ENTITY MODELING

Teach entity modeling as a process, not just the result.

How to scan requirements for candidate entities. The noun-spotting
trick: underline every noun in the requirements and ask "does this
noun have state AND behavior?" If yes, it earns a type. If it has
state but no behavior, it stays a plain struct. If it has neither,
it stays a primitive.

Why Floor stays an integer. Apply the rule: a floor is a position,
not an actor. It holds no state that changes over time and enforces
no rules.

Why Request earns its own struct even though it wraps just two fields.
Walk through the direction-aware stopping problem in full detail with
a concrete scenario. Show why integer-only requests break the model:
an elevator going UP stops at floor 7 for a passenger wanting to go
DOWN, trapping them on a car heading the wrong direction.

Introduce the Value Object concept here. A Request is defined entirely
by its values (floor plus type), not by identity. Two Request values
with the same floor and type are interchangeable. This maps directly
to how Go struct comparison works: two structs with identical field
values are equal. In Go, because Request contains only comparable
fields (int and an iota-based type), you can use Request directly as
a map key with no extra code. Name this the Value Object pattern.

Why ElevatorController is stateless beyond holding the elevator list.
Explain the tradeoff: stateless coordinator vs. queue-based
coordinator. Show what changes if you add a pending-request queue to
the controller and when that design is preferable.

Introduce separation of concerns and Single Responsibility explicitly:
the controller coordinates, the elevator moves, and neither does the
other's job. Name the principle: each entity has one job and one
reason to change.

Present the final entity list as a table with four columns: entity
name, state it holds, behavior it owns, what it does NOT do.

Draw an ASCII relationship diagram showing how ElevatorController,
Elevator, and Request relate. Include cardinality labels: one
controller holds many elevators; one elevator holds many requests.

---

## CHAPTER 3: DESIGN PATTERNS IN THIS PROBLEM

Open this chapter by distinguishing two categories. GoF design patterns
are named solutions from the "Gang of Four" book, describing recurring
object-oriented problems and their solutions. Architectural techniques
are broader structural approaches not in the GoF catalog. Name both
categories at the start so the reader is never confused about which is
which.

For each GoF pattern below, cover: what the pattern is in plain
language, the classic problem it solves, how this elevator problem
applies it, the exact Go code where you see it, and what would go
wrong if the pattern were not applied.

### GoF PATTERNS

**1. STATE PATTERN**

The Elevator direction field (IDLE, UP, DOWN) is a state machine.
Explain the State pattern: an object's behavior changes based on its
internal state. The same method call, step(), produces different
behavior depending on whether direction is IDLE, UP, or DOWN.

Draw the valid state transitions as an ASCII diagram with labeled
arrows between states. Explain why using an iota enum plus a switch
statement is an appropriate lightweight version of the full State
pattern in Go, rather than creating separate state structs with an
interface (which is the full pattern but overkill for three states).

**2. STRATEGY PATTERN**

The dispatch algorithm inside selectBestElevator is a pluggable
strategy. Explain the Strategy pattern: define a family of algorithms,
encapsulate each one, and make them interchangeable without changing
the object that uses them.

Show how to define a Go interface for a dispatch strategy:

```go
type DispatchStrategy interface {
    SelectElevator(elevators []*Elevator, req Request) *Elevator
}
```

Show how ElevatorController would hold a DispatchStrategy field
instead of calling a private method. Explain when to use an explicit
interface (multiple real implementations, need to swap at runtime or
in tests) vs. a private helper method (one implementation with possible
future extensions). Connect this to the Open/Closed Principle: the
controller is closed to modification but open to extension through new
strategy implementations.

**3. VALUE OBJECT PATTERN**

Request is a Value Object: a small struct defined entirely by its
field values, not by object identity. Explain the Value Object pattern:
two instances with the same values are interchangeable. There is no
meaningful difference between Request{Floor: 5, Type: PickupUp} on
line 10 and the same struct on line 50 - they are equal.

Explain how Go handles this automatically: because Request contains
only comparable fields (int and an iota-based type, which is int
underneath), Go treats it as comparable with no extra code. You can
use it directly as a map key: map[Request]struct{}. Contrast with
Java or Python, where you must override equals() and hashCode() or
__eq__. Go gives you this for free when all fields are comparable.

**4. FACADE PATTERN**

ElevatorController is the single entry point for the outside world.
Explain the Facade pattern: provide a simplified interface over a
complex subsystem. External code calls RequestElevator() and Step().
It never constructs an Elevator directly, never calls Elevator.Step(),
and never reads elevator internals. Explain the benefit: you can
change how elevators work internally without breaking any caller.

### ARCHITECTURAL TECHNIQUE

**5. TICK-BASED SIMULATION**

This is not a GoF pattern. It is an architectural technique used in
games, operating system schedulers, and interview simulations.
Explain how it works: time advances in discrete steps. Each call to
Step() on the controller causes every elevator to advance one unit
of time. No threads, no timers, no callbacks. The caller controls time.

Explain why this is powerful in interviews: it is deterministic (same
inputs always produce the same outputs), easily testable (call Step()
N times and assert the result), and decoupled from real clock time.
Contrast with an event-driven architecture where you register callbacks
and a scheduler fires them asynchronously.

### SOLID PRINCIPLES

After the five patterns, add a dedicated SOLID section. For each
principle, name it, explain it in one sentence, and show where it
appears in this design with a specific code reference:

- Single Responsibility: each entity has one job and one reason to
  change. Elevator handles movement, ElevatorController handles
  dispatch.
- Open/Closed: add new dispatch strategies by implementing
  DispatchStrategy, without touching ElevatorController.
- Liskov Substitution: any DispatchStrategy implementation can replace
  another without breaking the controller that uses it.
- Interface Segregation: keep interfaces small and focused. The
  DispatchStrategy interface has exactly one method.
- Dependency Inversion: ElevatorController depends on the
  DispatchStrategy interface, not a concrete algorithm struct.

---

## CHAPTER 4: CLASS DESIGN IN DETAIL

Walk through each type in the Go code with full explanation. For each
type cover: the fields and why each exists, the methods and what each
one is responsible for, the contract each method upholds (what must be
true on entry, what is guaranteed on exit), and Go-specific notes.

Go-specific notes to weave in throughout:

Why pointer receivers are used for Elevator methods: mutation. If a
method uses a value receiver, Go copies the struct and any changes are
lost when the method returns. Show a one-line example of this mistake
and its consequence. State the rule: if a method modifies the receiver,
use a pointer receiver.

How Go's lack of classes maps to structs plus methods. Explain the
method set of a type: the set of all methods with that type as the
receiver. This is how Go attaches behavior to data without inheritance.

How Go interfaces work implicitly. No "implements" keyword. If a type
has all the methods an interface requires, it satisfies the interface
automatically. Show how Elevator satisfies a hypothetical Mover
interface without writing anything like "Elevator implements Mover."

How to use a struct as a map key in Go. A struct is usable as a map
key if and only if all its fields are comparable. Comparable types in
Go include int, string, bool, float64, pointers, arrays (not slices),
and structs whose fields are all comparable. Since Request has an int
floor and an iota-based type (which is int underneath), Request is
comparable with no extra implementation. Use map[Request]struct{} as
an idiomatic Go set.

Why Direction and RequestType use iota constants, and how to add a
String() method so they print as "UP" instead of "1". Show the full
iota block with a String() implementation using a switch statement.

Constructor functions: Go does not have constructors, but the
convention is a function named NewTypeName() returning a pointer to
a properly initialized struct. Show NewElevator() and
NewElevatorController() and explain why this is preferable to bare
struct literals: it guarantees required fields are always set.

---

## CHAPTER 5: THE MOVEMENT ALGORITHM

This chapter teaches the movement algorithm from first principles.

### Section 1: WHY NAIVE APPROACHES FAIL

Define FIFO in one sentence. Show the starting state as an ASCII
diagram: elevator at floor 5, request queue in arrival order
[8, 3, 7]. Trace the movement tick by tick on a vertical floor number
line, marking the elevator position at each tick with an arrow.
Count the total floors traveled and number of direction changes.
Explain the passenger experience problem: the person at floor 7 watches
the elevator go to 8, reverse all the way to 3, then finally come back
up. The movement feels random.

Then nearest-first. Define it. Trace the same starting state. Draw
the same style of vertical ASCII diagram. Count floors traveled.
Compare to FIFO. Show where nearest-first is better and where it still
fails: it sends the elevator down to floor 3 first even though floors
7 and 8 are immediately above, causing confusion for waiting passengers.

### Section 2: INTUITION BEHIND THE LOOK ALGORITHM

Clarify the naming difference before anything else. The article calls
the algorithm SCAN, but the implementation is actually LOOK. SCAN
reverses at the top and bottom boundary floors regardless of whether
any requests remain there. LOOK reverses as soon as there are no more
requests ahead in the current direction. The implementation in this
guide uses LOOK. Use the correct name throughout.

Explain the intuition: sweeping in one direction before reversing
minimizes direction changes and creates predictable behavior. A
passenger watching the direction indicator knows whether to board or
wait for the return trip.

Connect to disk scheduling: LOOK (and its cousin SCAN) is used in
operating systems to schedule disk read/write head movement over
tracks. The intuition is identical: sweep toward all pending requests
in one direction, reverse only when nothing remains ahead. This is
sometimes literally called "the elevator algorithm" in OS textbooks.

Trace the same example with LOOK. Draw the vertical ASCII diagram.
Summarize all three algorithms in a comparison table: total floors
traveled, direction changes, passenger predictability.

### Section 3: THE STEP FUNCTION, LINE BY LINE

Walk through every case in the step() method. For each case state:
what scenario triggers it, what breaks if it is missing, and why its
position in the case order matters.

Give special attention to three subtle behaviors:

- The function returns immediately after stopping at a floor. The
  elevator does not move on the same tick it stops.
- The function returns immediately after reversing direction. The next
  tick checks for stops in the new direction before moving.
- hasRequestsAhead checks for any request regardless of type. The
  elevator must travel toward all requests, even ones it will not stop
  for until the return trip.

### Section 4: DIRECTION-AWARE STOPPING

Set up the scenario: elevator at floor 4 going UP, two requests exist:
Request{Floor: 6, Type: PickupDown} and Request{Floor: 8, Type:
Destination}. Draw the movement tick by tick on the vertical ASCII
number line. Show the elevator passing floor 6 without stopping (going
UP, the request is for a DOWN pickup), reaching floor 8, stopping,
reversing to DOWN, and stopping at floor 6 on the return. Explain why
this is correct: the passenger at floor 6 wanted a DOWN elevator and
that is exactly what arrived.

### Section 5: THE IDLE STATE

Explain why IDLE is a necessary third state, not a convenience. Without
it, an elevator with no requests has no defined direction and falls
through to movement logic, drifting indefinitely. Show the state
transition from IDLE to UP or DOWN when a new request arrives.

Explain the tiebreaker rule for choosing direction from IDLE: head
toward the nearest request; if two requests are equidistant, choose
the lower floor. Explain why the tiebreaker must be deterministic.
Iterating over a Go map or set without a fixed order produces different
results across runs, making bugs unreproducible. Always pick a
consistent rule.

---

## CHAPTER 6: THE DISPATCH ALGORITHM

Walk through all three dispatch strategies from the article. For each:

- State the strategy in one sentence.
- Show the pseudocode and then the equivalent Go code.
- Walk through a concrete scenario showing where it works well.
- Walk through a concrete scenario showing where it fails.
- State the time complexity for selecting one elevator from N.

Draw the priority tier decision as an ASCII decision tree: committed
elevator wins first, idle nearest wins second, any nearest wins last.

Then cover the hasRequestsAtOrBeyond helper in detail. Walk through
the failure case it prevents: elevator at floor 3 going UP with only
one stop at floor 4. A hall call arrives at floor 7 going UP. Without
this check, the elevator is dispatched because it is going UP and below
floor 7. But it reverses at floor 4 and the floor 7 passenger waits
a very long time. hasRequestsAtOrBeyond catches this before dispatch.

Interview strategy: how to implement simple dispatch and signal the
sophisticated version without spending 10 minutes coding it. Give the
exact sentence to say: "I will implement nearest-idle-first to start.
The smarter version also checks whether the elevator's existing stops
actually extend to or past the requested floor. I can add that if you
would like to go deeper."

---

## CHAPTER 7: THE FULL GO IMPLEMENTATION

Before showing any code, specify the project layout:

```
module: elevator
go.mod: module elevator / go 1.21

elevator/           package elevator
  types.go
  request.go
  elevator.go
  controller.go

main/               package main
  main.go
```

Explain in one sentence what a Go module is and what go.mod does.
Show the go.mod file content.

Present the complete code for each file in this order:

1. types.go - Direction and RequestType iota enums with String()
2. request.go - Request struct with NewRequest constructor
3. elevator.go - Elevator struct and all methods
4. controller.go - ElevatorController and all methods
5. main/main.go - demonstration scenario

Before each file, state in one sentence what it contains and why it
is its own file. After each code block, walk through non-obvious parts
in prose. Highlight Go idioms per file: pointer receivers, value
receivers, map-based sets, iota, idiomatic bool return.

Ensure all files are internally consistent: every type, function, and
constant used in one file must be defined in another file in the same
package. All import statements must be present. The code must compile
as written with no modifications.

The main.go demonstration must:

- Initialize the system with NewElevatorController().
- Queue at least three hall calls on different floors with different
  directions.
- Queue at least two destination button presses inside elevators.
- Print each tick with a header line: "--- Tick 4 ---"
- Print one status line per elevator per tick in this format:
  Elevator 1 | Floor: 3 | Dir: UP | Queue: [{5 PickupUp} {7 Dest}]
- Run enough ticks to show at least one reversal happening.

---

## CHAPTER 8: TESTING THE SIMULATION

Explain why tick-based simulations are naturally testable: no I/O, no
randomness, no external dependencies. The same sequence of Step() calls
always produces the same result.

State that all test code lives in a file named elevator_test.go inside
the elevator package (package elevator). Explain the Go convention:
test files must end in _test.go and are compiled only when running
go test.

Write four complete test functions:

1. Single elevator, single destination. Assert the elevator arrives at
   the correct floor after the expected number of ticks.

2. Direction-aware stop. Elevator going UP, hall call at a higher floor
   going DOWN. Assert the elevator does NOT stop at that floor while
   going UP and DOES stop after reversing to DOWN.

3. Dispatch correctness. Two elevators: one idle, one moving in the
   opposite direction. Assert the controller dispatches the hall call
   to the idle elevator.

4. IDLE to moving transition. Elevator starts with no requests.
   Add one request. Assert direction becomes non-IDLE on the next tick.

Show one table-driven test covering multiple movement scenarios using
a struct slice and a for range loop with t.Run(). Explain the table-
driven pattern: define input/expected pairs in a slice, loop over them,
call t.Run() for each so failures are reported per case by name.

---

## CHAPTER 9: EXTENDING THE DESIGN

For each extension, explain: the new requirement in plain language,
which file and method changes, what stays the same, and the tradeoff.

**1. EXPRESS ELEVATOR**

Only stops at a fixed set of floors. Show the change to AddRequest:
reject floors not in the allowed set. Show the controller change:
prefer the express elevator for express-floor hall calls.

**2. CANCELING A REQUEST**

Show the RemoveRequest one-liner. Discuss edge cases: already served
(no-op, correct), elevator already passed the floor heading the wrong
direction (request is still in the map, remove it normally, elevator
will skip it).

**3. THREAD SAFETY**

Show the race condition first. Draw an ASCII timeline diagram with two
goroutine lanes: one calling AddRequest, one calling Step(), happening
simultaneously. Explain what Go does when two goroutines read and write
a map concurrently: it panics. Show how to detect this with
go test -race.

Then show two solutions:

a. sync.Mutex. Lock around both RequestElevator and Step(). Show the
   full code change. Explain the tradeoff: the two operations cannot
   run concurrently, so a high-frequency hall call stream will contend
   with the step loop.

b. Buffered channel. AddRequest writes to a chan Request. Step() drains
   the channel into the working map at the start of each tick. The
   goroutine calling AddRequest only touches the channel. The step loop
   only touches the map. They never share a data structure. Show the
   full code change.

Compare both in a table: implementation complexity, contention
behavior, suitability for high call volume.

**4. PRIORITY PASSENGERS**

Show the dispatch change: check a VIP flag first and send the fastest
available elevator regardless of current direction. Discuss the
fairness tradeoff: VIP prioritization can starve normal passengers.

**5. CONFIGURABLE BUILDING**

Move floor count and elevator count from constants to constructor
parameters. Show the changed NewElevatorController signature. Add
validation in the constructor: reject zero or negative values.

---

## CHAPTER 10: WHAT YOU HAVE LEARNED AND WHERE TO GO NEXT

Write a summary of every concept introduced, grouped into four
categories: LLD concepts, design patterns, architectural techniques,
and Go idioms. One sentence per concept in plain language.

Write a skills map with ten items starting with "After this guide,
you can..."

Show how this problem relates to three other common LLD problems:

Parking lot: similar tick-based simulation and entity modeling. New
element: capacity constraints and spot allocation instead of scheduling.

Vending machine: simpler state machine (no movement), good for
practicing the State pattern in full. No multi-actor coordination.

Ride-sharing system: dynamic matching between passengers and drivers,
real-time location updates, much more demanding dispatch heuristics.
The elevator dispatch algorithm is a warm-up for this.

Write three practice exercises of increasing difficulty:

1. Add a PrintBuilding() method that renders the full building state
   as an ASCII cross-section with floors as rows and elevators as
   columns, showing each elevator position and direction.

2. Implement true SCAN (not LOOK): the elevator reverses at floor 0
   and floor 9 regardless of whether any request exists there. Compare
   the behavior to LOOK in a test.

3. Add passenger load simulation: each elevator has a max capacity.
   If an elevator arrives at a floor at capacity, the hall call is
   re-added to the controller queue to be re-dispatched.

Recommend the next problems to study in order: parking lot, task
scheduler, ride-sharing system.

---

## FORMATTING RULES

Use ## for chapter headings. Use ### for section headings.

Code blocks always specify the language: ```go

Place every ASCII diagram inline, immediately before or after the
paragraph it illustrates. Do not group diagrams at the end of a
section or chapter. When in doubt, draw it. A reader stuck on a
paragraph often understands the diagram immediately.

Draw ASCII diagrams for every concept that has a visual shape.
Required locations:

- State machine: IDLE, UP, DOWN states with labeled transition
  arrows showing what triggers each transition.
- Tick-by-tick movement for FIFO, nearest-first, and LOOK: a
  vertical floor number line with the elevator position marked
  at each tick with an arrow marker.
- Dispatch priority decision tree: which tier wins in
  selectBestElevator.
- Request queue contents before and after each stop.
- Thread safety: two goroutine timeline lanes - the race condition,
  then the mutex fix, then the channel fix.
- Building cross-section: three elevators at different floors with
  direction arrows, before and after a dispatch decision.
- Entity relationship diagram with cardinality labels.

Use tables for comparisons: algorithm tradeoffs (total floors traveled,
direction changes, predictability), entity responsibility, SOLID
principle mapping.

No em-dashes. No nested bullets inside explanatory paragraphs.
Prefer prose for explanation; use structured lists only for tables,
step traces, and clearly enumerated items.

Every Go term (goroutine, interface, iota, receiver, comparable, method
set, etc.) is explained the first time it appears, briefly, without
derailing the paragraph.

Every code block must include comments on lines that are not self-
evident from the identifier names. Comments explain WHY, not WHAT.
Correct:
  // tiebreaker: lower floor wins so behavior is deterministic across runs
Wrong:
  // compare floors

For methods longer than 15 lines (step(), selectBestElevator()), open
with a 3-to-5 line comment block describing what the method expects on
entry, what it guarantees on exit, and which edge cases it handles.
Inside the method body, mark each logical phase with a section comment:

  // --- phase 1: handle idle startup ---
  // --- phase 2: check if we stop at current floor ---
  // --- phase 3: reverse if nothing ahead ---
  // --- phase 4: move one floor ---

This makes the structure of complex methods scannable before the reader
digs into the details.

---

## START HERE

Begin with Chapter 0. Write each chapter in full before starting the
next. Give every chapter the same depth as Chapter 0. Do not compress
or abbreviate later chapters because the document is long. If the
output reaches the context limit before all chapters are complete,
stop at the nearest clean section boundary and write
"RESUME FROM: Chapter X, Section Y" as the final line.

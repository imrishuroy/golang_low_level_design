# Elevator Low-Level Design in Go: A Complete Learning Guide

---

## Chapter 0: What You Will Gain From This Problem

### What kind of problem this is

The elevator problem sits at the intersection of three disciplines: scheduling, state machines, and simulation. Most LLD problems ask you to model a domain and write clean code. This one asks you to do that *and* design an algorithm that decides how to move things efficiently over time. That combination is what makes it a favorite at senior-level interviews.

A scheduling problem asks: given a set of competing requests, in what order should they be served? A classic example is a CPU scheduler deciding which process runs next. The elevator version of this question is: given multiple hall calls and destination presses spread across ten floors, how should each elevator move to serve them in a reasonable order?

A state machine problem asks: what are the valid states of this system, what events cause transitions between states, and what behavior belongs to each state? An elevator has three states - idle, moving up, and moving down - and each state determines what the elevator does when the clock ticks.

A tick-based simulation problem asks: how does time pass in this system? Instead of real timers or threads, the simulation advances by calling a `Step()` function. Each call represents one unit of time. This makes the system fully deterministic and easy to test, which is exactly what you want in an interview.

Put those three together and you get a problem that is rich enough to reveal senior-level thinking without requiring hardware knowledge, concurrency expertise, or external dependencies.

### The LLD skills this problem builds

Every LLD problem teaches requirements gathering, but this one punishes skipping it more than most. The scale of the building (3 elevators vs 300 floors vs 300 elevators) changes the complexity of the dispatch algorithm dramatically. Engineers who skip the clarifying questions spend 15 minutes designing the wrong system.

Entity modeling here is non-trivial. The naive model stores floors as integers. The better model introduces a `Request` type that carries not just a floor number but a reason for stopping. Understanding *why* that extra complexity is worth it teaches you the principle behind the Value Object pattern.

The movement algorithm forces you to reason about correctness in time: if you make a wrong choice on tick 3, the consequence might not appear until tick 8. That kind of delayed feedback is exactly what operating system schedulers, network buffers, and game engines deal with. Learning to think in ticks trains your brain for all of them.

Separation of concerns appears clearly here: the controller decides which elevator gets a request, and the elevator decides how to move. Neither does the other's job. Every time you feel tempted to put dispatch logic inside the elevator, or movement logic inside the controller, you are violating this principle.

### The Go-specific skills this problem builds

Go does not have classes, inheritance, or constructors in the traditional sense. This problem exercises the Go-specific alternatives:

Interfaces work through implicit satisfaction. A type satisfies an interface automatically if it has all the methods the interface requires. You will see this when you define a `DispatchStrategy` interface and observe that any concrete strategy struct satisfies it without any declaration.

Iota constants are Go's way of creating enumerated types. You will define `Direction` and `RequestType` as `iota`-based integer types and add `String()` methods so they print readable names instead of raw numbers.

Struct map keys are possible in Go when all struct fields are comparable. A `Request` struct with an `int` floor and an `int`-based type is comparable, so you can write `map[Request]struct{}` to get a set of requests with no extra work. This is one of Go's most useful but least-known features.

Pointer receivers are how Go methods mutate their receiver. You will learn the rule: if a method changes the struct, use `*Elevator` as the receiver, not `Elevator`. A value receiver gets a copy, and the copy is discarded when the method returns.

Constructor functions follow the convention `NewTypeName() *TypeName`. Go has no constructor syntax, but this pattern guarantees that required fields are always initialized.

### How this problem differs from simpler LLD problems

A parking lot problem has space (the lot), actors (cars), and rules (can't park when full). The state of a car is essentially binary: present or absent. There is no movement algorithm. There is no multi-step dispatch decision. The hard part is capacity management, not scheduling.

A vending machine problem has states (idle, dispensing, awaiting payment) but a single actor. There is no multi-actor coordination. The hard part is the state machine, not the algorithm or the entity modeling.

Elevator adds a sweep-based scheduling algorithm that most engineers have never implemented. It adds direction-aware dispatch heuristics that require you to think several ticks ahead. It adds three elevators advancing independently every tick, which means the simulation has to advance all actors simultaneously. These additions place elevator firmly in the senior-level category.

### The design patterns you will encounter

By the end of this guide you will have seen five patterns in working Go code. Here is a one-sentence preview of each.

**State**: the elevator's `direction` field drives completely different behavior in `Step()` depending on whether the elevator is idle, going up, or going down.

**Strategy**: the dispatch algorithm is pluggable - you can swap nearest-first for LOOK-based dispatch by providing a different implementation of a `DispatchStrategy` interface, without touching the controller.

**Value Object**: a `Request` struct packages a floor and a request type together, giving the elevator the context it needs to decide whether to stop at a given floor. Two `Request` values with the same fields are interchangeable.

**Facade**: `ElevatorController` is the single entry point for external code. Callers never touch individual elevators directly.

**Tick-based simulation**: time advances in discrete steps. Each call to `Step()` on the controller causes every elevator to advance one unit of time. No threads, no timers, no callbacks.

### The SOLID principles you will encounter

SOLID is a set of five design principles that keep code maintainable as it grows. You will see all five in action.

Single Responsibility means each entity does one job. The elevator moves. The controller dispatches. Neither trespasses on the other's territory.

Open/Closed means you can extend behavior without modifying existing code. Adding a new dispatch algorithm means adding a new struct that implements `DispatchStrategy`, not editing the controller.

Liskov Substitution means any implementation of `DispatchStrategy` can replace any other without breaking the controller that uses it.

Interface Segregation means interfaces stay small and focused. `DispatchStrategy` has exactly one method. Callers only depend on what they actually need.

Dependency Inversion means the controller depends on the `DispatchStrategy` interface, not on a concrete algorithm. The high-level coordinator does not depend on low-level implementation details.

### What you will be able to do after this guide

You will know how to ask the right clarifying questions before writing a single line of code. You will be able to model multi-actor systems where each actor has its own state and advances independently. You will be able to identify which design patterns apply to a problem and explain the tradeoff of using each one. You will be able to extend a design under new requirements without rewriting it. And you will be able to write deterministic, tick-based simulations in Go that are straightforward to test.

---

## Chapter 1: Understanding the Problem

### Requirements gathering as a skill

Requirements gathering is not a formality. It is the most risk-reducing activity in software engineering. An engineer who skips it in an interview will spend 35 minutes implementing the wrong thing and run out of time. An engineer who skips it in production will spend weeks debugging a system that cannot be corrected without a rewrite.

The key insight is this: every question you ask eliminates a class of implementation decisions you would otherwise have to guess about. If you do not ask how many floors the building has, you might design for a fixed constant and then find out the interviewer wanted a configurable parameter. If you do not ask about hall-call types (up vs. down), you design a simpler model and then find out direction-aware stopping is required.

A reliable structure for clarifying questions covers four areas: what the core actions are, how errors should be handled, what the boundaries of the system are, and whether you need to plan for future extensions. Work through all four before touching code.

### Walking through the clarifying questions

**"How many elevators and floors are we dealing with? Is this configurable or fixed?"**

This question establishes scale, which determines algorithm complexity. Three elevators serving ten floors is a simple dispatch problem that fits in 35 minutes. Three hundred elevators serving three hundred floors requires a completely different approach, probably involving zone-based dispatch and priority queues. The disaster it prevents: spending 20 minutes on a sophisticated algorithm that the interviewer never wanted.

The answer here is: three elevators, ten floors (0–9), fixed for now.

**"When someone on a floor calls an elevator, is it a simple up/down button or a destination panel?"**

Destination dispatch systems exist in modern buildings. They ask passengers their destination floor before assigning an elevator, allowing much tighter grouping of passengers. This changes the model significantly. A destination dispatch system has no direction ambiguity but requires predicting load and balancing passengers across elevators.

The disaster it prevents: designing a destination dispatch system when the interviewer expected a traditional two-button hall call, or vice versa.

The answer: simple up/down hall calls. Dispatch logic is the system's job.

**"Once inside an elevator, how do passengers select floors? Can they press multiple destinations?"**

This clarifies whether the elevator's request queue needs to hold one destination or many. It also confirms whether destinations require special handling (they do not: they are just requests without a direction).

The answer: yes, passengers can press multiple floor buttons inside. Each press becomes a Destination request in the elevator's queue.

**"Should we distinguish between different types of stops?"**

This is the question that separates a junior solution from a mid-to-senior one. Without it, you build a model where every request is just a floor number. With it, you discover that a hall call going UP is fundamentally different from a hall call going DOWN, and that the elevator needs to know the difference to serve passengers correctly.

The disaster it prevents: the direction-awareness problem. An elevator going UP that stops at floor 7 for a passenger who wants to go DOWN is not helping that passenger - it is trapping them on a car heading the wrong way.

The answer: yes. Hall calls carry a direction (up or down). Destination presses do not.

**"What about invalid requests? Should we handle things like requesting a floor that does not exist?"**

This question defines your error-handling boundary. The answer in this case is: validate inputs and return false for invalid floors. Do not let invalid input reach the internal logic.

The answer: reject floors below 0 or above 9 at the API boundary. Return false and do not propagate the error.

**"Should we worry about elevator capacity, weight limits, door mechanics, or emergency stops?"**

This is the scope question. Senior engineers ask it explicitly. Interviewers want to see that you understand what is in scope and what is not - and that you can articulate why the out-of-scope items are excluded.

Door mechanics would require a nested state machine (OPEN, CLOSED, OPENING, CLOSING) with timed transitions. A door opening would pause movement for some number of ticks. That adds roughly 30 minutes of complexity for no algorithmic insight. The movement algorithm and dispatch algorithm are the interesting parts. Doors are infrastructure noise.

The answer: skip capacity, doors, and emergency stops. Focus on scheduling and movement.

**"Are we building a simulation, or modeling actual control software that would interface with hardware?"**

This question deserves extra attention because its answer changes the entire shape of your code.

A real hardware elevator control system works very differently from a simulation. Floor sensors fire hardware interrupts when the car reaches a floor. A motor controller drives the car's actual movement asynchronously. Control flow is event-driven: you register callbacks like `onFloorReached()` and `onDoorOpened()`, and the hardware calls them when events occur. Your code reacts to events it does not control.

A simulation replaces all of that with a `step()` function that you call manually. Each call represents one unit of time passing. The caller controls the clock. No threads, no interrupts, no callbacks, no hardware.

Simulations are used in LLD interviews for three reasons. First, they are deterministic: the same sequence of `Step()` calls always produces the same result, making bugs reproducible and tests straightforward. Second, they are self-contained: no hardware, no drivers, no operating system dependencies. Third, they complete in 35 minutes: a hardware-interface design would require modeling interrupt handlers, motor controllers, and safety interlocks, which is a full system design question, not an LLD question.

When you encounter a problem like this in an interview, ask explicitly: "Are we building a simulation where I control time with a `step()` function, or are we modeling actual control software?" Nine times out of ten, the answer is simulation. Recognizing this early prevents you from going down the hardware-interface path.

The answer: simulation, using a `step()` function to advance time one tick at a time.

### The final requirements list

After the clarifying questions, the requirements can be written on a whiteboard precisely:

1. The system manages 3 elevators serving 10 floors (0–9). [Addressed in Chapter 6: dispatch algorithm]
2. Users can request an elevator from any floor with an up or down hall call. [Addressed in Chapter 6]
3. The system decides which elevator to dispatch intelligently. [Addressed in Chapter 6]
4. Hall calls have a direction (UP or DOWN). [Addressed in Chapter 2: Request entity]
5. Destination presses come from inside the elevator and have no direction. [Addressed in Chapter 2]
6. Invalid floor numbers must be rejected (return false). [Addressed in Chapter 4: AddRequest]
7. Requests for the floor you are already on are treated as already served. [Addressed in Chapter 4: AddRequest]
8. The simulation advances one tick at a time via a `Step()` function. [Addressed in Chapter 5]

### What is out of scope

Explicitly declaring scope is itself a senior engineering skill. Here is what this design excludes and why:

Weight capacity and passenger limits: these require tracking how many passengers are in each elevator, which requires a passenger lifecycle (board, ride, exit). That is a separate modeling problem with no algorithmic payoff for this question.

Door mechanics: as explained above, doors require a nested state machine with timed transitions. Excluding them keeps the focus on the scheduling and movement algorithms.

Emergency stops: these require safety interlocks, fault detection, and service mode logic. Modeling them correctly would require a month of hardware interface specs.

Flexible floor/elevator configuration: the article defers this to the extensions chapter. The core design uses fixed constants, and configuring them via constructor parameters is a straightforward mechanical change once the core works.

Dynamic elevator routing layer: the interviewer specifically called this out of scope.

Stating these exclusions out loud accomplishes two things. It shows the interviewer you understand the full problem space. And it prevents them from assuming you forgot about something.

---
## Chapter 2: Entity Modeling

### Entity modeling as a process

Entity modeling is not about listing nouns. It is about identifying which nouns in the problem description deserve to become types in your code, and what role each type plays.

The process starts with a simple scan: underline every noun in your requirements. For elevator, you get: system, elevator, floors, request, hall call, destination, direction, controller. Now apply two filters.

First: does this noun have state that changes over time? State is data that the thing holds at any moment and that can be different tomorrow than it is today. An elevator has a current floor (changes every tick) and a direction (changes on reversal). A request has a floor and a type (fixed once created). A floor has nothing: it is a fixed label, not an actor.

Second: does this noun have behavior - methods it needs to run? An elevator moves, stops, and reverses. The controller dispatches and advances time. A request just exists. A floor does nothing.

Apply both filters and you get a clear rule: if a noun has state AND behavior, it earns a type. If it has state but no meaningful behavior, it stays a plain struct. If it has neither, it stays a primitive.

### Why Floor stays an integer

Floor passes neither filter. A floor is a position on a scale, not an actor. It holds no state that changes over time. It enforces no rules. It has no methods. Promoting it to a `Floor` type would add zero capability and 100% boilerplate. Every place you write `elevator.currentFloor` would now require `elevator.currentFloor.Value()` or some similar unwrapping. This is over-engineering in its purest form.

The rule: model the minimum that makes the algorithm work. A floor number is all you need.

### Why Request earns its own struct

Request is the interesting modeling decision. A naive design stores floors as plain integers in the elevator's queue. That feels clean and simple right up until you hit the direction-awareness problem.

Imagine an elevator at floor 1, moving UP. The queue contains two integers: `6` and `7`. The elevator stops at 6, then 7. Everything seems fine.

Now add this scenario: the elevator is at floor 1 moving UP. The queue contains `7`. Someone on floor 6 presses the DOWN button, wanting to go to floor 2. You add `6` to the queue.

```
Floor 9  |
Floor 8  |
Floor 7  |  <-- destination
Floor 6  |  <-- DOWN hall call (person wants to go down)
Floor 5  |
Floor 4  |
Floor 3  |
Floor 2  |
Floor 1  [E]  <-- elevator here, going UP
Floor 0  |
```

The elevator moves up: 2, 3, 4, 5, 6. It stops at floor 6 because `6` is in the queue. The passenger steps on, expecting to go DOWN. The elevator is going UP. The passenger rides all the way to floor 7, then back down to floor 2. That is a terrible experience, and it is caused by the model not capturing the *reason* the passenger is at that floor.

The fix is a `Request` struct that bundles floor and type together:

```go
type Request struct {
    Floor int
    Type  RequestType  // PICKUP_UP, PICKUP_DOWN, or DESTINATION
}
```

Now when the elevator arrives at floor 6 going UP, it looks for `Request{Floor: 6, Type: PICKUP_UP}`. It does not find one (the request is `PICKUP_DOWN`). It passes floor 6 without stopping. It reaches floor 7, serves the destination, reverses to DOWN, and on the way back stops at floor 6 where `Request{Floor: 6, Type: PICKUP_DOWN}` is waiting. The passenger gets exactly the elevator direction they wanted.

This is the key payoff: the `Request` type enables direction-aware stopping. Without it, the elevator cannot tell why it is supposed to stop at a given floor.

### The Value Object pattern

`Request` is a specific type of entity that design pattern literature calls a Value Object. A Value Object is a small struct defined entirely by its field values. Two `Request` instances with the same floor and type are interchangeable. There is no meaningful difference between a `Request{Floor: 5, Type: PICKUP_UP}` created on line 10 and another one created on line 50. They are equal in every way that matters.

This contrasts with entities like `Elevator`, which has identity: Elevator #1 and Elevator #2 are different even if they happen to be at the same floor with the same direction.

In Java and Python, implementing a Value Object requires overriding `equals()` and `hashCode()` (Java) or `__eq__` and `__hash__` (Python). Go gives you this for free. A Go struct is usable as a map key if and only if all its fields are comparable. The comparable types in Go include `int`, `string`, `bool`, `float64`, pointers, arrays (not slices), and structs whose fields are all comparable.

`Request` has two fields: `Floor int` and `Type RequestType` (which is `int` underneath, because it is declared as `type RequestType int`). Both are comparable. So `Request` is comparable with no extra implementation. You can write:

```go
requests := make(map[Request]struct{})
requests[Request{Floor: 5, Type: PICKUP_UP}] = struct{}{}
```

The empty struct `struct{}` is idiomatic Go for the "value" in a set. It occupies zero bytes. A `map[Request]struct{}` is a set of requests.

You might wonder: why not `map[Request]bool`? It works, but it carries false precision. A `bool` value suggests there are two meaningful states: true and false. But in a set, the only meaningful state is "present." Using `struct{}` communicates clearly that membership is all you care about.

### Why ElevatorController is stateless beyond its elevator list

The controller holds one piece of state: the slice of elevators it manages. It does not hold a queue of pending requests. When a hall call arrives, the controller immediately dispatches it to an elevator. The elevator's own request queue becomes the pending list.

This design is called immediate dispatch. The controller's role is coordination, not buffering.

The alternative is a queue-based controller that holds unassigned requests in its own list and assigns them lazily (perhaps only when elevators become idle). This is sometimes called deferred dispatch. It is better when all elevators are frequently busy and you want to consolidate trips, but it adds significant complexity: the controller needs a second pass each tick to try assigning queued requests to newly-available elevators.

For a 35-minute interview, immediate dispatch is the correct choice. It is simpler, correct, and covers the scenarios the interviewer cares about. If the interviewer asks "what if all elevators are busy?" you can explain that immediate dispatch still works - the elevator just adds the new request to its existing queue and serves it on the sweep.

The tradeoff to state out loud: immediate dispatch is simpler but can assign requests to suboptimal elevators because it does not wait to see whether a better elevator becomes available soon.

### Separation of concerns and Single Responsibility

The principle of Single Responsibility says each entity should have one job and one reason to change.

`Elevator` knows how to move, stop, and reverse. Its reason to change: the movement algorithm improves.

`ElevatorController` knows how to dispatch requests to elevators. Its reason to change: the dispatch algorithm improves.

`Request` knows its floor and type. Its reason to change: request types expand (which would be a new requirement).

Notice what `Elevator` does NOT know: which other elevators exist, what the building's floor count is, which request came from a hall call versus a button press inside. All of that is the controller's domain.

And what `ElevatorController` does NOT know: how the elevator moves, when it reverses, how it decides to stop. All of that is the elevator's domain.

When you find yourself putting dispatch logic inside `Elevator` (to avoid passing data between types), stop and ask: "is this the elevator's job or the controller's job?" The answer is almost always the controller's job. The boundary stays clean.

### The entity relationship diagram

```
ElevatorController
  |  manages
  |  1 : many
  v
Elevator (1..3)
  |  holds
  |  1 : many
  v
Request (0..*)
```

One controller manages multiple elevators. One elevator holds multiple pending requests. One request belongs to exactly one elevator at any time (after dispatch).

### Entity responsibility table

| Entity | State it holds | Behavior it owns | What it does NOT do |
|---|---|---|---|
| ElevatorController | Slice of Elevator pointers | Dispatch hall calls, advance all elevators each tick | Move elevators, track individual request state |
| Elevator | Current floor, direction, request queue | Move one floor per tick, stop at matching requests, reverse when needed | Dispatch to other elevators, know the building size |
| Request | Floor number, request type | None (Value Object) | Change state over time, enforce rules |

---

## Chapter 3: Design Patterns in This Problem

Design patterns fall into two categories in this guide. GoF patterns are named solutions from the "Gang of Four" book (Gamma, Helm, Johnson, Vlissides, 1994), which catalogued recurring object-oriented problems and gave names to their solutions. Architectural techniques are broader structural approaches that are widely used but not formally catalogued in GoF. Knowing the difference matters in interviews: if you say "I used the Singleton pattern here," you are making a GoF claim. If you say "I used a tick-based simulation," you are describing an architectural technique.

This chapter covers five patterns: four GoF patterns and one architectural technique. After the patterns, it covers SOLID, which is a set of design principles (not patterns) that evaluate whether a design is maintainable.

### GoF Pattern 1: State

#### What the pattern is

The State pattern models an object whose behavior changes based on its internal state. Instead of littering the object's methods with `if state == X: do this; if state == Y: do that`, you make the state explicit and use it to drive behavior.

In the full GoF formulation, you create a separate class (or struct) for each state and delegate behavior to the current state object. In Go, for a small number of states, a switch statement over an iota enum is a pragmatic and idiomatic lightweight version of the same idea.

#### How elevator applies it

The `Elevator` struct has a `direction` field of type `Direction`, which can be `IDLE`, `UP`, or `DOWN`. These are the three states. The `Step()` method produces completely different behavior depending on which state the elevator is in:

- In `IDLE`: the elevator does nothing if the queue is empty. If the queue is non-empty, it picks a direction and begins moving.
- In `UP`: the elevator moves toward higher floors, stops for `PICKUP_UP` and `DESTINATION` requests, passes `PICKUP_DOWN` requests without stopping, and reverses when there are no more requests ahead.
- In `DOWN`: the mirror image of `UP`.

The same method call, `Step()`, produces three different outcomes based on the `direction` field. That is the State pattern.

#### The state transition diagram

```
         new request arrives
              |
              v
         +-------+
         |       |
         | IDLE  |<----------+
         |       |           |
         +-------+           |
          |     |            | queue empties
  nearest |     | nearest    |
  is above|     | is below   |
          v     v            |
        +---+ +----+         |
        | UP| |DOWN|         |
        +---+ +----+         |
          |     |            |
          +--+--+            |
             |               |
             | no requests   |
             | ahead,        |
             | reverse       |
             |               |
         (UP <-> DOWN)       |
             |               |
             | queue empties +
             +---------------+
```

A label on the `UP <-> DOWN` arc means: when going UP with nothing above, switch to DOWN; when going DOWN with nothing below, switch to UP. The reversal transition does not return to IDLE - the elevator stays in the new direction and will check for stops on the next tick.

#### Why an enum plus switch is appropriate here

The full GoF State pattern uses a separate struct (or class) for each state, each implementing a common interface. For three states with overlapping behavior (all three states share the "check for stop at current floor" logic), that abstraction adds more indirection than clarity. A switch statement is simpler and lets the shared logic live in one place. Go programmers call this "good enough polymorphism" - enough structure to reason about, not so much that the boilerplate obscures the algorithm.

If the system had ten states with completely distinct behavior for each method, separate state structs would become worthwhile.

#### What goes wrong without it

Without an explicit `IDLE` state, the elevator has no defined behavior when its queue is empty. It would fall through to the movement logic and drift forever in whatever direction it was last going. The `IDLE` state is a safety valve: it is the explicit representation of "not doing anything," which stops the elevator dead when there is nothing to serve.

---

### GoF Pattern 2: Strategy

#### What the pattern is

The Strategy pattern defines a family of algorithms, encapsulates each one in a separate object, and makes them interchangeable. The object that uses the algorithm holds a reference to a strategy interface, not to a concrete algorithm. You can swap strategies at runtime without touching the code that uses them.

#### How elevator applies it

The `selectBestElevator` logic inside `ElevatorController` is a dispatch algorithm. Right now it is a private method, but it can be extracted into a pluggable strategy with a simple interface change:

```go
// DispatchStrategy is the interface any dispatch algorithm must satisfy.
type DispatchStrategy interface {
    SelectElevator(elevators []*Elevator, req Request) *Elevator
}
```

The controller then holds a field of this type:

```go
type ElevatorController struct {
    elevators []*Elevator
    strategy  DispatchStrategy
}
```

You can now create multiple strategies:

```go
// NearestFirstStrategy picks the closest elevator regardless of direction.
type NearestFirstStrategy struct{}

// LOOKStrategy uses the priority-tier dispatch with hasRequestsAtOrBeyond.
type LOOKStrategy struct{}
```

Each strategy implements `SelectElevator` differently. The controller never changes.

#### When to use an interface vs. a private method

Use an explicit interface when: you have multiple real implementations, you need to swap them at runtime (for A/B testing, for example), or you want to test the controller independently from the dispatch algorithm.

Use a private method when: you have one implementation with possible future extensions, and the overhead of defining an interface would add complexity without adding capability.

In an interview, the right answer is: implement the algorithm as a private method first, then proactively mention the Strategy pattern to the interviewer. The exact sentence to say: "I have implemented this as a private method. If you wanted to swap dispatch algorithms without touching the controller, I would extract this into a `DispatchStrategy` interface. That is the Strategy pattern."

#### The Open/Closed Principle connection

The Strategy pattern is the practical mechanism for the Open/Closed Principle: code is open to extension (you can add new algorithms) but closed to modification (adding a new algorithm does not require editing the controller). Adding a zone-based dispatch strategy for a 300-floor building means adding a new struct that implements `DispatchStrategy`. The controller code is untouched.

---

### GoF Pattern 3: Value Object

#### What the pattern is

A Value Object is a small, immutable object defined entirely by its field values. Identity does not matter: two Value Objects with identical fields are interchangeable. Value Objects are compared by value, not by reference.

#### How elevator applies it

`Request{Floor: 5, Type: PICKUP_UP}` is a Value Object. Two `Request` values with the same floor and type are identical in every meaningful way. There is no "Request #42" that is special because it arrived first or because a specific person submitted it. The request is just a (floor, type) pair.

This matters because the elevator's request queue is a set: it should hold each (floor, type) combination at most once. If two people on floor 5 both press UP, the elevator does not need to stop there twice. Adding the same `Request` twice to a `map[Request]struct{}` is a no-op: the map key already exists, so the second insert does nothing.

#### Go's automatic equality for comparable structs

In Go, a struct is usable as a map key when all its fields are comparable. Because `Request` has `Floor int` and `Type RequestType` (where `RequestType` is `type RequestType int`), both fields are comparable integers. Go compares structs field by field. Two `Request` values are equal if and only if their `Floor` and `Type` fields are equal.

This gives you set deduplication for free:

```go
requests := make(map[Request]struct{})
requests[Request{Floor: 5, Type: PICKUP_UP}] = struct{}{} // add
requests[Request{Floor: 5, Type: PICKUP_UP}] = struct{}{} // no-op: already present
fmt.Println(len(requests)) // prints 1
```

In Java you would write `equals()` and `hashCode()`. In Python you would write `__eq__` and `__hash__`. Go gives you both for free when all fields are comparable.

#### What goes wrong without it

Without `Request` as a Value Object with comparable fields, you cannot use it as a map key. You would be forced to manage the set manually - perhaps as a slice with linear search for membership tests, or as a `map[int]bool` that loses the type distinction. Both approaches either reduce correctness (the direction-aware stopping breaks down) or increase complexity (manual deduplication logic in `AddRequest`).

---

### GoF Pattern 4: Facade

#### What the pattern is

The Facade pattern provides a simplified interface over a complex subsystem. External code interacts with the facade, not with the subsystem's internal components. The facade hides complexity and provides a stable public API.

#### How elevator applies it

`ElevatorController` is the facade. External code calls exactly two methods: `RequestElevator(floor, type)` to dispatch a hall call, and `Step()` to advance time. That is the entire public surface.

External code never constructs an `Elevator` directly. It never calls `elevator.Step()` on an individual elevator. It never reads `elevator.requests` or `elevator.direction`. All of that internal complexity is hidden behind the controller.

```
External code
     |
     | RequestElevator(3, PICKUP_UP)
     | Step()
     v
ElevatorController   <--- the facade
     |
     | selectBestElevator()
     | elevator.AddRequest()
     | elevator.Step()
     v
Elevator (internal)
     |
     | hasRequestsAhead()
     | nearestRequestFloor()
     v
map[Request]struct{} (internal)
```

The benefit: if you change how elevators work internally (say, you switch from a map-based set to a sorted slice for the request queue), the external code never changes. It still calls the same two methods on the controller.

#### What goes wrong without it

Without the facade, external code would need to know how many elevators exist, how to construct them, how to call `Step()` on each one individually, and how to read their state to decide which to dispatch. Any internal change (adding a fourth elevator, changing the request storage format) would require changes in every place that constructs or iterates elevators. The facade is the single point of encapsulation.

---

### Architectural Technique: Tick-Based Simulation

#### What it is

Tick-based simulation is an architectural technique used in game engines, operating system schedulers, and interview problems. Time advances in discrete steps called ticks. Each tick, the system processes all pending events and updates all actor states. The caller controls when ticks happen by calling a `Step()` function.

In this elevator problem, one tick equals one floor of movement. Each call to `ElevatorController.Step()` causes every elevator to advance one unit: either move one floor, stop at a floor, or reverse direction.

```
Caller                     ElevatorController            Elevator 1    Elevator 2    Elevator 3
  |                               |                          |             |             |
  |-- Step() ------------------>  |                          |             |             |
  |                               |-- elevator.Step() ----> |             |             |
  |                               |                         | (advances)  |             |
  |                               |-- elevator.Step() -----------------> |             |
  |                               |                                      | (advances)  |
  |                               |-- elevator.Step() ----------------------------------> |
  |                               |                                                     | (advances)
  |<-- returns ------------------- |                                                    |
```

All three elevators advance on every tick. The controller does not know or care how each elevator decided to advance. It just tells each one to take one step.

#### Why this matters in interviews

Tick-based simulation has three properties that make it ideal for interviews.

Determinism: the same sequence of `RequestElevator` and `Step` calls always produces the same elevator states. There is no randomness, no concurrency, no timing sensitivity. A bug is always reproducible.

Testability: you can write tests that call `Step()` a specific number of times and assert exact elevator positions. No mocking, no time manipulation, no goroutines needed.

Decoupling: the system is decoupled from real clock time. You can run a 100-tick simulation in microseconds. You can pause between ticks to inspect state. You can add more ticks without changing any elevator logic.

#### How this differs from event-driven architecture

In an event-driven system, you register callbacks and a scheduler fires them asynchronously. `onFloorReached` fires when the motor controller says the car is at a floor. The arrival time is determined by physics and hardware, not by your code. The system reacts to events it did not initiate.

In a tick-based simulation, you initiate every event. You call `Step()`, and the system processes one unit of time. You decide when the next tick happens. This inversion of control - from reactive to proactive - is what makes simulations straightforward to reason about and test.

---

### SOLID Principles in This Design

| Principle | What it says | Where you see it in elevator |
|---|---|---|
| Single Responsibility | Each type has one job and one reason to change | `Elevator` handles movement; `ElevatorController` handles dispatch |
| Open/Closed | Open to extension, closed to modification | Add new dispatch strategies via `DispatchStrategy` without editing `ElevatorController` |
| Liskov Substitution | Subtypes can replace their base type without breaking callers | Any `DispatchStrategy` implementation can replace another without changing the controller |
| Interface Segregation | Interfaces are small and focused | `DispatchStrategy` has exactly one method: `SelectElevator` |
| Dependency Inversion | High-level modules depend on abstractions, not concrete types | `ElevatorController` depends on `DispatchStrategy` interface, not a specific algorithm struct |

SOLID is a checklist, not a checklist to complete at all costs. If your design satisfies all five principles naturally, great. If satisfying one principle requires introducing significant complexity for no real benefit, explain the tradeoff and choose simplicity. The ability to reason about that tradeoff is itself a senior-level skill.

---
## Chapter 4: Class Design in Detail

Now that we know *what* entities to build and *why*, let us look at *how* they are built in Go. This chapter walks through each type, field, and method with full explanation of the Go idioms involved.

### A note on Go's object model

Go does not have classes. Instead, it has structs (for data) and methods (for behavior). A method is a function with a special receiver argument that comes before the function name. You attach methods to a type by writing:

```go
func (e *Elevator) Step() { ... }
```

Here, `*Elevator` is the receiver. This method belongs to the `Elevator` type. The complete set of methods attached to a type is called its method set. The method set of `*Elevator` includes all methods with receiver `*Elevator` and also all methods with receiver `Elevator` (value receiver). This is how Go attaches behavior to data without inheritance.

### Pointer receivers vs. value receivers

A receiver can be either a pointer (`*Elevator`) or a value (`Elevator`). The difference is crucial.

A value receiver receives a copy of the struct. Any changes made inside the method are made to the copy and discarded when the method returns. Here is the mistake:

```go
// Wrong: uses value receiver. The change to direction is lost.
func (e Elevator) goIdle() {
    e.direction = IDLE  // modifies a copy, not the original
}
```

A pointer receiver receives a pointer to the original struct. Changes persist:

```go
// Correct: uses pointer receiver. The change to direction persists.
func (e *Elevator) goIdle() {
    e.direction = IDLE  // modifies the original through the pointer
}
```

The rule: if a method modifies any field of the receiver, use a pointer receiver. For this elevator design, every method on `Elevator` that changes state uses a pointer receiver. Methods that only read state (like `GetCurrentFloor()`) could use a value receiver, but the Go convention is to use pointer receivers consistently on a type once any method needs it, to avoid confusion.

### How Go interfaces work implicitly

Go interfaces work through implicit satisfaction. A type satisfies an interface automatically if it has all the methods the interface declares. There is no `implements` keyword, no declaration linking the type to the interface.

If you declare:

```go
type Mover interface {
    Step()
    GetCurrentFloor() int
    GetDirection() Direction
}
```

Then any type with those three methods automatically satisfies `Mover`. `*Elevator` has all three, so it satisfies `Mover` without writing anything extra. You can pass a `*Elevator` anywhere a `Mover` is expected. The compiler verifies this at the call site.

### The RequestType iota enum

`iota` is Go's built-in constant generator. Inside a `const` block, `iota` starts at 0 and increments by 1 for each constant in the block. You use it to define enumerated types:

```go
type RequestType int

const (
    PICKUP_UP   RequestType = iota // 0
    PICKUP_DOWN                    // 1
    DESTINATION                    // 2
)
```

This is idiomatic Go. The underlying type is `int`, which means `RequestType` values are comparable (usable as map keys), can be used in switch statements, and are zero-valued by default (the zero value is `PICKUP_UP`).

Adding a `String()` method makes these constants print readably. Without it, `fmt.Println(PICKUP_UP)` prints `0`:

```go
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
```

Now `fmt.Println(PICKUP_UP)` prints `PickupUp`. Any type that implements `String() string` satisfies the `fmt.Stringer` interface, and `fmt` functions call it automatically.

### The Direction iota enum

```go
type Direction int

const (
    IDLE Direction = iota // 0
    UP                    // 1
    DOWN                  // 2
)

func (d Direction) String() string {
    switch d {
    case IDLE:
        return "IDLE"
    case UP:
        return "UP"
    case DOWN:
        return "DOWN"
    default:
        return "Unknown"
    }
}
```

Note that `Direction` is a separate type from `RequestType`. Both are `int` underneath, but Go's type system treats them as distinct. You cannot accidentally pass a `RequestType` where a `Direction` is expected. This is the power of defined types in Go: type safety without runtime overhead.

### The Request struct and constructor

```go
// Request pairs a floor number with the reason for stopping.
// It is used as a map key, so all fields must be comparable.
type Request struct {
    Floor int
    Type  RequestType
}

func NewRequest(floor int, requestType RequestType) Request {
    return Request{
        Floor: floor,
        Type:  requestType,
    }
}
```

`NewRequest` is a constructor function. In Go, the convention is to name constructor functions `NewTypeName`. They are just regular functions that return a properly initialized value. There is no constructor syntax.

Notice that `NewRequest` returns `Request` (a value), not `*Request` (a pointer). This is correct for Value Objects: values are copied, not shared. There is no benefit to sharing a `Request` by pointer. It is small, immutable in practice, and should be copied freely.

### The Elevator struct

```go
type Elevator struct {
    currentFloor int
    direction    Direction
    requests     map[Request]bool  // the existing code uses bool; struct{} is more idiomatic
}

func NewElevator() *Elevator {
    return &Elevator{
        currentFloor: 0,     // all elevators start at the ground floor
        direction:    IDLE,
        requests:     make(map[Request]bool),
    }
}
```

The existing code uses `map[Request]bool`. The more idiomatic Go set is `map[Request]struct{}`, because `struct{}` is a zero-byte type that communicates "only membership matters." Both work; the guide uses `bool` to match the existing code.

`NewElevator` returns a `*Elevator` (pointer to Elevator). This is the right choice because:
- Elevator is a mutable actor. All callers should share the same instance.
- The controller holds a slice of `*Elevator` pointers. If we returned a value, Go would copy it into the slice and the controller would hold copies that do not share state with anything else.

Always return pointers from constructors of types that have mutable state.

### AddRequest: the contract

```go
func (e *Elevator) AddRequest(request Request) bool {
    // validate floor is in range
    if request.Floor < 0 || request.Floor > 9 {
        return false
    }
    // already at this floor: treat as immediately served
    if request.Floor == e.currentFloor {
        return true
    }
    // idempotent: adding a duplicate is a no-op (map key already exists)
    if e.requests[request] {
        return false
    }
    e.requests[request] = true
    return true
}
```

The contract of `AddRequest`:

Entry conditions: the elevator is in any state (IDLE, UP, or DOWN). The request has any floor and type.

Exit guarantees: if the floor is valid and not the current floor, the request is in the queue. If the floor is invalid or already current, the queue is unchanged. Returns true when the request is accepted (including the current-floor case), false when rejected.

The idempotent check (`if e.requests[request]`) prevents the same (floor, type) pair from being added twice. In Go, accessing a map with a key that does not exist returns the zero value for the value type. For `bool`, the zero value is `false`. So `e.requests[request]` is `false` when the request is not in the map, and `true` when it is. This is a common Go idiom for presence checks.

One subtlety: why does `AddRequest` return `false` when the request already exists, but `true` when the current floor matches? The intent is: `true` means "the request will be fulfilled," and `false` means "the request was rejected." A request for the current floor is fulfilled immediately (the elevator is already there). A duplicate request is not so much rejected as it is redundant - arguably it should return `true` too. This is a design decision you can debate with an interviewer.

### GetCurrentFloor and GetDirection

```go
func (e *Elevator) GetCurrentFloor() int {
    return e.currentFloor
}

func (e *Elevator) GetDirection() Direction {
    return e.direction
}
```

These are accessors that expose read-only views of the elevator's state to the controller. They use pointer receivers for consistency with the other methods on `*Elevator`, even though they do not mutate state.

The controller uses these to make dispatch decisions without needing direct access to the elevator's fields.

### The ElevatorController struct

```go
type ElevatorController struct {
    elevators []*Elevator
}

func NewElevatorController() *ElevatorController {
    return &ElevatorController{
        elevators: []*Elevator{
            NewElevator(),
            NewElevator(),
            NewElevator(),
        },
    }
}
```

The controller is stateless beyond the elevator list. The three elevators are created in the constructor. The controller is always the entry point: it holds the list, it dispatches, it advances time.

### RequestElevator: the public dispatch entry point

```go
func (c *ElevatorController) RequestElevator(floor int, requestType RequestType) bool {
    // validate range
    if floor < 0 || floor > 9 {
        return false
    }
    // DESTINATION must be added via a person inside an elevator, not via a hall call
    if requestType == DESTINATION {
        return false
    }

    request := NewRequest(floor, requestType)
    best := c.selectBestElevator(request)
    if best != nil {
        return best.AddRequest(request)
    }
    return false
}
```

`RequestElevator` is the facade's primary method. It validates, constructs a `Request`, selects the best elevator via the dispatch algorithm, and tells that elevator to accept the request.

Why does it reject `DESTINATION` type? Because destinations are pressed by passengers inside the elevator, not by people waiting in a hallway. The controller's public API represents the hall panel. Destination requests reach the elevator through a separate path in the simulation (the main demo adds them directly to an elevator for simplicity; a production system would expose a separate method like `PressDestination(elevatorID, floor)`).

### Step: the simulation clock

```go
func (c *ElevatorController) Step() {
    for _, e := range c.elevators {
        e.Step()
    }
}
```

`Step()` on the controller is eleven characters of Go that hide all the movement algorithm complexity. It tells each elevator to advance one tick. Order matters: elevators advance in slice order (elevator 0, then 1, then 2). For a deterministic simulation this is fine - the order is consistent across runs. If you needed truly parallel advancement (each elevator advances simultaneously with no ordering effect), you would advance them on a copy of state and swap atomically. For this simulation, sequential advancement is correct.

---

## Chapter 5: The Movement Algorithm

The movement algorithm is the heart of the elevator. Everything else in the design exists to support or constrain this algorithm. Let us build the intuition from scratch, starting with naive approaches and working up to the correct solution.

### Section 1: Why Naive Approaches Fail

#### FIFO (First In, First Out)

FIFO is the simplest possible approach: serve requests in the order they were received, using a queue instead of a set.

Starting state: elevator at floor 5, requests arrived in this order: floor 8, floor 3, floor 7.

```
Floor 9 |
Floor 8 |  <-- request (arrived first)
Floor 7 |  <-- request (arrived third)
Floor 6 |
Floor 5 | [E]  <-- elevator starts here
Floor 4 |
Floor 3 |  <-- request (arrived second)
Floor 2 |
Floor 1 |
Floor 0 |
```

Tick-by-tick movement (each arrow shows elevator position after that tick):

```
Tick 1:  5 -> 6  (heading toward floor 8)
Tick 2:  6 -> 7
Tick 3:  7 -> 8  (stop at floor 8, serve request 1)
Tick 4:  8 -> 7  (now heading toward floor 3)
Tick 5:  7 -> 6
Tick 6:  6 -> 5
Tick 7:  5 -> 4
Tick 8:  4 -> 3  (stop at floor 3, serve request 2)
Tick 9:  3 -> 4  (now heading toward floor 7)
Tick 10: 4 -> 5
Tick 11: 5 -> 6
Tick 12: 6 -> 7  (stop at floor 7, serve request 3)
```

Total floors traveled: 12. Direction changes: 2. Passenger at floor 7 watched the elevator go to 8, reverse all the way to 3, then come back up. From their perspective, the movement looks random.

#### Nearest-First (Greedy)

Nearest-first improves total travel by always going to the closest unserved request, regardless of direction.

Same starting state: elevator at floor 5, requests at floors 8, 3, 7.

Nearest to floor 5: floor 3 (distance 2) and floor 7 (distance 2). Tie. Lower floor wins: floor 3.

```
Tick 1:  5 -> 4  (heading toward floor 3)
Tick 2:  4 -> 3  (stop at floor 3, serve request)
         nearest remaining: floor 7 (distance 4) and floor 8 (distance 5). Floor 7 wins.
Tick 3:  3 -> 4  (heading toward floor 7)
Tick 4:  4 -> 5
Tick 5:  5 -> 6
Tick 6:  6 -> 7  (stop at floor 7, serve request)
         nearest remaining: floor 8 (distance 1).
Tick 7:  7 -> 8  (stop at floor 8, serve request)
```

Total floors traveled: 7. Direction changes: 1. Better than FIFO.

But there is a problem: the elevator went down to floor 3 first, even though floors 7 and 8 are only 2–3 floors above. A passenger at floor 7 watched the elevator descend away from them before eventually coming back. The movement is still confusing, and in a busy building with constant new requests, nearest-first can bounce the elevator back and forth inefficiently.

### Section 2: Intuition Behind the LOOK Algorithm

#### The naming distinction

The article calls the algorithm SCAN, but the implementation is actually LOOK. These are distinct algorithms with different reversal rules.

SCAN: the elevator reverses at the physical endpoints of the building (floor 0 and floor 9), regardless of whether any request exists there. It sweeps the full range every time.

LOOK: the elevator reverses as soon as there are no more requests ahead in the current direction. It only travels as far as needed.

The implementation in this guide uses LOOK. The elevator reverses when `hasRequestsAhead()` returns false, not when it hits a floor boundary. This is more efficient than SCAN.

#### The core intuition

LOOK's insight is simple: sweep in one direction, picking up everyone along the way, then reverse and sweep back. The elevator moves like a broom: all the way in one direction, then all the way back.

This minimizes direction changes. Instead of two reversals (FIFO) or one unnecessary reversal (nearest-first), the elevator reverses at the natural boundary of the request set. Passengers watching the direction indicator know exactly what to expect: if the elevator is going UP and they want to go UP, they wait for it. If they want to go DOWN, they wait for the return trip.

#### The disk scheduling connection

LOOK (and its sibling SCAN) is used in operating systems to schedule disk read/write head movement. A disk's read-write head sweeps over tracks, serving all requests in one direction before reversing. OS textbooks literally call this "the elevator algorithm." The analogy is perfect: the disk head is the elevator car, the tracks are the floors, and the read/write requests are the hall calls.

This connection comes up in senior interviews when the interviewer asks "have you seen this algorithm in other contexts?" Mentioning disk scheduling shows systems-level thinking.

#### LOOK trace on the same example

Same starting state: elevator at floor 5, going UP (nearest request is floor 8, above us), requests at floors 3, 7, 8.

```
Floor 9 |
Floor 8 |  <-- request
Floor 7 |  <-- request
Floor 6 |
Floor 5 | [E]  going UP
Floor 4 |
Floor 3 |  <-- request
Floor 2 |
Floor 1 |
Floor 0 |
```

```
Tick 1:  5 -> 6
Tick 2:  6 -> 7  (stop: request at 7 going UP)
Tick 3:  7 -> 8  (stop: request at 8 going UP)
         no requests above 8. Reverse to DOWN.
Tick 4:  at floor 8, direction now DOWN. Check for stop. No PICKUP_DOWN or DESTINATION. 
         hasRequestsAhead (DOWN): floor 3 < 8, yes. Move.
Tick 5:  8 -> 7
...
Tick 10: 7 -> 3 (stop: request at 3 going DOWN)
```

Wait, the request at floor 3 is a PICKUP_UP or a generic destination? Let me be precise. If the requests are all Destination type (someone is inside pressing buttons), the elevator stops for Destination regardless of direction. So:

Request types: {Floor:8, DESTINATION}, {Floor:7, DESTINATION}, {Floor:3, DESTINATION}.

```
Tick 1:  5 -> 6
Tick 2:  6 -> 7  (stop: DESTINATION at 7. Remove it.)
Tick 3:  7 -> 8  (stop: DESTINATION at 8. Remove it.)
         hasRequestsAhead (UP): any floor > 8? No. Reverse to DOWN.
Tick 4:  direction = DOWN. Check stop at 8: no destination, no PICKUP_DOWN. hasRequestsAhead (DOWN): floor 3 < 8? Yes. Move.
Tick 5:  8 -> 7
Tick 6:  7 -> 6
Tick 7:  6 -> 5
Tick 8:  5 -> 4
Tick 9:  4 -> 3  (stop: DESTINATION at 3. Remove it.)
```

Total floors traveled: 8. Direction changes: 1.

#### Algorithm comparison table

| Algorithm | Total floors traveled | Direction changes | Passenger predictability |
|---|---|---|---|
| FIFO | 12 | 2 | Poor: movement feels random |
| Nearest-first | 7 | 1 | Medium: still reverses mid-sweep |
| LOOK | 8 | 1 | High: sweeps predictably, riders know when to board |

LOOK uses one more floor than nearest-first in this example, but it reduces confusion for waiting passengers, handles concurrent requests better in a busy building, and prevents the "thrashing" problem where the elevator bounces between widely-separated floors.

---

### Section 3: The Step Function, Line by Line

The `Step()` method is the movement algorithm. Here is the full implementation with every case explained.

```go
// Step advances the elevator by one tick.
//
// Entry: requests may be empty or non-empty; direction may be IDLE, UP, or DOWN.
// Exit:  one of: (a) went IDLE because queue is empty; (b) picked direction from IDLE;
//        (c) stopped at current floor and removed matching requests;
//        (d) reversed direction because nothing is ahead; (e) moved one floor.
// The function returns after exactly one of these actions - it never moves AND stops
// in the same tick, and never stops AND reverses in the same tick.
func (e *Elevator) Step() {
    // --- phase 1: nothing to do ---
    if len(e.requests) == 0 {
        e.direction = IDLE
        return
    }

    // --- phase 2: pick direction if idle ---
    if e.direction == IDLE {
        // Find nearest request to establish initial direction.
        // tiebreaker: lower floor wins so behavior is deterministic across runs
        nextFloor := e.nearestRequestFloor()
        if nextFloor > e.currentFloor {
            e.direction = UP
        } else {
            e.direction = DOWN
        }
    }

    // --- phase 3: check if we stop at current floor ---
    pickupType := PICKUP_UP
    if e.direction == DOWN {
        pickupType = PICKUP_DOWN
    }
    pickupRequest := NewRequest(e.currentFloor, pickupType)
    destinationRequest := NewRequest(e.currentFloor, DESTINATION)

    if e.requests[pickupRequest] || e.requests[destinationRequest] {
        delete(e.requests, pickupRequest)
        delete(e.requests, destinationRequest)
        // don't move on the same tick we stop
        if len(e.requests) == 0 {
            e.direction = IDLE
        }
        return
    }

    // --- phase 4: reverse if nothing ahead ---
    if !e.hasRequestsAhead(e.direction) {
        e.toggleDirection()
        // return so next tick checks for stops in the new direction before moving
        return
    }

    // --- phase 5: move one floor ---
    if e.direction == UP {
        e.currentFloor++
    } else {
        e.currentFloor--
    }
}
```

#### Case 1: Nothing to do (phase 1)

If the request queue is empty, set direction to IDLE and return. Without this case, the elevator would fall through to phase 2, find no nearest request, and crash or produce undefined behavior. The early return ensures no other phase executes when the queue is empty.

#### Case 2: Pick direction if idle (phase 2)

When direction is IDLE but the queue is non-empty (a new request just arrived), the elevator needs to pick a direction. `nearestRequestFloor()` returns the floor of the closest request, with ties broken by lower floor number. If that floor is above the current floor, go UP; if below, go DOWN.

After this phase, direction is guaranteed to be UP or DOWN. Phase 3 can safely check for direction-specific stops.

#### Case 3: Stop at current floor (phase 3)

This is direction-aware stopping. Going UP, only stop for `PICKUP_UP` and `DESTINATION` at the current floor. Going DOWN, only stop for `PICKUP_DOWN` and `DESTINATION`.

A `PICKUP_DOWN` request at the current floor while going UP is explicitly ignored here. It stays in the map. The elevator will serve it on the return trip.

After removing the matching requests, return immediately. The elevator does not move on the same tick it stops. This models a real elevator: when the doors open at a floor, the car does not also move one floor in the same instant.

If the queue is now empty after stopping, set direction to IDLE immediately. This avoids a wasted tick where the elevator has no requests but non-IDLE direction.

#### Case 4: Reverse if nothing ahead (phase 4)

`hasRequestsAhead` checks whether any request exists in the current direction (above for UP, below for DOWN). It is type-agnostic: it checks ALL requests regardless of PICKUP_UP, PICKUP_DOWN, or DESTINATION. This is the key distinction from the stopping logic.

**Stopping is direction-aware**: only stop for requests that match your direction.

**Traveling is not**: go toward ALL requests, even ones you will pass without stopping on this sweep.

If there are no requests ahead, toggle direction and return immediately. The next tick will re-enter phase 3 and check for stops at the current floor in the new direction. This prevents the elevator from missing a stop at the reversal point.

#### Case 5: Move one floor (phase 5)

If we have not returned yet, move one floor in the current direction. This is the simplest case: increment or decrement `currentFloor` by 1.

### Three subtle behaviors

**The elevator does not move and stop in the same tick.** Phase 3 returns before phase 5. A stop always costs one full tick.

**The elevator does not stop and reverse in the same tick.** Phase 3 returns before phase 4. If the elevator stops at a floor and then has no requests ahead, it takes one more tick to reverse.

**`hasRequestsAhead` is type-agnostic.** The elevator travels toward a `PICKUP_DOWN` request even when going UP, because the PICKUP_DOWN is still in the queue and the elevator needs to serve it on the return trip. If `hasRequestsAhead` only checked for type-matching requests, the elevator would reverse too early and never reach the PICKUP_DOWN.

---

### Section 4: Direction-Aware Stopping in Detail

Let us trace a concrete scenario to make direction-aware stopping visceral.

Elevator state: floor 4, direction UP.
Requests in queue: `{Floor: 6, Type: PICKUP_DOWN}`, `{Floor: 8, Type: DESTINATION}`.

```
Floor 9 |
Floor 8 |  <-- DESTINATION (person inside going to 8)
Floor 7 |
Floor 6 |  <-- PICKUP_DOWN (person waiting, wants to go down)
Floor 5 |
Floor 4 | [E] going UP
Floor 3 |
Floor 2 |
Floor 1 |
Floor 0 |
```

**Tick 1: at floor 4, going UP.**
Phase 3: pickupRequest = {4, PICKUP_UP}. Not in queue. destRequest = {4, DESTINATION}. Not in queue. No stop.
Phase 4: hasRequestsAhead (UP): floor 6 > 4? Yes. Do not reverse.
Phase 5: move to floor 5.

**Tick 2: at floor 5, going UP.**
Phase 3: no {5, PICKUP_UP} and no {5, DESTINATION}. No stop.
Phase 4: floor 6 > 5. Do not reverse.
Phase 5: move to floor 6.

**Tick 3: at floor 6, going UP.**
Phase 3: pickupRequest = {6, PICKUP_UP}. Not in queue (it is PICKUP_DOWN). destRequest = {6, DESTINATION}. Not in queue. No stop.
Phase 4: hasRequestsAhead (UP): floor 8 > 6? Yes. Do not reverse.
Phase 5: move to floor 7.

The elevator passes floor 6 without stopping. The person waiting at floor 6 sees the elevator go past, direction indicator showing UP. They know to wait for the return trip.

**Tick 4: at floor 7, going UP.**
Phase 3: no {7, PICKUP_UP} and no {7, DESTINATION}. No stop.
Phase 4: floor 8 > 7. Do not reverse.
Phase 5: move to floor 8.

**Tick 5: at floor 8, going UP.**
Phase 3: pickupRequest = {8, PICKUP_UP}. Not in queue. destRequest = {8, DESTINATION}. In queue! Stop. Remove {8, DESTINATION}.
Queue now: `{Floor: 6, Type: PICKUP_DOWN}`.
Phase 5: NOT reached. Return.

**Tick 6: at floor 8. Queue has {6, PICKUP_DOWN}.**
Phase 1: queue not empty.
Phase 2: not IDLE.
Phase 3: pickupRequest = {8, PICKUP_UP}. Not in queue. destRequest = {8, DESTINATION}. Not in queue. No stop.
Phase 4: hasRequestsAhead (UP): floor 6 > 8? No. Reverse to DOWN.
Return.

**Tick 7: at floor 8, direction DOWN.**
Phase 3: pickupRequest = {8, PICKUP_DOWN}. Not in queue. destRequest = {8, DESTINATION}. Not in queue. No stop.
Phase 4: hasRequestsAhead (DOWN): floor 6 < 8? Yes. Do not reverse.
Phase 5: move to floor 7.

**Tick 8: at floor 7, going DOWN.** No stop. Move to floor 6.

**Tick 9: at floor 6, going DOWN.**
Phase 3: pickupRequest = {6, PICKUP_DOWN}. In queue! Stop. Remove it.
Queue now empty.
Set direction = IDLE.
Return.

Result: the person at floor 6 received a DOWN elevator exactly as they requested. They did not board an UP elevator and ride the wrong direction. The system served both requests correctly in 9 ticks.

---

### Section 5: The IDLE State

IDLE is not a convenience. It is a required third state.

Without IDLE, an elevator with an empty queue has no defined direction. It would fall through to phase 4 (reverse if nothing ahead), toggle direction, and then phase 5 would move it. The elevator would drift forever in an undefined direction, using CPU, simulating nonsense, and potentially interfering with the dispatch algorithm (a drifting elevator looks "busy" to the dispatcher).

The IDLE state provides a clean zero: the elevator is stationary, has no direction, and does nothing until a request arrives.

When a new request arrives (via `AddRequest`), the elevator's queue becomes non-empty. The next call to `Step()` reaches phase 2, computes the nearest request, and sets direction to UP or DOWN. The elevator begins moving on that tick. IDLE to moving is a one-tick transition.

#### The tiebreaker must be deterministic

When two requests are equidistant from the current floor, the tiebreaker rule is: choose the lower floor. This is implemented in `nearestRequestFloor()`:

```go
func (e *Elevator) nearestRequestFloor() int {
    var nearest *Request
    minDistance := int(^uint(0) >> 1) // MaxInt

    for request := range e.requests {
        req := request
        distance := abs(req.Floor - e.currentFloor)
        if distance < minDistance ||
            (distance == minDistance && (nearest == nil || req.Floor < nearest.Floor)) {
            minDistance = distance
            nearest = &req
        }
    }

    if nearest != nil {
        return nearest.Floor
    }
    return 0
}
```

The tiebreaker must be deterministic because Go map iteration is deliberately randomized. Iterating over a `map[Request]bool` produces a different order on each run. Without a consistent tiebreaker, the same queue state can produce different initial directions on different runs. That makes bugs unreproducible and tests flaky. The lower-floor tiebreaker is consistent and gives a predictable bias toward serving lower floors first when the elevator is equidistant from two options.

---
## Chapter 6: The Dispatch Algorithm

The dispatch algorithm lives inside `selectBestElevator`. It answers one question: given a hall call at a specific floor with a specific direction, which of the three elevators should receive it?

### The three dispatch strategies

#### Strategy 1: Nearest elevator (ignore direction)

The simplest possible strategy: pick the elevator with the smallest absolute distance to the requested floor, regardless of which way it is heading.

```go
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
```

Time complexity: O(N) where N is the number of elevators. For three elevators, this is effectively constant.

This is correct and takes about 30 seconds to implement. For a small building with light traffic, it works fine.

The problem: imagine someone on floor 5 presses UP. The nearest elevator is on floor 6, going DOWN. We dispatch it. Thanks to our `Request` type, the elevator will not stop at floor 5 while going DOWN - it will pass, reverse at the bottom of its queue, and come back UP. The person on floor 5 watches the elevator go past them, going the wrong way. This is poor experience.

#### Strategy 2: Direction-aware (basic)

Better: check whether the elevator is going in the right direction AND is positioned to reach the requested floor before reversing.

```go
func (c *ElevatorController) findCommittedToFloor(request Request) *Elevator {
    floor := request.Floor
    direction := UP
    if request.Type != PICKUP_UP {
        direction = DOWN
    }

    var nearest *Elevator
    minDistance := int(^uint(0) >> 1)

    for _, e := range c.elevators {
        // must be going the right direction
        if e.GetDirection() != direction {
            continue
        }
        // must be on the correct side of the requested floor
        if direction == UP && e.GetCurrentFloor() > floor {
            continue
        }
        if direction == DOWN && e.GetCurrentFloor() < floor {
            continue
        }
        // must actually extend to or past the requested floor
        if !e.hasRequestsAtOrBeyond(floor, direction) {
            continue
        }

        distance := abs(e.GetCurrentFloor() - floor)
        if distance < minDistance {
            minDistance = distance
            nearest = e
        }
    }
    return nearest
}
```

This has a flaw: it only returns a result if an elevator meets all three conditions. If no elevator does, it returns nil and the caller must fall back to another strategy. That is exactly the three-tier structure of `selectBestElevator`.

#### Strategy 3: Nearest idle

If no committed elevator exists, the next best option is an idle elevator positioned close to the requested floor. An idle elevator has no current passengers to serve, so picking it up is "free" - it was going to move anyway to serve someone, and now it moves to serve this person.

```go
func (c *ElevatorController) findNearestIdle(floor int) *Elevator {
    var nearest *Elevator
    minDistance := int(^uint(0) >> 1)

    for _, e := range c.elevators {
        if e.GetDirection() != IDLE {
            continue
        }
        distance := abs(e.GetCurrentFloor() - floor)
        if distance < minDistance {
            minDistance = distance
            nearest = e
        }
    }
    return nearest
}
```

### The priority decision tree

`selectBestElevator` combines the three strategies into a priority cascade:

```
selectBestElevator(request)
        |
        v
   [Tier 1] Is there a committed elevator?
   (Going same direction, on correct side,
    has stops at or beyond requested floor)
        |
     yes: use it
        |
        | no
        v
   [Tier 2] Is there an idle elevator nearby?
        |
     yes: use it
        |
        | no
        v
   [Tier 3] Use nearest elevator (fallback)
        |
     always returns something
```

```go
func (c *ElevatorController) selectBestElevator(request Request) *Elevator {
    if best := c.findCommittedToFloor(request); best != nil {
        return best
    }
    if best := c.findNearestIdle(request.Floor); best != nil {
        return best
    }
    return c.findNearest(request.Floor)
}
```

Tier 1 wins because committed elevators are passing through anyway - adding one more stop is nearly free. Tier 2 wins over tier 3 because idle elevators have no competing passengers. Tier 3 is the last resort: we pick the closest elevator regardless of state, accepting that it may add a stop to an already-busy elevator.

### The hasRequestsAtOrBeyond helper in depth

`hasRequestsAtOrBeyond` is the key check in tier 1. Without it, tier 1 dispatches to elevators that look committed but will actually reverse before reaching the requested floor.

The failure case: elevator at floor 3 going UP, single stop at floor 4 for a `PICKUP_UP` request. A hall call arrives at floor 7 for `PICKUP_UP`.

Without the check:
- The elevator is going UP, current floor 3, requested floor 7 (above). It looks committed.
- We assign the floor 7 request to it.
- The elevator reaches floor 4, stops, removes the request. hasRequestsAhead (UP): is there anything above floor 4? Yes, floor 7 (just added). So it continues to floor 7. Stops. OK, this actually works!

The problem is more specific: what if we check the elevator BEFORE adding the floor 7 request? `hasRequestsAtOrBeyond` inspects the elevator's existing queue. If the only existing request is at floor 4, `hasRequestsAtOrBeyond(7, UP)` returns false. So we correctly skip this elevator in tier 1 and fall through to tier 2 or 3. The elevator might still get the request (if it wins tier 3), but we did not prioritize it as a "committed" choice when its existing queue did not actually extend to floor 7.

The check also handles the case where the elevator has a `PICKUP_DOWN` at floor 9 while going UP. Does that count as "reaching floor 7"? No, because `PICKUP_DOWN` is not served while going UP. The elevator passes floor 9 going UP without stopping (a PICKUP_DOWN at floor 9 keeps the elevator moving toward 9, since `hasRequestsAhead` is type-agnostic, but the elevator will not stop at 9 going UP). After passing 9, it reverses. So a PICKUP_DOWN at floor 9 does NOT commit the elevator to serving PICKUP_UP at floor 7 on the upswing.

The implementation checks: going UP, does any request in the queue have `floor >= requestedFloor` AND type is `PICKUP_UP` or `DESTINATION`? Only those types are served while going UP.

```go
func (e *Elevator) hasRequestsAtOrBeyond(floor int, dir Direction) bool {
    for request := range e.requests {
        if dir == UP && request.Floor >= floor {
            if request.Type == PICKUP_UP || request.Type == DESTINATION {
                return true
            }
        }
        if dir == DOWN && request.Floor <= floor {
            if request.Type == PICKUP_DOWN || request.Type == DESTINATION {
                return true
            }
        }
    }
    return false
}
```

### Interview strategy: signaling sophistication without over-engineering

In a 35-minute interview, you will rarely have time to implement the full three-tier dispatch with `hasRequestsAtOrBeyond`. The smart play is:

1. Implement nearest-elevator dispatch in 2 minutes.
2. Get the movement algorithm working correctly.
3. Proactively tell the interviewer: "This dispatch is correct but naive. The smarter version has three tiers: committed elevators first, idle elevators second, nearest as fallback. Committed elevators also check whether their existing stops will actually reach the requested floor before reversing. I can implement that if you want to go deeper."

This shows you understand the full algorithm without spending 10 minutes on dispatch code at the expense of the movement algorithm, which is the harder and more interesting part.

---

## Chapter 7: The Full Go Implementation

This chapter presents the complete, compilable Go code. Every file is shown in full, with line-by-line explanation of non-obvious parts.

### Project layout

The existing code lives in a single `package main`. For learning purposes, the guide describes how to split it into separate files. All files stay in `package main` in the current project, which is a valid Go layout for a simple main package:

```
go_elevator_lld/
  go.mod               module definition
  request.go           RequestType iota enum and Request struct
  elevator.go          Elevator struct and all methods
  elevator_controller.go  ElevatorController and dispatch
  main.go              demonstration scenario
```

The `go.mod` file declares the module name and Go version. A Go module is a collection of packages with a common import path prefix. For a single-package project like this, `go.mod` simply declares the module name so `go build` and `go test` can find the code.

### File 1: request.go

This file defines the request type system. It is separate from elevator.go to make clear that `Request` is a Value Object with no dependency on the elevator mechanics.

```go
package main

// RequestType distinguishes the three reasons an elevator stops at a floor.
// Using an iota-based int type (rather than strings) makes Request comparable
// and usable as a map key with no extra implementation.
type RequestType int

const (
    PICKUP_UP   RequestType = iota // hall call: person wants to go up
    PICKUP_DOWN                    // hall call: person wants to go down
    DESTINATION                    // button inside elevator: no direction
)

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

// Request is a Value Object: two Requests with the same Floor and Type are equal.
// Both fields are int underneath, so Request is comparable and usable as a map key.
type Request struct {
    Floor int
    Type  RequestType
}

func NewRequest(floor int, requestType RequestType) Request {
    return Request{
        Floor: floor,
        Type:  requestType,
    }
}
```

The `String()` method on `RequestType` satisfies the `fmt.Stringer` interface. When you print a `Request` with `fmt.Printf("%v", req)`, Go calls `String()` on the `Type` field automatically.

`NewRequest` returns a value, not a pointer. `Request` is a Value Object - small, immutable in practice, and should be copied freely. There is no reason to share it by pointer.

### File 2: elevator.go

This file contains the elevator's state and the entire movement algorithm.

```go
package main

// Direction is the elevator's current travel state.
// IDLE means the elevator is stationary with no pending requests.
type Direction string

const (
    Up   Direction = "UP"
    Down Direction = "DOWN"
    Idle Direction = "IDLE"
)

// Elevator represents one car in the building.
// It knows its floor, direction, and which floors to stop at.
// It does not know about other elevators or the dispatch algorithm.
type Elevator struct {
    currentFloor int
    direction    Direction
    // requests is a set: map key is the request, value is a presence flag.
    // Using map[Request]bool because Request is comparable (all int fields).
    requests map[Request]bool
}

func NewElevator() *Elevator {
    return &Elevator{
        currentFloor: 0,    // all elevators start at ground floor
        direction:    Idle,
        requests:     make(map[Request]bool),
    }
}

// AddRequest adds a stop to this elevator's queue.
// Returns true if the request is accepted or already served (current floor).
// Returns false if the floor is out of range or the request is already queued.
func (e *Elevator) AddRequest(request Request) bool {
    if request.Floor < 0 || request.Floor > 9 {
        return false
    }
    if request.Floor == e.currentFloor {
        // already here: the request is immediately satisfied
        return true
    }
    if e.requests[request] {
        // duplicate: the set already contains this (floor, type) pair
        return false
    }
    e.requests[request] = true
    return true
}

// Step advances the elevator by one tick of the simulation.
//
// Entry: requests may be empty or non-empty; direction is IDLE, Up, or Down.
// Exit:  exactly one action was taken: went IDLE, picked direction, stopped at
//        floor, reversed direction, or moved one floor. Never two actions.
// Edge:  empty requests -> IDLE immediately, no movement.
//        IDLE with requests -> pick direction before checking stops.
//        Stop at floor -> return before checking hasRequestsAhead.
//        Reverse -> return before moving.
func (e *Elevator) Step() {
    // --- phase 1: nothing to do ---
    if len(e.requests) == 0 {
        e.direction = Idle
        return
    }

    // --- phase 2: pick direction if idle ---
    if e.direction == Idle {
        nextFloor := e.nearestRequestFloor()
        if nextFloor > e.currentFloor {
            e.direction = Up
        } else {
            e.direction = Down
        }
    }

    // --- phase 3: check if we stop at current floor ---
    pickupType := PICKUP_UP
    if e.direction == Down {
        pickupType = PICKUP_DOWN
    }
    pickupRequest := NewRequest(e.currentFloor, pickupType)
    destinationRequest := NewRequest(e.currentFloor, DESTINATION)

    if e.requests[pickupRequest] || e.requests[destinationRequest] {
        delete(e.requests, pickupRequest)
        delete(e.requests, destinationRequest)
        // don't move on the same tick we stop
        if len(e.requests) == 0 {
            e.direction = Idle
        }
        return
    }

    // --- phase 4: reverse if nothing ahead ---
    if !e.hasRequestsAhead(e.direction) {
        e.toggleDirection()
        // return so next tick checks for stops in the new direction
        return
    }

    // --- phase 5: move one floor ---
    if e.direction == Up {
        e.currentFloor++
    } else if e.direction == Down {
        e.currentFloor--
    }
}

// hasRequestsAhead returns true if any request (of any type) lies ahead
// in the given direction. Type-agnostic: the elevator travels toward ALL
// requests, but only stops for direction-matching ones.
func (e *Elevator) hasRequestsAhead(dir Direction) bool {
    for request := range e.requests {
        if dir == Up && request.Floor > e.currentFloor {
            return true
        }
        if dir == Down && request.Floor < e.currentFloor {
            return true
        }
    }
    return false
}

// hasRequestsAtOrBeyond checks whether this elevator's existing queue
// has stops it will actually serve (not just pass through) at or past
// the given floor in the given direction. Used by the dispatcher to
// avoid treating an elevator as "committed" when it will reverse early.
func (e *Elevator) hasRequestsAtOrBeyond(floor int, dir Direction) bool {
    for request := range e.requests {
        if dir == Up && request.Floor >= floor {
            if request.Type == PICKUP_UP || request.Type == DESTINATION {
                return true
            }
        }
        if dir == Down && request.Floor <= floor {
            if request.Type == PICKUP_DOWN || request.Type == DESTINATION {
                return true
            }
        }
    }
    return false
}

func (e *Elevator) toggleDirection() {
    if e.direction == Up {
        e.direction = Down
    } else if e.direction == Down {
        e.direction = Up
    }
}

// nearestRequestFloor finds the floor of the request closest to currentFloor.
// tiebreaker: lower floor wins so the result is deterministic across runs
// (Go map iteration order is randomized, so we must break ties explicitly).
func (e *Elevator) nearestRequestFloor() int {
    var nearest *Request
    minDistance := int(^uint(0) >> 1) // MaxInt

    for request := range e.requests {
        req := request
        distance := abs(req.Floor - e.currentFloor)
        if distance < minDistance ||
            (distance == minDistance && (nearest == nil || req.Floor < nearest.Floor)) {
            minDistance = distance
            nearest = &req
        }
    }

    if nearest != nil {
        return nearest.Floor
    }
    return 0
}

func (e *Elevator) GetCurrentFloor() int {
    return e.currentFloor
}

func (e *Elevator) GetDirection() Direction {
    return e.direction
}
```

#### Non-obvious details in elevator.go

The `Direction` type uses string constants (`"UP"`, `"DOWN"`, `"IDLE"`) rather than iota integers. This means `Direction` is NOT usable as a map key in the same way as `RequestType` (strings are comparable, so it does work, but strings take more memory than ints). The trade-off: string constants print readably with `fmt.Println` without needing a `String()` method. For an interview prototype, this is a reasonable shortcut.

The `int(^uint(0) >> 1)` expression is the idiomatic Go way to get `math.MaxInt` without importing the `math` package. `^uint(0)` is all bits set (maximum unsigned int). Right-shifting by 1 clears the sign bit, giving the maximum positive signed int.

`for request := range e.requests` iterates over the map. The `req := request` line inside the loop creates a local copy of the loop variable, which is necessary before taking its address (`&req`). This is a classic Go gotcha: the loop variable `request` is reused on each iteration. Taking `&request` outside the copy would give you the address of the loop variable, not the address of the specific iteration's value.

### File 3: elevator_controller.go

```go
package main

// ElevatorController is the facade: the single entry point for external code.
// It dispatches hall calls and advances the simulation clock.
// It does not know how elevators move internally.
type ElevatorController struct {
    elevators []*Elevator
}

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
// Returns true if the request was accepted by an elevator.
// Returns false if the floor is invalid or the type is DESTINATION
// (destinations are pressed inside the elevator, not at hall panels).
func (c *ElevatorController) RequestElevator(floor int, requestType RequestType) bool {
    if floor < 0 || floor > 9 {
        return false
    }
    if requestType == DESTINATION {
        return false
    }

    request := NewRequest(floor, requestType)
    best := c.selectBestElevator(request)
    if best != nil {
        return best.AddRequest(request)
    }
    return false
}

// Step advances every elevator by one tick.
// Elevators advance in slice order: deterministic, consistent across runs.
func (c *ElevatorController) Step() {
    for _, e := range c.elevators {
        e.Step()
    }
}

// selectBestElevator chooses the optimal elevator for a request using
// a three-tier priority: committed first, idle second, nearest as fallback.
func (c *ElevatorController) selectBestElevator(request Request) *Elevator {
    if best := c.findCommittedToFloor(request); best != nil {
        return best
    }
    if best := c.findNearestIdle(request.Floor); best != nil {
        return best
    }
    return c.findNearest(request.Floor)
}

// findCommittedToFloor finds an elevator already traveling toward the
// requested floor in the right direction, with existing stops that will
// carry it to or past the requested floor before reversing.
func (c *ElevatorController) findCommittedToFloor(request Request) *Elevator {
    floor := request.Floor
    direction := Up
    if request.Type != PICKUP_UP {
        direction = Down
    }

    var nearest *Elevator
    minDistance := int(^uint(0) >> 1)

    for _, e := range c.elevators {
        if e.GetDirection() != direction {
            continue
        }
        // elevator must be on the correct side: not already past the floor
        if (direction == Up && e.GetCurrentFloor() > floor) ||
            (direction == Down && e.GetCurrentFloor() < floor) {
            continue
        }
        // elevator's existing queue must reach or pass the requested floor
        if !e.hasRequestsAtOrBeyond(floor, direction) {
            continue
        }

        distance := abs(e.GetCurrentFloor() - floor)
        if distance < minDistance {
            minDistance = distance
            nearest = e
        }
    }
    return nearest
}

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
    return nearest
}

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

func abs(value int) int {
    if value < 0 {
        return -value
    }
    return value
}
```

### File 4: main.go

The demo initializes the system, queues hall calls and destinations, and runs enough ticks to show at least one reversal.

```go
package main

import "fmt"

func main() {
    ctrl := NewElevatorController()

    // Three hall calls at different floors with different directions
    ctrl.RequestElevator(2, PICKUP_UP)
    ctrl.RequestElevator(7, PICKUP_DOWN)
    ctrl.RequestElevator(5, PICKUP_UP)

    // Simulate two passengers already inside elevators pressing destination buttons.
    // In a real system, the controller would expose a PressDestination(elevatorID, floor) method.
    // For this demo, we add destinations directly to specific elevators.
    ctrl.elevators[0].AddRequest(NewRequest(8, DESTINATION))
    ctrl.elevators[1].AddRequest(NewRequest(3, DESTINATION))

    for tick := 1; tick <= 20; tick++ {
        fmt.Printf("--- Tick %d ---\n", tick)
        ctrl.Step()
        for i, e := range ctrl.elevators {
            queueSlice := make([]Request, 0, len(e.requests))
            for req := range e.requests {
                queueSlice = append(queueSlice, req)
            }
            fmt.Printf(
                "Elevator %d | Floor: %d | Dir: %s | Queue: %v\n",
                i+1,
                e.GetCurrentFloor(),
                e.GetDirection(),
                queueSlice,
            )
        }
        fmt.Println()
    }
}
```

#### What the demo demonstrates

After tick 1, each idle elevator gets a direction based on its nearest request. Elevators 1 and 2 start at floor 0. Elevator 1 has a DESTINATION at floor 8 and a PICKUP_UP at floor 2. Its nearest request is floor 2 (distance 2) and floor 8 (distance 8). Floor 2 is nearest, so it heads UP. Elevator 2 has a DESTINATION at floor 3, so it heads UP.

Elevator 3 is idle and receives the PICKUP_UP at floor 5 (dispatched by the controller). It heads UP.

Around tick 7–9, elevator 1 stops at floor 2 for the PICKUP_UP, then continues toward floor 8. This is where you see the stop-without-move behavior: one tick for the stop, then movement resumes.

Around tick 12–13, elevator 1 reaches floor 8 for the DESTINATION, reverses to DOWN (no UP requests above 8). This is the reversal you will see in the output.

The PICKUP_DOWN at floor 7 waits for a DOWN-direction elevator. After elevator 2 or 3 serves its initial destination and reverses, it will pick up the floor 7 PICKUP_DOWN on the return sweep.

---
## Chapter 8: Testing the Simulation

Tick-based simulations are naturally testable. The properties that make them good for interviews - determinism, no external dependencies, no real-time clock - also make them straightforward to test. The same sequence of `RequestElevator` and `Step` calls always produces the same elevator states. You can write tests that are completely free of goroutines, timers, and mocking.

### Test file conventions in Go

All test code lives in a file whose name ends in `_test.go`. The convention is `elevator_test.go` placed in the same directory as the code under test, with `package main` at the top (matching the package being tested). Test files are compiled only when running `go test` - they are excluded from normal builds.

Each test function must have the signature `func TestXxx(t *testing.T)` where `Xxx` is any name starting with a capital letter. The `t *testing.T` parameter provides methods like `t.Errorf`, `t.Fatalf`, and `t.Run` for reporting failures.

Run all tests with:

```
go test ./...
```

Run a specific test by name:

```
go test -run TestSingleDestination
```

Run with race detector enabled:

```
go test -race ./...
```

### Test 1: Single elevator, single destination

```go
func TestSingleDestination(t *testing.T) {
    ctrl := NewElevatorController()

    // Elevator starts at floor 0. Request destination at floor 4.
    ctrl.elevators[0].AddRequest(NewRequest(4, DESTINATION))

    // The elevator is at floor 0, destination at floor 4.
    // It needs 1 tick to pick direction (stays at 0, direction becomes UP).
    // Wait: phase 2 sets direction but doesn't move. Phase 5 moves.
    // Tick 1: phase2 sets UP, phase3 no stop, phase4 has requests ahead, phase5 moves to 1.
    // Tick 2: move to 2. Tick 3: move to 3. Tick 4: move to 4 -> stop.
    // So after 4 ticks, elevator 0 should be at floor 4, direction IDLE.

    for i := 0; i < 4; i++ {
        ctrl.Step()
    }

    e := ctrl.elevators[0]
    if e.GetCurrentFloor() != 4 {
        t.Errorf("expected floor 4, got %d", e.GetCurrentFloor())
    }
    if e.GetDirection() != Idle {
        t.Errorf("expected IDLE direction, got %s", e.GetDirection())
    }
}
```

This test verifies the basic movement: starting at floor 0, reaching floor 4 in exactly 4 ticks, and going IDLE when the queue empties.

### Test 2: Direction-aware stop

The elevator is going UP. A PICKUP_DOWN hall call exists at a higher floor. The elevator must NOT stop at that floor while going UP, and MUST stop on the return trip going DOWN.

```go
func TestDirectionAwareStop(t *testing.T) {
    ctrl := NewElevatorController()
    e := ctrl.elevators[0]

    // Put elevator at floor 0, heading toward floor 8 (destination).
    // Add a PICKUP_DOWN at floor 5 along the way.
    e.AddRequest(NewRequest(8, DESTINATION))
    e.AddRequest(NewRequest(5, PICKUP_DOWN))

    // Run until the elevator reaches floor 8 (8 ticks: floors 1..8, stop at 8).
    // During the upward sweep, it should pass floor 5 without stopping.
    stoppedAtFiveGoingUp := false
    for tick := 0; tick < 8; tick++ {
        ctrl.Step()
        if e.GetCurrentFloor() == 5 && e.GetDirection() == Up {
            // check if the PICKUP_DOWN is still in the queue (not consumed)
            if !e.requests[NewRequest(5, PICKUP_DOWN)] {
                stoppedAtFiveGoingUp = true
            }
        }
    }

    if stoppedAtFiveGoingUp {
        t.Error("elevator stopped at floor 5 for PICKUP_DOWN while going UP")
    }

    // Now run until the elevator stops at floor 5 going DOWN.
    // After reaching floor 8, it reverses. Floor 5 is below. It should stop there.
    stoppedAtFiveGoingDown := false
    for tick := 0; tick < 8; tick++ {
        ctrl.Step()
        if e.GetCurrentFloor() == 5 && !e.requests[NewRequest(5, PICKUP_DOWN)] {
            stoppedAtFiveGoingDown = true
            break
        }
    }

    if !stoppedAtFiveGoingDown {
        t.Error("elevator did not stop at floor 5 for PICKUP_DOWN while going DOWN")
    }
}
```

### Test 3: Dispatch correctness

Two elevators: one idle, one moving in the wrong direction. The controller should dispatch the hall call to the idle elevator.

```go
func TestDispatchPrefersIdle(t *testing.T) {
    ctrl := NewElevatorController()

    // Give elevator 0 a destination going UP, far from the request.
    ctrl.elevators[0].AddRequest(NewRequest(9, DESTINATION))

    // Run one tick so elevator 0 starts moving UP and is no longer IDLE.
    ctrl.Step()

    if ctrl.elevators[0].GetDirection() != Up {
        t.Fatal("elevator 0 should be going UP after one tick")
    }

    // Elevators 1 and 2 are still IDLE at floor 0.
    // Dispatch a PICKUP_UP at floor 3. Should go to elevator 1 or 2 (both idle).
    ctrl.RequestElevator(3, PICKUP_UP)

    // Elevator 0 is going UP, not idle. Elevator 1 or 2 should have the request.
    idleHasRequest := ctrl.elevators[1].requests[NewRequest(3, PICKUP_UP)] ||
        ctrl.elevators[2].requests[NewRequest(3, PICKUP_UP)]

    if !idleHasRequest {
        t.Error("expected an idle elevator to receive the request, but it went to the moving elevator")
    }
}
```

### Test 4: IDLE to moving transition

An elevator starts with no requests. After adding a request, the direction should become non-IDLE on the very next tick.

```go
func TestIdleToMovingTransition(t *testing.T) {
    ctrl := NewElevatorController()
    e := ctrl.elevators[0]

    // Verify IDLE at start.
    if e.GetDirection() != Idle {
        t.Fatal("elevator should start IDLE")
    }

    // Add a request.
    e.AddRequest(NewRequest(5, DESTINATION))

    // After one tick, direction should be UP (floor 5 is above floor 0).
    ctrl.Step()

    if e.GetDirection() == Idle {
        t.Error("elevator should not be IDLE after receiving a request and stepping")
    }
    if e.GetDirection() != Up {
        t.Errorf("expected UP, got %s", e.GetDirection())
    }
}
```

### Table-driven tests

Table-driven tests are the standard Go pattern for running the same test logic against multiple inputs. You define a slice of structs, each holding one test case (name, inputs, expected output). A `for range` loop runs each case in a sub-test named by the `name` field.

```go
func TestMovementScenarios(t *testing.T) {
    // Each case describes a starting state, a sequence of requests,
    // a number of ticks to run, and the expected final floor.
    cases := []struct {
        name          string
        requests      []Request
        ticks         int
        expectedFloor int
    }{
        {
            name:          "single destination above",
            requests:      []Request{{Floor: 3, Type: DESTINATION}},
            ticks:         3,
            expectedFloor: 3,
        },
        {
            name:          "single destination below (from floor 5)",
            requests:      []Request{{Floor: 2, Type: DESTINATION}},
            ticks:         3,
            expectedFloor: 2,
        },
        {
            name:          "two destinations, higher served first (LOOK going up)",
            requests:      []Request{{Floor: 4, Type: DESTINATION}, {Floor: 7, Type: DESTINATION}},
            ticks:         7,
            expectedFloor: 7,
        },
    }

    for _, tc := range cases {
        tc := tc // capture range variable for t.Run closure
        t.Run(tc.name, func(t *testing.T) {
            ctrl := NewElevatorController()
            e := ctrl.elevators[0]

            for _, req := range tc.requests {
                e.AddRequest(req)
            }

            // For the "below" test, we need to start the elevator at floor 5.
            // This shows how you can set up specific starting states in tests.
            if tc.name == "single destination below (from floor 5)" {
                e.currentFloor = 5
            }

            for i := 0; i < tc.ticks; i++ {
                ctrl.Step()
            }

            if e.GetCurrentFloor() != tc.expectedFloor {
                t.Errorf("after %d ticks: expected floor %d, got %d",
                    tc.ticks, tc.expectedFloor, e.GetCurrentFloor())
            }
        })
    }
}
```

The `tc := tc` line inside the loop is a Go idiom for capturing the loop variable in a closure. The `t.Run` callback is a closure. Without the capture, all iterations would share the same `tc` variable, and by the time the closures run, `tc` would hold the last iteration's value. After Go 1.22, the loop variable is captured per iteration automatically, but for compatibility the explicit capture is still common.

`t.Run` names each sub-test. When a sub-test fails, the output clearly states which case failed: `--- FAIL: TestMovementScenarios/two_destinations,_higher_served_first`. This is far more useful than a single failure message that could come from any of the cases.

---

## Chapter 9: Extending the Design

Each extension in this chapter shows the new requirement, identifies exactly which file and method changes, and explains what stays the same. Good design absorbs new requirements in localized changes. If a new requirement forces you to touch six files, that is a separation-of-concerns problem.

### Extension 1: Express elevator

**Requirement**: one elevator only stops at a fixed set of floors (lobby, 5, 9).

**Changes**: the `Elevator` struct gains an optional `expressFloors` field. `AddRequest` checks whether the floor is in the allowed set before accepting:

```go
type Elevator struct {
    currentFloor  int
    direction     Direction
    requests      map[Request]bool
    expressFloors map[int]bool // nil means all floors allowed
}

func (e *Elevator) AddRequest(request Request) bool {
    if request.Floor < 0 || request.Floor > 9 {
        return false
    }
    // express elevators only stop at their designated floors
    if e.expressFloors != nil && !e.expressFloors[request.Floor] {
        return false
    }
    if request.Floor == e.currentFloor {
        return true
    }
    if e.requests[request] {
        return false
    }
    e.requests[request] = true
    return true
}
```

The controller change: in `findCommittedToFloor`, prefer the express elevator for requests at express floors:

```go
// in selectBestElevator, check for express match before committed check
if ctrl.elevators[2].expressFloors[request.Floor] {
    if ctrl.elevators[2].AddRequest(request) {
        return true // dispatched to express
    }
}
// fall through to normal dispatch...
```

**What stays the same**: `Step()`, `hasRequestsAhead`, `hasRequestsAtOrBeyond`, and the rest of the dispatch logic are untouched.

**Tradeoff**: express elevator logic is now split between `Elevator.AddRequest` and the controller's dispatch. A cleaner design would encapsulate the "is this elevator suitable for this request?" decision in a single method.

### Extension 2: Canceling a request

**Requirement**: a passenger accidentally pressed the wrong floor button and wants to cancel.

**Change**: add `RemoveRequest` to `Elevator`. This is a one-liner:

```go
func (e *Elevator) RemoveRequest(request Request) {
    delete(e.requests, request)
}
```

The `delete` built-in on a Go map is a no-op if the key does not exist. No bounds checking needed.

Edge cases: if the elevator has already passed the floor, the request is simply not in the map anymore (it was removed when the elevator stopped). `delete` is a no-op. If the elevator is currently at the floor mid-stop, the request may have already been removed by `Step()`. Again, `delete` is a no-op. The method is safe to call at any time.

**What stays the same**: everything. This is a pure addition.

### Extension 3: Thread safety

**The problem**: the current simulation is single-threaded. In a real system, hall calls arrive from many physical panels concurrently, and the step loop runs on its own goroutine. Two goroutines touching the same data structure simultaneously causes a data race.

Go detects data races at test time with `go test -race`. Here is what a race looks like:

```
Goroutine A (hall call handler)          Goroutine B (step loop)
  |                                         |
  | RequestElevator(5, PICKUP_UP)           | Step()
  |   -> selectBestElevator()               |   -> elevator.Step()
  |   -> elevator.AddRequest()              |   -> for request := range e.requests
  |   -> e.requests[req] = true  <--+----  |   (reading map while A is writing)
  |                                  |      |
  |                                  +------+ RACE: concurrent map read+write -> panic
```

Go's runtime panics when two goroutines concurrently read and write a map. The race detector shows you the two goroutines and the lines involved.

**Solution A: sync.Mutex**

A mutex (mutual exclusion lock) ensures only one goroutine can access the shared data at a time.

```go
import "sync"

type ElevatorController struct {
    mu        sync.Mutex
    elevators []*Elevator
}

func (c *ElevatorController) RequestElevator(floor int, requestType RequestType) bool {
    c.mu.Lock()
    defer c.mu.Unlock()
    // ... rest of the method unchanged
}

func (c *ElevatorController) Step() {
    c.mu.Lock()
    defer c.mu.Unlock()
    for _, e := range c.elevators {
        e.Step()
    }
}
```

`defer c.mu.Unlock()` ensures the lock is released even if the method panics. This is the idiomatic Go pattern.

Tradeoff: while `Step()` holds the lock, no `RequestElevator` call can proceed (and vice versa). High-frequency hall call streams will block on the mutex whenever `Step()` is running.

**Solution B: Buffered channel**

A channel separates the two concerns entirely. The hall call goroutine writes to the channel. The step loop drains the channel at the start of each tick.

```go
type ElevatorController struct {
    elevators    []*Elevator
    pendingCalls chan Request // hall calls arrive here
}

func NewElevatorController() *ElevatorController {
    ctrl := &ElevatorController{
        elevators:    ...,
        pendingCalls: make(chan Request, 100), // buffered: callers don't block
    }
    return ctrl
}

func (c *ElevatorController) RequestElevator(floor int, requestType RequestType) bool {
    if floor < 0 || floor > 9 || requestType == DESTINATION {
        return false
    }
    // only writes to the channel; does not touch the map
    c.pendingCalls <- NewRequest(floor, requestType)
    return true
}

func (c *ElevatorController) Step() {
    // drain all pending hall calls into the working data structure
    for {
        select {
        case req := <-c.pendingCalls:
            best := c.selectBestElevator(req)
            if best != nil {
                best.AddRequest(req)
            }
        default:
            goto donedraining
        }
    }
donedraining:
    // now advance elevators: only the step loop touches the map
    for _, e := range c.elevators {
        e.Step()
    }
}
```

The channel approach has zero contention: the hall call goroutine only writes to the channel buffer, and the step loop only reads from it at tick boundaries. The map is never touched by two goroutines simultaneously.

Tradeoff: more complex to implement. The `goto` for breaking out of the select loop is ugly but idiomatic for this pattern (alternatively, wrap in a helper function).

**Comparison table**

| Approach | Implementation complexity | Contention behavior | Best for |
|---|---|---|---|
| sync.Mutex | Low | Blocks hall calls during step | Low-traffic, simple systems |
| Buffered channel | Medium | Zero contention between goroutines | High-frequency call streams |

### Extension 4: Priority passengers

**Requirement**: VIP passengers get the fastest available elevator regardless of current direction.

**Change**: add a `RequestVIP` method on the controller that calls `findNearest` directly (bypassing committed and idle checks):

```go
func (c *ElevatorController) RequestVIPElevator(floor int, requestType RequestType) bool {
    if floor < 0 || floor > 9 || requestType == DESTINATION {
        return false
    }
    request := NewRequest(floor, requestType)
    // nearest elevator regardless of direction or idle status
    best := c.findNearest(floor)
    return best.AddRequest(request)
}
```

**Fairness tradeoff**: VIP calls always get the closest elevator. If VIP calls are frequent, normal passengers may find that the nearest elevator is perpetually diverted to VIP service. A fairer design caps VIP diversions per minute or uses a dedicated VIP elevator.

### Extension 5: Configurable building

**Requirement**: move floor count and elevator count from hardcoded constants to constructor parameters.

**Change**: `NewElevatorController` gains parameters, and `AddRequest` uses a stored floor count:

```go
type ElevatorController struct {
    elevators  []*Elevator
    floorCount int
}

func NewElevatorController(elevatorCount, floorCount int) *ElevatorController {
    // validate parameters at the boundary - never assume valid input from callers
    if elevatorCount <= 0 || floorCount <= 0 {
        panic("elevatorCount and floorCount must be positive")
    }
    elevators := make([]*Elevator, elevatorCount)
    for i := range elevators {
        elevators[i] = NewElevator(floorCount)
    }
    return &ElevatorController{elevators: elevators, floorCount: floorCount}
}
```

`Elevator` gains a `floorCount` field and uses it in `AddRequest`:

```go
func (e *Elevator) AddRequest(request Request) bool {
    if request.Floor < 0 || request.Floor >= e.floorCount {
        return false
    }
    // ... rest unchanged
}
```

**What stays the same**: `Step()`, all movement algorithm logic, and all dispatch logic. Only validation boundaries change.

---

## Chapter 10: What You Have Learned and Where to Go Next

### LLD concepts covered

Requirements gathering: asking clarifying questions before touching code is not politeness - it is risk management. Each question eliminates a class of implementation mistakes.

Entity modeling: use the noun-spotting process to find candidate entities, then apply the state-and-behavior filter. Only promote to a type when both conditions are met.

Separation of concerns: each entity has one job. When you feel pulled to add dispatch logic to the elevator or movement logic to the controller, that feeling is a sign that concerns are bleeding.

Value Object: a struct defined entirely by its values, usable as a map key in Go when all fields are comparable. Gives you set semantics for free.

Immediate dispatch: the controller assigns requests to elevators as they arrive, without buffering. Simple, correct, and explainable.

Tick-based simulation: time advances in discrete steps. The caller controls the clock. Makes the system deterministic, testable, and decoupled from real time.

### Design patterns covered

State: direction field drives different behavior in `Step()`. IDLE, UP, and DOWN are the three states with explicit transitions.

Strategy: dispatch algorithm is pluggable via `DispatchStrategy` interface. Implementations are interchangeable without touching the controller.

Value Object: `Request` is comparable by value. Two requests with the same floor and type are identical.

Facade: `ElevatorController` is the single entry point. External code never touches individual elevators.

### Architectural techniques covered

LOOK algorithm: sweep in one direction, picking up all matching requests, then reverse when nothing remains ahead. Minimizes direction changes and creates predictable passenger experience.

Three-tier dispatch: committed elevators first, idle elevators second, nearest as fallback. Each tier handles a distinct scenario.

Map-as-set: `map[Request]bool` (or `map[Request]struct{}`) gives O(1) membership test and automatic deduplication.

### Go idioms covered

Pointer receivers for mutation: use `*Elevator` receiver when the method modifies the struct.

Iota for enums: `type RequestType int` with `const ( X RequestType = iota )` gives type-safe constants with zero overhead.

Struct as map key: works when all fields are comparable. `Request` qualifies automatically.

Constructor functions: `NewElevatorController()` convention guarantees initialization.

`for range` over map: iteration order is randomized - always use explicit tiebreakers when the result must be deterministic.

`defer` for cleanup: `defer mu.Unlock()` ensures the lock is always released.

Table-driven tests: define cases as a struct slice, loop with `t.Run()`, get per-case failure messages.

### Skills map

After this guide, you can:

1. Ask structured clarifying questions in an LLD interview before touching code.
2. Apply the noun-spotting and state-and-behavior filter to identify entities in any problem.
3. Explain the LOOK algorithm from first principles and compare it to FIFO and nearest-first.
4. Implement a tick-based simulation with multiple independent actors advancing simultaneously.
5. Apply the Facade, State, Strategy, and Value Object patterns and name them in an interview.
6. Use Go struct map keys for O(1) set semantics without any extra implementation.
7. Use pointer receivers correctly and explain the value-receiver mistake.
8. Write table-driven tests for deterministic simulations.
9. Extend a design (express elevators, thread safety, VIP priority) without rewriting the core.
10. Discuss the SOLID principles with specific code references rather than abstract definitions.

### How elevator relates to other LLD problems

**Parking lot** is the most natural next problem. It uses entity modeling and tick-based simulation but replaces the scheduling algorithm with capacity constraints and spot allocation. The dispatch question becomes: which spots are available, and how do you allocate them efficiently? There is no direction-aware stopping. The Value Object pattern appears again (a parking spot identified by row and number).

**Vending machine** is simpler in scope but richer in state machine. The vending machine has more states (IDLE, COIN_INSERTED, DISPENSING, RETURNING_CHANGE) but only one actor. It is excellent practice for the full GoF State pattern with separate state structs, because the behavior difference between states is large enough to justify the abstraction overhead.

**Ride-sharing system** is harder than elevator in every dimension. Matching is dynamic (drivers move continuously, not on fixed tracks). Demand fluctuates in real time. Dispatch heuristics must account for ETA, surge pricing, driver preferences, and passenger ratings. The elevator dispatch algorithm is a warm-up for the matching algorithm here. The SOLID principles and the Strategy pattern are directly reusable.

### Practice exercises

**Exercise 1: PrintBuilding()**

Add a `PrintBuilding()` method to `ElevatorController` that renders the full building state as an ASCII cross-section. Floors appear as rows (floor 9 at top, floor 0 at bottom). Elevators appear as columns. Each elevator's current floor shows its direction indicator (`^` for UP, `v` for DOWN, `=` for IDLE). A blank row shows other floors. Example output for 3 elevators with elevator 1 at floor 3 going UP and elevator 2 at floor 7 going DOWN:

```
Floor 9 |   |   |   |
Floor 8 |   |   |   |
Floor 7 |   | v |   |
Floor 6 |   |   |   |
Floor 5 |   |   |   |
Floor 4 |   |   |   |
Floor 3 | ^ |   |   |
Floor 2 |   |   |   |
Floor 1 |   |   |   |
Floor 0 |   |   |   |
```

**Exercise 2: True SCAN**

Implement SCAN (as opposed to LOOK). In SCAN, the elevator reverses at floor 0 and floor 9 regardless of whether any request exists there. The reversal condition in `Step()` changes from `!hasRequestsAhead()` to `currentFloor == 0 || currentFloor == maxFloor`. Write a test that starts an elevator at floor 5 going UP with requests only at floor 7. With LOOK, it reverses at floor 7. With SCAN, it continues to floor 9 before reversing. Verify this difference in a `t.Run` sub-test.

**Exercise 3: Passenger load simulation**

Each `Elevator` gains a `capacity int` and a `passengerCount int`. When the elevator stops at a floor for a `PICKUP_UP` or `PICKUP_DOWN`, increment `passengerCount`. When it stops at a floor for a `DESTINATION`, decrement it. If `passengerCount >= capacity` when a new pickup arrives, `AddRequest` returns false. The controller's `RequestElevator` must then try the next best elevator, and if all are at capacity, it should hold the request in a controller-level pending queue and retry on the next tick.

This exercise combines the queue-based controller design (mentioned as an alternative in Chapter 2) with the capacity constraint. It is a realistic simulation of a real building at rush hour.

### Recommended next problems

Study these in order, building on what you have learned here.

1. Parking lot: capacity management and spot allocation. Similar tick-based structure, different algorithm.
2. Task scheduler: pure scheduling problem without physical movement. Practice the Strategy pattern with multiple scheduling algorithms (FIFO, round-robin, priority queue).
3. Ride-sharing system: dynamic matching with real-time location updates. The elevator dispatch algorithm is a direct warm-up for the matching heuristics here.

---

*Guide complete. All chapters written.*

---

## Class Diagram

```mermaid
classDiagram
    class ElevatorController {
        -elevators []*Elevator
        +NewElevatorController() *ElevatorController
        +RequestElevator(floor int, requestType RequestType) bool
        +PressDestination(elevatorIndex int, floor int) bool
        +Step()
        -selectBestElevator(request Request) *Elevator
        -findCommittedToFloor(request Request) *Elevator
        -findNearestIdle(floor int) *Elevator
        -findNearest(floor int) *Elevator
    }

    class Elevator {
        -currentFloor int
        -direction Direction
        -requests map[Request]struct{}
        +NewElevator() *Elevator
        +AddRequest(request Request) bool
        +Step()
        +GetCurrentFloor() int
        +GetDirection() Direction
        -hasRequestsAhead(dir Direction) bool
        -hasRequestsAtOrBeyond(floor int, dir Direction) bool
        -toggleDirection()
        -nearestRequestFloor() int
    }

    class Request {
        +Floor int
        +Type RequestType
        +NewRequest(floor int, requestType RequestType) Request
    }

    class Direction {
        <<type string>>
        Up
        Down
        Idle
    }

    class RequestType {
        <<type int>>
        PICKUP_UP
        PICKUP_DOWN
        DESTINATION
        +String() string
    }

    ElevatorController "1" *-- "3" Elevator : manages fleet
    Elevator "1" o-- "many" Request : queues stops
    Request --> RequestType : typed by
    Elevator --> Direction : state machine
```

---

## Complete Implementation

### request.go
```go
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
```

### elevator.go
```go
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
```

### elevator_controller.go
```go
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
```

### main.go
```go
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
```

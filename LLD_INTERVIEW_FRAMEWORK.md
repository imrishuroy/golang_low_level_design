# LLD Interview Framework

A structured guide for 45–60 minute Low Level Design / Object Oriented Design interviews.

---

## What the interview actually tests

LLD interviews do not test whether you can write complete, compilable code. They test whether you can **think in systems**: identify the right classes, draw clean ownership boundaries, apply patterns purposefully, and defend your choices. The code (or pseudo-code) is just the medium for demonstrating that thinking.

What interviewers score you on:
- Did you clarify before designing?
- Do your classes have one clear job?
- Do rules live in the right place (the entity that owns the data)?
- Did you name the trade-offs you made?
- Can your design absorb a follow-up change without a full rewrite?

---

## The 5-Step Delivery Framework

```
Requirements → Entities → Class Design → Implementation → Extensibility
   ~5 min        ~3 min     ~10–15 min       ~10 min         ~5 min
```

This is the HelloInterview framework. Work through it in order. If the interviewer pulls you off-track (a good sign  -  they're digging), follow their lead and gently return.

---

### Step 1  -  Requirements (~5 minutes)

The prompt is intentionally vague ("Design a board game"). Your job is to turn it into a testable spec before touching any design.

**Four themes to probe:**

| Theme | Question to ask |
|---|---|
| **Primary capabilities** | What operations must the system support? |
| **Rules and completion** | What conditions define success, failure, or state transition? |
| **Error handling** | How should the system respond to invalid inputs? |
| **Scope boundaries** | What is explicitly out of scope (UI, storage, networking)? |

Write the final requirements on the board. Mark what is out of scope  -  it signals discipline and prevents scope creep.

**Example output for "Design a Board Game":**
```
Requirements:
1. Two players take turns moving on a grid board in one of four directions.
2. Movement is blocked by obstacles; a blocked player can retry on the same turn.
3. The turn advances only on a successful (unblocked) move.
4. A player collects a coin when landing on a coin cell; score increments by 1.
5. After a coin is collected, a new coin spawns randomly on an empty non-obstacle cell.
6. Players are placed at non-obstacle starting positions validated at construction time.

Out of scope:
- Win conditions (game tracks scores only)
- UI / rendering
- Networking / remote multiplayer
```

---

### Step 2  -  Entities and Relationships (~3 minutes)

Scan your requirements and extract the **meaningful nouns**  -  things that maintain state or enforce rules. Things that are just data attached to something else stay as fields, not classes.

**Filter test:**
- Does it maintain changing state or enforce a rule? → its own class.
- Is it just a value attached to something else? → a field.

**Define relationships** after listing entities:
- Which entity is the **orchestrator** (drives the main workflow)?
- Which entities own durable state?
- How do they depend on each other (has-a, uses, contains)?

**Whiteboard notation**  -  no UML required. Simple boxes and arrows are enough:
```
Entities:
- Game (orchestrator)
- Board
- Player
- GameService
- CoinSpawnStrategy (interface)

Relationships:
- Game → has a Board
- Game → has many Players
- Game → has a GameService (drives the move + coin lifecycle)
- GameService → has a MovementService and a CoinService
- CoinService → has a CoinSpawnStrategy (Strategy Pattern)
```

---

### Step 3  -  Class Design (~10–15 minutes)

Turn each entity into a class outline. For each class answer two questions:

1. **State**  -  What does this class need to remember to enforce the requirements?
2. **Behavior**  -  What operations does the outside world call on it?

Work top-down: start with the orchestrator, then supporting entities. Anchor everything back to requirements  -  if a field or method doesn't satisfy a listed requirement, don't add it.

**Key rule  -  "Tell, Don't Ask":**  
Rules and lifecycle checks belong in the class that owns the relevant data. The orchestrator coordinates; it doesn't reach inside other objects to make their decisions for them.

**Example  -  Game:**
```
Game  -  State:
  - board: *Board
  - players: []*Player
  - service: *GameService
  - currentTurn: int        // index into players; unexported to prevent external mutation
  - status: GameStatus      // InProgress or Finished

Game  -  Behavior:
  + NewGame(board, service) (*Game, error)
  + PlayTurn(direction Direction) error
  + CurrentPlayer() *Player
  + PrintScores()
```

**What about UML?**  
Skip it unless the interviewer asks. Modern engineers design in code. Simple boxes, arrows, and labels communicate structure faster. If asked for UML, check whether simplified class notation is acceptable  -  it almost always is.

---

### Step 4  -  Implementation (~10 minutes)

Ask the interviewer before writing: *"Do you want working code in Go/Java/Python, or is pseudo-code fine?"* Different companies expect different levels. Most want pseudo-code or key methods  -  not every line.

**Implement in this order:**

1. **Happy path first**  -  the normal flow when everything works. Makes the method's purpose clear before edge cases cloud it.

2. **Edge cases second**  -  enumerate the failure modes: invalid inputs, unavailable resources, illegal state transitions, concurrent modifications. This shows production-level thinking.

3. **Verify with a walkthrough**  -  after writing the core method, trace through a concrete scenario step by step (initial state → inputs → state changes → output). Catch logical bugs before the interviewer does.

**What to implement in an interview:**
- The orchestrator's core public methods (the happy path + 1–2 failure modes)
- Any method with non-trivial logic (state transition, validation, resource consumption)
- The key interface(s) with 1 concrete implementation

**What to skip (mention, don't code):**
- Boilerplate constructors, getters, setters
- Logging, metrics, tracing
- UI / serialization / persistence

**Example pseudo-code (GameService.MovePlayer):**

> Strategy Pattern note: `gameService.MovePlayer()` calls `coinService.Respawn()`,
> which delegates to whichever CoinSpawnStrategy is injected at construction.
> `RandomCoinSpawnStrategy.Spawn` = pick a random empty non-obstacle cell.
> Same interface method; swapping strategies does not touch any service class.

```
// GameService.MovePlayer  -  called each turn to advance a player one step
func MovePlayer(player, direction):
    dest = board.NextPosition(player.Position, direction)

    if not board.IsInBounds(dest):
        return false, error("cannot move: position out of bounds")
    if board.IsObstacle(dest):
        return false, error("cannot move: obstacle at destination")

    // Move first so respawn cannot land on the destination before the player arrives.
    // Order matters: move, then collect, then respawn. Reversing any step breaks invariants.
    player.Position = dest

    if board.HasCoin(dest):
        coinService.Collect(player, dest)   // score++ and clear coin from cell

    respawnErr = coinService.Respawn()      // strategy pattern: finds a random empty cell
    return true, respawnErr                 // true = turn consumed; respawn error is non-fatal
```

**Pattern reminder:** Patterns are tools, not goals. Force-fitting a pattern where it adds no value is a red flag. Introduce one when it solves a specific problem in your design.

---

### Step 5  -  Extensibility (~5 minutes, senior levels)

The interviewer will propose a "what if" change to test whether your design can absorb it cleanly. Stay high level  -  point to where the change lands, not write new code.

**How to respond:**
1. Name which class(es) are affected.
2. Explain why the change is isolated (or why it's not and what you'd refactor).
3. Use the pattern name if one already applies.

**Example exchange:**
> *"How would you change the coin respawn logic  -  say, spawn near the player instead of randomly?"*

> "I'd create a new `NearPlayerCoinSpawnStrategy` struct implementing the `CoinSpawnStrategy` interface. `GameService` and `CoinService` do not change  -  they depend on the interface, not the concrete type. That's the Strategy pattern paying off: the respawn algorithm is a plug-in."

---

## Time Budget Cheatsheet

| Phase | Time | What to deliver |
|---|---|---|
| Requirements | 5 min | Spec written on board, out-of-scope listed |
| Entities | 3 min | Named entities + relationship arrows |
| Class Design | 10–15 min | State + behavior outline for each class |
| Implementation + Verification | 12 min | 2–3 core methods + scenario trace to catch bugs |
| Extensibility | 5 min | Follow-up responses, stay high level |

**Pacing note:** These budgets total 35–40 minutes. A 45-minute interview leaves ~5–10 minutes; a 60-minute interview leaves ~15–20. Use the buffer to: implement a second concrete type ("let me show Tea as well"), go deeper on a tricky edge case the interviewer probed, or add concurrency guards if the interviewer is senior-focused. Never sit silent  -  if you're ahead of schedule, say "I have time  -  where would you like me to go deeper?"

---

## What to Code vs. What to Sketch

| Always code | Sketch / mention only |
|---|---|
| Core state machines (key transitions) | Boilerplate getters/setters |
| Validation logic (the "can it?" check) | Full CRUD if not the focus |
| Resource consumption (the "do it" step) | Logging, metrics, tracing |
| The pattern's key method (Strategy.Execute, Observer.Notify) | Serialization / persistence |
| Concurrency guards (lock acquisition, check-then-act) | UI rendering |

**Rule of thumb:** If removing the method would break the demo scenario you're tracing, code it. If it's plumbing that any framework provides, say "I'd use standard X for this" and move on.

---

## Level-Specific Signals

### Junior / New Grad
- Gets entities and relationships right.
- Implements the happy path without guidance.
- Uses at least one pattern correctly.
- Leaves extensibility open-ended but doesn't break anything.

### Mid-Level
- Spots and handles 2–3 edge cases unprompted.
- Applies SOLID principles without being asked.
- Explains why a pattern was chosen (not just that it was used).
- Handles basic concurrency: identifies where state is shared, proposes a lock.

### Senior
- Drives the requirements conversation; flags ambiguous specs.
- Identifies the TOCTOU race (validate then consume) and discusses trade-offs.
- Knows what NOT to build  -  explicit out-of-scope decisions.
- Thread-safety first class: lock granularity, deadlock avoidance, copy-before-notify pattern for observers (see Observer section below for definition).
- Answers extensibility questions by pointing to clean seams, not rewriting.
- Discusses rollback, partial failure, and idempotency for resource-consuming operations.

---

## Common Mistakes

| Mistake | Fix |
|---|---|
| Jumping to code before clarifying | Always write requirements first  -  2 minutes of clarification saves 20 of refactoring |
| God object  -  one class does everything | Apply SRP: if you need "and" to describe what a class does, split it |
| Rules in the wrong class | "Tell, don't ask"  -  rules live in the entity that owns the data |
| Deep inheritance chains | Favor interfaces + composition; inheritance breaks on the third edge case |
| Naming classes before clarifying | Class names are design output, not design input |
| Pattern for pattern's sake | Introduce a pattern only when it solves a concrete problem in your design |
| Silent coding | Think out loud  -  the interviewer scores your reasoning, not just the output |
| Skipping the walkthrough | A concrete trace catches bugs you don't see reading code top-to-bottom |
| Concurrency blindness | For any shared mutable state, ask: "what breaks if two requests arrive simultaneously?" |
| Modeling every noun as a class | Fields first, classes when state or behavior justifies it |

---

## When You've Never Seen the Problem Before

This happens to everyone. The interviewer says "Design a pub/sub message broker" or "Design a distributed rate limiter" and you've never coded or studied that specific system.

### The core insight: the framework is domain-agnostic

The 5-step delivery framework works for every LLD problem because it derives the design from requirements  -  not from prior knowledge of the system. You don't need to know how a rate limiter works internally to ask "what are the primary operations this rate limiter must support?" The requirements phase is where you gather domain knowledge from the interviewer.

Interviewers give unfamiliar problems deliberately to test first-principles thinking. The framework gives you that.

### What to say

Say it plainly and move straight into structure:

> "I haven't designed a [X] before, so let me start by getting clear on what it needs to do  -  that'll ground the design."

Then run Step 1 more thoroughly than usual. This is not weakness  -  it's demonstrating that you don't guess, you clarify.

**What not to say:**
- "I don't know this problem"  -  and then go silent.
- Nothing  -  faking domain knowledge and designing the wrong system is worse.
- "Can you give me a hint on how [X] works?" before trying requirements yourself.

### Use the interviewer as your domain expert

Ask more questions than usual in Step 1. The interviewer will answer them  -  that's the point.

| You need to understand... | Ask... |
|---|---|
| What the system does at all | "What are the core operations users perform on this?" |
| The lifecycle of a key concept | "Walk me through what happens when a user does X end to end." |
| Boundary conditions | "What happens if two users do X at the same time?" |
| Success/failure | "How does the system know an operation succeeded?" |

After 3–4 questions, confirm before moving on:

> "So if I understand correctly: a publisher pushes messages to a named topic, subscribers register interest in topics, and the broker delivers each message to all current subscribers. Delivery is in-memory, not persisted. Is that right?"

Confirming prevents designing the wrong system for 30 minutes.

### Map the unfamiliar problem to something you know

Almost every LLD problem is a variant of a pattern you already understand:

| Unfamiliar problem | Familiar analogue |
|---|---|
| Rate limiter | Counter + sliding time window → map of key → timestamps list |
| Pub/Sub broker | Observer pattern at scale → Topic owns subscriber list |
| URL shortener | Hash map → ShortCode maps to long URL; counter generates codes |
| File system | Tree structure → Directory is node with children; File is a leaf |
| Chat system | Pub/Sub → Channel is Topic; User is Subscriber |
| Task scheduler | Priority queue → Task has priority + time; Scheduler polls |
| Ride sharing | Booking/reservation system → Driver is a Resource; Trip is a Reservation |
| Notification system | Observer → User is Observer; Event triggers notify |
| Elevator | State machine → same pattern as Coffee Machine |
| Snake and Ladder | Game simulation → same structure as Connect Four |
| Inventory system | Resource + availability check → same as Parking Lot |

Say the analogy out loud:

> "This is similar to an Observer pattern at scale  -  the Topic plays the role of the subject, and each subscriber is an observer. Let me work from there."

### First principles when no analogy fits

Decompose using five questions. Write answers on the whiteboard:

1. **Who are the actors?** (humans, systems, devices that interact)
2. **What data must persist across operations?** (this becomes your entities)
3. **What operations must the system support?** (these become your methods)
4. **What invariants must always hold?** (these become your validation rules)
5. **What states can the key entities be in?** (tells you if you need State pattern)

Example  -  "Design a Pub/Sub Message Broker" with no prior knowledge:
```
Actors: Publisher, Subscriber, Broker

Data that persists:
  - Topics and their subscriber lists
  - Messages in-flight (if async delivery)

Operations:
  - createTopic(name) → Topic
  - subscribe(topic, subscriber)
  - unsubscribe(topic, subscriber)
  - publish(topic, message)

Invariants:
  - A message goes to ALL subscribers at publish time
  - Subscribing to a non-existent topic fails (clarify: or creates it?)
  - Unsubscribing is idempotent

States:
  - Topic: ACTIVE / DELETED
  - Message: PENDING / DELIVERED (if tracking delivery)
```

By answering these five questions you've completed requirements + entities without any prior knowledge.

### Thinking out loud is a strong signal

Narrate structural decisions  -  not every thought, but the key ones:

> "I'm not sure yet whether Message should be its own entity or just a string passed through Topic. Let me think  -  if we need to track delivery status per subscriber, Message needs to hold that state, so it's its own class."

This shows metacognition: the ability to reason about your own design process. Many interviewers value how you think more than whether you arrived at the canonical answer.

### When you get stuck mid-design

If you're 15 minutes in and realize your entity model is wrong, don't double down. Backtrack explicitly:

> "I think I went wrong here  -  I didn't clarify whether X or Y. Let me revisit that requirement and adjust."

Catching and correcting your own mistakes is a **positive** signal. The candidate who recognizes a wrong turn and pivots cleanly scores better than one who silently continues on a flawed foundation.

**Backtrack script:**
1. Name what broke: "The problem is I assumed X, but that doesn't work because Y."
2. Identify the minimum fix: "I need to adjust who owns the delivery state."
3. Make the smallest change: Don't restart from scratch. Adjust the one class that's wrong.

---

## LLD Question Categories

Practice at least one problem from each category.

### Category 1  -  Game / Simulation
*Tic-tac-toe, Chess, Connect Four, Snake & Ladder, Battleship*

Key entities: `Game`, `Board`, `Player`, `Move`
Main complexity: Turn management, win detection, board state
Patterns: State (game phases: IN_PROGRESS / WON / DRAW), Strategy (AI vs human player)

### Category 2  -  Device / Machine
*Coffee machine, Vending machine, ATM, Elevator*

Key entities: Machine, State, Item/Product, Inventory
Main complexity: State machine, inventory management, concurrent requests
Core methods: state transitions, inventory check+deduct
Patterns: **State Pattern is almost always the right answer**, Observer for alerts

### Category 3  -  Booking / Library
*Parking lot, Hotel booking, Movie ticket booking, Library management, Amazon Locker*

Key entities: Resource (spot/room/book/locker), Reservation, User, Inventory
Main complexity: Availability checking, reservation conflicts, search
Core methods: `checkAvailability()`, `reserve()`, `release()`
Patterns: Strategy (search/sort), Observer (waitlist)

> **Amazon Locker specifically:** a Locker is a Resource, a delivery creates a Reservation, and the core operations are `reserve()`, `assign()`, `release()`  -  structurally identical to a parking lot. Don't reach for marketplace patterns (matching engine, trip lifecycle State) here.

### Category 4  -  Utility / Infrastructure
*Logger, Rate limiter, LRU cache, Notification service*

Key entities: Service, Entry/Record, Configuration
Main complexity: Performance, thread safety, eviction policy
Core methods: core operation (get/set/log/rate-check)
Patterns: Strategy (eviction policy, log level routing), Observer (callbacks)

### Category 5  -  Social / Marketplace
*Ride sharing, Food delivery, Twitter feed, Food delivery app*

Key entities: User, Order/Trip, Provider, Matching engine
Main complexity: Matching/assignment logic, status lifecycle
Core methods: `request()`, `match()`, `updateStatus()`
Patterns: State (order/trip lifecycle), Observer (status notifications), Strategy (matching algorithm)

---

## Go-Specific Tips

Since all examples in this repo are in Go:

```go
// Interface-first for extensible points
type CoinSpawnStrategy interface {
    Spawn(board *Board) (Position, error)
}

// Unexported concrete types  -  callers only see the interface
type randomCoinSpawnStrategy struct{}
func NewRandomCoinSpawnStrategy() CoinSpawnStrategy { return &randomCoinSpawnStrategy{} }
// In interviews: write one concrete type, say "NearPlayerStrategy is structured the same way"

// Return (bool, error) when two distinct failure modes exist  -  Go idiom
func (s *GameService) MovePlayer(player *Player, dir Direction) (bool, error) { ... }
// bool=false means move was blocked (player retries); error means unexpected failure

// Mention mutex placement and why  -  you don't need to write every Lock/Unlock
// Just say: "Board.cells is guarded by a mutex so concurrent moves
// cannot race on the same cell  -  the read-then-write happens atomically under the same lock"
```

**Single-package flat layout** (as used in this repo) is the right choice for interview code:
- One package = one file per concern (board.go, game.go, models.go)
- No import cycles possible
- Interviewer reads the whole design in one mental model

---

## Practice Strategy

### How to practice a problem

1. **Set a 45-minute timer.** Don't go over.
2. Write requirements first (don't look at the code).
3. Draw entities and relationships on paper.
4. Outline class definitions (fields + method signatures).
5. Implement 2–3 key methods in pseudo-code.
6. Trace through one concrete scenario.
7. Stop the timer. Then look at the actual implementation.
8. What did you miss? What did you over-engineer?

### Question rotation

- **Game:** Board Game / Connect Four (this repo), then Chess or Battleship
- **Device/Machine:** Coffee Machine (this repo), then ATM or Elevator
- **Booking/Library:** Parking Lot, then Hotel Booking
- **Utility:** LRU Cache, then Rate Limiter
- **Social/Market:** Amazon Locker (this repo), then Ride Sharing

### Signals that you're interview-ready

- You write requirements before thinking about classes (every time, automatically)
- Your entity list doesn't change much once class design starts
- You implement state transitions correctly on the first try
- You catch your own bugs during the scenario trace
- When asked "what if we add X?", you answer in 60 seconds pointing to a specific part of your design
- When given an unfamiliar problem, you run requirements without pausing

---

## Design Patterns Cheatsheet (Interview Top 4)

### Strategy
**When:** You have multiple interchangeable algorithms for the same step.  
**Signal:** `if type == X ... else if type == Y` repeated at the call site.  
**Structure:** Interface with one `Execute(ctx)` method; concrete types implement it; orchestrator holds a `[]Strategy`.

### State
**When:** An object's behavior changes based on which phase of a lifecycle it's in.  
**Signal:** `if state == A ... else if state == B` scattered across methods.  
**Structure:** Interface with one method per operation; concrete types implement per-state behavior; object delegates all calls to current state.

### Observer
**When:** One event source, multiple independent listeners.  
**Signal:** Direct method calls to N recipients; adding a recipient requires changing the source.  
**Structure:** Subject holds `[]Observer`; fires `Notify()` after state changes.

**Copy-before-notify pattern (senior signal):** Never call observer callbacks while holding the subject's lock  -  if an observer calls back into the subject, you deadlock. Instead: (1) acquire the lock, (2) copy the observer slice, (3) release the lock, (4) iterate the copy and call each observer. This way observer code runs outside the lock with zero risk of re-entry.

```
// Correct
mu.Lock()
obs := make([]Observer, len(observers))
copy(obs, observers)
mu.Unlock()
for _, o := range obs { o.OnEvent(data) }   // lock is NOT held here

// Wrong  -  deadlocks if any observer calls back into this object
mu.Lock()
defer mu.Unlock()
for _, o := range observers { o.OnEvent(data) }
```

### Factory Method
**When:** You need to create objects whose concrete type is determined at runtime.  
**Signal:** `switch type { case A: return &A{} case B: return &B{} }` in caller code.  
**Structure:** One `New(type)` function returns an interface; callers never see concrete types.

---

## OOP / SOLID Quick Reference

| Principle | One-line rule | Interview check |
|---|---|---|
| **SRP** | One class, one reason to change | Could you name a class by a single job? |
| **OCP** | Open for extension, closed for modification | Adding a new type shouldn't edit existing code |
| **LSP** | Subtypes must honor the contract of their base | Does every implementor of the interface satisfy all callers? |
| **ISP** | Don't force clients to depend on methods they don't use | Is any interface method unused by some implementor? |
| **DIP** | Depend on abstractions, not concretions | Does the orchestrator reference interfaces, not `*ConcreteType`? |
| **Encapsulation** | State lives inside; behavior is exposed via methods | Is mutable state ever read-then-written outside the owning type? |
| **Composition over inheritance** | Prefer has-a over is-a | Does the inheritance tree go deeper than 1–2 levels? |

---

## Handling Incomplete Implementations

You **will** run out of time. That's normal and expected. What matters is how you handle it.

**Do:**
- Say explicitly what you'd implement next and why it matters.
- Sketch the method signature and state its invariants even if not coded.
- Identify which incomplete paths are correctness-critical vs. quality-of-life.

**Don't:**
- Leave it silent  -  always narrate what's missing.
- Write half a method that doesn't compile; better to leave it as a comment.
- Apologize  -  say "given more time I'd implement X next" with confidence.

**Example:**
> "I haven't implemented `RemovePlayer` or the board-full edge case in `Respawn`. For a production system the board-full case matters  -  if every non-obstacle cell is occupied or holds a coin, the spawn strategy would loop forever. I'd add a maximum-attempts guard and return an error after N tries. For now, the happy path is correct and the failure is surfaced as an error rather than silently blocking."

---

## Pre-Interview Checklist

- [ ] Practiced timed mock (45 min, no peeking at the solution)
- [ ] Can name state + behavior for 5 common entities: `Game`, `Player`, `Order`, `Account`, `Machine`
- [ ] Know the 4 patterns cold: when to use them, what problem they solve
- [ ] Can articulate one SOLID violation and its fix without looking it up
- [ ] Have a go-to concrete scenario to trace (e.g., "P1 moves right, lands on a coin, coin respawns")
- [ ] Know the out-of-scope defaults: UI, networking, persistence, auth

---

## Sources and Further Reading

- [HelloInterview  -  Low Level Design in a Hurry](https://www.hellointerview.com/learn/low-level-design/in-a-hurry/delivery)  -  the 5-step delivery framework this document is based on
- [Low Level Design Interviews  -  Gagandeep Singh](https://gagan93.me/blog/2024/05/17/low-level-design-interviews.html)  -  real interview experience, what gets tested
- [How to Prepare for a LLD Interview  -  HelloInterview](https://www.hellointerview.com/blog/how-to-prepare-lld)  -  preparation roadmap
- [OOD Interview Preparation  -  Medium](https://medium.com/@saiful-islam-rasel/object-oriented-design-ood-interview-preparation-ad945482ab37)  -  principles overview
- [4 Mistakes that Killed My OOD Interview  -  Medium](https://medium.com/@devpatel_54547/4-mistakes-that-killed-my-ood-interview-4fa76cb9d68d)  -  anti-patterns from real failure
- [Master OOD Interviews by Problem Type  -  Medium](https://medium.com/@bugfreeai/master-object-oriented-design-interviews-by-recognizing-the-problem-type-878ab097fbe2)  -  problem categorization

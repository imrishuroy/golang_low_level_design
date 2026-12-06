# Amazon Locker -- Low Level Design Document

A comprehensive, textbook-style walkthrough of the "Design an Amazon Locker
System" LLD interview problem, using this repo's Go implementation as the
worked example.

## Table of Contents

1. [Problem Statement](#problem-statement)
2. [Clarifying Questions](#clarifying-questions)
3. [Requirements](#requirements)
4. [Core Entities](#core-entities)
5. [Class Design](#class-design)
6. [Design Patterns Used](#design-patterns-used)
   - [Orchestrator Pattern](#1-orchestrator-pattern)
   - [Information Expert](#2-information-expert)
   - [Enum over Boolean (State Modeling)](#3-enum-over-boolean-state-modeling)
   - [Functional Options](#4-functional-options)
   - [Sentinel Errors](#5-sentinel-errors)
   - [Two-Phase Commit](#6-two-phase-commit)
   - [Swappable Clock (Dependency Injection for Time)](#7-swappable-clock-dependency-injection-for-time)
7. [Implementation Details](#implementation-details)
8. [Verification: Tracing a Scenario](#verification-tracing-a-scenario)
9. [Anti-Patterns Avoided](#anti-patterns-avoided)
10. [Extensibility](#extensibility)
11. [Interview Tips](#interview-tips)
12. [Summary](#summary)

---

## Problem Statement

> "Design an Amazon Locker system. A driver delivers a package to a locker
> station and needs somewhere to put it. A customer later arrives to pick it
> up. Design the classes involved."

An Amazon Locker station is a physical wall of individually lockable
compartments in different sizes. A delivery driver drops a package into a
compartment that fits it; the system generates a one-time access code. The
customer later types that code into a keypad; the correct compartment door
pops open. Nothing about *notifying* the customer (SMS, app push) is in
scope -- only the locker's own state machine.

---

## Clarifying Questions

A senior candidate asks these before writing a single class. Each answer
below directly shaped a design decision later in this document.

| Question | Answer | Why it matters |
|---|---|---|
| Are compartments a fixed set of sizes? | Yes -- Small, Medium, Large. | Lets `Size` be a small closed enum instead of an open-ended string/number. |
| Must a package go in an exact-size compartment, or can it use a bigger one? | For the base system: exact match only, reject if none free. | Drives `DepositPackage`'s default behavior; fallback becomes an *opt-in extension*, not the default. |
| How long is an access code valid? | 7 days. | Becomes `AccessTokenTTL`; forces a decision about how to test time-based logic. |
| What happens if a customer never shows up? | Staff eventually clears it manually. | Becomes `OpenExpiredCompartments` / `RemoveExpiredPackage`. |
| What if a compartment's door hardware breaks? | Not in the original prompt -- explicitly raised as a *follow-up* extensibility question. | Becomes `CompartmentStatus.OutOfService`, folded into the base design rather than bolted on later. |
| Is there concurrent access from multiple drivers/customers at once? | Out of scope -- single-threaded reasoning is fine for the interview. | Keeps the design free of mutexes/locks so the core logic stays readable. |
| Who generates the access code, and how random does it need to be? | The system does; it should be hard to guess. | Justifies using `crypto/rand` instead of `math/rand`. |

---

## Requirements

### Functional Requirements

| # | Requirement |
|---|-------------|
| 1 | A driver can deposit a package of a given size; the system finds a free compartment of that exact size |
| 2 | If no compartment of the right size is free, the deposit is rejected |
| 3 | A successful deposit opens the compartment door and returns a unique access code to give to the customer |
| 4 | A customer can present an access code to open the compartment it belongs to |
| 5 | An invalid or already-used code must be rejected |
| 6 | An access code expires after 7 days |
| 7 | Staff can identify and clear compartments whose codes have expired |

### Out of Scope

- Customer notification (SMS/app/email) -- the code is generated but nobody in this codebase "sends" it anywhere
- Concurrency / multiple simultaneous drivers hitting the same station
- Payment or package-content validation
- Physical hardware drivers (real solenoid/motor control) -- simulated via a `println`
- A UI beyond the terminal demo in `main.go`

---

## Core Entities

### Entity Identification

The single most important design decision in this problem is **what NOT to
model as a class**. From the requirements, the obvious nouns are *Locker*,
*Compartment*, *Package*, *AccessToken*, *Driver*, *Customer*.

| Candidate noun | Modeled as a class? | Why |
|---|---|---|
| **Locker** | Yes | It's the orchestrator: the one thing every operation (deposit, pickup, staff maintenance) goes through. |
| **Compartment** | Yes | It has real state (size, occupancy, in/out of service) and real behavior (open the door) that outlives any single deposit. |
| **AccessToken** | Yes | It has its own lifecycle (issued -> valid -> expired) independent of `Compartment` or `Locker`. Treating expiry as "just a timestamp field on Compartment" would scatter that logic across multiple classes. |
| **Reservation** | Yes (extension) | Backs the optional two-phase deposit flow; same reasoning as `AccessToken` -- it has its own expiry lifecycle. |
| **Package** | **No.** | This is the key insight of the whole exercise. A package has no behavior and no state we ever query once deposited -- we never ask "how heavy is this package" or "what's inside it." Everything interesting about a delivered package (which compartment it's in, how to retrieve it) is already owned by `Compartment` and `AccessToken`. Modeling `Package` as a class would just be a struct nobody calls methods on: a data class with no reason to exist. **Not every noun deserves to be a class.** |
| **Driver / Customer** | No. | Neither has state the system needs to track (no accounts, no history). They're just *callers* of `Locker`'s public methods (`DepositPackage`, `Pickup`), not entities the system stores. |

### Entity Relationships

```
                        +-------------------+
                        |       Locker       |  <-- Orchestrator
                        |---------------------|
                        | - compartments      |
                        | - accessTokenMapping |
                        | - reservationMapping |
                        | - allowSizeFallback  |
                        +-------------------+
                         /         |         \
                        v          v          v
                +-------------+ +------------+ +-------------+
                | Compartment | | AccessToken| | Reservation |
                +-------------+ +------------+ +-------------+
                 - id                - code           - id
                 - size              - expiresAt      - expiresAt
                 - status            - compartment ---+  compartment --+
                                            |                            |
                                            +----------------------------+
                                       (both point back to the same Compartment)
```

Notice `Compartment` never points *up* to `Locker`, and `AccessToken` /
`Reservation` never point to each other. All coordination flows through
`Locker` -- see [Orchestrator Pattern](#1-orchestrator-pattern) below.

---

## Class Design

### Size (enum)

| State | Meaning |
|---|---|
| `Small` / `Medium` / `Large` | Fixed, closed set of physical compartment sizes |

### CompartmentStatus (enum)

| State | Meaning |
|---|---|
| `Available` | Free; can be handed out for a deposit or reservation |
| `Occupied` | Holding a package, or held under an unconfirmed reservation |
| `OutOfService` | Pulled from rotation by staff; never handed out |

### Compartment

| Field | Type | Notes |
|---|---|---|
| `id` | `string` | e.g. `"M1"` |
| `size` | `Size` | fixed at construction |
| `status` | `CompartmentStatus` | mutated only through the methods below |

| Method | Description |
|---|---|
| `IsAvailable() / IsOccupied()` | Status checks `Locker` relies on for allocation |
| `MarkOccupied()` | Called on deposit or reservation |
| `MarkFree()` | Called on pickup / staff clearance / cancelled reservation. No-op if `OutOfService` |
| `MarkOutOfService() / MarkInService()` | Staff-only maintenance transitions |
| `Open()` | Simulates the physical unlock |

### AccessToken

| Field | Type | Notes |
|---|---|---|
| `code` | `string` | 6-digit customer-facing code |
| `expiresAt` | `time.Time` | issued-at + `AccessTokenTTL` (7 days) |
| `compartment` | `*Compartment` | which door this code opens |

| Method | Description |
|---|---|
| `IsExpired() bool` | Compares `expiresAt` against the injectable clock (`timeNow()`) |

### Reservation (two-phase deposit extension)

| Field | Type | Notes |
|---|---|---|
| `id` | `string` | random hex, given to the driver |
| `compartment` | `*Compartment` | held compartment |
| `expiresAt` | `time.Time` | issued-at + `ReservationTTL` (2 minutes) |

### Locker (orchestrator)

| Field | Type | Notes |
|---|---|---|
| `compartments` | `[]*Compartment` | the whole physical station |
| `accessTokenMapping` | `map[string]*AccessToken` | code -> token, for O(1) pickup lookup |
| `reservationMapping` | `map[string]*Reservation` | reservation ID -> reservation |
| `allowSizeFallback` | `bool` | set via `WithSizeFallback()`, off by default |

| Method | Description |
|---|---|
| `DepositPackage(size) (code, err)` | Base flow: find + open + occupy + issue token |
| `Pickup(code) error` | Base flow: validate + open + free + invalidate |
| `OpenExpiredCompartments() []*Compartment` | Staff triage |
| `RemoveExpiredPackage(code) error` | Staff cleanup |
| `MarkOutOfService(id) / MarkInService(id)` | Staff maintenance |
| `ReserveCompartment(size) (reservationID, err)` | Two-phase step 1 |
| `ConfirmDeposit(reservationID) (code, err)` | Two-phase step 2 |
| `CancelReservation(reservationID) error` | Two-phase abort |
| `ExpireReservations()` | Sweeps unconfirmed holds past `ReservationTTL` |

---

## Design Patterns Used

### 1. Orchestrator Pattern

**What it is:** one class centralizes the coordination logic between several
components; those components never talk to each other directly.

**Why we need it:** without it, `Compartment` and `AccessToken` would need to
know about each other to keep occupancy and token validity in sync, and any
new workflow (staff ops, reservations) would mean touching both.

**How `Locker` does it:**

```go
func (l *Locker) DepositPackage(size Size) (string, error) {
    compartment := l.getAvailableCompartment(size) // ask Compartment pool
    if compartment == nil {
        return "", ErrNoCompartmentAvailable
    }
    compartment.Open()
    compartment.MarkOccupied()                       // tell Compartment
    accessToken, err := l.generateAccessToken(compartment) // create AccessToken
    if err != nil {
        return "", err
    }
    l.accessTokenMapping[accessToken.Code()] = accessToken // Locker's own bookkeeping
    return accessToken.Code(), nil
}
```

`Compartment` never needs to know an `AccessToken` exists. `AccessToken`
never needs to know how compartments are allocated. `Locker` is the only
class that understands the *workflow*.

**Anti-pattern comparison:** if `Compartment` held a reference to its current
`AccessToken` and updated it directly on pickup, you'd have two classes each
partially responsible for keeping "is this compartment really free" in sync
-- exactly the kind of tangled, hard-to-reason-about dependency the
Orchestrator pattern exists to avoid.

---

### 2. Information Expert

**What it is:** the class that owns a piece of data is the class responsible
for the logic that changes it.

**How it shows up here:**

- `Compartment` owns `status`, so `Compartment` -- not `Locker` -- decides
  what `MarkFree()` does when the compartment happens to be `OutOfService`
  (it refuses to un-break it; see `compartment.go`). `Locker` just calls
  `MarkFree()` and trusts the answer.
- `AccessToken` owns `expiresAt`, so `AccessToken.IsExpired()` -- not some
  `if time.Now().After(token.expiresAt)` scattered across `Locker` -- is the
  one place that answers "is this token still good."

**Anti-pattern comparison:** the tempting alternative is for `Locker` to
reach into `compartment.status = Available` directly. That works today, but
the day someone adds a rule like "a compartment can't go straight from
`OutOfService` to `Occupied`", you'd have to hunt down every place in
`Locker` that touches `status` instead of fixing it in exactly one method.

---

### 3. Enum over Boolean (State Modeling)

**What it is:** model a piece of state as a closed enum instead of one or
more booleans, so invalid combinations are unrepresentable.

**The problem with booleans:**

```go
// ANTI-PATTERN
type Compartment struct {
    occupied     bool
    outOfService bool
}
```

This has 4 combinations, but the interesting question -- "can this
compartment be handed out?" -- collapses `occupied=true, outOfService=true`
and `occupied=true, outOfService=false` into behavior that's easy to get
subtly wrong (e.g. a `MarkFree()` that clears `occupied` but forgets to check
`outOfService`, silently returning a broken compartment to rotation).

**Our solution:**

```go
type CompartmentStatus int

const (
    Available CompartmentStatus = iota
    Occupied
    OutOfService
)
```

Now there are exactly 3 states, and `MarkFree()` can express the real rule
directly:

```go
func (c *Compartment) MarkFree() {
    if c.status == OutOfService {
        return // an out-of-service compartment stays out of service
    }
    c.status = Available
}
```

**Key principle:** make invalid states unrepresentable, and make the rules
governing valid transitions live in one obvious place.

---

### 4. Functional Options

**What it is:** a Go idiom for optional constructor configuration, using
functions that mutate the object being built instead of a long list of
positional (often boolean) parameters.

**The problem it avoids:**

```go
// ANTI-PATTERN: what does `true, false` mean at the call site?
locker := NewLocker(compartments, true, false)
```

**Our solution:**

```go
type Option func(*Locker)

func WithSizeFallback() Option {
    return func(l *Locker) { l.allowSizeFallback = true }
}

func NewLocker(compartments []*Compartment, opts ...Option) *Locker {
    l := &Locker{ /* ...defaults... */ }
    for _, opt := range opts {
        opt(l)
    }
    return l
}
```

```go
locker := NewLocker(compartments)                    // strict, base behavior
locker := NewLocker(compartments, WithSizeFallback()) // opt-in extension
```

Adding a second knob later (say, `WithoutHardwareLogging()`) means adding one
more `Option` function -- `NewLocker`'s signature never changes, and no
existing call site breaks.

---

### 5. Sentinel Errors

**What it is:** package-level `error` values (`errors.New(...)`), compared
with `errors.Is`, instead of encoding failure in a string message a caller
would have to parse.

```go
var ErrNoCompartmentAvailable = errors.New("no available compartment of the requested size")
```

```go
if errors.Is(err, ErrNoCompartmentAvailable) {
    // tell the driver to try another location
}
```

Each sentinel error maps to exactly one line in the requirements table (see
`errors.go` for the full list and the reasoning behind each one, e.g. why
`ErrInvalidAccessToken` deliberately covers both "wrong code" and "already
redeemed code").

---

### 6. Two-Phase Commit

**What it is:** split "reserve a resource" from "commit to using it" into
two separate steps, so a caller can hold something provisionally and back
out cleanly if the second step never happens -- the same shape as a
database transaction's *prepare* then *commit*.

**Why we need it (extension, not base requirement):** the base
`DepositPackage` assumes the driver's call succeeding means the package is
now safely inside. A more realistic locker might want to open the door
*first*, and only generate a customer-facing code once it can confirm the
package was actually placed (e.g. a future weight sensor or door-close
signal).

```go
reservationID, _ := locker.ReserveCompartment(Medium) // opens + holds, no code yet
// ...driver places the package...
code, _ := locker.ConfirmDeposit(reservationID)       // NOW issue the code
// or, if the driver backs out:
locker.CancelReservation(reservationID)               // release the hold
```

An unconfirmed reservation isn't left dangling forever -- `ReservationTTL`
(2 minutes) plus `ExpireReservations()` guarantees a hold that's never
confirmed eventually releases the compartment back to the pool, the same way
`AccessTokenTTL` bounds an unclaimed deposit.

---

### 7. Swappable Clock (Dependency Injection for Time)

**What it is:** route every "what time is it" question through a
package-level variable (`timeNow`) instead of calling `time.Now()` directly,
so tests can substitute a fake clock.

**Why we need it:** `AccessTokenTTL` is 7 days and `ReservationTTL` is 2
minutes. A test that actually waited that long would be unusable.

```go
var timeNow = time.Now // clock.go

func (a *AccessToken) IsExpired() bool {
    return !timeNow().Before(a.expiresAt)
}
```

```go
// locker_test.go
func freezeClock(at time.Time) (restore func()) {
    timeNow = func() time.Time { return at }
    return func() { timeNow = time.Now }
}
```

A test can now freeze time, deposit a package, fast-forward the fake clock
past `AccessTokenTTL`, and assert `Pickup` correctly returns
`ErrAccessTokenExpired` -- all in milliseconds of real wall-clock time.

---

## Implementation Details

### Allocation with optional size fallback

```go
func (l *Locker) getAvailableCompartment(size Size) *Compartment {
    if !l.allowSizeFallback {
        return l.findAvailableOfSize(size)
    }
    startIndex := 0
    for i, s := range sizeOrder {
        if s == size {
            startIndex = i
            break
        }
    }
    for i := startIndex; i < len(sizeOrder); i++ {
        if compartment := l.findAvailableOfSize(sizeOrder[i]); compartment != nil {
            return compartment
        }
    }
    return nil
}
```

`sizeOrder` is `[Small, Medium, Large]`. Starting the scan at the requested
size and only walking *forward* through the slice is what guarantees
fallback only ever goes to something bigger, never smaller -- a Large
package can never be squeezed into a Small compartment, by construction, not
by a runtime check.

### Access code generation and collision handling

```go
func (l *Locker) generateAccessToken(compartment *Compartment) (*AccessToken, error) {
    for {
        code, err := generateCode()
        if err != nil {
            return nil, err
        }
        if _, exists := l.accessTokenMapping[code]; exists {
            continue // extremely rare with a 6-digit space, but handled
        }
        expiresAt := timeNow().Add(AccessTokenTTL)
        return NewAccessToken(code, expiresAt, compartment), nil
    }
}
```

`generateCode()` uses `crypto/rand`, not `math/rand` -- an access code guards
a physical package, so it needs to be unpredictable, not just "random
enough for a game."

### One funnel for "closing out" a deposit

```go
func (l *Locker) clearDeposit(accessToken *AccessToken) {
    compartment := accessToken.Compartment()
    compartment.MarkFree()
    delete(l.accessTokenMapping, accessToken.Code())
}
```

Both a successful `Pickup` and a staff `RemoveExpiredPackage` call this same
private method. If freeing a compartment ever needed a third step (say,
logging an audit event), there's exactly one place to add it -- the two
public call sites can't drift out of sync with each other.

---

## Verification: Tracing a Scenario

Walk through a concrete sequence the way an interviewer would ask you to,
to sanity-check the design actually satisfies the requirements.

**Setup:** `Locker` with one Medium compartment `M1`, no size fallback.

1. `DepositPackage(Medium)` is called.
   - `getAvailableCompartment(Medium)` finds `M1` (`Available`).
   - `M1.Open()` prints the hardware-unlock message.
   - `M1.MarkOccupied()` -> `M1.status == Occupied`.
   - `generateAccessToken` mints code `"482913"`, expiring in `now + 7d`.
   - Returns `"482913"` to the caller. **Requirement 1 & 3 satisfied.**

2. `DepositPackage(Medium)` is called again (before pickup).
   - `getAvailableCompartment(Medium)` finds no `Available` Medium compartment.
   - Returns `ErrNoCompartmentAvailable`. **Requirement 2 satisfied.**

3. `Pickup("000000")` is called (wrong code).
   - `accessTokenMapping["000000"]` doesn't exist.
   - Returns `ErrInvalidAccessToken`. **Requirement 5 satisfied.**

4. `Pickup("482913")` is called (correct code).
   - Token found, not expired.
   - `M1.Open()` fires again (door opens for the customer).
   - `clearDeposit` frees `M1` and deletes the token.
   - Returns `nil`. **Requirement 4 satisfied.**

5. `Pickup("482913")` is called again (replay).
   - The token was deleted in step 4, so this looks identical to step 3:
     `ErrInvalidAccessToken`. **Requirement 5's "already-used" case satisfied.**

6. Fast-forward: freeze the clock, deposit again, advance time past
   `AccessTokenTTL`, call `Pickup` with the valid code.
   - `accessToken.IsExpired()` is now `true`.
   - Returns `ErrAccessTokenExpired`, and -- critically -- `M1` stays
     `Occupied` and the token stays in the map. **Requirement 6 satisfied**,
     and it correctly leaves the compartment claimed until staff acts.

7. `OpenExpiredCompartments()` is called by staff.
   - Finds the token from step 6 is expired, opens `M1`, returns it in the
     list.
8. `RemoveExpiredPackage("482913")` is called by staff.
   - Token is expired (guarded -- would return `ErrAccessTokenNotExpired`
     otherwise), so `clearDeposit` runs: `M1` becomes `Available` again.
     **Requirement 7 satisfied.**

Every functional requirement has a direct, traceable path through the code,
and every trace above corresponds to an actual automated test in
`locker_test.go`.

---

## Anti-Patterns Avoided

### 1. Package as a data class

```go
// AVOIDED
type Package struct {
    id     string
    size   Size
    weight float64
}
```

Nothing in the system ever reads `weight`, and `id`/`size` are already
represented by which `Compartment` holds the package and that compartment's
own `size` field. A struct nobody calls behavior on and nobody queries is
dead weight -- see [Core Entities](#core-entities).

### 2. Boolean occupancy + a second boolean for maintenance

```go
// AVOIDED
type Compartment struct {
    occupied     bool
    outOfService bool // now MarkFree() has to remember to check this too
}
```

Replaced by the 3-state `CompartmentStatus` enum (see
[pattern #3](#3-enum-over-boolean-state-modeling)).

### 3. Locker reaching into Compartment/AccessToken internals

```go
// AVOIDED
locker.compartments[0].status = Occupied // bypasses MarkOccupied's invariants
```

`Locker` only ever calls exported methods (`MarkOccupied`, `IsAvailable`,
...), never touches unexported fields directly -- enforced by Go's own
package-private field visibility here, since `Compartment` and `Locker` are
both `package main` but occupancy is only ever mutated through methods.

### 4. God object

A tempting shortcut is cramming compartment allocation, token expiry, *and*
maintenance state all as fields directly on `Locker` with no sub-objects.
Instead, `Compartment` and `AccessToken` each own their own narrow slice of
state and behavior; `Locker` only orchestrates.

---

## Extensibility

This section demonstrates each of the three follow-up questions an
interviewer is likely to ask after the base design -- and, unlike a purely
verbal discussion, each one is fully implemented and tested in this repo.

### 1. "What if no exact-size compartment is available -- must we always reject?"

Implemented as `WithSizeFallback()` (see [pattern #4](#4-functional-options)
and the allocation walk in [Implementation
Details](#allocation-with-optional-size-fallback)). Off by default, so the
base requirements ("match the size exactly, reject otherwise") remain the
system's default behavior; a caller opts in explicitly:

```go
locker := NewLocker(compartments, WithSizeFallback())
```

### 2. "What if a compartment's hardware breaks?"

Implemented from the start as a third `CompartmentStatus` value,
`OutOfService`, rather than retrofitted later:

```go
locker.MarkOutOfService("M1") // pulled from rotation
locker.MarkInService("M1")    // returned to rotation once repaired
```

`getAvailableCompartment` needs zero special-casing for this -- it already
only asks `IsAvailable()`, which is `false` for both `Occupied` and
`OutOfService` compartments.

### 3. "Can we guarantee the package was actually placed before handing out a code?"

Implemented as the two-phase `ReserveCompartment` / `ConfirmDeposit` /
`CancelReservation` / `ExpireReservations` flow (see [pattern
#6](#6-two-phase-commit)). It's fully additive: the simple, single-phase
`DepositPackage` flow is untouched and remains the default way to deposit a
package.

---

## Interview Tips

### What's Expected at Each Level

| Level | Expectations |
|-------|-------------|
| **Junior** | Identify `Locker`, `Compartment`, `AccessToken`. Working deposit and pickup. Correctly reject a full/no-match compartment. |
| **Mid** | Recognize `Package` doesn't need to be a class. Use an enum for compartment status, not a boolean. Discuss (without necessarily implementing) size fallback and expiry. |
| **Senior** | Proactively raise the out-of-service and two-phase deposit questions before being asked. Justify `crypto/rand` for the access code. Explain why `Locker` orchestrates instead of `Compartment`/`AccessToken` talking to each other. Make time-based logic testable (swappable clock) instead of hand-waving "we'd mock time.Now somehow." |

### Patterns to Mention by Level

| Level | Must Mention | Good to Mention |
|-------|--------------|-----------------|
| Junior | Basic class separation (Locker vs Compartment) | Enum over boolean |
| Mid | Information Expert, Enum-based status | Orchestrator, Sentinel errors |
| Senior | All above + Functional Options, Two-Phase Commit | Swappable clock for testability, crypto/rand justification |

### Common Mistakes to Avoid

1. **Modeling `Package` as a class with fields nobody reads** -- resist the urge to model every noun.
2. **Boolean flags for compartment state** -- use an enum; it's one extra state away from becoming unmaintainable.
3. **Letting `Compartment` and `AccessToken` reference each other bidirectionally** -- keep coordination in `Locker`.
4. **Testing 7-day expiry with `time.Sleep`** -- inject the clock instead.
5. **Treating "wrong code" and "expired code" as the same error** -- they need different user-facing messages (retype vs. contact support), even though "wrong code" and "already-used code" correctly *do* share one error.

### Questions to Ask the Interviewer

1. Exact size match only, or can a package use a bigger compartment? (drives whether fallback is base or extension)
2. How long should an access code stay valid?
3. What happens to an uncollected package -- does staff intervene?
4. Should the design account for broken/out-of-service compartments?
5. Is generating and delivering the code enough, or does the system also need to send it somewhere?

---

## Summary

### Patterns Used

| Pattern | Where | Purpose |
|---------|-------|---------|
| **Orchestrator** | `Locker` | Coordinates `Compartment` and `AccessToken` without them knowing about each other |
| **Information Expert** | `Compartment`, `AccessToken` | Each class owns the logic for the state it holds |
| **Enum over Boolean** | `CompartmentStatus`, `Size` | Makes invalid states unrepresentable |
| **Functional Options** | `Option`, `WithSizeFallback` | Optional constructor configuration without signature churn |
| **Sentinel Errors** | `errors.go` | Typed, `errors.Is`-comparable failure reasons, one per requirement |
| **Two-Phase Commit** | `ReserveCompartment` / `ConfirmDeposit` | Separates "hold a resource" from "commit to it" |
| **Swappable Clock** | `timeNow` in `clock.go` | Makes day-and-minute-scale expiry logic testable in milliseconds |

### Key Design Principles

1. **Not every noun deserves to be a class** -- `Package` is deliberately absent.
2. **Make invalid states unrepresentable** -- enums over booleans.
3. **Orchestrate, don't tangle** -- `Locker` coordinates; components don't know about each other.
4. **Design for the questions before they're asked** -- `CompartmentStatus` shipped with three states from day one, not two-plus-a-patch.
5. **Ship extensions as additive, opt-in behavior** -- size fallback and two-phase deposit coexist with, rather than replace, the base flow.

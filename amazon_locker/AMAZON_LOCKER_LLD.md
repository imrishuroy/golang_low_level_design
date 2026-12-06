# Amazon Locker LLD

## Understanding the Problem

Design a locker system like Amazon Locker: a physical station of compartments where a delivery driver deposits a package, the system generates a time-limited access code, and a customer types that code to retrieve their package. Staff handle expired packages and compartment maintenance.

The core design challenge is coordination across a time-critical lifecycle with concurrent actors: a driver deposits and gets a code, the customer picks up with that code, and codes expire after 7 days. The system must be thread-safe (concurrent deposits and pickups must not allocate the same compartment or corrupt the token map), must cleanly separate which object owns which piece of state (the Information Expert principle drives most of the design), and must be extensible to a two-phase deposit flow and to compartments that go out of service.

---

## Requirements

### Clarifying Questions

**You:** "What package sizes are supported? Must a package go in an exact-size compartment?"
**Interviewer:** "Three sizes: Small, Medium, Large. For now, match the size exactly. If there's no compartment of the right size, reject the deposit."

**You:** "How long does an access code stay valid? What happens when it expires?"
**Interviewer:** "7 days. The package is still physically there; a staff member must open and clear it. The customer should get a helpful error, not just 'invalid code'."

**You:** "Can the same code be used to pick up a package twice?"
**Interviewer:** "No. After a successful pickup, the code is invalidated. Treat an already-used code the same as a code that never existed — you don't need to tell the customer 'you already picked this up.'"

**You:** "What happens when a compartment is broken?"
**Interviewer:** "Staff can mark it out of service. It should never be allocated to a new deposit until staff explicitly marks it back in service."

**You:** "Should we support reserving a compartment before the driver actually places the package?"
**Interviewer:** "Not required for the base design, but it's a natural extension. Flag it as an extensibility point."

#### Final Requirements

```
1. Accept a deposit for a given package size; allocate an exact-match compartment and return a 6-digit access code.
2. Validate the code on pickup; if valid and not expired, open the compartment and invalidate the code.
3. Access codes expire after 7 days. Expired codes return a distinct error (not "invalid").
4. Staff can open all compartments with expired tokens for physical retrieval.
5. Staff can call remove on an expired token to free the compartment.
6. Staff can mark a compartment out of service or back in service.
7. Thread-safe: concurrent deposits and pickups must never double-allocate a compartment.
8. Codes are cryptographically random 6-digit strings.
9. Extension: size fallback (deposit in a larger compartment if exact size is unavailable).
10. Extension: two-phase deposit (reserve a compartment, then confirm once the package is placed).
```

---

## Core Entities and Relationships

Apply the filter test: does it own changing state or enforce a rule? → class. Is it just a data value attached to something else? → field or enum.

| Entity | Responsibility |
|---|---|
| Locker | Orchestrator and only public entry point. Owns every Compartment, the AccessToken lookup table, and the Reservation map. Coordinates all workflows end to end. |
| Compartment | Physical locker slot. Owns its own status transitions (Available → Occupied → Available, or → OutOfService). Never touched directly by callers — only via Locker methods. |
| AccessToken | Bearer token for one Compartment. Owns its own expiry check (`IsExpired`). Knows which compartment it unlocks. |
| Reservation | Temporary hold on a Compartment between ReserveCompartment and ConfirmDeposit. Owns its own expiry. |
| Size | Enum (Small, Medium, Large). Value object — no behavior, no state. |
| CompartmentStatus | Three-state enum (Available, Occupied, OutOfService). Replaces a plain bool that cannot express the out-of-service state without contradictory second field. |

```
Locker
  |-- compartments: []*Compartment
  |-- compartmentByID: map[string]*Compartment   (O(1) staff lookups)
  |-- accessTokenMapping: map[string]*AccessToken
  |-- reservationMapping: map[string]*Reservation
  |-- mu: sync.Mutex
  |-- allowSizeFallback: bool (functional option)
  |
  +---> Compartment
  |       - id:     string
  |       - size:   Size
  |       - status: CompartmentStatus  (Available | Occupied | OutOfService)
  |
  +---> AccessToken
  |       - code:        string
  |       - expiresAt:   time.Time
  |       - compartment: *Compartment
  |
  +---> Reservation
          - id:          string
          - compartment: *Compartment
          - expiresAt:   time.Time
```

The critical invariant: **only Locker allocates compartments; only Compartment transitions its own status**. This division of responsibility is what prevents status drift.

---

## Class Design

### Locker

Locker is the system's single facade. Every driver and customer action goes through it. It never reaches directly into a Compartment's status field — it calls `MarkOccupied`, `MarkFree`, etc. and trusts Compartment to enforce its own invariants. This is the Information Expert principle.

| Field | Type | Purpose |
|---|---|---|
| mu | sync.Mutex | Guards all mutable fields; every public method acquires it |
| compartments | []*Compartment | Ordered list; getAvailableCompartment scans left to right |
| compartmentByID | map[string]*Compartment | O(1) ID lookup for staff operations (MarkOutOfService, etc.) |
| accessTokenMapping | map[string]*AccessToken | Live token lookup; cleared on pickup or staff removal |
| reservationMapping | map[string]*Reservation | In-flight two-phase reservations |
| allowSizeFallback | bool | When true, falls back to next-larger size if exact is unavailable |

**BAD (Locker reaches into Compartment state directly):**
```
// caller sets the status field
compartment.status = Occupied
```

**GOOD (Compartment owns its own transitions):**
```
compartment.MarkOccupied()
// Compartment decides what "Occupied" means and enforces invariants
// (e.g., MarkFree is a no-op when OutOfService)
```

```
class Locker:
    - mu: sync.Mutex
    - compartments: []*Compartment
    - compartmentByID: map[string]*Compartment
    - accessTokenMapping: map[code]*AccessToken
    - reservationMapping: map[id]*Reservation
    - allowSizeFallback: bool

    + NewLocker(compartments, opts...) *Locker

    // Core flow
    + DepositPackage(size) (code, error)
    + Pickup(tokenCode) error
    + OpenExpiredCompartments() []*Compartment
    + RemoveExpiredPackage(tokenCode) error

    // Maintenance
    + MarkOutOfService(compartmentID) error
    + MarkInService(compartmentID) error

    // Two-phase extension
    + ReserveCompartment(size) (reservationID, error)
    + ConfirmDeposit(reservationID) (code, error)
    + CancelReservation(reservationID) error
    + ExpireReservations()
```

### Compartment

Compartment owns exactly one piece of state: `status`. It enforces that `MarkFree` is a no-op when `OutOfService` — freeing a package from a broken compartment should never silently put that compartment back into the allocation pool.

**Why three-state enum, not `occupied bool`?**

A bool has two states. When the requirements add "out of service", you either add a second bool (`outOfService bool`) or expand to an enum. A second bool has four combinations, three of which are valid and one of which (`occupied=false, outOfService=true`) is ambiguous — which field wins? An enum collapses the ambiguity.

```
class Compartment:
    - id:     string
    - size:   Size
    - status: CompartmentStatus  // Available | Occupied | OutOfService

    + NewCompartment(id, size) *Compartment
    + ID() string
    + Size() Size
    + Status() CompartmentStatus
    + IsAvailable() bool          // status == Available
    + IsOccupied() bool           // status == Occupied
    + MarkOccupied()              // → Occupied
    + MarkFree()                  // → Available (no-op if OutOfService)
    + MarkOutOfService()          // → OutOfService
    + MarkInService()             // → Available (no-op if not OutOfService)
    + Open()                      // simulate hardware unlock
```

### AccessToken

AccessToken knows exactly one rule: whether it has expired. Making it a first-class entity (not just a string stored in a map with a parallel expiry map) means the rule lives in one place.

**Why use a seam for `timeNow`?**

`IsExpired` checks `time.Now()`. A test cannot sleep 7 days. By routing all clock reads through `var timeNow = time.Now`, a test can set `timeNow = func() time.Time { return future }` and exercise the expiry path instantly. Production never touches this variable.

```
class AccessToken:
    - code:        string
    - expiresAt:   time.Time
    - compartment: *Compartment

    + NewAccessToken(code, expiresAt, compartment) *AccessToken
    + Code() string
    + ExpiresAt() time.Time
    + Compartment() *Compartment
    + IsExpired() bool   // timeNow().After(expiresAt)
```

### Reservation

Reservation is structurally identical to AccessToken (id, expiresAt, compartment) but semantically different: it's a hold before the package is placed, not a token for the customer. Keeping them separate preserves the ability to evolve their TTLs and expiry behavior independently.

```
class Reservation:
    - id:          string
    - compartment: *Compartment
    - expiresAt:   time.Time

    + NewReservation(id, compartment, expiresAt) *Reservation
    + ID() string
    + Compartment() *Compartment
    + IsExpired() bool
```

---

## Implementation

### DepositPackage (single-phase)

```
DepositPackage(size):
    mu.Lock(); defer mu.Unlock()
    compartment = getAvailableCompartment(size)
    if compartment == nil: return "", ErrNoCompartmentAvailable

    // Generate token BEFORE touching compartment state.
    // If token generation fails, compartment was never marked Occupied → no rollback needed.
    accessToken, err = generateAccessToken(compartment)
    if err: return "", err

    compartment.Open()
    compartment.MarkOccupied()
    accessTokenMapping[accessToken.Code()] = accessToken
    return accessToken.Code(), nil
```

**Key ordering:** generate token first, then mark occupied. If you mark occupied first and token generation fails, you must roll back — but rollback code for `MarkOccupied` doesn't exist in the current design and adding it creates a new invariant to maintain. Generating first keeps the failure path clean.

### Pickup

```
Pickup(tokenCode):
    if tokenCode == "": return ErrInvalidAccessToken
    mu.Lock(); defer mu.Unlock()

    accessToken = accessTokenMapping[tokenCode]
    if accessToken == nil: return ErrInvalidAccessToken

    if accessToken.IsExpired():
        // Leave token and compartment in place. Staff owns cleanup.
        return ErrAccessTokenExpired

    accessToken.Compartment().Open()
    clearDeposit(accessToken)   // frees compartment + removes token from map
    return nil
```

**Why keep expired tokens in the map?** The package is still physically in the compartment. Removing the token would make the compartment unreachable by both customers and staff. The token stays as the handle staff use to call `RemoveExpiredPackage`.

### getAvailableCompartment (allocation)

```
getAvailableCompartment(size):
    if !allowSizeFallback:
        return findAvailableOfSize(size)   // exact match only

    // With fallback: walk sizes from requested upward
    start = indexOf(size, sizeOrder)
    for i = start; i < len(sizeOrder); i++:
        if c = findAvailableOfSize(sizeOrder[i]); c != nil:
            return c
    return nil
```

**sizeOrder = [Small, Medium, Large]** — a small package can fall back to Medium or Large, but a large package never gets squeezed smaller.

### clearDeposit

```
clearDeposit(accessToken):
    accessToken.Compartment().MarkFree()
    delete(accessTokenMapping, accessToken.Code())
```

Both a successful Pickup and a staff RemoveExpiredPackage funnel through here. The two facts (compartment is free, token is gone) can never drift out of sync.

---

## Verification

**Scenario: Driver deposits a small package; customer picks up; second customer attempts same code.**

```
Setup: locker with [S1 (Small), S2 (Small), M1 (Medium)]
       all compartments: Available

DepositPackage(Small):
  mu.Lock
  getAvailableCompartment(Small) -> S1 (first Available Small)
  generateAccessToken(S1) -> AccessToken{code: "042817", expiresAt: now+7d, compartment: S1}
  S1.Open()
  S1.MarkOccupied()  → S1.status = Occupied
  accessTokenMapping["042817"] = token
  mu.Unlock
  return "042817", nil

State: S1=Occupied, S2=Available, M1=Available
       accessTokenMapping: {"042817": token→S1}

Pickup("042817"):
  mu.Lock
  token = accessTokenMapping["042817"]  // found
  token.IsExpired() -> false (now < expiresAt)
  token.Compartment().Open()   // S1 door opens
  clearDeposit(token):
    S1.MarkFree()  → S1.status = Available
    delete(accessTokenMapping, "042817")
  mu.Unlock
  return nil

State: S1=Available, S2=Available, M1=Available
       accessTokenMapping: {}

Pickup("042817"):  // second attempt, same code
  mu.Lock
  accessTokenMapping["042817"] -> nil (not found)
  return ErrInvalidAccessToken

Check: S1 freed correctly. Code invalidated after one use. Second attempt returns clear error.
```

---

## Extensibility

| Follow-up | What changes | What stays the same |
|---|---|---|
| Size fallback (deposit in larger compartment) | `WithSizeFallback()` option; `getAvailableCompartment` walks `sizeOrder` | All public APIs, Compartment, AccessToken |
| Out-of-service compartments | `MarkOutOfService`/`MarkInService`; `CompartmentStatus` enum already has third value | Deposit/Pickup flow unchanged; `IsAvailable()` already returns false |
| Two-phase deposit (reserve + confirm) | Add `ReserveCompartment`, `ConfirmDeposit`, `CancelReservation`, `Reservation` struct | Single-phase `DepositPackage` unchanged |
| Notifications to customer on deposit/expiry | Add `NotificationService` interface; wire into `DepositPackage` | Locker, Compartment, AccessToken core unchanged |
| Weight sensors to auto-confirm deposit | Sensor callback calls `ConfirmDeposit(reservationID)` | Two-phase reservation API unchanged |
| Multi-locker network | Wrap Locker in a `LockerNetwork` that routes by location | Per-locker logic unchanged |

---

## What is Expected at Each Level

### Junior

A junior engineer is expected to identify the entities (Locker, Compartment, AccessToken) and produce a working single-threaded implementation where a driver can deposit and a customer can pick up. At minimum: a map from code to compartment ID, a 6-digit random code, an expiry timestamp on the token. Interviewers look for clean struct definitions, working field access, and at least one correct error return. Using a plain bool for occupied and a separate `outOfService bool` is acceptable at this level if they acknowledge the two-bool problem.

### Mid-level

A mid-level engineer is expected to introduce the three-state CompartmentStatus enum unprompted, explain why a second bool introduces ambiguity, and demonstrate thread safety with a single mutex on Locker. They should separate AccessToken as a first-class entity with its own IsExpired method (not check `time.Since(depositTime) > 7*24*time.Hour` inline in Pickup). Interviewers look for the ability to explain the Information Expert principle — Compartment should own its own status transitions — and correct use of a sync.Mutex (hold for the entire allocation-mark-record sequence, not just the lookup).

### Senior

A senior engineer is expected to design for testability from the start: injectable `timeNow` to avoid sleeping 7 days in tests, dependency injection of compartments into NewLocker (not created internally), and functional options for optional behavior like size fallback. They should proactively present the two-phase deposit as an extensibility point and implement it without changing the base DepositPackage path. Interviewers look for a system that is immediately recognizable as well-layered: Compartment owns its own state, Locker owns coordination, AccessToken owns expiry, and the three never blur their responsibilities.

---

## Class Diagram

```mermaid
classDiagram
    class Locker {
        -mu sync.Mutex
        -compartments []*Compartment
        -compartmentByID map[string]*Compartment
        -accessTokenMapping map[string]*AccessToken
        -reservationMapping map[string]*Reservation
        -allowSizeFallback bool
        +DepositPackage(size Size) string, error
        +Pickup(tokenCode string) error
        +OpenExpiredCompartments() []*Compartment
        +RemoveExpiredPackage(tokenCode string) error
        +MarkOutOfService(id string) error
        +MarkInService(id string) error
        +ReserveCompartment(size Size) string, error
        +ConfirmDeposit(reservationID string) string, error
        +CancelReservation(reservationID string) error
        +ExpireReservations()
    }

    class Compartment {
        -id string
        -size Size
        -status CompartmentStatus
        +ID() string
        +Size() Size
        +Status() CompartmentStatus
        +IsAvailable() bool
        +IsOccupied() bool
        +MarkOccupied()
        +MarkFree()
        +MarkOutOfService()
        +MarkInService()
        +Open()
    }

    class AccessToken {
        -code string
        -expiresAt time.Time
        -compartment *Compartment
        +Code() string
        +ExpiresAt() time.Time
        +Compartment() *Compartment
        +IsExpired() bool
    }

    class Reservation {
        -id string
        -compartment *Compartment
        -expiresAt time.Time
        +ID() string
        +Compartment() *Compartment
        +IsExpired() bool
    }

    class Size {
        <<enumeration>>
        Small
        Medium
        Large
    }

    class CompartmentStatus {
        <<enumeration>>
        Available
        Occupied
        OutOfService
    }

    Locker *-- Compartment : owns
    Locker --> AccessToken : manages
    Locker --> Reservation : manages
    AccessToken --> Compartment : unlocks
    Reservation --> Compartment : holds
    Compartment --> Size : has
    Compartment --> CompartmentStatus : tracks
```

---

## Complete Implementation

### size.go
```go
package main

// Size is the physical size of a locker compartment. Amazon Lockers come in
// a small, fixed set of sizes -- a package must be matched to a compartment
// of the same size (or, when the size-fallback option is enabled on the
// Locker, a larger one; see WithSizeFallback in locker.go).
type Size int

const (
	Small Size = iota
	Medium
	Large
)

func (s Size) String() string {
	switch s {
	case Small:
		return "Small"
	case Medium:
		return "Medium"
	case Large:
		return "Large"
	default:
		return "Unknown"
	}
}

// sizeOrder lists sizes smallest to largest. It's the backbone of the size
// fallback feature: to find a home for a SMALL package we walk this slice
// starting at SMALL, so we only ever fall back to something *bigger*, never
// smaller (a large package will never fit in a small compartment).
var sizeOrder = []Size{Small, Medium, Large}
```

### compartment_status.go
```go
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
```

### compartment.go
```go
package main

// Compartment is a single physical locker slot. It's the only entity that
// represents something you can touch: a door, a size, a lock.
//
// Design decision (see docs/DESIGN.md, "Where should occupancy live?"):
// Compartment owns and manages its own physical state -- whether it's
// available, holding a package, or pulled out of service for maintenance.
// Locker never reaches in and flips this state directly; it only ever asks
// IsAvailable() and trusts the answer, or calls MarkOccupied/MarkFree/
// MarkOutOfService/MarkInService to request a transition. That's the
// "Information Expert" principle: the object that owns the data is the
// object responsible for changing it correctly.
type Compartment struct {
	id     string
	size   Size
	status CompartmentStatus
}

// NewCompartment creates a compartment of the given size and ID. New
// compartments always start out Available.
func NewCompartment(id string, size Size) *Compartment {
	return &Compartment{
		id:     id,
		size:   size,
		status: Available,
	}
}

func (c *Compartment) ID() string {
	return c.id
}

func (c *Compartment) Size() Size {
	return c.size
}

func (c *Compartment) Status() CompartmentStatus {
	return c.status
}

// IsAvailable reports whether a package can be deposited here right now.
// This is the only question Locker's allocation logic ever asks a
// Compartment (see getAvailableCompartment in locker.go).
func (c *Compartment) IsAvailable() bool {
	return c.status == Available
}

// IsOccupied reports whether a package (or an unconfirmed reservation) is
// currently assigned to this compartment.
func (c *Compartment) IsOccupied() bool {
	return c.status == Occupied
}

// MarkOccupied is called the moment a compartment is handed out, either via
// a straight deposit or via a two-phase reservation (see locker.go).
func (c *Compartment) MarkOccupied() {
	c.status = Occupied
}

// MarkFree returns the compartment to service after a pickup, a staff
// removal, or a cancelled/expired reservation.
//
// It deliberately does nothing if the compartment is currently
// OutOfService: freeing a package should never silently put a broken door
// back into the allocation pool. Only an explicit MarkInService() call can
// do that, because that's a staff decision ("we fixed it"), not a side
// effect of somebody picking up a package.
func (c *Compartment) MarkFree() {
	if c.status == OutOfService {
		return
	}
	c.status = Available
}

// MarkOutOfService pulls this compartment out of the allocation pool, e.g.
// because its lock or door motor failed. getAvailableCompartment skips it
// automatically since IsAvailable() now returns false.
func (c *Compartment) MarkOutOfService() {
	c.status = OutOfService
}

// MarkInService is the staff action that undoes MarkOutOfService once a
// compartment has been repaired. It's a no-op if the compartment wasn't
// out of service to begin with.
func (c *Compartment) MarkInService() {
	if c.status == OutOfService {
		c.status = Available
	}
}

// Open triggers the physical unlock mechanism. Real hardware would drive a
// solenoid or motor here and auto-relock after ~30 seconds; this codebase
// simulates that by printing to stdout so a learner running main.go can see
// exactly when a door "opens". Swap this out for a real hardware driver
// call in production.
func (c *Compartment) Open() {
	println("[hardware] compartment", c.id, "unlocked")
}
```

### clock.go
```go
package main

import "time"

// timeNow is the clock every expiry check and every "issued at" timestamp
// in this package goes through, instead of calling time.Now() directly.
//
// Why bother? AccessToken.IsExpired() needs to become true 7 *days* from
// now. A test can't (and shouldn't) sleep for a week to exercise that path.
// By routing "now" through this package-level variable, a test can swap in
// a fake clock -- see withFrozenClock in locker_test.go -- fast-forward it
// past the expiry, and assert the pickup/staff flows behave correctly.
// Production code never touches this; it's the one seam we add purely for
// testability.
var timeNow = time.Now
```

### access_token.go
```go
package main

import "time"

// AccessTokenTTL is how long a generated code stays valid before it
// expires. Straight from the requirements: "Access tokens expire after 7
// days."
const AccessTokenTTL = 7 * 24 * time.Hour

// AccessToken is a bearer token for exactly one Compartment. It's tempting
// to think of the access code as "just a string field" on Package or
// Compartment, but it's really its own concept: a token that grants access
// until a specific time. Making it a first-class entity means it -- not
// Locker, not Compartment -- owns the expiration rule and enforces it via
// IsExpired(). That's the same Information Expert principle as Compartment
// owning its own occupancy.
type AccessToken struct {
	code        string
	expiresAt   time.Time
	compartment *Compartment
}

// NewAccessToken creates a token for the given compartment, valid until
// expiresAt.
func NewAccessToken(code string, expiresAt time.Time, compartment *Compartment) *AccessToken {
	return &AccessToken{
		code:        code,
		expiresAt:   expiresAt,
		compartment: compartment,
	}
}

// IsExpired reports whether this token can no longer be redeemed for
// pickup. Note this uses timeNow() (see clock.go), not time.Now() directly,
// so tests can fast-forward past the 7-day window without sleeping.
func (a *AccessToken) IsExpired() bool {
	return !timeNow().Before(a.expiresAt)
}

// Compartment returns the compartment this token unlocks.
func (a *AccessToken) Compartment() *Compartment {
	return a.compartment
}

// Code returns the code the customer types in to redeem this token.
func (a *AccessToken) Code() string {
	return a.code
}

// ExpiresAt returns the moment this token stops being valid. Mostly useful
// for displaying "your code expires on <date>" to a caller.
func (a *AccessToken) ExpiresAt() time.Time {
	return a.expiresAt
}
```

### reservation.go
```go
package main

import "time"

// ReservationTTL bounds how long a driver has between opening a compartment
// (ReserveCompartment) and confirming the package is actually inside
// (ConfirmDeposit) before the hold is released automatically. See
// "Extensibility #3: two-phase deposit" in docs/DESIGN.md for the full
// reasoning.
const ReservationTTL = 2 * time.Minute

// Reservation represents a temporary hold on a Compartment between the
// moment a driver opens the door and the moment they confirm the package
// was placed inside. It only exists to support the optional two-phase
// deposit flow (ReserveCompartment -> ConfirmDeposit / CancelReservation in
// locker.go); the default single-phase DepositPackage flow never creates
// one, because the base requirements don't ask for this extra step.
type Reservation struct {
	id          string
	compartment *Compartment
	expiresAt   time.Time
}

// NewReservation creates a hold on compartment that lapses at expiresAt if
// nobody confirms or cancels it first.
func NewReservation(id string, compartment *Compartment, expiresAt time.Time) *Reservation {
	return &Reservation{id: id, compartment: compartment, expiresAt: expiresAt}
}

// IsExpired reports whether the driver ran out of time to confirm the
// deposit. Like AccessToken, this goes through timeNow() so tests can
// simulate the timeout without sleeping.
func (r *Reservation) IsExpired() bool {
	return !timeNow().Before(r.expiresAt)
}

// ID returns the reservation identifier handed to the driver by
// ReserveCompartment.
func (r *Reservation) ID() string {
	return r.id
}

// Compartment returns the compartment this reservation is holding.
func (r *Reservation) Compartment() *Compartment {
	return r.compartment
}
```

### code_generator.go
```go
package main

import (
	"crypto/rand"
	"fmt"
	"math/big"
)

// generateCode produces a 6-digit numeric access code. An access token
// guards a physical package, so we use crypto/rand (a cryptographically
// secure source) rather than math/rand -- the article flags this
// explicitly: "In a real system, you'd use a cryptographically secure
// random generator."
func generateCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", fmt.Errorf("generating access code: %w", err)
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

// generateReservationID produces an identifier for a two-phase reservation
// (see Locker.ReserveCompartment). Unlike the customer-facing access code,
// nobody reads this aloud, so a random hex string is fine.
func generateReservationID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generating reservation id: %w", err)
	}
	return fmt.Sprintf("%x", b), nil
}
```

### errors.go
```go
package main

import "errors"

// Sentinel errors for the locker system. Callers can compare against these
// with errors.Is (or a plain == for these simple cases) instead of parsing
// error strings, and each one maps to exactly one line in the requirements.
var (
	// ErrNoCompartmentAvailable: "Return an error. The driver would need to
	// try a different locker location or come back later."
	ErrNoCompartmentAvailable = errors.New("no available compartment of the requested size")

	// ErrInvalidAccessToken covers both "this code was never issued" and
	// "this code was already redeemed". Once a token is picked up we delete
	// it from the lookup map (see Locker.clearDeposit), so a second attempt
	// with the same code is indistinguishable from a code that never
	// existed. The article calls this out explicitly: distinguishing the
	// two would need an extra "used tokens" set for marginal UX benefit.
	ErrInvalidAccessToken = errors.New("invalid access token code")

	// ErrAccessTokenExpired is kept separate from ErrInvalidAccessToken
	// because it's actionable: the user's package is still in the locker,
	// they just need to contact support instead of retyping their code.
	ErrAccessTokenExpired = errors.New("access token has expired")

	// ErrAccessTokenNotExpired guards RemoveExpiredPackage: staff can only
	// force-clear a compartment once its token has actually expired, so a
	// still-valid pickup can't be evicted early.
	ErrAccessTokenNotExpired = errors.New("access token has not expired yet")

	// ErrCompartmentNotFound backs the staff maintenance operations, which
	// look a compartment up by ID.
	ErrCompartmentNotFound = errors.New("compartment not found")

	// ErrReservationNotFound / ErrReservationExpired back the two-phase
	// reserve/confirm deposit flow (see "Extensibility #3" in
	// docs/DESIGN.md and ReserveCompartment/ConfirmDeposit in locker.go).
	ErrReservationNotFound = errors.New("reservation not found")
	ErrReservationExpired  = errors.New("reservation has expired; the compartment was released")

	// ErrNoTokenAvailable is returned when generateAccessToken cannot find a
	// unique code after the maximum number of retries. In practice this only
	// occurs when the entire 6-digit code space (10^6 codes) is exhausted.
	ErrNoTokenAvailable = errors.New("no access token code available; locker code space is full")
)
```

### locker.go
```go
package main

import "sync"

// Locker is the system's orchestrator and its only public entry point.
// Everything a delivery driver or a customer does goes through Locker: it
// owns every Compartment, owns the AccessToken lookup table, and is the
// only class that knows how deposit, pickup, and staff maintenance are
// wired together end to end. AccessToken and Compartment each manage a
// narrow slice of state (expiry, physical occupancy); Locker is the one
// that coordinates them into a workflow.
type Locker struct {
	mu                 sync.Mutex // guards all mutable fields; every public method acquires it
	compartments       []*Compartment
	compartmentByID    map[string]*Compartment // O(1) lookup by ID for staff operations
	accessTokenMapping map[string]*AccessToken
	reservationMapping map[string]*Reservation // Extensibility #3: two-phase deposit
	allowSizeFallback  bool                    // Extensibility #1: size fallback
}

// Option configures optional Locker behavior at construction time. This is
// Go's "functional options" pattern: it lets us add new configuration
// knobs later (like allowSizeFallback) without changing the signature of
// NewLocker or resorting to a constructor with a growing list of positional
// bool parameters that are easy to mix up at the call site.
type Option func(*Locker)

// WithSizeFallback lets a package be placed in a larger compartment when no
// exact-size compartment is free instead of rejecting the deposit. This is
// "Extensibility #1" from the article. It's off by default because the
// base requirements are explicit: "For now, match the size exactly. If
// there's no compartment of the right size, reject the deposit."
func WithSizeFallback() Option {
	return func(l *Locker) {
		l.allowSizeFallback = true
	}
}

// NewLocker wires a Locker around a fixed set of physical compartments.
// Compartments are supplied by the caller (dependency injection) rather
// than created internally, which keeps Locker decoupled from how many
// compartments of each size a given physical location has.
func NewLocker(compartments []*Compartment, opts ...Option) *Locker {
	byID := make(map[string]*Compartment, len(compartments))
	for _, c := range compartments {
		byID[c.ID()] = c
	}
	l := &Locker{
		compartments:       compartments,
		compartmentByID:    byID,
		accessTokenMapping: make(map[string]*AccessToken),
		reservationMapping: make(map[string]*Reservation),
	}
	for _, opt := range opts {
		opt(l)
	}
	return l
}

// DepositPackage finds a free compartment of the requested size, opens it,
// marks it occupied, and returns a fresh access token code.
func (l *Locker) DepositPackage(size Size) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	compartment := l.getAvailableCompartment(size)
	if compartment == nil {
		return "", ErrNoCompartmentAvailable
	}

	accessToken, err := l.generateAccessToken(compartment)
	if err != nil {
		return "", err
	}

	compartment.Open()
	compartment.MarkOccupied()
	l.accessTokenMapping[accessToken.Code()] = accessToken

	return accessToken.Code(), nil
}

// Pickup validates a customer's access token and, if it checks out, opens
// the compartment it belongs to.
func (l *Locker) Pickup(tokenCode string) error {
	if tokenCode == "" {
		return ErrInvalidAccessToken
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	accessToken, exists := l.accessTokenMapping[tokenCode]
	if !exists {
		return ErrInvalidAccessToken
	}

	if accessToken.IsExpired() {
		return ErrAccessTokenExpired
	}

	compartment := accessToken.Compartment()
	compartment.Open()
	l.clearDeposit(accessToken)
	return nil
}

// OpenExpiredCompartments is a staff-only operation: it opens every
// compartment whose access token has expired so staff can physically pull
// the package out and return it to sender.
func (l *Locker) OpenExpiredCompartments() []*Compartment {
	l.mu.Lock()
	defer l.mu.Unlock()

	var opened []*Compartment
	for _, accessToken := range l.accessTokenMapping {
		if accessToken.IsExpired() {
			compartment := accessToken.Compartment()
			compartment.Open()
			opened = append(opened, compartment)
		}
	}
	return opened
}

// RemoveExpiredPackage frees a compartment whose token has expired. Staff
// must call this after physically removing the package.
func (l *Locker) RemoveExpiredPackage(tokenCode string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	accessToken, exists := l.accessTokenMapping[tokenCode]
	if !exists {
		return ErrInvalidAccessToken
	}
	if !accessToken.IsExpired() {
		return ErrAccessTokenNotExpired
	}
	l.clearDeposit(accessToken)
	return nil
}

// MarkOutOfService pulls a compartment out of the allocation pool.
func (l *Locker) MarkOutOfService(compartmentID string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	compartment := l.findByID(compartmentID)
	if compartment == nil {
		return ErrCompartmentNotFound
	}
	compartment.MarkOutOfService()
	return nil
}

// MarkInService returns a previously broken compartment to the pool.
func (l *Locker) MarkInService(compartmentID string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	compartment := l.findByID(compartmentID)
	if compartment == nil {
		return ErrCompartmentNotFound
	}
	compartment.MarkInService()
	return nil
}

// ReserveCompartment opens a compartment and holds it for the driver without
// generating an access token yet.
func (l *Locker) ReserveCompartment(size Size) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	compartment := l.getAvailableCompartment(size)
	if compartment == nil {
		return "", ErrNoCompartmentAvailable
	}

	compartment.Open()
	compartment.MarkOccupied()

	reservationID, err := generateReservationID()
	if err != nil {
		compartment.MarkFree()
		return "", err
	}
	reservation := NewReservation(reservationID, compartment, timeNow().Add(ReservationTTL))
	l.reservationMapping[reservationID] = reservation

	return reservationID, nil
}

// ConfirmDeposit finalizes a reservation once the driver has placed the package.
func (l *Locker) ConfirmDeposit(reservationID string) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	reservation, exists := l.reservationMapping[reservationID]
	if !exists {
		return "", ErrReservationNotFound
	}
	if reservation.IsExpired() {
		l.releaseReservation(reservation)
		return "", ErrReservationExpired
	}

	compartment := reservation.Compartment()
	accessToken, err := l.generateAccessToken(compartment)
	if err != nil {
		l.releaseReservation(reservation)
		return "", err
	}
	l.accessTokenMapping[accessToken.Code()] = accessToken
	delete(l.reservationMapping, reservationID)

	return accessToken.Code(), nil
}

// CancelReservation releases a hold the driver never completed.
func (l *Locker) CancelReservation(reservationID string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	reservation, exists := l.reservationMapping[reservationID]
	if !exists {
		return ErrReservationNotFound
	}
	l.releaseReservation(reservation)
	return nil
}

// ExpireReservations sweeps reservations that were never confirmed within
// ReservationTTL, freeing their compartments back to the pool.
func (l *Locker) ExpireReservations() {
	l.mu.Lock()
	defer l.mu.Unlock()

	for id, reservation := range l.reservationMapping {
		if reservation.IsExpired() {
			reservation.Compartment().MarkFree()
			delete(l.reservationMapping, id)
		}
	}
}

func (l *Locker) releaseReservation(reservation *Reservation) {
	reservation.Compartment().MarkFree()
	delete(l.reservationMapping, reservation.ID())
}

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

func (l *Locker) findAvailableOfSize(size Size) *Compartment {
	for _, c := range l.compartments {
		if c.Size() == size && c.IsAvailable() {
			return c
		}
	}
	return nil
}

func (l *Locker) findByID(id string) *Compartment {
	return l.compartmentByID[id]
}

const maxTokenRetries = 10

func (l *Locker) generateAccessToken(compartment *Compartment) (*AccessToken, error) {
	for range maxTokenRetries {
		code, err := generateCode()
		if err != nil {
			return nil, err
		}
		if _, exists := l.accessTokenMapping[code]; exists {
			continue
		}
		expiresAt := timeNow().Add(AccessTokenTTL)
		return NewAccessToken(code, expiresAt, compartment), nil
	}
	return nil, ErrNoTokenAvailable
}

func (l *Locker) clearDeposit(accessToken *AccessToken) {
	compartment := accessToken.Compartment()
	compartment.MarkFree()
	delete(l.accessTokenMapping, accessToken.Code())
}
```

### main.go
```go
// Command amazon_locker is a small interactive demo of the Locker system
// described in docs/DESIGN.md. Run it with:
//
//	go run ./amazon_locker
//
// It's meant to be read top-to-bottom as a tour of the public API: every
// menu option maps directly to one exported Locker method.
package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

func main() {
	fmt.Println("=== Amazon Locker ===")
	fmt.Println("A small locker station with 2 Small, 2 Medium, and 1 Large compartment.")
	fmt.Println()

	locker := NewLocker([]*Compartment{
		NewCompartment("S1", Small),
		NewCompartment("S2", Small),
		NewCompartment("M1", Medium),
		NewCompartment("M2", Medium),
		NewCompartment("L1", Large),
	}, WithSizeFallback())

	reader := bufio.NewReader(os.Stdin)

	for {
		printMenu()
		switch readChoice(reader) {
		case 1:
			handleDeposit(reader, locker)
		case 2:
			handlePickup(reader, locker)
		case 3:
			handleReserveAndConfirm(reader, locker)
		case 4:
			handleOpenExpiredCompartments(locker)
		case 5:
			handleRemoveExpiredPackage(reader, locker)
		case 6:
			handleMaintenance(reader, locker)
		case 7:
			printStatus(locker)
		case 0:
			fmt.Println("Goodbye!")
			return
		default:
			fmt.Println("Invalid choice, please pick one of the numbers above.")
		}
		fmt.Println()
	}
}

// printMenu prints the interactive menu options to stdout.
func printMenu() {
	fmt.Println("What would you like to do?")
	fmt.Println("1. Deposit a package (driver)")
	fmt.Println("2. Pick up a package (customer)")
	fmt.Println("3. Reserve + confirm a deposit (two-phase flow)")
	fmt.Println("4. Staff: open all expired compartments")
	fmt.Println("5. Staff: remove an expired package (frees the compartment)")
	fmt.Println("6. Staff: mark a compartment out of service / back in service")
	fmt.Println("7. Show locker status")
	fmt.Println("0. Exit")
	fmt.Print("> ")
}

// readChoice reads a numeric menu selection from stdin, returning -1 on parse error.
func readChoice(reader *bufio.Reader) int {
	line := readLine(reader)
	choice, err := strconv.Atoi(line)
	if err != nil {
		return -1
	}
	return choice
}

// readLine reads one line from stdin and returns it with leading/trailing whitespace trimmed.
func readLine(reader *bufio.Reader) string {
	line, _ := reader.ReadString('\n')
	return strings.TrimSpace(line)
}

// readSize prompts the user for S/M/L and returns the corresponding Size constant.
// The bool return is false when the input is unrecognised; callers should abort on false.
func readSize(reader *bufio.Reader) (Size, bool) {
	fmt.Print("Size (S/M/L): ")
	switch strings.ToUpper(readLine(reader)) {
	case "S":
		return Small, true
	case "M":
		return Medium, true
	case "L":
		return Large, true
	default:
		fmt.Println("Unrecognized size, please enter S, M, or L.")
		return Small, false
	}
}

// handleDeposit prompts for a package size and calls DepositPackage, printing the resulting code.
func handleDeposit(reader *bufio.Reader, locker *Locker) {
	size, ok := readSize(reader)
	if !ok {
		return
	}

	code, err := locker.DepositPackage(size)
	if err != nil {
		fmt.Printf("Deposit failed: %v\n", err)
		return
	}
	fmt.Printf("Deposit succeeded! Give this code to the customer: %s\n", code)
}

// handlePickup prompts for an access code and calls Pickup, opening the compartment on success.
func handlePickup(reader *bufio.Reader, locker *Locker) {
	fmt.Print("Access code: ")
	code := readLine(reader)

	if err := locker.Pickup(code); err != nil {
		fmt.Printf("Pickup failed: %v\n", err)
		return
	}
	fmt.Println("Pickup succeeded! Compartment door opened.")
}

// handleReserveAndConfirm runs the two-phase deposit flow: reserve, then confirm or cancel.
func handleReserveAndConfirm(reader *bufio.Reader, locker *Locker) {
	size, ok := readSize(reader)
	if !ok {
		return
	}

	reservationID, err := locker.ReserveCompartment(size)
	if err != nil {
		fmt.Printf("Reservation failed: %v\n", err)
		return
	}
	fmt.Printf("Compartment opened and held under reservation %s.\n", reservationID)
	fmt.Println("Place the package, then choose what happens next:")
	fmt.Println("  1. Confirm the deposit")
	fmt.Println("  2. Cancel the reservation")
	fmt.Print("> ")

	switch readChoice(reader) {
	case 1:
		code, err := locker.ConfirmDeposit(reservationID)
		if err != nil {
			fmt.Printf("Confirmation failed: %v\n", err)
			return
		}
		fmt.Printf("Deposit confirmed! Give this code to the customer: %s\n", code)
	case 2:
		if err := locker.CancelReservation(reservationID); err != nil {
			fmt.Printf("Cancellation failed: %v\n", err)
			return
		}
		fmt.Println("Reservation cancelled, compartment freed.")
	default:
		fmt.Println("Invalid choice; reservation left pending (it will expire on its own).")
	}
}

// handleOpenExpiredCompartments calls OpenExpiredCompartments and prints which doors were opened.
func handleOpenExpiredCompartments(locker *Locker) {
	opened := locker.OpenExpiredCompartments()
	if len(opened) == 0 {
		fmt.Println("No expired compartments to open.")
		return
	}
	fmt.Println("Opened the following expired compartments for staff to clear:")
	for _, c := range opened {
		fmt.Printf("  - %s (%s)\n", c.ID(), c.Size())
	}
}

// handleRemoveExpiredPackage prompts for an expired token code and calls RemoveExpiredPackage.
func handleRemoveExpiredPackage(reader *bufio.Reader, locker *Locker) {
	fmt.Print("Access code of the expired package: ")
	code := readLine(reader)

	if err := locker.RemoveExpiredPackage(code); err != nil {
		fmt.Printf("Could not clear that package: %v\n", err)
		return
	}
	fmt.Println("Package cleared; compartment is available again.")
}

// handleMaintenance prompts for a compartment ID and marks it out of service or back in service.
func handleMaintenance(reader *bufio.Reader, locker *Locker) {
	fmt.Print("Compartment ID: ")
	id := readLine(reader)

	fmt.Println("1. Mark out of service")
	fmt.Println("2. Mark back in service")
	fmt.Print("> ")

	var err error
	switch readChoice(reader) {
	case 1:
		err = locker.MarkOutOfService(id)
	case 2:
		err = locker.MarkInService(id)
	default:
		fmt.Println("Invalid choice.")
		return
	}
	if err != nil {
		fmt.Printf("Could not update compartment: %v\n", err)
		return
	}
	fmt.Println("Compartment updated.")
}

// printStatus prints a table of every compartment's ID, size, and current status.
func printStatus(locker *Locker) {
	fmt.Println("Compartment | Size   | Status")
	fmt.Println("------------|--------|----------")
	for _, c := range locker.compartments {
		fmt.Printf("%-11s | %-6s | %s\n", c.ID(), c.Size(), c.Status())
	}
}
```

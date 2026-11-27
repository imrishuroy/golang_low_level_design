# Amazon Locker - Low Level Design in Go

A fully worked, heavily commented Go implementation of the classic "Design an
Amazon Locker System" LLD interview problem. This folder is meant to be a
one-stop learning resource: read the code top to bottom, run the demo, read
`docs/DESIGN.md` for the full textbook-style walkthrough (problem statement,
requirements, entity design, patterns, verification, extensibility).

## Features

- **Core flow**: deposit a package -> get a 6-digit access code -> pick it up
  with that code, exactly as described in the base requirements.
- **Size matching**: a package is only ever placed in a compartment of a
  matching size, unless size fallback is explicitly turned on.
- **Access token expiry**: codes expire after 7 days (`AccessTokenTTL`),
  driven by a swappable clock so tests don't need to sleep for a week.
- **Three extensibility features, fully implemented (not just discussed)**:
  1. **Size fallback** - `WithSizeFallback()` lets a Small package spill into
     a Medium or Large compartment instead of being rejected.
  2. **Out-of-service compartments** - a `CompartmentStatus` enum
     (`Available` / `Occupied` / `OutOfService`) lets staff pull a broken
     compartment out of rotation without touching occupancy tracking.
  3. **Two-phase deposit** - `ReserveCompartment` -> `ConfirmDeposit` /
     `CancelReservation` lets a caller open a compartment and hold it before
     committing to handing out a customer code, with a TTL so an abandoned
     hold releases itself.
- **Interactive CLI demo** (`main.go`) exercising every public method.
- **~27 tests** covering the happy paths, edge cases, and every extensibility
  feature, using a fake clock instead of real sleeps.

## Project Structure

```
amazon_locker/
├── docs/
│   └── DESIGN.md            # Full tutorial: problem -> requirements -> design -> code -> verification
├── size.go                  # Size enum (Small, Medium, Large) + fallback ordering
├── compartment_status.go    # CompartmentStatus enum (Available, Occupied, OutOfService)
├── compartment.go           # Compartment: a single physical locker slot
├── compartment_test.go
├── access_token.go          # AccessToken: a time-limited pickup code bound to one compartment
├── access_token_test.go
├── reservation.go           # Reservation: a temporary hold used by the two-phase deposit flow
├── errors.go                # Sentinel errors returned by the Locker API
├── clock.go                 # timeNow seam so expiry logic is testable without sleeping
├── code_generator.go        # crypto/rand-based access code + reservation ID generation
├── locker.go                # Locker: the orchestrator and only public entry point
├── locker_test.go           # Locker tests + shared clock-freezing test helpers
├── main.go                  # Interactive CLI demo
└── README.md
```

## Installation

This folder is part of the repo's root Go module (`golang_low_level_design`);
there's no separate `go.mod` here. From the repository root:

```bash
go build ./amazon_locker/...
```

## Usage

### Running the demo

```bash
go run ./amazon_locker
```

You'll get an interactive menu:

```
=== Amazon Locker ===
A small locker station with 2 Small, 2 Medium, and 1 Large compartment.

What would you like to do?
1. Deposit a package (driver)
2. Pick up a package (customer)
3. Reserve + confirm a deposit (two-phase flow)
4. Staff: open all expired compartments
5. Staff: remove an expired package (frees the compartment)
6. Staff: mark a compartment out of service / back in service
7. Show locker status
0. Exit
>
```

Every menu option maps directly to one exported `Locker` method, so the demo
doubles as a live tour of the API.

### As a package

Since everything lives in `package main`, the cleanest way to reuse this code
elsewhere is to read it as a reference implementation (or copy the files into
your own package and rename it). For experimenting inside this folder, the
patterns look like:

```go
locker := NewLocker([]*Compartment{
    NewCompartment("S1", Small),
    NewCompartment("M1", Medium),
    NewCompartment("L1", Large),
}, WithSizeFallback())

code, err := locker.DepositPackage(Medium)
// hand `code` to the customer...

err = locker.Pickup(code)
// door opens, compartment is freed, code is invalidated
```

## API Reference

### Locker (the orchestrator)

| Method | Description |
|--------|-------------|
| `NewLocker(compartments []*Compartment, opts ...Option) *Locker` | Wire up a locker station around a fixed set of compartments |
| `WithSizeFallback() Option` | Opt-in: allow a package to use a larger compartment when no exact size is free |
| `DepositPackage(size Size) (string, error)` | Single-phase deposit; returns the customer's access code |
| `Pickup(tokenCode string) error` | Redeem a code: opens the door, frees the compartment, invalidates the code |
| `OpenExpiredCompartments() []*Compartment` | Staff op: opens every compartment whose token has expired |
| `RemoveExpiredPackage(tokenCode string) error` | Staff op: frees a compartment after physically clearing an expired package |
| `MarkOutOfService(compartmentID string) error` | Staff op: pulls a compartment out of the allocation pool |
| `MarkInService(compartmentID string) error` | Staff op: returns a repaired compartment to the pool |
| `ReserveCompartment(size Size) (string, error)` | Two-phase deposit, step 1: open + hold a compartment, returns a reservation ID |
| `ConfirmDeposit(reservationID string) (string, error)` | Two-phase deposit, step 2: turns a hold into a real access code |
| `CancelReservation(reservationID string) error` | Releases a hold the driver never completed |
| `ExpireReservations()` | Sweeps holds that were never confirmed within `ReservationTTL` |

### Compartment

| Method | Description |
|--------|-------------|
| `NewCompartment(id string, size Size) *Compartment` | Create a compartment; starts `Available` |
| `ID() string` / `Size() Size` / `Status() CompartmentStatus` | Getters |
| `IsAvailable() bool` / `IsOccupied() bool` | Convenience status checks |
| `MarkOccupied()` / `MarkFree()` | Occupancy transitions (`MarkFree` is a no-op if `OutOfService`) |
| `MarkOutOfService()` / `MarkInService()` | Maintenance transitions |
| `Open()` | Simulates unlocking the physical door |

### AccessToken

| Method | Description |
|--------|-------------|
| `NewAccessToken(code string, expiresAt time.Time, compartment *Compartment) *AccessToken` | Create a token |
| `IsExpired() bool` | Whether the token can still be redeemed |
| `Code() string` / `Compartment() *Compartment` / `ExpiresAt() time.Time` | Getters |
| `const AccessTokenTTL = 7 * 24 * time.Hour` | How long a code stays valid |

### Reservation (two-phase deposit)

| Method | Description |
|--------|-------------|
| `NewReservation(id string, compartment *Compartment, expiresAt time.Time) *Reservation` | Create a hold |
| `IsExpired() bool` | Whether the driver ran out of time to confirm |
| `ID() string` / `Compartment() *Compartment` | Getters |
| `const ReservationTTL = 2 * time.Minute` | How long an unconfirmed hold survives |

### Size / CompartmentStatus enums

```go
type Size int
const ( Small Size = iota; Medium; Large )

type CompartmentStatus int
const ( Available CompartmentStatus = iota; Occupied; OutOfService )
```

### Sentinel errors (`errors.go`)

`ErrNoCompartmentAvailable`, `ErrInvalidAccessToken`, `ErrAccessTokenExpired`,
`ErrAccessTokenNotExpired`, `ErrCompartmentNotFound`,
`ErrReservationNotFound`, `ErrReservationExpired` - compare against these with
`errors.Is`.

## Running Tests

```bash
# From the repo root
go test ./amazon_locker/...

# Verbose
go test -v ./amazon_locker/...

# With coverage
go test -cover ./amazon_locker/...
```

## Design Patterns Used

1. **Orchestrator** - `Locker` is the only object that knows how deposit,
   pickup, and staff maintenance fit together; `Compartment` and
   `AccessToken` don't know about each other.
2. **Information Expert** - `Compartment` owns its own occupancy/status
   transitions; `AccessToken` owns its own expiry check.
3. **Functional Options** - `WithSizeFallback()` adds optional configuration
   to `NewLocker` without a constructor with a growing list of booleans.
4. **Sentinel Errors** - sentinel `error` values compared with `errors.Is`,
   one per distinct requirement/edge case.
5. **Enum over Boolean** - `CompartmentStatus` replaces a plain
   `occupied bool` so a third real-world state (out of service) has
   somewhere to live.
6. **Two-Phase Commit** - `ReserveCompartment` / `ConfirmDeposit` /
   `CancelReservation` separate "hold a resource" from "commit to it",
   exactly like a database transaction's prepare/commit split.

## Key Design Decisions

1. **`Package` is deliberately not a class.** It has no independent
   behavior or lifecycle worth modeling - see `docs/DESIGN.md` for the full
   reasoning ("not every noun deserves to be a class").
2. **Deposit returns a code, never a compartment ID.** The driver doesn't
   need to know which door is theirs; they just see which one pops open.
3. **A wrong code and an already-used code look identical to the caller**
   (`ErrInvalidAccessToken`), matching the requirements exactly and avoiding
   a second "used codes" set for marginal benefit.
4. **`MarkFree` never overrides `OutOfService`.** Only an explicit
   `MarkInService()` staff action can bring a broken compartment back, so a
   pickup or cleanup can never silently un-break it.
5. **A swappable clock (`timeNow`) instead of `time.Now()` everywhere.**
   Lets tests fast-forward past a 7-day token or a 2-minute reservation
   without ever calling `time.Sleep`.

## License

MIT

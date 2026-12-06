# Amazon Locker - Whiteboard Session

This document shows exactly what lands on the board during a 45-minute LLD interview.
No running code. No Go syntax. Pure whiteboard marks - boxes, arrows, pseudocode - plus
the one or two sentences to say out loud at each step.

Use `docs/DESIGN.md` for the full explanation of *why* each decision was made.
Use this doc to practice the *what* and *how fast*.

---

## Step 1 - Requirements (~5 min)

Write these verbatim. Mark out-of-scope explicitly - it signals discipline.

```
Requirements:
1. A locker station holds compartments of fixed sizes: Small, Medium, Large.
2. A driver deposits a package of a given size; system finds a free compartment.
3. If no compartment of that size is free, reject the deposit.
4. A successful deposit opens the compartment and returns a unique access code.
5. A customer presents the code to open their compartment and collect the package.
6. Invalid or already-used codes are rejected.
7. Access codes expire after 7 days.
8. Staff can identify compartments whose codes have expired and clear them.

Out of scope:
- Customer notification (SMS / app / email) - code is generated but not sent
- Distributed coordination across multiple physical locker stations/clusters (single-process mutex is in scope and in the design)
- Payment or package-content validation
- Physical hardware drivers (simulated in this design)
- UI beyond the terminal demo
```

**Say:** "My two key clarifying questions: First, must packages match compartment
size exactly, or can they fall back to a larger one? Second, what happens when a
customer never shows up - does staff intervene? Both answers directly change the design."

---

## Step 2 - Entities (~3 min)

Scan requirements for meaningful nouns. Apply the filter test before writing any class.

```
Filter test:
  Does it own changing state or enforce a rule? → class
  Is it just data attached to something else?   → field on that class

Nouns from requirements:
  locker           → class  (orchestrator - coordinates all operations)
  compartment      → class  (owns physical state: available/occupied/broken)
  access token     → class  (owns expiry lifecycle independently of Compartment)
  package          → NOT a class ← KEY INSIGHT (see below)
  driver/customer  → NOT a class (they're callers, not stored entities)
  size             → NOT a class (closed enum: Small/Medium/Large)
  code             → NOT a class (a string field on AccessToken)

Extension entities:
  reservation      → class  (two-phase deposit: holds a compartment before package is placed)
```

**The Package insight - say this out loud:**
"Package has no behavior. We never ask 'how heavy is this package' or 'what's inside it.'
Everything interesting - which compartment holds it, how to retrieve it - is already owned
by Compartment and AccessToken. Modeling Package as a class gives us a struct nobody
calls methods on. Not every noun deserves to be a class."

---

## Step 3 - Relationships (~3 min)

Draw boxes and arrows. No UML needed.

```
┌──────────────────────────────────────────────────────────────┐
│                          Locker                              │
│  compartments[], compartmentByID, accessTokenMapping,        │
│  reservationMapping, allowSizeFallback, mu (mutex)           │
└──────────┬────────────────────┬────────────────┬─────────────┘
           │ has-many           │ has-many        │ has-many
           ▼                    ▼                 ▼
   ┌──────────────┐   ┌──────────────────┐  ┌─────────────┐
   │ Compartment  │   │   AccessToken    │  │ Reservation │
   │              │◄──│   compartment    │  │ compartment │
   │ id, size,    │   │   code           │  │ id,expiresAt│
   │ status       │   │   expiresAt      │  └──────┬──────┘
   └──────────────┘   └──────────────────┘         │
         ▲                                          │
         └──────────────────────────────────────────┘
   (AccessToken.compartment and Reservation.compartment each
    point independently to the same Compartment instance)
```

**Key observation:** Compartment never points up to Locker. AccessToken and Reservation
never know about each other. All coordination flows through Locker (Orchestrator Pattern).

```
Enum: Size          → {Small, Medium, Large}
Enum: CompartmentStatus → {Available, Occupied, OutOfService}
```

---

## Step 4 - Class Outlines (~10 min)

Write State + Behavior for each class. Use plain notation - not Go, not Java.

```
┌──────────────────────────────────────────────────────────┐
│ Locker  (orchestrator)                                   │
│ ─────────────────────────────────────────────────────── │
│ State:                                                   │
│   compartments       → []*Compartment                    │
│   compartmentByID    → map[id → Compartment]  ← O(1)     │
│                         secondary index for staff ops     │
│   accessTokenMapping → map[code → AccessToken]           │
│   reservationMapping → map[id → Reservation]             │
│   allowSizeFallback  → bool  (off by default)            │
│   mu                 → mutex  (guards all mutable fields) │
│ ─────────────────────────────────────────────────────── │
│ Behavior:                                                │
│   NewLocker(compartments, ...options) → Locker           │
│   DepositPackage(size) → (code, error)                   │
│   Pickup(code) → error                                   │
│   OpenExpiredCompartments() → []Compartment              │
│   RemoveExpiredPackage(code) → error                     │
│   MarkOutOfService(id) → error                           │
│   MarkInService(id) → error                              │
│   - extension: two-phase deposit -                       │
│   ReserveCompartment(size) → (reservationID, error)      │
│   ConfirmDeposit(reservationID) → (code, error)          │
│   CancelReservation(reservationID) → error               │
│   ExpireReservations()                                   │
└──────────────────────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────┐
│ Compartment                                              │
│ ─────────────────────────────────────────────────────── │
│ State:                                                   │
│   id     → string                                        │
│   size   → Size  (fixed at construction)                 │
│   status → CompartmentStatus  {Available|Occupied|       │
│                                OutOfService}             │
│ ─────────────────────────────────────────────────────── │
│ Behavior:                                                │
│   IsAvailable() → bool                                   │
│   IsOccupied() → bool                                    │
│   ID() → string                                          │
│   Size() → Size                                          │
│   Status() → CompartmentStatus                           │
│   MarkOccupied()                                         │
│   MarkFree()         ← refuses if OutOfService           │
│   MarkOutOfService()                                     │
│   MarkInService()                                        │
│   Open()             ← simulates physical unlock         │
└──────────────────────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────┐
│ AccessToken                                              │
│ ─────────────────────────────────────────────────────── │
│ State:                                                   │
│   code        → string  (6-digit, generated by crypto)  │
│   expiresAt   → time    (issued + 7 days)                │
│   compartment → Compartment                              │
│ ─────────────────────────────────────────────────────── │
│ Behavior:                                                │
│   IsExpired() → bool   ← uses injectable clock           │
│   Code() → string                                        │
│   Compartment() → Compartment                            │
│   ExpiresAt() → time   ← for displaying expiry to callers│
└──────────────────────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────┐
│ Reservation  (two-phase extension)                       │
│ ─────────────────────────────────────────────────────── │
│ State:                                                   │
│   id          → string                                   │
│   compartment → Compartment                              │
│   expiresAt   → time    (issued + 2 minutes)             │
│ ─────────────────────────────────────────────────────── │
│ Behavior:                                                │
│   IsExpired() → bool                                     │
│   ID() → string                                          │
│   Compartment() → Compartment                            │
└──────────────────────────────────────────────────────────┘
```

**Say for CompartmentStatus enum:**
"I'm using a 3-state enum instead of two booleans (`occupied bool`, `outOfService bool`).
Two booleans allow 4 combinations, one of which - `outOfService=true, occupied=false` →
`MarkFree()` accidentally clears the out-of-service flag - is a silent bug waiting to
happen. The enum makes that combination unrepresentable."

**Say for AccessToken:** "AccessToken is its own class because expiry is its own lifecycle.
If I put `expiresAt` on Compartment, Compartment would need to know about expiry timing -
that's a second reason to change. Separate class, separate responsibility."

---

## Step 5 - Pseudocode (~10 min)

Implement 3 key methods. Write in plain pseudocode - no types, no imports.
Happy path first, then edge cases.

### Locker.DepositPackage

```
DepositPackage(size):
    compartment = getAvailableCompartment(size)
    if compartment == nil:
        return "", error(ErrNoCompartmentAvailable)

    // Generate token BEFORE marking compartment occupied.
    // If generation fails, nothing has changed - no rollback needed.
    token, err = generateAccessToken(compartment)
    if err != nil:
        return "", err

    compartment.Open()
    compartment.MarkOccupied()
    accessTokenMapping[token.code] = token
    return token.code, nil

getAvailableCompartment(size):
    if not allowSizeFallback:
        return findAvailableOfSize(size)
    // fallback: walk [Small, Medium, Large] starting at requested size
    // guarantees we only go BIGGER, never smaller
    for each s in sizeOrder starting at size:
        if c = findAvailableOfSize(s): return c
    return nil
```

**Edge cases to say out loud:**
- No compartment of that size available → ErrNoCompartmentAvailable, nothing changed.
- Code generation fails → compartment still Available (token generated before state change).

---

### Locker.Pickup

```
Pickup(code):
    if code == "":
        return ErrInvalidAccessToken

    token = accessTokenMapping[code]
    if token not found:
        return ErrInvalidAccessToken

    if token.IsExpired():
        // Leave token in map and compartment Occupied.
        // Package is still physically there - staff must clear it.
        return ErrAccessTokenExpired

    compartment = token.Compartment()
    compartment.Open()
    clearDeposit(token)         // frees compartment + removes token from map
    return nil

clearDeposit(token):
    token.Compartment().MarkFree()
    delete accessTokenMapping[token.code]
    // Single function: Pickup and RemoveExpiredPackage both call this.
    // If a third step ever needs adding (audit log), one place to change.
```

**Edge cases to say out loud:**
- Wrong code → ErrInvalidAccessToken (same error as already-used code - intentional).
- Expired code → ErrAccessTokenExpired; compartment stays Occupied until staff acts.
- Replay attack (re-use a valid code after pickup) → token deleted by clearDeposit, looks like wrong code.

---

### Compartment.MarkFree

```
MarkFree():
    if status == OutOfService:
        return          // out-of-service stays out of service
                        // only MarkInService() (a staff decision) can undo this
    status = Available
```

**Say:** "This is the Information Expert principle - Compartment owns its own status,
so the transition rule lives here, not in Locker. If Locker just did `c.status = Available`
directly, every future caller would have to remember to check OutOfService themselves."

---

## Step 6 - Verification Trace (~3 min)

Setup: Locker with one Medium compartment M1. No size fallback.

```
Step 1: DepositPackage(Medium)
  getAvailableCompartment(Medium) → M1 (Available)
  generateAccessToken → code = "482913", expires = now + 7d
  M1.Open(). M1.MarkOccupied() → M1.status = Occupied
  accessTokenMapping["482913"] = token
  → returns "482913"  ✓ Req 2 (deposit finds compartment), Req 4 (returns code)

Step 2: DepositPackage(Medium) again (before pickup)
  getAvailableCompartment(Medium) → nil (M1 is Occupied)
  → ErrNoCompartmentAvailable  ✓ Req 3

Step 3: Pickup("000000")  (wrong code)
  accessTokenMapping["000000"] not found
  → ErrInvalidAccessToken  ✓ Req 6

Step 4: Pickup("482913")  (correct code)
  token found, not expired
  M1.Open(). clearDeposit → M1.status = Available, token deleted
  → nil  ✓ Req 5

Step 5: Pickup("482913") again  (replay after pickup)
  token was deleted in Step 4 → not found
  → ErrInvalidAccessToken  ✓ Req 6 (already-used case)

Step 6: DepositPackage(Medium) → "NEWCODE"
  generateAccessToken → code = "NEWCODE", expires = now + 7d
  M1.Open(). M1.MarkOccupied(). accessTokenMapping["NEWCODE"] = token
  (advance clock past 7 days - to now + 7d + 1s)
  Pickup("NEWCODE"):
    token found. token.IsExpired() = true (expiresAt is 7d after deposit, now it's past)
    compartment stays Occupied, token stays in map
    → ErrAccessTokenExpired  ✓ Req 7

Step 7: OpenExpiredCompartments() - staff
  finds "NEWCODE" token is expired → M1.Open()
  → returns [M1]  ✓ Req 8

Step 8: RemoveExpiredPackage("NEWCODE") - staff
  token is expired → clearDeposit → M1.status = Available, token deleted
  → M1 is free again  ✓ Req 8
```

**Check:** "Every requirement maps to a step in the trace. Expired token leaves
compartment Occupied until staff explicitly clears it - the system doesn't auto-free
on expiry, which is the right behavior (the package is still physically there)."

---

## Step 7 - Extensibility (~5 min)

| Follow-up | What changes | What stays the same |
|---|---|---|
| Package can use a larger compartment if exact size is full | `WithSizeFallback()` option on `NewLocker`. `getAvailableCompartment` walks `sizeOrder` starting at requested size. | No other class. `DepositPackage` unchanged. |
| Compartment hardware breaks | Add `MarkOutOfService(id)` / `MarkInService(id)` to `Locker`. `CompartmentStatus` already has `OutOfService` state. | `getAvailableCompartment` already only calls `IsAvailable()` - zero change needed. |
| Guarantee package was placed before issuing a code | Add two-phase flow: `ReserveCompartment(size)` → marks Occupied first, then generates reservationID (note: opposite order from DepositPackage - rollback via `MarkFree()` if ID generation fails). `ConfirmDeposit(reservationID)` → generates and returns access code. `CancelReservation` and `ExpireReservations` release stale holds. | Single-phase `DepositPackage` unchanged - it's still the default. |
| Make expiry testable without sleeping for 7 days | Route all `time.Now()` calls through an injectable `timeNow()` variable. Tests substitute a fake clock. `AccessToken.IsExpired()` and `Reservation.IsExpired()` both use it. | No behavioral change to production code. |
| Add an audit trail for every deposit / pickup | Add logging step inside `clearDeposit()`. | Both `Pickup` and `RemoveExpiredPackage` call `clearDeposit` - one place to change. |

---

## Step 8 - Interviewer Follow-up Questions

| Follow-up | Expected discussion |
|---|---|
| What if no compartment of that size is available? | Size fallback: `WithSizeFallback()` option. `getAvailableCompartment` walks `sizeOrder` upward from requested size - never downward. |
| What if the driver never confirms the deposit arrived? | Two-phase: `ReserveCompartment(size)` holds the compartment, `ConfirmDeposit(reservationID)` issues the code. `ExpireReservations()` sweeps stale holds after a short TTL (e.g., 2 min). |
| How would you scale to multiple locker stations? | Each station is an independent `Locker`. Cross-station queries (find any free locker near the customer) need a shared store - Redis/DB; not in scope for in-process design. |
| What if access codes need to be longer for security? | Increase the digit count in `generateCode`. Note: 6 digits is only 10⁶ combinations - trivially enumerable without rate limiting and lockout policies. |
| How do you add an audit trail for every pickup/expiry? | Add a logging call inside `clearDeposit()`. Both `Pickup` and `RemoveExpiredPackage` call it - one place to change. |
| What if a compartment breaks mid-deposit? | `MarkOutOfService(id)` sets status to `OutOfService`. `MarkFree()` has a guard: it refuses to transition out of `OutOfService` - only `MarkInService()` (a staff decision) can undo that. |
| How do you find all expired packages efficiently? | Current: linear scan in `OpenExpiredCompartments`. Extension: a min-heap of `(expiresAt, compartmentID)` pairs - O(log N) insert, O(1) peek for the soonest expiry. |
| What if multiple drivers hit the same compartment simultaneously? | `Locker.mu` (a `sync.Mutex`) serializes all public operations. `getAvailableCompartment + MarkOccupied` are under the same lock - no two goroutines can claim the same compartment. |

---

## Step 9 - The Most Important Extension: Concurrency

The design already includes a `sync.Mutex` on `Locker` guarding every public method.

```
type Locker struct {
    mu                 sync.Mutex          // guards all mutable fields below
    compartments       []Compartment
    compartmentByID    map[string]*Compartment
    accessTokenMapping map[string]*AccessToken
    reservationMapping map[string]*Reservation
    allowSizeFallback  bool
}
```

- **Every method that touches mutable state:** `mu.Lock()` / `defer mu.Unlock()`. (`Pickup` does one pre-lock check on the immutable `tokenCode` parameter before acquiring the lock - no race condition since the parameter is local.)
- **Critical invariant:** `getAvailableCompartment` and `MarkOccupied` execute under the same lock. No two goroutines can both observe the same compartment as Available and both proceed.
- **Why a single mutex is sufficient here:** compartments are few (dozens per station) and operations are short. A per-compartment mutex would allow parallelism across different compartments but adds complexity - not worth it at this scale.
- **If throughput becomes a concern:** add a `sync.RWMutex` and use `RLock` for `OpenExpiredCompartments` (read-only scan); keep `Lock` for deposits and pickups.

---

## Whiteboard Summary (what's on the board when time is called)

```
  REQUIREMENTS          ENTITIES + RELATIONSHIPS       CLASS OUTLINES
  ─────────────         ──────────────────────────     ─────────────────
  1-8 bullet list       Box diagram: Locker →          State + Behavior per class
  Out-of-scope list     Compartment, AccessToken,       "Package is NOT a class"
                        Reservation                     called out explicitly

  PSEUDOCODE                VERIFICATION TRACE
  ─────────────             ──────────────────
  DepositPackage            8-step trace covering
  Pickup + clearDeposit     all 8 requirements
  MarkFree (invariant)      Expired token scenario
```

---

## Phrases to have ready

| Moment | What to say |
|---|---|
| Before drawing entities | "Let me scan the requirements for meaningful nouns and filter - not everything becomes a class." |
| Deciding against a Package class | "Package has no behavior and no state we ever query. Everything interesting about it is already owned by Compartment and AccessToken. I'll leave it out." |
| Introducing AccessToken as a class | "Expiry is its own lifecycle - not Compartment's. If I put expiresAt on Compartment, Compartment gets two reasons to change. Separate class." |
| Explaining CompartmentStatus enum | "Two booleans give four combinations; one of them is a silent bug. The 3-state enum makes that combination impossible to represent." |
| Token generation order in DepositPackage | "I generate the token before changing compartment state. If generation fails, nothing has changed - no cleanup needed. The alternative (mark occupied first) requires rollback code." |
| Explaining clearDeposit | "Both Pickup and RemoveExpiredPackage need to free the compartment and delete the token. I extract that into one private method so the two callers can never drift out of sync." |
| Expired token behavior | "An expired token leaves the compartment Occupied and the token in the map. The package is still physically there - the system shouldn't auto-free it. Staff has to confirm removal." |
| Why crypto/rand for the access code | "An access code guards a physical package. If I use math/rand it's predictable - an attacker who knows the seed can enumerate codes. crypto/rand is cryptographically unpredictable, so predicting the code without brute force is infeasible. In production you'd pair this with rate limiting and lockout policies - a 6-digit numeric space is only 10^6 combinations and can be enumerated without additional controls." |
| Naming error types | "I use sentinel errors - package-level named variables - not strings. Callers use errors.Is() to branch on them. ErrInvalidAccessToken covers both 'wrong code' and 'already-used code' because both cases give the same user message: try again or contact support." |
| Staff ID lookup performance | "Locker also builds a compartmentByID map at construction time. MarkOutOfService and MarkInService are staff operations that target a compartment by ID - with just the slice, that's O(n) every call. The secondary map makes it O(1)." |
| When time runs out | "I haven't implemented the two-phase deposit or the size-fallback allocation. Both are additive extensions - they don't touch DepositPackage or Pickup. Given more time I'd walk through ReserveCompartment → ConfirmDeposit and show how ExpireReservations sweeps stale holds." |

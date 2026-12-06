# Splitwise LLD

## Understanding the Problem

> Design a simplified version of Splitwise that allows users to track shared expenses across groups. Users can add expenses with different split strategies, check who owes whom, settle debts, and simplify the minimum number of payments needed to clear all balances.

The core design challenge is separating three concerns that beginners often collapse into one: recording what happened (the Expense), computing each participant's share (SplitStrategy), and tracking the evolving financial state (balances). The wrong instinct is to build one giant `Expense` class that knows about equal splits, exact splits, percentages, and balances all at once. When a new split type is requested, that class has a reason to change. When the settlement logic changes, it has a reason to change. When the balance display changes, it has a reason to change. Good design finds a boundary that isolates each reason.

---

## Requirements

### Clarifying Questions

The goal is to surface ambiguity early and get to a concrete spec. This mirrors the same process we use when clarifying requirements on a real project.

A reliable way to structure your questions is to cover four areas: what the core actions are, how errors should be handled, what the boundaries of the system are, and whether we need to plan for future extensions.

Here is how a conversation between you and the interviewer might go:

> **You:** "What are the core actions a user can take?"
> **Interviewer:** "They can add expenses to a group, see what they owe or are owed, and record a settlement when they pay someone back."

This confirms the three main operations: `AddExpense`, `GetBalance`, and `Settle`. The interesting follow-up is how splits are determined.

> **You:** "What split types do we need to support?"
> **Interviewer:** "At minimum: equal splits, exact amounts per person, and percentage-based splits."

Three distinct split types with different input shapes signal a Strategy pattern. The key insight is that the split type is a decision the caller makes at expense creation time, not something the system infers.

> **You:** "When someone settles, do we track that as its own record, or just adjust the balance?"
> **Interviewer:** "Just adjust the balance. No need to persist settlement history."

This simplifies the model: Settle is a balance mutation, not a new entity. If history were required, we would need a Settlement entity similar to Expense.

> **You:** "What happens if a user tries to settle more than they owe?"
> **Interviewer:** "Return an error. We should not let the balance go negative."

Errors are validation failures. The system should reject the operation before touching state so balances cannot become corrupted.

> **You:** "Is there a feature to minimize the number of payments needed to settle a group?"
> **Interviewer:** "Yes, that is the SimplifyDebts feature. You do not need to persist the result, just compute it on demand."

SimplifyDebts is a read-only computation over existing balances. It does not modify state, which means it can be retried safely.

> **You:** "Should users be able to participate in multiple groups, and should balances be tracked per-group or globally?"
> **Interviewer:** "Users can be in multiple groups, but balances should be tracked globally. If Alice and Bob share expenses in two separate groups, there is one balance between them."

This is the key scope decision. It means the balance map belongs to the top-level orchestrator, not to the Group. Groups are organizational units for expenses, not financial boundaries.

```
FINAL REQUIREMENTS

Requirements:
1. Add users with a name and email.
2. Create groups with a named set of members.
3. Add expenses to a group with: a payer, an amount, a split strategy, and participants.
4. Support three split strategies: equal (divide evenly), exact (fixed amounts), percentage (percent of total).
5. Track balances globally: balances[creditor][debtor] = amount debtor owes creditor.
6. GetBalance(userID) returns a map of counterparty to net amount (positive = owed to user, negative = user owes).
7. Settle(fromID, toID, amount) reduces the gross debt; reject if amount exceeds what fromID owes toID.
8. SimplifyDebts(groupID) returns the minimum set of payments to clear all net balances within the group.

Out of scope:
- Persistence or storage
- Authentication
- Currency conversion
- Settlement history
- Notifications
- Multiple currencies
```

---

## Core Entities and Relationships

Start by asking yourself: what are the main "things" in this problem? Look for nouns in your requirements and think about what responsibilities each one should have.

> A common mistake is building one giant `Expense` struct that holds the payer, the amount, the split type, and the balance logic all together. That struct then has three independent reasons to change: new split types, new balance rules, and new expense fields. Splitting the concern into Expense (record), SplitStrategy (computation), and Splitwise (state) means each changes for exactly one reason.

Applying the filter test to every noun from the requirements:

- Does it own changing state or enforce rules? Class.
- Is it just data attached to something else? Field on that class.

| Noun | Decision | Reason |
|------|----------|--------|
| User | Class | Owns identity state (ID, name, email) referenced by expenses and balances |
| Group | Class | Owns membership and expense list; both can change independently of other groups |
| Expense | Class | Immutable record of a transaction; payer and splits are set at creation and never change |
| Split | Field on Expense | Pure data: UserID and Amount attached to one Expense; no independent behavior |
| Balance | Field on Splitwise | A derived financial state that updates on every expense and settlement |
| Settlement | Value object | Output of SimplifyDebts; computed on demand, not stored |
| SplitStrategy | Interface | The extensibility point: behavior that varies independently of everything else |

| Entity | Responsibility |
|--------|---------------|
| `User` | Holds identity data for a person; does not know about expenses, groups, or balances. |
| `Group` | Owns the list of members and expenses for one shared context; does not compute balances. |
| `Expense` | Immutable record of one transaction: who paid, how much, and each participant's share; does not update balances. |
| `ExpenseService` | Creates an Expense by calling a SplitStrategy; does not know about groups or balances. |
| `SplitStrategy` | Computes per-user split amounts from a total and optional shares parameter; does not know who the payer is. |
| `Splitwise` | Top-level orchestrator: manages users, groups, the global balance map, and all operations; does not know how splits are calculated. |

```
Splitwise
  |-- users map[id]*User
  |-- groups map[id]*Group
  |-- balances map[creditorID]map[debtorID]float64
  |-- service *ExpenseService
         |-- SplitStrategy (interface)
                |-- EqualSplitStrategy
                |-- ExactSplitStrategy
                |-- PercentSplitStrategy

Group
  |-- Members map[id]*User
  |-- Expenses []*Expense
         |-- Splits []*Split
```

The dependency on `SplitStrategy` is the interface boundary. `ExpenseService` depends on the interface, not any concrete type, so new split types are added without modifying `ExpenseService` or `Splitwise`.

---

## Class Design

I recommend starting with a top-down approach. Begin by designing the orchestrator first since it is the primary entry point. Once we have defined its interface, work your way down to the supporting classes. This keeps us focused on the public API instead of getting lost in implementation details.

For each entity, we will derive both the state and the behavior (methods) directly from the final set of requirements.

### Splitwise (Orchestrator)

`Splitwise` is the entry point for every operation. You can derive almost everything about `Splitwise` directly from the final set of requirements. During the interview, revisit the requirements and ask: "What does `Splitwise` need to remember to enforce this?"

**State derivation:**

| Requirement | What `Splitwise` must track |
|-------------|-----------------------------|
| Add users, look them up by ID | `users map[string]*User` |
| Create groups, validate members | `groups map[string]*Group` |
| Track who owes whom globally | `balances map[string]map[string]float64` |
| Delegate expense creation | `service *ExpenseService` |
| Generate unique IDs | `nextID int` |

> **Bad Solution: Balance on User**
> ```go
> type User struct {
>     ID       string
>     Balances map[string]float64 // who owes this user
> }
> ```
> This spreads balance state across every User. When Alice pays an expense, you update Bob's User and Charlie's User. If you need to look up how much Alice is owed in total, you scan every other User's map. Worse, two callers can mutate different User objects concurrently with no central authority.

> **Great Solution: Centralized Balance Map on Splitwise**
> ```go
> type Splitwise struct {
>     balances map[string]map[string]float64 // balances[creditor][debtor] = amount
> }
> ```
> One map, one source of truth. All reads and writes go through `Splitwise`. The invariant `balances[A][B] = x` means B owes A exactly x dollars, is enforced in one place. `updateBalance` is a private method that also cleans up zero entries.

**Method derivation:**

| Need from requirements | Method on `Splitwise` |
|------------------------|-----------------------|
| Register a person | `AddUser(name, email string) *User` |
| Create a shared expense group | `CreateGroup(name string, memberIDs []string) (*Group, error)` |
| Record a shared expense | `AddExpense(groupID, payerID, description string, amount float64, strategy SplitStrategy, participants []string, shares []float64) error` |
| Query net amounts owed | `GetBalance(userID string) (map[string]float64, error)` |
| Record a repayment | `Settle(fromID, toID string, amount float64) error` |
| Minimize group payments | `SimplifyDebts(groupID string) ([]Settlement, error)` |
| Internal: adjust one balance entry | `updateBalance(creditorID, debtorID string, delta float64)` |

> `balances` is unexported so external callers cannot corrupt the invariant. The only way to change a balance is through `AddExpense`, `Settle`, or `updateBalance`. An interviewer notices when you protect your state machine's invariants behind a private API.

```SPLITWISE
+ Splitwise
  - users    map[string]*User          // unexported: identity registry
  - groups   map[string]*Group         // unexported: group registry
  - balances map[string]map[string]float64  // unexported: single source of financial truth
  - service  *ExpenseService           // unexported: callers never use service directly
  - nextID   int                       // unexported: ID generation is an implementation detail

  + NewSplitwise() *Splitwise
  + AddUser(name, email string) *User
  + CreateGroup(name string, memberIDs []string) (*Group, error)
  + AddExpense(groupID, payerID, description string, amount float64,
               strategy SplitStrategy, participants []string, shares []float64) error
  + GetBalance(userID string) (map[string]float64, error)
  + Settle(fromID, toID string, amount float64) error
  + SimplifyDebts(groupID string) ([]Settlement, error)
  - updateBalance(creditorID, debtorID string, delta float64)
```

---

### ExpenseService

`ExpenseService` creates expense records. It is the layer that sits between the orchestrator and the strategy. You can derive almost everything about `ExpenseService` from one requirement: "Create an expense using a split strategy."

**State derivation:**

| Requirement | What `ExpenseService` must track |
|-------------|----------------------------------|
| Stateless delegation | No fields: all inputs arrive as parameters |

**Method derivation:**

| Need from requirements | Method on `ExpenseService` |
|------------------------|---------------------------|
| Validate inputs and produce an Expense | `CreateExpense(id, description, payerID string, amount float64, strategy SplitStrategy, participants []string, shares []float64) (*Expense, error)` |

> Why not put this method directly on `Splitwise`? `Splitwise` already has three independent reasons to change: user/group management, balance tracking, and expense creation. If split validation rules change (for example, adding a maximum expense amount), only `ExpenseService` should need to be touched.

```EXPENSESERVICE
+ ExpenseService
  (no state fields)

  + NewExpenseService() *ExpenseService
  + CreateExpense(id, description, payerID string, amount float64,
                  strategy SplitStrategy, participants []string,
                  shares []float64) (*Expense, error)
```

---

### SplitStrategy (Interface)

`SplitStrategy` is the Strategy pattern extensibility point. You can derive the need for an interface directly from the requirement: "support equal, exact, and percentage splits."

**Bad Solution: Type enum with a switch**
```go
type SplitType int
const (Equal SplitType = iota; Exact; Percent)

func calculateSplits(splitType SplitType, amount float64, ...) []*Split {
    switch splitType {
    case Equal: ...
    case Exact: ...
    case Percent: ...
    }
}
```
Every new split type requires modifying this function. The function has as many reasons to change as there are split types. This violates the Open-Closed Principle.

**Great Solution: Interface**
```go
type SplitStrategy interface {
    Calculate(amount float64, participants []string, shares []float64) ([]*Split, error)
}
```
Adding a new split type (tiered, weighted) is adding a new struct that implements this interface. `ExpenseService` and `Splitwise` do not change. The Open-Closed Principle is satisfied.

| Implementation | Behavior |
|----------------|----------|
| `EqualSplitStrategy` | Divides `amount / len(participants)` evenly; `shares` ignored |
| `ExactSplitStrategy` | Uses `shares` as exact amounts; validates sum equals `amount` within 0.01 |
| `PercentSplitStrategy` | Uses `shares` as percentages; validates sum equals 100.0 within 0.01 |
| Future: `WeightedSplitStrategy` | Could divide by weight ratios; no existing code changes |

```SPLITSTRATEGY
interface SplitStrategy
  + Calculate(amount float64, participants []string, shares []float64) ([]*Split, error)

struct EqualSplitStrategy{}   // shares parameter ignored
struct ExactSplitStrategy{}   // shares are dollar amounts, must sum to total
struct PercentSplitStrategy{} // shares are percentages, must sum to 100
```

---

### Models

`User`, `Group`, `Expense`, `Split`, and `Settlement` are data containers. They own no business logic.

**State derivation for Expense:**

| Requirement | What `Expense` must track |
|-------------|--------------------------|
| Who paid | `PayerID string` |
| How much | `Amount float64` |
| Each participant's share | `Splits []*Split` |
| Human description | `Description string` |
| Unique reference | `ID string` |

> `Expense` is intentionally immutable after creation. The payer and splits are set once and never modified. This makes it safe to append to a group's history without defensive copying.

---

### Final Class Design

```FINAL CLASS DESIGN
Splitwise          // orchestrates users, groups, balances
  ExpenseService   // creates Expense records, delegates split math
    SplitStrategy  // interface: computes per-user shares
      EqualSplitStrategy
      ExactSplitStrategy
      PercentSplitStrategy
  User             // identity data only
  Group            // membership + expense list
    Expense        // immutable transaction record
      Split        // value object: one participant's share
  Settlement       // value object: output of SimplifyDebts
```

`Splitwise` stays focused on identity and financial state. `ExpenseService` stays focused on expense creation and input validation. `SplitStrategy` stays focused on the math of one split type.

---

## Implementation

With the core classes defined, the next step is walking through how each method actually behaves. For each method, follow a consistent pattern:
1. Define the core logic -- the happy path that fulfills the requirement.
2. Consider edge cases -- what can go wrong? Invalid inputs, illegal states, boundary conditions.

For `Splitwise`, the core method is `AddExpense`. It encapsulates the transition from "expense recorded" to "balances updated."

---

### AddExpense

**Core logic:**
1. Validate `groupID` exists in `sw.groups`.
2. Validate `payerID` exists in `sw.users`.
3. Generate a unique ID and call `sw.service.CreateExpense(...)` with the strategy.
4. Append the returned `Expense` to `group.Expenses`.
5. For each `Split` in the expense: if `split.UserID == payerID`, skip it (the payer does not owe themselves). Otherwise call `sw.updateBalance(payerID, split.UserID, split.Amount)`.

**Edge cases (reject before touching state):**
- Group not found: return error before any state mutation.
- Payer not found: return error before any state mutation.
- Strategy validation fails (mismatched counts, bad percentages): `CreateExpense` returns an error; group is not modified.
- Amount is zero or negative: `CreateExpense` returns an error.

> We call `CreateExpense` before appending to `group.Expenses`. If the strategy rejects the input, the expense is never recorded and the balances are never touched. This is the "find before remove" principle: validate the full operation before committing any part of it.

```ADD EXPENSE
func AddExpense(groupID, payerID, description, amount, strategy, participants, shares):
    group = sw.groups[groupID]           // validate group exists
    if not found: return error

    _ = sw.users[payerID]               // validate payer exists
    if not found: return error

    expense = sw.service.CreateExpense(id, description, payerID, amount, strategy, participants, shares)
    if error: return error              // strategy rejected: nothing has changed yet

    group.Expenses = append(group.Expenses, expense)

    for each split in expense.Splits:
        if split.UserID == payerID:
            continue                    // payer's own share is not a debt
        sw.updateBalance(payerID, split.UserID, split.Amount)

    return nil
```

**Alternative discussion:**
- We could validate payer membership in the group before creating the expense. We chose not to because Splitwise tracks balances globally, so a payer does not need to be a group member. If the interviewer requires group-membership validation, adding it is one `if` statement in one place.
- We could store a copy of the strategy type on the Expense for audit purposes. We chose not to because the plan marks audit history out of scope.

---

### GetBalance

**Core logic:**
1. Validate `userID` exists.
2. For every `debtorID` in `sw.balances[userID]`: add `+amount` to `result[debtorID]` (others owe this user).
3. For every `creditorID` in `sw.balances` (excluding `userID`): if `sw.balances[creditorID][userID]` exists, subtract that amount from `result[creditorID]` (this user owes them).
4. Return the result map.

**Edge cases:**
- User not found: return error.
- User has no entries in `sw.balances`: return an empty map, not an error.

> The result is a net map, not a gross map. A single balance entry like `result[bob] = 10` already accounts for both the gross amount Alice owes Bob and the gross amount Bob owes Alice. The interviewer may ask why we do not just expose `sw.balances[userID]` directly: because that is the gross one-directional view, which a UI displaying "Alice owes Bob $10 net" cannot use without a second lookup.

```GET BALANCE
func GetBalance(userID):
    if userID not in sw.users: return error

    result = {}

    for debtorID, amount in sw.balances[userID]:    // what others owe this user
        result[debtorID] += amount

    for creditorID, debtors in sw.balances:         // what this user owes others
        if creditorID == userID: continue
        if debtors[userID] exists:
            result[creditorID] -= debtors[userID]

    return result
```

---

### SimplifyDebts

For `Splitwise`, `SimplifyDebts` is the most algorithmic method. It encapsulates the min-cash-flow problem: given a set of pairwise debts, find the minimum number of transactions to clear all of them.

**Core logic:**
1. Validate `groupID` exists.
2. For each member of the group, compute their net balance: sum all amounts they are owed by other group members, minus all amounts they owe other group members.
3. Collect all non-zero net balances into a slice of `{id, netAmount}` entries.
4. Repeat until the slice has at most one entry:
   a. Sort ascending by net amount (most negative = biggest debtor at index 0, most positive = biggest creditor at last index).
   b. Let `pay = min(abs(debtor.net), creditor.net)`.
   c. Add `Settlement{from: debtor.id, to: creditor.id, amount: pay}` to the result.
   d. Adjust both entries by `pay`. Remove entries that reach zero.
5. Return the settlements.

**Edge cases:**
- Group not found: return error.
- Group has no expenses: net balances are all zero; the loop does not execute; return empty slice.
- Two members cancel each other out exactly: both reach zero in one step.

> This greedy algorithm does not always produce the globally optimal (minimum number of transactions) result for all possible debt graphs, but it is correct (every debt is settled) and near-optimal in practice. For an interview, naming this trade-off and explaining the optimal approach (a maximum matching problem reducible to max-flow) is a strong senior signal.

```SIMPLIFY DEBTS
func SimplifyDebts(groupID):
    group = sw.groups[groupID]
    if not found: return error

    net = {}
    for each memberID in group.Members:
        for debtorID, amount in sw.balances[memberID]:
            if debtorID in group.Members:
                net[memberID] += amount
                net[debtorID] -= amount

    entries = [(id, val) for id, val in net if abs(val) > epsilon]

    settlements = []
    while len(entries) > 1:
        sort entries ascending by val
        debtor  = entries[0]      // most negative
        creditor = entries[-1]    // most positive

        pay = min(abs(debtor.val), creditor.val)
        settlements.append(Settlement{from: debtor.id, to: creditor.id, amount: pay})

        entries[0].val  += pay
        entries[-1].val -= pay
        entries = [e for e in entries if abs(e.val) > epsilon]

    return settlements
```

**Alternative discussion:**
- The greedy approach settles debts in O(n log n) per iteration and O(n^2) overall. It is easy to explain on a whiteboard and always terminates correctly.
- The optimal algorithm (minimum transactions) is equivalent to max-flow and is significantly more complex to implement. For a 45-minute interview, naming it is enough.

---

## Verification

Let us trace through the demo scenario to verify the state transitions work correctly.

```SPLITWISE TRACE
Initial state:
  users:    Alice(1), Bob(2), Charlie(3)
  group:    Weekend Trip with [1, 2, 3]
  balances: (empty)

Expense 1: Bob pays $90 for dinner, equal split [Alice=$30, Bob=$30, Charlie=$30]
  Bob's own share skipped.
  updateBalance(bob, alice, +30) -> balances[2][1] = 30
  updateBalance(bob, charlie, +30) -> balances[2][3] = 30
  balances: { 2: {1:30, 3:30} }

Expense 2: Alice pays $50 for hotel, exact split [Bob=$20, Charlie=$30]
  updateBalance(alice, bob, +20)   -> balances[1][2] = 20
  updateBalance(alice, charlie, +30) -> balances[1][3] = 30
  balances: { 2:{1:30, 3:30}, 1:{2:20, 3:30} }

Expense 3: Charlie pays $100 for activities, percent split [Alice=40%=$40, Bob=60%=$60]
  updateBalance(charlie, alice, +40) -> balances[3][1] = 40
  updateBalance(charlie, bob,   +60) -> balances[3][2] = 60
  balances: { 2:{1:30, 3:30}, 1:{2:20, 3:30}, 3:{1:40, 2:60} }

GetBalance(alice):
  alice is owed by: balances[1] = {2:20, 3:30} -> result[bob]+=20, result[charlie]+=30
  alice owes: balances[2][1]=30 -> result[bob]-=30; balances[3][1]=40 -> result[charlie]-=40
  result = {bob: -10, charlie: -10}  -> Alice owes Bob $10, Alice owes Charlie $10

Settle(alice, bob, $10):
  owed = balances[bob][alice] = balances[2][1] = 30
  30 >= 10 -> valid
  updateBalance(bob, alice, -10) -> balances[2][1] = 20
  balances: { 2:{1:20, 3:30}, 1:{2:20, 3:30}, 3:{1:40, 2:60} }

GetBalance(alice) after settle:
  balances[1] = {2:20, 3:30} -> result[bob]+=20, result[charlie]+=30
  balances[2][1]=20 -> result[bob]-=20 -> result[bob]=0
  balances[3][1]=40 -> result[charlie]-=40 -> result[charlie]=-10
  result = {charlie: -10} -> Alice owes Charlie $10, Bob balance cleared

SimplifyDebts (after settle):
  net[alice]   = (owed by bob 20 + owed by charlie 30) - (owes bob 20 + owes charlie 40) = -10
  net[bob]     = (owed by alice 20 + owed by charlie 30) - (owes alice 20 + owes charlie 60) = -30
  net[charlie] = (owed by alice 40 + owed by bob 60) - (owes alice 30 + owes bob 30) = +40
  entries: [bob=-30, alice=-10, charlie=+40]
  Iteration 1: pay = min(30,40)=30 -> Bob pays Charlie $30; bob=0, charlie=10
  Iteration 2: pay = min(10,10)=10 -> Alice pays Charlie $10; alice=0, charlie=0
  Result: [Bob->Charlie $30, Alice->Charlie $10]

Final state:
  balances[2][1]=20, balances[1][2]=20, balances[1][3]=30, balances[3][1]=40, balances[3][2]=60
  (net all users across group: 0)
```

This verifies:
- The payer's own split is correctly skipped in `AddExpense`.
- `GetBalance` returns a net view, not a gross view.
- `Settle` reduces the gross balance and does not create negative entries.
- `SimplifyDebts` reduces three users with complex cross-debts to two transactions.

> It is important to verify, but you do not need to write out all the states like this. Check with your interviewer -- verbally going over some test cases is usually enough.

---

## Extensibility

If time allows, interviewers will sometimes add small twists to test whether your design can evolve cleanly. You typically will not need to fully implement these changes -- just explain how your classes would adapt.

The depth and quantity of extensibility follow-ups correlate with the candidate's target level. Junior candidates often will not get any; mid-level may get one or two; senior candidates may be asked to go into more depth.

### 1. "How would you add a new split type, like splitting by weight?"

Only `WeightedSplitStrategy` changes: add a new struct that implements `SplitStrategy.Calculate`. Interpret `shares` as weights, normalize them to percentages, then multiply by the total. `ExpenseService`, `Splitwise`, `Expense`, and every other split type stay the same. This is the OCP in action: the system is closed for modification and open for extension via the interface.

```go
type WeightedSplitStrategy struct{}

func (s *WeightedSplitStrategy) Calculate(amount float64, participants []string, shares []float64) ([]*Split, error) {
    var total float64
    for _, w := range shares { total += w }
    splits := make([]*Split, len(participants))
    for i, uid := range participants {
        splits[i] = &Split{UserID: uid, Amount: amount * shares[i] / total}
    }
    return splits, nil
}
```

### 2. "How would you add per-group balance tracking instead of global?"

`Splitwise.balances` would change from `map[creditor]map[debtor]float64` to `map[groupID]map[creditor]map[debtor]float64`. `AddExpense` would write to `balances[groupID][payerID][splitUserID]`. `GetBalance` would take an optional `groupID` parameter. `SimplifyDebts` already operates on group members; it would read from the group's sub-map. No other classes change because only `Splitwise` owns the balance map.

### 3. "How would you persist expenses and balances to a database?"

Add a repository interface for each stored entity:
```go
type ExpenseRepository interface {
    Save(e *Expense) error
    FindByGroup(groupID string) ([]*Expense, error)
}
```
`Splitwise` and `ExpenseService` would depend on these interfaces, not a concrete database type. The concrete implementations (Postgres, in-memory) are injected at startup. No business logic changes because the repositories are behind interfaces.

### 4. "How would you add notifications when someone is added to an expense?"

Add an `Observer` interface and register observers on `Splitwise`:
```go
type ExpenseObserver interface {
    OnExpenseAdded(expense *Expense)
}
```
`Splitwise.AddExpense` calls each registered observer after updating balances. The observers (email service, push notification service) implement the interface. `AddExpense` and `SplitStrategy` do not change. This is the Observer pattern and demonstrates OCP without touching the core path.

### 5. "How would you support recurring expenses that auto-split on a schedule?"

Add a `RecurringExpense` entity with a `CronExpression` field and a `TemplateExpense` reference. A scheduler service calls `Splitwise.AddExpense` on the template on the cadence. `Splitwise`, `ExpenseService`, and `SplitStrategy` do not change because recurring creation is a scheduling concern, not a split or balance concern.

---

## What is Expected at Each Level

### Junior

I expect you to model the core entities (User, Group, Expense) and implement the basic `AddExpense` with equal splitting. If you can correctly update a balance map when an expense is recorded and explain why the payer's own share is skipped, you are doing well. The gap at this level is usually conflating the split calculation with the balance update, putting them both inside a single `AddExpense` method without any separation.

### Mid-level

I expect a cleaner separation between the orchestrator and the split logic without needing guidance. The specific signal I am looking for is a `SplitStrategy` interface: you identify that three split types with different input shapes are a strategy problem and define the interface before implementing any concrete type. I also expect correct handling of the `Settle` validation: you check the gross balance before accepting the amount, not the net. A candidate who returns a generic error ("invalid") instead of a specific one ("settle amount 50.00 exceeds debt of 30.00") is missing a detail that matters in production. `SimplifyDebts` at this level can be described verbally without full implementation.

### Senior

Senior candidates should produce a design I would be comfortable reviewing as production code. That means proactively calling out the global-vs-per-group balance trade-off and naming the specific struct field that changes if the requirement changes. It means explaining why `balances` is unexported and what invariant that protects. It means identifying that `SimplifyDebts` is the greedy approximation of the min-cash-flow problem, naming the optimal approach (max-flow), and explaining why the greedy version is a reasonable trade-off for this context. Finally, a senior candidate should proactively explain the Observer extension point for notifications without being asked, since it is the natural evolution of a fintech system.

---

## Class Diagram

```mermaid
classDiagram
    class Splitwise {
        -users map[string]*User
        -groups map[string]*Group
        -balances map[string]map[string]float64
        -service *ExpenseService
        -nextID int
        +NewSplitwise() *Splitwise
        +AddUser(name, email string) *User
        +CreateGroup(name string, memberIDs []string) (*Group, error)
        +AddExpense(groupID, payerID, description string, amount float64, strategy SplitStrategy, participants []string, shares []float64) error
        +GetBalance(userID string) (map[string]float64, error)
        +Settle(fromID, toID string, amount float64) error
        +SimplifyDebts(groupID string) ([]Settlement, error)
        -updateBalance(creditorID, debtorID string, delta float64)
    }

    class ExpenseService {
        +NewExpenseService() *ExpenseService
        +CreateExpense(id, description, payerID string, amount float64, strategy SplitStrategy, participants []string, shares []float64) (*Expense, error)
    }

    class SplitStrategy {
        <<interface>>
        +Calculate(amount float64, participants []string, shares []float64) ([]*Split, error)
    }

    class EqualSplitStrategy {
        +Calculate(amount float64, participants []string, shares []float64) ([]*Split, error)
    }

    class ExactSplitStrategy {
        +Calculate(amount float64, participants []string, shares []float64) ([]*Split, error)
    }

    class PercentSplitStrategy {
        +Calculate(amount float64, participants []string, shares []float64) ([]*Split, error)
    }

    class User {
        +ID string
        +Name string
        +Email string
    }

    class Group {
        +ID string
        +Name string
        +Members map[string]*User
        +Expenses []*Expense
    }

    class Expense {
        +ID string
        +Description string
        +PayerID string
        +Amount float64
        +Splits []*Split
    }

    class Split {
        +UserID string
        +Amount float64
    }

    class Settlement {
        +FromUserID string
        +ToUserID string
        +Amount float64
    }

    Splitwise --> ExpenseService : delegates to
    Splitwise --> Group : manages
    Splitwise --> User : manages
    Splitwise --> SplitStrategy : uses
    ExpenseService --> SplitStrategy : calls Calculate
    SplitStrategy <|.. EqualSplitStrategy
    SplitStrategy <|.. ExactSplitStrategy
    SplitStrategy <|.. PercentSplitStrategy
    Group --> Expense : contains
    Expense --> Split : contains
```

---

## Complete Implementation

### models.go

```go
package main

type User struct {
	ID    string
	Name  string
	Email string
}

type Group struct {
	ID       string
	Name     string
	Members  map[string]*User
	Expenses []*Expense
}

type Expense struct {
	ID          string
	Description string
	PayerID     string
	Amount      float64
	Splits      []*Split
}

type Split struct {
	UserID string
	Amount float64
}

type Settlement struct {
	FromUserID string
	ToUserID   string
	Amount     float64
}
```

### split_strategy.go

```go
package main

type SplitStrategy interface {
	Calculate(amount float64, participants []string, shares []float64) ([]*Split, error)
}
```

### equal_split.go

```go
package main

import "errors"

type EqualSplitStrategy struct{}

func NewEqualSplitStrategy() *EqualSplitStrategy { return &EqualSplitStrategy{} }

func (s *EqualSplitStrategy) Calculate(amount float64, participants []string, _ []float64) ([]*Split, error) {
	if len(participants) == 0 {
		return nil, errors.New("equal split requires at least one participant")
	}
	share := amount / float64(len(participants))
	splits := make([]*Split, len(participants))
	for i, uid := range participants {
		splits[i] = &Split{UserID: uid, Amount: share}
	}
	return splits, nil
}
```

### exact_split.go

```go
package main

import (
	"fmt"
	"math"
)

type ExactSplitStrategy struct{}

func NewExactSplitStrategy() *ExactSplitStrategy { return &ExactSplitStrategy{} }

func (s *ExactSplitStrategy) Calculate(amount float64, participants []string, shares []float64) ([]*Split, error) {
	if len(shares) != len(participants) {
		return nil, fmt.Errorf("exact split: got %d shares for %d participants", len(shares), len(participants))
	}
	var sum float64
	for _, sh := range shares {
		sum += sh
	}
	if math.Abs(sum-amount) > 0.01 {
		return nil, fmt.Errorf("exact split: shares sum to %.2f but expense total is %.2f", sum, amount)
	}
	splits := make([]*Split, len(participants))
	for i, uid := range participants {
		splits[i] = &Split{UserID: uid, Amount: shares[i]}
	}
	return splits, nil
}
```

### percent_split.go

```go
package main

import (
	"fmt"
	"math"
)

type PercentSplitStrategy struct{}

func NewPercentSplitStrategy() *PercentSplitStrategy { return &PercentSplitStrategy{} }

func (s *PercentSplitStrategy) Calculate(amount float64, participants []string, shares []float64) ([]*Split, error) {
	if len(shares) != len(participants) {
		return nil, fmt.Errorf("percent split: got %d shares for %d participants", len(shares), len(participants))
	}
	var sum float64
	for _, sh := range shares {
		sum += sh
	}
	if math.Abs(sum-100.0) > 0.01 {
		return nil, fmt.Errorf("percent split: percentages sum to %.2f, must equal 100", sum)
	}
	splits := make([]*Split, len(participants))
	for i, uid := range participants {
		splits[i] = &Split{UserID: uid, Amount: amount * shares[i] / 100.0}
	}
	return splits, nil
}
```

### expense_service.go

```go
package main

import (
	"errors"
	"fmt"
)

type ExpenseService struct{}

func NewExpenseService() *ExpenseService { return &ExpenseService{} }

func (s *ExpenseService) CreateExpense(id, description, payerID string, amount float64, strategy SplitStrategy, participants []string, shares []float64) (*Expense, error) {
	if payerID == "" {
		return nil, errors.New("expense payer cannot be empty")
	}
	if amount <= 0 {
		return nil, fmt.Errorf("expense amount must be positive, got %.2f", amount)
	}
	if len(participants) == 0 {
		return nil, errors.New("expense must have at least one participant")
	}
	if strategy == nil {
		return nil, errors.New("split strategy cannot be nil")
	}
	splits, err := strategy.Calculate(amount, participants, shares)
	if err != nil {
		return nil, fmt.Errorf("split calculation failed: %w", err)
	}
	return &Expense{ID: id, Description: description, PayerID: payerID, Amount: amount, Splits: splits}, nil
}
```

### splitwise.go

```go
package main

import (
	"fmt"
	"math"
	"sort"
)

type Splitwise struct {
	users    map[string]*User
	groups   map[string]*Group
	// balances[creditorID][debtorID] = amount debtor owes creditor (always non-negative)
	balances map[string]map[string]float64
	service  *ExpenseService
	nextID   int
}

func NewSplitwise() *Splitwise {
	return &Splitwise{
		users:    make(map[string]*User),
		groups:   make(map[string]*Group),
		balances: make(map[string]map[string]float64),
		service:  NewExpenseService(),
	}
}

func (sw *Splitwise) genID() string {
	sw.nextID++
	return fmt.Sprintf("%d", sw.nextID)
}

func (sw *Splitwise) AddUser(name, email string) *User {
	u := &User{ID: sw.genID(), Name: name, Email: email}
	sw.users[u.ID] = u
	return u
}

func (sw *Splitwise) CreateGroup(name string, memberIDs []string) (*Group, error) {
	members := make(map[string]*User, len(memberIDs))
	for _, id := range memberIDs {
		u, ok := sw.users[id]
		if !ok {
			return nil, fmt.Errorf("user %q not found", id)
		}
		members[id] = u
	}
	g := &Group{ID: sw.genID(), Name: name, Members: members}
	sw.groups[g.ID] = g
	return g, nil
}

func (sw *Splitwise) AddExpense(groupID, payerID, description string, amount float64, strategy SplitStrategy, participants []string, shares []float64) error {
	g, ok := sw.groups[groupID]
	if !ok {
		return fmt.Errorf("group %q not found", groupID)
	}
	if _, ok := sw.users[payerID]; !ok {
		return fmt.Errorf("payer %q not found", payerID)
	}
	if _, ok := g.Members[payerID]; !ok {
		return fmt.Errorf("payer %q is not a member of group %q", payerID, groupID)
	}
	for _, pid := range participants {
		if _, ok := g.Members[pid]; !ok {
			return fmt.Errorf("participant %q is not a member of group %q", pid, groupID)
		}
	}
	id := sw.genID()
	exp, err := sw.service.CreateExpense(id, description, payerID, amount, strategy, participants, shares)
	if err != nil {
		return err
	}
	g.Expenses = append(g.Expenses, exp)
	for _, split := range exp.Splits {
		if split.UserID == payerID {
			continue
		}
		sw.updateBalance(payerID, split.UserID, split.Amount)
	}
	return nil
}

func (sw *Splitwise) GetBalance(userID string) (map[string]float64, error) {
	if _, ok := sw.users[userID]; !ok {
		return nil, fmt.Errorf("user %q not found", userID)
	}
	result := make(map[string]float64)
	for debtorID, amount := range sw.balances[userID] {
		if amount > 0.001 {
			result[debtorID] += amount
		}
	}
	for creditorID, debtors := range sw.balances {
		if creditorID == userID {
			continue
		}
		if amount, ok := debtors[userID]; ok && amount > 0.001 {
			result[creditorID] -= amount
		}
	}
	return result, nil
}

func (sw *Splitwise) Settle(fromID, toID string, amount float64) error {
	if amount <= 0 {
		return fmt.Errorf("settle amount must be positive, got %.2f", amount)
	}
	if _, ok := sw.users[fromID]; !ok {
		return fmt.Errorf("user %q not found", fromID)
	}
	if _, ok := sw.users[toID]; !ok {
		return fmt.Errorf("user %q not found", toID)
	}
	owed := sw.balances[toID][fromID]
	if owed < 0.001 {
		return fmt.Errorf("%q does not owe %q anything", fromID, toID)
	}
	if amount > owed+0.001 {
		return fmt.Errorf("settle amount %.2f exceeds debt of %.2f from %q to %q", amount, owed, fromID, toID)
	}
	sw.updateBalance(toID, fromID, -amount)
	return nil
}

// SimplifyDebts uses the greedy min-cash-flow algorithm: match largest creditor
// with largest debtor until all net balances reach zero.
func (sw *Splitwise) SimplifyDebts(groupID string) ([]Settlement, error) {
	g, ok := sw.groups[groupID]
	if !ok {
		return nil, fmt.Errorf("group %q not found", groupID)
	}

	net := make(map[string]float64)
	for memberID := range g.Members {
		for debtorID, amount := range sw.balances[memberID] {
			if _, inGroup := g.Members[debtorID]; inGroup {
				net[memberID] += amount
				net[debtorID] -= amount
			}
		}
	}

	type entry struct {
		id  string
		val float64
	}
	var entries []entry
	for id, v := range net {
		if math.Abs(v) > 0.001 {
			entries = append(entries, entry{id, v})
		}
	}

	var settlements []Settlement
	for len(entries) > 1 {
		sort.Slice(entries, func(i, j int) bool { return entries[i].val < entries[j].val })
		debtor := entries[0]
		creditor := entries[len(entries)-1]
		pay := math.Min(math.Abs(debtor.val), creditor.val)
		settlements = append(settlements, Settlement{
			FromUserID: debtor.id,
			ToUserID:   creditor.id,
			Amount:     math.Round(pay*100) / 100,
		})
		entries[0].val += pay
		entries[len(entries)-1].val -= pay
		var remaining []entry
		for _, e := range entries {
			if math.Abs(e.val) > 0.001 {
				remaining = append(remaining, e)
			}
		}
		entries = remaining
	}
	return settlements, nil
}

func (sw *Splitwise) updateBalance(creditorID, debtorID string, delta float64) {
	if sw.balances[creditorID] == nil {
		sw.balances[creditorID] = make(map[string]float64)
	}
	sw.balances[creditorID][debtorID] += delta
	if math.Abs(sw.balances[creditorID][debtorID]) <= 0.001 {
		delete(sw.balances[creditorID], debtorID)
	}
}
```

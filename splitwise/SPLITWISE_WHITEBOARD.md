# Splitwise Whiteboard

This is what you write on the board in a 45-minute LLD interview. No running code. No imports. Pure whiteboard marks.

---

## Step 1 - Requirements (~5 min)

```
REQUIREMENTS

1. Add users (name, email).
2. Create groups with named members.
3. Add expenses to a group: payer, amount, split type, participants.
4. Split types: equal (divide evenly), exact (fixed amounts), percentage (percent of total).
5. GetBalance(user): returns who owes this user and who this user owes (net amounts).
6. Settle(from, to, amount): reduce the gross debt; reject if amount exceeds what from owes to.
7. SimplifyDebts(group): return the minimum set of payments to clear all net balances.

Out of scope:
- Persistence / database
- Authentication
- Settlement history
- Multiple currencies
- Recurring expenses

Say: Two extensibility signals I caught:
  1. "Three split types with different shapes" -> Strategy pattern. New split types should not require changing the orchestrator.
  2. "Balances tracked globally" -> The balance map belongs on the top-level orchestrator, not on each Group.
```

---

## Step 2 - Entities (~3 min)

```
FILTER TEST:
  Does it own changing state or enforce a rule? -> class
  Is it just data attached to something else?  -> field on that class

Nouns from requirements:
  user               -> class (owns identity; referenced by expenses and balances)
  group              -> class (owns member list and expense list)
  expense            -> class (immutable record of one transaction)
  split              -> field on Expense (pure data: UserID + Amount; no independent behavior)
  balance            -> field on Splitwise (derived state; updates on every AddExpense and Settle)
  settlement         -> value object (output of SimplifyDebts; computed on demand, not stored)
  split strategy     -> interface (the behavior that varies; three current types, more may come)
  expense service    -> class (mediates between orchestrator and strategy; has its own reason to change)
```

**Why each design entity exists:**

Rule 1 - Single Responsibility: every class has exactly one reason to change.
Rule 2 - Dependency Inversion (Strategy Pattern signal): when a requirement says "configurable" or "pluggable", define an interface.

```
ExpenseService - Why not put CreateExpense directly on Splitwise?
  Splitwise would then have three independent reasons to change:
    1. User/group identity management changes (new fields, new validation)
    2. Balance tracking logic changes (new settlement rules)
    3. Expense creation / split validation rules change
  Those are independent. If split validation rules change, Splitwise should not need a rewrite.

SplitStrategy - Why not a switch statement inside ExpenseService?
  ExpenseService would then have one reason to change per split type:
    1. Equal split rules change
    2. Exact split rules change
    3. Percentage validation changes
    4. A fourth split type is added
  Those are independent. Each split type has its own class. ExpenseService never changes.
```

---

## Step 3 - Relationships (~3 min)

```
+---------------+        +------------------+
|   Splitwise   |------->|  ExpenseService  |
|  (orchestrat) |        | (expense factory)|
+---------------+        +------------------+
  |   |   |                      |
  |   |   |                      v
  |   |   |             +-----------------+
  |   |   |             |  SplitStrategy  |   <-- interface
  |   |   |             +-----------------+
  |   |   |              /       |        \
  |   |   |    EqualSplit  ExactSplit  PercentSplit
  |   |   |
  |   |   +-----> User (identity data)
  |   |
  |   +---------> Group
  |                 |
  |                 +---> []*Expense
  |                           |
  |                           +---> []*Split  (value object)
  |
  +-------------> balances map[creditor]map[debtor]float64
```

Say: The interface dependency is the arrow from `ExpenseService` to `SplitStrategy`. `ExpenseService` depends on the interface, not any concrete type. Any caller can pass a new strategy without changing `ExpenseService` or `Splitwise`. That is Dependency Inversion.

---

## Step 4 - Class Outlines (~10 min)

```
Convention: + = public (accessible from outside)
            - = private (accessible only within this class)
Why it matters: private fields force callers to use the API (methods). You can change the
internal representation without breaking any caller. Public fields mean any caller can read
or write them directly; changing them breaks callers.
```

```
+----------------------------------+
| Splitwise                        |
+----------------------------------+
| State:                           |
|  - users    map[string]*User     |
|  - groups   map[string]*Group    |
|  - balances map[string]map[...]  |
|  - service  *ExpenseService      |
|  - nextID   int                  |
+----------------------------------+
| Behavior:                        |
|  + NewSplitwise() *Splitwise     |
|  + AddUser(name, email) *User    |
|  + CreateGroup(name, ids) err    |
|  + AddExpense(...) error         |
|  + GetBalance(id) (map, error)   |
|  + Settle(from, to, amt) error   |
|  + SimplifyDebts(gid) []Settl    |
|  - updateBalance(c, d, delta)    |
+----------------------------------+
```

Say for `balances` (private): If balances were public, any caller could write `sw.balances["alice"]["bob"] = -5`, creating a negative balance that violates the invariant that all stored amounts are non-negative. The only way to change a balance is through `AddExpense` or `Settle`, which both validate the input first.

Say for `updateBalance` (private): It is the single entry point for all balance mutations. It also cleans up zero entries, so the map never contains stale zeros. If it were public, callers could bypass this invariant.

```
+----------------------------------+
| ExpenseService                   |
+----------------------------------+
| State: (none)                    |
+----------------------------------+
| Behavior:                        |
|  + NewExpenseService()           |
|  + CreateExpense(id, desc,       |
|      payer, amount, strategy,    |
|      participants, shares)       |
|      (*Expense, error)           |
+----------------------------------+
```

Say for `CreateExpense` (returns `(*Expense, error)`): The two-value return lets the caller distinguish "expense created" from "expense rejected". A single `error` return cannot convey both states without the caller checking for `nil` on the Expense. More importantly, `Splitwise.AddExpense` uses this to decide whether to append to `group.Expenses`: it only does so after `CreateExpense` returns without error, preventing a half-created expense from entering the group's history.

```
+----------------------------------+
| SplitStrategy (interface)        |
+----------------------------------+
|  + Calculate(amount float64,     |
|      participants []string,      |
|      shares []float64)           |
|      ([]*Split, error)           |
+----------------------------------+
  Implementations:
    EqualSplitStrategy   - ignores shares, divides evenly
    ExactSplitStrategy   - shares are dollar amounts, sum must equal total
    PercentSplitStrategy - shares are percentages, sum must equal 100
```

Say for `SplitStrategy` (interface, not concrete type): If `ExpenseService` depended on a concrete `EqualSplitStrategy`, we could not pass a `PercentSplitStrategy` to it. The interface is the contract that lets the caller decide the strategy at the call site, while `ExpenseService` stays stable.

```
+----------------------------------+
| Expense (immutable record)       |
+----------------------------------+
| + ID          string             |
| + Description string             |
| + PayerID     string             |
| + Amount      float64            |
| + Splits      []*Split           |
+----------------------------------+
```

Say for Expense fields (all public): `Expense` is an immutable value record. Making fields public is acceptable when the struct is created once and never mutated. If the design called for updating expenses after creation, we would add methods and make the fields private.

---

## Step 5 - Pseudocode (~10 min)

### AddExpense

```
func AddExpense(groupID, payerID, description, amount, strategy, participants, shares):
    group = sw.groups[groupID]
    if not found: return "group not found"

    if sw.users[payerID] not found: return "payer not found"

    expense, err = sw.service.CreateExpense(id, desc, payerID, amount, strategy, participants, shares)
    if err: return err              // reject early; nothing has changed

    group.Expenses = append(group.Expenses, expense)

    for each split in expense.Splits:
        if split.UserID == payerID: continue   // payer does not owe themselves
        sw.updateBalance(payerID, split.UserID, split.Amount)

    return nil
```

Say: We call `CreateExpense` before appending. If the strategy rejects the input (percentages do not sum to 100), the group is never modified. This is "validate before commit": never touch state until you know the full operation will succeed.

### GetBalance

```
func GetBalance(userID):
    if userID not in users: return error

    result = {}

    // what others owe this user
    for debtorID, amount in balances[userID]:
        result[debtorID] += amount

    // what this user owes others
    for creditorID, debtors in balances:
        if creditorID == userID: continue
        if debtors[userID] exists:
            result[creditorID] -= debtors[userID]

    return result
```

Say: The result is a net map. `result[bob] = -10` means "Alice owes Bob a net of $10", already accounting for both what Alice owes Bob and what Bob owes Alice. Exposing the raw `balances[userID]` map would force every caller to do this subtraction themselves.

### SimplifyDebts

```
func SimplifyDebts(groupID):
    group = sw.groups[groupID]
    if not found: return error

    // compute net balance per member (within group only)
    net = {}
    for each memberID in group.Members:
        for debtorID, amount in balances[memberID]:
            if debtorID in group.Members:
                net[memberID] += amount
                net[debtorID] -= amount

    entries = [(id, net) for id, net if abs(net) > 0.001]

    settlements = []
    while len(entries) > 1:
        sort entries ascending (most negative first)
        debtor   = entries[0]      // biggest net debtor
        creditor = entries[-1]     // biggest net creditor

        pay = min(abs(debtor.net), creditor.net)
        settlements += {from: debtor.id, to: creditor.id, amount: pay}

        entries[0].net  += pay
        entries[-1].net -= pay
        entries = [e for e if abs(e.net) > 0.001]

    return settlements
```

Say: This is the greedy approximation of the min-cash-flow problem. It is always correct (all debts are settled) and usually optimal. The optimal solution is a max-flow problem; for a 45-minute interview, naming the trade-off is the senior signal.

---

## Step 6 - Verification Trace (~3 min)

Three expenses, one settle, one simplify:

```
Setup: Alice(A), Bob(B), Charlie(C) in group G.

Expense 1: B pays $90 for dinner, equal split.
  Each share = $30. Skip B's own split.
  balances[B][A] = 30, balances[B][C] = 30

Expense 2: A pays $50 for hotel, exact split [B=$20, C=$30].
  balances[A][B] = 20, balances[A][C] = 30

Expense 3: C pays $100 for activities, percent [A=40%, B=60%].
  balances[C][A] = 40, balances[C][B] = 60

GetBalance(A):
  A is owed: B=20, C=30
  A owes:    B=30, C=40
  result: {B: 20-30=-10, C: 30-40=-10}  -> A owes B $10, A owes C $10

Settle(A, B, $10):
  owed = balances[B][A] = 30 >= 10 -> valid
  balances[B][A] = 20

GetBalance(A) after settle:
  A is owed: B=20, C=30
  A owes:    B=20, C=40
  result: {B: 0, C: -10}  -> A owes C $10 (B cleared)

SimplifyDebts(G) after settle:
  net[A] = (20+30) - (20+40) = -10
  net[B] = (20+30) - (20+60) = -30
  net[C] = (40+60) - (30+30) = +40
  Iteration 1: B pays C $30 -> B=0, C=10
  Iteration 2: A pays C $10 -> A=0, C=0
  Result: B->C $30, A->C $10

Check: total paid = $40 = net owed by C. All net balances reach 0.
       Two transactions instead of the six gross entries. Minimum achieved for this graph.
```

---

## Step 7 - Extensibility (~5 min)

| Follow-up | What changes | What stays the same |
|-----------|-------------|---------------------|
| Add a weighted split type | Add `WeightedSplitStrategy` implementing `SplitStrategy` | `ExpenseService`, `Splitwise`, all other strategies |
| Track balances per group, not globally | `Splitwise.balances` gains a groupID dimension | `ExpenseService`, `SplitStrategy`, `Expense`, `User`, `Group` |
| Persist expenses to a database | Add `ExpenseRepository` interface; inject concrete impl at startup | All business logic; `SplitStrategy`; `Splitwise` orchestration |
| Notify users when added to an expense | Add `ExpenseObserver` interface; `Splitwise.AddExpense` calls observers | `SplitStrategy`, `ExpenseService`, balance logic |
| Recurring expenses | Add `RecurringExpense` entity; scheduler calls `AddExpense` on a cadence | `Splitwise`, `ExpenseService`, `SplitStrategy` |

---

## Whiteboard Summary

What is physically on the board when time is called:

```
LEFT COLUMN                  CENTER                        RIGHT COLUMN
-----------                  ------                        ------------
REQUIREMENTS                 RELATIONSHIPS                 PSEUDOCODE
1. AddUser                                                 AddExpense:
2. CreateGroup               Splitwise ----> ExpService     validate group
3. AddExpense                   |               |           validate payer
4. GetBalance                   |           SplitStrategy   call CreateExpense
5. Settle                       |           (interface)     for each split:
6. SimplifyDebts                |            /  |  \          if split==payer: skip
                             balances    Equal Exact Pct      updateBalance
Out of scope:                Group
- persistence               Expense                       GetBalance:
- auth                        Split                        for debtors: result[d]+=amt
                                                           for creditors: result[c]-=amt

ENTITIES                     CLASS OUTLINES
user    -> class             Splitwise: -users, -groups,  SimplifyDebts:
group   -> class               -balances, -service        compute net per member
expense -> class             ExpenseService: (stateless)  greedy loop:
split   -> field on Expense  SplitStrategy: interface       sort, pick min(debtor,creditor)
balance -> field on Splitwise                               create settlement
settlement -> value object
```

---

## Phrases to have ready

| Moment | What to say |
|--------|-------------|
| Before drawing entities | "Let me find the nouns in the requirements and apply the filter test: does it own changing state, or is it just data attached to something else?" |
| Deciding against a Balance class | "Balance passes as a field on Splitwise, not its own class. It owns no behavior -- it is just a map that changes when AddExpense and Settle are called. A class with no behavior is a premature abstraction." |
| Introducing ExpenseService | "I want to separate expense creation from balance management. If split validation rules change, only ExpenseService changes. If settlement rules change, only Splitwise changes. Each has exactly one reason to change." |
| Introducing the SplitStrategy interface | "Three split types with different input shapes is a Strategy pattern signal. I am going to define an interface so adding a fourth split type never requires touching ExpenseService or Splitwise." |
| Before writing pseudocode | "Let me trace AddExpense top-to-bottom: validate inputs, delegate to ExpenseService, append to group, update balances. The key ordering rule is: validate before you commit any state change." |
| After the trace | "This trace confirms two things: the payer's own split is correctly skipped, and GetBalance returns a net view so the UI does not need a second lookup." |
| When SimplifyDebts comes up | "This is the greedy approximation of min-cash-flow. It is always correct. The optimal solution is a max-flow problem -- I can describe that trade-off if you want to go deeper." |
| When time runs out | "I have the core entities, the class outlines, and AddExpense implemented. The remaining methods follow the same validation-before-commit pattern. Shall I walk through GetBalance or SimplifyDebts verbally?" |

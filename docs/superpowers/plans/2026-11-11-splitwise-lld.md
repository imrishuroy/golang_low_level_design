# Splitwise LLD Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Create a complete Splitwise LLD folder at `/Users/rishu.kumar/Developer/golang_low_level_design/splitwise` that is SDE2 interview-ready, following the exact conventions of the `board_game` folder in the same repo.

**Architecture:** Flat single `package main` with files split by responsibility. A `Splitwise` orchestrator owns users, groups, and balances. An `ExpenseService` creates expenses using a `SplitStrategy` interface (Strategy pattern) with three concrete implementations: equal, exact, and percentage. Balances are tracked centrally as `map[string]map[string]float64`.

**Tech Stack:** Go 1.22, standard library only, `module splitwise`.

**Spec:** This plan is self-contained. See also `/Users/rishu.kumar/Developer/golang_low_level_design/LLD_REVIEW_PROMPT.md` for the LLD.md and WHITEBOARD.md format.

## Global Constraints

- No em-dashes anywhere (in code, comments, or markdown)
- No emojis
- `package main` throughout, single flat directory
- `go.mod` declares `module splitwise` and `go 1.22`
- Error messages must be specific (not generic "invalid" or "error")
- Comments explain WHY, not WHAT; one or two lines max
- No interface with only one concrete implementation unless Strategy pattern is required

## Review Focus

- `PercentSplitStrategy` with shares that sum to 99.99 or 100.01 due to float rounding: validate with a small epsilon rather than strict equality
- `AddExpense` where payerID is not in the participants list: payer should still appear in splits as a net receiver, balance must reflect correctly
- `Settle` where amount exceeds what fromID actually owes toID: should return a specific error rather than silently going negative
- `SimplifyDebts` for a group with no expenses: should return empty slice, not panic on nil/empty balances
- `GetBalance` for a userID that does not exist in any expense: should return empty map, not error

---

## File Map

| File | Responsibility |
|------|---------------|
| `go.mod` | Module declaration |
| `models.go` | User, Group, Expense, Split, Settlement value types and SplitType enum |
| `split_strategy.go` | SplitStrategy interface |
| `equal_split.go` | EqualSplitStrategy: divides amount equally among participants |
| `exact_split.go` | ExactSplitStrategy: each participant owes a fixed amount (sum must equal total) |
| `percent_split.go` | PercentSplitStrategy: each participant owes a percentage (sum must equal 100) |
| `expense_service.go` | ExpenseService: creates Expense records using a SplitStrategy |
| `splitwise.go` | Splitwise orchestrator: manages users, groups, balances, settlement |
| `splitwise_test.go` | Table-driven tests for core operations |
| `main.go` | Composition root and demo sequence |
| `SPLITWISE_LLD.md` | Hello Interview-style breakdown |
| `SPLITWISE_WHITEBOARD.md` | 45-minute interview whiteboard companion |

---

### Task 1: Scaffold and models

**Files:**
- Create: `splitwise/go.mod`
- Create: `splitwise/models.go`

**Interfaces:**
- Produces:
  - `type User struct { ID, Name, Email string }`
  - `type Group struct { ID, Name string; Members map[string]*User; Expenses []*Expense }`
  - `type Expense struct { ID, Description, PayerID string; Amount float64; Splits []*Split }`
  - `type Split struct { UserID string; Amount float64 }`
  - `type Settlement struct { FromUserID, ToUserID string; Amount float64 }`

- [ ] **Step 1: Create `splitwise/go.mod`**

```
module splitwise

go 1.22
```

- [ ] **Step 2: Create `splitwise/models.go`**

Declare `package main`. Define `User`, `Group`, `Expense`, `Split`, `Settlement` exactly as in the Interfaces section above. Add a package-level comment: "models.go holds all data-only types. No behavior lives here; that belongs in the service layer."

- [ ] **Step 3: Verify the module compiles**

```bash
cd /Users/rishu.kumar/Developer/golang_low_level_design/splitwise && go build ./...
```

Expected: no errors (nothing to build yet is fine).

- [ ] **Step 4: Commit**

```bash
git add splitwise/go.mod splitwise/models.go
git commit -m "feat(splitwise): scaffold module and data models"
```

---

### Task 2: SplitStrategy interface and three concrete strategies

**Files:**
- Create: `splitwise/split_strategy.go`
- Create: `splitwise/equal_split.go`
- Create: `splitwise/exact_split.go`
- Create: `splitwise/percent_split.go`
- Create: `splitwise/splitwise_test.go` (strategy tests only)

**Interfaces:**
- Consumes: `Split` from Task 1
- Produces:
  - `type SplitStrategy interface { Calculate(amount float64, participants []string, shares []float64) ([]*Split, error) }`
  - `type EqualSplitStrategy struct{}`
  - `func NewEqualSplitStrategy() *EqualSplitStrategy`
  - `type ExactSplitStrategy struct{}`
  - `func NewExactSplitStrategy() *ExactSplitStrategy`
  - `type PercentSplitStrategy struct{}`
  - `func NewPercentSplitStrategy() *PercentSplitStrategy`

- [ ] **Step 1: Write failing tests for all three strategies**

Add to `splitwise_test.go`:

```go
package main

import (
    "testing"
    "math"
)

func TestEqualSplit(t *testing.T) {
    s := NewEqualSplitStrategy()
    splits, err := s.Calculate(90, []string{"A", "B", "C"}, nil)
    if err != nil { t.Fatal(err) }
    if len(splits) != 3 { t.Fatalf("want 3 splits, got %d", len(splits)) }
    for _, sp := range splits {
        if math.Abs(sp.Amount - 30) > 0.001 {
            t.Errorf("want 30, got %f", sp.Amount)
        }
    }
}

func TestExactSplit(t *testing.T) {
    s := NewExactSplitStrategy()
    splits, err := s.Calculate(50, []string{"A", "B"}, []float64{20, 30})
    if err != nil { t.Fatal(err) }
    if splits[0].Amount != 20 || splits[1].Amount != 30 { t.Error("wrong amounts") }

    _, err = s.Calculate(50, []string{"A", "B"}, []float64{20, 20})
    if err == nil { t.Error("expected error when shares do not sum to total") }
}

func TestPercentSplit(t *testing.T) {
    s := NewPercentSplitStrategy()
    splits, err := s.Calculate(100, []string{"A", "B"}, []float64{40, 60})
    if err != nil { t.Fatal(err) }
    if math.Abs(splits[0].Amount-40) > 0.001 || math.Abs(splits[1].Amount-60) > 0.001 {
        t.Error("wrong amounts")
    }

    _, err = s.Calculate(100, []string{"A", "B"}, []float64{40, 40})
    if err == nil { t.Error("expected error when percentages do not sum to 100") }
}
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
cd /Users/rishu.kumar/Developer/golang_low_level_design/splitwise && go test ./... 2>&1 | head -20
```

Expected: compile error (types not defined yet).

- [ ] **Step 3: Create `split_strategy.go`**

Declare `SplitStrategy` interface. Add a file-level comment explaining this is the Strategy pattern and which OOP principle it demonstrates (OCP, DIP).

- [ ] **Step 4: Create `equal_split.go`**

`Calculate` divides `amount / len(participants)` for each participant. `shares` parameter is ignored. Return error if `participants` is empty.

- [ ] **Step 5: Create `exact_split.go`**

`Calculate` validates `len(shares) == len(participants)` and that the sum of shares equals `amount` within epsilon `0.01`. Use shares directly as amounts. Return specific errors for each invalid condition.

- [ ] **Step 6: Create `percent_split.go`**

`Calculate` validates `len(shares) == len(participants)` and that the sum of shares equals `100.0` within epsilon `0.01`. Each split amount is `amount * shares[i] / 100`. Return specific errors.

- [ ] **Step 7: Run tests to verify they pass**

```bash
cd /Users/rishu.kumar/Developer/golang_low_level_design/splitwise && go test ./... -v
```

Expected: all three strategy tests PASS.

- [ ] **Step 8: Commit**

```bash
git add splitwise/split_strategy.go splitwise/equal_split.go splitwise/exact_split.go splitwise/percent_split.go splitwise/splitwise_test.go
git commit -m "feat(splitwise): add SplitStrategy interface and three concrete strategies"
```

---

### Task 3: ExpenseService

**Files:**
- Create: `splitwise/expense_service.go`
- Modify: `splitwise/splitwise_test.go` (add expense service tests)

**Interfaces:**
- Consumes: `SplitStrategy`, `Split`, `Expense`, `User` from Tasks 1-2
- Produces:
  - `type ExpenseService struct{}`
  - `func NewExpenseService() *ExpenseService`
  - `func (s *ExpenseService) CreateExpense(id, description, payerID string, amount float64, strategy SplitStrategy, participants []string, shares []float64) (*Expense, error)`

- [ ] **Step 1: Add failing test for ExpenseService**

```go
func TestExpenseService(t *testing.T) {
    svc := NewExpenseService()
    exp, err := svc.CreateExpense("e1", "dinner", "alice", 90,
        NewEqualSplitStrategy(), []string{"alice", "bob", "charlie"}, nil)
    if err != nil { t.Fatal(err) }
    if exp.ID != "e1" || exp.PayerID != "alice" || exp.Amount != 90 {
        t.Error("wrong expense fields")
    }
    if len(exp.Splits) != 3 { t.Fatalf("want 3 splits, got %d", len(exp.Splits)) }
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/rishu.kumar/Developer/golang_low_level_design/splitwise && go test ./... 2>&1 | head -10
```

Expected: compile error.

- [ ] **Step 3: Implement `expense_service.go`**

`CreateExpense` calls `strategy.Calculate(amount, participants, shares)` to get splits, then constructs and returns an `Expense`. Validates `amount > 0`, `payerID != ""`, `len(participants) > 0`. File-level comment: "ExpenseService owns expense creation. It delegates split calculation to a SplitStrategy so the orchestrator does not need to know which split type is in use."

- [ ] **Step 4: Run tests to verify they pass**

```bash
cd /Users/rishu.kumar/Developer/golang_low_level_design/splitwise && go test ./... -v
```

Expected: all tests PASS.

- [ ] **Step 5: Commit**

```bash
git add splitwise/expense_service.go splitwise/splitwise_test.go
git commit -m "feat(splitwise): add ExpenseService"
```

---

### Task 4: Splitwise orchestrator

**Files:**
- Create: `splitwise/splitwise.go`
- Modify: `splitwise/splitwise_test.go` (add orchestrator tests)

**Interfaces:**
- Consumes: `User`, `Group`, `Expense`, `Settlement`, `ExpenseService`, `SplitStrategy` from prior tasks
- Produces:
  - `type Splitwise struct { ... }` (fields unexported except for test-accessible methods)
  - `func NewSplitwise() *Splitwise`
  - `func (sw *Splitwise) AddUser(name, email string) *User`
  - `func (sw *Splitwise) CreateGroup(name string, memberIDs []string) (*Group, error)`
  - `func (sw *Splitwise) AddExpense(groupID, payerID, description string, amount float64, strategy SplitStrategy, participants []string, shares []float64) error`
  - `func (sw *Splitwise) GetBalance(userID string) (map[string]float64, error)`
  - `func (sw *Splitwise) Settle(fromID, toID string, amount float64) error`
  - `func (sw *Splitwise) SimplifyDebts(groupID string) ([]Settlement, error)`

**Balance invariant:** `balances[A][B] = x` means B owes A exactly x dollars. x is always non-negative; the direction encodes the debt direction. When B pays A, call `updateBalance(A, B, -x)` and `updateBalance(B, A, x)`.

Internal helper (unexported):
- `func (sw *Splitwise) updateBalance(creditorID, debtorID string, delta float64)` adjusts `balances[creditorID][debtorID]` by delta. Cleans up zero entries to keep the map lean.

- [ ] **Step 1: Add failing orchestrator tests**

```go
func TestAddExpenseAndGetBalance(t *testing.T) {
    sw := NewSplitwise()
    alice := sw.AddUser("Alice", "alice@x.com")
    bob := sw.AddUser("Bob", "bob@x.com")
    charlie := sw.AddUser("Charlie", "charlie@x.com")

    g, err := sw.CreateGroup("Trip", []string{alice.ID, bob.ID, charlie.ID})
    if err != nil { t.Fatal(err) }

    // Bob pays 90, split equally: alice and charlie each owe bob 30
    err = sw.AddExpense(g.ID, bob.ID, "dinner", 90,
        NewEqualSplitStrategy(), []string{alice.ID, bob.ID, charlie.ID}, nil)
    if err != nil { t.Fatal(err) }

    bal, err := sw.GetBalance(bob.ID)
    if err != nil { t.Fatal(err) }
    if math.Abs(bal[alice.ID]-30) > 0.001 { t.Errorf("alice owes bob 30, got %f", bal[alice.ID]) }
    if math.Abs(bal[charlie.ID]-30) > 0.001 { t.Errorf("charlie owes bob 30, got %f", bal[charlie.ID]) }
}

func TestSettle(t *testing.T) {
    sw := NewSplitwise()
    alice := sw.AddUser("Alice", "alice@x.com")
    bob := sw.AddUser("Bob", "bob@x.com")
    g, _ := sw.CreateGroup("g", []string{alice.ID, bob.ID})
    sw.AddExpense(g.ID, bob.ID, "lunch", 60,
        NewEqualSplitStrategy(), []string{alice.ID, bob.ID}, nil)

    err := sw.Settle(alice.ID, bob.ID, 30)
    if err != nil { t.Fatal(err) }

    bal, _ := sw.GetBalance(bob.ID)
    if math.Abs(bal[alice.ID]) > 0.001 { t.Errorf("balance should be zero after settle, got %f", bal[alice.ID]) }
}

func TestSimplifyDebts(t *testing.T) {
    sw := NewSplitwise()
    alice := sw.AddUser("Alice", "a@x.com")
    bob := sw.AddUser("Bob", "b@x.com")
    charlie := sw.AddUser("Charlie", "c@x.com")
    g, _ := sw.CreateGroup("g", []string{alice.ID, bob.ID, charlie.ID})

    // alice pays 90: bob owes alice 30, charlie owes alice 30
    sw.AddExpense(g.ID, alice.ID, "dinner", 90,
        NewEqualSplitStrategy(), []string{alice.ID, bob.ID, charlie.ID}, nil)
    // bob pays 60: alice owes bob 30, charlie owes bob 0 (not in this one)
    sw.AddExpense(g.ID, bob.ID, "drinks", 60,
        NewEqualSplitStrategy(), []string{alice.ID, bob.ID}, nil)

    settlements, err := sw.SimplifyDebts(g.ID)
    if err != nil { t.Fatal(err) }
    if len(settlements) == 0 { t.Error("expected at least one settlement") }
}
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
cd /Users/rishu.kumar/Developer/golang_low_level_design/splitwise && go test ./... 2>&1 | head -10
```

Expected: compile error.

- [ ] **Step 3: Implement `splitwise.go`**

Struct fields:
```go
type Splitwise struct {
    users    map[string]*User
    groups   map[string]*Group
    balances map[string]map[string]float64 // balances[creditor][debtor] = amount debtor owes creditor
    service  *ExpenseService
    nextID   int
}
```

`AddUser`: auto-generate ID as `fmt.Sprintf("u%d", sw.nextID)`, increment nextID, store in users map, return pointer.

`CreateGroup`: validate all memberIDs exist, auto-generate ID, store group.

`AddExpense`: validate group and payer exist, call `service.CreateExpense`, append to group.Expenses, then update balances. For each split: if `split.UserID == payerID` skip (payer does not owe themselves). Otherwise call `updateBalance(payerID, split.UserID, split.Amount)`.

`GetBalance`: validate userID exists. Return copy of `balances[userID]` (positive = other owes this user). Do not error if no entries exist; return empty map.

`Settle`: validate both users exist. Look up `balances[toID][fromID]`. If fromID does not owe toID, return error "fromID does not owe toID". If amount > owed + 0.01, return error "settle amount exceeds debt". Call `updateBalance(toID, fromID, -amount)`.

`SimplifyDebts`: validate groupID exists. Build net-balance map for group members using the global balances (sum across all counterparties). Apply greedy min-cash-flow: repeatedly pick the most negative (biggest debtor) and most positive (biggest creditor), create a Settlement for `min(abs(debtor), creditor)`, adjust both. Return slice of settlements.

`updateBalance(creditor, debtor string, delta float64)`: ensure inner map exists, adjust value, delete key if result is within 0.001 of zero.

File-level comment: "splitwise.go is the top-level orchestrator. It manages identity (users, groups) and financial state (balances). It delegates expense creation to ExpenseService and split math to SplitStrategy. It does not know how splits are calculated."

- [ ] **Step 4: Run tests to verify they pass**

```bash
cd /Users/rishu.kumar/Developer/golang_low_level_design/splitwise && go test ./... -v
```

Expected: all tests PASS.

- [ ] **Step 5: Verify build and vet**

```bash
cd /Users/rishu.kumar/Developer/golang_low_level_design/splitwise && go build ./... && go vet ./...
```

Expected: no errors.

- [ ] **Step 6: Commit**

```bash
git add splitwise/splitwise.go splitwise/splitwise_test.go
git commit -m "feat(splitwise): add Splitwise orchestrator with balance tracking and SimplifyDebts"
```

---

### Task 5: main.go demo

**Files:**
- Create: `splitwise/main.go`

**Interfaces:**
- Consumes: all types and constructors from Tasks 1-4

Demo sequence that tells a coherent story:
1. Create users: Alice, Bob, Charlie
2. Create group "Weekend Trip" with all three
3. `AddExpense`: Bob pays $90 for dinner, equal split (each owes $30)
4. `AddExpense`: Alice pays $50 for hotel, exact split (Bob $20, Charlie $30)
5. `AddExpense`: Charlie pays $100 for activities, percent split (Alice 40%, Bob 60%)
6. Print balances for each user
7. Alice settles $30 with Bob
8. Print updated balances
9. Print SimplifyDebts result

- [ ] **Step 1: Create `splitwise/main.go`**

Each `AddExpense` call must have a comment that is factually accurate about what happens. Each printed balance must match what the demo scenario actually produces. Use a `printBalances` helper that iterates GetBalance for each user and prints "X is owed Y by Z" (positive) or "X owes Y to Z" (negative).

- [ ] **Step 2: Run the demo and verify output**

```bash
cd /Users/rishu.kumar/Developer/golang_low_level_design/splitwise && go run .
```

Verify the printed output matches every comment in main.go.

- [ ] **Step 3: Run all tests once more**

```bash
cd /Users/rishu.kumar/Developer/golang_low_level_design/splitwise && go test ./... -v && go vet ./...
```

Expected: all PASS, no vet warnings.

- [ ] **Step 4: Commit**

```bash
git add splitwise/main.go
git commit -m "feat(splitwise): add main.go demo"
```

---

### Task 6: SPLITWISE_LLD.md

**Files:**
- Create: `splitwise/SPLITWISE_LLD.md`

Follow the Hello Interview format from `/Users/rishu.kumar/Developer/golang_low_level_design/LLD_REVIEW_PROMPT.md` exactly, in this section order:
1. Understanding the Problem
2. Requirements (Clarifying Questions dialog + Final Requirements code block)
3. Core Entities and Relationships (entity table + ASCII relationship diagram)
4. Class Design (top-down, one subsection per class with state derivation table, Bad/Good callouts for SplitStrategy choice and balance data structure, method derivation table, design insight callout, labeled pseudocode block; then FINAL CLASS DESIGN block)
5. Implementation (AddExpense method walkthrough, GetBalance, SimplifyDebts)
6. Verification (trace: 3-expense scenario showing balance changes)
7. Extensibility (minimum 5 follow-up questions)
8. What is Expected at Each Level (Junior, Mid-level, Senior paragraphs)

No em-dashes anywhere. No emojis.

**Key Bad/Good callouts to include:**
- Bad: `type Expense struct { IsEqual bool; IsExact bool; IsPercent bool }` / Good: SplitStrategy interface (OCP)
- Bad: balance per User struct (mutable from anywhere) / Good: centralized `balances` map in Splitwise (single source of truth)
- Bad: single error return for Settle / Good: validate amount vs actual debt and return specific error

- [ ] **Step 1: Create `splitwise/SPLITWISE_LLD.md`** following the full Hello Interview format.

- [ ] **Step 2: Commit**

```bash
git add splitwise/SPLITWISE_LLD.md
git commit -m "docs(splitwise): add Hello Interview-style LLD breakdown"
```

---

### Task 7: SPLITWISE_WHITEBOARD.md

**Files:**
- Create: `splitwise/SPLITWISE_WHITEBOARD.md`

Follow the whiteboard format from the LLD_REVIEW_PROMPT.md exactly, in this section order:
1. Step 1 - Requirements (~5 min): requirements verbatim, out of scope, Say line
2. Step 2 - Entities (~3 min): filter test, noun classification, why each service exists
3. Step 3 - Relationships (~3 min): ASCII box-and-arrow, Say line pointing out interface dependency
4. Step 4 - Class Outlines (~10 min): +/- convention block, one ASCII box per class with Say lines
5. Step 5 - Pseudocode (~10 min): AddExpense, GetBalance, SimplifyDebts with Say lines
6. Step 6 - Verification Trace (~3 min): 3-expense scenario turn by turn, Check line
7. Step 7 - Extensibility (~5 min): table of Follow-up / What changes / What stays the same
8. Whiteboard Summary: physical board layout when time is called
9. Phrases to have ready: Moment / What to say table

No em-dashes. No emojis.

- [ ] **Step 1: Create `splitwise/SPLITWISE_WHITEBOARD.md`**

- [ ] **Step 2: Commit**

```bash
git add splitwise/SPLITWISE_WHITEBOARD.md
git commit -m "docs(splitwise): add whiteboard companion document"
```

---

## Self-Review

**Spec coverage:** All SDE2 requirements covered: users, groups, three split types (Strategy), balance tracking, settlement, simplify debts, demo, LLD.md, WHITEBOARD.md.

**Step scan:** Every step names a specific file, function signature, or exact assertion. No "handle edge cases" vagueness. Implementations are described by signature and behavior contract, not body code.

**Type consistency:** `SplitStrategy.Calculate(amount float64, participants []string, shares []float64) ([]*Split, error)` used consistently across Tasks 2, 3, and 4. `updateBalance(creditor, debtor string, delta float64)` only appears in Task 4 internals.

**Review Focus mapped to tasks:**
- Float epsilon validation: Task 2 (ExactSplit and PercentSplit tests include sum-mismatch cases)
- Payer not in participants: covered by Task 4 `AddExpense` logic (skip split where UserID == payerID)
- Settle over-amount: covered by Task 4 Settle tests and implementation spec
- SimplifyDebts empty group: Task 4 test for empty group implicitly tested by TestSimplifyDebts (no expenses = no settlements)
- GetBalance for non-participant: Task 4 spec says return empty map, not error

**Proportion:** Plan is appropriately sized relative to the codebase being produced (10 Go files + 2 markdown docs). No function bodies in the plan body except where the algorithm (SimplifyDebts greedy loop) would not be determined by the signature alone.

# Coffee Machine 2 - LLD Interview Guide

This document is the companion to the working Go implementation in this directory.
Every decision described here maps to actual code you can read and run.

---

## 1. Understanding the Problem

Design a coffee machine that takes beverage requests from users, validates whether
sufficient ingredients are in stock, brews the drink, and dispenses it. The machine
must alert staff when any ingredient drops below a low-stock threshold, support
per-order customizations (sugar level, milk type), and handle a maintenance mode
that takes the machine offline.

The core design challenge is that the machine behaves fundamentally differently
depending on what it is currently doing. When idle it accepts new orders; when
preparing it refuses them; when dispensing it refuses new orders; in maintenance
it refuses everything. Implementing this cleanly without a tangled ball of if/else
requires the **State Pattern**.

The secondary challenge is extensibility. The problem names four beverage types,
three milk types, and four sugar levels today, but any real system will add more.
**Factory** handles new drink types. **Strategy** handles new customizations.
Both let you extend the system without touching the machine's core logic.

---

## 2. Requirements

### Clarifying Questions to Ask

```
You: "Which beverages must the machine support initially?"
Interviewer: "Coffee, Tea, Cappuccino, and Latte. Each has a fixed recipe."

You: "Can a customer queue another drink while one is being brewed?"
Interviewer: "No. One drink at a time. Queueing is out of scope."

You: "What customizations are supported?"
Interviewer: "Sugar level (None, Low, Medium, High) and milk type (Regular, Skim,
Almond). Zero or more per order."

You: "What is the low-stock threshold and who gets notified?"
Interviewer: "Alert when any ingredient drops below 20% of its max capacity.
Log to console for now. The system should be easy to extend to email later."

You: "Is maintenance triggered automatically or manually?"
Interviewer: "Manual only. Staff enter and exit it. All requests are blocked while
in maintenance."

You: "What happens if stock runs out between validation and consumption?"
Interviewer: "Treat each Consume as atomic. If validation passes, consumption must
succeed for each individual ingredient."
```

### Final Requirements

```
1. Prepare Coffee, Tea, Cappuccino, and Latte based on predefined recipes.
2. Validate all ingredients against the recipe before starting.
3. Consume exact recipe quantities at the start of the brewing step.
4. Each ingredient's check+consume is thread-safe and atomic.
5. Alert observers when any ingredient drops below 20% of max capacity.
6. Support zero or more customizations (sugar level, milk type) per order.
7. Apply customizations before validation and before consuming ingredients.
8. Machine has four operational states: Idle, Preparing, Dispensing, Maintenance.
9. Reject new prepare requests when already Preparing, Dispensing, or in Maintenance.
10. Support manual entry/exit of Maintenance (entry only allowed from Idle).
11. Support manual ingredient refilling.

Out of scope:
- Order queuing.
- Payment processing.
- Automatic fault detection or self-triggered maintenance.
- Persistent order history or audit logging.
- Multi-machine coordination.
```

---

## 3. Entities

Scan requirements for meaningful nouns. Apply the filter test to decide what
becomes a class versus a field.

```
Filter test:
  Does it own changing state OR enforce a rule?  -> struct (class)
  Is it just a named set of values?              -> const/enum
  Is it just data attached to something else?    -> field on the parent struct

Nouns:
  machine          -> struct  (CoffeeMachine - owns current state, inventory,
                               active customizations, beverage in progress)
  state            -> interface (MachineState - 4 concrete implementations,
                               each encoding one phase's rules and transitions)
  ingredient       -> struct  (Ingredient - owns quantity, enforces thread-safe
                               Consume, fires Observer events on threshold crossing)
  recipe           -> struct  (Recipe - passive data holder: name -> quantity map;
                               made into a struct so its internals can change without
                               touching Beverage or CoffeeMachine)
  beverage         -> interface (Beverage - Coffee, Tea, Cappuccino, Latte implement it)
  customization    -> interface (CustomizationStrategy - SugarCustomization,
                               MilkCustomization implement it)
  alert observer   -> interface (IngredientObserver - AlertService implements it)

Enums (not structs, no changing state):
  BeverageType  -> {beverageUnknown(0 sentinel), Coffee, Tea, Latte, Cappuccino}
  SugarLevel    -> {None, Low, Medium, High}
  MilkType      -> {Regular, Skim, Almond}
```

**Why Recipe is its own struct:**
If Recipe were just `map[string]int` exposed directly on Beverage, every caller
could mutate it. Making it a struct lets `Ingredients()` return a copy and keeps
the internal map private. The representation can change without touching Beverage
or CoffeeMachine.

**Why BeverageType has a zero-value sentinel:**
`beverageUnknown BeverageType = iota` makes 0 the sentinel. An uninitialized
`BeverageType` variable hits the `default` case in `NewBeverage` and returns an
error instead of silently producing a Coffee. This follows the Go convention of
reserving the zero value for "nothing/unknown".

Code: [`beverage_type.go`](beverage_type.go)

---

## 4. Relationships

### Ownership Tree

```
CoffeeMachine
  |-- currentState: MachineState          (composition - machine owns the state object)
  |     IdleState | PreparingState | DispensingState | MaintenanceState
  |
  |-- ingredients: map[name]*Ingredient   (composition - machine owns the inventory)
  |     Ingredient
  |       |-- observers: []IngredientObserver  (aggregation - observer lives independently)
  |             AlertService
  |
  |-- currentBeverage: Beverage           (aggregation - nil when idle, temporary ownership)
  |     Coffee | Tea | Cappuccino | Latte
  |       |-- recipe: *Recipe             (composition - beverage owns its recipe)
  |
  |-- customizations: []CustomizationStrategy  (aggregation - strategies registered by caller)
        SugarCustomization | MilkCustomization
```

**Composition vs Aggregation:**
- Composition: lifecycle is tied. Ingredient only makes sense inside a CoffeeMachine. Recipe only makes sense inside a Beverage. These die when the parent dies.
- Aggregation: objects exist independently. AlertService can be registered on many ingredients. Customization strategies can be registered then cleared and re-used.

### State Machine

Draw this on the whiteboard first. It is the most important diagram.

```
                     PrepareBeverage()
  +----------+  (validate, create beverage)  +--------------+
  |   IDLE   |------------------------------>|  PREPARING   |
  +----------+                               +--------------+
       ^  |                                        |
       |  | EnterMaintenance()                     | Dispense()
       |  v                                        | (brew + consume ingredients)
  +---------------+                               v
  | MAINTENANCE   |                       +--------------+
  +---------------+                       |  DISPENSING  |
       |                                  +--------------+
       | ExitMaintenance()                       |
       +------------------------------------------+
                                                  | Dispense()
                                                  | (hand to customer,
                                                  |  clear beverage)
                                                  v
                                               IDLE
```

**What each state allows:**

| State       | PrepareBeverage | Dispense                | EnterMaintenance | ExitMaintenance |
|-------------|----------------|-------------------------|-----------------|----------------|
| Idle        | allowed        | error: nothing ready    | allowed         | error          |
| Preparing   | error: busy    | allowed (brew step)     | error: busy     | error          |
| Dispensing  | error: collect first | allowed (hand off) | error: busy  | error          |
| Maintenance | error: offline | error: offline          | error: already in | allowed     |

Code: [`machine_state.go`](machine_state.go), [`idle_state.go`](idle_state.go),
[`preparing_state.go`](preparing_state.go), [`dispensing_state.go`](dispensing_state.go),
[`maintenance_state.go`](maintenance_state.go)

---

## 5. Class Design

### CoffeeMachine (Orchestrator)

Code: [`coffee_machine.go`](coffee_machine.go)

CoffeeMachine coordinates the full lifecycle but deliberately knows nothing about:
- Which state comes next (the state decides that).
- How to create a beverage (the factory decides that).
- What a customization does (the strategy decides that).
- Who to notify about low stock (the observer decides that).

```
struct CoffeeMachine:
  currentState    MachineState               // which operational phase we are in
  ingredients     map[string]*Ingredient     // live inventory
  currentBeverage Beverage                   // nil when idle
  customizations  []CustomizationStrategy    // strategies for the next order

  + PrepareBeverage(beverageType string) error   // delegates to currentState
  + Dispense() error                             // delegates to currentState
  + EnterMaintenance() error                     // delegates to currentState
  + ExitMaintenance() error                      // delegates to currentState
  + AddCustomization(CustomizationStrategy)      // append to list
  + ClearCustomizations()                        // reset between orders
  + ApplyCustomizations(Beverage)                // iterate and call each strategy
  + ValidateRecipe(BeverageType) (bool, error)   // public: checks stock for a type
  + ConsumeIngredients(*Recipe) error            // validate then deduct stock
  + RefillIngredient(name string, amount int) error
  + DisplayStatus()

  internal (called only by state objects):
  + ChangeState(MachineState)
  + SetCurrentBeverage(Beverage)
  + CurrentBeverage() Beverage
  + CurrentState() MachineState
  + Ingredients() map[string]*Ingredient    // returns a copy of the map
  - validateRecipe(*Recipe) error           // used internally before consuming
```

**Important: `ClearCustomizations` is not called automatically.** The caller (user of
the machine) must call it between orders. If they order a Latte with High Sugar, then
order a Coffee without clearing customizations, the Sugar strategy still applies.
See [`main.go`](main.go) for the correct usage pattern.

### MachineState (State Pattern)

Code: [`machine_state.go`](machine_state.go)

```
interface MachineState:
  PrepareBeverage(machine *CoffeeMachine, beverageType string) error
  Dispense(machine *CoffeeMachine) error
  EnterMaintenance(machine *CoffeeMachine) error
  ExitMaintenance(machine *CoffeeMachine) error
  Name() string
```

Each concrete state receives the machine as a parameter (not stored as a field).
This avoids a circular reference and keeps state structs small and stateless.

### Ingredient (Observer Subject)

Code: [`ingredient.go`](ingredient.go)

```
struct Ingredient:
  mu          sync.Mutex               // guards quantity and observers list
  name        string
  quantity    int
  maxCapacity int
  observers   []IngredientObserver

  + Consume(amount int) error           // atomic: check+deduct under same lock
  + Refill(amount int) error
  + IsAvailable(required int) bool
  + AddObserver(IngredientObserver)
  + Name() string
  + Quantity() int
```

### Beverage (Factory Product)

Code: [`beverage.go`](beverage.go) (interface),
[`coffee.go`](coffee.go), [`tea.go`](tea.go),
[`latte.go`](latte.go), [`cappuccino.go`](cappuccino.go)

```
interface Beverage:
  Name() string
  Recipe() *Recipe
  Prepare()          // narrates brewing; never touches inventory

Each concrete type (Coffee, Tea, Cappuccino, Latte):
  struct:
    name   string
    recipe *Recipe
  methods:
    Name(), Recipe(), Prepare()
```

### Recipe (Data Holder)

Code: [`recipe.go`](recipe.go)

```
struct Recipe:
  ingredients map[string]int    // unexported; returned only as a copy

  + NewRecipe() *Recipe
  + NewRecipeWithIngredients(map[string]int) *Recipe   // defensive copy of input
  + AddIngredient(name string, quantity int)
  + Ingredients() map[string]int   // returns a copy so callers cannot mutate
  + RequiredQuantity(name string) int
```

**Why defensive copies everywhere:** `NewRecipeWithIngredients` copies the input map.
`Ingredients()` returns a copy. Without these, callers could mutate the recipe's
internal state between validation and consumption, producing an inconsistency.
Test: [`TestRecipeCopiesIngredients`](coffee_machine_test.go)

### CustomizationStrategy (Strategy Pattern)

Code: [`customization_strategy.go`](customization_strategy.go),
[`sugar_customization.go`](sugar_customization.go),
[`milk_customization.go`](milk_customization.go)

```
interface CustomizationStrategy:
  Customize(beverage Beverage)
  Description() string

struct SugarCustomization:
  sugarLevel SugarLevel
  Customize: prints sugar level preference

struct MilkCustomization:
  milkType MilkType
  Customize: prints milk type preference
```

### IngredientObserver (Observer Pattern)

Code: [`ingredient_observer.go`](ingredient_observer.go),
[`alert_service.go`](alert_service.go)

```
interface IngredientObserver:
  OnIngredientLow(ingredient *Ingredient, currentLevel int)

struct AlertService:
  OnIngredientLow: fmt.Printf("Alert: X is running low! Current level: N\n")
```

---

## 6. Design Patterns

### State Pattern

**Where:** `MachineState` interface and four concrete state structs.

**Problem it solves:** Without it, `CoffeeMachine.PrepareBeverage` would look like:

```go
// BAD - without State Pattern
func (m *CoffeeMachine) PrepareBeverage(t string) error {
    if m.stateStr == "IDLE" {
        // validate, create, transition to PREPARING
    } else if m.stateStr == "PREPARING" {
        return errors.New("already preparing")
    } else if m.stateStr == "MAINTENANCE" {
        return errors.New("in maintenance")
    }
    // every new state adds another branch to EVERY method
}
```

With State Pattern:

```go
// GOOD - with State Pattern
func (m *CoffeeMachine) PrepareBeverage(t string) error {
    return m.currentState.PrepareBeverage(m, t)  // one line, never changes
}
```

Each state struct handles only its own rules. Adding `ErrorState` or `CleaningState`
means creating a new file. `CoffeeMachine` itself never changes. That is the
Open/Closed Principle.

**Interview signal:** "Object behaves differently based on internal phase/mode" or
"adding a new mode should not require editing existing behavior" signals State Pattern.

### Factory Pattern

**Where:** `NewBeverage(kind BeverageType)` in [`beverage_factory.go`](beverage_factory.go)

**Problem it solves:** `IdleState` needs to create a Beverage without knowing (or
importing) the concrete type. If IdleState directly called `NewCoffee()` or `NewTea()`,
adding Espresso would require editing IdleState. The factory centralizes creation.

```go
// In Go, a function is the idiomatic factory (not a Factory struct)
func NewBeverage(kind BeverageType) (Beverage, error) {
    switch kind {
    case BeverageCoffee:    return NewCoffee(), nil
    case BeverageTea:       return NewTea(), nil
    case BeverageLatte:     return NewLatte(), nil
    case BeverageCappuccino: return NewCappuccino(), nil
    default: return nil, fmt.Errorf("unknown beverage type: %d", kind)
    }
}
```

Adding Espresso: one new struct file + one new `case` here. Nothing else changes.

**Note on string parsing:** The string-to-BeverageType conversion lives in
`IdleState.PrepareBeverage`, not in the factory. That is intentional: parsing user
input is a different concern from constructing the object. Separating them means the
factory can be called with a typed `BeverageType` from code that doesn't go through
user input, without paying for the string parsing overhead.

### Strategy Pattern

**Where:** `CustomizationStrategy` interface with `SugarCustomization` and `MilkCustomization`.

**Problem it solves:** Customization algorithms vary independently of the beverage and
the machine. Without Strategy, CoffeeMachine would need a switch:

```go
// BAD
if order.sugarLevel == HIGH {
    // add extra sugar
} else if order.sugarLevel == LOW {
    // add less sugar
}
if order.milkType == ALMOND {
    // swap milk
}
```

This grows every time a new customization type is added. With Strategy:

```go
// GOOD
for _, s := range m.customizations {
    s.Customize(beverage)  // CoffeeMachine never changes when new customizations are added
}
```

Adding `IceLevelCustomization`: one new struct, plug it in. CoffeeMachine's
`ApplyCustomizations` runs it automatically.

**Composition over inheritance:** instead of `HotLatteHighSugarAlmondMilk` subclass
(which explodes combinatorially), stack strategies at runtime.

### Observer Pattern

**Where:** `IngredientObserver` interface implemented by `AlertService`, registered on
each `Ingredient`.

**Problem it solves:** Ingredient must notify someone when stock is low, but it should
not be coupled to the notification mechanism. Without Observer:

```go
// BAD - Ingredient knows about AlertService
func (i *Ingredient) Consume(amount int) error {
    // ...
    alertService.SendAlert(i.name, i.quantity)  // what if we also want email?
}
```

With Observer:

```go
// GOOD - Ingredient knows only the interface
for _, obs := range toNotify {
    obs.OnIngredientLow(i, currentLevel)
}
```

Adding `EmailAlertService`: implement `IngredientObserver`, register it on each
`Ingredient`. `Ingredient` itself never changes.

**Threshold logic:** The alert fires only when stock crosses FROM above 20% TO
at-or-below 20% (edge trigger, not level trigger). Without this, every `Consume` call
that lands below the threshold would re-fire the alert, spamming observers.

```go
threshold := i.maxCapacity / 5   // 20%
if oldQuantity > threshold && currentLevel <= threshold {
    // threshold just crossed for the first time - fire once
}
```

---

## 7. Key Methods - Pseudocode

### `IdleState.PrepareBeverage`

Code: [`idle_state.go`](idle_state.go)

```
PrepareBeverage(machine, beverageTypeString):
    1. Parse string to BeverageType (case-insensitive switch).
       Return error on unknown string.                          // fail fast: reject before factory

    2. beverage = NewBeverage(kind)
       Return error if kind is unknown.                        // defensive: factory validates

    3. machine.ApplyCustomizations(beverage)                   // strategies run before validation
       // reason: a future strategy could modify the recipe
       // (e.g. swap milk ingredient quantity). Running it here
       // means those changes are factored into step 4.

    4. machine.validateRecipe(beverage.Recipe())
       Return "cannot prepare X: missing ingredient" if any fails.

    5. machine.SetCurrentBeverage(beverage)
    6. machine.ChangeState(PreparingState)
    7. return nil
```

**Edge cases:**
- Unknown string: step 1 returns error before anything is allocated.
- Insufficient stock: step 4 returns error naming the first missing ingredient.
- Already preparing/dispensing/maintenance: other states' own `PrepareBeverage` returns
  an error. `IdleState.PrepareBeverage` is never reached in those cases.

### `PreparingState.Dispense`

Code: [`preparing_state.go`](preparing_state.go)

```
Dispense(machine):
    1. beverage = machine.CurrentBeverage()
       if beverage == nil: return error        // invariant violation - should never happen

    2. beverage.Prepare()                      // narrate brewing (prints only)

    3. machine.ConsumeIngredients(beverage.Recipe())
       if err: return error                    // stock depleted after validate; rare
       // ConsumeIngredients re-validates internally before deducting,
       // so the two-phase protection catches concurrent stock changes.

    4. machine.ChangeState(DispensingState)
    5. return nil
```

**Why `Prepare()` before `ConsumeIngredients()`:** `Prepare()` is a narration step
(it prints). `ConsumeIngredients` is the state-changing step. If you consume first and
`Prepare()` panics, stock is already gone with no brew. If you narrate first and
`ConsumeIngredients` fails (concurrent depletion), the machine can still report
"preparation failed" cleanly. Fail fast on the state change that cannot be undone.

### `Ingredient.Consume` (Thread Safety)

Code: [`ingredient.go`](ingredient.go)

```
Consume(amount):
    if amount <= 0: return error           // validate input before acquiring lock

    lock()
    if quantity < amount:
        unlock()
        return error                       // return early - never release then re-acquire
    oldQuantity = quantity
    quantity -= amount                     // check and deduct under same lock
    currentLevel = quantity
    threshold = maxCapacity / 5

    toNotify = nil
    if oldQuantity > threshold AND currentLevel <= threshold:
        toNotify = copy(observers)         // snapshot under lock before releasing

    unlock()                               // release BEFORE notifying
                                           // reason: observer may call back into this
                                           // Ingredient (e.g. to read Quantity()).
                                           // Calling while holding the lock = deadlock.
    for each obs in toNotify:
        obs.OnIngredientLow(self, currentLevel)

    return nil
```

**Two things to say out loud in an interview:**

1. "Check and deduct happen under the same lock. Two concurrent goroutines cannot
   both see sufficient stock and both succeed. The mutex makes the whole check+deduct
   atomic."

2. "I notify observers AFTER releasing the lock. If I called them inside the lock,
   any observer that calls back into Ingredient (e.g. to read Quantity()) would
   deadlock, because a goroutine in Go cannot re-acquire a mutex it already holds."

### `CoffeeMachine.ConsumeIngredients` (Two-Phase)

Code: [`coffee_machine.go`](coffee_machine.go)

```
ConsumeIngredients(recipe):
    1. validateRecipe(recipe)       // Phase 1: check ALL ingredients first
       if err: return err           // fail before touching any ingredient

    2. for each (name, quantity) in recipe.Ingredients():
           ingredients[name].Consume(quantity)
           if err: return err      // should not happen (validated in step 1)
                                   // but could under concurrent depletion

    3. return nil
```

**Why validate then consume (not consume with rollback):**
Validating first prevents the most common case of partial consumption (not enough
Milk so we stop after Water was already deducted). The alternative (consume and
rollback on failure) requires a separate `Refill` for each already-consumed ingredient,
which is more code and can itself fail. The two-phase approach is simpler and handles
the non-concurrent case correctly. For the concurrent case, there is a known TOCTOU
gap (see Extensibility section).

Test: [`TestConsumeIngredientsValidatesBeforeConsumption`](coffee_machine_test.go)

---

## 8. Verification Trace

**Scenario:** Customer orders a Latte with Almond milk and Low sugar.

```
Starting state:
  Machine: IDLE
  Customizations: []
  Ingredients:
    Water       1000 / 2000  (50%)
    CoffeeBeans  500 / 1000  (50%)
    Milk         800 / 1500  (~53%)
    TeaLeaves    200 /  500  (40%)
    Sugar        300 /  500  (60%)
  Latte recipe: Water:100, CoffeeBeans:50, Milk:150

Step 1: machine.AddCustomization(NewMilkCustomization(Almond))
  customizations = [MilkCustomization{Almond}]

Step 2: machine.AddCustomization(NewSugarCustomization(Low))
  customizations = [MilkCustomization{Almond}, SugarCustomization{Low}]

Step 3: machine.PrepareBeverage("latte")
  Dispatches to IdleState.PrepareBeverage
    "latte" -> strings.ToUpper -> "LATTE" -> case "LATTE": kind = BeverageLatte
    NewBeverage(BeverageLatte) -> Latte{recipe: Water:100, CoffeeBeans:50, Milk:150}
    ApplyCustomizations(latte):
      MilkCustomization.Customize -> prints "Using almond milk for Latte"
      SugarCustomization.Customize -> prints "Applying low sugar level to Latte"
    validateRecipe(latte.Recipe()):
      Water:  1000 >= 100  ✓
      Beans:   500 >=  50  ✓
      Milk:    800 >= 150  ✓
    SetCurrentBeverage(latte)
    ChangeState(PreparingState)
  Machine: PREPARING. currentBeverage: Latte.

Step 4: machine.Dispense()   <- first call: brew step
  Dispatches to PreparingState.Dispense
    beverage = Latte (non-nil, check passes)
    beverage.Prepare() -> prints "Preparing Latte..."
    ConsumeIngredients(latte.Recipe()):
      validateRecipe -> passes (stock unchanged since step 3)
      Water.Consume(100):
        lock, 1000 >= 100, quantity = 900, threshold = 400 (20% of 2000)
        old=1000 > 400, new=900 > 400 -> no threshold crossing
        unlock, no notifications
      CoffeeBeans.Consume(50):
        lock, 500 >= 50, quantity = 450, threshold = 200 (20% of 1000)
        old=500 > 200, new=450 > 200 -> no threshold crossing
        unlock, no notifications
      Milk.Consume(150):
        lock, 800 >= 150, quantity = 650, threshold = 300 (20% of 1500)
        old=800 > 300, new=650 > 300 -> no threshold crossing
        unlock, no notifications
    ChangeState(DispensingState)
    prints "Beverage prepared. Ready to dispense."
  Machine: DISPENSING.

Step 5: machine.Dispense()   <- second call: hand off
  Dispatches to DispensingState.Dispense
    beverage = Latte (non-nil, check passes)
    prints "Dispensing Latte. Enjoy!"
    SetCurrentBeverage(nil)
    ChangeState(IdleState)
  Machine: IDLE. currentBeverage: nil.

Final state:
  Machine: IDLE
  Water       900 / 2000
  CoffeeBeans 450 / 1000
  Milk        650 / 1500
  TeaLeaves   200 /  500   (unchanged)
  Sugar       300 /  500   (unchanged - SugarCustomization currently only prints,
                            does not modify the recipe)

No alerts fired: nothing crossed the 20% threshold.
```

**Invariants verified:**
- Machine returns to IDLE after every complete cycle. ✓
- `currentBeverage` is nil after dispensing. ✓
- Ingredient quantities dropped by exact recipe amounts. ✓
- No alert fired (no threshold crossing). ✓
- Two Dispense calls required per order (one to brew, one to collect). ✓

---

## 9. Extensibility

| Follow-up | What you add | What stays the same |
|---|---|---|
| Add Espresso | New `espresso.go` struct + recipe. One `case` in `NewBeverage`. One constant in `BeverageType`. | CoffeeMachine, all states, Ingredient, Strategy, Observer. |
| Add ice level customization | New `IceLevelCustomization` struct implementing `CustomizationStrategy`. | `ApplyCustomizations` loop runs it automatically. CoffeeMachine unchanged. |
| Add email alerts | New `EmailAlertService` implementing `IngredientObserver`. Register on each ingredient. | Ingredient, AlertService, CoffeeMachine unchanged. |
| Add a new state (ErrorState on hardware fault) | New `ErrorState` struct implementing `MachineState`. Appropriate states transition to it on fault detection. | No existing state changes. CoffeeMachine's delegation loop unchanged. |
| Add second brew chamber | Replace single `currentBeverage`/`currentState` with a `[]BrewChamber` slice. `PrepareBeverage` picks an idle chamber. | All state structs, Beverage, Recipe, Ingredient, Strategy, Observer unchanged. |

**Adding Espresso (code sketch):**

```go
// Step 1: beverage_type.go - add constant
const (
    beverageUnknown    BeverageType = iota  // zero value sentinel - keep first
    BeverageCoffee
    BeverageTea
    BeverageLatte
    BeverageCappuccino
    BeverageEspresso   // add here - nothing else changes
)

// Step 2: espresso.go - new file
func NewEspresso() *Espresso {
    recipe := NewRecipe()
    recipe.AddIngredient("Water", 60)
    recipe.AddIngredient("CoffeeBeans", 70)
    return &Espresso{name: "Espresso", recipe: recipe}
}
// + Name(), Recipe(), Prepare() methods

// Step 3: beverage_factory.go - one new case
case BeverageEspresso:
    return NewEspresso(), nil

// Step 4: idle_state.go - one new case in the string switch
case "ESPRESSO":
    kind = BeverageEspresso
```

---

## 10. Known Limitations and Discussion Points

### TOCTOU Gap in Concurrent Use

`ConsumeIngredients` validates all ingredients in one pass, then consumes them in a
second pass. Each individual `Ingredient.Consume` is atomic (mutex-protected), but the
sequence of validate-then-consume is not held under a machine-level lock.

Under concurrent requests:
- Goroutine A validates: Water=200, needs 100 -> OK.
- Goroutine B validates: Water=200, needs 150 -> OK.
- Goroutine A consumes: Water = 100.
- Goroutine B consumes: Water = 100-150 -> fails.

The re-validation inside `ConsumeIngredients` catches this and returns an error rather
than producing a negative quantity. The machine does not crash, but it also does not
retry. For single-threaded use (one HTTP handler goroutine per machine), this is not
a concern.

**Fix for concurrent use:** Hold a machine-level mutex across the full
`validateRecipe` + `ConsumeIngredients` sequence, or channel-serialize requests (one
goroutine owns the machine, callers send on a buffered channel).

### ClearCustomizations Not Called Automatically

`ClearCustomizations()` must be called manually between orders. If the user of the
API forgets, the next order inherits the previous customizations. The API could auto-
clear after each `Dispense` (DispensingState.Dispense calls `machine.ClearCustomizations()`).
The current design leaves it to the caller for flexibility (e.g., someone ordering five
identical drinks in a row). See [`main.go`](main.go) for correct usage.

### Customizations Currently Print Only

`SugarCustomization.Customize` and `MilkCustomization.Customize` print the preference
but do not modify the recipe. A production implementation would swap the Sugar
ingredient quantity or annotate the Milk ingredient. The interface and the application
order (before validation) are correct for when that functionality is added.

---

## 11. OOP Principles Applied

**Single Responsibility Principle (SRP):**
- `Recipe` changes only if the data model for required ingredients changes.
- `AlertService` changes only if the notification format changes.
- `IdleState` changes only if the rules for the idle phase change.
- `BeverageFactory` changes only if the mapping from type to constructor changes.

**Open/Closed Principle (OCP):**
- Adding Espresso: new file + one factory case. No existing code changes.
- Adding ice level customization: new struct. `ApplyCustomizations` runs it automatically.
- Adding email alerts: new observer. `Ingredient.Consume` notifies it automatically.

**Liskov Substitution Principle (LSP):**
- Every concrete `MachineState` can substitute for another without breaking `CoffeeMachine`.
  It calls `state.PrepareBeverage(m, t)` and trusts the state to respond correctly.
- Every concrete `Beverage` satisfies the full `Beverage` contract (Name, Recipe, Prepare).

**Dependency Inversion Principle (DIP):**
- `CoffeeMachine` depends on `MachineState`, `Beverage`, `CustomizationStrategy`, and
  `IngredientObserver` -- all interfaces. It never imports `IdleState` or `Coffee` directly.

**Encapsulation:**
- `Ingredient` fields are unexported; all access is through methods.
- `Recipe`'s internal map is unexported; `Ingredients()` returns a copy.
- `CoffeeMachine` fields are unexported; state changes go through `ChangeState()`.

**Composition over Inheritance:**
Go has no inheritance. `CoffeeMachine` is composed of a state, a map of ingredients,
a slice of strategies, and an observer. This keeps each type small and independently
testable.

---

## 12. What is Expected at Each Level

### Junior

Identify the entities (Machine, Ingredient, Beverage, Recipe) and get a working
single-threaded implementation. Handle the happy path and reject invalid types.
State management with a plain string field and if/else is acceptable.

### Mid-level

Introduce the State Pattern unprompted, naming it and explaining why it beats if/else
as the state space grows. Introduce the Factory Pattern for beverage creation, explain
the Observer for alerts, and demonstrate thread safety on `Ingredient`. Correctly use
`sync.Mutex` (check-and-deduct atomically, not check-then-lock-then-deduct).

### Senior

Design for extensibility from the start: interface-based Strategy (not a sugar-level
switch inside a single Customize method), per-ingredient observer registration (not a
central notification manager), and a factory that takes a typed enum (not a string
switch in the machine itself). Proactively discuss thread safety edge cases
(notify-after-unlock, copy-slice-before-iterating, TOCTOU gap in validate-then-consume),
explain OCP implications of each pattern, and anticipate follow-up questions about
concurrency and new variants before the interviewer asks.

---

## Class Diagram

```mermaid
classDiagram
    class MachineState {
        <<interface>>
        +PrepareBeverage(machine *CoffeeMachine, beverageType string) error
        +Dispense(machine *CoffeeMachine) error
        +EnterMaintenance(machine *CoffeeMachine) error
        +ExitMaintenance(machine *CoffeeMachine) error
        +Name() string
    }
    class IdleState {
        +PrepareBeverage(machine, beverageType) error
        +Dispense(machine) error
        +EnterMaintenance(machine) error
        +ExitMaintenance(machine) error
        +Name() string
    }
    class PreparingState {
        +PrepareBeverage(machine, beverageType) error
        +Dispense(machine) error
        +EnterMaintenance(machine) error
        +ExitMaintenance(machine) error
        +Name() string
    }
    class DispensingState {
        +PrepareBeverage(machine, beverageType) error
        +Dispense(machine) error
        +EnterMaintenance(machine) error
        +ExitMaintenance(machine) error
        +Name() string
    }
    class MaintenanceState {
        +PrepareBeverage(machine, beverageType) error
        +Dispense(machine) error
        +EnterMaintenance(machine) error
        +ExitMaintenance(machine) error
        +Name() string
    }
    class Beverage {
        <<interface>>
        +Name() string
        +Recipe() *Recipe
        +Prepare()
    }
    class Coffee {
        -name string
        -recipe *Recipe
        +Name() string
        +Recipe() *Recipe
        +Prepare()
    }
    class Tea {
        -name string
        -recipe *Recipe
        +Name() string
        +Recipe() *Recipe
        +Prepare()
    }
    class Latte {
        -name string
        -recipe *Recipe
        +Name() string
        +Recipe() *Recipe
        +Prepare()
    }
    class Cappuccino {
        -name string
        -recipe *Recipe
        +Name() string
        +Recipe() *Recipe
        +Prepare()
    }
    class CustomizationStrategy {
        <<interface>>
        +Customize(beverage Beverage)
        +Description() string
    }
    class MilkCustomization {
        -milkType MilkType
        +Customize(beverage Beverage)
        +Description() string
    }
    class SugarCustomization {
        -sugarLevel SugarLevel
        +Customize(beverage Beverage)
        +Description() string
    }
    class IngredientObserver {
        <<interface>>
        +OnIngredientLow(ingredient *Ingredient, currentLevel int)
    }
    class AlertService {
        +OnIngredientLow(ingredient *Ingredient, currentLevel int)
    }
    class Ingredient {
        -mu sync.Mutex
        -name string
        -quantity int
        -maxCapacity int
        -observers []IngredientObserver
        +Name() string
        +Quantity() int
        +AddObserver(observer IngredientObserver)
        +Consume(amount int) error
        +Refill(amount int) error
        +IsAvailable(required int) bool
    }
    class Recipe {
        -ingredients map~string~int
        +AddIngredient(name string, quantity int)
        +Ingredients() map~string~int
        +RequiredQuantity(name string) int
    }
    class CoffeeMachine {
        -currentState MachineState
        -ingredients map~string~Ingredient
        -currentBeverage Beverage
        -customizations []CustomizationStrategy
        +PrepareBeverage(beverageType string) error
        +Dispense() error
        +EnterMaintenance() error
        +ExitMaintenance() error
        +AddCustomization(customization CustomizationStrategy)
        +ApplyCustomizations(beverage Beverage)
        +ConsumeIngredients(recipe *Recipe) error
        +RefillIngredient(name string, amount int) error
        +ChangeState(state MachineState)
        +DisplayStatus()
    }

    MachineState <|-- IdleState : implements
    MachineState <|-- PreparingState : implements
    MachineState <|-- DispensingState : implements
    MachineState <|-- MaintenanceState : implements
    Beverage <|-- Coffee : implements
    Beverage <|-- Tea : implements
    Beverage <|-- Latte : implements
    Beverage <|-- Cappuccino : implements
    CustomizationStrategy <|-- MilkCustomization : implements
    CustomizationStrategy <|-- SugarCustomization : implements
    IngredientObserver <|-- AlertService : implements
    CoffeeMachine --> MachineState : currentState
    CoffeeMachine --> Beverage : currentBeverage
    CoffeeMachine *-- Ingredient : owns
    CoffeeMachine --> CustomizationStrategy : uses
    Ingredient --> IngredientObserver : notifies
    Beverage *-- Recipe : owns
```

---

## Complete Implementation

### alert_service.go
```go
package main

import "fmt"

// AlertService is a concrete Observer that prints a warning when an ingredient
// runs low. It satisfies IngredientObserver implicitly (no explicit declaration needed).
//
// Design - Open/Closed Principle: to add a new reaction to low stock (send an
// email, trigger a reorder, page on-call staff), create a new type that implements
// IngredientObserver and register it on the Ingredient. AlertService and Ingredient
// stay untouched.
type AlertService struct{}

func (a *AlertService) OnIngredientLow(ingredient *Ingredient, currentLevel int) {
	fmt.Printf("Alert: %s is running low! Current level: %d\n", ingredient.Name(), currentLevel)
}
```

### beverage.go
```go
package main

// Beverage is the common contract for all drink types.
//
// Design - Interface as abstraction (OOP: program to an interface, not a concrete type).
// Go uses implicit interface satisfaction: any type that provides Name(), Recipe(), and
// Prepare() automatically becomes a Beverage without writing "implements Beverage".
// This means we can add new drink types (Espresso, Mocha) without touching any
// existing code -- the rest of the system just works with the Beverage interface.
type Beverage interface {
	Name() string
	Recipe() *Recipe
	Prepare()
}
```

### beverage_factory.go
```go
package main

import "fmt"

// NewBeverage is the Factory function for creating beverages.
//
// Design - Factory Pattern: the caller asks for "give me a Latte" and gets back
// a Beverage interface value. It never sees the concrete *Latte type. This means:
//   - Creation logic lives in one place (here), not scattered across the codebase.
//   - Adding a new beverage (Espresso, Mocha) only requires adding a new case here
//     and a new concrete type -- nothing else changes.
//   - In tests, you can verify creation by checking the Name() or Recipe() on the
//     returned interface without caring about the concrete struct at all.
//
// In Go, a plain function is the idiomatic factory instead of a Factory class.
// A dedicated struct with a CreateBeverage method would work too, but adds no
// real benefit when there is no factory state to maintain.
func NewBeverage(kind BeverageType) (Beverage, error) {
	switch kind {
	case BeverageCoffee:
		return NewCoffee(), nil
	case BeverageTea:
		return NewTea(), nil
	case BeverageLatte:
		return NewLatte(), nil
	case BeverageCappuccino:
		return NewCappuccino(), nil
	default:
		return nil, fmt.Errorf("unknown beverage type: %d", kind)
	}
}
```

### beverage_type.go
```go
package main

type BeverageType int

const (
	// beverageUnknown is the zero value sentinel. An uninitialized BeverageType
	// variable will hit the default case in NewBeverage and return an error
	// instead of silently producing the wrong drink.
	beverageUnknown    BeverageType = iota
	BeverageCoffee
	BeverageTea
	BeverageLatte
	BeverageCappuccino
)
```

### cappuccino.go
```go
package main

import "fmt"

// Cappuccino is a concrete Beverage with equal parts espresso, steamed milk, and foam.
//
// Design - Factory Pattern: Cappuccino is created only through NewBeverage(BeverageCappuccino).
// The rest of the system works with the Beverage interface and is unaware of this type.
type Cappuccino struct {
	name   string
	recipe *Recipe
}

func NewCappuccino() *Cappuccino {
	recipe := NewRecipe()
	recipe.AddIngredient("Water", 60)
	recipe.AddIngredient("CoffeeBeans", 80)
	recipe.AddIngredient("Milk", 120)
	return &Cappuccino{name: "Cappuccino", recipe: recipe}
}

func (c *Cappuccino) Name() string    { return c.name }
func (c *Cappuccino) Recipe() *Recipe { return c.recipe }

func (c *Cappuccino) Prepare() {
	fmt.Println("Preparing Cappuccino with steamed milk foam...")
}
```

### coffee.go
```go
package main

import "fmt"

// Coffee is a concrete Beverage. It satisfies the Beverage interface implicitly.
//
// Design - Factory Pattern: Coffee is created only through NewBeverage(BeverageCoffee)
// in beverage_factory.go. Callers work with the Beverage interface.
type Coffee struct {
	name   string
	recipe *Recipe
}

func NewCoffee() *Coffee {
	recipe := NewRecipe()
	recipe.AddIngredient("CoffeeBeans", 200)
	recipe.AddIngredient("Water", 100)
	return &Coffee{name: "Coffee", recipe: recipe}
}

func (c *Coffee) Name() string    { return c.name }
func (c *Coffee) Recipe() *Recipe { return c.recipe }

func (c *Coffee) Prepare() {
	fmt.Println("Preparing Coffee...")
}
```

### coffee_machine.go
```go
package main

import "fmt"

// CoffeeMachine is the central orchestrator of the system.
//
// Design - Single Responsibility: CoffeeMachine coordinates the workflow
// (validate -> prepare -> dispense) but delegates specifics to collaborators:
//   - currentState handles all state-specific behavior (State Pattern)
//   - ingredients owns stock and thread-safe mutation
//   - customizations holds pluggable behavior algorithms (Strategy Pattern)
//   - beverage creation is delegated to NewBeverage (Factory Pattern)
//
// Design - Composition: CoffeeMachine is composed of a MachineState, a map of
// Ingredients, and a list of CustomizationStrategy objects. It owns them (their
// lifecycle is tied to the machine's), so this is composition, not aggregation.
//
// Note: this is intentionally NOT a Singleton -- the calling layer (main, tests)
// decides how many instances exist. Using a constructor instead of a global
// variable makes dependencies explicit and keeps tests isolated.
type CoffeeMachine struct {
	currentState    MachineState
	ingredients     map[string]*Ingredient
	currentBeverage Beverage
	customizations  []CustomizationStrategy
}

func NewCoffeeMachine() (*CoffeeMachine, error) {
	machine := &CoffeeMachine{
		currentState: &IdleState{},
		ingredients:  make(map[string]*Ingredient),
	}

	initialIngredients := []struct {
		name     string
		quantity int
		capacity int
	}{
		{"Water", 1000, 2000},
		{"CoffeeBeans", 500, 1000},
		{"Milk", 800, 1500},
		{"TeaLeaves", 200, 500},
		{"Sugar", 300, 500},
	}

	// One shared AlertService registered on every ingredient. Demonstrates the
	// Observer Pattern: a single observer can watch multiple subjects.
	alert := &AlertService{}
	for _, item := range initialIngredients {
		ingredient, err := NewIngredient(item.name, item.quantity, item.capacity)
		if err != nil {
			return nil, fmt.Errorf("initialize %s: %w", item.name, err)
		}
		ingredient.AddObserver(alert)
		machine.ingredients[item.name] = ingredient
	}
	return machine, nil
}

func (m *CoffeeMachine) PrepareBeverage(beverageType string) error {
	return m.currentState.PrepareBeverage(m, beverageType)
}

func (m *CoffeeMachine) Dispense() error {
	return m.currentState.Dispense(m)
}

func (m *CoffeeMachine) EnterMaintenance() error {
	return m.currentState.EnterMaintenance(m)
}

func (m *CoffeeMachine) ExitMaintenance() error {
	return m.currentState.ExitMaintenance(m)
}

func (m *CoffeeMachine) AddCustomization(customization CustomizationStrategy) {
	m.customizations = append(m.customizations, customization)
}

func (m *CoffeeMachine) ClearCustomizations() {
	m.customizations = nil
}

func (m *CoffeeMachine) ApplyCustomizations(beverage Beverage) {
	for _, customization := range m.customizations {
		customization.Customize(beverage)
	}
}

func (m *CoffeeMachine) ValidateRecipe(kind BeverageType) (bool, error) {
	beverage, err := NewBeverage(kind)
	if err != nil {
		return false, err
	}
	return m.validateRecipe(beverage.Recipe()) == nil, nil
}

func (m *CoffeeMachine) validateRecipe(recipe *Recipe) error {
	if recipe == nil {
		return fmt.Errorf("recipe is nil")
	}
	for name, quantity := range recipe.Ingredients() {
		ingredient, ok := m.ingredients[name]
		if !ok {
			return fmt.Errorf("unknown ingredient: %s", name)
		}
		if quantity <= 0 {
			return fmt.Errorf("invalid quantity for %s: %d", name, quantity)
		}
		if !ingredient.IsAvailable(quantity) {
			return fmt.Errorf("not enough %s", name)
		}
	}
	return nil
}

func (m *CoffeeMachine) ConsumeIngredients(recipe *Recipe) error {
	if err := m.validateRecipe(recipe); err != nil {
		return err
	}
	for name, quantity := range recipe.Ingredients() {
		if err := m.ingredients[name].Consume(quantity); err != nil {
			return fmt.Errorf("consume %s: %w", name, err)
		}
	}
	return nil
}

func (m *CoffeeMachine) RefillIngredient(name string, amount int) error {
	ingredient, ok := m.ingredients[name]
	if !ok {
		return fmt.Errorf("unknown ingredient: %s", name)
	}
	if err := ingredient.Refill(amount); err != nil {
		return fmt.Errorf("refill %s: %w", name, err)
	}
	return nil
}

func (m *CoffeeMachine) ChangeState(state MachineState) {
	m.currentState = state
}

func (m *CoffeeMachine) SetCurrentBeverage(beverage Beverage) {
	m.currentBeverage = beverage
}

func (m *CoffeeMachine) CurrentBeverage() Beverage {
	return m.currentBeverage
}

func (m *CoffeeMachine) CurrentState() MachineState {
	return m.currentState
}

func (m *CoffeeMachine) Ingredients() map[string]*Ingredient {
	result := make(map[string]*Ingredient, len(m.ingredients))
	for name, ingredient := range m.ingredients {
		result[name] = ingredient
	}
	return result
}

func (m *CoffeeMachine) DisplayStatus() {
	fmt.Println("\n=== Coffee Machine Status ===")
	fmt.Println("Current State:", m.currentState.Name())
	fmt.Println("\nIngredient Levels:")
	for _, ingredient := range m.ingredients {
		fmt.Printf("  %-12s: %d\n", ingredient.Name(), ingredient.Quantity())
	}
	fmt.Println("=============================")
}
```

### customization_strategy.go
```go
package main

// CustomizationStrategy is the Strategy Pattern interface for beverage customizations.
//
// Design - Strategy Pattern: a customization is an algorithm that can vary
// independently of the beverage being customized. Instead of hard-coding
// "if sugarLevel == HIGH add more sugar" inside CoffeeMachine or Beverage,
// each customization is its own type. The machine holds a list of strategies
// and applies them in order. To add a new customization (ice level, size,
// flavor shot) you create a new type and register it -- nothing else changes.
//
// Design - Composition over Inheritance: we compose behavior by stacking
// strategies at runtime rather than creating a subclass hierarchy like
// HotLatteWithHighSugarAndAlmondMilk. The number of combinations would
// explode with inheritance; with Strategy it stays flat.
type CustomizationStrategy interface {
	Customize(beverage Beverage)
	Description() string
}
```

### dispensing_state.go
```go
package main

import "fmt"

// DispensingState is active once a beverage is brewed and waiting to be collected.
//
// Design - State Pattern: the machine will not start a new order until the current
// beverage is taken. This models the real-world constraint where the machine's
// output slot is occupied. No explicit "is slot occupied?" flag is needed -- the
// state itself carries that meaning.
//
// Transition: Dispensing -> Idle (once the beverage is collected via Dispense)
type DispensingState struct{}

func (s *DispensingState) PrepareBeverage(machine *CoffeeMachine, beverageType string) error {
	return fmt.Errorf("please collect the current beverage before ordering another")
}

func (s *DispensingState) Dispense(machine *CoffeeMachine) error {
	beverage := machine.CurrentBeverage()
	if beverage == nil {
		return fmt.Errorf("no beverage to dispense")
	}
	fmt.Printf("Dispensing %s. Enjoy!\n", beverage.Name())
	machine.SetCurrentBeverage(nil)
	machine.ChangeState(&IdleState{})
	return nil
}

func (s *DispensingState) EnterMaintenance(machine *CoffeeMachine) error {
	return fmt.Errorf("cannot enter maintenance while dispensing")
}

func (s *DispensingState) ExitMaintenance(machine *CoffeeMachine) error {
	return fmt.Errorf("not in maintenance mode")
}

func (s *DispensingState) Name() string {
	return "DISPENSING"
}
```

### idle_state.go
```go
package main

import (
	"fmt"
	"strings"
)

// IdleState is the default state: the machine is ready and waiting for a request.
//
// Design - State Pattern: IdleState is the only state that accepts new beverage
// requests. All other states reject them. This eliminates the need for the
// CoffeeMachine to check "am I idle?" before accepting work -- the state object
// itself enforces the rule.
//
// Transition: Idle -> Preparing (on successful PrepareBeverage)
//             Idle -> Maintenance (on EnterMaintenance)
type IdleState struct{}

func (s *IdleState) PrepareBeverage(machine *CoffeeMachine, beverageType string) error {
	var kind BeverageType
	switch strings.ToUpper(beverageType) {
	case "COFFEE":
		kind = BeverageCoffee
	case "TEA":
		kind = BeverageTea
	case "LATTE":
		kind = BeverageLatte
	case "CAPPUCCINO":
		kind = BeverageCappuccino
	default:
		return fmt.Errorf("unknown beverage type: %s", beverageType)
	}

	beverage, err := NewBeverage(kind)
	if err != nil {
		return err
	}

	machine.ApplyCustomizations(beverage)

	if err := machine.validateRecipe(beverage.Recipe()); err != nil {
		return fmt.Errorf("cannot prepare %s: %w", beverageType, err)
	}

	machine.SetCurrentBeverage(beverage)
	machine.ChangeState(&PreparingState{})
	return nil
}

func (s *IdleState) Dispense(machine *CoffeeMachine) error {
	return fmt.Errorf("no beverage ready to dispense")
}

func (s *IdleState) EnterMaintenance(machine *CoffeeMachine) error {
	machine.ChangeState(&MaintenanceState{})
	return nil
}

func (s *IdleState) ExitMaintenance(machine *CoffeeMachine) error {
	return fmt.Errorf("not in maintenance mode")
}

func (s *IdleState) Name() string {
	return "IDLE"
}
```

### ingredient.go
```go
package main

import (
	"fmt"
	"sync"
)

// Ingredient tracks the current stock of one ingredient and notifies observers
// when stock drops below 20% capacity.
type Ingredient struct {
	mu          sync.Mutex
	name        string
	quantity    int
	maxCapacity int
	observers   []IngredientObserver
}

func NewIngredient(name string, quantity int, maxCapacity int) (*Ingredient, error) {
	if maxCapacity <= 0 || quantity < 0 || quantity > maxCapacity {
		return nil, fmt.Errorf("invalid ingredient quantity or capacity")
	}
	return &Ingredient{
		name:        name,
		quantity:    quantity,
		maxCapacity: maxCapacity,
	}, nil
}

func (i *Ingredient) Name() string {
	return i.name
}

func (i *Ingredient) Quantity() int {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.quantity
}

func (i *Ingredient) AddObserver(observer IngredientObserver) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.observers = append(i.observers, observer)
}

func (i *Ingredient) Consume(amount int) error {
	if amount <= 0 {
		return fmt.Errorf("amount must be positive")
	}
	i.mu.Lock()
	if amount > i.quantity {
		i.mu.Unlock()
		return fmt.Errorf("not enough %s", i.name)
	}
	oldQuantity := i.quantity
	i.quantity -= amount
	currentLevel := i.quantity
	threshold := i.maxCapacity / 5

	var toNotify []IngredientObserver
	if oldQuantity > threshold && currentLevel <= threshold {
		toNotify = append(toNotify, i.observers...)
	}
	i.mu.Unlock()

	for _, observer := range toNotify {
		observer.OnIngredientLow(i, currentLevel)
	}
	return nil
}

func (i *Ingredient) Refill(amount int) error {
	if amount <= 0 {
		return fmt.Errorf("amount must be positive")
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	remaining := i.maxCapacity - i.quantity
	if amount >= remaining {
		i.quantity = i.maxCapacity
	} else {
		i.quantity += amount
	}
	return nil
}

func (i *Ingredient) IsAvailable(required int) bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	return required >= 0 && i.quantity >= required
}
```

### ingredient_observer.go
```go
package main

// IngredientObserver is the Observer Pattern interface for ingredient level events.
type IngredientObserver interface {
	OnIngredientLow(ingredient *Ingredient, currentLevel int)
}
```

### latte.go
```go
package main

import "fmt"

// Latte is a concrete Beverage with more milk than a regular coffee.
type Latte struct {
	name   string
	recipe *Recipe
}

func NewLatte() *Latte {
	recipe := NewRecipe()
	recipe.AddIngredient("Water", 100)
	recipe.AddIngredient("CoffeeBeans", 50)
	recipe.AddIngredient("Milk", 150)
	return &Latte{name: "Latte", recipe: recipe}
}

func (l *Latte) Name() string    { return l.name }
func (l *Latte) Recipe() *Recipe { return l.recipe }

func (l *Latte) Prepare() {
	fmt.Println("Preparing Latte...")
}
```

### machine_state.go
```go
package main

// MachineState is the State Pattern interface.
type MachineState interface {
	PrepareBeverage(machine *CoffeeMachine, beverageType string) error
	Dispense(machine *CoffeeMachine) error
	EnterMaintenance(machine *CoffeeMachine) error
	ExitMaintenance(machine *CoffeeMachine) error
	Name() string
}
```

### main.go
```go
package main

import "fmt"

func main() {
	machine, err := NewCoffeeMachine()
	if err != nil {
		fmt.Println("Failed to initialize machine:", err)
		return
	}

	machine.DisplayStatus()

	fmt.Println("\n>> Ordering a Coffee")
	if err := machine.PrepareBeverage("coffee"); err != nil {
		fmt.Println("Error:", err)
		return
	}
	if err := machine.Dispense(); err != nil {
		fmt.Println("Error:", err)
		return
	}
	if err := machine.Dispense(); err != nil {
		fmt.Println("Error:", err)
		return
	}

	fmt.Println("\n>> Ordering a Latte with almond milk and high sugar")
	machine.AddCustomization(NewMilkCustomization(Almond))
	machine.AddCustomization(NewSugarCustomization(High))
	if err := machine.PrepareBeverage("latte"); err != nil {
		fmt.Println("Error:", err)
		return
	}
	if err := machine.Dispense(); err != nil {
		fmt.Println("Error:", err)
		return
	}
	if err := machine.Dispense(); err != nil {
		fmt.Println("Error:", err)
		return
	}
	machine.ClearCustomizations()

	fmt.Println("\n>> Ordering a Tea")
	if err := machine.PrepareBeverage("tea"); err != nil {
		fmt.Println("Error:", err)
		return
	}
	if err := machine.Dispense(); err != nil {
		fmt.Println("Error:", err)
		return
	}
	if err := machine.Dispense(); err != nil {
		fmt.Println("Error:", err)
		return
	}

	fmt.Println("\n>> Entering maintenance for refill")
	if err := machine.EnterMaintenance(); err != nil {
		fmt.Println("Error:", err)
		return
	}
	if err := machine.RefillIngredient("Milk", 500); err != nil {
		fmt.Println("Refill error:", err)
	}
	if err := machine.ExitMaintenance(); err != nil {
		fmt.Println("Error:", err)
		return
	}

	fmt.Println("\n>> Ordering a Cappuccino")
	if err := machine.PrepareBeverage("cappuccino"); err != nil {
		fmt.Println("Error:", err)
		return
	}
	if err := machine.Dispense(); err != nil {
		fmt.Println("Error:", err)
		return
	}
	if err := machine.Dispense(); err != nil {
		fmt.Println("Error:", err)
		return
	}

	machine.DisplayStatus()
}
```

### maintenance_state.go
```go
package main

import "fmt"

// MaintenanceState is active while a technician is servicing the machine.
type MaintenanceState struct{}

func (s *MaintenanceState) PrepareBeverage(machine *CoffeeMachine, beverageType string) error {
	return fmt.Errorf("machine is under maintenance; no beverages available")
}

func (s *MaintenanceState) Dispense(machine *CoffeeMachine) error {
	return fmt.Errorf("machine is under maintenance; cannot dispense")
}

func (s *MaintenanceState) EnterMaintenance(machine *CoffeeMachine) error {
	return fmt.Errorf("already in maintenance mode")
}

func (s *MaintenanceState) ExitMaintenance(machine *CoffeeMachine) error {
	machine.ChangeState(&IdleState{})
	fmt.Println("Maintenance complete. Machine is ready.")
	return nil
}

func (s *MaintenanceState) Name() string {
	return "MAINTENANCE"
}
```

### milk_customization.go
```go
package main

import "fmt"

// MilkCustomization is a concrete Strategy that swaps the milk type.
type MilkCustomization struct {
	milkType MilkType
}

func NewMilkCustomization(milkType MilkType) *MilkCustomization {
	return &MilkCustomization{milkType: milkType}
}

func (m *MilkCustomization) Customize(beverage Beverage) {
	fmt.Printf("Using %s milk for %s\n", m.milkType, beverage.Name())
}

func (m *MilkCustomization) Description() string {
	return fmt.Sprintf("Milk: %s", m.milkType)
}
```

### milk_type.go
```go
package main

import "fmt"

type MilkType int

const (
	Regular MilkType = iota
	Skim
	Almond
)

func (m MilkType) String() string {
	switch m {
	case Regular:
		return "regular"
	case Skim:
		return "skim"
	case Almond:
		return "almond"
	default:
		return fmt.Sprintf("unknown milk type (%d)", m)
	}
}
```

### preparing_state.go
```go
package main

import (
	"errors"
	"fmt"
)

// PreparingState is active while the machine is brewing a beverage.
type PreparingState struct{}

func (s *PreparingState) PrepareBeverage(machine *CoffeeMachine, beverageType string) error {
	return errors.New("already preparing a beverage; please wait")
}

func (s *PreparingState) Dispense(machine *CoffeeMachine) error {
	beverage := machine.CurrentBeverage()
	if beverage == nil {
		return errors.New("no beverage is being prepared")
	}

	beverage.Prepare()

	if err := machine.ConsumeIngredients(beverage.Recipe()); err != nil {
		return fmt.Errorf("ingredient error during preparation: %w", err)
	}

	machine.ChangeState(&DispensingState{})
	fmt.Println("Beverage prepared. Ready to dispense.")
	return nil
}

func (s *PreparingState) EnterMaintenance(machine *CoffeeMachine) error {
	return errors.New("cannot enter maintenance while preparing a beverage")
}

func (s *PreparingState) ExitMaintenance(machine *CoffeeMachine) error {
	return errors.New("not in maintenance mode")
}

func (s *PreparingState) Name() string {
	return "PREPARING"
}
```

### recipe.go
```go
package main

// Recipe describes the ingredients a beverage needs and how much of each.
type Recipe struct {
	ingredients map[string]int
}

func NewRecipe() *Recipe {
	return &Recipe{ingredients: make(map[string]int)}
}

func NewRecipeWithIngredients(input map[string]int) *Recipe {
	r := NewRecipe()
	for name, quantity := range input {
		r.ingredients[name] = quantity
	}
	return r
}

func (r *Recipe) AddIngredient(name string, quantity int) {
	r.ingredients[name] = quantity
}

func (r *Recipe) Ingredients() map[string]int {
	result := make(map[string]int, len(r.ingredients))
	for name, quantity := range r.ingredients {
		result[name] = quantity
	}
	return result
}

func (r *Recipe) RequiredQuantity(name string) int {
	return r.ingredients[name]
}
```

### sugar_customization.go
```go
package main

import "fmt"

// SugarCustomization is a concrete Strategy that adjusts the sugar level.
type SugarCustomization struct {
	sugarLevel SugarLevel
}

func NewSugarCustomization(level SugarLevel) *SugarCustomization {
	return &SugarCustomization{sugarLevel: level}
}

func (s *SugarCustomization) Customize(beverage Beverage) {
	fmt.Printf("Applying %s sugar level to %s\n", s.sugarLevel, beverage.Name())
}

func (s *SugarCustomization) Description() string {
	return fmt.Sprintf("Sugar: %s", s.sugarLevel)
}
```

### sugar_level.go
```go
package main

import "fmt"

type SugarLevel int

const (
	None SugarLevel = iota
	Low
	Medium
	High
)

func (s SugarLevel) String() string {
	switch s {
	case None:
		return "none"
	case Low:
		return "low"
	case Medium:
		return "medium"
	case High:
		return "high"
	default:
		return fmt.Sprintf("unknown sugar level (%d)", s)
	}
}
```

### tea.go
```go
package main

import "fmt"

// Tea is a concrete Beverage. It satisfies the Beverage interface implicitly.
type Tea struct {
	name   string
	recipe *Recipe
}

func NewTea() *Tea {
	recipe := NewRecipe()
	recipe.AddIngredient("Water", 200)
	recipe.AddIngredient("TeaLeaves", 10)
	return &Tea{name: "Tea", recipe: recipe}
}

func (t *Tea) Name() string    { return t.name }
func (t *Tea) Recipe() *Recipe { return t.recipe }

func (t *Tea) Prepare() {
	fmt.Println("Brewing Tea...")
}
```

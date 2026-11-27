# Coffee Machine LLD

## Understanding the Problem

Design a coffee machine system that accepts user drink requests, validates ingredient stock, prepares beverages, and dispenses them to the customer. The machine must also alert staff when any ingredient falls below a low-stock threshold, support customizations (sugar level and milk type), and handle a maintenance mode that takes the machine out of service.

The core design challenge is that the machine behaves fundamentally differently depending on what it is currently doing. When idle it accepts new orders; when preparing it refuses them; when in maintenance it refuses everything. Implementing this cleanly without a tangled ball of if/else checks requires the State Pattern. The secondary challenge is extensibility: the problem explicitly names four beverage types, three milk types, and four sugar levels today, but any realistic machine will add more. The Factory and Strategy Patterns handle extensibility at those two dimensions without requiring changes to the machine's core logic.

---

## Requirements

### Clarifying Questions

**You:** "What beverage types must the machine support initially?"
**Interviewer:** "Coffee, Tea, Cappuccino, and Latte. Assume each has a fixed recipe."

**You:** "Should a customer be able to request a drink while another is already being brewed?"
**Interviewer:** "No. The machine processes one drink at a time. Queue management is out of scope."

**You:** "What customizations are supported?"
**Interviewer:** "Sugar level (None, Low, Medium, High) and milk type (Regular, Skim, Almond). A customer may add zero or more customizations before ordering."

**You:** "What happens when an ingredient runs out mid-brew? For example, the machine starts brewing but the last unit of milk was just consumed by a concurrent request."
**Interviewer:** "Treat ingredient validation and consumption as an atomic operation so this cannot happen. If validation passes, consumption must succeed."

**You:** "What is the low-stock alert threshold and who is notified?"
**Interviewer:** "Alert when any ingredient drops below 20% of its maximum capacity. For now, just log it to the console. Assume the system should be easy to extend to email or other channels later."

**You:** "Should maintenance mode be initiated automatically (e.g., on sensor fault) or only manually?"
**Interviewer:** "Manual only. Staff enter and exit maintenance. While in maintenance, no beverage requests are accepted and no alerts fire for new low-stock events (since the machine is offline anyway)."

**You:** "Is ingredient refilling automatic or manual?"
**Interviewer:** "Manual. Staff call a refill operation per ingredient. The refill amount is provided by the caller."

#### Final Requirements

```
Requirements:
1. Prepare Coffee, Tea, Cappuccino, and Latte based on predefined recipes.
2. Validate ingredient availability against the beverage's recipe before starting.
3. Consume the exact quantities listed in the recipe when preparation starts.
4. Ingredient check and consumption must be atomic (thread-safe, no over-consumption).
5. Alert observers when any ingredient's stock falls below 20% of its max capacity.
6. Allow zero or more customizations (sugar level, milk type) per beverage, applied before brewing.
7. Manage four operational states: Idle, Preparing, Dispensing, Maintenance.
8. Reject new prepare requests when already Preparing, Dispensing, or in Maintenance.
9. Support manual entry and exit of Maintenance mode (only allowed from Idle).
10. Support manual ingredient refilling.

Out of scope:
- Queuing multiple orders.
- Payment processing.
- Automatic fault detection or self-triggered maintenance.
- Persistent storage (order history, audit logs).
- Multi-machine coordination.
```

---

## Core Entities and Relationships

Scan the requirements for meaningful nouns and apply the filter: does this thing maintain state or enforce rules? If yes, make it a class. If no, make it a field.

| Entity | Responsibility |
|---|---|
| CoffeeMachine | Coordinates the full lifecycle: holds current state, ingredient map, active customizations, and the beverage in progress. All public operations delegate to the current state. |
| MachineState (interface) | Defines what operations are allowed in a given operational phase. Each concrete state encodes one phase's rules and transitions. |
| Ingredient | Tracks the quantity of one stocked item with thread-safe Consume, Refill, and low-stock notification. |
| Recipe | Maps ingredient names to required quantities. A passive data holder; validation against stock happens in CoffeeMachine. |
| Beverage (interface) | Abstracts over all drink types. Holds a Recipe and knows how to narrate its own preparation. |
| CustomizationStrategy (interface) | Encapsulates one customization algorithm (sugar or milk choice). CoffeeMachine applies a list of these before brewing. |
| IngredientObserver (interface) | Receives low-stock notifications. AlertService is the concrete implementation. |

```
CoffeeMachine
  |-- state: MachineState (IdleState | PreparingState | DispensingState | MaintenanceState)
  |-- ingredients: map[name]*Ingredient
  |      Ingredient
  |        |-- observers: []IngredientObserver (AlertService)
  |-- currentBeverage: Beverage (Coffee | Tea | Cappuccino | Latte)
  |      Beverage
  |        |-- recipe: Recipe
  |-- customizations: []CustomizationStrategy (SugarCustomization | MilkCustomization)
```

The main extensibility point is the `Beverage` interface. Adding a new drink requires a new struct and a new case in `NewBeverage`; nothing in `CoffeeMachine` changes.

---

## Class Design

### CoffeeMachine

CoffeeMachine is the orchestrator. It holds the ingredient inventory and delegates every user-facing operation to its current state. It deliberately knows nothing about which state comes next; that is the state's responsibility. It knows nothing about how customizations work; it just runs them. Its only reason to change is if the set of machine-level operations (Prepare, Dispense, Maintenance, Refill) changes.

| Field | Type | Purpose |
|---|---|---|
| mu | sync.Mutex | Guards state, currentBeverage, customizations for concurrent access |
| state | MachineState | Current operational state (determines what is allowed) |
| ingredients | map[string]*Ingredient | Live inventory, keyed by ingredient name constant |
| currentBeverage | Beverage | Beverage being prepared or dispensed; nil when Idle |
| customizations | []CustomizationStrategy | Customizations registered for the next beverage |
| alertService | IngredientObserver | Registered as an observer on every ingredient |

| Requirement | Method |
|---|---|
| Start a beverage | PrepareBeverage(BeverageType) error |
| Advance to next phase | Dispense() error |
| Enter maintenance | EnterMaintenance() |
| Exit maintenance | ExitMaintenance() |
| Check stock for a recipe | ValidateRecipe(*Recipe) error |
| Deduct stock | ConsumeIngredients(*Recipe) |
| Restock an ingredient | RefillIngredient(name string, amount int) |
| Add a customization | AddCustomization(CustomizationStrategy) |
| Apply all customizations | ApplyCustomizations(Beverage) |
| Clear customizations | ClearCustomizations() |
| Print status | DisplayStatus() |

```
class CoffeeMachine:
    - mu: Mutex
    - state: MachineState
    - ingredients: map[string]*Ingredient
    - currentBeverage: Beverage
    - customizations: []CustomizationStrategy
    - alertService: IngredientObserver
    + PrepareBeverage(beverageType) error
    + Dispense() error
    + EnterMaintenance()
    + ExitMaintenance()
    + ValidateRecipe(recipe) error
    + ConsumeIngredients(recipe)
    + RefillIngredient(name, amount)
    + AddCustomization(strategy)
    + ApplyCustomizations(beverage)
    + ClearCustomizations()
    + DisplayStatus()
```

### MachineState (State Pattern)

Each state type is a small struct that implements `MachineState`. It knows what is allowed in that phase and which state to transition to next. The State Pattern replaces this:

**BAD (without State Pattern):**
```go
func (m *CoffeeMachine) PrepareBeverage(t BeverageType) error {
    if m.stateStr == "IDLE" {
        // validate and transition
    } else if m.stateStr == "PREPARING" {
        return errors.New("already preparing")
    } else if m.stateStr == "MAINTENANCE" {
        return errors.New("in maintenance")
    }
    // grows without bound as states are added
}
```

**GOOD (with State Pattern):** Each state struct's `PrepareBeverage` encodes only its own rules. Adding a new state (e.g., ErrorState) adds a new file, not a new branch in every method.

```
class IdleState implements MachineState:
    + PrepareBeverage(machine, beverageType) error  // validate, create, set, transition to Preparing
    + Dispense(machine) error                       // reject: nothing prepared yet
    + EnterMaintenance(machine)                     // transition to Maintenance
    + ExitMaintenance(machine)                      // no-op: already in normal operation
    + StateName() string

class PreparingState implements MachineState:
    + PrepareBeverage(machine, beverageType) error  // reject: already preparing
    + Dispense(machine) error                       // brew, consume, transition to Dispensing
    + EnterMaintenance(machine)                     // reject: busy brewing
    + ExitMaintenance(machine)                      // no-op
    + StateName() string

class DispensingState implements MachineState:
    + PrepareBeverage(machine, beverageType) error  // reject: must dispense first
    + Dispense(machine) error                       // hand to customer, clear, transition to Idle
    + EnterMaintenance(machine)                     // reject: busy dispensing
    + ExitMaintenance(machine)                      // no-op
    + StateName() string

class MaintenanceState implements MachineState:
    + PrepareBeverage(machine, beverageType) error  // reject: machine offline
    + Dispense(machine) error                       // reject: machine offline
    + EnterMaintenance(machine)                     // no-op: already in maintenance
    + ExitMaintenance(machine)                      // transition to Idle
    + StateName() string
```

### Ingredient (Observer Subject)

Ingredient tracks the live quantity of one stocked item. It is both a data holder and an Observer subject: it notifies registered IngredientObservers when stock crosses below the 20% threshold. All mutations go through a sync.Mutex so concurrent consume calls cannot race.

| Field | Type | Purpose |
|---|---|---|
| mu | sync.Mutex | Serializes all quantity mutations |
| name | string | Ingredient identifier (matches the constant in ingredient_names.go) |
| quantity | int | Current stock |
| maxCapacity | int | Upper bound for Refill; also used to compute the low-stock percentage |
| observers | []IngredientObserver | Notified when quantity crosses below 20% |

| Requirement | Method |
|---|---|
| Deduct stock | Consume(amount int) bool |
| Restock | Refill(amount int) |
| Check availability | IsAvailable(required int) bool |
| Register observer | AddObserver(IngredientObserver) |
| Unregister observer | RemoveObserver(IngredientObserver) |

```
class Ingredient:
    - mu: Mutex
    - name: string
    - quantity: int
    - maxCapacity: int
    - observers: []IngredientObserver
    + Consume(amount) bool
    + Refill(amount)
    + IsAvailable(required) bool
    + AddObserver(observer)
    + RemoveObserver(observer)
    + Name() string
    + Quantity() int
```

### Beverage (Factory Product)

Each concrete Beverage (Coffee, Tea, Cappuccino, Latte) holds its own Recipe. The `Prepare` method narrates the physical brewing step; it never touches the inventory (CoffeeMachine validated and consumed ingredients before calling Prepare).

```
class Coffee implements Beverage:
    - name: string
    - recipe: Recipe
    + Name() string
    + Recipe() *Recipe
    + Prepare()   // prints "Brewing coffee with coffee beans..."

(Tea, Cappuccino, Latte follow the same structure with their own recipes and Prepare narration.)
```

### CustomizationStrategy (Strategy Pattern)

```
class SugarCustomization implements CustomizationStrategy:
    - sugarLevel: SugarLevel
    + Customize(beverage)   // prints chosen sugar level
    + Description() string

class MilkCustomization implements CustomizationStrategy:
    - milkType: MilkType
    + Customize(beverage)   // prints chosen milk type
    + Description() string
```

---

## Implementation

### IdleState.PrepareBeverage

**Core logic:**
1. Call `beverages.NewBeverage(beverageType)` to get the concrete Beverage with its Recipe. Return an error if the type is unknown.
2. Call `machine.ValidateRecipe(beverage.Recipe())` to check that every ingredient in the recipe is available in sufficient quantity. Return a descriptive error if not (naming the missing ingredient and the shortfall).
3. Set the beverage as the machine's current beverage.
4. Transition the machine to PreparingState.

**Edge cases:**
- Unknown beverage type: `NewBeverage` returns an error; propagated to the caller.
- Insufficient ingredient: `ValidateRecipe` returns an error naming the first missing ingredient; propagated wrapped with the beverage type name.
- Called while not in Idle: handled by the other states' own `PrepareBeverage` methods (all return an error).

```
PrepareBeverage(machine, beverageType):
    beverage, err = NewBeverage(beverageType)
    if err: return err
    if err = machine.ValidateRecipe(beverage.Recipe()): return "cannot prepare X: " + err
    machine.SetCurrentBeverage(beverage)
    machine.ChangeState(PreparingState)
    return nil
```

### PreparingState.Dispense

**Core logic:**
1. Retrieve the current beverage from the machine. Return an error if nil (defensive check; should not happen in normal flow).
2. Call `beverage.Prepare()` to narrate the brewing step.
3. Call `machine.ConsumeIngredients(beverage.Recipe())` to deduct stock. Each ingredient's `Consume` fires an observer notification if its level crosses below 20%.
4. Transition to DispensingState.

**Edge cases:**
- `currentBeverage` is nil: returns an error (indicates a state machine invariant violation; treated as a programming error, not a user error).
- Ingredient runs out between validation and consumption: cannot happen because `ValidateRecipe` and `ConsumeIngredients` both operate on the same `*Ingredient` instances, and each `Ingredient.Consume` is atomic (checks and deducts under the same lock).

```
Dispense(machine):
    beverage = machine.CurrentBeverage()
    if beverage == nil: return error
    beverage.Prepare()
    machine.ConsumeIngredients(beverage.Recipe())
    machine.ChangeState(DispensingState)
    return nil
```

### Ingredient.Consume (Thread Safety)

**Core logic:**
1. Acquire the mutex.
2. If `quantity < amount`, release the mutex and return false (insufficient stock; quantity unchanged).
3. Record `oldQuantity`, subtract `amount`.
4. Call `crossedThresholdLocked(oldQuantity)` to determine if stock just crossed below 20%. This returns a snapshot copy of the observer list so observers can be called without holding the lock.
5. Release the mutex.
6. If the threshold was crossed, call `notify(observers, ingredient, currentLevel)`.

**Edge cases:**
- Two concurrent goroutines both see enough stock: the first acquires the lock and deducts. The second, once it acquires the lock, may now see insufficient stock and return false. No over-consumption.
- Observer's `OnIngredientLow` tries to call back into this Ingredient: safe because the lock is released before `notify` runs.

```
Consume(amount):
    lock()
    if quantity < amount: unlock(); return false
    oldQuantity = quantity
    quantity -= amount
    crossed, level, observers = crossedThresholdLocked(oldQuantity)
    unlock()
    if crossed: notify(observers, self, level)
    return true
```

### CoffeeMachine.ApplyCustomizations

**Core logic:**
1. Acquire the machine's mutex and copy the customizations slice (not a deep copy; the strategy pointers themselves are shared, but the slice header is local).
2. Release the mutex.
3. Iterate the local copy and call `Customize(beverage)` on each strategy.

**Edge cases:**
- Customizations are cleared (via `ClearCustomizations`) between the copy and the loop: the local copy is unaffected; the already-registered customizations are applied.
- `Customize` calls back into the machine (e.g., to read status): safe because the lock is released before the loop runs.

```
ApplyCustomizations(beverage):
    lock()
    local = copy(customizations)
    unlock()
    for each strategy in local: strategy.Customize(beverage)
```

---

## Verification

**Scenario: Customer orders a Latte with High Sugar and Almond Milk. Water is about to drop below the low-stock threshold.**

Starting state:
- Machine: IDLE
- Water: 450 / 1000 (45%)
- CoffeeBeans: 350 / 1000 (35%)
- Milk: 550 / 1500 (37%)

**Step 1: AddCustomization(HighSugar)**
- SugarCustomization{High} appended to `customizations`.
- State: IDLE. Customizations: [SugarCustomization{High}].

**Step 2: AddCustomization(AlmondMilk)**
- MilkCustomization{Almond} appended to `customizations`.
- State: IDLE. Customizations: [SugarCustomization{High}, MilkCustomization{Almond}].

**Step 3: PrepareBeverage(Latte)**
- Delegates to IdleState.PrepareBeverage.
- `NewBeverage(Latte)` returns a Latte with Recipe{Water:150, CoffeeBeans:50, Milk:150}.
- `ValidateRecipe` checks: Water 450 >= 150 (pass), CoffeeBeans 350 >= 50 (pass), Milk 550 >= 150 (pass).
- `SetCurrentBeverage(latte)`, `ChangeState(PreparingState)`.
- State: PREPARING.

**Step 4: ApplyCustomizations(latte)**
- Copies [SugarCustomization{High}, MilkCustomization{Almond}].
- Calls SugarCustomization.Customize: prints "Adding High sugar level".
- Calls MilkCustomization.Customize: prints "Using Almond milk".

**Step 5: Dispense() (first call)**
- Delegates to PreparingState.Dispense.
- Calls `latte.Prepare()`: prints "Preparing Latte... Brewing espresso and steaming milk...".
- Calls `ConsumeIngredients`: Water 450-150=300 (30%); CoffeeBeans 350-50=300 (30%); Milk 550-150=400 (27%).
- Water dropped from 450 (45%) to 300 (30%). Threshold is 20%, 30% > 20%, so no alert fires.
- State: DISPENSING.

**Step 6: Dispense() (second call)**
- Delegates to DispensingState.Dispense.
- Prints "Dispensing Latte... Latte ready!".
- `SetCurrentBeverage(nil)`, `ChangeState(IdleState)`.
- State: IDLE. currentBeverage: nil.

**Final state:**
```
State:        IDLE
Water:        300 / 1000
CoffeeBeans:  300 / 1000
Milk:         400 / 1500
```

**Invariants verified:**
- Machine returns to IDLE after every complete brew-and-dispense cycle.
- currentBeverage is nil after dispensing.
- Ingredient quantities dropped by exactly the recipe amounts.
- No observer alert fired because no ingredient crossed below 20% in this scenario (the demo run shows the alert fires when Water drops to 300 from a lower starting point where Water is at 450; here no crossing happens).

---

## Extensibility

**How would you add a new beverage type, like Espresso?**
- Create `beverages/espresso.go` with a `NewEspresso()` function and its recipe.
- Add `case models.Espresso: return NewEspresso(), nil` in `factory.go`.
- Add `Espresso BeverageType = iota` in `beverage_type.go`.
- Classes that do NOT change: CoffeeMachine, all state structs, Ingredient, Recipe, Strategy, Observer.

**How would you add a new customization, like cup size (Small, Medium, Large)?**
- Create `strategy/size_customization.go` implementing `CustomizationStrategy`.
- Add a `SizeLevel` type to `models`.
- Classes that do NOT change: CoffeeMachine, MachineState, Beverage, Ingredient, existing strategies.

**How would you add an email alert in addition to the console log?**
- Create `observer/email_alert_service.go` implementing `models.IngredientObserver`.
- Register it on each ingredient with `AddObserver`.
- Classes that do NOT change: Ingredient, AlertService, CoffeeMachine, all states, Beverage.

**How would you add a maintenance log that records every entry and exit with a timestamp?**
- Create `observer/maintenance_logger.go`. Since maintenance transitions happen in the state structs, an alternative is to have `EnterMaintenance`/`ExitMaintenance` on CoffeeMachine call a logger after delegating to state.
- In practice: add a `MaintenanceObserver` interface and register a logger on CoffeeMachine. Changes: CoffeeMachine (add observer list for maintenance events), MaintenanceState (stays unchanged).

**How would you support parallel preparation if the machine is upgraded to two brew chambers?**
- Replace the single `currentBeverage` and `state` with a fixed-size slice of `BrewChamber{state, currentBeverage}`.
- CoffeeMachine's `PrepareBeverage` would select an idle chamber and delegate to its state.
- Classes that do NOT change: all state structs, Beverage, Recipe, Ingredient, Strategy, Observer.

```go
// Snippet: adding Espresso with no machine changes
// Step 1: beverage_type.go
const (
    Coffee BeverageType = iota
    Tea
    Cappuccino
    Latte
    Espresso // new
)

// Step 2: espresso.go
func NewEspresso() *Espresso {
    e := &Espresso{name: "Espresso", recipe: models.NewRecipe()}
    e.recipe.AddIngredient(models.Water, 60)
    e.recipe.AddIngredient(models.CoffeeBeans, 70)
    return e
}

// Step 3: factory.go
case models.Espresso:
    return NewEspresso(), nil
```

---

## Design Patterns Used

### State Pattern

**Where:** `MachineState` interface and its four concrete implementations (IdleState, PreparingState, DispensingState, MaintenanceState).

**Why:** The machine's behavior for each operation (PrepareBeverage, Dispense, EnterMaintenance, ExitMaintenance) depends entirely on what it is currently doing. Without the State Pattern, every method on CoffeeMachine would contain a chain of if/else or switch/case blocks checking `m.state`. Adding a new state would require editing every method.

**Interview signal:** When a problem says "the system behaves differently depending on what it is currently doing" or "the object can be in one of several modes", reach for the State Pattern.

### Factory Method Pattern

**Where:** `beverages.NewBeverage(beverageType)` in `factory.go`.

**Why:** CoffeeMachine must create beverages without knowing (or importing) the concrete types directly. If it imported Coffee and Tea directly, adding Espresso would require editing the machine. The factory centralizes creation.

**Interview signal:** "Create objects without coupling the creator to the concrete class" or "adding a new variant should not change the client" signals Factory Method.

### Strategy Pattern

**Where:** `strategy.CustomizationStrategy` interface, with `SugarCustomization` and `MilkCustomization` as concrete strategies.

**Why:** Customization algorithms vary independently of the machine. CoffeeMachine holds a slice of strategies and applies each; the machine does not know (and does not need to know) whether it is adding sugar or switching milk. New customizations plug in without touching the machine.

**Interview signal:** "The algorithm should be selectable at runtime" or "support multiple interchangeable behaviors" signals Strategy.

### Observer Pattern

**Where:** `models.IngredientObserver` interface, observed by `Ingredient`, implemented by `observer.AlertService`.

**Why:** Ingredient inventory must report low-stock events, but Ingredient should not be coupled to the notification mechanism (console, email, LED). The Observer Pattern lets any number of notification channels subscribe to inventory events independently.

**Interview signal:** "Notify components when state changes" or "decouple the event source from event consumers" signals Observer.

---

## OOP Principles Applied

**Single Responsibility Principle (SRP):** Each class has one reason to change. `Recipe` changes only when the data model for required ingredients changes. `AlertService` changes only when the notification format changes. `IdleState` changes only when the rules for the idle phase change.

**Open/Closed Principle (OCP):** The system is open for extension and closed for modification. Adding Espresso requires only new files (EspressoStruct, factory case). Adding a size customization requires only a new strategy file. CoffeeMachine, Ingredient, and the state structs do not change.

**Liskov Substitution Principle (LSP):** Every concrete `MachineState` can be substituted for any other without breaking CoffeeMachine. CoffeeMachine calls `state.PrepareBeverage(m, t)` and trusts the state to respond correctly, whether it is IdleState or MaintenanceState. Every concrete `Beverage` satisfies the Beverage contract (Name, Recipe, Prepare).

**Dependency Inversion Principle (DIP):** High-level modules depend on abstractions, not concretions. CoffeeMachine depends on `MachineState`, `Beverage`, `CustomizationStrategy`, and `IngredientObserver`, all interfaces. It never imports IdleState or Coffee directly at the type level.

**Encapsulation:** Ingredient fields are unexported; all access goes through methods. Recipe's internal map is unexported; `Ingredients()` returns a copy so callers cannot mutate the recipe's data. CoffeeMachine fields are unexported; state is accessed and changed only through `State()` and `ChangeState()`, both protected by a mutex.

**Composition over Inheritance:** Go has no inheritance. CoffeeMachine is built from a MachineState, a map of Ingredients, a slice of Strategies, and an Observer. Beverage is composed with a Recipe. This keeps types small and independently testable.

---

## What is Expected at Each Level

### Junior

A junior engineer is expected to identify the entities (Machine, Ingredient, Beverage, Recipe) and get a working single-threaded implementation where the machine can prepare and dispense a drink. They should handle the happy path and reject invalid types. Interviewers look for clean struct definitions, working field access, and at least one correct error return. State management via a plain string field with if/else is acceptable at this level.

### Mid-level

A mid-level engineer is expected to introduce the State Pattern unprompted, naming it and explaining why it beats if/else as the state space grows. They should introduce the Factory Method for beverage creation, explain the Observer for alerts without being asked, and demonstrate thread safety on Ingredient. Interviewers look for the ability to name design patterns and explain when to use them, plus correct use of sync.Mutex (check-and-deduct atomically, not check-then-lock-then-deduct separately).

### Senior

A senior engineer is expected to design for extensibility from the start: an interface-based Strategy for customizations (not a switch on sugar level in a single Customize method), observer registration on a per-ingredient basis (not a central notification manager), and a ValidateRecipe that takes a Recipe so beverages are not created twice. They should proactively discuss thread safety edge cases (notify after unlock, copy slice before iterating), explain the LSP implications of the state interface, and anticipate follow-up questions like parallel chambers or new alert channels before the interviewer asks. Interviewers look for a system that is immediately recognizable to a reader as applying classic patterns correctly and that handles concurrency without over-locking.

---

## Class Diagram

```mermaid
classDiagram
    class MachineState {
        <<interface>>
        +PrepareBeverage(machine *CoffeeMachine, beverageType BeverageType) error
        +Dispense(machine *CoffeeMachine) error
        +EnterMaintenance(machine *CoffeeMachine)
        +ExitMaintenance(machine *CoffeeMachine)
        +StateName() string
    }

    class IdleState {
        +PrepareBeverage(machine *CoffeeMachine, beverageType BeverageType) error
        +Dispense(machine *CoffeeMachine) error
        +EnterMaintenance(machine *CoffeeMachine)
        +ExitMaintenance(machine *CoffeeMachine)
        +StateName() string
    }

    class PreparingState {
        +PrepareBeverage(machine *CoffeeMachine, beverageType BeverageType) error
        +Dispense(machine *CoffeeMachine) error
        +EnterMaintenance(machine *CoffeeMachine)
        +ExitMaintenance(machine *CoffeeMachine)
        +StateName() string
    }

    class DispensingState {
        +PrepareBeverage(machine *CoffeeMachine, beverageType BeverageType) error
        +Dispense(machine *CoffeeMachine) error
        +EnterMaintenance(machine *CoffeeMachine)
        +ExitMaintenance(machine *CoffeeMachine)
        +StateName() string
    }

    class MaintenanceState {
        +PrepareBeverage(machine *CoffeeMachine, beverageType BeverageType) error
        +Dispense(machine *CoffeeMachine) error
        +EnterMaintenance(machine *CoffeeMachine)
        +ExitMaintenance(machine *CoffeeMachine)
        +StateName() string
    }

    class Beverage {
        <<interface>>
        +Name() string
        +Recipe() *Recipe
        +Prepare()
    }

    class coffee {
        -name string
        -recipe *Recipe
        +Name() string
        +Recipe() *Recipe
        +Prepare()
    }

    class tea {
        -name string
        -recipe *Recipe
        +Name() string
        +Recipe() *Recipe
        +Prepare()
    }

    class cappuccino {
        -name string
        -recipe *Recipe
        +Name() string
        +Recipe() *Recipe
        +Prepare()
    }

    class latte {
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

    class SugarCustomization {
        -sugarLevel SugarLevel
        +Customize(beverage Beverage)
        +Description() string
    }

    class MilkCustomization {
        -milkType MilkType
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

    class CoffeeMachine {
        -mu sync.Mutex
        -state MachineState
        -ingredients map[string]*Ingredient
        -currentBeverage Beverage
        -customizations []CustomizationStrategy
        -alertService IngredientObserver
        +PrepareBeverage(beverageType BeverageType) error
        +Dispense() error
        +EnterMaintenance()
        +ExitMaintenance()
        +AddCustomization(customization CustomizationStrategy)
        +ClearCustomizations()
        +ApplyCustomizations(beverage Beverage)
        +ValidateRecipe(recipe *Recipe) error
        +ConsumeIngredients(recipe *Recipe) error
        +RefillIngredient(name string, amount int)
        +ChangeState(state MachineState)
        +State() MachineState
        +SetCurrentBeverage(beverage Beverage)
        +CurrentBeverage() Beverage
        +Ingredients() map[string]*Ingredient
        +DisplayStatus()
    }

    class Ingredient {
        -mu sync.Mutex
        -name string
        -quantity int
        -maxCapacity int
        -observers []IngredientObserver
        +Name() string
        +Quantity() int
        +Consume(amount int) bool
        +Refill(amount int)
        +AddObserver(o IngredientObserver)
        +RemoveObserver(o IngredientObserver)
        +IsAvailable(requiredAmount int) bool
    }

    class Recipe {
        -ingredients map[string]int
        +AddIngredient(name string, quantity int)
        +Ingredients() map[string]int
        +RequiredQuantity(name string) int
    }

    IdleState --|> MachineState
    PreparingState --|> MachineState
    DispensingState --|> MachineState
    MaintenanceState --|> MachineState

    coffee --|> Beverage
    tea --|> Beverage
    cappuccino --|> Beverage
    latte --|> Beverage

    SugarCustomization --|> CustomizationStrategy
    MilkCustomization --|> CustomizationStrategy

    AlertService --|> IngredientObserver

    CoffeeMachine --> MachineState : state
    CoffeeMachine --> Beverage : currentBeverage
    CoffeeMachine --> CustomizationStrategy : customizations
    CoffeeMachine --> IngredientObserver : alertService
    CoffeeMachine --> Ingredient : ingredients
    Beverage --> Recipe : recipe
    Ingredient --> IngredientObserver : observers
```

---

## Complete Implementation

### alert_service.go
```go
package coffeemachine

import "fmt"

// AlertService is a concrete IngredientObserver that logs a warning
// whenever an ingredient's stock drops below the low-stock threshold.
type AlertService struct{}

// NewAlertService creates an AlertService.
func NewAlertService() *AlertService {
	return &AlertService{}
}

// OnIngredientLow logs a low-stock warning for ingredient.
func (a *AlertService) OnIngredientLow(ingredient *Ingredient, currentLevel int) {
	fmt.Printf("ALERT: %v is running low, current level is %v\n", ingredient.Name(), currentLevel)
}

// Compile-time check that *AlertService satisfies IngredientObserver.
var _ IngredientObserver = (*AlertService)(nil)
```

### beverage.go
```go
package coffeemachine

// Beverage is the product interface in the Factory Pattern. NewBeverage
// (beverage_factory.go) returns a Beverage, so CoffeeMachine never imports
// concrete types like Coffee or Tea directly. This satisfies OCP (new drink
// types extend the system without changing the machine) and DIP (the machine
// depends on this abstraction, not on any concrete beverage).
type Beverage interface {
	Name() string
	Recipe() *Recipe
	Prepare()
}
```

### beverage_factory.go
```go
package coffeemachine

import "fmt"

// NewBeverage is the Factory Method. It returns the concrete Beverage for
// beverageType with its recipe pre-populated, or an error for unknown types.
// CoffeeMachine calls this instead of constructing Coffee/Tea/etc. directly,
// so adding a new beverage only requires a new case here and a new file.
func NewBeverage(beverageType BeverageType) (Beverage, error) {
	switch beverageType {
	case Coffee:
		return NewCoffee(), nil
	case Tea:
		return NewTea(), nil
	case Cappuccino:
		return NewCappuccino(), nil
	case Latte:
		return NewLatte(), nil
	default:
		return nil, fmt.Errorf("unsupported beverage type: %v", beverageType)
	}
}
```

### beverage_type.go
```go
package coffeemachine

// BeverageType lists every drink the coffee machine knows how to make.
// Using a typed int instead of a plain string means typos become compile errors.
type BeverageType int

const (
	Coffee BeverageType = iota
	Tea
	Cappuccino
	Latte
)

// String returns a readable name for the beverage type, satisfying fmt.Stringer.
// fmt prints this automatically wherever a BeverageType appears in format strings.
func (b BeverageType) String() string {
	switch b {
	case Coffee:
		return "Coffee"
	case Tea:
		return "Tea"
	case Cappuccino:
		return "Cappuccino"
	case Latte:
		return "Latte"
	default:
		return "Unknown"
	}
}
```

### cappuccino.go
```go
package coffeemachine

import "fmt"

// Cappuccino is espresso topped with steamed, frothed milk.
type cappuccino struct {
	name   string
	recipe *Recipe
}

// NewCappuccino returns a cappuccino Beverage pre-loaded with its fixed recipe.
func NewCappuccino() Beverage {
	c := &cappuccino{name: "Cappuccino", recipe: NewRecipe()}
	c.recipe.AddIngredient(Water, 150)
	c.recipe.AddIngredient(CoffeeBeans, 50)
	c.recipe.AddIngredient(Milk, 100)
	return c
}

// Name returns the display name of this beverage.
func (c *cappuccino) Name() string { return c.name }

// Recipe returns the ingredients and quantities required to make this beverage.
func (c *cappuccino) Recipe() *Recipe { return c.recipe }

// Prepare narrates the brewing step. Ingredients are consumed by CoffeeMachine
// before this is called, so this method never modifies the inventory.
func (c *cappuccino) Prepare() {
	fmt.Println("Preparing Cappuccino...")
	fmt.Println("Brewing espresso and frothing milk...")
}
```

### coffee.go
```go
package coffeemachine

import "fmt"

// coffee is a plain black coffee made with water and coffee beans.
type coffee struct {
	name   string
	recipe *Recipe
}

// NewCoffee returns a coffee Beverage pre-loaded with its fixed recipe.
func NewCoffee() Beverage {
	c := &coffee{name: "Coffee", recipe: NewRecipe()}
	c.recipe.AddIngredient(Water, 200)
	c.recipe.AddIngredient(CoffeeBeans, 50)
	return c
}

// Name returns the display name of this beverage.
func (c *coffee) Name() string { return c.name }

// Recipe returns the ingredients and quantities required to make this beverage.
func (c *coffee) Recipe() *Recipe { return c.recipe }

// Prepare narrates the physical brewing step. It never touches ingredient
// inventory; CoffeeMachine validated and consumed ingredients before calling this.
func (c *coffee) Prepare() {
	fmt.Println("Preparing Coffee...")
	fmt.Println("Brewing coffee with coffee beans...")
}
```

### coffee_machine.go
```go
// Package coffeemachine implements a coffee machine system demonstrating
// the State, Factory, Strategy, and Observer patterns.
package coffeemachine

import (
	"fmt"
	"sync"
)

// CoffeeMachine coordinates beverage preparation: it holds the current
// operational state, the ingredient inventory, any active customizations,
// and the currently-brewing beverage (if any).
type CoffeeMachine struct {
	// mu guards state, currentBeverage, and customizations.
	mu              sync.Mutex
	state           MachineState
	ingredients     map[string]*Ingredient
	currentBeverage Beverage
	customizations  []CustomizationStrategy
	alertService    IngredientObserver
}

// NewCoffeeMachine creates a machine stocked with the given ingredients,
// starting in the Idle state. alertService is registered as an observer on
// every ingredient so it's notified whenever any of them run low.
func NewCoffeeMachine(ingredients map[string]*Ingredient, alertService IngredientObserver) *CoffeeMachine {
	m := &CoffeeMachine{
		state:        &IdleState{},
		ingredients:  ingredients,
		alertService: alertService,
	}

	for _, ingredient := range m.ingredients {
		ingredient.AddObserver(alertService)
	}

	return m
}

// DefaultIngredients returns the machine's standard starting inventory.
// Keeping this separate from NewCoffeeMachine lets tests supply their own
// (e.g. tiny quantities to trigger low-stock alerts easily).
func DefaultIngredients() map[string]*Ingredient {
	return map[string]*Ingredient{
		Water:       NewIngredient(Water, 1000, 2000),
		CoffeeBeans: NewIngredient(CoffeeBeans, 500, 1000),
		Milk:        NewIngredient(Milk, 800, 1500),
		TeaLeaves:   NewIngredient(TeaLeaves, 200, 500),
		Sugar:       NewIngredient(Sugar, 300, 500),
	}
}

// PrepareBeverage requests preparation of the given beverage type. Behavior
// depends entirely on the current state (State Pattern).
func (m *CoffeeMachine) PrepareBeverage(beverageType BeverageType) error {
	return m.State().PrepareBeverage(m, beverageType)
}

// Dispense advances the beverage lifecycle one step (brew or hand to customer).
func (m *CoffeeMachine) Dispense() error {
	return m.State().Dispense(m)
}

// EnterMaintenance transitions the machine into maintenance mode.
func (m *CoffeeMachine) EnterMaintenance() {
	m.State().EnterMaintenance(m)
}

// ExitMaintenance leaves maintenance mode.
func (m *CoffeeMachine) ExitMaintenance() {
	m.State().ExitMaintenance(m)
}

// AddCustomization registers a customization to be applied to the next beverage.
func (m *CoffeeMachine) AddCustomization(customization CustomizationStrategy) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.customizations = append(m.customizations, customization)
}

// ClearCustomizations removes all previously added customizations.
func (m *CoffeeMachine) ClearCustomizations() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.customizations = nil
}

// ApplyCustomizations runs every registered customization against beverage.
// It copies the slice under the lock, then calls Customize after unlocking
// so user-supplied strategy code never runs while the machine's lock is held.
func (m *CoffeeMachine) ApplyCustomizations(beverage Beverage) {
	m.mu.Lock()
	customizations := make([]CustomizationStrategy, len(m.customizations))
	copy(customizations, m.customizations)
	m.mu.Unlock()

	for _, c := range customizations {
		c.Customize(beverage)
	}
}

// ValidateRecipe reports whether every ingredient required by recipe is
// currently available in sufficient quantity. It returns nil if the recipe
// can be satisfied, or a descriptive error naming the first missing or
// insufficient ingredient. Callers obtain the recipe from the beverage
// they already created, so beverage creation happens exactly once per
// prepare request.
func (m *CoffeeMachine) ValidateRecipe(recipe *Recipe) error {
	for name, requiredQty := range recipe.Ingredients() {
		ingredient, ok := m.ingredients[name]
		if !ok {
			return fmt.Errorf("ingredient %q is not stocked by this machine", name)
		}
		// Single Quantity() call: captures the current level atomically for
		// both the availability decision and the error message, avoiding a
		// second lock acquisition that could return a different value.
		if have := ingredient.Quantity(); have < requiredQty {
			return fmt.Errorf("insufficient %s: need %d, have %d", name, requiredQty, have)
		}
	}
	return nil
}

// ConsumeIngredients deducts every ingredient in recipe from inventory.
// It returns an error if any single Consume fails (stock depleted between
// ValidateRecipe and this call). Partial consumption may have already
// occurred for earlier ingredients in that case.
func (m *CoffeeMachine) ConsumeIngredients(recipe *Recipe) error {
	for name, qty := range recipe.Ingredients() {
		ingredient, ok := m.ingredients[name]
		if !ok {
			continue
		}
		if !ingredient.Consume(qty) {
			return fmt.Errorf("stock depleted for %s between validation and consumption", name)
		}
	}
	return nil
}

// RefillIngredient adds amount back into the named ingredient's stock.
func (m *CoffeeMachine) RefillIngredient(name string, amount int) {
	ingredient, ok := m.ingredients[name]
	if !ok {
		fmt.Printf("Unknown ingredient: %s\n", name)
		return
	}
	ingredient.Refill(amount)
	fmt.Printf("Refilled %s by %d units.\n", name, amount)
}

// ChangeState transitions the machine to a new state.
func (m *CoffeeMachine) ChangeState(state MachineState) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state = state
}

// State returns the machine's current state.
func (m *CoffeeMachine) State() MachineState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

// SetCurrentBeverage records the beverage currently being prepared/dispensed.
func (m *CoffeeMachine) SetCurrentBeverage(beverage Beverage) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.currentBeverage = beverage
}

// CurrentBeverage returns the beverage currently being prepared/dispensed, if any.
func (m *CoffeeMachine) CurrentBeverage() Beverage {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.currentBeverage
}

// Ingredients returns a copy of the ingredient inventory map.
func (m *CoffeeMachine) Ingredients() map[string]*Ingredient {
	out := make(map[string]*Ingredient, len(m.ingredients))
	for name, ingredient := range m.ingredients {
		out[name] = ingredient
	}
	return out
}

// DisplayStatus prints the machine's current state and ingredient levels.
func (m *CoffeeMachine) DisplayStatus() {
	fmt.Println("\n=== Coffee Machine Status ===")
	fmt.Println("Current State:", m.State().StateName())
	fmt.Println("\nIngredient Levels:")
	for _, ingredient := range m.ingredients {
		fmt.Printf("  %s: %d\n", ingredient.Name(), ingredient.Quantity())
	}
	fmt.Println("=============================")
}
```

### customization_strategy.go
```go
package coffeemachine

// CustomizationStrategy is the Strategy Pattern interface for beverage
// customizations. CoffeeMachine holds a slice of these and applies each in
// turn, so new customizations (ExtraShot, Decaf, Syrup) are added by writing
// a new struct, not by editing the machine. This satisfies OCP (open for
// extension, closed for modification) and DIP (the machine depends on this
// interface, not on SugarCustomization or MilkCustomization directly).
type CustomizationStrategy interface {
	Customize(beverage Beverage)
	Description() string
}
```

### dispensing_state.go
```go
package coffeemachine

import "fmt"

// DispensingState is active once a beverage has been prepared and is ready
// to be handed to the customer.
type DispensingState struct{}

// PrepareBeverage is rejected; the current beverage must be dispensed first.
func (s *DispensingState) PrepareBeverage(machine *CoffeeMachine, beverageType BeverageType) error {
	fmt.Println("Please dispense current beverage first.")
	return fmt.Errorf("please dispense current beverage first")
}

// Dispense hands over the prepared beverage, clears it, and returns to IdleState.
func (s *DispensingState) Dispense(machine *CoffeeMachine) error {
	beverage := machine.CurrentBeverage()
	if beverage == nil {
		return fmt.Errorf("no beverage to dispense")
	}

	fmt.Printf("Dispensing %v...\n", beverage.Name())
	fmt.Printf("%v ready!\n", beverage.Name())
	machine.SetCurrentBeverage(nil)
	machine.ChangeState(&IdleState{})
	return nil
}

// EnterMaintenance is rejected while dispensing.
func (s *DispensingState) EnterMaintenance(machine *CoffeeMachine) {
	fmt.Println("Cannot enter maintenance while dispensing.")
}

// ExitMaintenance is a no-op; the machine is not in maintenance mode.
func (s *DispensingState) ExitMaintenance(machine *CoffeeMachine) {
	fmt.Println("Not in maintenance mode.")
}

func (s *DispensingState) StateName() string { return "DISPENSING" }

var _ MachineState = (*DispensingState)(nil)
```

### idle_state.go
```go
package coffeemachine

import "fmt"

// IdleState is the machine's default, ready-to-accept-requests state.
type IdleState struct{}

// PrepareBeverage creates the requested beverage, validates that the machine
// has enough stock for its recipe, and transitions to PreparingState.
// Creating the beverage before validating means we pay one factory call, not
// two: ValidateRecipe takes a recipe (not a type) so the caller owns the
// single Beverage instance used all the way through dispensing.
func (s *IdleState) PrepareBeverage(machine *CoffeeMachine, beverageType BeverageType) error {
	beverage, err := NewBeverage(beverageType)
	if err != nil {
		return err
	}
	if err := machine.ValidateRecipe(beverage.Recipe()); err != nil {
		return fmt.Errorf("cannot prepare %v: %w", beverageType, err)
	}
	machine.SetCurrentBeverage(beverage)
	machine.ChangeState(&PreparingState{})
	fmt.Println("Starting beverage preparation...")
	return nil
}

// Dispense is invalid while Idle; there is nothing prepared yet.
func (s *IdleState) Dispense(machine *CoffeeMachine) error {
	fmt.Println("No beverage ready to dispense.")
	return fmt.Errorf("no beverage ready to dispense")
}

// EnterMaintenance transitions the machine into MaintenanceState.
func (s *IdleState) EnterMaintenance(machine *CoffeeMachine) {
	machine.ChangeState(&MaintenanceState{})
	fmt.Println("Entering maintenance mode...")
}

// ExitMaintenance is a no-op; the machine is already in normal operation.
func (s *IdleState) ExitMaintenance(machine *CoffeeMachine) {
	fmt.Println("Already in normal operation mode.")
}

func (s *IdleState) StateName() string { return "IDLE" }

var _ MachineState = (*IdleState)(nil)
```

### ingredient.go
```go
package coffeemachine

import "sync"

// IngredientObserver is notified when an ingredient's level drops below its
// low-stock threshold. It's declared here, next to Ingredient, because
// Ingredient is the one that calls it (the consumer of the interface).
type IngredientObserver interface {
	OnIngredientLow(ingredient *Ingredient, currentLevel int)
}

// lowStockThresholdPercent is the level, as a percentage of maxCapacity,
// below which an ingredient is considered low and observers are notified.
const lowStockThresholdPercent = 20.0

// Ingredient tracks the live quantity of a single stocked item (beans, milk,
// water, sugar). All access goes through mu, since multiple beverage
// preparations can run concurrently and must not race on quantity.
type Ingredient struct {
	mu          sync.Mutex
	name        string
	quantity    int
	maxCapacity int
	observers   []IngredientObserver
}

// NewIngredient creates an ingredient with the given starting quantity and
// maximum capacity.
func NewIngredient(name string, initialQuantity, maxCapacity int) *Ingredient {
	return &Ingredient{
		name:        name,
		quantity:    initialQuantity,
		maxCapacity: maxCapacity,
	}
}

// Name returns the ingredient's name. It's immutable after construction, so
// it's safe to read without locking.
func (i *Ingredient) Name() string {
	return i.name
}

// Quantity returns the current quantity in stock.
func (i *Ingredient) Quantity() int {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.quantity
}

// Consume attempts to deduct amount from stock, reporting whether there was
// enough available. The check and the deduction happen atomically under the
// same lock, so two concurrent Consume calls can't both succeed against
// stock that's only sufficient for one of them.
func (i *Ingredient) Consume(amount int) bool {
	i.mu.Lock()
	if i.quantity < amount {
		i.mu.Unlock()
		return false
	}

	oldQuantity := i.quantity
	i.quantity -= amount
	crossed, level, obs := i.crossedThresholdLocked(oldQuantity)
	i.mu.Unlock()

	// Notify only after unlocking. sync.Mutex is not reentrant, so calling
	// observer code while holding the lock risks deadlock if an observer
	// ever calls back into this Ingredient.
	if crossed {
		notify(obs, i, level)
	}
	return true
}

// Refill adds amount back to stock, capped at maxCapacity. A zero or
// negative amount is ignored; callers that need to detect over-refill
// should read Quantity() after the call.
func (i *Ingredient) Refill(amount int) {
	if amount <= 0 {
		return
	}
	i.mu.Lock()
	oldQuantity := i.quantity
	i.quantity = min(i.quantity+amount, i.maxCapacity)
	crossed, level, obs := i.crossedThresholdLocked(oldQuantity)
	i.mu.Unlock()

	if crossed {
		notify(obs, i, level)
	}
}

// crossedThresholdLocked reports whether quantity just dropped from at-or-above
// the low-stock threshold to below it. Callers must hold mu when calling this.
// It returns a snapshot copy of the observer list so notify can run after mu is released.
func (i *Ingredient) crossedThresholdLocked(oldQuantity int) (crossed bool, level int, obs []IngredientObserver) {
	oldPercentage := float64(oldQuantity) * 100.0 / float64(i.maxCapacity)
	newPercentage := float64(i.quantity) * 100.0 / float64(i.maxCapacity)

	crossed = oldPercentage > lowStockThresholdPercent && newPercentage <= lowStockThresholdPercent
	if !crossed {
		return false, 0, nil
	}

	obsCopy := make([]IngredientObserver, len(i.observers))
	copy(obsCopy, i.observers)
	return true, i.quantity, obsCopy
}

// notify calls OnIngredientLow on each observer. It's a free function so it
// never has access to i.mu and cannot accidentally be called while the lock is held.
func notify(observers []IngredientObserver, ingredient *Ingredient, level int) {
	for _, o := range observers {
		o.OnIngredientLow(ingredient, level)
	}
}

// AddObserver registers an observer to be notified on low stock.
func (i *Ingredient) AddObserver(o IngredientObserver) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.observers = append(i.observers, o)
}

// RemoveObserver unregisters a previously added observer.
func (i *Ingredient) RemoveObserver(o IngredientObserver) {
	i.mu.Lock()
	defer i.mu.Unlock()
	for idx, existing := range i.observers {
		if existing == o {
			i.observers = append(i.observers[:idx], i.observers[idx+1:]...)
			return
		}
	}
}

// IsAvailable reports whether at least requiredAmount is currently in stock.
func (i *Ingredient) IsAvailable(requiredAmount int) bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.quantity >= requiredAmount
}
```

### ingredient_names.go
```go
package coffeemachine

// Ingredient name constants, used as the shared vocabulary between Recipe
// entries and the CoffeeMachine's ingredient inventory. Centralizing them
// here means a typo becomes a compile error instead of a silent runtime
// mismatch between two different string literals.
const (
	Water       = "Water"
	CoffeeBeans = "CoffeeBeans"
	Milk        = "Milk"
	TeaLeaves   = "TeaLeaves"
	Sugar       = "Sugar"
)
```

### latte.go
```go
package coffeemachine

import "fmt"

// Latte is espresso with a larger portion of steamed milk than a cappuccino.
type latte struct {
	name   string
	recipe *Recipe
}

// NewLatte returns a latte Beverage pre-loaded with its fixed recipe.
func NewLatte() Beverage {
	l := &latte{name: "Latte", recipe: NewRecipe()}
	l.recipe.AddIngredient(Water, 150)
	l.recipe.AddIngredient(CoffeeBeans, 50)
	l.recipe.AddIngredient(Milk, 150)
	return l
}

// Name returns the display name of this beverage.
func (l *latte) Name() string { return l.name }

// Recipe returns the ingredients and quantities required to make this beverage.
func (l *latte) Recipe() *Recipe { return l.recipe }

// Prepare narrates the brewing step. Ingredients are consumed by CoffeeMachine
// before this is called, so this method never modifies the inventory.
func (l *latte) Prepare() {
	fmt.Println("Preparing Latte...")
	fmt.Println("Brewing espresso and steaming milk...")
}
```

### machine_state.go
```go
package coffeemachine

// MachineState is the State Pattern context interface. Instead of a chain of
// if/else checks in CoffeeMachine ("if state == IDLE do X, if PREPARING do Y"),
// each state is a small concrete type that defines what happens for each
// operation while that state is active. CoffeeMachine delegates every public
// method to its current state, and the state decides the next state (if any).
// This satisfies OCP (add a new state by writing a new struct, no machine
// changes), LSP (every concrete state correctly implements all operations),
// and SRP (each state type has one reason to change: the rules for that phase).
type MachineState interface {
	// PrepareBeverage handles a request to start making a drink.
	PrepareBeverage(machine *CoffeeMachine, beverageType BeverageType) error

	// Dispense advances the beverage lifecycle one step (brew or hand to customer).
	Dispense(machine *CoffeeMachine) error

	// EnterMaintenance handles a request to take the machine out of service.
	EnterMaintenance(machine *CoffeeMachine)

	// ExitMaintenance handles a request to bring the machine back into service.
	ExitMaintenance(machine *CoffeeMachine)

	// StateName returns a short, readable name for this state ("IDLE", etc.).
	StateName() string
}
```

### maintenance_state.go
```go
package coffeemachine

import "fmt"

// MaintenanceState takes the machine out of service; no beverage operations
// are allowed until maintenance is exited.
type MaintenanceState struct{}

// PrepareBeverage is rejected while in maintenance mode.
func (s *MaintenanceState) PrepareBeverage(machine *CoffeeMachine, beverageType BeverageType) error {
	fmt.Println("Machine is in maintenance mode. Cannot prepare beverages.")
	return fmt.Errorf("machine is in maintenance mode")
}

// Dispense is rejected while in maintenance mode.
func (s *MaintenanceState) Dispense(machine *CoffeeMachine) error {
	fmt.Println("Machine is in maintenance mode. Cannot dispense beverages.")
	return fmt.Errorf("machine is in maintenance mode")
}

// EnterMaintenance is a no-op; the machine is already in maintenance mode.
func (s *MaintenanceState) EnterMaintenance(machine *CoffeeMachine) {
	fmt.Println("Already in maintenance mode.")
}

// ExitMaintenance returns the machine to IdleState.
func (s *MaintenanceState) ExitMaintenance(machine *CoffeeMachine) {
	machine.ChangeState(&IdleState{})
	fmt.Println("Exiting maintenance mode. Machine ready for operation.")
}

func (s *MaintenanceState) StateName() string { return "MAINTENANCE" }

var _ MachineState = (*MaintenanceState)(nil)
```

### milk_customization.go
```go
package coffeemachine

import "fmt"

// MilkCustomization applies a chosen milk type to a beverage.
type MilkCustomization struct {
	milkType MilkType
}

// NewMilkCustomization creates a strategy that substitutes the specified milk
// variety into the beverage without changing the base recipe's milk quantity.
func NewMilkCustomization(milkType MilkType) *MilkCustomization {
	return &MilkCustomization{milkType: milkType}
}

// Customize records the milk type choice. It does not modify the recipe's
// ingredient quantities because milk customization substitutes the milk
// variety (Regular -> Almond), not the amount. The base recipe already
// specifies how much milk to use; ConsumeIngredients deducts that amount
// regardless of which variety is chosen.
func (m *MilkCustomization) Customize(beverage Beverage) {
	fmt.Printf("Using %v milk\n", m.milkType)
}

func (m *MilkCustomization) Description() string {
	return fmt.Sprintf("Milk: %v", m.milkType)
}

var _ CustomizationStrategy = (*MilkCustomization)(nil)
```

### milk_type.go
```go
package coffeemachine

// MilkType is the milk variant a customer can choose for a beverage.
type MilkType int

const (
	Regular MilkType = iota
	Skim
	Almond
)

// String returns MilkType's human-readable name, satisfying fmt.Stringer.
func (m MilkType) String() string {
	switch m {
	case Regular:
		return "Regular"
	case Skim:
		return "Skim"
	case Almond:
		return "Almond"
	default:
		return "Unknown"
	}
}
```

### preparing_state.go
```go
package coffeemachine

import "fmt"

// PreparingState is active while a beverage is being brewed. It rejects new
// preparation requests and maintenance transitions until preparation finishes.
type PreparingState struct{}

// PrepareBeverage is invalid while already preparing; the request is rejected.
func (s *PreparingState) PrepareBeverage(machine *CoffeeMachine, beverageType BeverageType) error {
	fmt.Println("Already preparing a beverage. Please wait...")
	return fmt.Errorf("already preparing a beverage")
}

// Dispense applies any registered customizations, runs the beverage's actual
// preparation, consumes its ingredients, and transitions to DispensingState.
// Customizations are applied here (not by the caller) so the lifecycle is
// self-contained: a caller that skips the manual ApplyCustomizations step
// still gets the correct beverage. If ingredient consumption fails (stock
// depleted between validation and this call), the machine returns to Idle
// rather than advancing to Dispensing with an inconsistently consumed inventory.
func (s *PreparingState) Dispense(machine *CoffeeMachine) error {
	beverage := machine.CurrentBeverage()
	if beverage == nil {
		return fmt.Errorf("no beverage to prepare")
	}
	machine.ApplyCustomizations(beverage)
	// Consume before Prepare: if stock was depleted between ValidateRecipe and
	// here, we abort before the physical brew step, keeping the invariant that
	// Prepare() is only called after ingredients are confirmed and deducted.
	if err := machine.ConsumeIngredients(beverage.Recipe()); err != nil {
		machine.SetCurrentBeverage(nil)
		machine.ChangeState(&IdleState{})
		return fmt.Errorf("preparation aborted: %w", err)
	}
	beverage.Prepare()
	machine.ChangeState(&DispensingState{})
	fmt.Println("Beverage prepared. Ready to dispense.")
	return nil
}

// EnterMaintenance is rejected while a beverage is being prepared.
func (s *PreparingState) EnterMaintenance(machine *CoffeeMachine) {
	fmt.Println("Cannot enter maintenance while preparing beverage.")
}

// ExitMaintenance is a no-op; the machine is not in maintenance mode.
func (s *PreparingState) ExitMaintenance(machine *CoffeeMachine) {
	fmt.Println("Not in maintenance mode.")
}

func (s *PreparingState) StateName() string { return "PREPARING" }

var _ MachineState = (*PreparingState)(nil)
```

### recipe.go
```go
package coffeemachine

// Recipe defines the ingredients and quantities required to prepare a beverage.
// It is a plain data holder; validation against actual stock happens in
// CoffeeMachine, keeping this type single-purpose (SRP).
type Recipe struct {
	// ingredients maps ingredient name to required quantity.
	// Lowercase means unexported: callers must go through the methods below.
	ingredients map[string]int
}

// NewRecipe creates an empty recipe with no ingredients.
func NewRecipe() *Recipe {
	return &Recipe{ingredients: make(map[string]int)}
}

// AddIngredient sets the required quantity for an ingredient in this recipe.
func (r *Recipe) AddIngredient(name string, quantity int) {
	r.ingredients[name] = quantity
}

// Ingredients returns a copy of the recipe's required ingredients so callers
// cannot mutate the recipe's internal state through the returned map.
func (r *Recipe) Ingredients() map[string]int {
	out := make(map[string]int, len(r.ingredients))
	for name, quantity := range r.ingredients {
		out[name] = quantity
	}
	return out
}

// RequiredQuantity returns the quantity required for the given ingredient,
// or 0 if the recipe doesn't use it.
func (r *Recipe) RequiredQuantity(name string) int {
	return r.ingredients[name]
}
```

### sugar_customization.go
```go
package coffeemachine

import "fmt"

// sugarQty maps each SugarLevel to the grams of sugar added to the recipe.
// Keeping it here (not in SugarLevel) means sugar quantities are a
// customization concern, not a data-model concern.
var sugarQty = map[SugarLevel]int{
	None:   0,
	Low:    5,
	Medium: 10,
	High:   15,
}

// SugarCustomization applies a chosen sugar level to a beverage.
type SugarCustomization struct {
	sugarLevel SugarLevel
}

// NewSugarCustomization creates a strategy that adds the appropriate sugar
// quantity for the given level to the beverage's recipe before brewing.
func NewSugarCustomization(sugarLevel SugarLevel) *SugarCustomization {
	return &SugarCustomization{sugarLevel: sugarLevel}
}

// Customize adds the appropriate amount of sugar to the beverage's recipe so
// that ConsumeIngredients deducts it from stock. None-level is a no-op.
func (s *SugarCustomization) Customize(beverage Beverage) {
	qty := sugarQty[s.sugarLevel]
	if qty > 0 {
		beverage.Recipe().AddIngredient(Sugar, qty)
	}
	fmt.Printf("Adding %v sugar level\n", s.sugarLevel)
}

func (s *SugarCustomization) Description() string {
	return fmt.Sprintf("Sugar: %v", s.sugarLevel)
}

var _ CustomizationStrategy = (*SugarCustomization)(nil)
```

### sugar_level.go
```go
package coffeemachine

// SugarLevel is the amount of sugar a customer can choose for a beverage.
type SugarLevel int

const (
	None SugarLevel = iota
	Low
	Medium
	High
)

// String returns SugarLevel's human-readable name, satisfying fmt.Stringer.
func (s SugarLevel) String() string {
	switch s {
	case None:
		return "None"
	case Low:
		return "Low"
	case Medium:
		return "Medium"
	case High:
		return "High"
	default:
		return "Unknown"
	}
}
```

### tea.go
```go
package coffeemachine

import "fmt"

// tea is a hot beverage made by steeping tea leaves in hot water.
type tea struct {
	name   string
	recipe *Recipe
}

// NewTea returns a tea Beverage pre-loaded with its fixed recipe.
func NewTea() Beverage {
	t := &tea{name: "Tea", recipe: NewRecipe()}
	t.recipe.AddIngredient(Water, 200)
	t.recipe.AddIngredient(TeaLeaves, 30)
	return t
}

// Name returns the display name of this beverage.
func (t *tea) Name() string { return t.name }

// Recipe returns the ingredients and quantities required to make this beverage.
func (t *tea) Recipe() *Recipe { return t.recipe }

// Prepare narrates the brewing step. Ingredients are consumed by CoffeeMachine
// before this is called, so this method never modifies the inventory.
func (t *tea) Prepare() {
	fmt.Println("Preparing Tea...")
	fmt.Println("Steeping tea leaves...")
}
```

### cmd/main.go
```go
package main

import (
	"fmt"

	cm "github.com/rishu/coffee_machine"
)

func main() {
	m := cm.NewCoffeeMachine(cm.DefaultIngredients(), cm.NewAlertService())

	fmt.Println("=== Coffee Machine Demo ===")
	m.DisplayStatus()

	// --- Happy path: plain coffee ---
	// Machine is IDLE. PrepareBeverage validates the recipe and moves to PREPARING.
	fmt.Println("\n--- Preparing Coffee ---")
	if err := m.PrepareBeverage(cm.Coffee); err != nil {
		fmt.Println("Error:", err)
	}
	// First Dispense: PREPARING state brews the beverage and moves to DISPENSING.
	if err := m.Dispense(); err != nil {
		fmt.Println("Error:", err)
	}
	// Second Dispense: DISPENSING state hands the cup to the customer and returns to IDLE.
	if err := m.Dispense(); err != nil {
		fmt.Println("Error:", err)
	}

	// --- Happy path: tea with medium sugar ---
	// Customizations registered here are applied automatically during the first
	// Dispense call (inside PreparingState), before the beverage is brewed.
	fmt.Println("\n--- Preparing Tea with Medium Sugar ---")
	m.AddCustomization(cm.NewSugarCustomization(cm.Medium))
	if err := m.PrepareBeverage(cm.Tea); err != nil {
		fmt.Println("Error:", err)
	}
	// First Dispense: applies medium sugar customization, brews, moves to DISPENSING.
	if err := m.Dispense(); err != nil {
		fmt.Println("Error:", err)
	}
	// Second Dispense: hands the cup to the customer and returns to IDLE.
	if err := m.Dispense(); err != nil {
		fmt.Println("Error:", err)
	}
	m.ClearCustomizations()

	// --- Happy path: cappuccino (no customizations) ---
	fmt.Println("\n--- Preparing Cappuccino ---")
	if err := m.PrepareBeverage(cm.Cappuccino); err != nil {
		fmt.Println("Error:", err)
	}
	if err := m.Dispense(); err != nil {
		fmt.Println("Error:", err)
	}
	if err := m.Dispense(); err != nil {
		fmt.Println("Error:", err)
	}

	// --- Happy path: latte with high sugar and almond milk ---
	fmt.Println("\n--- Preparing Latte with High Sugar and Almond Milk ---")
	m.AddCustomization(cm.NewSugarCustomization(cm.High))
	m.AddCustomization(cm.NewMilkCustomization(cm.Almond))
	if err := m.PrepareBeverage(cm.Latte); err != nil {
		fmt.Println("Error:", err)
	}
	// First Dispense: applies both customizations, brews, moves to DISPENSING.
	// Water drops to 300 (30% of 1000), triggering the low-stock alert.
	if err := m.Dispense(); err != nil {
		fmt.Println("Error:", err)
	}
	if err := m.Dispense(); err != nil {
		fmt.Println("Error:", err)
	}
	m.ClearCustomizations()

	m.DisplayStatus()

	// --- Failure case: machine in MAINTENANCE rejects all preparation requests ---
	fmt.Println("\n--- Testing Maintenance Mode ---")
	m.EnterMaintenance()
	if err := m.PrepareBeverage(cm.Coffee); err != nil {
		fmt.Println("Error:", err)
	}
	m.ExitMaintenance()

	// --- Failure case: second PrepareBeverage while PREPARING is rejected ---
	fmt.Println("\n--- Testing Double-Prepare Rejection ---")
	if err := m.PrepareBeverage(cm.Coffee); err != nil {
		fmt.Println("Error:", err)
	}
	// Machine is now PREPARING. A second request is rejected; state stays PREPARING.
	if err := m.PrepareBeverage(cm.Tea); err != nil {
		fmt.Println("Error:", err)
	}
	if err := m.Dispense(); err != nil {
		fmt.Println("Error:", err)
	}
	if err := m.Dispense(); err != nil {
		fmt.Println("Error:", err)
	}

	// --- Ingredient refill after low stock ---
	fmt.Println("\n--- Refilling Ingredients ---")
	m.RefillIngredient(cm.CoffeeBeans, 200)
	m.RefillIngredient(cm.Milk, 300)
	m.RefillIngredient(cm.Water, 500)

	m.DisplayStatus()
}
```

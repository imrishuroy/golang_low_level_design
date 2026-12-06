# Coffee Machine - Whiteboard Session

This document shows exactly what lands on the board during a 45-minute LLD interview.
No running code. No Go syntax. Pure whiteboard marks - boxes, arrows, pseudocode - plus
the one or two sentences to say out loud at each step.

Use `COFFEE_MACHINE_LLD.md` for the full explanation of *why* each decision was made.
Use this doc to practice the *what* and *how fast*.

---

## Step 1 - Requirements (~5 min)

Write these verbatim. Mark out-of-scope explicitly - it signals discipline.

```
Requirements:
1. Prepare Coffee, Tea, Cappuccino, Latte based on fixed recipes.
2. Validate ingredients against the recipe before starting.
3. Consume exact recipe quantities at the start of the brewing step (the first Dispense call).
4. Alert observers when any ingredient drops below 20% of max capacity.
5. Support customizations: sugar level (None/Low/Medium/High),
   milk type (Regular/Skim/Almond). Zero or more per order.
6. Machine has 4 states: Idle, Preparing, Dispensing, Maintenance.
7. Reject beverage requests when not Idle.
8. Staff can manually enter and exit Maintenance (only from Idle).
9. Staff can manually refill any ingredient.

Out of scope:
- Order queuing (one drink at a time)
- Payment processing
- Automatic fault detection / self-triggered maintenance
- Persistent order history
- Multi-machine coordination
```

**Say:** "My two key design signals: (1) the machine's behavior changes completely
depending on what state it's in - that's the State Pattern. (2) beverage types and
customizations must be extensible without touching the machine - that's Factory and Strategy."

---

## Step 2 - Entities (~3 min)

Scan requirements for meaningful nouns. Apply the filter test.

```
Filter test:
  Does it own changing state or enforce a rule? → class
  Is it just data attached to something else?   → field on that class

Nouns:
  machine         → class  (CoffeeMachine - orchestrator)
  state           → interface (MachineState - 4 concrete states)
  ingredient      → class  (owns quantity, enforces thread-safe consume)
  recipe          → class  (data holder: ingredient → quantity map)
  beverage        → interface  (Coffee, Tea, Cappuccino, Latte)
  customization   → interface  (CustomizationStrategy)
  observer        → interface  (IngredientObserver - AlertService)

Enums (not classes):
  BeverageType  → {Coffee, Tea, Cappuccino, Latte}
  SugarLevel    → {None, Low, Medium, High}
  MilkType      → {Regular, Skim, Almond}
```

**Say:** "Recipe is its own class even though it's just a map - it encapsulates
access to the ingredient map so I can change the internal representation without
touching Beverage or CoffeeMachine."

---

## Step 3 - Relationships (~3 min)

### Ownership

```
CoffeeMachine
  ├── state: MachineState (current phase)
  │     ├── IdleState
  │     ├── PreparingState
  │     ├── DispensingState
  │     └── MaintenanceState
  ├── ingredients: map[name → Ingredient]
  │     └── Ingredient
  │           └── observers: []IngredientObserver ◄── AlertService
  ├── currentBeverage: Beverage
  │     └── Coffee / Tea / Cappuccino / Latte
  │           └── recipe: Recipe
  └── customizations: []CustomizationStrategy
        └── SugarCustomization / MilkCustomization
```

### State Machine (draw on the board)

```
  ┌────────┐  PrepareBeverage  ┌───────────┐  Dispense  ┌──────────────┐
  │  Idle  │─────────────────► │ Preparing │───────────►│  Dispensing  │
  └────────┘ ◄╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌ └───────────┘            └──────────────┘
      │  ▲      [stock fail]                                     │
      │  └───────────────────── Dispense ───────────────────────┘
      │
      │  EnterMaintenance (only from Idle)
      ▼
 ┌─────────────┐
 │ Maintenance │
 └─────────────┘
      │
      │  ExitMaintenance
      └─────────────────────► Idle
```

**Say:** "The State Pattern replaces a giant if/else in every method. Each state
handles only its own rules. Adding a new state (e.g., ErrorState) means adding one
new file, not editing every existing method."

---

## Step 4 - Class Outlines (~10 min)

Write State + Behavior for each class. Use plain notation - not Go, not Java.

```
┌───────────────────────────────────────────────────────────────┐
│ CoffeeMachine  (orchestrator)                                 │
│ ──────────────────────────────────────────────────────────── │
│ State:                                                        │
│   mu              → mutex  (guards state, beverage, customs)  │
│   state           → MachineState                             │
│   ingredients     → map[name → Ingredient]                   │
│   currentBeverage → Beverage  (nil when Idle)                │
│   customizations  → []CustomizationStrategy                  │
│   alertService    → IngredientObserver                       │
│ ──────────────────────────────────────────────────────────── │
│ Behavior:                                                     │
│   PrepareBeverage(type) → error    // delegates to state     │
│   Dispense() → error               // delegates to state     │
│   EnterMaintenance()               // delegates to state     │
│   ExitMaintenance()                // delegates to state     │
│   AddCustomization(strategy)                                 │
│   ApplyCustomizations(beverage)                              │
│   ClearCustomizations()   ← caller MUST call between orders  │
│                              customizations persist otherwise │
│   ValidateRecipe(recipe) → error                             │
│   ConsumeIngredients(recipe) → error                         │
│   RefillIngredient(name, amount)                             │
│   DisplayStatus()                                            │
│   ChangeState(state)  // internal - called by states         │
│   SetCurrentBeverage(bev)  // internal                       │
└───────────────────────────────────────────────────────────────┘

┌───────────────────────────────────────────────────────────────┐
│ «interface» MachineState                                      │
│ ──────────────────────────────────────────────────────────── │
│   PrepareBeverage(machine, type) → error                     │
│   Dispense(machine) → error                                  │
│   EnterMaintenance(machine)                                  │
│   ExitMaintenance(machine)                                   │
│   StateName() → string                                       │
│ ──────────────────────────────────────────────────────────── │
│ Implementations:                                             │
│   IdleState         → accepts prepare, enters maintenance    │
│   PreparingState    → accepts dispense (brew step), rejects  │
│                       prepare and maintenance                │
│   DispensingState   → accepts dispense (hand-off), rejects  │
│                       prepare and maintenance                │
│   MaintenanceState  → rejects everything; exits on          │
│                       ExitMaintenance                        │
└───────────────────────────────────────────────────────────────┘

┌───────────────────────────────────────────────────────────────┐
│ Ingredient  (Observer subject)                                │
│ ──────────────────────────────────────────────────────────── │
│ State:                                                        │
│   mu          → mutex                                        │
│   name        → string                                       │
│   quantity    → int                                          │
│   maxCapacity → int                                          │
│   observers   → []IngredientObserver                         │
│ ──────────────────────────────────────────────────────────── │
│ Behavior:                                                     │
│   Consume(amount) → bool  ← atomic check+deduct under lock   │
│   Refill(amount)                                             │
│   IsAvailable(required) → bool                               │
│   AddObserver(IngredientObserver)                            │
│   RemoveObserver(IngredientObserver)                         │
│   Quantity() → int                                           │
└───────────────────────────────────────────────────────────────┘

┌───────────────────────────────────────────────────────────────┐
│ «interface» Beverage                                          │
│ ──────────────────────────────────────────────────────────── │
│   Name() → string                                            │
│   Recipe() → *Recipe  ← pointer; customizations mutate it   │
│   Prepare()       ← narrates brewing; never touches inventory │
│ ──────────────────────────────────────────────────────────── │
│ Implementations: Coffee, Tea, Cappuccino, Latte              │
│ Factory: NewBeverage(type) → (Beverage, error)               │
│          new type = new struct + one factory case, nothing else│
└───────────────────────────────────────────────────────────────┘

┌───────────────────────────────────────────────────────────────┐
│ «interface» CustomizationStrategy                             │
│ ──────────────────────────────────────────────────────────── │
│   Customize(beverage)                                        │
│   Description() → string                                    │
│ ──────────────────────────────────────────────────────────── │
│ Implementations: SugarCustomization, MilkCustomization       │
└───────────────────────────────────────────────────────────────┘

┌───────────────────────────────────────────────────────────────┐
│ «interface» IngredientObserver  (Observer)                    │
│ ──────────────────────────────────────────────────────────── │
│   OnIngredientLow(ingredient, currentLevel)                  │
│ ──────────────────────────────────────────────────────────── │
│ Implementations: AlertService (console log; email is plug-in) │
└───────────────────────────────────────────────────────────────┘

┌───────────────────────────────────────────────────────────────┐
│ Recipe  (data holder)                                         │
│ ──────────────────────────────────────────────────────────── │
│ State:                                                        │
│   ingredients → map[name → quantity]  (unexported)           │
│ ──────────────────────────────────────────────────────────── │
│ Behavior:                                                     │
│   AddIngredient(name, quantity)       ← called by beverage   │
│                                         constructors AND by  │
│                                         SugarCustomization   │
│                                         (mutates live recipe)│
│   Ingredients() → map  (returns a copy - callers can't mutate)│
│   RequiredQuantity(name) → int                               │
└───────────────────────────────────────────────────────────────┘
```

---

## Step 5 - Pseudocode (~10 min)

Implement 3 key methods. Write in plain pseudocode - no types, no imports.
Happy path first, then edge cases.

### IdleState.PrepareBeverage

```
PrepareBeverage(machine, beverageType):
    beverage, err = NewBeverage(beverageType)
    if err: return err      // unknown beverage type

    if err = machine.ValidateRecipe(beverage.Recipe()): 
        return "cannot prepare X: " + err   // first missing ingredient

    machine.SetCurrentBeverage(beverage)
    machine.ChangeState(PreparingState)
    return nil
```

**Edge cases to say out loud:**
- Unknown type → NewBeverage returns error immediately.
- Ingredient insufficient → ValidateRecipe returns descriptive error (which ingredient, by how much).
- Called while Preparing/Dispensing → those states' PrepareBeverage return "busy" error - IdleState never sees it.

---

### PreparingState.Dispense

```
Dispense(machine):
    beverage = machine.CurrentBeverage()
    if beverage == nil: return error    // should never happen - invariant violation

    // ApplyCustomizations runs first - lifecycle is self-contained in this state.
    // The caller sets up strategies; Dispense owns the moment they are applied.
    machine.ApplyCustomizations(beverage)

    if err = machine.ConsumeIngredients(beverage.Recipe()):
        // Roll back fully: clear beverage and return to Idle.
        // Stock was depleted between ValidateRecipe (IdleState) and this call.
        machine.SetCurrentBeverage(nil)
        machine.ChangeState(IdleState)
        return err

    beverage.Prepare()                  // narrate brewing AFTER stock is confirmed + deducted
    machine.ChangeState(DispensingState)
    return nil
```

**Edge cases to say out loud:**
- currentBeverage is nil → invariant violation; return error immediately.
- Stock depleted between validate and this call → ConsumeIngredients returns error; machine rolls back to IdleState and clears currentBeverage. Partial per-ingredient consumption may have occurred (known limitation; machine-level lock fixes it - see Extensibility).

**DispensingState.Dispense (second call):**
```
Dispense(machine):
    beverage = machine.CurrentBeverage()
    if beverage == nil: return error    // defensive - symmetric with PreparingState
    print "Dispensing [beverage name]... ready!"
    machine.SetCurrentBeverage(nil)
    machine.ChangeState(IdleState)
    return nil
```

---

### Ingredient.Consume  (the thread-safety key method)

```
Consume(amount):
    lock()
    if quantity < amount:
        unlock()
        return false            // insufficient - no state change

    oldQuantity = quantity
    quantity -= amount          // atomic: check and deduct under same lock
    crossed, level, observers = crossedThresholdLocked(oldQuantity)
    unlock()

    if crossed:                 // notify AFTER unlock
        notify(observers, self, level)
    return true
```

**Say:** "Two things here. First, check and deduct happen under the same lock -
two concurrent goroutines can't both see enough stock and both succeed.
Second, I call observers AFTER releasing the lock. If I called them inside the
lock, any observer that calls back into this Ingredient would deadlock."

---

## Step 6 - Verification Trace (~3 min)

**Scenario:** Customer orders a Latte with High Sugar and Almond Milk.

```
Starting state: Machine = IDLE
Ingredients: Water=600/2000, CoffeeBeans=350/1000, Milk=550/1500, Sugar=300/500
Latte recipe: Water:150, CoffeeBeans:50, Milk:150
  (Sugar added dynamically by SugarCustomization.Customize - not in base recipe)

Step 1: AddCustomization(HighSugar)
  customizations = [SugarCustomization{High}]

Step 2: AddCustomization(AlmondMilk)
  customizations = [SugarCustomization{High}, MilkCustomization{Almond}]

Step 3: PrepareBeverage(Latte)
  → IdleState.PrepareBeverage
  NewBeverage(Latte) → Latte{recipe: Water:150, CoffeeBeans:50, Milk:150}
  ValidateRecipe:
    Water   450 >= 150 ✓
    Beans   350 >= 50  ✓
    Milk    550 >= 150 ✓
  SetCurrentBeverage(latte). ChangeState(PreparingState).
  Machine = PREPARING

Step 4: Dispense()   ← first call
  → PreparingState.Dispense
  ApplyCustomizations(latte):              // called INTERNALLY by PreparingState.Dispense
    SugarCustomization.Customize → calls latte.Recipe().AddIngredient("Sugar", 15)
                                   recipe is now: Water:150, CoffeeBeans:50, Milk:150, Sugar:15
    MilkCustomization.Customize  → "Using Almond milk" (print only - no recipe change)
  ConsumeIngredients:                      // BEFORE Prepare - abort before brewing if stock gone
    Water.Consume(150)        → 600-150=450 (22.5%). Threshold=20%. No crossing.
    CoffeeBeans.Consume(50)   → 350-50=300  (30%). No crossing.
    Milk.Consume(150)         → 550-150=400 (~27%). No crossing.
    Sugar.Consume(15)         → 300-15=285 (57%). No crossing.
  beverage.Prepare() → "Preparing Latte..."                   // AFTER stock confirmed + deducted
                     → "Brewing espresso and steaming milk..."
  ChangeState(DispensingState). Machine = DISPENSING

Step 5: Dispense()   ← second call
  → DispensingState.Dispense
  "Dispensing Latte... ready!"
  SetCurrentBeverage(nil). ChangeState(IdleState).
  Machine = IDLE.

Final state:
  Machine: IDLE. currentBeverage: nil.
  Water=450, CoffeeBeans=300, Milk=400, Sugar=285. No alerts fired.
```

**Check:** "ApplyCustomizations called inside Dispense, not externally - no double-apply. ✓
SugarCustomization mutates the live recipe via AddIngredient; MilkCustomization is print-only. ✓
ConsumeIngredients runs before beverage.Prepare() - abort before brew if stock is gone. ✓
Four ingredients consumed: Water, CoffeeBeans, Milk (base recipe) + Sugar (added by customization). ✓
Machine returns to IDLE after a full cycle. ✓
currentBeverage is nil after dispensing. ✓
Ingredients dropped by exact recipe amounts including sugar. ✓
No alert fired because nothing crossed the 20% threshold. ✓"

---

## Step 7 - Extensibility (~5 min)

| Follow-up | What changes | What stays the same |
|---|---|---|
| Add Espresso | New `Espresso` struct + `Recipe`. One case in `NewBeverage` factory. | CoffeeMachine, all states, Ingredient, Strategy, Observer unchanged. |
| Add a size customization (Small/Medium/Large cup) | New `SizeCustomization` struct implementing `CustomizationStrategy`. | CoffeeMachine's `ApplyCustomizations` loop runs it automatically. |
| Add email alert in addition to console | New `EmailAlertService` implementing `IngredientObserver`. Register it on each ingredient. | Ingredient, AlertService, CoffeeMachine unchanged. |
| Add a new state (ErrorState after hardware fault) | New `ErrorState` struct implementing `MachineState`. Appropriate states transition to it. | No existing state changes; CoffeeMachine's delegation loop unchanged. |
| Make ingredient check+consume truly atomic | Wrap ValidateRecipe + ConsumeIngredients in a machine-level lock. Currently there's a TOCTOU window between the two calls; for single-threaded use this is fine, for concurrent use each `Ingredient.Consume` is atomic individually but the two-step sequence is not. | Ingredient.Consume stays unchanged. |

---

## Step 8 - Interviewer Follow-up Questions

| Follow-up | Expected discussion |
|---|---|
| What if two customers order simultaneously? | `CoffeeMachine.mu` does **not** hold the lock for the full `PrepareBeverage` call - `m.State()` briefly acquires/releases it, then the state's method runs unlocked. Two goroutines can both observe `IdleState` before either calls `ChangeState`. Fix: hold `mu` across the full `PrepareBeverage` sequence, or channel-serialize requests (one goroutine owns the machine; callers send on a channel). |
| What if stock runs out between validate and consume? | Known TOCTOU: `ValidateRecipe` (in `IdleState`) and `ConsumeIngredients` (in `PreparingState.Dispense`) are two separate calls. Machine rolls back to Idle on failure, but partial per-ingredient consumption may have occurred. Fix: hold machine-level lock across both steps. |
| How do you add Espresso? | New `Espresso` struct + recipe. One case in `NewBeverage` factory. CoffeeMachine, all states, Ingredient, Strategy, Observer unchanged - OCP in action. |
| How do you add a size customization (Small/Large)? | New `SizeCustomization` implementing `CustomizationStrategy`. `ApplyCustomizations` runs it automatically - zero existing code changes. |
| How do observers get notified without deadlock? | Copy-before-notify: copy the observer slice under the per-ingredient lock, release, then iterate the copy. Observer code runs with no lock held. |
| What if you need an error/fault state? | New `ErrorState` implementing `MachineState`. Transition to it on hardware fault. `ExitMaintenance` on `ErrorState` could route to `MaintenanceState` for diagnosis. One new file. |
| When must `ClearCustomizations()` be called? | Between orders. Customizations persist on the machine until explicitly cleared. If the next customer's order inherits the previous one's sugar level, that's a bug - not a machine bug, a caller bug. |
| How would you make ingredient refill alerting reliable? | Add a `Refill` observer event (complementary to `OnIngredientLow`) so external systems can confirm stock is healthy after a refill. |

---

## Step 9 - The Most Important Extension: Concurrency

The design has two levels of locking.

```
type CoffeeMachine struct {
    mu              sync.Mutex     // guards state, currentBeverage, customizations
    state           MachineState
    ingredients     map[string]*Ingredient
    currentBeverage Beverage
    customizations  []CustomizationStrategy
    alertService    IngredientObserver  // registered on every Ingredient at construction
}

type Ingredient struct {
    mu          sync.Mutex     // per-ingredient; guards quantity + observer list
    name        string
    quantity    int
    maxCapacity int
    observers   []IngredientObserver
}
```

- **CoffeeMachine.mu:** `AddCustomization`, `ClearCustomizations` - hold the lock for their full body. `PrepareBeverage`, `Dispense`, `EnterMaintenance`, `ExitMaintenance` - delegate through `m.State()` (brief lock to read state) and `ChangeState()`/`SetCurrentBeverage()` (brief lock to write); the full operation is **not** serialized by `mu`. See Known Gap: extend the lock scope to cover the full sequence for true mutual exclusion.
- **Ingredient.mu:** `Consume` and `Refill` - atomic check+deduct under the per-ingredient lock. Two goroutines can never both see sufficient stock and both succeed.
- **Observer notification after unlock:** `Consume` copies the observer slice under the lock, releases, then notifies. Any observer that calls back into `Ingredient` (e.g., to query quantity) won't deadlock.
- **Known gap:** `ValidateRecipe` and `ConsumeIngredients` are not atomic at the machine level. Each `Ingredient.Consume` is atomic individually, but a concurrent goroutine could reduce stock between the two calls. Fix: extend `CoffeeMachine.mu` to cover both calls.

---

## Whiteboard Summary (what's on the board when time is called)

```
  REQUIREMENTS          ENTITIES + STATE MACHINE       CLASS OUTLINES
  ─────────────         ──────────────────────────     ─────────────────
  1-9 bullet list       Ownership tree                 State + Behavior per class
  Out-of-scope list     State transition diagram       Interfaces called out
                        (4 states, 6 arrows incl. rollback)           Patterns annotated

  PSEUDOCODE                VERIFICATION TRACE
  ─────────────             ──────────────────
  IdleState.PrepareBeverage Latte order, 6 steps
  PreparingState.Dispense   Ingredient levels verified
  Ingredient.Consume        No alert (threshold not crossed)
  (thread safety)
```

---

## Phrases to have ready

| Moment | What to say |
|---|---|
| Before drawing entities | "The core design signal here is that the machine behaves completely differently based on its current phase. That's the State Pattern." |
| Introducing MachineState | "Without the State Pattern, every method on CoffeeMachine would have an if/else chain on the current state. Adding ErrorState means adding branches to every method. With the pattern, I add one new file and existing code doesn't change." |
| Introducing NewBeverage factory | "CoffeeMachine must create beverages without knowing the concrete types. The factory centralizes creation - adding Espresso is one new struct and one new factory case, zero machine changes." |
| Introducing CustomizationStrategy | "Customizations vary independently. The machine holds a slice of strategies and applies each - it doesn't know or care whether it's sugar or milk. New customization = new struct, plug it in." |
| Ingredient.Consume thread safety | "Check and deduct happen under the same lock. Two concurrent goroutines can't both see enough stock and both succeed. And I notify observers after releasing the lock - if I notified inside it, any observer calling back into Ingredient would deadlock." |
| Explaining notify-after-unlock | "This is the copy-before-notify pattern. I copy the observer slice under the lock, then release the lock, then iterate the copy. The observer code runs with no lock held - zero risk of re-entry deadlock." |
| When time runs out | "I haven't implemented the remaining state structs (PreparingState, DispensingState, MaintenanceState) - they follow the same interface. Each has at most one meaningful operation; the rest return 'not allowed in this state'. Given more time I'd also show the TOCTOU discussion: ValidateRecipe and ConsumeIngredients are two separate steps, so concurrent requests need to be thought through carefully." |

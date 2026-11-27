# Coffee Machine 2 - Whiteboard Session

What lands on the board in a 45-minute LLD interview.
No running code. No Go syntax. Pure whiteboard marks plus the sentences to say out loud.

Use `COFFEE_MACHINE_LLD.md` for the full explanation of *why* each decision was made.
Use this doc to practice the *what* and *how fast*.

---

## Step 1 - Requirements (~5 min)

Write these verbatim. Mark out-of-scope explicitly -- it shows discipline.

```
REQUIREMENTS

1. Prepare Coffee, Tea, Cappuccino, and Latte based on fixed recipes.
2. Validate all ingredients against the recipe before starting.
3. Consume exact recipe quantities at the start of the brewing step.
4. Each ingredient's check+consume is atomic (thread-safe).
5. Alert observers when any ingredient drops below 20% of max capacity.
6. Support zero or more customizations (sugar level, milk type) per order.
7. Apply customizations before validation so recipe changes are caught.
8. Four states: Idle, Preparing, Dispensing, Maintenance.
9. Reject new prepare requests when not in Idle.
10. Manual entry/exit of Maintenance (entry only from Idle).
11. Manual ingredient refilling.

OUT OF SCOPE:
- Order queuing
- Payment
- Automatic fault detection
- Persistent history
- Multi-machine coordination
```

**Say:** "Two design signals jump out. First, the machine behaves completely
differently depending on its current phase -- that is the State Pattern.
Second, beverage types and customizations must be extensible without touching
the machine -- that is Factory and Strategy."

---

## Step 2 - Entities (~3 min)

```
FILTER TEST:
  Owns changing state OR enforces a rule? -> struct (class)
  Just a named set of fixed values?       -> enum/const
  Just data attached to something else?   -> field on the parent

ENTITIES:
  CoffeeMachine       struct  - orchestrator; delegates all ops to current state
  MachineState        interface - 4 impls (Idle, Preparing, Dispensing, Maintenance)
  Ingredient          struct  - owns quantity; thread-safe Consume; fires Observer events
  Recipe              struct  - passive data: name->quantity map (encapsulates internal map)
  Beverage            interface - Coffee, Tea, Cappuccino, Latte
  CustomizationStrategy interface - SugarCustomization, MilkCustomization
  IngredientObserver  interface - AlertService

ENUMS (not structs):
  BeverageType  {unknown(0 sentinel), Coffee, Tea, Latte, Cappuccino}
  SugarLevel    {None, Low, Medium, High}
  MilkType      {Regular, Skim, Almond}
```

**Say:** "Recipe is its own class even though it is just a map. Making it a struct
lets me return a copy from Ingredients() so callers cannot mutate the internal data.
The zero value of BeverageType maps to 'unknown', not Coffee, so an uninitialized
variable hits the factory's error path instead of silently brewing the wrong drink."

---

## Step 3 - Relationships (~3 min)

### Ownership tree

```
CoffeeMachine
  |-- currentState: MachineState       (composition)
  |     IdleState | PreparingState | DispensingState | MaintenanceState
  |
  |-- ingredients: map[name]*Ingredient  (composition)
  |     Ingredient
  |       |-- observers: []IngredientObserver  (aggregation)
  |             AlertService
  |
  |-- currentBeverage: Beverage        (aggregation; nil when idle)
  |     Coffee | Tea | Cappuccino | Latte
  |       |-- recipe: *Recipe          (composition)
  |
  |-- customizations: []Strategy       (aggregation)
        SugarCustomization | MilkCustomization
```

### State Machine (draw this large)

```
                    PrepareBeverage()
  +---------+  (validate + create bev)  +------------+
  |  IDLE   |-------------------------->| PREPARING  |
  +---------+                           +------------+
      | ^                                     |
      | |                                     | Dispense() - brew + consume
      | |                                     v
      |  \                             +------------+
      |   \-- Dispense() -------------|  DISPENSING |
      |      (hand to customer)       +------------+
      |
      | EnterMaintenance()
      v
  +-------------+
  | MAINTENANCE |
  +-------------+
      |
      | ExitMaintenance()
      v
   IDLE
```

**Say:** "The State Pattern replaces a giant if/else in every method. Each state
handles only its own rules. Adding ErrorState or CleaningState means one new file.
CoffeeMachine never changes. That is the Open/Closed Principle."

---

## Step 4 - Class Outlines (~10 min)

```
+------------------------------------------------------+
| CoffeeMachine  (orchestrator)                        |
| ---------------------------------------------------- |
| - currentState     MachineState                      |
| - ingredients      map[string]*Ingredient            |
| - currentBeverage  Beverage  (nil when Idle)         |
| - customizations   []CustomizationStrategy           |
| ---------------------------------------------------- |
| + PrepareBeverage(type string) error  // -> state    |
| + Dispense() error                    // -> state    |
| + EnterMaintenance() error            // -> state    |
| + ExitMaintenance() error             // -> state    |
| + AddCustomization(strategy)                         |
| + ApplyCustomizations(beverage)                      |
| + ClearCustomizations()   <- caller must call between|
|                              orders; not auto-cleared|
| + ConsumeIngredients(recipe) error   // 2-phase      |
| + RefillIngredient(name, amount) error               |
| internal: ChangeState, SetCurrentBeverage            |
+------------------------------------------------------+

+------------------------------------------------------+
| <<interface>> MachineState                           |
| ---------------------------------------------------- |
| PrepareBeverage(machine, type) error                 |
| Dispense(machine) error                              |
| EnterMaintenance(machine) error                      |
| ExitMaintenance(machine) error                       |
| Name() string                                        |
| ---------------------------------------------------- |
| Idle:        accepts prepare, enters maintenance     |
| Preparing:   accepts dispense (brew), rejects rest   |
| Dispensing:  accepts dispense (hand off), rejects rest|
| Maintenance: rejects all; exits on ExitMaintenance   |
+------------------------------------------------------+

+------------------------------------------------------+
| Ingredient  (Observer subject)                       |
| ---------------------------------------------------- |
| - mu          sync.Mutex  <- per-ingredient lock     |
| - name        string                                 |
| - quantity    int                                    |
| - maxCapacity int                                    |
| - observers   []IngredientObserver                   |
| ---------------------------------------------------- |
| + Consume(amount) error  <- atomic check+deduct      |
| + Refill(amount) error                               |
| + IsAvailable(required) bool                         |
| + AddObserver(IngredientObserver)                    |
+------------------------------------------------------+

+------------------------------------------------------+
| <<interface>> Beverage                               |
| ---------------------------------------------------- |
| Name() string                                        |
| Recipe() *Recipe                                     |
| Prepare()  <- narrates brewing; never touches stock  |
| ---------------------------------------------------- |
| Impls: Coffee, Tea, Cappuccino, Latte                |
| Factory: NewBeverage(BeverageType) (Beverage, error) |
|   new type = new struct + one factory case, done     |
+------------------------------------------------------+

+------------------------------------------------------+
| Recipe  (data holder)                                |
| ---------------------------------------------------- |
| - ingredients map[string]int  (unexported)           |
| ---------------------------------------------------- |
| + AddIngredient(name, quantity)                      |
| + Ingredients() map  <- returns a COPY               |
| + RequiredQuantity(name) int                         |
+------------------------------------------------------+

+------------------------------------------------------+
| <<interface>> CustomizationStrategy                  |
| ---------------------------------------------------- |
| Customize(beverage)                                  |
| Description() string                                 |
| ---------------------------------------------------- |
| Impls: SugarCustomization, MilkCustomization         |
+------------------------------------------------------+

+------------------------------------------------------+
| <<interface>> IngredientObserver                     |
| ---------------------------------------------------- |
| OnIngredientLow(ingredient, currentLevel)            |
| ---------------------------------------------------- |
| Impl: AlertService (console; email = new struct)     |
+------------------------------------------------------+
```

---

## Step 5 - Pseudocode (~10 min)

Write 3 key methods. Happy path first, then edge cases.

### IdleState.PrepareBeverage

```
PrepareBeverage(machine, beverageTypeString):
    kind = parseString(beverageTypeString)   // switch/case, case-insensitive
    if unknown: return error

    beverage = NewBeverage(kind)
    if err: return err

    machine.ApplyCustomizations(beverage)    // before validate, so recipe changes count
    if err = machine.validateRecipe(beverage.Recipe()):
        return "cannot prepare X: " + err    // names the missing ingredient

    machine.SetCurrentBeverage(beverage)
    machine.ChangeState(PreparingState)
    return nil
```

**Say:** "String parsing happens here, not in the factory. Parsing user input is
a different concern from constructing the object. The factory takes a typed
BeverageType -- code that doesn't go through user input can call it directly."

**Edge cases out loud:**
- Unknown string -> step 1 returns error; nothing allocated.
- Insufficient stock -> validateRecipe names the missing ingredient.
- Called while Preparing/Dispensing/Maintenance -> those states' own PrepareBeverage
  returns "busy". IdleState.PrepareBeverage is never reached.

---

### PreparingState.Dispense

```
Dispense(machine):
    beverage = machine.CurrentBeverage()
    if nil: return error         // invariant violation; should never happen

    beverage.Prepare()           // narrate brewing (print only)

    if err = machine.ConsumeIngredients(beverage.Recipe()):
        return err               // stock depleted after validation; rare under concurrency

    machine.ChangeState(DispensingState)
    return nil
```

**Edge cases out loud:**
- currentBeverage is nil: invariant violation; return error immediately.
- Stock depleted between validate and this call: ConsumeIngredients re-validates
  internally (two-phase protect). It returns an error. Machine stays in PREPARING.
  Caller can retry or enter maintenance.

---

### Ingredient.Consume (Thread Safety - the most important method)

```
Consume(amount):
    if amount <= 0: return error     // validate before acquiring lock

    lock()
    if quantity < amount:
        unlock()                     // release early - never hold lock and return error
        return "not enough X"

    old = quantity
    quantity -= amount               // check and deduct UNDER SAME LOCK
    level = quantity
    threshold = maxCapacity / 5      // 20%

    toNotify = nil
    if old > threshold AND level <= threshold:  // edge trigger: fires ONCE per crossing
        toNotify = copy(observers)   // snapshot while holding lock

    unlock()                         // release BEFORE notifying - prevents deadlock
                                     // if observer calls back into Ingredient

    for obs in toNotify:
        obs.OnIngredientLow(self, level)

    return nil
```

**Say -- two things interviewers want to hear:**

"Check and deduct happen under the same lock. Two concurrent goroutines cannot
both see sufficient stock and both succeed."

"I notify observers after releasing the lock. If I called them inside the lock
and any observer called back into this Ingredient -- for example to read Quantity() --
the same goroutine would try to acquire a mutex it already holds. That is a deadlock.
Releasing first and iterating a snapshot copy of the observer list prevents it."

---

## Step 6 - Verification Trace (~3 min)

**Scenario:** Latte with Almond milk and Low sugar.

```
Starting: IDLE, Water=1000, CoffeeBeans=500, Milk=800

1. AddCustomization(AlmondMilk)
   AddCustomization(LowSugar)

2. PrepareBeverage("latte")
   -> IdleState.PrepareBeverage
   NewBeverage(BeverageLatte) -> Latte{recipe: Water:100, Beans:50, Milk:150}
   ApplyCustomizations:
     AlmondMilk.Customize  -> "Using almond milk for Latte"
     LowSugar.Customize    -> "Applying low sugar level to Latte"
   validateRecipe: Water 1000>=100 ✓, Beans 500>=50 ✓, Milk 800>=150 ✓
   SetCurrentBeverage(latte), ChangeState(PREPARING)
   State: PREPARING

3. Dispense()   <- brew step
   -> PreparingState.Dispense
   latte.Prepare() -> "Preparing Latte..."
   ConsumeIngredients:
     Water.Consume(100)  -> 1000-100=900  (45%)  threshold=400 no crossing
     Beans.Consume(50)   ->  500-50=450   (45%)  threshold=200 no crossing
     Milk.Consume(150)   ->  800-150=650  (~43%) threshold=300 no crossing
   ChangeState(DISPENSING)
   State: DISPENSING

4. Dispense()   <- collect step
   -> DispensingState.Dispense
   "Dispensing Latte. Enjoy!"
   SetCurrentBeverage(nil), ChangeState(IDLE)
   State: IDLE

Final: IDLE, Water=900, CoffeeBeans=450, Milk=650
No alerts fired (nothing crossed 20%). ✓
```

**Check out loud:** "Machine back to IDLE ✓. currentBeverage nil ✓.
Ingredients reduced by exact recipe amounts ✓. Two Dispense calls: one to brew,
one to hand off ✓."

---

## Step 7 - Extensibility (~5 min)

| Follow-up | What you add | What stays the same |
|---|---|---|
| Add Espresso | New struct + recipe. One const in BeverageType. One factory case. One string case in IdleState. | CoffeeMachine, all states, Ingredient, Strategy, Observer. |
| Add ice level | New `IceLevelCustomization` struct implementing CustomizationStrategy. | `ApplyCustomizations` runs it. CoffeeMachine unchanged. |
| Add email alerts | New `EmailAlertService` implementing IngredientObserver. Register it. | Ingredient, AlertService, CoffeeMachine unchanged. |
| Add ErrorState | New `ErrorState` struct implementing MachineState. Appropriate states transition to it. | All existing state files unchanged. |
| True atomic concurrency | Add machine-level mutex covering validateRecipe+ConsumeIngredients together. | Ingredient's own mutex stays; just wraps a wider critical section. |

---

## Step 8 - Interviewer Follow-up Questions

| Question | What to say |
|---|---|
| "What if two requests arrive simultaneously?" | Currently no machine-level mutex spans the full validate+consume sequence. Each Ingredient.Consume is atomic individually. For concurrent use, wrap validateRecipe+ConsumeIngredients in a machine-level lock or serialize requests through a channel. |
| "Stock depletes between validate and consume?" | Known TOCTOU gap. ConsumeIngredients re-validates internally, so it returns an error rather than producing negative stock. The machine stays in PREPARING; caller can retry or trigger maintenance. |
| "How do you add Espresso?" | New struct + recipe. One const in BeverageType. One factory case. One string case in IdleState. Zero existing files change -- that is OCP in action. |
| "How do you add size (Small/Large)?" | New `SizeCustomization` implementing CustomizationStrategy. `ApplyCustomizations` runs it automatically. |
| "Why no deadlock in observer notification?" | Copy-before-notify. Snapshot observer list while holding lock, release lock, then iterate copy. Observer code runs with no lock held. |
| "What if ClearCustomizations is never called?" | The next order inherits previous customizations. This is intentional -- the design gives callers flexibility (batch orders with same preferences). The fix is to auto-clear in DispensingState.Dispense after handing off the drink. |
| "What is the BeverageType zero value?" | `beverageUnknown = iota` (value 0). An uninitialized BeverageType hits the factory's default case and returns an error instead of silently brewing a Coffee. This is the Go convention for "reserve 0 for unknown". |

---

## Whiteboard Summary (what's on the board when time is called)

```
  REQUIREMENTS           ENTITIES                   STATE MACHINE
  -----------------      ----------------------     ----------------
  10 numbered items      Filter test                4 boxes
  Out-of-scope list      7 entity table             6 arrows labeled
                         Ownership tree             with method names

  CLASS OUTLINES         KEY PSEUDOCODE             TRACE
  ----------------       -------------------        --------
  7 boxes                IdleState.Prepare          Latte order
  Interface vs struct     PreparingState.Dispense   6 steps
  patterns annotated     Ingredient.Consume          ingredient math
                         (thread safety)             no alert check
```

---

## Phrases to Have Ready

| Moment | What to say |
|---|---|
| Before entities | "The core signal is that the machine behaves completely differently depending on its current phase. That is the State Pattern. The secondary signal is extensibility: beverage types and customizations vary independently of the machine. That is Factory and Strategy." |
| Introducing MachineState | "Without State Pattern, every method on CoffeeMachine has an if/else chain on the current state. Adding ErrorState means adding a branch to every method. With the pattern, one new file. Existing code never changes." |
| Introducing NewBeverage | "CoffeeMachine must create beverages without knowing the concrete types. The factory centralizes creation. Adding Espresso is one new struct, one new factory case, zero machine changes." |
| Introducing Strategy | "Customizations vary independently. The machine holds a slice of strategies and calls Customize() on each. It does not know whether it is adding sugar or swapping milk. New customization = new struct, plug it in." |
| Ingredient.Consume | "Check and deduct happen under the same lock -- two concurrent goroutines cannot both see sufficient stock and both succeed. And I notify observers after releasing the lock. If I notified inside it, any observer calling back into Ingredient would deadlock." |
| When time runs out | "The remaining state structs follow the same interface -- at most one meaningful operation each; the rest return 'not allowed in this state'. The important design is here in the pseudocode. Given more time I would also discuss the TOCTOU gap: validateRecipe and ConsumeIngredients are two separate calls. For concurrent use they need a machine-level lock." |

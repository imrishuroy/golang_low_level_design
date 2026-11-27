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

// PrepareBeverage delegates to the current state.
// Design - State Pattern: the machine itself has no if-else on currentState.
// It just forwards the call and trusts the state to do the right thing.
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

// AddCustomization registers a new Strategy. Strategies are applied in order.
func (m *CoffeeMachine) AddCustomization(customization CustomizationStrategy) {
	m.customizations = append(m.customizations, customization)
}

func (m *CoffeeMachine) ClearCustomizations() {
	m.customizations = nil
}

// ApplyCustomizations runs every registered Strategy against the beverage.
// Design - Strategy Pattern: the machine does not know what each strategy does;
// it just calls Customize(). The strategy encapsulates the algorithm.
func (m *CoffeeMachine) ApplyCustomizations(beverage Beverage) {
	for _, customization := range m.customizations {
		customization.Customize(beverage)
	}
}

// ValidateRecipe is the public API for checking availability before committing to preparation.
func (m *CoffeeMachine) ValidateRecipe(kind BeverageType) (bool, error) {
	beverage, err := NewBeverage(kind)
	if err != nil {
		return false, err
	}
	return m.validateRecipe(beverage.Recipe()) == nil, nil
}

// validateRecipe is the internal check used by states. It fails fast: returns
// an error as soon as one ingredient is missing or insufficient.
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

// ConsumeIngredients validates then subtracts.
//
// Two-phase approach: validate the whole recipe first, then consume. This prevents
// partial consumption (e.g. Water deducted but then Milk fails), which would leave
// the machine in an inconsistent state. If validate passes but Consume later fails
// on a single ingredient (possible under heavy concurrency due to TOCTOU), the
// error is surfaced and the caller can decide how to recover.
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

// ChangeState is called by state objects during transitions.
// States call this on the machine rather than mutating it directly, which keeps
// the transition logic inside the state that is responsible for it.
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

// Ingredients returns a shallow copy of the ingredient map so callers cannot
// swap entries in the machine's internal map, though the *Ingredient pointers
// themselves are shared (intentionally -- callers may read Quantity, etc.).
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

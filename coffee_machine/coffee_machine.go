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

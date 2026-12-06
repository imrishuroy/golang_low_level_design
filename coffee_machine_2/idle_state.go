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

// PrepareBeverage parses the user-facing string, validates the recipe, and
// transitions to PreparingState if everything is in order.
//
// The string-to-BeverageType conversion lives here (not in the factory) because
// it is about interpreting user input, while the factory's job is to construct
// the right concrete type. Separation of concerns: parsing vs. creation.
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

	// Apply customizations before validation. Currently SugarCustomization and
	// MilkCustomization only record the preference (they print and return). If
	// a future strategy actually modifies the recipe (e.g. swapping the Milk
	// ingredient quantity for a different milk type), doing this before validation
	// ensures those recipe changes are included in the availability check.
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

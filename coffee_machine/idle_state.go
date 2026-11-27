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

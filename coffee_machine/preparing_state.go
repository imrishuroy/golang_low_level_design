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

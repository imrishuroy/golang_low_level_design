package main

import (
	"errors"
	"fmt"
)

// PreparingState is active while the machine is brewing a beverage.
//
// Design - State Pattern: in this state the machine is busy. Any attempt to
// start a new beverage or enter maintenance is rejected immediately -- no
// conditional logic needed in the caller, the state object handles it.
//
// Transition: Preparing -> Dispensing (once Dispense is called successfully)
type PreparingState struct{}

func (s *PreparingState) PrepareBeverage(machine *CoffeeMachine, beverageType string) error {
	return errors.New("already preparing a beverage; please wait")
}

// Dispense triggers the actual brewing and ingredient consumption.
//
// Two-phase approach: Prepare() first (simulates brewing time / steps), then
// ConsumeIngredients(). ConsumeIngredients re-validates internally before
// subtracting, so if the quantities changed between the IdleState check and
// now (e.g. a concurrent refill or consumption), we catch it here rather than
// producing an incorrect result.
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

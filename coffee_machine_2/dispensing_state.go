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

// Dispense hands the beverage to the customer and returns the machine to Idle.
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

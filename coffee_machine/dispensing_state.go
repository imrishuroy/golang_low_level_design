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

package main

import "fmt"

// MaintenanceState is active while a technician is servicing the machine.
//
// Design - State Pattern: all customer-facing operations are blocked in this
// state. There is no scattered "if inMaintenance { return error }" logic in
// CoffeeMachine methods -- the state object handles every rejection in one place.
//
// Transition: Maintenance -> Idle (via ExitMaintenance)
type MaintenanceState struct{}

func (s *MaintenanceState) PrepareBeverage(machine *CoffeeMachine, beverageType string) error {
	return fmt.Errorf("machine is under maintenance; no beverages available")
}

func (s *MaintenanceState) Dispense(machine *CoffeeMachine) error {
	return fmt.Errorf("machine is under maintenance; cannot dispense")
}

func (s *MaintenanceState) EnterMaintenance(machine *CoffeeMachine) error {
	return fmt.Errorf("already in maintenance mode")
}

func (s *MaintenanceState) ExitMaintenance(machine *CoffeeMachine) error {
	machine.ChangeState(&IdleState{})
	fmt.Println("Maintenance complete. Machine is ready.")
	return nil
}

func (s *MaintenanceState) Name() string {
	return "MAINTENANCE"
}

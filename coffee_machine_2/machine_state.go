package main

// MachineState is the State Pattern interface.
//
// Design - State Pattern: without this pattern, CoffeeMachine would need a
// giant if-else chain in every method: "if currentState == IDLE do X, else if
// PREPARING do Y ...". That is fragile -- every new state means editing every
// method. Instead, each state is its own type. CoffeeMachine delegates to the
// current state object and swaps it out on transitions. Adding OutOfOrderState
// or CleaningState means creating one new struct, not touching CoffeeMachine.
//
// Design - Open/Closed Principle: the system is open for extension (new states)
// but closed for modification (CoffeeMachine stays the same).
type MachineState interface {
	PrepareBeverage(machine *CoffeeMachine, beverageType string) error
	Dispense(machine *CoffeeMachine) error
	EnterMaintenance(machine *CoffeeMachine) error
	ExitMaintenance(machine *CoffeeMachine) error
	Name() string
}

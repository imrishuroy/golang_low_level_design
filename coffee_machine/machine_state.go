package coffeemachine

// MachineState is the State Pattern context interface. Instead of a chain of
// if/else checks in CoffeeMachine ("if state == IDLE do X, if PREPARING do Y"),
// each state is a small concrete type that defines what happens for each
// operation while that state is active. CoffeeMachine delegates every public
// method to its current state, and the state decides the next state (if any).
// This satisfies OCP (add a new state by writing a new struct, no machine
// changes), LSP (every concrete state correctly implements all operations),
// and SRP (each state type has one reason to change: the rules for that phase).
type MachineState interface {
	// PrepareBeverage handles a request to start making a drink.
	PrepareBeverage(machine *CoffeeMachine, beverageType BeverageType) error

	// Dispense advances the beverage lifecycle one step (brew or hand to customer).
	Dispense(machine *CoffeeMachine) error

	// EnterMaintenance handles a request to take the machine out of service.
	EnterMaintenance(machine *CoffeeMachine)

	// ExitMaintenance handles a request to bring the machine back into service.
	ExitMaintenance(machine *CoffeeMachine)

	// StateName returns a short, readable name for this state ("IDLE", etc.).
	StateName() string
}

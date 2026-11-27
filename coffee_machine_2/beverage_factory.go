package main

import "fmt"

// NewBeverage is the Factory function for creating beverages.
//
// Design - Factory Pattern: the caller asks for "give me a Latte" and gets back
// a Beverage interface value. It never sees the concrete *Latte type. This means:
//   - Creation logic lives in one place (here), not scattered across the codebase.
//   - Adding a new beverage (Espresso, Mocha) only requires adding a new case here
//     and a new concrete type -- nothing else changes.
//   - In tests, you can verify creation by checking the Name() or Recipe() on the
//     returned interface without caring about the concrete struct at all.
//
// In Go, a plain function is the idiomatic factory instead of a Factory class.
// A dedicated struct with a CreateBeverage method would work too, but adds no
// real benefit when there is no factory state to maintain.
func NewBeverage(kind BeverageType) (Beverage, error) {
	switch kind {
	case BeverageCoffee:
		return NewCoffee(), nil
	case BeverageTea:
		return NewTea(), nil
	case BeverageLatte:
		return NewLatte(), nil
	case BeverageCappuccino:
		return NewCappuccino(), nil
	default:
		return nil, fmt.Errorf("unknown beverage type: %d", kind)
	}
}

package coffeemachine

import "fmt"

// NewBeverage is the Factory Method. It returns the concrete Beverage for
// beverageType with its recipe pre-populated, or an error for unknown types.
// CoffeeMachine calls this instead of constructing Coffee/Tea/etc. directly,
// so adding a new beverage only requires a new case here and a new file.
func NewBeverage(beverageType BeverageType) (Beverage, error) {
	switch beverageType {
	case Coffee:
		return NewCoffee(), nil
	case Tea:
		return NewTea(), nil
	case Cappuccino:
		return NewCappuccino(), nil
	case Latte:
		return NewLatte(), nil
	default:
		return nil, fmt.Errorf("unsupported beverage type: %v", beverageType)
	}
}

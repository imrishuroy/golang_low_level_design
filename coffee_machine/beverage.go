package coffeemachine

// Beverage is the product interface in the Factory Pattern. NewBeverage
// (beverage_factory.go) returns a Beverage, so CoffeeMachine never imports
// concrete types like Coffee or Tea directly. This satisfies OCP (new drink
// types extend the system without changing the machine) and DIP (the machine
// depends on this abstraction, not on any concrete beverage).
type Beverage interface {
	Name() string
	Recipe() *Recipe
	Prepare()
}

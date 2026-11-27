package coffeemachine

// CustomizationStrategy is the Strategy Pattern interface for beverage
// customizations. CoffeeMachine holds a slice of these and applies each in
// turn, so new customizations (ExtraShot, Decaf, Syrup) are added by writing
// a new struct, not by editing the machine. This satisfies OCP (open for
// extension, closed for modification) and DIP (the machine depends on this
// interface, not on SugarCustomization or MilkCustomization directly).
type CustomizationStrategy interface {
	Customize(beverage Beverage)
	Description() string
}

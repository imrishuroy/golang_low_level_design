package coffeemachine

// BeverageType lists every drink the coffee machine knows how to make.
// Using a typed int instead of a plain string means typos become compile errors.
type BeverageType int

const (
	Coffee BeverageType = iota
	Tea
	Cappuccino
	Latte
)

// String returns a readable name for the beverage type, satisfying fmt.Stringer.
// fmt prints this automatically wherever a BeverageType appears in format strings.
func (b BeverageType) String() string {
	switch b {
	case Coffee:
		return "Coffee"
	case Tea:
		return "Tea"
	case Cappuccino:
		return "Cappuccino"
	case Latte:
		return "Latte"
	default:
		return "Unknown"
	}
}

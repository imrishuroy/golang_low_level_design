package coffeemachine

// Ingredient name constants, used as the shared vocabulary between Recipe
// entries and the CoffeeMachine's ingredient inventory. Centralizing them
// here means a typo becomes a compile error instead of a silent runtime
// mismatch between two different string literals.
const (
	Water       = "Water"
	CoffeeBeans = "CoffeeBeans"
	Milk        = "Milk"
	TeaLeaves   = "TeaLeaves"
	Sugar       = "Sugar"
)

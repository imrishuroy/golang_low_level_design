package coffeemachine

import "fmt"

// Latte is espresso with a larger portion of steamed milk than a cappuccino.
type latte struct {
	name   string
	recipe *Recipe
}

// NewLatte returns a latte Beverage pre-loaded with its fixed recipe.
func NewLatte() Beverage {
	l := &latte{name: "Latte", recipe: NewRecipe()}
	l.recipe.AddIngredient(Water, 150)
	l.recipe.AddIngredient(CoffeeBeans, 50)
	l.recipe.AddIngredient(Milk, 150)
	return l
}

// Name returns the display name of this beverage.
func (l *latte) Name() string { return l.name }

// Recipe returns the ingredients and quantities required to make this beverage.
func (l *latte) Recipe() *Recipe { return l.recipe }

// Prepare narrates the brewing step. Ingredients are consumed by CoffeeMachine
// before this is called, so this method never modifies the inventory.
func (l *latte) Prepare() {
	fmt.Println("Preparing Latte...")
	fmt.Println("Brewing espresso and steaming milk...")
}

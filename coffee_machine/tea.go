package coffeemachine

import "fmt"

// tea is a hot beverage made by steeping tea leaves in hot water.
type tea struct {
	name   string
	recipe *Recipe
}

// NewTea returns a tea Beverage pre-loaded with its fixed recipe.
func NewTea() Beverage {
	t := &tea{name: "Tea", recipe: NewRecipe()}
	t.recipe.AddIngredient(Water, 200)
	t.recipe.AddIngredient(TeaLeaves, 30)
	return t
}

// Name returns the display name of this beverage.
func (t *tea) Name() string { return t.name }

// Recipe returns the ingredients and quantities required to make this beverage.
func (t *tea) Recipe() *Recipe { return t.recipe }

// Prepare narrates the brewing step. Ingredients are consumed by CoffeeMachine
// before this is called, so this method never modifies the inventory.
func (t *tea) Prepare() {
	fmt.Println("Preparing Tea...")
	fmt.Println("Steeping tea leaves...")
}

package coffeemachine

import "fmt"

// Cappuccino is espresso topped with steamed, frothed milk.
type cappuccino struct {
	name   string
	recipe *Recipe
}

// NewCappuccino returns a cappuccino Beverage pre-loaded with its fixed recipe.
func NewCappuccino() Beverage {
	c := &cappuccino{name: "Cappuccino", recipe: NewRecipe()}
	c.recipe.AddIngredient(Water, 150)
	c.recipe.AddIngredient(CoffeeBeans, 50)
	c.recipe.AddIngredient(Milk, 100)
	return c
}

// Name returns the display name of this beverage.
func (c *cappuccino) Name() string { return c.name }

// Recipe returns the ingredients and quantities required to make this beverage.
func (c *cappuccino) Recipe() *Recipe { return c.recipe }

// Prepare narrates the brewing step. Ingredients are consumed by CoffeeMachine
// before this is called, so this method never modifies the inventory.
func (c *cappuccino) Prepare() {
	fmt.Println("Preparing Cappuccino...")
	fmt.Println("Brewing espresso and frothing milk...")
}

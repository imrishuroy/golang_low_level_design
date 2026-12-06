package coffeemachine

import "fmt"

// coffee is a plain black coffee made with water and coffee beans.
type coffee struct {
	name   string
	recipe *Recipe
}

// NewCoffee returns a coffee Beverage pre-loaded with its fixed recipe.
func NewCoffee() Beverage {
	c := &coffee{name: "Coffee", recipe: NewRecipe()}
	c.recipe.AddIngredient(Water, 200)
	c.recipe.AddIngredient(CoffeeBeans, 50)
	return c
}

// Name returns the display name of this beverage.
func (c *coffee) Name() string { return c.name }

// Recipe returns the ingredients and quantities required to make this beverage.
func (c *coffee) Recipe() *Recipe { return c.recipe }

// Prepare narrates the physical brewing step. It never touches ingredient
// inventory; CoffeeMachine validated and consumed ingredients before calling this.
func (c *coffee) Prepare() {
	fmt.Println("Preparing Coffee...")
	fmt.Println("Brewing coffee with coffee beans...")
}

package main

import "fmt"

// Coffee is a concrete Beverage. It satisfies the Beverage interface implicitly.
//
// Design - Factory Pattern: Coffee is created only through NewBeverage(BeverageCoffee)
// in beverage_factory.go. Callers work with the Beverage interface.
type Coffee struct {
	name   string
	recipe *Recipe
}

func NewCoffee() *Coffee {
	recipe := NewRecipe()
	recipe.AddIngredient("CoffeeBeans", 200)
	recipe.AddIngredient("Water", 100)
	return &Coffee{name: "Coffee", recipe: recipe}
}

func (c *Coffee) Name() string    { return c.name }
func (c *Coffee) Recipe() *Recipe { return c.recipe }

func (c *Coffee) Prepare() {
	fmt.Println("Preparing Coffee...")
}

package main

import "fmt"

// Cappuccino is a concrete Beverage with equal parts espresso, steamed milk, and foam.
//
// Design - Factory Pattern: Cappuccino is created only through NewBeverage(BeverageCappuccino).
// The rest of the system works with the Beverage interface and is unaware of this type.
type Cappuccino struct {
	name   string
	recipe *Recipe
}

func NewCappuccino() *Cappuccino {
	recipe := NewRecipe()
	recipe.AddIngredient("Water", 60)
	recipe.AddIngredient("CoffeeBeans", 80)
	recipe.AddIngredient("Milk", 120)
	return &Cappuccino{name: "Cappuccino", recipe: recipe}
}

func (c *Cappuccino) Name() string    { return c.name }
func (c *Cappuccino) Recipe() *Recipe { return c.recipe }

func (c *Cappuccino) Prepare() {
	fmt.Println("Preparing Cappuccino with steamed milk foam...")
}

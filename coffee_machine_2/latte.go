package main

import "fmt"

// Latte is a concrete Beverage with more milk than a regular coffee.
//
// Design - Factory Pattern: Latte is created only through NewBeverage(BeverageLatte)
// in beverage_factory.go. Callers work with the Beverage interface.
type Latte struct {
	name   string
	recipe *Recipe
}

func NewLatte() *Latte {
	recipe := NewRecipe()
	recipe.AddIngredient("Water", 100)
	recipe.AddIngredient("CoffeeBeans", 50)
	recipe.AddIngredient("Milk", 150)
	return &Latte{name: "Latte", recipe: recipe}
}

func (l *Latte) Name() string    { return l.name }
func (l *Latte) Recipe() *Recipe { return l.recipe }

func (l *Latte) Prepare() {
	fmt.Println("Preparing Latte...")
}

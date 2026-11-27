package main

import "fmt"

// Tea is a concrete Beverage. It satisfies the Beverage interface implicitly.
//
// Design - Factory Pattern: Tea is created only through NewBeverage(BeverageTea)
// in beverage_factory.go. The rest of the system sees the Beverage interface,
// never this concrete type.
type Tea struct {
	name   string
	recipe *Recipe
}

func NewTea() *Tea {
	recipe := NewRecipe()
	recipe.AddIngredient("Water", 200)
	recipe.AddIngredient("TeaLeaves", 10)
	return &Tea{name: "Tea", recipe: recipe}
}

func (t *Tea) Name() string    { return t.name }
func (t *Tea) Recipe() *Recipe { return t.recipe }

func (t *Tea) Prepare() {
	fmt.Println("Brewing Tea...")
}

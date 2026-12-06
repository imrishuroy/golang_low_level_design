package main

import "fmt"

// AlertService is a concrete Observer that prints a warning when an ingredient
// runs low. It satisfies IngredientObserver implicitly (no explicit declaration needed).
//
// Design - Open/Closed Principle: to add a new reaction to low stock (send an
// email, trigger a reorder, page on-call staff), create a new type that implements
// IngredientObserver and register it on the Ingredient. AlertService and Ingredient
// stay untouched.
type AlertService struct{}

func (a *AlertService) OnIngredientLow(ingredient *Ingredient, currentLevel int) {
	fmt.Printf("Alert: %s is running low! Current level: %d\n", ingredient.Name(), currentLevel)
}

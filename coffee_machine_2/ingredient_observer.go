package main

// IngredientObserver is the Observer Pattern interface for ingredient level events.
//
// Design - Observer Pattern: objects that care about ingredient levels register
// themselves here and are called automatically when levels drop below the threshold.
// The Ingredient (the "subject" or "publisher") only knows this interface -- it has
// no knowledge of AlertService, email systems, or anything else concrete.
// That decoupling means we can add new observers (email alerts, analytics,
// maintenance scheduler) simply by creating a new type and registering it,
// without changing Ingredient at all. That is the Open/Closed Principle.
type IngredientObserver interface {
	OnIngredientLow(ingredient *Ingredient, currentLevel int)
}

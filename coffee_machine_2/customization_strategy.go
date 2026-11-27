package main

// CustomizationStrategy is the Strategy Pattern interface for beverage customizations.
//
// Design - Strategy Pattern: a customization is an algorithm that can vary
// independently of the beverage being customized. Instead of hard-coding
// "if sugarLevel == HIGH add more sugar" inside CoffeeMachine or Beverage,
// each customization is its own type. The machine holds a list of strategies
// and applies them in order. To add a new customization (ice level, size,
// flavor shot) you create a new type and register it -- nothing else changes.
//
// Design - Composition over Inheritance: we compose behavior by stacking
// strategies at runtime rather than creating a subclass hierarchy like
// HotLatteWithHighSugarAndAlmondMilk. The number of combinations would
// explode with inheritance; with Strategy it stays flat.
type CustomizationStrategy interface {
	Customize(beverage Beverage)
	Description() string
}

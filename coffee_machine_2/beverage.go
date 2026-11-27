package main

// Beverage is the common contract for all drink types.
//
// Design - Interface as abstraction (OOP: program to an interface, not a concrete type).
// Go uses implicit interface satisfaction: any type that provides Name(), Recipe(), and
// Prepare() automatically becomes a Beverage without writing "implements Beverage".
// This means we can add new drink types (Espresso, Mocha) without touching any
// existing code -- the rest of the system just works with the Beverage interface.
type Beverage interface {
	Name() string
	Recipe() *Recipe
	Prepare()
}

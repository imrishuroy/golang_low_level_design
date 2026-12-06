package main

type BeverageType int

const (
	// beverageUnknown is the zero value sentinel. An uninitialized BeverageType
	// variable will hit the default case in NewBeverage and return an error
	// instead of silently producing the wrong drink.
	beverageUnknown    BeverageType = iota
	BeverageCoffee
	BeverageTea
	BeverageLatte
	BeverageCappuccino
)

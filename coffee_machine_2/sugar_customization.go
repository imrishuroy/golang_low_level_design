package main

import "fmt"

// SugarCustomization is a concrete Strategy that adjusts the sugar level.
// It implements CustomizationStrategy and satisfies the interface implicitly.
type SugarCustomization struct {
	sugarLevel SugarLevel
}

func NewSugarCustomization(level SugarLevel) *SugarCustomization {
	return &SugarCustomization{sugarLevel: level}
}

// Customize applies the sugar preference to the beverage.
// In a real machine this would adjust the Sugar ingredient quantity in the recipe;
// here it records the preference for the preparation step.
func (s *SugarCustomization) Customize(beverage Beverage) {
	fmt.Printf("Applying %s sugar level to %s\n", s.sugarLevel, beverage.Name())
}

func (s *SugarCustomization) Description() string {
	return fmt.Sprintf("Sugar: %s", s.sugarLevel)
}

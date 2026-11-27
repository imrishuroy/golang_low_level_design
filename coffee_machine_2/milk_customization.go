package main

import "fmt"

// MilkCustomization is a concrete Strategy that swaps the milk type.
// It implements CustomizationStrategy and satisfies the interface implicitly.
type MilkCustomization struct {
	milkType MilkType
}

func NewMilkCustomization(milkType MilkType) *MilkCustomization {
	return &MilkCustomization{milkType: milkType}
}

// Customize applies the milk preference to the beverage.
// In a production system this would swap or annotate the Milk ingredient entry
// in the recipe; here it records the preference for the preparation step.
func (m *MilkCustomization) Customize(beverage Beverage) {
	fmt.Printf("Using %s milk for %s\n", m.milkType, beverage.Name())
}

func (m *MilkCustomization) Description() string {
	return fmt.Sprintf("Milk: %s", m.milkType)
}

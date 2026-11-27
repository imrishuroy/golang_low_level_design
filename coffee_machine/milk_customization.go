package coffeemachine

import "fmt"

// MilkCustomization applies a chosen milk type to a beverage.
type MilkCustomization struct {
	milkType MilkType
}

// NewMilkCustomization creates a strategy that substitutes the specified milk
// variety into the beverage without changing the base recipe's milk quantity.
func NewMilkCustomization(milkType MilkType) *MilkCustomization {
	return &MilkCustomization{milkType: milkType}
}

// Customize records the milk type choice. It does not modify the recipe's
// ingredient quantities because milk customization substitutes the milk
// variety (Regular -> Almond), not the amount. The base recipe already
// specifies how much milk to use; ConsumeIngredients deducts that amount
// regardless of which variety is chosen.
func (m *MilkCustomization) Customize(beverage Beverage) {
	fmt.Printf("Using %v milk\n", m.milkType)
}

func (m *MilkCustomization) Description() string {
	return fmt.Sprintf("Milk: %v", m.milkType)
}

var _ CustomizationStrategy = (*MilkCustomization)(nil)

package coffeemachine

import "fmt"

// sugarQty maps each SugarLevel to the grams of sugar added to the recipe.
// Keeping it here (not in SugarLevel) means sugar quantities are a
// customization concern, not a data-model concern.
var sugarQty = map[SugarLevel]int{
	None:   0,
	Low:    5,
	Medium: 10,
	High:   15,
}

// SugarCustomization applies a chosen sugar level to a beverage.
type SugarCustomization struct {
	sugarLevel SugarLevel
}

// NewSugarCustomization creates a strategy that adds the appropriate sugar
// quantity for the given level to the beverage's recipe before brewing.
func NewSugarCustomization(sugarLevel SugarLevel) *SugarCustomization {
	return &SugarCustomization{sugarLevel: sugarLevel}
}

// Customize adds the appropriate amount of sugar to the beverage's recipe so
// that ConsumeIngredients deducts it from stock. None-level is a no-op.
func (s *SugarCustomization) Customize(beverage Beverage) {
	qty := sugarQty[s.sugarLevel]
	if qty > 0 {
		beverage.Recipe().AddIngredient(Sugar, qty)
	}
	fmt.Printf("Adding %v sugar level\n", s.sugarLevel)
}

func (s *SugarCustomization) Description() string {
	return fmt.Sprintf("Sugar: %v", s.sugarLevel)
}

var _ CustomizationStrategy = (*SugarCustomization)(nil)

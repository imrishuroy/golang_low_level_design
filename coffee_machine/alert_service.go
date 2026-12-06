package coffeemachine

import "fmt"

// AlertService is a concrete IngredientObserver that logs a warning
// whenever an ingredient's stock drops below the low-stock threshold.
type AlertService struct{}

// NewAlertService creates an AlertService.
func NewAlertService() *AlertService {
	return &AlertService{}
}

// OnIngredientLow logs a low-stock warning for ingredient.
func (a *AlertService) OnIngredientLow(ingredient *Ingredient, currentLevel int) {
	fmt.Printf("ALERT: %v is running low, current level is %v\n", ingredient.Name(), currentLevel)
}

// Compile-time check that *AlertService satisfies IngredientObserver.
var _ IngredientObserver = (*AlertService)(nil)

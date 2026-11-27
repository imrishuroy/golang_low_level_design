package coffeemachine

// Recipe defines the ingredients and quantities required to prepare a beverage.
// It is a plain data holder; validation against actual stock happens in
// CoffeeMachine, keeping this type single-purpose (SRP).
type Recipe struct {
	// ingredients maps ingredient name to required quantity.
	// Lowercase means unexported: callers must go through the methods below.
	ingredients map[string]int
}

// NewRecipe creates an empty recipe with no ingredients.
func NewRecipe() *Recipe {
	return &Recipe{ingredients: make(map[string]int)}
}

// AddIngredient sets the required quantity for an ingredient in this recipe.
func (r *Recipe) AddIngredient(name string, quantity int) {
	r.ingredients[name] = quantity
}

// Ingredients returns a copy of the recipe's required ingredients so callers
// cannot mutate the recipe's internal state through the returned map.
func (r *Recipe) Ingredients() map[string]int {
	out := make(map[string]int, len(r.ingredients))
	for name, quantity := range r.ingredients {
		out[name] = quantity
	}
	return out
}

// RequiredQuantity returns the quantity required for the given ingredient,
// or 0 if the recipe doesn't use it.
func (r *Recipe) RequiredQuantity(name string) int {
	return r.ingredients[name]
}

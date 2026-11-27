package main

// Recipe describes the ingredients a beverage needs and how much of each.
// It is owned by the Beverage that uses it (composition).
//
// Design - Encapsulation: the internal map is unexported and accessed only through
// methods. Callers cannot accidentally mutate the recipe after it is built.
type Recipe struct {
	ingredients map[string]int
}

// NewRecipe creates an empty recipe. Use AddIngredients to build it up step by step.
// This is a simple builder-style approach: construction happens in several calls
// rather than one big constructor call. It keeps each beverage's NewXxx() function
// readable -- you see each ingredient on its own line instead of a dense map literal.
//
// NewRecipeWithIngredients is provided for cases where you already have a map handy
// (e.g. in tests). Both constructors are valid -- choose whichever reads more clearly.
func NewRecipe() *Recipe {
	return &Recipe{ingredients: make(map[string]int)}
}

// NewRecipeWithIngredients creates a Recipe from a pre-built map.
// The map is copied defensively so the caller's map cannot affect the recipe later.
// Without the copy, changing input["Water"] after calling this function would silently
// change what the recipe requires -- a subtle bug that is hard to track down.
func NewRecipeWithIngredients(input map[string]int) *Recipe {
	r := NewRecipe()
	for name, quantity := range input {
		r.ingredients[name] = quantity
	}
	return r
}

func (r *Recipe) AddIngredient(name string, quantity int) {
	r.ingredients[name] = quantity
}

// Ingredients returns a copy of the ingredients map.
// Returning the internal map directly would let callers mutate it, breaking the
// recipe for anyone else who holds the same Beverage. The copy keeps the recipe
// immutable from the caller's perspective.
func (r *Recipe) Ingredients() map[string]int {
	result := make(map[string]int, len(r.ingredients))
	for name, quantity := range r.ingredients {
		result[name] = quantity
	}
	return result
}

// RequiredQuantity returns 0 for unknown ingredients (Go zero-value for int).
func (r *Recipe) RequiredQuantity(name string) int {
	return r.ingredients[name]
}

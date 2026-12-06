package main

import "testing"

func TestCoffeeMachineBeverageCycle(t *testing.T) {
	machine, err := NewCoffeeMachine()
	if err != nil {
		t.Fatal(err)
	}
	machine.AddCustomization(NewMilkCustomization(Almond))
	machine.AddCustomization(NewSugarCustomization(Low))
	if err := machine.PrepareBeverage("latte"); err != nil {
		t.Fatal(err)
	}
	if machine.CurrentState().Name() != "PREPARING" || machine.CurrentBeverage().Name() != "Latte" {
		t.Fatal("expected a latte in preparing state")
	}
	if err := machine.EnterMaintenance(); err == nil {
		t.Fatal("maintenance must not start while preparing")
	}
	if err := machine.Dispense(); err != nil {
		t.Fatal(err)
	}
	if machine.CurrentState().Name() != "DISPENSING" {
		t.Fatal("expected dispensing state")
	}
	if got := machine.Ingredients()["Milk"].Quantity(); got != 650 {
		t.Fatalf("milk remaining = %d, want 650", got)
	}
	if err := machine.Dispense(); err != nil {
		t.Fatal(err)
	}
	if machine.CurrentState().Name() != "IDLE" || machine.CurrentBeverage() != nil {
		t.Fatal("expected idle state and no current beverage")
	}
}

func TestAllBeverageTypes(t *testing.T) {
	machine, err := NewCoffeeMachine()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"coffee", "tea", "latte", "cappuccino"} {
		if err := machine.PrepareBeverage(name); err != nil {
			t.Fatalf("PrepareBeverage(%s): %v", name, err)
		}
		if err := machine.Dispense(); err != nil {
			t.Fatalf("Dispense after %s prepare: %v", name, err)
		}
		if err := machine.Dispense(); err != nil {
			t.Fatalf("Dispense (collect) after %s: %v", name, err)
		}
	}
}

func TestMachineErrorsAndMaintenance(t *testing.T) {
	machine, err := NewCoffeeMachine()
	if err != nil {
		t.Fatal(err)
	}
	// Completely unknown string should error.
	if err := machine.PrepareBeverage("unknown"); err == nil {
		t.Fatal("expected error for unknown beverage type")
	}
	// Confirm machine is still idle after the failed request.
	if machine.CurrentState().Name() != "IDLE" {
		t.Fatal("expected machine to remain idle after failed request")
	}
	if err := machine.EnterMaintenance(); err != nil {
		t.Fatal(err)
	}
	if err := machine.PrepareBeverage("coffee"); err == nil {
		t.Fatal("expected error while in maintenance")
	}
	if err := machine.ExitMaintenance(); err != nil {
		t.Fatal(err)
	}
	if machine.CurrentState().Name() != "IDLE" {
		t.Fatal("expected idle state after maintenance")
	}
}

func TestConsumeIngredientsValidatesBeforeConsumption(t *testing.T) {
	machine, err := NewCoffeeMachine()
	if err != nil {
		t.Fatal(err)
	}
	// Milk has 800 but we ask for 900 -- validation should fail and Water must be untouched.
	recipe := NewRecipeWithIngredients(map[string]int{"Water": 10, "Milk": 900})
	if err := machine.ConsumeIngredients(recipe); err == nil {
		t.Fatal("expected insufficient milk error")
	}
	if got := machine.Ingredients()["Water"].Quantity(); got != 1000 {
		t.Fatalf("water remaining = %d, want 1000 (two-phase validation should prevent partial consumption)", got)
	}
}

func TestRecipeCopiesIngredients(t *testing.T) {
	input := map[string]int{"Water": 10}
	recipe := NewRecipeWithIngredients(input)

	// Mutating the original map must not affect the recipe.
	input["Water"] = 20

	// Mutating the returned copy must not affect the recipe either.
	got := recipe.Ingredients()
	got["Water"] = 30

	if want := 10; recipe.RequiredQuantity("Water") != want {
		t.Fatalf("required water = %d, want %d", recipe.RequiredQuantity("Water"), want)
	}
}

func TestCustomizationDescriptions(t *testing.T) {
	if got := NewMilkCustomization(Almond).Description(); got != "Milk: almond" {
		t.Fatalf("milk description = %q", got)
	}
	if got := NewSugarCustomization(Low).Description(); got != "Sugar: low" {
		t.Fatalf("sugar description = %q", got)
	}
}

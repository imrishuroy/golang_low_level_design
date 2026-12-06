package coffeemachine

import "testing"

// noopObserver satisfies IngredientObserver without doing anything;
// tests don't care about alerts, only about state/inventory behavior.
type noopObserver struct{}

func (noopObserver) OnIngredientLow(ingredient *Ingredient, currentLevel int) {}

// fakeStrategy is a test double for CustomizationStrategy that records
// whether (and with what beverage) it was invoked.
type fakeStrategy struct {
	called bool
	got    Beverage
}

func (f *fakeStrategy) Customize(b Beverage) {
	f.called = true
	f.got = b
}

func (f *fakeStrategy) Description() string { return "fake customization" }

func TestCoffeeMachine_PrepareBeverage_Success(t *testing.T) {
	m := NewCoffeeMachine(DefaultIngredients(), noopObserver{})

	err := m.PrepareBeverage(Coffee)

	if err != nil {
		t.Fatalf("PrepareBeverage(Coffee) error = %v, want nil", err)
	}
	if got := m.State().StateName(); got != "PREPARING" {
		t.Errorf("State().StateName() = %q, want %q", got, "PREPARING")
	}
}

func TestCoffeeMachine_PrepareBeverage_InsufficientIngredients(t *testing.T) {
	tinyIngredients := map[string]*Ingredient{
		Water:       NewIngredient(Water, 1, 100),
		CoffeeBeans: NewIngredient(CoffeeBeans, 1, 100),
	}
	m := NewCoffeeMachine(tinyIngredients, noopObserver{})

	err := m.PrepareBeverage(Coffee)

	if err == nil {
		t.Fatal("PrepareBeverage(Coffee) error = nil, want an error (insufficient ingredients)")
	}
	if got := m.State().StateName(); got != "IDLE" {
		t.Errorf("State().StateName() = %q, want %q (should stay Idle after rejection)", got, "IDLE")
	}
}

func TestCoffeeMachine_PrepareBeverage_RejectedWhileAlreadyPreparing(t *testing.T) {
	m := NewCoffeeMachine(DefaultIngredients(), noopObserver{})

	if err := m.PrepareBeverage(Coffee); err != nil {
		t.Fatalf("first PrepareBeverage(Coffee) error = %v, want nil", err)
	}

	err := m.PrepareBeverage(Tea)

	if err == nil {
		t.Fatal("second PrepareBeverage(Tea) error = nil, want an error (already preparing)")
	}
	if got := m.State().StateName(); got != "PREPARING" {
		t.Errorf("State().StateName() = %q, want %q (unchanged)", got, "PREPARING")
	}
}

func TestCoffeeMachine_FullDispenseCycleConsumesIngredients(t *testing.T) {
	m := NewCoffeeMachine(DefaultIngredients(), noopObserver{})

	if err := m.PrepareBeverage(Coffee); err != nil {
		t.Fatalf("PrepareBeverage(Coffee) error = %v, want nil", err)
	}

	// First Dispense(): PreparingState applies customizations, brews, and
	// consumes ingredients, then transitions to DispensingState.
	if err := m.Dispense(); err != nil {
		t.Fatalf("first Dispense() error = %v, want nil", err)
	}
	if got := m.State().StateName(); got != "DISPENSING" {
		t.Errorf("State().StateName() = %q, want %q", got, "DISPENSING")
	}

	water := m.Ingredients()[Water]
	if got, want := water.Quantity(), 1000-200; got != want {
		t.Errorf("Water.Quantity() after first Dispense = %d, want %d", got, want)
	}

	// Second Dispense(): DispensingState hands over the beverage and
	// returns to IdleState.
	if err := m.Dispense(); err != nil {
		t.Fatalf("second Dispense() error = %v, want nil", err)
	}
	if got := m.State().StateName(); got != "IDLE" {
		t.Errorf("State().StateName() = %q, want %q", got, "IDLE")
	}
	if m.CurrentBeverage() != nil {
		t.Errorf("CurrentBeverage() = %v, want nil after dispensing completes", m.CurrentBeverage())
	}
}

func TestCoffeeMachine_MaintenanceBlocksPreparationUntilExited(t *testing.T) {
	m := NewCoffeeMachine(DefaultIngredients(), noopObserver{})

	m.EnterMaintenance()
	if got := m.State().StateName(); got != "MAINTENANCE" {
		t.Fatalf("State().StateName() = %q, want %q", got, "MAINTENANCE")
	}

	if err := m.PrepareBeverage(Coffee); err == nil {
		t.Error("PrepareBeverage(Coffee) during maintenance error = nil, want an error")
	}

	m.ExitMaintenance()
	if got := m.State().StateName(); got != "IDLE" {
		t.Fatalf("State().StateName() = %q, want %q", got, "IDLE")
	}

	if err := m.PrepareBeverage(Coffee); err != nil {
		t.Errorf("PrepareBeverage(Coffee) after exiting maintenance error = %v, want nil", err)
	}
}

func TestCoffeeMachine_ApplyCustomizationsCallsRegisteredStrategies(t *testing.T) {
	m := NewCoffeeMachine(DefaultIngredients(), noopObserver{})
	fake := &fakeStrategy{}
	m.AddCustomization(fake)

	if err := m.PrepareBeverage(Tea); err != nil {
		t.Fatalf("PrepareBeverage(Tea) error = %v, want nil", err)
	}
	beverage := m.CurrentBeverage()
	if beverage == nil {
		t.Fatal("CurrentBeverage() = nil, want the beverage just prepared")
	}

	// First Dispense triggers PreparingState which calls ApplyCustomizations internally.
	if err := m.Dispense(); err != nil {
		t.Fatalf("Dispense() error = %v, want nil", err)
	}

	if !fake.called {
		t.Error("fakeStrategy.Customize was never called; Dispense should invoke every registered strategy")
	}
	if fake.got != beverage {
		t.Errorf("fakeStrategy received %v, want the same beverage instance %v", fake.got, beverage)
	}
}

func TestCoffeeMachine_ClearCustomizationsRemovesStrategies(t *testing.T) {
	m := NewCoffeeMachine(DefaultIngredients(), noopObserver{})
	fake := &fakeStrategy{}
	m.AddCustomization(fake)
	m.ClearCustomizations()

	if err := m.PrepareBeverage(Coffee); err != nil {
		t.Fatalf("PrepareBeverage(Coffee) error = %v, want nil", err)
	}
	// Dispense triggers ApplyCustomizations; since we cleared, fake should not be called.
	if err := m.Dispense(); err != nil {
		t.Fatalf("Dispense() error = %v, want nil", err)
	}

	if fake.called {
		t.Error("fakeStrategy.Customize was called, but it should have been cleared before Dispense")
	}
}

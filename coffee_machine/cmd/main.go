package main

import (
	"fmt"

	cm "github.com/rishu/coffee_machine"
)

func main() {
	m := cm.NewCoffeeMachine(cm.DefaultIngredients(), cm.NewAlertService())

	fmt.Println("=== Coffee Machine Demo ===")
	m.DisplayStatus()

	// --- Happy path: plain coffee ---
	// Machine is IDLE. PrepareBeverage validates the recipe and moves to PREPARING.
	fmt.Println("\n--- Preparing Coffee ---")
	if err := m.PrepareBeverage(cm.Coffee); err != nil {
		fmt.Println("Error:", err)
	}
	// First Dispense: PREPARING state brews the beverage and moves to DISPENSING.
	if err := m.Dispense(); err != nil {
		fmt.Println("Error:", err)
	}
	// Second Dispense: DISPENSING state hands the cup to the customer and returns to IDLE.
	if err := m.Dispense(); err != nil {
		fmt.Println("Error:", err)
	}

	// --- Happy path: tea with medium sugar ---
	// Customizations registered here are applied automatically during the first
	// Dispense call (inside PreparingState), before the beverage is brewed.
	fmt.Println("\n--- Preparing Tea with Medium Sugar ---")
	m.AddCustomization(cm.NewSugarCustomization(cm.Medium))
	if err := m.PrepareBeverage(cm.Tea); err != nil {
		fmt.Println("Error:", err)
	}
	// First Dispense: applies medium sugar customization, brews, moves to DISPENSING.
	if err := m.Dispense(); err != nil {
		fmt.Println("Error:", err)
	}
	// Second Dispense: hands the cup to the customer and returns to IDLE.
	if err := m.Dispense(); err != nil {
		fmt.Println("Error:", err)
	}
	m.ClearCustomizations()

	// --- Happy path: cappuccino (no customizations) ---
	fmt.Println("\n--- Preparing Cappuccino ---")
	if err := m.PrepareBeverage(cm.Cappuccino); err != nil {
		fmt.Println("Error:", err)
	}
	if err := m.Dispense(); err != nil {
		fmt.Println("Error:", err)
	}
	if err := m.Dispense(); err != nil {
		fmt.Println("Error:", err)
	}

	// --- Happy path: latte with high sugar and almond milk ---
	fmt.Println("\n--- Preparing Latte with High Sugar and Almond Milk ---")
	m.AddCustomization(cm.NewSugarCustomization(cm.High))
	m.AddCustomization(cm.NewMilkCustomization(cm.Almond))
	if err := m.PrepareBeverage(cm.Latte); err != nil {
		fmt.Println("Error:", err)
	}
	// First Dispense: applies both customizations, brews, moves to DISPENSING.
	// Water drops to 300 (30% of 1000), triggering the low-stock alert.
	if err := m.Dispense(); err != nil {
		fmt.Println("Error:", err)
	}
	if err := m.Dispense(); err != nil {
		fmt.Println("Error:", err)
	}
	m.ClearCustomizations()

	m.DisplayStatus()

	// --- Failure case: machine in MAINTENANCE rejects all preparation requests ---
	fmt.Println("\n--- Testing Maintenance Mode ---")
	m.EnterMaintenance()
	if err := m.PrepareBeverage(cm.Coffee); err != nil {
		fmt.Println("Error:", err)
	}
	m.ExitMaintenance()

	// --- Failure case: second PrepareBeverage while PREPARING is rejected ---
	fmt.Println("\n--- Testing Double-Prepare Rejection ---")
	if err := m.PrepareBeverage(cm.Coffee); err != nil {
		fmt.Println("Error:", err)
	}
	// Machine is now PREPARING. A second request is rejected; state stays PREPARING.
	if err := m.PrepareBeverage(cm.Tea); err != nil {
		fmt.Println("Error:", err)
	}
	if err := m.Dispense(); err != nil {
		fmt.Println("Error:", err)
	}
	if err := m.Dispense(); err != nil {
		fmt.Println("Error:", err)
	}

	// --- Ingredient refill after low stock ---
	fmt.Println("\n--- Refilling Ingredients ---")
	m.RefillIngredient(cm.CoffeeBeans, 200)
	m.RefillIngredient(cm.Milk, 300)
	m.RefillIngredient(cm.Water, 500)

	m.DisplayStatus()
}

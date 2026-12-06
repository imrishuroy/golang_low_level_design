package main

import "fmt"

func main() {
	machine, err := NewCoffeeMachine()
	if err != nil {
		fmt.Println("Failed to initialize machine:", err)
		return
	}

	machine.DisplayStatus()

	// --- Plain coffee ---
	fmt.Println("\n>> Ordering a Coffee")
	if err := machine.PrepareBeverage("coffee"); err != nil {
		fmt.Println("Error:", err)
		return
	}
	if err := machine.Dispense(); err != nil { // brew
		fmt.Println("Error:", err)
		return
	}
	if err := machine.Dispense(); err != nil { // collect
		fmt.Println("Error:", err)
		return
	}

	// --- Customized latte ---
	fmt.Println("\n>> Ordering a Latte with almond milk and high sugar")
	machine.AddCustomization(NewMilkCustomization(Almond))
	machine.AddCustomization(NewSugarCustomization(High))
	if err := machine.PrepareBeverage("latte"); err != nil {
		fmt.Println("Error:", err)
		return
	}
	if err := machine.Dispense(); err != nil {
		fmt.Println("Error:", err)
		return
	}
	if err := machine.Dispense(); err != nil {
		fmt.Println("Error:", err)
		return
	}
	machine.ClearCustomizations()

	// --- Tea ---
	fmt.Println("\n>> Ordering a Tea")
	if err := machine.PrepareBeverage("tea"); err != nil {
		fmt.Println("Error:", err)
		return
	}
	if err := machine.Dispense(); err != nil {
		fmt.Println("Error:", err)
		return
	}
	if err := machine.Dispense(); err != nil {
		fmt.Println("Error:", err)
		return
	}

	// --- Maintenance cycle ---
	fmt.Println("\n>> Entering maintenance for refill")
	if err := machine.EnterMaintenance(); err != nil {
		fmt.Println("Error:", err)
		return
	}
	if err := machine.RefillIngredient("Milk", 500); err != nil {
		fmt.Println("Refill error:", err)
	}
	if err := machine.ExitMaintenance(); err != nil {
		fmt.Println("Error:", err)
		return
	}

	// --- Cappuccino ---
	fmt.Println("\n>> Ordering a Cappuccino")
	if err := machine.PrepareBeverage("cappuccino"); err != nil {
		fmt.Println("Error:", err)
		return
	}
	if err := machine.Dispense(); err != nil {
		fmt.Println("Error:", err)
		return
	}
	if err := machine.Dispense(); err != nil {
		fmt.Println("Error:", err)
		return
	}

	machine.DisplayStatus()
}

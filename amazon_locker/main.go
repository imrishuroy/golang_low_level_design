// Command amazon_locker is a small interactive demo of the Locker system
// described in docs/DESIGN.md. Run it with:
//
//	go run ./amazon_locker
//
// It's meant to be read top-to-bottom as a tour of the public API: every
// menu option maps directly to one exported Locker method.
package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

func main() {
	fmt.Println("=== Amazon Locker ===")
	fmt.Println("A small locker station with 2 Small, 2 Medium, and 1 Large compartment.")
	fmt.Println()

	locker := NewLocker([]*Compartment{
		NewCompartment("S1", Small),
		NewCompartment("S2", Small),
		NewCompartment("M1", Medium),
		NewCompartment("M2", Medium),
		NewCompartment("L1", Large),
	}, WithSizeFallback())

	reader := bufio.NewReader(os.Stdin)

	for {
		printMenu()
		switch readChoice(reader) {
		case 1:
			handleDeposit(reader, locker)
		case 2:
			handlePickup(reader, locker)
		case 3:
			handleReserveAndConfirm(reader, locker)
		case 4:
			handleOpenExpiredCompartments(locker)
		case 5:
			handleRemoveExpiredPackage(reader, locker)
		case 6:
			handleMaintenance(reader, locker)
		case 7:
			printStatus(locker)
		case 0:
			fmt.Println("Goodbye!")
			return
		default:
			fmt.Println("Invalid choice, please pick one of the numbers above.")
		}
		fmt.Println()
	}
}

// printMenu prints the interactive menu options to stdout.
func printMenu() {
	fmt.Println("What would you like to do?")
	fmt.Println("1. Deposit a package (driver)")
	fmt.Println("2. Pick up a package (customer)")
	fmt.Println("3. Reserve + confirm a deposit (two-phase flow)")
	fmt.Println("4. Staff: open all expired compartments")
	fmt.Println("5. Staff: remove an expired package (frees the compartment)")
	fmt.Println("6. Staff: mark a compartment out of service / back in service")
	fmt.Println("7. Show locker status")
	fmt.Println("0. Exit")
	fmt.Print("> ")
}

// readChoice reads a numeric menu selection from stdin, returning -1 on parse error.
func readChoice(reader *bufio.Reader) int {
	line := readLine(reader)
	choice, err := strconv.Atoi(line)
	if err != nil {
		return -1
	}
	return choice
}

// readLine reads one line from stdin and returns it with leading/trailing whitespace trimmed.
func readLine(reader *bufio.Reader) string {
	line, _ := reader.ReadString('\n')
	return strings.TrimSpace(line)
}

// readSize prompts the user for S/M/L and returns the corresponding Size constant.
// The bool return is false when the input is unrecognised; callers should abort on false.
func readSize(reader *bufio.Reader) (Size, bool) {
	fmt.Print("Size (S/M/L): ")
	switch strings.ToUpper(readLine(reader)) {
	case "S":
		return Small, true
	case "M":
		return Medium, true
	case "L":
		return Large, true
	default:
		fmt.Println("Unrecognized size, please enter S, M, or L.")
		return Small, false
	}
}

// handleDeposit prompts for a package size and calls DepositPackage, printing the resulting code.
func handleDeposit(reader *bufio.Reader, locker *Locker) {
	size, ok := readSize(reader)
	if !ok {
		return
	}

	code, err := locker.DepositPackage(size)
	if err != nil {
		fmt.Printf("Deposit failed: %v\n", err)
		return
	}
	fmt.Printf("Deposit succeeded! Give this code to the customer: %s\n", code)
}

// handlePickup prompts for an access code and calls Pickup, opening the compartment on success.
func handlePickup(reader *bufio.Reader, locker *Locker) {
	fmt.Print("Access code: ")
	code := readLine(reader)

	if err := locker.Pickup(code); err != nil {
		fmt.Printf("Pickup failed: %v\n", err)
		return
	}
	fmt.Println("Pickup succeeded! Compartment door opened.")
}

// handleReserveAndConfirm runs the two-phase deposit flow: reserve, then confirm or cancel.
func handleReserveAndConfirm(reader *bufio.Reader, locker *Locker) {
	size, ok := readSize(reader)
	if !ok {
		return
	}

	reservationID, err := locker.ReserveCompartment(size)
	if err != nil {
		fmt.Printf("Reservation failed: %v\n", err)
		return
	}
	fmt.Printf("Compartment opened and held under reservation %s.\n", reservationID)
	fmt.Println("Place the package, then choose what happens next:")
	fmt.Println("  1. Confirm the deposit")
	fmt.Println("  2. Cancel the reservation")
	fmt.Print("> ")

	switch readChoice(reader) {
	case 1:
		code, err := locker.ConfirmDeposit(reservationID)
		if err != nil {
			fmt.Printf("Confirmation failed: %v\n", err)
			return
		}
		fmt.Printf("Deposit confirmed! Give this code to the customer: %s\n", code)
	case 2:
		if err := locker.CancelReservation(reservationID); err != nil {
			fmt.Printf("Cancellation failed: %v\n", err)
			return
		}
		fmt.Println("Reservation cancelled, compartment freed.")
	default:
		fmt.Println("Invalid choice; reservation left pending (it will expire on its own).")
	}
}

// handleOpenExpiredCompartments calls OpenExpiredCompartments and prints which doors were opened.
func handleOpenExpiredCompartments(locker *Locker) {
	opened := locker.OpenExpiredCompartments()
	if len(opened) == 0 {
		fmt.Println("No expired compartments to open.")
		return
	}
	fmt.Println("Opened the following expired compartments for staff to clear:")
	for _, c := range opened {
		fmt.Printf("  - %s (%s)\n", c.ID(), c.Size())
	}
}

// handleRemoveExpiredPackage prompts for an expired token code and calls RemoveExpiredPackage.
func handleRemoveExpiredPackage(reader *bufio.Reader, locker *Locker) {
	fmt.Print("Access code of the expired package: ")
	code := readLine(reader)

	if err := locker.RemoveExpiredPackage(code); err != nil {
		fmt.Printf("Could not clear that package: %v\n", err)
		return
	}
	fmt.Println("Package cleared; compartment is available again.")
}

// handleMaintenance prompts for a compartment ID and marks it out of service or back in service.
func handleMaintenance(reader *bufio.Reader, locker *Locker) {
	fmt.Print("Compartment ID: ")
	id := readLine(reader)

	fmt.Println("1. Mark out of service")
	fmt.Println("2. Mark back in service")
	fmt.Print("> ")

	var err error
	switch readChoice(reader) {
	case 1:
		err = locker.MarkOutOfService(id)
	case 2:
		err = locker.MarkInService(id)
	default:
		fmt.Println("Invalid choice.")
		return
	}
	if err != nil {
		fmt.Printf("Could not update compartment: %v\n", err)
		return
	}
	fmt.Println("Compartment updated.")
}

// printStatus prints a table of every compartment's ID, size, and current status.
func printStatus(locker *Locker) {
	fmt.Println("Compartment | Size   | Status")
	fmt.Println("------------|--------|----------")
	for _, c := range locker.compartments {
		fmt.Printf("%-11s | %-6s | %s\n", c.ID(), c.Size(), c.Status())
	}
}

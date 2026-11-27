package main

import (
	"crypto/rand"
	"fmt"
	"math/big"
)

// generateCode produces a 6-digit numeric access code. An access token
// guards a physical package, so we use crypto/rand (a cryptographically
// secure source) rather than math/rand -- the article flags this
// explicitly: "In a real system, you'd use a cryptographically secure
// random generator."
func generateCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", fmt.Errorf("generating access code: %w", err)
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

// generateReservationID produces an identifier for a two-phase reservation
// (see Locker.ReserveCompartment). Unlike the customer-facing access code,
// nobody reads this aloud, so a random hex string is fine.
func generateReservationID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generating reservation id: %w", err)
	}
	return fmt.Sprintf("%x", b), nil
}

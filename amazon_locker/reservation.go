package main

import "time"

// ReservationTTL bounds how long a driver has between opening a compartment
// (ReserveCompartment) and confirming the package is actually inside
// (ConfirmDeposit) before the hold is released automatically. See
// "Extensibility #3: two-phase deposit" in docs/DESIGN.md for the full
// reasoning.
const ReservationTTL = 2 * time.Minute

// Reservation represents a temporary hold on a Compartment between the
// moment a driver opens the door and the moment they confirm the package
// was placed inside. It only exists to support the optional two-phase
// deposit flow (ReserveCompartment -> ConfirmDeposit / CancelReservation in
// locker.go); the default single-phase DepositPackage flow never creates
// one, because the base requirements don't ask for this extra step.
type Reservation struct {
	id          string
	compartment *Compartment
	expiresAt   time.Time
}

// NewReservation creates a hold on compartment that lapses at expiresAt if
// nobody confirms or cancels it first.
func NewReservation(id string, compartment *Compartment, expiresAt time.Time) *Reservation {
	return &Reservation{id: id, compartment: compartment, expiresAt: expiresAt}
}

// IsExpired reports whether the driver ran out of time to confirm the
// deposit. Like AccessToken, this goes through timeNow() so tests can
// simulate the timeout without sleeping.
func (r *Reservation) IsExpired() bool {
	return !timeNow().Before(r.expiresAt)
}

// ID returns the reservation identifier handed to the driver by
// ReserveCompartment.
func (r *Reservation) ID() string {
	return r.id
}

// Compartment returns the compartment this reservation is holding.
func (r *Reservation) Compartment() *Compartment {
	return r.compartment
}

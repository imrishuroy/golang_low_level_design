package main

import "errors"

// Sentinel errors for the locker system. Callers can compare against these
// with errors.Is (or a plain == for these simple cases) instead of parsing
// error strings, and each one maps to exactly one line in the requirements.
var (
	// ErrNoCompartmentAvailable: "Return an error. The driver would need to
	// try a different locker location or come back later."
	ErrNoCompartmentAvailable = errors.New("no available compartment of the requested size")

	// ErrInvalidAccessToken covers both "this code was never issued" and
	// "this code was already redeemed". Once a token is picked up we delete
	// it from the lookup map (see Locker.clearDeposit), so a second attempt
	// with the same code is indistinguishable from a code that never
	// existed. The article calls this out explicitly: distinguishing the
	// two would need an extra "used tokens" set for marginal UX benefit.
	ErrInvalidAccessToken = errors.New("invalid access token code")

	// ErrAccessTokenExpired is kept separate from ErrInvalidAccessToken
	// because it's actionable: the user's package is still in the locker,
	// they just need to contact support instead of retyping their code.
	ErrAccessTokenExpired = errors.New("access token has expired")

	// ErrAccessTokenNotExpired guards RemoveExpiredPackage: staff can only
	// force-clear a compartment once its token has actually expired, so a
	// still-valid pickup can't be evicted early.
	ErrAccessTokenNotExpired = errors.New("access token has not expired yet")

	// ErrCompartmentNotFound backs the staff maintenance operations, which
	// look a compartment up by ID.
	ErrCompartmentNotFound = errors.New("compartment not found")

	// ErrReservationNotFound / ErrReservationExpired back the two-phase
	// reserve/confirm deposit flow (see "Extensibility #3" in
	// docs/DESIGN.md and ReserveCompartment/ConfirmDeposit in locker.go).
	ErrReservationNotFound = errors.New("reservation not found")
	ErrReservationExpired  = errors.New("reservation has expired; the compartment was released")

	// ErrNoTokenAvailable is returned when generateAccessToken cannot find a
	// unique code after the maximum number of retries. In practice this only
	// occurs when the entire 6-digit code space (10^6 codes) is exhausted.
	ErrNoTokenAvailable = errors.New("no access token code available; locker code space is full")
)

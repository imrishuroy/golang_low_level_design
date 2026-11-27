package main

import (
	"errors"
	"testing"
	"time"
)

// ---------------------------------------------------------------------
// Test helpers: a controllable clock so we can exercise 7-day token
// expiry and 2-minute reservation expiry without sleeping in tests.
// ---------------------------------------------------------------------

// freezeClock pins timeNow() to a fixed instant and returns a func that
// restores the real clock. Use it at the top of a test with `defer`.
func freezeClock(at time.Time) (restore func()) {
	timeNow = func() time.Time { return at }
	return func() { timeNow = time.Now }
}

// advanceClock moves the currently frozen clock forward by d. Call
// freezeClock first.
func advanceClock(d time.Duration) {
	current := timeNow()
	timeNow = func() time.Time { return current.Add(d) }
}

func newTestLocker(opts ...Option) *Locker {
	compartments := []*Compartment{
		NewCompartment("S1", Small),
		NewCompartment("M1", Medium),
		NewCompartment("L1", Large),
	}
	return NewLocker(compartments, opts...)
}

// ---------------------------------------------------------------------
// DepositPackage
// ---------------------------------------------------------------------

func TestDepositPackage_Success(t *testing.T) {
	l := newTestLocker()

	code, err := l.DepositPackage(Medium)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(code) != 6 {
		t.Errorf("expected a 6-digit code, got %q", code)
	}

	mediumCompartment := l.compartments[1]
	if !mediumCompartment.IsOccupied() {
		t.Error("expected the medium compartment to be marked occupied")
	}
}

func TestDepositPackage_NoCompartmentAvailable(t *testing.T) {
	l := newTestLocker() // only one Medium compartment

	if _, err := l.DepositPackage(Medium); err != nil {
		t.Fatalf("first deposit should succeed, got: %v", err)
	}

	_, err := l.DepositPackage(Medium)
	if !errors.Is(err, ErrNoCompartmentAvailable) {
		t.Errorf("expected ErrNoCompartmentAvailable, got %v", err)
	}
}

func TestDepositPackage_NoFallbackByDefault(t *testing.T) {
	l := newTestLocker() // no WithSizeFallback option
	if _, err := l.DepositPackage(Medium); err != nil {
		t.Fatalf("unexpected error filling the only medium slot: %v", err)
	}

	// A second medium package should be rejected even though a Large
	// compartment is free -- base requirements say match exactly.
	_, err := l.DepositPackage(Medium)
	if !errors.Is(err, ErrNoCompartmentAvailable) {
		t.Errorf("expected ErrNoCompartmentAvailable without fallback, got %v", err)
	}
}

func TestDepositPackage_SizeFallback(t *testing.T) {
	l := newTestLocker(WithSizeFallback())
	if _, err := l.DepositPackage(Medium); err != nil {
		t.Fatalf("unexpected error filling the only medium slot: %v", err)
	}

	// With fallback enabled, a second Medium package should spill into the
	// free Large compartment instead of being rejected.
	code, err := l.DepositPackage(Medium)
	if err != nil {
		t.Fatalf("expected fallback to Large to succeed, got: %v", err)
	}
	if code == "" {
		t.Error("expected a non-empty access code")
	}

	largeCompartment := l.compartments[2]
	if !largeCompartment.IsOccupied() {
		t.Error("expected the large compartment to absorb the overflow medium package")
	}
}

func TestDepositPackage_FallbackNeverGoesSmaller(t *testing.T) {
	l := newTestLocker(WithSizeFallback())

	smallCompartment := l.compartments[0]
	smallCompartment.MarkOccupied() // only compartment is occupied already

	// Requesting Small with fallback enabled must NOT wrap around to a
	// smaller-than-requested size (there isn't one here, but it also must
	// not incorrectly hand out Medium/Large in the wrong direction here --
	// this asserts fallback only ever searches upward).
	_, err := l.DepositPackage(Small)
	if err != nil {
		t.Fatalf("expected fallback to a larger compartment, got error: %v", err)
	}
	if !l.compartments[1].IsOccupied() {
		t.Error("expected the Small request to fall back to the Medium compartment")
	}
}

func TestDepositPackage_SkipsOutOfServiceCompartment(t *testing.T) {
	l := newTestLocker()
	if err := l.MarkOutOfService("M1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	_, err := l.DepositPackage(Medium)
	if !errors.Is(err, ErrNoCompartmentAvailable) {
		t.Errorf("expected ErrNoCompartmentAvailable for an out-of-service compartment, got %v", err)
	}
}

// ---------------------------------------------------------------------
// Pickup
// ---------------------------------------------------------------------

func TestPickup_Success(t *testing.T) {
	l := newTestLocker()
	code, err := l.DepositPackage(Medium)
	if err != nil {
		t.Fatalf("unexpected error depositing: %v", err)
	}

	if err := l.Pickup(code); err != nil {
		t.Fatalf("unexpected error on pickup: %v", err)
	}

	mediumCompartment := l.compartments[1]
	if !mediumCompartment.IsAvailable() {
		t.Error("expected the compartment to be available again after pickup")
	}
	if _, exists := l.accessTokenMapping[code]; exists {
		t.Error("expected the access token to be removed from the mapping after pickup")
	}
}

func TestPickup_EmptyCode(t *testing.T) {
	l := newTestLocker()
	if err := l.Pickup(""); !errors.Is(err, ErrInvalidAccessToken) {
		t.Errorf("expected ErrInvalidAccessToken for an empty code, got %v", err)
	}
}

func TestPickup_UnknownCode(t *testing.T) {
	l := newTestLocker()
	if err := l.Pickup("000000"); !errors.Is(err, ErrInvalidAccessToken) {
		t.Errorf("expected ErrInvalidAccessToken for an unknown code, got %v", err)
	}
}

func TestPickup_AlreadyUsedCodeLooksInvalid(t *testing.T) {
	l := newTestLocker()
	code, _ := l.DepositPackage(Medium)
	if err := l.Pickup(code); err != nil {
		t.Fatalf("unexpected error on first pickup: %v", err)
	}

	// The requirements are explicit that "wrong code" and "already used
	// code" should look identical to the caller.
	if err := l.Pickup(code); !errors.Is(err, ErrInvalidAccessToken) {
		t.Errorf("expected ErrInvalidAccessToken for a replayed code, got %v", err)
	}
}

func TestPickup_ExpiredToken(t *testing.T) {
	restore := freezeClock(time.Now())
	defer restore()

	l := newTestLocker()
	code, err := l.DepositPackage(Medium)
	if err != nil {
		t.Fatalf("unexpected error depositing: %v", err)
	}

	advanceClock(AccessTokenTTL + time.Second)

	if err := l.Pickup(code); !errors.Is(err, ErrAccessTokenExpired) {
		t.Errorf("expected ErrAccessTokenExpired, got %v", err)
	}

	// The compartment must stay occupied and the token must remain in the
	// map -- only staff can clear an expired deposit.
	if !l.compartments[1].IsOccupied() {
		t.Error("expected the compartment to remain occupied after an expired pickup attempt")
	}
	if _, exists := l.accessTokenMapping[code]; !exists {
		t.Error("expected the expired token to remain in the mapping until staff clears it")
	}
}

// ---------------------------------------------------------------------
// Staff operations: OpenExpiredCompartments / RemoveExpiredPackage
// ---------------------------------------------------------------------

func TestOpenExpiredCompartments(t *testing.T) {
	restore := freezeClock(time.Now())
	defer restore()

	l := newTestLocker()
	_, err := l.DepositPackage(Small)
	if err != nil {
		t.Fatalf("unexpected error depositing: %v", err)
	}
	if _, err := l.DepositPackage(Medium); err != nil {
		t.Fatalf("unexpected error depositing: %v", err)
	}

	advanceClock(AccessTokenTTL + time.Second)

	opened := l.OpenExpiredCompartments()
	if len(opened) != 2 {
		t.Errorf("expected 2 expired compartments to open, got %d", len(opened))
	}
}

func TestRemoveExpiredPackage(t *testing.T) {
	restore := freezeClock(time.Now())
	defer restore()

	l := newTestLocker()
	code, err := l.DepositPackage(Medium)
	if err != nil {
		t.Fatalf("unexpected error depositing: %v", err)
	}

	advanceClock(AccessTokenTTL + time.Second)

	if err := l.RemoveExpiredPackage(code); err != nil {
		t.Fatalf("unexpected error removing expired package: %v", err)
	}

	if !l.compartments[1].IsAvailable() {
		t.Error("expected the compartment to be available again after staff removal")
	}

	// The compartment should now be re-allocatable.
	if _, err := l.DepositPackage(Medium); err != nil {
		t.Errorf("expected the freed compartment to accept a new deposit, got %v", err)
	}
}

func TestRemoveExpiredPackage_RefusesNonExpiredToken(t *testing.T) {
	l := newTestLocker()
	code, err := l.DepositPackage(Medium)
	if err != nil {
		t.Fatalf("unexpected error depositing: %v", err)
	}

	if err := l.RemoveExpiredPackage(code); !errors.Is(err, ErrAccessTokenNotExpired) {
		t.Errorf("expected ErrAccessTokenNotExpired, got %v", err)
	}
}

// ---------------------------------------------------------------------
// Maintenance: MarkOutOfService / MarkInService
// ---------------------------------------------------------------------

func TestMarkOutOfServiceThenInService(t *testing.T) {
	l := newTestLocker()

	if err := l.MarkOutOfService("M1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := l.DepositPackage(Medium); !errors.Is(err, ErrNoCompartmentAvailable) {
		t.Errorf("expected deposits to skip the out-of-service compartment, got %v", err)
	}

	if err := l.MarkInService("M1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := l.DepositPackage(Medium); err != nil {
		t.Errorf("expected the repaired compartment to accept a deposit, got %v", err)
	}
}

func TestMarkOutOfService_UnknownID(t *testing.T) {
	l := newTestLocker()
	if err := l.MarkOutOfService("does-not-exist"); !errors.Is(err, ErrCompartmentNotFound) {
		t.Errorf("expected ErrCompartmentNotFound, got %v", err)
	}
}

// ---------------------------------------------------------------------
// Two-phase deposit: ReserveCompartment / ConfirmDeposit / CancelReservation
// ---------------------------------------------------------------------

func TestReserveThenConfirmDeposit(t *testing.T) {
	l := newTestLocker()

	reservationID, err := l.ReserveCompartment(Medium)
	if err != nil {
		t.Fatalf("unexpected error reserving: %v", err)
	}
	if !l.compartments[1].IsOccupied() {
		t.Error("expected the reserved compartment to be marked occupied")
	}

	code, err := l.ConfirmDeposit(reservationID)
	if err != nil {
		t.Fatalf("unexpected error confirming: %v", err)
	}
	if code == "" {
		t.Error("expected a non-empty access code after confirmation")
	}

	// The reservation should be gone, replaced by a normal access token.
	if _, exists := l.reservationMapping[reservationID]; exists {
		t.Error("expected the reservation to be removed after confirmation")
	}
	if err := l.Pickup(code); err != nil {
		t.Errorf("expected the confirmed token to work for pickup, got %v", err)
	}
}

func TestCancelReservation(t *testing.T) {
	l := newTestLocker()

	reservationID, err := l.ReserveCompartment(Medium)
	if err != nil {
		t.Fatalf("unexpected error reserving: %v", err)
	}

	if err := l.CancelReservation(reservationID); err != nil {
		t.Fatalf("unexpected error cancelling: %v", err)
	}
	if !l.compartments[1].IsAvailable() {
		t.Error("expected the compartment to be free again after cancelling")
	}

	// The reservation should no longer be confirmable.
	if _, err := l.ConfirmDeposit(reservationID); !errors.Is(err, ErrReservationNotFound) {
		t.Errorf("expected ErrReservationNotFound after cancellation, got %v", err)
	}
}

func TestReservationExpiresIfNeverConfirmed(t *testing.T) {
	restore := freezeClock(time.Now())
	defer restore()

	l := newTestLocker()
	reservationID, err := l.ReserveCompartment(Medium)
	if err != nil {
		t.Fatalf("unexpected error reserving: %v", err)
	}

	advanceClock(ReservationTTL + time.Second)
	l.ExpireReservations()

	if !l.compartments[1].IsAvailable() {
		t.Error("expected an unconfirmed reservation to release its compartment after the TTL")
	}
	if _, err := l.ConfirmDeposit(reservationID); !errors.Is(err, ErrReservationNotFound) {
		t.Errorf("expected ErrReservationNotFound for an expired reservation, got %v", err)
	}
}

func TestConfirmDeposit_UnknownReservation(t *testing.T) {
	l := newTestLocker()
	if _, err := l.ConfirmDeposit("does-not-exist"); !errors.Is(err, ErrReservationNotFound) {
		t.Errorf("expected ErrReservationNotFound, got %v", err)
	}
}

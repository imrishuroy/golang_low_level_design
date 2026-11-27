package main

import "sync"

// Locker is the system's orchestrator and its only public entry point.
// Everything a delivery driver or a customer does goes through Locker: it
// owns every Compartment, owns the AccessToken lookup table, and is the
// only class that knows how deposit, pickup, and staff maintenance are
// wired together end to end. AccessToken and Compartment each manage a
// narrow slice of state (expiry, physical occupancy); Locker is the one
// that coordinates them into a workflow.
type Locker struct {
	mu                 sync.Mutex // guards all mutable fields; every public method acquires it
	compartments       []*Compartment
	compartmentByID    map[string]*Compartment // O(1) lookup by ID for staff operations
	accessTokenMapping map[string]*AccessToken
	reservationMapping map[string]*Reservation // Extensibility #3: two-phase deposit
	allowSizeFallback  bool                    // Extensibility #1: size fallback
}

// Option configures optional Locker behavior at construction time. This is
// Go's "functional options" pattern: it lets us add new configuration
// knobs later (like allowSizeFallback) without changing the signature of
// NewLocker or resorting to a constructor with a growing list of positional
// bool parameters that are easy to mix up at the call site.
type Option func(*Locker)

// WithSizeFallback lets a package be placed in a larger compartment when no
// exact-size compartment is free instead of rejecting the deposit. This is
// "Extensibility #1" from the article. It's off by default because the
// base requirements are explicit: "For now, match the size exactly. If
// there's no compartment of the right size, reject the deposit."
func WithSizeFallback() Option {
	return func(l *Locker) {
		l.allowSizeFallback = true
	}
}

// NewLocker wires a Locker around a fixed set of physical compartments.
// Compartments are supplied by the caller (dependency injection) rather
// than created internally, which keeps Locker decoupled from how many
// compartments of each size a given physical location has.
func NewLocker(compartments []*Compartment, opts ...Option) *Locker {
	byID := make(map[string]*Compartment, len(compartments))
	for _, c := range compartments {
		byID[c.ID()] = c
	}
	l := &Locker{
		compartments:       compartments,
		compartmentByID:    byID,
		accessTokenMapping: make(map[string]*AccessToken),
		reservationMapping: make(map[string]*Reservation),
	}
	for _, opt := range opts {
		opt(l)
	}
	return l
}

// ---------------------------------------------------------------------
// Single-phase flow -- the core requirements' happy path.
// ---------------------------------------------------------------------

// DepositPackage finds a free compartment of the requested size, opens it,
// marks it occupied, and returns a fresh access token code.
//
// Notice it only returns the code, never the compartment. The driver
// doesn't need to know which compartment it is -- they just walk up and see
// which door popped open. The code is what gets relayed to the customer
// (by some other system; notification is explicitly out of scope here).
func (l *Locker) DepositPackage(size Size) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	compartment := l.getAvailableCompartment(size)
	if compartment == nil {
		return "", ErrNoCompartmentAvailable
	}

	// Generate the token before touching compartment state.
	// If generation fails, the compartment was never marked Occupied so no rollback is needed.
	accessToken, err := l.generateAccessToken(compartment)
	if err != nil {
		return "", err
	}

	compartment.Open()
	compartment.MarkOccupied()
	l.accessTokenMapping[accessToken.Code()] = accessToken

	return accessToken.Code(), nil
}

// Pickup validates a customer's access token and, if it checks out, opens
// the compartment it belongs to. It returns nothing on success -- the only
// feedback the customer needs is the door opening in front of them -- and a
// specific error when it doesn't, so the caller can show a helpful message.
func (l *Locker) Pickup(tokenCode string) error {
	if tokenCode == "" {
		return ErrInvalidAccessToken
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	accessToken, exists := l.accessTokenMapping[tokenCode]
	if !exists {
		return ErrInvalidAccessToken
	}

	if accessToken.IsExpired() {
		// We deliberately leave the token in the map and the compartment
		// marked Occupied. The package is still physically sitting there;
		// staff has to run OpenExpiredCompartments + RemoveExpiredPackage
		// before this compartment (or code) can be reused.
		return ErrAccessTokenExpired
	}

	compartment := accessToken.Compartment()
	compartment.Open()
	l.clearDeposit(accessToken)
	return nil
}

// OpenExpiredCompartments is a staff-only operation: it opens every
// compartment whose access token has expired so staff can physically pull
// the package out and return it to sender. It returns the compartments it
// opened (a caller-friendly detail the article's pseudocode skips) so a UI
// -- or main.go's demo -- can tell staff exactly which doors to check.
//
// This does NOT free the compartments. A compartment only becomes
// available again once staff confirms the physical removal by calling
// RemoveExpiredPackage.
func (l *Locker) OpenExpiredCompartments() []*Compartment {
	l.mu.Lock()
	defer l.mu.Unlock()

	var opened []*Compartment
	for _, accessToken := range l.accessTokenMapping {
		if accessToken.IsExpired() {
			compartment := accessToken.Compartment()
			compartment.Open()
			opened = append(opened, compartment)
		}
	}
	return opened
}

// RemoveExpiredPackage is the cleanup step the article mentions but leaves
// out of scope ("staff would later call a separate method to mark packages
// as removed"). A runnable demo needs it, so we implement it here: staff
// has physically taken the package out of an expired compartment, so we
// free the compartment and forget its token.
//
// It refuses to act on a token that hasn't actually expired -- staff can't
// use this to evict a customer who still has time left on their code.
func (l *Locker) RemoveExpiredPackage(tokenCode string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	accessToken, exists := l.accessTokenMapping[tokenCode]
	if !exists {
		return ErrInvalidAccessToken
	}
	if !accessToken.IsExpired() {
		return ErrAccessTokenNotExpired
	}
	l.clearDeposit(accessToken)
	return nil
}

// ---------------------------------------------------------------------
// Extensibility #2: compartments that are broken or under maintenance.
// ---------------------------------------------------------------------

// MarkOutOfService pulls a compartment out of the allocation pool, e.g.
// because its door or lock is broken. getAvailableCompartment automatically
// skips it from then on, since it only ever asks Compartment.IsAvailable().
func (l *Locker) MarkOutOfService(compartmentID string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	compartment := l.findByID(compartmentID)
	if compartment == nil {
		return ErrCompartmentNotFound
	}
	compartment.MarkOutOfService()
	return nil
}

// MarkInService returns a previously broken compartment to the pool once
// staff has repaired it.
func (l *Locker) MarkInService(compartmentID string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	compartment := l.findByID(compartmentID)
	if compartment == nil {
		return ErrCompartmentNotFound
	}
	compartment.MarkInService()
	return nil
}

// ---------------------------------------------------------------------
// Extensibility #3: two-phase deposit (reserve, then confirm).
// ---------------------------------------------------------------------

// ReserveCompartment opens a compartment of the requested size and holds it
// for the driver, without generating an access token yet. Pair this with
// ConfirmDeposit when you need to guarantee a package was actually placed
// before handing out a customer code -- e.g. once the locker has weight
// sensors or a "close the door" signal to trigger confirmation.
//
// DepositPackage remains the default, single-phase flow; nothing about it
// changes when this extension is used elsewhere in the system.
func (l *Locker) ReserveCompartment(size Size) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	compartment := l.getAvailableCompartment(size)
	if compartment == nil {
		return "", ErrNoCompartmentAvailable
	}

	compartment.Open()
	// Borrowing "Occupied" to mean "held, not yet confirmed" is intentional:
	// from the allocator's point of view, a reserved compartment must not
	// be handed to anyone else, which is exactly what Occupied already
	// guarantees. We don't need a fourth CompartmentStatus for this.
	compartment.MarkOccupied()

	reservationID, err := generateReservationID()
	if err != nil {
		compartment.MarkFree()
		return "", err
	}
	reservation := NewReservation(reservationID, compartment, timeNow().Add(ReservationTTL))
	l.reservationMapping[reservationID] = reservation

	return reservationID, nil
}

// ConfirmDeposit finalizes a reservation once the driver has actually
// placed the package, generating the access token the Pickup flow needs.
func (l *Locker) ConfirmDeposit(reservationID string) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	reservation, exists := l.reservationMapping[reservationID]
	if !exists {
		return "", ErrReservationNotFound
	}
	if reservation.IsExpired() {
		l.releaseReservation(reservation)
		return "", ErrReservationExpired
	}

	compartment := reservation.Compartment()
	accessToken, err := l.generateAccessToken(compartment)
	if err != nil {
		// Token generation failed; release the reservation immediately so the
		// compartment is not locked for the full ReservationTTL. The caller
		// must start a fresh ReserveCompartment cycle.
		l.releaseReservation(reservation)
		return "", err
	}
	l.accessTokenMapping[accessToken.Code()] = accessToken
	delete(l.reservationMapping, reservationID)

	return accessToken.Code(), nil
}

// CancelReservation releases a hold the driver never completed -- e.g. they
// opened the door and changed their mind, or the deposit failed.
func (l *Locker) CancelReservation(reservationID string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	reservation, exists := l.reservationMapping[reservationID]
	if !exists {
		return ErrReservationNotFound
	}
	l.releaseReservation(reservation)
	return nil
}

// ExpireReservations sweeps reservations that were never confirmed within
// ReservationTTL, freeing their compartments back to the pool. A production
// system would run this on a timer (or lazily, on next allocation); our
// demo and tests call it explicitly to keep the behavior easy to see.
func (l *Locker) ExpireReservations() {
	l.mu.Lock()
	defer l.mu.Unlock()

	for id, reservation := range l.reservationMapping {
		if reservation.IsExpired() {
			reservation.Compartment().MarkFree()
			delete(l.reservationMapping, id)
		}
	}
}

func (l *Locker) releaseReservation(reservation *Reservation) {
	reservation.Compartment().MarkFree()
	delete(l.reservationMapping, reservation.ID())
}

// ---------------------------------------------------------------------
// Internal helpers.
// ---------------------------------------------------------------------

// getAvailableCompartment is the allocation entry point every deposit-style
// operation (DepositPackage, ReserveCompartment) goes through. Without size
// fallback it's a single O(n) scan for an exact size match, matching the
// base requirements exactly. With fallback enabled, it walks sizeOrder
// starting at the requested size, so a SMALL package can land in a MEDIUM
// or LARGE compartment, but a LARGE package never gets squeezed into
// something smaller than itself.
func (l *Locker) getAvailableCompartment(size Size) *Compartment {
	if !l.allowSizeFallback {
		return l.findAvailableOfSize(size)
	}

	startIndex := 0
	for i, s := range sizeOrder {
		if s == size {
			startIndex = i
			break
		}
	}
	for i := startIndex; i < len(sizeOrder); i++ {
		if compartment := l.findAvailableOfSize(sizeOrder[i]); compartment != nil {
			return compartment
		}
	}
	return nil
}

func (l *Locker) findAvailableOfSize(size Size) *Compartment {
	for _, c := range l.compartments {
		if c.Size() == size && c.IsAvailable() {
			return c
		}
	}
	return nil
}

// findByID is O(1) via the compartmentByID map built at construction time.
func (l *Locker) findByID(id string) *Compartment {
	return l.compartmentByID[id] // returns nil if not found, matching prior behaviour
}

// maxTokenRetries caps how many times generateAccessToken attempts to mint a
// unique code. With a 6-digit space (10^6 codes) this only matters when the
// locker is nearly full; at that point we prefer a fast error over an infinite spin.
const maxTokenRetries = 10

// generateAccessToken mints a token for compartment with a fresh, unique
// code and a 7-day expiry. It retries up to maxTokenRetries times to avoid
// a collision with an existing live token, then returns ErrNoTokenAvailable
// rather than spinning forever.
func (l *Locker) generateAccessToken(compartment *Compartment) (*AccessToken, error) {
	for range maxTokenRetries {
		code, err := generateCode()
		if err != nil {
			return nil, err
		}
		if _, exists := l.accessTokenMapping[code]; exists {
			continue
		}
		expiresAt := timeNow().Add(AccessTokenTTL)
		return NewAccessToken(code, expiresAt, compartment), nil
	}
	return nil, ErrNoTokenAvailable
}

// clearDeposit is the single place that "closes out" a deposit: it frees
// the compartment and removes the token from the lookup map. Both a
// successful Pickup and a staff RemoveExpiredPackage funnel through here so
// the two facts (compartment is free / token is gone) can never drift out
// of sync with each other.
func (l *Locker) clearDeposit(accessToken *AccessToken) {
	compartment := accessToken.Compartment()
	compartment.MarkFree()
	delete(l.accessTokenMapping, accessToken.Code())
}

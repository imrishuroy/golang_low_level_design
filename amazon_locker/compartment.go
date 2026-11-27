package main

// Compartment is a single physical locker slot. It's the only entity that
// represents something you can touch: a door, a size, a lock.
//
// Design decision (see docs/DESIGN.md, "Where should occupancy live?"):
// Compartment owns and manages its own physical state -- whether it's
// available, holding a package, or pulled out of service for maintenance.
// Locker never reaches in and flips this state directly; it only ever asks
// IsAvailable() and trusts the answer, or calls MarkOccupied/MarkFree/
// MarkOutOfService/MarkInService to request a transition. That's the
// "Information Expert" principle: the object that owns the data is the
// object responsible for changing it correctly.
type Compartment struct {
	id     string
	size   Size
	status CompartmentStatus
}

// NewCompartment creates a compartment of the given size and ID. New
// compartments always start out Available.
func NewCompartment(id string, size Size) *Compartment {
	return &Compartment{
		id:     id,
		size:   size,
		status: Available,
	}
}

func (c *Compartment) ID() string {
	return c.id
}

func (c *Compartment) Size() Size {
	return c.size
}

func (c *Compartment) Status() CompartmentStatus {
	return c.status
}

// IsAvailable reports whether a package can be deposited here right now.
// This is the only question Locker's allocation logic ever asks a
// Compartment (see getAvailableCompartment in locker.go).
func (c *Compartment) IsAvailable() bool {
	return c.status == Available
}

// IsOccupied reports whether a package (or an unconfirmed reservation) is
// currently assigned to this compartment.
func (c *Compartment) IsOccupied() bool {
	return c.status == Occupied
}

// MarkOccupied is called the moment a compartment is handed out, either via
// a straight deposit or via a two-phase reservation (see locker.go).
func (c *Compartment) MarkOccupied() {
	c.status = Occupied
}

// MarkFree returns the compartment to service after a pickup, a staff
// removal, or a cancelled/expired reservation.
//
// It deliberately does nothing if the compartment is currently
// OutOfService: freeing a package should never silently put a broken door
// back into the allocation pool. Only an explicit MarkInService() call can
// do that, because that's a staff decision ("we fixed it"), not a side
// effect of somebody picking up a package.
func (c *Compartment) MarkFree() {
	if c.status == OutOfService {
		return
	}
	c.status = Available
}

// MarkOutOfService pulls this compartment out of the allocation pool, e.g.
// because its lock or door motor failed. getAvailableCompartment skips it
// automatically since IsAvailable() now returns false.
func (c *Compartment) MarkOutOfService() {
	c.status = OutOfService
}

// MarkInService is the staff action that undoes MarkOutOfService once a
// compartment has been repaired. It's a no-op if the compartment wasn't
// out of service to begin with.
func (c *Compartment) MarkInService() {
	if c.status == OutOfService {
		c.status = Available
	}
}

// Open triggers the physical unlock mechanism. Real hardware would drive a
// solenoid or motor here and auto-relock after ~30 seconds; this codebase
// simulates that by printing to stdout so a learner running main.go can see
// exactly when a door "opens". Swap this out for a real hardware driver
// call in production.
func (c *Compartment) Open() {
	println("[hardware] compartment", c.id, "unlocked")
}

package main

import "testing"

func TestNewCompartmentStartsAvailable(t *testing.T) {
	c := NewCompartment("S1", Small)

	if !c.IsAvailable() {
		t.Error("a new compartment should start Available")
	}
	if c.IsOccupied() {
		t.Error("a new compartment should not be occupied")
	}
	if c.ID() != "S1" {
		t.Errorf("expected ID %q, got %q", "S1", c.ID())
	}
	if c.Size() != Small {
		t.Errorf("expected size %v, got %v", Small, c.Size())
	}
}

func TestMarkOccupiedThenMarkFree(t *testing.T) {
	c := NewCompartment("S1", Small)

	c.MarkOccupied()
	if !c.IsOccupied() {
		t.Error("expected compartment to be occupied")
	}
	if c.IsAvailable() {
		t.Error("an occupied compartment should not be available")
	}

	c.MarkFree()
	if !c.IsAvailable() {
		t.Error("expected compartment to be available again after MarkFree")
	}
}

func TestMarkOutOfServiceIsSkippedByAvailability(t *testing.T) {
	c := NewCompartment("S1", Small)

	c.MarkOutOfService()
	if c.IsAvailable() {
		t.Error("an out-of-service compartment should not be available")
	}
	if c.Status() != OutOfService {
		t.Errorf("expected status %v, got %v", OutOfService, c.Status())
	}
}

func TestMarkFreeDoesNotOverrideOutOfService(t *testing.T) {
	c := NewCompartment("S1", Small)
	c.MarkOccupied()
	c.MarkOutOfService()

	// A pickup or staff cleanup calling MarkFree should NOT silently put a
	// broken compartment back into rotation.
	c.MarkFree()
	if c.Status() != OutOfService {
		t.Errorf("MarkFree should not clear OutOfService, got status %v", c.Status())
	}
}

func TestMarkInServiceRestoresAvailability(t *testing.T) {
	c := NewCompartment("S1", Small)
	c.MarkOutOfService()

	c.MarkInService()
	if !c.IsAvailable() {
		t.Error("expected compartment to be available after MarkInService")
	}
}

func TestMarkInServiceNoOpWhenAlreadyInService(t *testing.T) {
	c := NewCompartment("S1", Small)
	c.MarkOccupied()

	// MarkInService should only ever transition OutOfService -> Available.
	// Calling it on an Occupied compartment must not clobber that state.
	c.MarkInService()
	if !c.IsOccupied() {
		t.Errorf("expected compartment to remain occupied, got status %v", c.Status())
	}
}

func TestSizeString(t *testing.T) {
	cases := map[Size]string{
		Small:  "Small",
		Medium: "Medium",
		Large:  "Large",
	}
	for size, want := range cases {
		if got := size.String(); got != want {
			t.Errorf("Size(%d).String() = %q, want %q", size, got, want)
		}
	}
}

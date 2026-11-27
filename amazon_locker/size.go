package main

// Size is the physical size of a locker compartment. Amazon Lockers come in
// a small, fixed set of sizes -- a package must be matched to a compartment
// of the same size (or, when the size-fallback option is enabled on the
// Locker, a larger one; see WithSizeFallback in locker.go).
type Size int

const (
	Small Size = iota
	Medium
	Large
)

func (s Size) String() string {
	switch s {
	case Small:
		return "Small"
	case Medium:
		return "Medium"
	case Large:
		return "Large"
	default:
		return "Unknown"
	}
}

// sizeOrder lists sizes smallest to largest. It's the backbone of the size
// fallback feature: to find a home for a SMALL package we walk this slice
// starting at SMALL, so we only ever fall back to something *bigger*, never
// smaller (a large package will never fit in a small compartment).
var sizeOrder = []Size{Small, Medium, Large}

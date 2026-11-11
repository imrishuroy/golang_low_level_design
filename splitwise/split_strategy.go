// split_strategy.go defines the Strategy interface for expense splitting.
// Using an interface here (rather than a switch on a type enum) demonstrates
// OCP and DIP: new split types are added by implementing the interface, not
// by modifying the orchestrator or expense service.
package main

// SplitStrategy is the Strategy pattern extensibility point.
// Any new split type (e.g., weighted, tiered) only needs to implement this interface.
type SplitStrategy interface {
	Calculate(amount float64, participants []string, shares []float64) ([]*Split, error)
}

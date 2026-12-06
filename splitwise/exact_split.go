// exact_split.go implements SplitStrategy when each participant's amount is predetermined.
// The caller must supply shares that sum to the total; this strategy validates that invariant.
package main

import (
	"fmt"
	"math"
)

type ExactSplitStrategy struct{}

func NewExactSplitStrategy() *ExactSplitStrategy {
	return &ExactSplitStrategy{}
}

func (s *ExactSplitStrategy) Calculate(amount float64, participants []string, shares []float64) ([]*Split, error) {
	if len(shares) != len(participants) {
		return nil, fmt.Errorf("exact split: got %d shares for %d participants", len(shares), len(participants))
	}
	var sum float64
	for _, sh := range shares {
		sum += sh
	}
	if math.Abs(sum-amount) > 0.01 {
		return nil, fmt.Errorf("exact split: shares sum to %.2f but expense total is %.2f", sum, amount)
	}
	splits := make([]*Split, len(participants))
	for i, uid := range participants {
		splits[i] = &Split{UserID: uid, Amount: shares[i]}
	}
	return splits, nil
}

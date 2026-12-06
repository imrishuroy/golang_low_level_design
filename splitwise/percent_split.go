// percent_split.go implements SplitStrategy when participants split by percentage.
// Shares are percentages (0-100) that must sum to 100 within epsilon 0.01.
package main

import (
	"fmt"
	"math"
)

type PercentSplitStrategy struct{}

func NewPercentSplitStrategy() *PercentSplitStrategy {
	return &PercentSplitStrategy{}
}

func (s *PercentSplitStrategy) Calculate(amount float64, participants []string, shares []float64) ([]*Split, error) {
	if len(shares) != len(participants) {
		return nil, fmt.Errorf("percent split: got %d shares for %d participants", len(shares), len(participants))
	}
	var sum float64
	for _, sh := range shares {
		sum += sh
	}
	if math.Abs(sum-100.0) > 0.01 {
		return nil, fmt.Errorf("percent split: percentages sum to %.2f, must equal 100", sum)
	}
	splits := make([]*Split, len(participants))
	for i, uid := range participants {
		splits[i] = &Split{UserID: uid, Amount: amount * shares[i] / 100.0}
	}
	return splits, nil
}

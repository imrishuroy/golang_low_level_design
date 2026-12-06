// equal_split.go implements SplitStrategy for the most common case:
// divide the total evenly among all participants.
package main

import "errors"

type EqualSplitStrategy struct{}

func NewEqualSplitStrategy() *EqualSplitStrategy {
	return &EqualSplitStrategy{}
}

func (s *EqualSplitStrategy) Calculate(amount float64, participants []string, _ []float64) ([]*Split, error) {
	if len(participants) == 0 {
		return nil, errors.New("equal split requires at least one participant")
	}
	share := amount / float64(len(participants))
	splits := make([]*Split, len(participants))
	for i, uid := range participants {
		splits[i] = &Split{UserID: uid, Amount: share}
	}
	return splits, nil
}

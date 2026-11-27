// expense_service.go owns expense creation. It delegates split calculation to a SplitStrategy
// so the orchestrator does not need to know which split type is in use.
package main

import (
	"errors"
	"fmt"
)

type ExpenseService struct{}

func NewExpenseService() *ExpenseService {
	return &ExpenseService{}
}

// CreateExpense validates inputs, calls the strategy to compute per-user shares,
// and returns an immutable Expense record.
func (s *ExpenseService) CreateExpense(id, description, payerID string, amount float64, strategy SplitStrategy, participants []string, shares []float64) (*Expense, error) {
	if payerID == "" {
		return nil, errors.New("expense payer cannot be empty")
	}
	if amount <= 0 {
		return nil, fmt.Errorf("expense amount must be positive, got %.2f", amount)
	}
	if len(participants) == 0 {
		return nil, errors.New("expense must have at least one participant")
	}
	if strategy == nil {
		return nil, errors.New("split strategy cannot be nil")
	}
	splits, err := strategy.Calculate(amount, participants, shares)
	if err != nil {
		return nil, fmt.Errorf("split calculation failed: %w", err)
	}
	return &Expense{
		ID:          id,
		Description: description,
		PayerID:     payerID,
		Amount:      amount,
		Splits:      splits,
	}, nil
}

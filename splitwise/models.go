// models.go holds all data-only types. No behavior lives here; that belongs in the service layer.
package main

// User represents a person who can owe or be owed money.
type User struct {
	ID    string
	Name  string
	Email string
}

// Group is a named collection of users who share expenses together.
type Group struct {
	ID       string
	Name     string
	Members  map[string]*User
	Expenses []*Expense
}

// Expense is an immutable record of a transaction: who paid, how much, and how it is split.
type Expense struct {
	ID          string
	Description string
	PayerID     string
	Amount      float64
	Splits      []*Split
}

// Split is a value object: one participant's share of a single expense.
type Split struct {
	UserID string
	Amount float64
}

// Settlement is the output of SimplifyDebts: a single directed payment that clears a debt.
type Settlement struct {
	FromUserID string
	ToUserID   string
	Amount     float64
}

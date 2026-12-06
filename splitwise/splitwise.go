// splitwise.go is the top-level orchestrator. It manages identity (users, groups) and
// financial state (balances). It delegates expense creation to ExpenseService and split
// math to SplitStrategy. It does not know how splits are calculated.
package main

import (
	"fmt"
	"math"
	"sort"
)

type Splitwise struct {
	users    map[string]*User
	groups   map[string]*Group
	// balances[creditorID][debtorID] = amount debtor owes creditor (always non-negative)
	balances map[string]map[string]float64
	service  *ExpenseService
	nextID   int
}

func NewSplitwise() *Splitwise {
	return &Splitwise{
		users:    make(map[string]*User),
		groups:   make(map[string]*Group),
		balances: make(map[string]map[string]float64),
		service:  NewExpenseService(),
	}
}

func (sw *Splitwise) genID() string {
	sw.nextID++
	return fmt.Sprintf("%d", sw.nextID)
}

// AddUser registers a new user and returns a pointer to them.
func (sw *Splitwise) AddUser(name, email string) *User {
	u := &User{ID: sw.genID(), Name: name, Email: email}
	sw.users[u.ID] = u
	return u
}

// CreateGroup validates all member IDs, then creates and stores a new group.
func (sw *Splitwise) CreateGroup(name string, memberIDs []string) (*Group, error) {
	members := make(map[string]*User, len(memberIDs))
	for _, id := range memberIDs {
		u, ok := sw.users[id]
		if !ok {
			return nil, fmt.Errorf("user %q not found", id)
		}
		members[id] = u
	}
	g := &Group{ID: sw.genID(), Name: name, Members: members}
	sw.groups[g.ID] = g
	return g, nil
}

// AddExpense creates an expense record and updates the central balance map.
// For each split, if the participant is the payer, their split is skipped
// (the payer does not owe themselves). All other participants are marked as
// owing the payer their split amount.
func (sw *Splitwise) AddExpense(groupID, payerID, description string, amount float64, strategy SplitStrategy, participants []string, shares []float64) error {
	g, ok := sw.groups[groupID]
	if !ok {
		return fmt.Errorf("group %q not found", groupID)
	}
	if _, ok := sw.users[payerID]; !ok {
		return fmt.Errorf("payer %q not found", payerID)
	}
	if _, ok := g.Members[payerID]; !ok {
		return fmt.Errorf("payer %q is not a member of group %q", payerID, groupID)
	}
	for _, pid := range participants {
		if _, ok := g.Members[pid]; !ok {
			return fmt.Errorf("participant %q is not a member of group %q", pid, groupID)
		}
	}
	id := sw.genID()
	exp, err := sw.service.CreateExpense(id, description, payerID, amount, strategy, participants, shares)
	if err != nil {
		return err
	}
	g.Expenses = append(g.Expenses, exp)
	for _, split := range exp.Splits {
		if split.UserID == payerID {
			continue
		}
		sw.updateBalance(payerID, split.UserID, split.Amount)
	}
	return nil
}

// GetBalance returns a map of counterparty ID to amount.
// Positive means the counterparty owes this user; negative means this user owes the counterparty.
func (sw *Splitwise) GetBalance(userID string) (map[string]float64, error) {
	if _, ok := sw.users[userID]; !ok {
		return nil, fmt.Errorf("user %q not found", userID)
	}
	result := make(map[string]float64)
	// amounts this user is owed by others
	for debtorID, amount := range sw.balances[userID] {
		if amount > 0.001 {
			result[debtorID] += amount
		}
	}
	// amounts this user owes others
	for creditorID, debtors := range sw.balances {
		if creditorID == userID {
			continue
		}
		if amount, ok := debtors[userID]; ok && amount > 0.001 {
			result[creditorID] -= amount
		}
	}
	return result, nil
}

// Settle records a payment from fromID to toID and reduces the debt accordingly.
func (sw *Splitwise) Settle(fromID, toID string, amount float64) error {
	if amount <= 0 {
		return fmt.Errorf("settle amount must be positive, got %.2f", amount)
	}
	if _, ok := sw.users[fromID]; !ok {
		return fmt.Errorf("user %q not found", fromID)
	}
	if _, ok := sw.users[toID]; !ok {
		return fmt.Errorf("user %q not found", toID)
	}
	owed := sw.balances[toID][fromID]
	if owed < 0.001 {
		return fmt.Errorf("%q does not owe %q anything", fromID, toID)
	}
	// Use the same epsilon as updateBalance so a settle of exactly `owed` always cleans up the entry.
	if amount > owed+0.001 {
		return fmt.Errorf("settle amount %.2f exceeds debt of %.2f from %q to %q", amount, owed, fromID, toID)
	}
	sw.updateBalance(toID, fromID, -amount)
	return nil
}

// SimplifyDebts computes the minimum set of payments to clear all debts within a group.
// It uses the greedy min-cash-flow algorithm: repeatedly match the largest creditor
// with the largest debtor until all net balances reach zero.
func (sw *Splitwise) SimplifyDebts(groupID string) ([]Settlement, error) {
	g, ok := sw.groups[groupID]
	if !ok {
		return nil, fmt.Errorf("group %q not found", groupID)
	}

	// Build net balance for each member: positive = net creditor, negative = net debtor.
	net := make(map[string]float64)
	for memberID := range g.Members {
		for debtorID, amount := range sw.balances[memberID] {
			if _, inGroup := g.Members[debtorID]; inGroup {
				net[memberID] += amount
				net[debtorID] -= amount
			}
		}
	}

	// Collect non-zero net balances as a sortable slice.
	type entry struct {
		id  string
		val float64
	}
	var entries []entry
	for id, v := range net {
		if math.Abs(v) > 0.001 {
			entries = append(entries, entry{id, v})
		}
	}

	var settlements []Settlement
	for len(entries) > 1 {
		// Sort: most negative (biggest debtor) first, most positive (biggest creditor) last.
		sort.Slice(entries, func(i, j int) bool { return entries[i].val < entries[j].val })
		debtor := entries[0]
		creditor := entries[len(entries)-1]

		pay := math.Min(math.Abs(debtor.val), creditor.val)
		settlements = append(settlements, Settlement{
			FromUserID: debtor.id,
			ToUserID:   creditor.id,
			Amount:     math.Round(pay*100) / 100,
		})

		entries[0].val += pay
		entries[len(entries)-1].val -= pay

		// Remove settled entries.
		var remaining []entry
		for _, e := range entries {
			if math.Abs(e.val) > 0.001 {
				remaining = append(remaining, e)
			}
		}
		entries = remaining
	}
	return settlements, nil
}

// updateBalance adjusts balances[creditor][debtor] by delta.
// Entries that reach zero are removed to keep the map lean.
func (sw *Splitwise) updateBalance(creditorID, debtorID string, delta float64) {
	if sw.balances[creditorID] == nil {
		sw.balances[creditorID] = make(map[string]float64)
	}
	sw.balances[creditorID][debtorID] += delta
	if math.Abs(sw.balances[creditorID][debtorID]) <= 0.001 {
		delete(sw.balances[creditorID], debtorID)
	}
}

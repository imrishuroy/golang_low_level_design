package main

import (
	"math"
	"testing"
)

func TestEqualSplit(t *testing.T) {
	s := NewEqualSplitStrategy()
	splits, err := s.Calculate(90, []string{"A", "B", "C"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(splits) != 3 {
		t.Fatalf("want 3 splits, got %d", len(splits))
	}
	for _, sp := range splits {
		if math.Abs(sp.Amount-30) > 0.001 {
			t.Errorf("want 30, got %f", sp.Amount)
		}
	}
}

func TestEqualSplitEmptyParticipants(t *testing.T) {
	s := NewEqualSplitStrategy()
	_, err := s.Calculate(90, []string{}, nil)
	if err == nil {
		t.Error("expected error for empty participants")
	}
}

func TestExactSplit(t *testing.T) {
	s := NewExactSplitStrategy()
	splits, err := s.Calculate(50, []string{"A", "B"}, []float64{20, 30})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(splits[0].Amount-20) > 0.001 || math.Abs(splits[1].Amount-30) > 0.001 {
		t.Error("wrong amounts")
	}
}

func TestExactSplitSumMismatch(t *testing.T) {
	s := NewExactSplitStrategy()
	_, err := s.Calculate(50, []string{"A", "B"}, []float64{20, 20})
	if err == nil {
		t.Error("expected error when shares do not sum to total")
	}
}

func TestExactSplitCountMismatch(t *testing.T) {
	s := NewExactSplitStrategy()
	_, err := s.Calculate(50, []string{"A", "B"}, []float64{50})
	if err == nil {
		t.Error("expected error when shares count does not match participants count")
	}
}

func TestPercentSplit(t *testing.T) {
	s := NewPercentSplitStrategy()
	splits, err := s.Calculate(100, []string{"A", "B"}, []float64{40, 60})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(splits[0].Amount-40) > 0.001 || math.Abs(splits[1].Amount-60) > 0.001 {
		t.Error("wrong amounts")
	}
}

func TestPercentSplitSumMismatch(t *testing.T) {
	s := NewPercentSplitStrategy()
	_, err := s.Calculate(100, []string{"A", "B"}, []float64{40, 40})
	if err == nil {
		t.Error("expected error when percentages do not sum to 100")
	}
}

func TestPercentSplitNearlyHundred(t *testing.T) {
	s := NewPercentSplitStrategy()
	// 99.99 should fail (outside epsilon of 0.01)
	_, err := s.Calculate(100, []string{"A", "B"}, []float64{40, 59.98})
	if err == nil {
		t.Error("expected error when percentages sum to 99.98")
	}
}

func TestExpenseService(t *testing.T) {
	svc := NewExpenseService()
	exp, err := svc.CreateExpense("e1", "dinner", "alice", 90,
		NewEqualSplitStrategy(), []string{"alice", "bob", "charlie"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if exp.ID != "e1" || exp.PayerID != "alice" || exp.Amount != 90 {
		t.Error("wrong expense fields")
	}
	if len(exp.Splits) != 3 {
		t.Fatalf("want 3 splits, got %d", len(exp.Splits))
	}
}

func TestExpenseServiceValidation(t *testing.T) {
	svc := NewExpenseService()
	_, err := svc.CreateExpense("e1", "dinner", "", 90, NewEqualSplitStrategy(), []string{"alice"}, nil)
	if err == nil {
		t.Error("expected error for empty payerID")
	}
	_, err = svc.CreateExpense("e1", "dinner", "alice", 0, NewEqualSplitStrategy(), []string{"alice"}, nil)
	if err == nil {
		t.Error("expected error for zero amount")
	}
	_, err = svc.CreateExpense("e1", "dinner", "alice", 90, NewEqualSplitStrategy(), []string{}, nil)
	if err == nil {
		t.Error("expected error for empty participants")
	}
}

func TestAddExpenseAndGetBalance(t *testing.T) {
	sw := NewSplitwise()
	alice := sw.AddUser("Alice", "alice@x.com")
	bob := sw.AddUser("Bob", "bob@x.com")
	charlie := sw.AddUser("Charlie", "charlie@x.com")

	g, err := sw.CreateGroup("Trip", []string{alice.ID, bob.ID, charlie.ID})
	if err != nil {
		t.Fatal(err)
	}

	// Bob pays 90, split equally: alice and charlie each owe bob 30.
	err = sw.AddExpense(g.ID, bob.ID, "dinner", 90,
		NewEqualSplitStrategy(), []string{alice.ID, bob.ID, charlie.ID}, nil)
	if err != nil {
		t.Fatal(err)
	}

	bal, err := sw.GetBalance(bob.ID)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(bal[alice.ID]-30) > 0.001 {
		t.Errorf("alice owes bob 30, got %f", bal[alice.ID])
	}
	if math.Abs(bal[charlie.ID]-30) > 0.001 {
		t.Errorf("charlie owes bob 30, got %f", bal[charlie.ID])
	}
}

func TestGetBalanceNonParticipant(t *testing.T) {
	sw := NewSplitwise()
	alice := sw.AddUser("Alice", "alice@x.com")
	bal, err := sw.GetBalance(alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(bal) != 0 {
		t.Error("expected empty balance map for user with no expenses")
	}
}

func TestSettle(t *testing.T) {
	sw := NewSplitwise()
	alice := sw.AddUser("Alice", "alice@x.com")
	bob := sw.AddUser("Bob", "bob@x.com")
	g, _ := sw.CreateGroup("g", []string{alice.ID, bob.ID})
	sw.AddExpense(g.ID, bob.ID, "lunch", 60,
		NewEqualSplitStrategy(), []string{alice.ID, bob.ID}, nil)

	err := sw.Settle(alice.ID, bob.ID, 30)
	if err != nil {
		t.Fatal(err)
	}

	bal, _ := sw.GetBalance(bob.ID)
	if math.Abs(bal[alice.ID]) > 0.001 {
		t.Errorf("balance should be zero after settle, got %f", bal[alice.ID])
	}
}

func TestSettleOverAmount(t *testing.T) {
	sw := NewSplitwise()
	alice := sw.AddUser("Alice", "alice@x.com")
	bob := sw.AddUser("Bob", "bob@x.com")
	g, _ := sw.CreateGroup("g", []string{alice.ID, bob.ID})
	sw.AddExpense(g.ID, bob.ID, "lunch", 60,
		NewEqualSplitStrategy(), []string{alice.ID, bob.ID}, nil)

	// alice owes bob 30, trying to settle 50 should fail
	err := sw.Settle(alice.ID, bob.ID, 50)
	if err == nil {
		t.Error("expected error when settling more than owed")
	}
}

func TestSimplifyDebts(t *testing.T) {
	sw := NewSplitwise()
	alice := sw.AddUser("Alice", "a@x.com")
	bob := sw.AddUser("Bob", "b@x.com")
	charlie := sw.AddUser("Charlie", "c@x.com")
	g, _ := sw.CreateGroup("g", []string{alice.ID, bob.ID, charlie.ID})

	// alice pays 90: bob owes alice 30, charlie owes alice 30
	sw.AddExpense(g.ID, alice.ID, "dinner", 90,
		NewEqualSplitStrategy(), []string{alice.ID, bob.ID, charlie.ID}, nil)
	// bob pays 60: alice owes bob 30
	sw.AddExpense(g.ID, bob.ID, "drinks", 60,
		NewEqualSplitStrategy(), []string{alice.ID, bob.ID}, nil)

	settlements, err := sw.SimplifyDebts(g.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Net: alice=+30, bob=0, charlie=-30 -> charlie pays alice 30
	if len(settlements) == 0 {
		t.Error("expected at least one settlement")
	}
	var total float64
	for _, s := range settlements {
		total += s.Amount
	}
	if math.Abs(total-30) > 0.001 {
		t.Errorf("total settlements should be 30, got %f", total)
	}
}

func TestSimplifyDebtsEmptyGroup(t *testing.T) {
	sw := NewSplitwise()
	alice := sw.AddUser("Alice", "a@x.com")
	g, _ := sw.CreateGroup("g", []string{alice.ID})
	settlements, err := sw.SimplifyDebts(g.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(settlements) != 0 {
		t.Error("expected empty settlements for group with no expenses")
	}
}

func TestCreateGroupInvalidMember(t *testing.T) {
	sw := NewSplitwise()
	_, err := sw.CreateGroup("g", []string{"nonexistent"})
	if err == nil {
		t.Error("expected error for nonexistent member ID")
	}
}

func TestPayerNotInParticipants(t *testing.T) {
	sw := NewSplitwise()
	alice := sw.AddUser("Alice", "alice@x.com")
	bob := sw.AddUser("Bob", "bob@x.com")
	charlie := sw.AddUser("Charlie", "charlie@x.com")
	g, _ := sw.CreateGroup("g", []string{alice.ID, bob.ID, charlie.ID})

	// Alice pays $60 but is NOT listed as a participant.
	// Bob and Charlie each owe Alice $30; alice's own share is irrelevant.
	err := sw.AddExpense(g.ID, alice.ID, "dinner", 60,
		NewEqualSplitStrategy(), []string{bob.ID, charlie.ID}, nil)
	if err != nil {
		t.Fatal(err)
	}

	bal, err := sw.GetBalance(alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(bal[bob.ID]-30) > 0.001 {
		t.Errorf("bob owes alice 30, got %f", bal[bob.ID])
	}
	if math.Abs(bal[charlie.ID]-30) > 0.001 {
		t.Errorf("charlie owes alice 30, got %f", bal[charlie.ID])
	}
}

func TestSettleNegativeAmount(t *testing.T) {
	sw := NewSplitwise()
	alice := sw.AddUser("Alice", "alice@x.com")
	bob := sw.AddUser("Bob", "bob@x.com")
	g, _ := sw.CreateGroup("g", []string{alice.ID, bob.ID})
	sw.AddExpense(g.ID, bob.ID, "lunch", 60,
		NewEqualSplitStrategy(), []string{alice.ID, bob.ID}, nil)

	err := sw.Settle(alice.ID, bob.ID, -10)
	if err == nil {
		t.Error("expected error for negative settle amount")
	}
	err = sw.Settle(alice.ID, bob.ID, 0)
	if err == nil {
		t.Error("expected error for zero settle amount")
	}
}

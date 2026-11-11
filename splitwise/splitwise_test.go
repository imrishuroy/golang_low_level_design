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

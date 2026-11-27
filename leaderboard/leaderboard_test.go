package main

import (
	"errors"
	"testing"
	"time"
)

func TestRegisterPlayer(t *testing.T) {
	lb := NewLeaderboard()

	if err := lb.RegisterPlayer("p1", "Alice"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if lb.PlayerCount() != 1 {
		t.Fatalf("expected 1 player, got %d", lb.PlayerCount())
	}
}

func TestRegisterDuplicate(t *testing.T) {
	lb := NewLeaderboard()
	_ = lb.RegisterPlayer("p1", "Alice")

	err := lb.RegisterPlayer("p1", "Alice Again")
	if !errors.Is(err, ErrPlayerAlreadyExists) {
		t.Fatalf("expected ErrPlayerAlreadyExists, got %v", err)
	}
}

func TestRegisterEmptyID(t *testing.T) {
	lb := NewLeaderboard()
	err := lb.RegisterPlayer("", "Alice")
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestRegisterEmptyName(t *testing.T) {
	lb := NewLeaderboard()
	err := lb.RegisterPlayer("p1", "")
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestSetScorePlayerNotFound(t *testing.T) {
	lb := NewLeaderboard()
	err := lb.SetScore("ghost", 100)
	if !errors.Is(err, ErrPlayerNotFound) {
		t.Fatalf("expected ErrPlayerNotFound, got %v", err)
	}
}

func TestGetScorePlayerNotFound(t *testing.T) {
	lb := NewLeaderboard()
	_, err := lb.GetScore("ghost")
	if !errors.Is(err, ErrPlayerNotFound) {
		t.Fatalf("expected ErrPlayerNotFound, got %v", err)
	}
}

func TestAddScore(t *testing.T) {
	lb := NewLeaderboard()
	_ = lb.RegisterPlayer("p1", "Alice")
	_ = lb.AddScore("p1", 100)

	score, err := lb.GetScore("p1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if score != 100 {
		t.Fatalf("expected score 100, got %d", score)
	}
}

func TestAddScoreNegative(t *testing.T) {
	lb := NewLeaderboard()
	_ = lb.RegisterPlayer("p1", "Alice")
	_ = lb.AddScore("p1", 100)
	_ = lb.AddScore("p1", -30)

	score, _ := lb.GetScore("p1")
	if score != 70 {
		t.Fatalf("expected score 70, got %d", score)
	}
}

func TestAddScorePlayerNotFound(t *testing.T) {
	lb := NewLeaderboard()
	err := lb.AddScore("ghost", 50)
	if !errors.Is(err, ErrPlayerNotFound) {
		t.Fatalf("expected ErrPlayerNotFound, got %v", err)
	}
}

func TestGetTopKOrdering(t *testing.T) {
	lb := NewLeaderboard()
	_ = lb.RegisterPlayer("p1", "Alice")
	_ = lb.RegisterPlayer("p2", "Bob")
	_ = lb.RegisterPlayer("p3", "Charlie")

	_ = lb.AddScore("p1", 100)
	_ = lb.AddScore("p2", 250)
	_ = lb.AddScore("p3", 150)

	top2, err := lb.GetTopK(2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(top2) != 2 {
		t.Fatalf("expected 2 players, got %d", len(top2))
	}
	if top2[0].ID != "p2" {
		t.Fatalf("expected Bob first (250), got %s", top2[0].ID)
	}
	if top2[1].ID != "p3" {
		t.Fatalf("expected Charlie second (150), got %s", top2[1].ID)
	}
}

func TestGetTopKExceedsPlayerCount(t *testing.T) {
	lb := NewLeaderboard()
	_ = lb.RegisterPlayer("p1", "Alice")
	_ = lb.AddScore("p1", 100)

	top5, err := lb.GetTopK(5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(top5) != 1 {
		t.Fatalf("expected 1 player (clamped), got %d", len(top5))
	}
}

func TestGetTopKInvalidK(t *testing.T) {
	lb := NewLeaderboard()
	_, err := lb.GetTopK(0)
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestTieBreakingByRegistrationOrder(t *testing.T) {
	lb := NewLeaderboard()

	_ = lb.RegisterPlayer("p1", "Alice")
	// 10ms guarantees the nanosecond clock advances across registrations on any OS.
	// A production design would inject a clock; this avoids the complexity for an interview codebase.
	time.Sleep(10 * time.Millisecond)
	_ = lb.RegisterPlayer("p2", "Bob")

	_ = lb.AddScore("p1", 200)
	_ = lb.AddScore("p2", 200) // same score; p1 registered first so p1 should rank higher

	top2, _ := lb.GetTopK(2)
	if top2[0].ID != "p1" {
		t.Fatalf("expected Alice first on tie (registered earlier), got %s", top2[0].ID)
	}
}

func TestGetRank(t *testing.T) {
	lb := NewLeaderboard()
	_ = lb.RegisterPlayer("p1", "Alice")
	_ = lb.RegisterPlayer("p2", "Bob")
	_ = lb.RegisterPlayer("p3", "Charlie")

	_ = lb.AddScore("p1", 100)
	_ = lb.AddScore("p2", 250)
	_ = lb.AddScore("p3", 150)

	rank, err := lb.GetRank("p1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rank != 3 {
		t.Fatalf("expected Alice at rank 3, got %d", rank)
	}

	rank, _ = lb.GetRank("p2")
	if rank != 1 {
		t.Fatalf("expected Bob at rank 1, got %d", rank)
	}
}

func TestGetRankPlayerNotFound(t *testing.T) {
	lb := NewLeaderboard()
	_, err := lb.GetRank("ghost")
	if !errors.Is(err, ErrPlayerNotFound) {
		t.Fatalf("expected ErrPlayerNotFound, got %v", err)
	}
}

func TestSetScore(t *testing.T) {
	lb := NewLeaderboard()
	_ = lb.RegisterPlayer("p1", "Alice")
	_ = lb.AddScore("p1", 500)
	_ = lb.SetScore("p1", 100)

	score, _ := lb.GetScore("p1")
	if score != 100 {
		t.Fatalf("expected score 100 after SetScore, got %d", score)
	}
}

func TestRankingAfterScoreUpdate(t *testing.T) {
	lb := NewLeaderboard()
	_ = lb.RegisterPlayer("p1", "Alice")
	_ = lb.RegisterPlayer("p2", "Bob")

	_ = lb.AddScore("p1", 100)
	_ = lb.AddScore("p2", 200)

	// Bob is rank 1. Now Alice overtakes.
	_ = lb.AddScore("p1", 200) // Alice: 300

	rank, _ := lb.GetRank("p1")
	if rank != 1 {
		t.Fatalf("expected Alice at rank 1 after overtaking, got %d", rank)
	}
}

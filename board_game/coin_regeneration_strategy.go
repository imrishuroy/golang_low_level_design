// Strategy Pattern: CoinSpawnStrategy is an interface that decouples the "where does
// the coin respawn" decision from CoinService. To add a new spawn algorithm, implement
// this interface in a new struct and pass it to NewCoinService. No existing code changes.
//
// OCP (Open/Closed Principle): CoinService is open for extension via new strategies,
// and closed for modification -- adding a new algorithm does not touch CoinService.
//
// DIP (Dependency Inversion Principle): CoinService depends on this interface (abstraction),
// not on RandomCoinSpawnStrategy (a concrete type).
package main

import (
	"errors"
	"math/rand"
	"time"
)

type CoinSpawnStrategy interface {
	Spawn(board *Board) (Position, error)
}

// RandomCoinSpawnStrategy picks any free (non-obstacle, coin-free) cell at random.
type RandomCoinSpawnStrategy struct {
	rng *rand.Rand // unexported: internal implementation detail
}

func NewRandomCoinSpawnStrategy() *RandomCoinSpawnStrategy {
	return &RandomCoinSpawnStrategy{
		rng: rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

func (s *RandomCoinSpawnStrategy) Spawn(board *Board) (Position, error) {
	available := board.AvailableCells()
	if len(available) == 0 {
		return Position{}, errors.New("no available position for coin spawn")
	}
	return available[s.rng.Intn(len(available))], nil
}

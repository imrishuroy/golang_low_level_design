// dice.go uses the Strategy pattern so Game does not know whether one or many dice are in use.
package main

import "math/rand"

// Dice is the rolling strategy interface. Callers depend on this, not on a concrete type.
type Dice interface {
	Roll() int
}

// StandardDice rolls a single six-sided die using a seeded RNG for reproducibility in tests.
type StandardDice struct {
	rng *rand.Rand
}

func NewStandardDice(seed int64) *StandardDice {
	return &StandardDice{rng: rand.New(rand.NewSource(seed))}
}

func (d *StandardDice) Roll() int {
	return d.rng.Intn(6) + 1
}

// MultiDice rolls multiple dice and returns their sum.
// Useful for games where two dice are thrown per turn.
type MultiDice struct {
	dice []Dice
}

func NewMultiDice(dice ...Dice) *MultiDice {
	return &MultiDice{dice: dice}
}

func (m *MultiDice) Roll() int {
	total := 0
	for _, d := range m.dice {
		total += d.Roll()
	}
	return total
}

// board.go owns the physical layout: which cells have snakes or ladders, and what position
// a player lands on after a cell is applied.
package main

import "fmt"

// Board stores validated snake and ladder maps. Fields are unexported to prevent callers
// from bypassing NewBoard's invariants.
type Board struct {
	Size    int
	snakes  map[int]int // head -> tail (head > tail)
	ladders map[int]int // bottom -> top (bottom < top)
}

// NewBoard validates all snakes and ladders, then returns a ready Board.
// Returns the first validation error encountered.
func NewBoard(size int, snakes []Snake, ladders []Ladder) (*Board, error) {
	if size < 2 {
		return nil, fmt.Errorf("board size must be at least 2, got %d", size)
	}
	max := size * size

	snakeMap := make(map[int]int, len(snakes))
	for _, s := range snakes {
		if s.Head < 1 || s.Head > max {
			return nil, fmt.Errorf("snake position %d out of range [1, %d]", s.Head, max)
		}
		if s.Tail < 1 || s.Tail > max {
			return nil, fmt.Errorf("snake tail position %d out of range [1, %d]", s.Tail, max)
		}
		if s.Head <= s.Tail {
			return nil, fmt.Errorf("snake head %d must be above tail %d", s.Head, s.Tail)
		}
		if s.Head == max {
			return nil, fmt.Errorf("snake cannot start at the final cell %d", max)
		}
		if _, exists := snakeMap[s.Head]; exists {
			return nil, fmt.Errorf("duplicate snake head at %d", s.Head)
		}
		snakeMap[s.Head] = s.Tail
	}

	ladderMap := make(map[int]int, len(ladders))
	for _, l := range ladders {
		if l.Bottom >= l.Top {
			return nil, fmt.Errorf("ladder bottom %d must be below top %d", l.Bottom, l.Top)
		}
		if l.Bottom < 1 || l.Bottom > max {
			return nil, fmt.Errorf("ladder position %d out of range [1, %d]", l.Bottom, max)
		}
		if l.Top < 1 || l.Top > max {
			return nil, fmt.Errorf("ladder position %d out of range [1, %d]", l.Top, max)
		}
		if _, exists := ladderMap[l.Bottom]; exists {
			return nil, fmt.Errorf("duplicate ladder bottom at %d", l.Bottom)
		}
		if _, isSnakeHead := snakeMap[l.Bottom]; isSnakeHead {
			return nil, fmt.Errorf("position %d is both a snake head and a ladder bottom", l.Bottom)
		}
		ladderMap[l.Bottom] = l.Top
	}

	return &Board{Size: size, snakes: snakeMap, ladders: ladderMap}, nil
}

// ApplyCell resolves exactly one transformation: snake takes priority over ladder.
// If the position is neither a snake head nor a ladder bottom, it is returned unchanged.
// No chaining: a snake tail that coincides with a ladder bottom is not re-applied.
func (b *Board) ApplyCell(position int) int {
	if tail, ok := b.snakes[position]; ok {
		return tail
	}
	if top, ok := b.ladders[position]; ok {
		return top
	}
	return position
}

// MaxPosition returns the winning cell number.
func (b *Board) MaxPosition() int {
	return b.Size * b.Size
}

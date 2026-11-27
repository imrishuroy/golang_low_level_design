# Snake and Ladder LLD

## Understanding the Problem

Snake and Ladder is a board game where players take turns rolling dice and moving along numbered cells. Landing on a snake's head sends the player down to its tail; landing on a ladder's bottom takes the player up to its top. The first player to reach the final cell wins.

---

## Requirements

### Clarifying Questions

**Q: What is the board size?**
A: Configurable; default is 10x10 (100 cells).

**Q: What constitutes a win?**
A: A player must reach exactly the final cell. Rolling more than needed to reach it in one move is an overshoot -- the player stays at their current position.

**Q: Can more than two players participate?**
A: Yes, any number of players. Turn order is round-robin.

**Q: Can multiple players occupy the same cell?**
A: Yes. No blocking.

**Q: Do snakes or ladders chain? For example, if a snake's tail is a ladder's bottom, does the ladder also apply?**
A: No. Exactly one transformation applies per turn. The player lands, the cell is resolved once, and play moves to the next player.

**Q: How is the dice modeled?**
A: A `Dice` interface so callers can inject one die, two dice, or a test double.

```
Final Requirements:
1. Configurable board size with validated snake and ladder placements.
2. Any number of players; round-robin turn order.
3. Roll dice, apply cell transformation (snake or ladder), detect win.
4. Overshoot: if the roll would exceed the final cell, the player does not move.
5. No chaining: exactly one transformation per turn.
6. First player to reach the final cell wins; no further moves accepted.
```

---

## Core Entities and Relationships

| Entity | Type | Responsibility |
|--------|------|----------------|
| `Player` | Data | Owns position and identity |
| `Snake` | Value object | Input to `NewBoard`; defines a head-to-tail descent |
| `Ladder` | Value object | Input to `NewBoard`; defines a bottom-to-top ascent |
| `GameStatus` | Enum | Tracks whether the game is in progress or finished |
| `Board` | Service | Validates layout; resolves one cell transformation per call |
| `Dice` | Interface | Rolling strategy; decouples roll mechanics from Game |
| `StandardDice` | Concrete | Single six-sided die; seeded for reproducibility |
| `MultiDice` | Concrete | Sums multiple `Dice` instances |
| `Game` | Orchestrator | Manages turn order, calls Board and Dice, detects win |

```
+-------------------+        +-------------------+
|      Game         |------->|      Board        |
|  (orchestrator)   |        | (layout + rules)  |
+-------------------+        +-------------------+
   |   |   |                         uses
   |   |   |                 Snake, Ladder (inputs)
   |   |   |
   |   |   +---> []*Player (position tracking)
   |   |
   |   +-------> Dice (interface)
   |               |
   |          StandardDice   MultiDice
   |
   +-----------> GameStatus (InProgress | Finished)
```

---

## Class Design

### GameStatus

**State derivation:**

| Question | Answer |
|----------|--------|
| What states does the game have? | InProgress, Finished |
| Could more states be needed later? | Yes: Paused, Draw |
| Should this be a bool? | No -- a bool cannot be extended without changing the field type |

> **Bad:** `type Game struct { isOver bool }` -- adding "paused" state requires a second bool and inconsistent checks everywhere.
>
> **Good:** `type GameStatus int; const (InProgress GameStatus = iota; Finished)` -- adding Paused is one new constant; existing switch statements get a new case.

### Board

**State derivation:**

| Field | Why private? |
|-------|-------------|
| `snakes map[int]int` | Prevents callers from inserting a snake that bypasses `NewBoard` validation |
| `ladders map[int]int` | Same reason |
| `Size int` | Public; needed by callers to compute grid dimensions for display |

**Validation rules enforced by `NewBoard`:**

| Rule | Error message |
|------|--------------|
| `size < 2` | "board size must be at least 2" |
| `snake.Head <= snake.Tail` | "snake head H must be above tail T" |
| `snake.Head == MaxPosition` | "snake cannot start at the final cell N" |
| Snake/ladder position outside `[1, N]` | "position P out of range [1, N]" |
| `ladder.Bottom >= ladder.Top` | "ladder bottom B must be below top T" |
| Duplicate snake head | "duplicate snake head at P" |
| Duplicate ladder bottom | "duplicate ladder bottom at P" |
| Snake head == ladder bottom | "position P is both a snake head and a ladder bottom" |

> **Bad:** `func NewBoard(size int, snakes []Snake, ladders []Ladder) *Board` returning no error -- callers have no way to know the placement is invalid, and the game silently breaks.
>
> **Good:** `func NewBoard(size int, snakes []Snake, ladders []Ladder) (*Board, error)` -- the caller must handle the error at construction time, not at runtime.

**Method derivation:**

| Method | Signature | Why |
|--------|-----------|-----|
| `ApplyCell` | `(position int) int` | Returns the resolved position; pure function, no side effects |
| `MaxPosition` | `() int` | Encapsulates `Size * Size`; callers never recompute it |

> **Design insight:** `ApplyCell` checks snakes first, then ladders, and applies exactly one transformation. This is the no-chaining invariant. A snake that leads to a ladder bottom does NOT trigger the ladder -- the game only calls `ApplyCell` once per turn. The test `TestBoardNoChaining` pins this.

```
// ApplyCell -- labeled pseudocode
func ApplyCell(position):
    if position in snakes:
        return snakes[position]       // snake: go down
    if position in ladders:
        return ladders[position]      // ladder: go up
    return position                   // plain cell: stay
```

### Dice Interface

> **Bad:** `roll := rand.Intn(6) + 1` hardcoded inside `RollAndMove` -- tests cannot control the roll, and two-dice variants require changing Game.
>
> **Good:** `type Dice interface { Roll() int }` injected into `NewGame` -- tests pass a `fixedDice{val: 6}`, and `MultiDice` wraps any number of `Dice` without touching Game. This is the Strategy pattern and Dependency Inversion.

```
type Dice interface { Roll() int }

StandardDice  -- single d6, seeded RNG
MultiDice     -- sums N constituent dice
```

### Game

**State derivation:**

| Field | Access | Why |
|-------|--------|-----|
| `Board` | Public | Callers need size for PrintBoard |
| `Players` | Public | Callers display player positions |
| `Status` | Public | Callers check for game-over |
| `dice` | Private | Callers never roll directly; only RollAndMove does |
| `currentTurn` | Private | Callers use CurrentPlayer(); direct write would skip turn validation |
| `winner` | Private | Callers use GetWinner(); prevents premature assignment |

**Method derivation:**

| Method | Returns | Why |
|--------|---------|-----|
| `NewGame` | `(*Game, error)` | Validates board, players, dice at construction |
| `CurrentPlayer` | `*Player` | Encapsulates `currentTurn` modulo arithmetic |
| `RollAndMove` | `(int, error)` | Returns roll so callers can display it; error if game finished |
| `GetWinner` | `*Player` | Returns nil when game is in progress; nil check is the caller's signal |
| `PrintBoard` | `void` | Renders grid; belongs here because only Game has all players |

> **Design insight:** `RollAndMove` always advances the turn even on overshoot. If the turn did not advance on overshoot, only the overshooting player would roll until they land exactly, violating the round-robin contract.

```
// RollAndMove -- labeled pseudocode
func RollAndMove():
    if Status == Finished:
        return 0, error("game is already finished")

    player = CurrentPlayer()
    roll = dice.Roll()
    newPos = player.Position + roll

    if newPos > Board.MaxPosition():
        newPos = player.Position      // overshoot: stay put, no transformation

    else:
        newPos = Board.ApplyCell(newPos)

    player.Position = newPos

    if player.Position == Board.MaxPosition():
        Status = Finished
        winner = player

    currentTurn = (currentTurn + 1) % len(Players)
    return roll, nil
```

### Final Class Design

```
+----------------------------------------------+
| Board                                        |
+----------------------------------------------+
| + Size    int                                |
| - snakes  map[int]int                        |
| - ladders map[int]int                        |
+----------------------------------------------+
| + NewBoard(size, snakes, ladders) (*Board,e) |
| + ApplyCell(position int) int                |
| + MaxPosition() int                          |
+----------------------------------------------+

+----------------------------------------------+
| Dice (interface)                             |
+----------------------------------------------+
|   Roll() int                                 |
+----------------------------------------------+
  Implementations:
    StandardDice   -- single d6, seeded rng
    MultiDice      -- sums N dice

+----------------------------------------------+
| Game                                         |
+----------------------------------------------+
| + Board    *Board                            |
| + Players  []*Player                         |
| + Status   GameStatus                        |
| - dice        Dice                           |
| - currentTurn int                            |
| - winner      *Player                        |
+----------------------------------------------+
| + NewGame(board, players, dice) (*Game, e)   |
| + CurrentPlayer() *Player                    |
| + RollAndMove() (int, error)                 |
| + GetWinner() *Player                        |
| + PrintBoard()                               |
+----------------------------------------------+
```

---

## Implementation

### RollAndMove step-by-step

The ordering of operations in `RollAndMove` is load-bearing:

1. Check `Status == Finished` first -- prevents any state change after the game ends.
2. Roll dice before moving -- the roll value must be captured before the player moves so callers can display it.
3. Check overshoot before `ApplyCell` -- if the player overshoots, `ApplyCell` must NOT be called (the player did not land on any cell).
4. Win detection before turn advance -- if the player wins, `winner` is set while `currentTurn` still points at the winner.
5. Turn advance always -- even on overshoot, so round-robin is never broken.

### ApplyCell

A single map lookup, snake first. The no-chaining rule means this function is called once per turn by `RollAndMove`, never recursively.

### Win detection

```go
if player.Position == g.Board.MaxPosition() {
    g.Status = Finished
    g.winner = player
}
```

Exact equality is correct here because overshoot prevents the player from exceeding `MaxPosition`. After overshoot handling, `player.Position` is always either less than `MaxPosition` or exactly equal to it.

---

## Verification

Trace a 2-player game segment with a 10x10 board, snake at `{Head:50, Tail:20}`, ladder at `{Bottom:10, Top:60}`:

```
Setup: Alice (A) at 0, Bob (B) at 0. Single die, range [1-6].

Turn 1: A rolls 4 -> 0+4=4.                            A at 4.
Turn 2: B rolls 2 -> 0+2=2.                            B at 2.
Turn 3: A rolls 6 -> 4+6=10 -> ladders[10]=60 -> 60.  A at 60. (ladder!)
  ... several turns pass ...
Turn N: A at 96, rolls 4 -> 96+4=100 -> EXACT WIN.
         Status = Finished. Winner = Alice.
Turn N+1: B tries to roll -> error: "game is already finished".

Overshoot check: B at 97, rolls 5 -> 97+5=102 > 100 -> newPos=97 (stay).
                 ApplyCell NOT called.
Snake check:     A at 44, rolls 6 -> 44+6=50 -> snakes[50]=20 -> A at 20. (snake!)
No chaining:     Suppose snake {Head:80, Tail:30} and ladder {Bottom:30, Top:70} exist.
                 A at 74 rolls 6 -> 74+6=80 -> snakes[80]=30. A at 30.
                 ApplyCell is NOT called again -- ladder{30->70} does not apply.

Check: overshoot leaves position unchanged and no transformation is applied.
       Snake applies to the rolled cell, not the starting position.
       Win is detected before turn advances.
```

---

## Extensibility

**Q: How would you support two dice per turn instead of one?**
A: Pass `NewMultiDice(NewStandardDice(seed), NewStandardDice(seed+1))` to `NewGame`. `Game` and `Board` are unchanged -- they depend only on `Dice`, not on how many dice there are.

**Q: How would you add a "roll again on 6" rule?**
A: Wrap `StandardDice` in a `BonusRollDice` that calls `Roll()` again if the result is 6 and sums the values. `Game` does not change.

**Q: How would you persist game state?**
A: Add a `GameRepository` interface with `Save(*Game)` and `Load(id) *Game`. Wire a concrete `SQLGameRepository` at startup in `main.go`. All business logic is unchanged.

**Q: How would you support variable board sizes at runtime?**
A: `NewBoard` already takes `size` as a parameter. The caller chooses the size at construction time.

**Q: How would you notify players of game events?**
A: Add an `EventObserver` interface with an `OnMove(player, roll, from, to int)` method. `Game` calls observers after each `RollAndMove`. Logging, notifications, and UI updates are separate observers.

---

## What is Expected at Each Level

**Junior:** Implements a flat script: global board array, a loop that rolls and moves one hardcoded player, snake/ladder as an if-else chain. No validation, no error handling, no abstraction. Likely uses a bool for game-over state.

**Mid-level (SDE2):** Separates `Board`, `Game`, and `Player` into distinct types. Validates board construction -- snakes go down, ladders go up, positions are in bounds, no overlap. Introduces a `Dice` interface for testability. Uses a `GameStatus` enum. Handles overshoot. Writes tests that use a `fixedDice` to control outcomes. Explains the no-chaining rule when asked.

**Senior:** All of the above, plus: names the Strategy pattern for `Dice` and explains why it enables `MultiDice` without modifying `Game`. Explains `ApplyCell`'s single-transformation contract and why `RollAndMove` calls it at most once -- and what "chaining" would cost (recursive descent with unknown termination). Suggests the `EventObserver` extension for move notifications. Proactively asks the clarifying question about chaining before implementing, and explains the trade-off between the simple single-lookup design and an optional recursive one.

---

## Class Diagram

```mermaid
classDiagram
    class Board {
        +int Size
        -map~int,int~ snakes
        -map~int,int~ ladders
        +NewBoard(size, snakes, ladders) Board
        +ApplyCell(position int) int
        +MaxPosition() int
    }

    class Game {
        +Board board
        +Player[] players
        +GameStatus status
        -Dice dice
        -int currentTurn
        -Player winner
        +NewGame(board, players, dice) Game
        +CurrentPlayer() Player
        +RollAndMove() int
        +GetWinner() Player
        +PrintBoard()
    }

    class Player {
        +string ID
        +string Name
        +int Position
    }

    class Snake {
        +int Head
        +int Tail
    }

    class Ladder {
        +int Bottom
        +int Top
    }

    class Dice {
        <<interface>>
        +Roll() int
    }

    class StandardDice {
        -rand.Rand rng
        +NewStandardDice(seed) StandardDice
        +Roll() int
    }

    class MultiDice {
        -Dice[] dice
        +NewMultiDice(dice) MultiDice
        +Roll() int
    }

    class GameStatus {
        <<enumeration>>
        InProgress
        Finished
    }

    Game --> Board : uses
    Game --> Player : manages
    Game --> Dice : uses
    Game --> GameStatus : tracks
    Board --> Snake : validates
    Board --> Ladder : validates
    StandardDice ..|> Dice : implements
    MultiDice ..|> Dice : implements
    MultiDice --> Dice : composes
```

---

## Complete Implementation

### models.go

```go
package main

type GameStatus int

const (
	InProgress GameStatus = iota
	Finished
)

type Player struct {
	ID       string
	Name     string
	Position int
}

type Snake struct {
	Head int
	Tail int
}

type Ladder struct {
	Bottom int
	Top    int
}
```

### dice.go

```go
package main

import "math/rand"

type Dice interface {
	Roll() int
}

type StandardDice struct {
	rng *rand.Rand
}

// NewStandardDice creates a six-sided die seeded with seed. Using an explicit seed
// makes games reproducible in tests without global rand state.
func NewStandardDice(seed int64) *StandardDice {
	return &StandardDice{rng: rand.New(rand.NewSource(seed))}
}

// Roll returns a uniform random integer in [1, 6].
func (d *StandardDice) Roll() int {
	return d.rng.Intn(6) + 1
}

// MultiDice rolls multiple dice and returns their sum.
// Useful for games where two dice are thrown per turn.
type MultiDice struct {
	dice []Dice
}

// NewMultiDice composes any number of Dice into one that sums their rolls.
// Pass two StandardDice to simulate classic two-die Snake and Ladder.
func NewMultiDice(dice ...Dice) *MultiDice {
	return &MultiDice{dice: dice}
}

// Roll sums the results of all constituent dice and returns the total.
func (m *MultiDice) Roll() int {
	total := 0
	for _, d := range m.dice {
		total += d.Roll()
	}
	return total
}
```

### board.go

```go
package main

import "fmt"

type Board struct {
	Size    int
	snakes  map[int]int
	ladders map[int]int
}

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

func (b *Board) ApplyCell(position int) int {
	if tail, ok := b.snakes[position]; ok {
		return tail
	}
	if top, ok := b.ladders[position]; ok {
		return top
	}
	return position
}

func (b *Board) MaxPosition() int {
	return b.Size * b.Size
}
```

### game.go

```go
package main

import (
	"fmt"
	"strings"
)

type Game struct {
	Board       *Board
	Players     []*Player
	Status      GameStatus
	dice        Dice
	currentTurn int
	winner      *Player
}

func NewGame(board *Board, players []*Player, dice Dice) (*Game, error) {
	if board == nil {
		return nil, fmt.Errorf("board must not be nil")
	}
	if len(players) == 0 {
		return nil, fmt.Errorf("at least one player is required")
	}
	if dice == nil {
		return nil, fmt.Errorf("dice must not be nil")
	}
	return &Game{
		Board:   board,
		Players: players,
		dice:    dice,
		Status:  InProgress,
	}, nil
}

func (g *Game) CurrentPlayer() *Player {
	return g.Players[g.currentTurn]
}

func (g *Game) RollAndMove() (int, error) {
	if g.Status == Finished {
		return 0, fmt.Errorf("game is already finished")
	}

	player := g.CurrentPlayer()
	roll := g.dice.Roll()
	newPos := player.Position + roll

	if newPos > g.Board.MaxPosition() {
		newPos = player.Position
	} else {
		newPos = g.Board.ApplyCell(newPos)
	}

	player.Position = newPos

	if player.Position == g.Board.MaxPosition() {
		g.Status = Finished
		g.winner = player
	}

	g.currentTurn = (g.currentTurn + 1) % len(g.Players)
	return roll, nil
}

func (g *Game) GetWinner() *Player {
	return g.winner
}

func (g *Game) PrintBoard() {
	max := g.Board.MaxPosition()
	occupants := make(map[int][]string)
	for _, p := range g.Players {
		if p.Position > 0 && len(p.Name) > 0 {
			initial := string([]rune(p.Name)[0])
			occupants[p.Position] = append(occupants[p.Position], initial)
		}
	}

	size := g.Board.Size
	for row := size; row >= 1; row-- {
		start := (row-1)*size + 1
		end := row * size
		var cells []string
		for col := start; col <= end; col++ {
			pos := col
			if pos > max {
				break
			}
			if names, ok := occupants[pos]; ok {
				cells = append(cells, fmt.Sprintf("[%s]", strings.Join(names, "")))
			} else {
				cells = append(cells, " . ")
			}
		}
		if row%2 == 0 {
			for i, j := 0, len(cells)-1; i < j; i, j = i+1, j-1 {
				cells[i], cells[j] = cells[j], cells[i]
			}
		}
		fmt.Println(strings.Join(cells, ""))
	}
}
```

### main.go

```go
package main

import "fmt"

func main() {
	board, err := NewBoard(10,
		[]Snake{
			{Head: 99, Tail: 10},
			{Head: 70, Tail: 30},
			{Head: 52, Tail: 25},
			{Head: 36, Tail: 6},
		},
		[]Ladder{
			{Bottom: 4, Top: 56},
			{Bottom: 14, Top: 72},
			{Bottom: 22, Top: 58},
			{Bottom: 41, Top: 79},
		},
	)
	if err != nil {
		panic(err)
	}

	alice := &Player{ID: "1", Name: "Alice"}
	bob := &Player{ID: "2", Name: "Bob"}

	game, err := NewGame(board, []*Player{alice, bob}, NewStandardDice(42))
	if err != nil {
		panic(err)
	}

	fmt.Println("--- Snake and Ladder: Alice vs Bob ---")
	turn := 0
	for game.Status == InProgress {
		turn++
		player := game.CurrentPlayer()
		before := player.Position

		roll, err := game.RollAndMove()
		if err != nil {
			panic(err)
		}

		after := player.Position
		line := fmt.Sprintf("Turn %2d: %s rolled %d: %d -> %d", turn, player.Name, roll, before, after)

		rawLand := before + roll
		if rawLand <= board.MaxPosition() && rawLand != after {
			if after < rawLand {
				line += " (snake!)"
			} else {
				line += " (ladder!)"
			}
		} else if rawLand > board.MaxPosition() {
			line += " (overshoot, stay)"
		}

		fmt.Println(line)
	}

	fmt.Printf("\nWinner: %s\n", game.GetWinner().Name)
}
```

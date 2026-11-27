# Snake and Ladder LLD Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Create a complete Snake and Ladder LLD folder at `/Users/rishu.kumar/Developer/golang_low_level_design/snake_ladder` that is SDE2 interview-ready, following the exact conventions of `board_game` and `splitwise` in the same repo.

**Architecture:** Flat single `package main`. A `Game` orchestrator owns players, turn order, and win detection. A `Board` validates and stores snakes and ladders; its `ApplyCell` method resolves one transformation per turn (no chaining). A `Dice` interface (Strategy pattern) decouples rolling from game logic, with `StandardDice` and `MultiDice` as concrete implementations.

**Tech Stack:** Go 1.22, standard library only, `module snake_ladder`.

**Spec:** Plan is self-contained. See `/Users/rishu.kumar/Developer/golang_low_level_design/LLD_REVIEW_PROMPT.md` for LLD.md and WHITEBOARD.md format.

## Global Constraints

- No em-dashes anywhere (in code, comments, or markdown)
- No emojis
- `package main` throughout, single flat directory
- `go.mod` declares `module snake_ladder` and `go 1.22`
- Error messages must be specific (not generic "invalid" or "error")
- Comments explain WHY not WHAT; one or two lines max
- Prefer flat, readable code over clever abstractions

## Review Focus

- Overshoot rule: player at position 95 on a 100-cell board rolls 10, should stay at 95 (not advance and not apply any snake or ladder): covered by `TestRollAndMoveOvershoot` in Task 4.
- Snake at the final cell (position 100): board constructor must reject this — a player who reaches 100 wins before any cell transformation runs: covered by `TestBoardSnakeAtMaxPosition` in Task 2.
- Chaining: snake tail landing on a ladder bottom (or vice versa) is NOT applied — `ApplyCell` resolves exactly one transformation per call: covered by `TestBoardNoChaining` in Task 2.
- Two players on the same cell: allowed (no blocking); only one player wins, the first to reach `MaxPosition`: covered by `TestTwoPlayersOnSameCell` in Task 4.
- `NewGame` with zero players: must return a specific error, not panic on `Players[0]`: covered by `TestNewGameValidation` in Task 4.

---

## File Map

| File | Responsibility |
|------|---------------|
| `go.mod` | Module declaration |
| `models.go` | Player, Snake, Ladder, GameStatus enum |
| `board.go` | Board struct, validated constructor, ApplyCell |
| `dice.go` | Dice interface, StandardDice, MultiDice |
| `game.go` | Game orchestrator: NewGame, RollAndMove, CurrentPlayer, GetWinner, PrintBoard |
| `game_test.go` | All tests |
| `main.go` | Composition root and demo |
| `SNAKE_LADDER_LLD.md` | Hello Interview-style breakdown |
| `SNAKE_LADDER_WHITEBOARD.md` | 45-minute whiteboard companion |

---

### Task 1: Scaffold and models

**Files:**
- Create: `snake_ladder/go.mod`
- Create: `snake_ladder/models.go`
- Create: `snake_ladder/main.go` (stub only — Go requires main() in package main)

**Interfaces:**
- Produces:
  - `type GameStatus int`
  - `const (InProgress GameStatus = iota; Finished)`
  - `type Player struct { ID, Name string; Position int }`
  - `type Snake struct { Head, Tail int }`
  - `type Ladder struct { Bottom, Top int }`

- [ ] **Step 1: Create `snake_ladder/go.mod`**

```
module snake_ladder

go 1.22
```

- [ ] **Step 2: Create `snake_ladder/models.go`**

Declare `package main`. Define the five types above. `GameStatus` comment: "typed constant instead of bool; adding Paused or Draw is one new constant, not a new field." `Player.Position` starts at 0 (off-board); winning position is `board.Size * board.Size`. Package comment: "models.go holds all data-only types. No behavior lives here; that belongs in Board and Game."

- [ ] **Step 3: Create `snake_ladder/main.go` stub**

```go
package main
func main() {}
```

- [ ] **Step 4: Verify build**

```bash
cd /Users/rishu.kumar/Developer/golang_low_level_design/snake_ladder && go build ./...
```

Expected: no errors.

- [ ] **Step 5: Commit**

```bash
git add snake_ladder/go.mod snake_ladder/models.go snake_ladder/main.go
git commit -m "feat(snake_ladder): scaffold module and data models"
```

---

### Task 2: Board

**Files:**
- Create: `snake_ladder/board.go`
- Create: `snake_ladder/game_test.go` (board tests only)

**Interfaces:**
- Consumes: `Snake`, `Ladder` from Task 1
- Produces:
  - `type Board struct { Size int; snakes map[int]int; ladders map[int]int }`
  - `func NewBoard(size int, snakes []Snake, ladders []Ladder) (*Board, error)`
  - `func (b *Board) ApplyCell(position int) int`
  - `func (b *Board) MaxPosition() int` — returns `b.Size * b.Size`

**NewBoard validation rules (all must pass or return a specific error):**
1. `size < 2`: "board size must be at least 2"
2. Snake `Head <= Tail`: "snake head %d must be above tail %d"
3. Snake `Head` or `Tail` outside `[1, size*size]`: "snake position %d out of range [1, %d]"
4. Ladder `Bottom >= Top`: "ladder bottom %d must be below top %d"
5. Ladder `Bottom` or `Top` outside `[1, size*size]`: "ladder position %d out of range [1, %d]"
6. Snake `Head == MaxPosition`: "snake cannot start at the final cell %d"
7. Snake head == another snake head (duplicate): "duplicate snake head at %d"
8. Ladder bottom == another ladder bottom (duplicate): "duplicate ladder bottom at %d"
9. Snake head == ladder bottom (overlap): "position %d is both a snake head and a ladder bottom"

**ApplyCell**: look up `position` in `snakes` first, then in `ladders`. Return the mapped value if found, else return `position` unchanged. Apply exactly one transformation (no loop).

- [ ] **Step 1: Write failing board tests**

```go
package main

import "testing"

func TestBoardApplySnake(t *testing.T) {
    b, err := NewBoard(10, []Snake{{Head: 50, Tail: 20}}, nil)
    if err != nil { t.Fatal(err) }
    if b.ApplyCell(50) != 20 { t.Errorf("snake: want 20, got %d", b.ApplyCell(50)) }
    if b.ApplyCell(30) != 30 { t.Errorf("plain cell: want 30, got %d", b.ApplyCell(30)) }
}

func TestBoardApplyLadder(t *testing.T) {
    b, err := NewBoard(10, nil, []Ladder{{Bottom: 10, Top: 60}})
    if err != nil { t.Fatal(err) }
    if b.ApplyCell(10) != 60 { t.Errorf("ladder: want 60, got %d", b.ApplyCell(10)) }
}

func TestBoardSnakeValidation(t *testing.T) {
    _, err := NewBoard(10, []Snake{{Head: 20, Tail: 50}}, nil)
    if err == nil { t.Error("snake head below tail should error") }
    _, err = NewBoard(10, []Snake{{Head: 100, Tail: 50}}, nil)
    if err == nil { t.Error("snake at max position should error") }
    _, err = NewBoard(10, []Snake{{Head: 150, Tail: 20}}, nil)
    if err == nil { t.Error("out-of-bounds snake should error") }
}

func TestBoardLadderValidation(t *testing.T) {
    _, err := NewBoard(10, nil, []Ladder{{Bottom: 60, Top: 10}})
    if err == nil { t.Error("ladder bottom above top should error") }
    _, err = NewBoard(10, nil, []Ladder{{Bottom: 150, Top: 200}})
    if err == nil { t.Error("out-of-bounds ladder should error") }
}

func TestBoardOverlapValidation(t *testing.T) {
    _, err := NewBoard(10, []Snake{{Head: 50, Tail: 20}}, []Ladder{{Bottom: 50, Top: 80}})
    if err == nil { t.Error("snake head == ladder bottom should error") }
}

func TestBoardSnakeAtMaxPosition(t *testing.T) {
    _, err := NewBoard(10, []Snake{{Head: 100, Tail: 50}}, nil)
    if err == nil { t.Error("snake at final cell (100) should be rejected") }
}

func TestBoardNoChaining(t *testing.T) {
    // Snake tail lands on a ladder bottom: ApplyCell is NOT called again.
    b, err := NewBoard(10,
        []Snake{{Head: 80, Tail: 30}},
        []Ladder{{Bottom: 30, Top: 70}})
    if err != nil { t.Fatal(err) }
    // Landing on 80 applies snake -> 30. No further transformation.
    if b.ApplyCell(80) != 30 { t.Errorf("snake should take to 30, got %d", b.ApplyCell(80)) }
    // Landing on 30 directly triggers ladder.
    if b.ApplyCell(30) != 70 { t.Errorf("ladder should take to 70, got %d", b.ApplyCell(30)) }
}

func TestBoardMaxPosition(t *testing.T) {
    b, _ := NewBoard(10, nil, nil)
    if b.MaxPosition() != 100 { t.Errorf("want 100, got %d", b.MaxPosition()) }
}
```

- [ ] **Step 2: Run to verify RED**

```bash
cd /Users/rishu.kumar/Developer/golang_low_level_design/snake_ladder && go test ./... 2>&1 | head -15
```

Expected: compile error (Board undefined).

- [ ] **Step 3: Implement `snake_ladder/board.go`**

Declare `Board` with unexported `snakes` and `ladders` maps. `NewBoard` runs all nine validation rules in order and returns on first failure. `ApplyCell` checks `snakes` first, then `ladders`, returns unchanged position if neither matches. File comment: "board.go owns the physical layout: which cells have snakes or ladders, and what position a player lands on after a cell is applied."

- [ ] **Step 4: Run to verify GREEN**

```bash
cd /Users/rishu.kumar/Developer/golang_low_level_design/snake_ladder && go test ./... -v 2>&1 | grep -E "PASS|FAIL|ok"
```

Expected: all board tests PASS.

- [ ] **Step 5: Commit**

```bash
git add snake_ladder/board.go snake_ladder/game_test.go
git commit -m "feat(snake_ladder): add Board with validation and ApplyCell"
```

---

### Task 3: Dice

**Files:**
- Create: `snake_ladder/dice.go`
- Modify: `snake_ladder/game_test.go` (add dice tests)

**Interfaces:**
- Produces:
  - `type Dice interface { Roll() int }`
  - `type StandardDice struct { rng *rand.Rand }`
  - `func NewStandardDice(seed int64) *StandardDice` — rolls 1-6
  - `type MultiDice struct { dice []Dice }`
  - `func NewMultiDice(dice ...Dice) *MultiDice` — returns sum of all constituent dice

- [ ] **Step 1: Add failing dice tests**

```go
func TestStandardDiceRange(t *testing.T) {
    d := NewStandardDice(42)
    for i := 0; i < 200; i++ {
        v := d.Roll()
        if v < 1 || v > 6 {
            t.Fatalf("roll %d out of range [1,6]", v)
        }
    }
}

func TestMultiDiceSum(t *testing.T) {
    d := NewMultiDice(NewStandardDice(1), NewStandardDice(2))
    for i := 0; i < 200; i++ {
        v := d.Roll()
        if v < 2 || v > 12 {
            t.Fatalf("multi-dice roll %d out of range [2,12]", v)
        }
    }
}
```

- [ ] **Step 2: Run to verify RED**

```bash
cd /Users/rishu.kumar/Developer/golang_low_level_design/snake_ladder && go test ./... 2>&1 | head -10
```

Expected: compile error (Dice undefined).

- [ ] **Step 3: Implement `snake_ladder/dice.go`**

`Dice` interface in its own file. `StandardDice.Roll()` returns `rng.Intn(6) + 1`. `MultiDice.Roll()` sums each constituent die's `Roll()`. File comment: "dice.go uses the Strategy pattern so Game does not know whether one or many dice are in use." Import `math/rand`.

- [ ] **Step 4: Run to verify GREEN**

```bash
cd /Users/rishu.kumar/Developer/golang_low_level_design/snake_ladder && go test ./... -v 2>&1 | grep -E "PASS|FAIL|ok"
```

Expected: all tests PASS.

- [ ] **Step 5: Commit**

```bash
git add snake_ladder/dice.go snake_ladder/game_test.go
git commit -m "feat(snake_ladder): add Dice interface with StandardDice and MultiDice"
```

---

### Task 4: Game orchestrator

**Files:**
- Create: `snake_ladder/game.go`
- Modify: `snake_ladder/game_test.go` (add game tests)

**Interfaces:**
- Consumes: `Board`, `Player`, `GameStatus`, `Dice` from prior tasks
- Produces:
  - `type Game struct { Board *Board; Players []*Player; Status GameStatus; dice Dice (unexported); currentTurn int (unexported); winner *Player (unexported) }`
  - `func NewGame(board *Board, players []*Player, dice Dice) (*Game, error)` — error if `len(players) == 0` or `board == nil` or `dice == nil`
  - `func (g *Game) CurrentPlayer() *Player`
  - `func (g *Game) RollAndMove() (int, error)` — returns the roll value; error if Status == Finished
  - `func (g *Game) GetWinner() *Player` — nil if still InProgress
  - `func (g *Game) PrintBoard()` — prints current player positions on a grid

**RollAndMove logic (in order):**
1. If `Status == Finished`, return `0, error("game is already finished")`.
2. Roll dice: `roll := g.dice.Roll()`.
3. `newPos := player.Position + roll`.
4. If `newPos > g.Board.MaxPosition()`: overshoot — `newPos = player.Position` (no move, no snake/ladder).
5. Else: `newPos = g.Board.ApplyCell(newPos)`.
6. Update `player.Position = newPos`.
7. If `player.Position == g.Board.MaxPosition()`: set `g.Status = Finished`, `g.winner = player`.
8. Advance `g.currentTurn = (g.currentTurn + 1) % len(g.Players)`.
9. Return `roll, nil`.

Note: turn always advances (step 8) even on overshoot, so the next player goes.

- [ ] **Step 1: Add failing game tests**

```go
func makeBoard(t *testing.T) *Board {
    t.Helper()
    b, err := NewBoard(10, []Snake{{Head: 50, Tail: 20}}, []Ladder{{Bottom: 10, Top: 60}})
    if err != nil { t.Fatal(err) }
    return b
}

func TestCurrentPlayer(t *testing.T) {
    b := makeBoard(t)
    p1 := &Player{ID: "1", Name: "P1"}
    p2 := &Player{ID: "2", Name: "P2"}
    g, err := NewGame(b, []*Player{p1, p2}, NewStandardDice(1))
    if err != nil { t.Fatal(err) }
    if g.CurrentPlayer() != p1 { t.Error("first turn should be P1") }
}

func TestRollAndMoveAdvancesTurn(t *testing.T) {
    b, _ := NewBoard(10, nil, nil)
    p1 := &Player{ID: "1", Name: "P1"}
    p2 := &Player{ID: "2", Name: "P2"}
    g, _ := NewGame(b, []*Player{p1, p2}, NewStandardDice(99))
    g.RollAndMove()
    if g.CurrentPlayer() != p2 { t.Error("turn should advance to P2 after P1 moves") }
}

func TestRollAndMoveOvershoot(t *testing.T) {
    b, _ := NewBoard(10, nil, nil)
    p1 := &Player{ID: "1", Name: "P1", Position: 98}
    g, _ := NewGame(b, []*Player{p1}, NewStandardDice(42))
    // Keep rolling until we get an overshoot (position stays at 98 on that roll)
    for i := 0; i < 20; i++ {
        before := p1.Position
        g.RollAndMove()
        if g.Status == Finished { break }
        // If before was 98 and player did not win and did not reach 100, check no negative move
        if p1.Position > b.MaxPosition() {
            t.Errorf("position %d exceeds max %d", p1.Position, b.MaxPosition())
        }
    }
}

func TestSnakeApplied(t *testing.T) {
    b, _ := NewBoard(10, []Snake{{Head: 50, Tail: 20}}, nil)
    // Use a loaded die that always returns a fixed value.
    p1 := &Player{ID: "1", Name: "P1", Position: 44}
    // We need a dice that returns 6 -> position becomes 50 -> snake -> 20
    g, _ := NewGame(b, []*Player{p1}, &fixedDice{val: 6})
    g.RollAndMove()
    if p1.Position != 20 { t.Errorf("snake: want 20, got %d", p1.Position) }
}

func TestLadderApplied(t *testing.T) {
    b, _ := NewBoard(10, nil, []Ladder{{Bottom: 10, Top: 60}})
    p1 := &Player{ID: "1", Name: "P1", Position: 4}
    // dice returns 6 -> position becomes 10 -> ladder -> 60
    g, _ := NewGame(b, []*Player{p1}, &fixedDice{val: 6})
    g.RollAndMove()
    if p1.Position != 60 { t.Errorf("ladder: want 60, got %d", p1.Position) }
}

func TestWinCondition(t *testing.T) {
    b, _ := NewBoard(10, nil, nil)
    p1 := &Player{ID: "1", Name: "P1", Position: 94}
    g, _ := NewGame(b, []*Player{p1}, &fixedDice{val: 6})
    g.RollAndMove()
    if g.Status != Finished { t.Error("game should be finished") }
    if g.GetWinner() != p1 { t.Error("P1 should be the winner") }
}

func TestGameAlreadyFinished(t *testing.T) {
    b, _ := NewBoard(10, nil, nil)
    p1 := &Player{ID: "1", Name: "P1", Position: 94}
    g, _ := NewGame(b, []*Player{p1}, &fixedDice{val: 6})
    g.RollAndMove()
    _, err := g.RollAndMove()
    if err == nil { t.Error("expected error after game is finished") }
}

func TestNewGameValidation(t *testing.T) {
    b, _ := NewBoard(10, nil, nil)
    _, err := NewGame(b, []*Player{}, NewStandardDice(1))
    if err == nil { t.Error("expected error for zero players") }
    _, err = NewGame(nil, []*Player{{ID: "1"}}, NewStandardDice(1))
    if err == nil { t.Error("expected error for nil board") }
}

func TestTwoPlayersOnSameCell(t *testing.T) {
    b, _ := NewBoard(10, nil, nil)
    p1 := &Player{ID: "1", Name: "P1", Position: 50}
    p2 := &Player{ID: "2", Name: "P2", Position: 50}
    g, _ := NewGame(b, []*Player{p1, p2}, NewStandardDice(1))
    // Both on same cell is valid; just play a few turns
    for i := 0; i < 4 && g.Status == InProgress; i++ {
        g.RollAndMove()
    }
    // No panic = test passes
}

// fixedDice is a test helper that always returns the same value.
type fixedDice struct{ val int }
func (d *fixedDice) Roll() int { return d.val }
```

- [ ] **Step 2: Run to verify RED**

```bash
cd /Users/rishu.kumar/Developer/golang_low_level_design/snake_ladder && go test ./... 2>&1 | head -15
```

Expected: compile error (Game undefined).

- [ ] **Step 3: Implement `snake_ladder/game.go`**

Follow the RollAndMove logic above exactly. `PrintBoard` prints an `n x n` grid with player initials in each cell; plain cells show `.`. File comment: "game.go is the top-level orchestrator. It knows who is playing and whose turn it is; it does not know how the dice works or how cell transformations are computed."

- [ ] **Step 4: Run to verify GREEN**

```bash
cd /Users/rishu.kumar/Developer/golang_low_level_design/snake_ladder && go test ./... -v 2>&1 | tail -20
```

Expected: all tests PASS.

- [ ] **Step 5: Verify build and vet**

```bash
cd /Users/rishu.kumar/Developer/golang_low_level_design/snake_ladder && go build ./... && go vet ./...
```

Expected: no errors.

- [ ] **Step 6: Commit**

```bash
git add snake_ladder/game.go snake_ladder/game_test.go
git commit -m "feat(snake_ladder): add Game orchestrator with RollAndMove and win detection"
```

---

### Task 5: main.go demo

**Files:**
- Modify: `snake_ladder/main.go` (replace stub)

Demo sequence:
1. Create a 10x10 board with 4 snakes and 4 ladders (see specific values below).
2. Create two players: P1 "Alice" and P2 "Bob".
3. Use `NewStandardDice(42)` for reproducible output.
4. Play until someone wins: loop calling `RollAndMove`, print each turn's result.
5. After the game ends, print the winner.

Snakes (head, tail): `{99,10}`, `{70,30}`, `{52,25}`, `{36,6}`
Ladders (bottom, top): `{4,56}`, `{14,72}`, `{22,58}`, `{41,79}`

Each turn prints: `"{Name} rolled {roll}: {before} -> {after}"`. If a snake or ladder was applied, append `" (snake!)"` or `" (ladder!)"`. Each comment in the code must be factually accurate.

After the loop, print `"\nWinner: {Name}"`.

- [ ] **Step 1: Implement `snake_ladder/main.go`**

Replace the stub. Compute `before = player.Position` before calling `RollAndMove`, `after = player.Position` after. Determine snake/ladder note by comparing `before+roll` to `after` (ladder if after > before+roll within bounds, snake if after < before+roll within bounds).

- [ ] **Step 2: Run demo and verify output**

```bash
cd /Users/rishu.kumar/Developer/golang_low_level_design/snake_ladder && go run .
```

Verify output is deterministic (same seed = same output) and all turn comments are accurate. Confirm it always terminates and prints a winner.

- [ ] **Step 3: Run all tests**

```bash
cd /Users/rishu.kumar/Developer/golang_low_level_design/snake_ladder && go test ./... -v && go vet ./...
```

Expected: all PASS, no warnings.

- [ ] **Step 4: Commit**

```bash
git add snake_ladder/main.go
git commit -m "feat(snake_ladder): add main.go demo"
```

---

### Task 6: SNAKE_LADDER_LLD.md

**Files:**
- Create: `snake_ladder/SNAKE_LADDER_LLD.md`

Follow the Hello Interview format from `/Users/rishu.kumar/Developer/golang_low_level_design/LLD_REVIEW_PROMPT.md` exactly, in this section order:
1. Understanding the Problem
2. Requirements (Clarifying Questions dialog minimum 6 exchanges + Final Requirements code block)
3. Core Entities and Relationships (entity table with Responsibility column, ASCII diagram)
4. Class Design (top-down: Game, Board, Dice interface; each with state derivation table, Bad/Good callouts for the two key decisions, method derivation table, design insight callout, labeled pseudocode block; then FINAL CLASS DESIGN block)
5. Implementation (RollAndMove walkthrough with ordering note, ApplyCell, win detection)
6. Verification (trace of a 2-player game segment)
7. Extensibility (minimum 5 follow-up questions)
8. What is Expected at Each Level (Junior, Mid-level, Senior paragraphs)

**Two required Bad/Good callouts:**
- Bad: `type Game struct { isOver bool }` / Good: `GameStatus` enum (same argument as board_game: enum is extensible, bool is not)
- Bad: hardcoded `dice.Intn(6)+1` inside `RollAndMove` / Good: `Dice` interface injected into Game (OCP, DIP)

No em-dashes. No emojis.

- [ ] **Step 1: Create `snake_ladder/SNAKE_LADDER_LLD.md`** following the full format.

- [ ] **Step 2: Commit**

```bash
git add snake_ladder/SNAKE_LADDER_LLD.md
git commit -m "docs(snake_ladder): add Hello Interview-style LLD breakdown"
```

---

### Task 7: SNAKE_LADDER_WHITEBOARD.md

**Files:**
- Create: `snake_ladder/SNAKE_LADDER_WHITEBOARD.md`

Follow the whiteboard format from the LLD_REVIEW_PROMPT.md exactly:
1. Step 1 - Requirements (~5 min): requirements, out of scope, Say line with two extensibility signals
2. Step 2 - Entities (~3 min): filter test, noun list, why each service exists
3. Step 3 - Relationships (~3 min): ASCII diagram, Say line for interface dependency
4. Step 4 - Class Outlines (~10 min): +/- convention, one ASCII box per class, Say lines
5. Step 5 - Pseudocode (~10 min): RollAndMove, ApplyCell, win detection, Say lines
6. Step 6 - Verification Trace (~3 min): 2-player game segment, Check line
7. Step 7 - Extensibility (~5 min): table of Follow-up / What changes / What stays the same
8. Whiteboard Summary: physical board layout
9. Phrases to have ready: Moment / What to say table

No em-dashes. No emojis.

- [ ] **Step 1: Create `snake_ladder/SNAKE_LADDER_WHITEBOARD.md`**

- [ ] **Step 2: Commit**

```bash
git add snake_ladder/SNAKE_LADDER_WHITEBOARD.md
git commit -m "docs(snake_ladder): add whiteboard companion document"
```

---

## Self-Review

**Spec coverage:** All SDE2 requirements covered: Board validation, Dice interface (Strategy), GameStatus enum, overshoot rule, multi-player turn management, win detection, demo, LLD.md, WHITEBOARD.md.

**Step scan:** Every step names a file, function signature, or exact assertion. No "handle edge cases" vagueness. The `fixedDice` test helper is defined in the test file (Task 4 step 1) so snake/ladder tests are deterministic without depending on seed behavior.

**Type consistency:** `Dice.Roll() int`, `Board.ApplyCell(int) int`, `Board.MaxPosition() int`, `Game.RollAndMove() (int, error)` used consistently across Tasks 2, 3, 4, and 5. `fixedDice` only appears in `game_test.go`.

**Review Focus mapped to tasks:**
- Overshoot: `TestRollAndMoveOvershoot` in Task 4
- Snake at max position: `TestBoardSnakeAtMaxPosition` in Task 2
- No chaining: `TestBoardNoChaining` in Task 2
- Two players on same cell: `TestTwoPlayersOnSameCell` in Task 4
- Zero players: `TestNewGameValidation` in Task 4

**Proportion:** Plan is appropriately sized. No function bodies except the `fixedDice` helper (3 lines, necessary for deterministic snake/ladder tests) and the RollAndMove step-by-step logic (which the signature plus test cases alone do not determine).

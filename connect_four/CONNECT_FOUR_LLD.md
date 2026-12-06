# Connect Four -- Low Level Design

## Understanding the Problem

> Design a two-player Connect Four game. Players alternate dropping colored discs into a
> vertical grid. A disc falls to the lowest available row in its column. The first player
> to connect four discs in a row (horizontally, vertically, or diagonally) wins.
> If the board fills with no winner, the game ends in a draw.

The core design challenge is **figuring out what each class is responsible for**. The wrong instinct is to put gravity, win detection, turn management, and state tracking all into one large `Game` class. That object becomes impossible to test in pieces and impossible to explain clearly. The right approach separates the board (owns the grid and enforces gravity) from the game (owns turn order and outcome). A subtler challenge is deciding what to do about AI opponents: putting bot logic inside `Game` ties a specific algorithm into the orchestrator and makes it impossible to swap difficulty levels without rewriting `Game`. The design handles this through an interface instead.

---

## Requirements

### Clarifying Questions

The goal is to surface ambiguity early and get to a concrete spec. This mirrors the same process we use when clarifying requirements on a real project.

A reliable way to structure your questions is to cover four areas: what the core actions are, how errors should be handled, what the boundaries of the system are, and whether we need to plan for future extensions.

Here's how a conversation between you and the interviewer might go:

> **You:** "When a player drops a disc into a column, does it fall to the lowest available row automatically, or does the player specify a row?"
> **Interviewer:** "It falls automatically. Gravity is part of the game."

This confirms that the board, not the caller, is responsible for placing the disc at the correct row. It also means `PlaceDisc` needs to return the row where the disc landed, because win detection needs that anchor point.

> **You:** "What are all the ways the game can end?"
> **Interviewer:** "Win when a player connects four discs in a row -- horizontal, vertical, or either diagonal. Draw when the board is full with no winner."

Three terminal states: won, draw, in progress. That is a clear signal to use an enum, not boolean flags.

> **You:** "How should invalid moves be reported? For example, a full column, a move out of turn, or a move after the game is already over?"
> **Interviewer:** "Return an error. The move should be rejected and the state should not change."

Errors must be non-destructive. The caller gets a specific error message and retries. This shapes how `MakeMove` orders its validation -- all checks happen before any state is modified.

> **You:** "Does the board size need to be configurable, or is it always 6 rows by 7 columns?"
> **Interviewer:** "Start with 6 by 7. Mention how you would make it configurable."

The standard 6x7 is the base requirement. This means we can use constants for defaults, but construction should accept rows and cols so the board is not hardcoded.

> **You:** "Do we need to support an AI opponent? And do we need an undo or move history feature?"
> **Interviewer:** "Mention AI as an extension. Undo would be nice if it doesn't complicate the core design too much."

AI is an extension point. We define a `BotEngine` interface now and leave implementations as separate structs. Undo is in scope: we keep a `moveHistory` slice in `Game` and a `ClearCell` method on `Board`.

> **You:** "Should the game support more than two players, or is two players fixed?"
> **Interviewer:** "Two players for now. Mention how you would extend it."

Fixed at two players for core requirements. The turn-switching logic should be simple enough that extending to three players is a localized change.

### Final Requirements

```
FINAL REQUIREMENTS

Requirements:
1. Two players take turns dropping discs into a 7-column, 6-row grid.
2. A disc falls to the lowest available row in the chosen column (gravity).
3. Win: the first player to connect four discs in a row (horizontal, vertical, or diagonal).
4. Draw: the board is full with no winner.
5. Invalid moves are rejected: full column, out of turn, game already over.

Out of scope:
- UI or rendering
- Concurrent or networked multiplayer
- AI opponent (defined as an extension via BotEngine interface)
- Configurable board size (6x7 is the default; construction accepts rows/cols)
- Persistent save/load
```

---

## Core Entities and Relationships

Start by asking yourself: what are the main "things" in this problem? Look for nouns in your requirements and think about what responsibilities each one should have.

> **A common mistake** is making `Player` an interface with a `ChooseMove` method. That conflates identity (who the player is) with decision-making (how they choose a column). A human player does not "choose" anything -- the UI does. Mixing these two concerns into one interface forces every human player to implement bot logic. Keep identity and behavior separate.

Apply the filter test to every noun from the requirements:

- Does it own changing state or enforce a rule? **class**
- Is it just data attached to something else? **field on that class**

| Noun | Classification | Reason |
|---|---|---|
| game | class | Owns turn order, game state, winner, and move history. Orchestrates the flow. |
| board | class | Owns the grid. Enforces gravity and detects wins. Has its own lifecycle independent of turn logic. |
| player | class | Owns name and color. Identity only. No game logic. |
| disc | NOT a class | A `DiscColor` enum value stored in a grid cell. It owns no state. |
| column | NOT a class | An `int` parameter to `PlaceDisc`. |
| row | NOT a class | An `int` returned by `PlaceDisc`. |
| move | class | A value object carrying player, row, and col for undo and history. |
| bot engine | interface | Swappable AI strategy. Different difficulty levels are different implementations. |

| Entity | Responsibility |
|---|---|
| `Game` | Orchestrates turns, validates moves, tracks game state and winner, and stores move history for undo. It delegates grid operations to `Board` and does not know how gravity works. |
| `Board` | Owns the grid of disc colors. Enforces gravity on placement, detects four-in-a-row wins, and supports cell clearing for undo. It does not know whose turn it is. |
| `Player` | Holds a player's name and disc color. It is an identity record, not a decision-maker. |
| `Move` | A value object recording which player played, and at which row and column. Carries everything needed to reverse the move. |
| `BotEngine` | An interface for AI opponents. Implementations receive the full `Game` state and return a column. The game orchestrator does not contain any AI logic. |

```
                +-----------------------------+
                |           Game              |
                |  board, player1, player2    |
                |  currentPlayer, state,      |
                |  winner, moveHistory        |
                +----+-------------------+----+
                     |                   |
              has-a  |            has-many (player1,
                     v            player2, currentPlayer)
               +----------+          +-----------+
               |  Board   |          |  Player   |
               |  grid    |          |  name     |
               |  rows    |          |  color    |
               |  cols    |          +-----------+
               +----------+

Game --------has-many------> []Move   (move history / undo)

Extension:
   BotEngine  <<interface>>
   ChooseMove(game) -> int
        ^
        |-- SimpleBotEngine  (first valid column)
        |-- RandomBotEngine  (random valid column)
        +-- SmartBotEngine   (win if possible, block, center, random)
```

The dependency on `BotEngine` goes through an interface. `Game` never imports any concrete bot type. Adding a new difficulty level means adding a new struct that satisfies `ChooseMove` -- zero changes to `Game` or `Board`.

---

## Class Design

I recommend starting with a top-down approach. Begin by designing the orchestrator first since it is the primary entry point. Once we have defined its interface, work your way down to the supporting classes. This keeps us focused on the public API instead of getting lost in implementation details.

For each entity, we will derive both the state and the behavior (methods) directly from the final set of requirements.

---

### Game

`Game` is the orchestrator. It enforces turn order, tracks who won, and manages move history. You can derive almost everything about `Game` directly from the final set of requirements. During the interview, revisit the requirements and ask: "What does `Game` need to remember to enforce this?"

**State derivation:**

| Requirement | What `Game` must track |
|---|---|
| A disc falls to the lowest row in the chosen column | `board *Board` -- delegates placement to Board |
| Two players take turns | `player1 *Player`, `player2 *Player`, `currentPlayer *Player` |
| Win: a player connects four discs | `state GameState`, `winner *Player` |
| Draw: board is full with no winner | `state GameState` (the same field handles both outcomes) |
| Invalid moves are rejected | `state GameState` -- checked before any mutation |
| Undo and move history (extension) | `moveHistory []Move` |

**Bad Solution: three boolean flags for game state**

```go
// BAD: three separate booleans
type Game struct {
    isInProgress bool
    isWon        bool
    isDraw       bool
}
```

Three booleans give eight possible combinations. Only three of those are valid. The other five (for example, `isWon=true` and `isDraw=true` simultaneously) are nonsensical but representable. Any code that reads these flags must handle impossible states it can never actually reach.

**Great Solution: a three-value enum**

```go
// GREAT: enum makes invalid states unrepresentable
type GameState int

const (
    InProgress GameState = iota
    Won
    Draw
)
```

The enum limits the valid values in circulation to exactly three named constants. Go does not enforce exhaustive switch statements at compile time, but by convention any `switch` on `GameState` can cover all three cases cleanly. Any value outside the three constants would be an unconventional, unexplained integer with no meaning in the codebase.

**Method derivation:**

| Need from requirements | Method on `Game` |
|---|---|
| A player drops a disc into a column | `MakeMove(player *Player, col int) error` |
| Convenience: use current player automatically | `MakeMoveByColumn(col int) error` |
| Whose turn is it? | `CurrentPlayer() *Player` |
| What is the game outcome? | `State() GameState`, `Winner() *Player` |
| Has the game ended? | `IsOver() bool` |
| Undo (extension requirement) | `UndoLastMove() error` |
| BotEngine needs game state to decide a column | `Board() *Board`, `ValidMoves() []int`, `Opponent(player *Player) *Player` |
| SmartBot needs to identify the opponent | `Player2() *Player` |

> **Encapsulation note:** All fields in `Game` are unexported (lowercase). The only way to read `state`, `winner`, or `currentPlayer` is through the public methods `State()`, `Winner()`, and `CurrentPlayer()`. This means the internal representation can change without breaking any caller. If `currentPlayer` were a public field, every caller could read or write it directly.

```
GAME

+ NewGame(p1, p2 *Player) *Game

- board         *Board           // owns grid operations
- player1       *Player          // identity: never changes after construction
- player2       *Player          // identity: never changes after construction
- currentPlayer *Player          // which player's turn it is right now
- state         GameState        // InProgress | Won | Draw
- winner        *Player          // nil until someone wins
- moveHistory   []Move           // for undo; grows with each valid move

+ MakeMove(player *Player, col int) error
+ MakeMoveByColumn(col int) error   // convenience: uses currentPlayer
+ UndoLastMove() error
+ CurrentPlayer() *Player
+ State() GameState
+ Winner() *Player
+ IsOver() bool
+ ValidMoves() []int
+ Board() *Board                // read access for BotEngine
+ Opponent(player *Player) *Player
+ Player2() *Player
```

---

### Board

`Board` owns the grid. It knows how discs fall, whether a column is full, and whether a just-placed disc completes a winning line. You can derive almost everything about `Board` directly from the final set of requirements. During the interview, revisit the requirements and ask: "What does `Board` need to remember to enforce this?"

**State derivation:**

| Requirement | What `Board` must track |
|---|---|
| A disc falls to the lowest available row | `grid [][]DiscColor` -- the two-dimensional grid of disc colors |
| Configurable board size (mentioned as extension) | `rows int`, `cols int` -- not hardcoded |
| Win condition checks scan from an anchor | `WinLength` constant (4) -- parameterizes the scan length |

**Method derivation:**

| Need from requirements | Method on `Board` |
|---|---|
| A disc falls to the lowest available row | `PlaceDisc(col int, color DiscColor) int` -- returns landing row, -1 if full |
| Check win after each placement | `CheckWin(row, col int, color DiscColor) bool` |
| Is a column full? | `CanPlace(col int) bool` |
| Is the whole board full? | `IsFull() bool` |
| List valid columns | `ValidMoves() []int` |
| Undo: remove a disc | `ClearCell(row, col int) bool` |
| Bot simulates moves without changing the live board | `Copy() *Board` |
| Win detection needs to stay in bounds | `InBounds(row, col int) bool` (public; exposed so bots and tests can range-check without accessing the grid directly) |
| Count consecutive matching discs in one direction | `countInDirection(row, col, dRow, dCol int, color DiscColor) int` (private; it is an internal detail of CheckWin and has no caller outside the Board) |

**Bad Solution: a separate class for disc placement**

```go
// BAD: DiscPlacer service wrapping Board
type DiscPlacer struct{ board *Board }
func (dp *DiscPlacer) Place(col int, color DiscColor) int { ... }
```

`DiscPlacer` has one method. It wraps one method on `Board`. It exists only to satisfy a naming convention. The placement algorithm reads and writes `board.grid`, so it already belongs on `Board`. An extra wrapper adds a layer with no independent reason to change.

**Great Solution: PlaceDisc belongs on Board**

```go
// GREAT: placement belongs on the struct that owns the grid
func (b *Board) PlaceDisc(col int, color DiscColor) int { ... }
```

`Board` is the only struct with access to `grid`. Placement reads the grid to find the lowest empty row and writes to it. That is a single responsibility -- both operations belong on `Board`.

> **Design insight:** `PlaceDisc` returns the landing row, not just a success boolean. This is not a convenience. `CheckWin` requires the exact row and column of the placed disc as its starting anchor. Without the return value, `Game.MakeMove` would have to scan the whole grid to find where the disc landed before it could call `CheckWin`. The return value eliminates that scan entirely.

```
BOARD

+ NewBoard(rows, cols int) *Board
+ NewDefaultBoard() *Board               // 6 rows x 7 cols

- rows       int
- cols       int
- grid       [][]DiscColor               // nil/Empty = unoccupied

+ PlaceDisc(col int, color DiscColor) int   // returns landing row; -1 if full
+ CheckWin(row, col int, color DiscColor) bool
+ CanPlace(col int) bool
+ IsFull() bool
+ ValidMoves() []int
+ ClearCell(row, col int) bool           // for undo: sets cell back to Empty
+ Copy() *Board                          // deep copy for bot simulation
+ Cell(row, col int) DiscColor           // read access for display
+ Rows() int
+ Cols() int
+ InBounds(row, col int) bool
+ String() string                        // display the board

- countInDirection(row, col, dRow, dCol int, color DiscColor) int
```

---

### Player

`Player` is a data holder. It records the two things that define a player's identity: their name and their disc color. You can derive almost everything about `Player` directly from the final set of requirements. During the interview, revisit the requirements and ask: "What does `Player` need to remember to enforce this?"

**State derivation:**

| Requirement | What `Player` must track |
|---|---|
| Two players take turns | `name string` -- to display whose turn it is |
| Each player has a distinct disc color | `color DiscColor` -- passed to `PlaceDisc` on each move |

**Method derivation:**

| Need from requirements | Method on `Player` |
|---|---|
| `Game` needs to know the current player's color | `Color() DiscColor` |
| Display and debugging | `Name() string` |

> **Design insight:** `Player` has no methods that change state. Both fields are unexported and set once at construction. This is intentional: a player's identity does not change during a game. Making the fields private with getter methods means the caller cannot accidentally mutate `name` or `color` midgame.

```
PLAYER

+ NewPlayer(name string, color DiscColor) *Player

- name   string       // immutable after construction
- color  DiscColor    // immutable after construction

+ Name() string
+ Color() DiscColor
```

---

### Move (Value Object)

`Move` is a value object. It records what happened on a single turn so the move can be reversed.

**State derivation:**

| Requirement | What `Move` must track |
|---|---|
| Undo restores whose turn it was | `Player *Player` -- pointer; value copy would break pointer equality checks |
| Undo must clear the specific cell | `Row int`, `Col int` |

```
MOVE  (value object)

  Player  *Player   // pointer to the player who made this move
  Row     int
  Col     int
```

---

### BotEngine Interface

**Bad Solution: if/else inside Game.MakeMoveByColumn for bot difficulty**

```go
// BAD: bot logic living inside the orchestrator
func (g *Game) BotMove(difficulty string) error {
    var col int
    if difficulty == "easy" {
        col = g.validMoves()[0]
    } else if difficulty == "hard" {
        col = g.findBestMove()
    }
    return g.MakeMoveByColumn(col)
}
```

Adding a new difficulty level requires editing `Game`. The orchestrator now has two independent reasons to change: game rules and AI algorithms. If the hard AI has a bug, the fix touches `Game`.

**Great Solution: Strategy Pattern via BotEngine interface**

```go
// GREAT: Game depends on the abstraction, not the algorithm
type BotEngine interface {
    ChooseMove(game *Game) int
}
```

Each difficulty level is a separate struct. `Game` holds a reference to the interface. Adding a new difficulty level is a new file with a new struct -- zero changes to `Game`.

```
BOTENGINE  <<interface>>

  ChooseMove(game *Game) int   // returns column to play; -1 if no valid moves
```

| Implementation | Strategy |
|---|---|
| `SimpleBotEngine` | Returns the first valid column |
| `RandomBotEngine` | Returns a random valid column; useful for testing |
| `SmartBotEngine` | Win if possible, block opponent win, prefer center, then random |

`SmartBotEngine.ChooseMove` uses `board.Copy()` to simulate placing a disc without changing the live board. It calls `boardCopy.PlaceDisc` and `boardCopy.CheckWin` to test whether a column produces a win, then discards the copy. The real board is never touched.

---

### Final Class Design

```
FINAL CLASS DESIGN

Game (orchestrator)
  - board         *Board
  - player1       *Player
  - player2       *Player
  - currentPlayer *Player
  - state         GameState     // InProgress | Won | Draw
  - winner        *Player       // nil until Won
  - moveHistory   []Move
  + MakeMove(player *Player, col int) error
  + MakeMoveByColumn(col int) error
  + UndoLastMove() error
  + CurrentPlayer() *Player
  + State() GameState
  + Winner() *Player
  + IsOver() bool
  + ValidMoves() []int
  + Board() *Board
  + Opponent(player *Player) *Player

Board (grid + gravity + win detection)
  - rows, cols    int
  - grid          [][]DiscColor
  + PlaceDisc(col int, color DiscColor) int
  + CheckWin(row, col int, color DiscColor) bool
  + CanPlace(col int) bool
  + IsFull() bool
  + ValidMoves() []int
  + ClearCell(row, col int) bool
  + Copy() *Board

Player (identity only)
  - name   string
  - color  DiscColor
  + Name() string
  + Color() DiscColor

Move (value object)
  Player  *Player
  Row     int
  Col     int

BotEngine <<interface>>
  ChooseMove(game *Game) int
```

`Game` stays focused on turn order, state transitions, and outcome tracking. `Board` stays focused on the grid: placement, win detection, and cell clearing. Neither class knows what the other's internal representation looks like.

---

## Implementation

With the core classes defined, the next step is walking through how each method actually behaves. For each method, follow a consistent pattern:

1. Define the core logic -- the happy path that fulfills the requirement.
2. Consider edge cases -- what can go wrong? Invalid inputs, illegal states, boundary conditions.

For `Game`, the core method is `MakeMove`. It encapsulates the full lifecycle of a single turn: validating state, delegating placement to `Board`, recording history, and checking for a terminal outcome.

---

### MakeMove

**Core logic:**

1. Check that the game is still in progress. Reject if `state != InProgress`.
2. Check that the right player is acting. Reject if `player != currentPlayer`.
3. Delegate placement to `board.PlaceDisc(col, player.Color())`. If `PlaceDisc` returns `-1`, the column is full or out of bounds -- reject.
4. Record `Move{player, row, col}` in `moveHistory`.
5. Call `board.CheckWin(row, col, player.Color())`. If true: set `state = Won`, set `winner = player`, return nil.
6. Call `board.IsFull()`. If true: set `state = Draw`, return nil.
7. Otherwise: advance the turn by swapping `currentPlayer`.

**Edge cases (reject before touching state):**

- Game already over: return `ErrGameOver` before any mutation.
- Wrong player: return `ErrNotYourTurn` before any mutation.
- Full column or out-of-bounds column: `PlaceDisc` returns `-1`; return `ErrInvalidMove`.

> **Ordering insight:** Turn does not advance after a winning or drawing move. After `Won` or `Draw`, `currentPlayer` stays on the last player. The game is over and no further `MakeMove` calls will succeed. This keeps the terminal state clean and avoids a turn swap that would only need to be undone on undo.

```
MAKEMOVE

MakeMove(player, col):
    if state != InProgress:
        return ErrGameOver

    if player != currentPlayer:
        return ErrNotYourTurn

    row = board.PlaceDisc(col, player.Color())
    if row == -1:
        return ErrInvalidMove

    moveHistory.append(Move{player, row, col})

    if board.CheckWin(row, col, player.Color()):
        state = Won
        winner = player
        return nil

    if board.IsFull():
        state = Draw
        return nil

    switchTurn()   // only on a valid, non-terminal move
    return nil
```

**Alternatives:**

- We could check `board.CanPlace(col)` before calling `PlaceDisc` to give a more specific error message. The current design delegates this check to `PlaceDisc`, which keeps the validation co-located with the grid knowledge. The trade-off is a slightly less descriptive error at the `Game` level.
- We could expose `switchTurn` as a public method and let the caller control turn advancement. The current design keeps turn control private because external turn manipulation would bypass the win and draw checks.

---

### PlaceDisc

**Core logic:**

1. Check `CanPlace(col)`: the column must be in bounds and the top cell (`grid[0][col]`) must be empty. If the top cell is occupied, the column is completely full because gravity fills from the bottom up. Return `-1` if the check fails.
2. Scan from the bottom row upward (`rows-1` down to `0`).
3. At the first `Empty` cell, write `color` into `grid[row][col]` and return `row`.

**Edge cases:**

- Column index out of bounds: `CanPlace` catches this.
- Column completely full: `CanPlace` catches this.
- Board already full: `CanPlace` on any column returns false, so no disc is placed.

> **Return value insight:** `PlaceDisc` returns the landing row. `CheckWin` needs the exact coordinates of the disc just placed as its starting anchor. Without the returned row, `MakeMove` would have to scan the grid to find the disc before calling `CheckWin`. Returning the row eliminates that scan and keeps `MakeMove` simple.

```
PLACEDISC

PlaceDisc(col, color):
    if not CanPlace(col):
        return -1

    for row = rows-1 downto 0:
        if grid[row][col] == Empty:
            grid[row][col] = color
            return row

    return -1   // unreachable if CanPlace passed; defensive only
```

**Alternatives:**

- We could scan from the top instead of the bottom. Scanning from the bottom is correct because "lowest available row" means the highest index in a standard top-indexed grid where row 0 is the top.
- We could store a per-column height counter to avoid the scan. This reduces `PlaceDisc` from O(rows) to O(1). The trade-off is added state to maintain. For a 6-row board the scan is fast enough that the complexity is not worth it in an interview context.

---

### CheckWin

**Core logic:**

1. Guard: return false if the anchor cell is out of bounds or does not hold the expected color. Without this guard, an anchor cell next to three discs of the same color would falsely count them.
2. Iterate over four direction vectors: `(0,1)` horizontal, `(1,0)` vertical, `(1,1)` diagonal down-right, `(1,-1)` diagonal down-left.
3. For each direction, start count at 1 (the placed disc). Call `countInDirection` forward, then backward along the same axis.
4. If count is at least `WinLength` (4), return true.
5. After all four directions, return false.

**Edge cases:**

- Anchor cell out of bounds: guard returns false.
- Anchor cell does not match the color: guard returns false. This prevents a stale anchor from producing false positives after an undo.
- Less than four discs of this color on the board: count never reaches `WinLength`.

> **Data-driven insight:** One algorithm handles all four win directions. The alternative -- four separate methods for horizontal, vertical, and two diagonals -- copies the same scan logic four times. A bug in the scan would need to be fixed in four places, and the four methods could silently drift apart. The direction vectors are fixed data, not runtime-swappable behaviors. This is data-driven design, not the Strategy Pattern.

```
CHECKWIN

CheckWin(row, col, color):
    if not inBounds(row, col): return false
    if grid[row][col] != color: return false

    directions = [(0,1), (1,0), (1,1), (1,-1)]
    //            horiz   vert   diag\  diag/

    for each (dr, dc) in directions:
        count = 1
        count += countInDirection(row, col, +dr, +dc, color)
        count += countInDirection(row, col, -dr, -dc, color)
        if count >= WinLength:
            return true

    return false

countInDirection(row, col, dr, dc, color):
    count = 0
    r, c = row+dr, col+dc
    while inBounds(r, c) and grid[r][c] == color:
        count++
        r += dr
        c += dc
    return count
```

**Alternatives:**

- We could check all four directions in one pass using a 2D array of all 8 direction pairs and then deduplicate by checking both directions together. The current implementation makes the axis-pairing explicit (`+dr/+dc` and `-dr/-dc`), which is easier to read in an interview.
- We could cache win detection results per-column. Since `CheckWin` is only called once per move on the exact landing cell, there is no repeated computation to cache. The win check is O(rows + cols) per move, which is constant for the fixed board size.

---

### UndoLastMove

**Core logic:**

1. If `moveHistory` is empty, return `ErrNoMovesToUndo`.
2. Pop the last `Move` from `moveHistory`.
3. Call `board.ClearCell(lastMove.Row, lastMove.Col)` to set the cell back to `Empty`.
4. Restore `currentPlayer = lastMove.Player`.
5. Set `state = InProgress` and `winner = nil`.

**Edge cases:**

- No moves to undo: return an error immediately.
- Undoing from a `Won` or `Draw` state: the state reset to `InProgress` is correct. Undo always restores the game to in-progress regardless of which terminal state it had reached.

> **Atomic restore insight:** Undo modifies four pieces of state atomically: board cell, current player, game state, and winner. The `Move` struct carries everything needed to reverse itself. If any of these four were missed, the game would be in an inconsistent state: for example, resetting `state = InProgress` without resetting `winner` would allow the previous "winner" to still be reported while the game is supposedly in progress.

```
UNDOLASTMOVE

UndoLastMove():
    if moveHistory is empty:
        return ErrNoMovesToUndo

    lastMove = moveHistory.pop()
    board.ClearCell(lastMove.Row, lastMove.Col)
    currentPlayer = lastMove.Player
    state = InProgress
    winner = nil
    return nil
```

**Alternatives:**

- We could store a full board snapshot with each `Move` instead of just coordinates. This makes undo O(1) for the board restore, but each snapshot costs O(rows * cols) memory and makes the move history much heavier. For a 6x7 board this is 42 cells per snapshot. The coordinate approach is more memory-efficient and correct for a stack-based undo.
- We could allow multiple levels of undo. The current slice-based `moveHistory` already supports this. `UndoLastMove` can be called repeatedly until the slice is empty.

---

## Verification

Let us trace through a quick game to verify the state transitions work correctly. We use a simplified 4-row by 3-column board to keep the trace concise.

```
CONNECT FOUR TRACE

Setup: 4-row x 3-column board. P1=Red. P2=Yellow. P1 goes first.
State: InProgress. currentPlayer=P1. board is empty.

Move 1: P1 -> MakeMove(P1, col=1)
  Validations: state=InProgress OK, player=currentPlayer OK
  PlaceDisc(1, Red): scans row=3 (Empty) -> grid[3][1]=Red, returns row=3
  moveHistory=[{P1,3,1}]
  CheckWin(3,1,Red): count=1 in all 4 directions. No win.
  IsFull=false. switchTurn() -> currentPlayer=P2.

Move 2: P2 -> MakeMove(P2, col=0)
  PlaceDisc(0, Yellow): row=3. grid[3][0]=Yellow.
  CheckWin -> no win. switchTurn -> currentPlayer=P1.

Move 3: P1 -> MakeMove(P1, col=1)
  PlaceDisc(1, Red): row=3 is Red -> row=2 is Empty -> grid[2][1]=Red, returns row=2.
  CheckWin(2,1,Red):
    vertical (1,0): forward=countInDir(2,1,+1,0,Red)=1 (row 3), backward=0. count=2. No win.
  switchTurn -> P2.

Move 4: P2 -> MakeMove(P2, col=2)
  PlaceDisc(2, Yellow): row=3. grid[3][2]=Yellow. No win. switchTurn -> P1.

Move 5: P1 -> MakeMove(P1, col=1)
  PlaceDisc(1, Red): row=1. grid[1][1]=Red.
  CheckWin(1,1,Red):
    vertical: forward=countInDir(1,1,+1,0,Red)=2 (rows 2 and 3), backward=0. count=3. No win.
  switchTurn -> P2.

Move 6: P2 -> MakeMove(P2, col=0)
  PlaceDisc(0, Yellow): row=2. grid[2][0]=Yellow. No win. switchTurn -> P1.

Move 7: P1 -> MakeMove(P1, col=1)
  PlaceDisc(1, Red): row=0. grid[0][1]=Red.
  CheckWin(0,1,Red):
    vertical (1,0): forward=countInDir(0,1,+1,0,Red) -> rows 1,2,3 all Red -> 3
    total = 1 + 3 = 4 >= WinLength(4). WIN!
  state=Won. winner=P1. switchTurn NOT called.

Final state:
  state=Won, winner=P1, currentPlayer=P1 (not advanced after win)
  grid:
    row 0: [. R .]
    row 1: [. R .]
    row 2: [Y R .]
    row 3: [Y R Y]

UNDO MINI-TRACE (after Move 2):
  moveHistory=[{P1,3,1},{P2,3,0}]
  UndoLastMove(): pop {P2,3,0}
    board.ClearCell(3,0) -> grid[3][0]=Empty
    currentPlayer = P2
    state = InProgress, winner = nil
  Result: board has only grid[3][1]=Red. currentPlayer=P2. state=InProgress.
```

This verifies:

- Gravity fills from the bottom: `PlaceDisc` always returns the lowest available row.
- Win detection triggers only when `count >= WinLength`: the first six moves do not falsely trigger a win.
- After a win, turn does not advance: `state=Won` with `currentPlayer=P1`.
- `CheckWin` starts from the exact landing cell and counts in both directions along each axis.
- Undo restores all four pieces of state atomically: grid cell, current player, state, and winner.

> **It is important to verify, but you do not need to write out all the states like this.** Check with your interviewer -- verbally going over some test cases is usually enough. The trace above is for your own confidence, not something you would write in full on a whiteboard.

---

## Extensibility

If time allows, interviewers will sometimes add small twists to test whether your design can evolve cleanly. You typically won't need to fully implement these changes -- just explain how your classes would adapt.

The depth and quantity of extensibility follow-ups correlate with the candidate's target level. Junior candidates often won't get any; mid-level may get one or two; senior candidates may be asked to go into more depth.

### 1. "How would you add an AI opponent?"

The `BotEngine` interface is already defined. `ChooseMove(game *Game) int` receives the full game state and returns a column. The caller (the CLI or server) holds a `BotEngine` reference and calls it when the bot's turn arrives. `Game.MakeMove` is unaffected because the bot's column goes through the same `MakeMove` path as a human's column. Adding a new difficulty level means adding a new struct that satisfies `ChooseMove` -- zero changes to `Game` or `Board`.

### 2. "How would you support Connect Five (five in a row to win)?"

Change the `WinLength` constant from 4 to 5. `CheckWin` already uses `WinLength` throughout its direction scan. Zero other changes are needed. The same algorithm, the same direction vectors, the same `countInDirection` logic -- just a different threshold.

```go
const WinLength = 5   // was 4
```

### 3. "How would you support a configurable board size?"

Pass `rows` and `cols` to `NewBoard`. The current constructor already accepts them (`NewBoard(rows, cols int)`). `NewDefaultBoard()` calls `NewBoard(6, 7)`. All logic inside `Board` already uses `b.rows` and `b.cols` rather than hardcoded values. The `IsFull`, `CanPlace`, gravity scan, and direction-vector bounds checks all use `b.rows` and `b.cols`. No logic changes needed -- just pass different values at construction.

### 4. "How would you add move replay or spectating?"

`moveHistory` already exists on `Game` as a `[]Move`. Add a public accessor:

```go
func (g *Game) MoveHistory() []Move { return g.moveHistory }
```

A replay client reads the history slice and replays each `Move` in order. A spectator client polls `MoveHistory()` to display the sequence without needing access to `Game` internals. No changes to `MakeMove` or `Board`.

### 5. "How would you add a third player?"

Add a `player3 *Player` field and update `switchTurn` to rotate among three players. Add a third `DiscColor` value. `Board.CheckWin` is unchanged: it checks for `WinLength` consecutive discs of a single color, which works for any number of players. `PlaceDisc` is unchanged. Only `switchTurn` and the constructor change.

### 6. "How would you make this thread-safe for networked multiplayer?"

Wrap `Game` with a `sync.RWMutex`. `MakeMove` and `UndoLastMove` take a write lock covering the full validate-mutate cycle. Read-only methods (`State`, `Winner`, `CurrentPlayer`, `ValidMoves`) take a read lock. The `BotEngine` holds a read lock while it calls `board.Copy()` to get a snapshot, then releases the lock before simulating. The bot sends its result through a channel; the caller holds the write lock before calling `MakeMove`. The key invariant: check (`CanPlace`) and write (`grid[row][col] = color`) must be atomic. If the lock were per-cell, two goroutines could both pass `CanPlace` on the same column before either one writes. The game-level write lock prevents this.

---

## What is Expected at Each Level

### Junior

I expect you to identify the three core classes (Game, Board, Player), describe what each one is responsible for, and implement `MakeMove` with the basic validation sequence: game over check, turn check, column placement, win check. If you can derive `board.PlaceDisc` returning the landing row and explain why CheckWin needs that row, you are doing well. I do not expect you to design the `BotEngine` interface or the undo system unprompted, but if you can sketch them when asked that shows strong instincts.

### Mid-level

I expect a cleaner separation between orchestration and grid concerns without needing guidance. You should introduce `GameState` as an enum rather than boolean flags, and explain why. I expect you to propose the `BotEngine` interface on your own, name it as an application of the Strategy Pattern, and explain which OOP principle it demonstrates (Dependency Inversion: `Game` depends on the abstraction, not a concrete type). The win detection should use direction vectors rather than four separate methods, and you should be able to explain why the data-driven approach is more maintainable. The `Move` value object for undo should appear naturally from the undo requirement.

### Senior

Senior candidates should produce a design I would be comfortable reviewing as production code. Beyond the mid-level signals, I expect you to proactively discuss the `Copy()` method on `Board` and explain why the bot simulates against a copy rather than the live board. You should identify the `PlaceDisc` return value as a deliberate design choice and explain the alternative (scanning for the disc after placement). You should notice that `UndoLastMove` must reset four pieces of state atomically and explain what goes wrong if any one of them is missed. If I ask about concurrency, I expect you to place the lock at the game level (not cell level) and explain why the check-then-write sequence must be atomic. I expect you to volunteer the `WinLength` constant as the single change needed for Connect Five, citing it as an example of open/closed design: the algorithm is closed for modification, open for extension through its parameters.

---

## Class Diagram

```mermaid
classDiagram
    class BotEngine {
        <<interface>>
        +ChooseMove(game *Game) int
    }
    class SimpleBotEngine {
        +ChooseMove(game *Game) int
    }
    class SmartBotEngine {
        +ChooseMove(game *Game) int
        -findWinningMove(game *Game, player *Player) int
    }
    class RandomBotEngine {
        +ChooseMove(game *Game) int
    }
    class Board {
        -rows int
        -cols int
        -grid [][]DiscColor
        +NewBoard(rows, cols int) *Board
        +NewDefaultBoard() *Board
        +CanPlace(col int) bool
        +PlaceDisc(col int, color DiscColor) int
        +ClearCell(row, col int) bool
        +IsFull() bool
        +CheckWin(row, col int, color DiscColor) bool
        +ValidMoves() []int
        +Cell(row, col int) DiscColor
        +InBounds(row, col int) bool
        +Copy() *Board
        +String() string
    }
    class Player {
        -name string
        -color DiscColor
        +Name() string
        +Color() DiscColor
    }
    class Move {
        +Player *Player
        +Row int
        +Col int
    }
    class Game {
        -board *Board
        -player1 *Player
        -player2 *Player
        -currentPlayer *Player
        -state GameState
        -winner *Player
        -moveHistory []Move
        +MakeMove(player *Player, col int) error
        +MakeMoveByColumn(col int) error
        +UndoLastMove() error
        +CurrentPlayer() *Player
        +State() GameState
        +Winner() *Player
        +Board() *Board
        +ValidMoves() []int
        +IsOver() bool
        +Opponent(player *Player) *Player
        +MoveCount() int
    }
    class DiscColor {
        <<enumeration>>
        Empty
        Red
        Yellow
        +String() string
        +Symbol() string
    }
    class GameState {
        <<enumeration>>
        InProgress
        Won
        Draw
        +String() string
        +IsOver() bool
    }

    BotEngine <|-- SimpleBotEngine : implements
    BotEngine <|-- SmartBotEngine : implements
    BotEngine <|-- RandomBotEngine : implements
    Game *-- Board : owns
    Game *-- Player : player1, player2
    Game --> Player : currentPlayer, winner
    Game *-- Move : moveHistory
    Move --> Player : Player
    Board --> DiscColor : grid cells
    Player --> DiscColor : color
    Game --> GameState : state
    SmartBotEngine --> Game : reads
```

---

## Complete Implementation

### board.go
```go
package connectfour

import (
	"fmt"
	"strings"
)

const (
	DefaultRows = 6
	DefaultCols = 7
	WinLength   = 4
)

// Board encapsulates the game grid and all placement/win-detection logic.
type Board struct {
	rows int
	cols int
	grid [][]DiscColor
}

func NewBoard(rows, cols int) *Board {
	grid := make([][]DiscColor, rows)
	for i := range grid {
		grid[i] = make([]DiscColor, cols)
	}
	return &Board{rows: rows, cols: cols, grid: grid}
}

func NewDefaultBoard() *Board {
	return NewBoard(DefaultRows, DefaultCols)
}

func (b *Board) Rows() int { return b.rows }
func (b *Board) Cols() int { return b.cols }

func (b *Board) CanPlace(col int) bool {
	if col < 0 || col >= b.cols {
		return false
	}
	return b.grid[0][col] == Empty
}

func (b *Board) PlaceDisc(col int, color DiscColor) int {
	if !b.CanPlace(col) {
		return -1
	}
	for row := b.rows - 1; row >= 0; row-- {
		if b.grid[row][col] == Empty {
			b.grid[row][col] = color
			return row
		}
	}
	return -1
}

func (b *Board) ClearCell(row, col int) bool {
	if !b.InBounds(row, col) {
		return false
	}
	b.grid[row][col] = Empty
	return true
}

func (b *Board) IsFull() bool {
	for col := 0; col < b.cols; col++ {
		if b.CanPlace(col) {
			return false
		}
	}
	return true
}

func (b *Board) CheckWin(row, col int, color DiscColor) bool {
	if !b.InBounds(row, col) {
		return false
	}
	if b.grid[row][col] != color {
		return false
	}
	directions := [][2]int{
		{0, 1},
		{1, 0},
		{1, 1},
		{1, -1},
	}
	for _, dir := range directions {
		count := 1
		count += b.countInDirection(row, col, dir[0], dir[1], color)
		count += b.countInDirection(row, col, -dir[0], -dir[1], color)
		if count >= WinLength {
			return true
		}
	}
	return false
}

func (b *Board) countInDirection(row, col, dRow, dCol int, color DiscColor) int {
	count := 0
	r, c := row+dRow, col+dCol
	for b.InBounds(r, c) && b.grid[r][c] == color {
		count++
		r += dRow
		c += dCol
	}
	return count
}

func (b *Board) Cell(row, col int) DiscColor {
	if !b.InBounds(row, col) {
		return Empty
	}
	return b.grid[row][col]
}

func (b *Board) InBounds(row, col int) bool {
	return row >= 0 && row < b.rows && col >= 0 && col < b.cols
}

func (b *Board) ValidMoves() []int {
	moves := make([]int, 0, b.cols)
	for col := 0; col < b.cols; col++ {
		if b.CanPlace(col) {
			moves = append(moves, col)
		}
	}
	return moves
}

func (b *Board) String() string {
	var sb strings.Builder
	for col := 0; col < b.cols; col++ {
		sb.WriteString(fmt.Sprintf(" %d", col))
	}
	sb.WriteString("\n")
	for row := 0; row < b.rows; row++ {
		for col := 0; col < b.cols; col++ {
			sb.WriteString(" ")
			sb.WriteString(b.grid[row][col].Symbol())
		}
		sb.WriteString("\n")
	}
	return sb.String()
}

func (b *Board) Copy() *Board {
	newBoard := NewBoard(b.rows, b.cols)
	for row := 0; row < b.rows; row++ {
		copy(newBoard.grid[row], b.grid[row])
	}
	return newBoard
}
```

### bot.go
```go
package connectfour

import (
	"math/rand"
)

// BotEngine defines the interface for AI opponents.
type BotEngine interface {
	ChooseMove(game *Game) int
}

// SimpleBotEngine picks the first valid column.
type SimpleBotEngine struct{}

func NewSimpleBotEngine() *SimpleBotEngine { return &SimpleBotEngine{} }

func (b *SimpleBotEngine) ChooseMove(game *Game) int {
	moves := game.ValidMoves()
	if len(moves) == 0 {
		return -1
	}
	return moves[0]
}

// SmartBotEngine uses a simple strategy: win if possible, block opponent,
// prefer center columns, otherwise pick randomly.
type SmartBotEngine struct{}

func NewSmartBotEngine() *SmartBotEngine { return &SmartBotEngine{} }

func (b *SmartBotEngine) ChooseMove(game *Game) int {
	moves := game.ValidMoves()
	if len(moves) == 0 {
		return -1
	}
	currentPlayer := game.CurrentPlayer()
	opponent := game.Opponent(currentPlayer)
	if col := b.findWinningMove(game, currentPlayer); col != -1 {
		return col
	}
	if col := b.findWinningMove(game, opponent); col != -1 {
		return col
	}
	centerCol := game.Board().Cols() / 2
	for _, offset := range []int{0, -1, 1, -2, 2, -3, 3} {
		col := centerCol + offset
		if col >= 0 && col < game.Board().Cols() && game.Board().CanPlace(col) {
			return col
		}
	}
	return moves[rand.Intn(len(moves))]
}

func (b *SmartBotEngine) findWinningMove(game *Game, player *Player) int {
	board := game.Board()
	for _, col := range game.ValidMoves() {
		boardCopy := board.Copy()
		row := boardCopy.PlaceDisc(col, player.Color())
		if row != -1 && boardCopy.CheckWin(row, col, player.Color()) {
			return col
		}
	}
	return -1
}

// RandomBotEngine picks a random valid column.
type RandomBotEngine struct{}

func NewRandomBotEngine() *RandomBotEngine { return &RandomBotEngine{} }

func (b *RandomBotEngine) ChooseMove(game *Game) int {
	moves := game.ValidMoves()
	if len(moves) == 0 {
		return -1
	}
	return moves[rand.Intn(len(moves))]
}
```

### disc_color.go
```go
package connectfour

// DiscColor represents the color of a disc on the board.
type DiscColor int

const (
	Empty  DiscColor = iota
	Red
	Yellow
)

func (d DiscColor) String() string {
	switch d {
	case Red:
		return "Red"
	case Yellow:
		return "Yellow"
	default:
		return "Empty"
	}
}

func (d DiscColor) Symbol() string {
	switch d {
	case Red:
		return "R"
	case Yellow:
		return "Y"
	default:
		return "."
	}
}
```

### game.go
```go
package connectfour

import "errors"

var (
	ErrGameOver      = errors.New("game is already over")
	ErrNotYourTurn   = errors.New("not your turn")
	ErrInvalidMove   = errors.New("invalid move")
	ErrNoMovesToUndo = errors.New("no moves to undo")
)

// Game is the orchestration layer that manages turns, validates moves,
// and tracks game state.
type Game struct {
	board         *Board
	player1       *Player
	player2       *Player
	currentPlayer *Player
	state         GameState
	winner        *Player
	moveHistory   []Move
}

func NewGame(player1, player2 *Player) *Game {
	return &Game{
		board:         NewDefaultBoard(),
		player1:       player1,
		player2:       player2,
		currentPlayer: player1,
		state:         InProgress,
		moveHistory:   make([]Move, 0),
	}
}

func NewGameWithBoard(player1, player2 *Player, board *Board) *Game {
	return &Game{
		board:         board,
		player1:       player1,
		player2:       player2,
		currentPlayer: player1,
		state:         InProgress,
		moveHistory:   make([]Move, 0),
	}
}

func (g *Game) MakeMove(player *Player, col int) error {
	if g.state != InProgress {
		return ErrGameOver
	}
	if player != g.currentPlayer {
		return ErrNotYourTurn
	}
	row := g.board.PlaceDisc(col, player.Color())
	if row == -1 {
		return ErrInvalidMove
	}
	g.moveHistory = append(g.moveHistory, NewMove(player, row, col))
	if g.board.CheckWin(row, col, player.Color()) {
		g.state = Won
		g.winner = player
	} else if g.board.IsFull() {
		g.state = Draw
	} else {
		g.switchTurn()
	}
	return nil
}

func (g *Game) MakeMoveByColumn(col int) error {
	return g.MakeMove(g.currentPlayer, col)
}

func (g *Game) UndoLastMove() error {
	if len(g.moveHistory) == 0 {
		return ErrNoMovesToUndo
	}
	lastMove := g.moveHistory[len(g.moveHistory)-1]
	g.moveHistory = g.moveHistory[:len(g.moveHistory)-1]
	g.board.ClearCell(lastMove.Row, lastMove.Col)
	g.currentPlayer = lastMove.Player
	g.state = InProgress
	g.winner = nil
	return nil
}

func (g *Game) switchTurn() {
	if g.currentPlayer == g.player1 {
		g.currentPlayer = g.player2
	} else {
		g.currentPlayer = g.player1
	}
}

func (g *Game) CurrentPlayer() *Player { return g.currentPlayer }
func (g *Game) State() GameState       { return g.state }
func (g *Game) Winner() *Player        { return g.winner }
func (g *Game) Board() *Board          { return g.board }
func (g *Game) Player1() *Player       { return g.player1 }
func (g *Game) Player2() *Player       { return g.player2 }
func (g *Game) MoveCount() int         { return len(g.moveHistory) }

func (g *Game) LastMove() (Move, bool) {
	if len(g.moveHistory) == 0 {
		return Move{}, false
	}
	return g.moveHistory[len(g.moveHistory)-1], true
}

func (g *Game) IsOver() bool      { return g.state.IsOver() }
func (g *Game) ValidMoves() []int {
	if g.IsOver() {
		return nil
	}
	return g.board.ValidMoves()
}

func (g *Game) Opponent(player *Player) *Player {
	if player == g.player1 {
		return g.player2
	}
	return g.player1
}
```

### game_state.go
```go
package connectfour

// GameState represents the current state of the game.
type GameState int

const (
	InProgress GameState = iota
	Won
	Draw
)

func (g GameState) String() string {
	switch g {
	case InProgress:
		return "In Progress"
	case Won:
		return "Won"
	case Draw:
		return "Draw"
	default:
		return "Unknown"
	}
}

func (g GameState) IsOver() bool {
	return g == Won || g == Draw
}
```

### move.go
```go
package connectfour

// Move records a single move in the game history.
type Move struct {
	Player *Player
	Row    int
	Col    int
}

func NewMove(player *Player, row, col int) Move {
	return Move{Player: player, Row: row, Col: col}
}
```

### player.go
```go
package connectfour

// Player represents a participant in the game.
type Player struct {
	name  string
	color DiscColor
}

func NewPlayer(name string, color DiscColor) *Player {
	return &Player{name: name, color: color}
}

func (p *Player) Name() string    { return p.name }
func (p *Player) Color() DiscColor { return p.color }
```

### cmd/main.go
```go
package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	cf "github.com/rishu/connect_four"
)

func main() {
	fmt.Println("=== Connect Four ===")
	fmt.Println()

	mode := selectGameMode()
	var p1, p2 *cf.Player
	var bot cf.BotEngine

	switch mode {
	case 1:
		p1 = cf.NewPlayer("Player 1", cf.Red)
		p2 = cf.NewPlayer("Player 2", cf.Yellow)
	case 2:
		p1 = cf.NewPlayer("Human", cf.Red)
		p2 = cf.NewPlayer("Bot (Simple)", cf.Yellow)
		bot = cf.NewSimpleBotEngine()
	case 3:
		p1 = cf.NewPlayer("Human", cf.Red)
		p2 = cf.NewPlayer("Bot (Smart)", cf.Yellow)
		bot = cf.NewSmartBotEngine()
	}

	game := cf.NewGame(p1, p2)
	playGame(game, bot)
}

func selectGameMode() int {
	reader := bufio.NewReader(os.Stdin)
	fmt.Println("Select game mode:")
	fmt.Println("1. Human vs Human")
	fmt.Println("2. Human vs Simple Bot")
	fmt.Println("3. Human vs Smart Bot")
	fmt.Print("\nEnter choice (1-3): ")
	for {
		input, _ := reader.ReadString('\n')
		input = strings.TrimSpace(input)
		choice, err := strconv.Atoi(input)
		if err == nil && choice >= 1 && choice <= 3 {
			return choice
		}
		fmt.Print("Invalid choice. Enter 1, 2, or 3: ")
	}
}

func playGame(game *cf.Game, bot cf.BotEngine) {
	reader := bufio.NewReader(os.Stdin)
	for !game.IsOver() {
		printBoard(game.Board())
		current := game.CurrentPlayer()
		fmt.Printf("\n%s's turn (%s)\n", current.Name(), current.Color())
		var col int
		if bot != nil && current == game.Player2() {
			col = bot.ChooseMove(game)
			fmt.Printf("Bot plays column %d\n", col)
		} else {
			col = getHumanMove(reader, game)
		}
		if col == -2 {
			if err := game.UndoLastMove(); err != nil {
				fmt.Printf("Cannot undo: %v\n", err)
			} else {
				fmt.Println("Move undone!")
			}
			continue
		}
		if err := game.MakeMoveByColumn(col); err != nil {
			fmt.Printf("Invalid move: %v\n", err)
		}
	}
	printBoard(game.Board())
	printResult(game)
}

func getHumanMove(reader *bufio.Reader, game *cf.Game) int {
	fmt.Printf("Enter column (0-6) or 'u' to undo: ")
	for {
		input, _ := reader.ReadString('\n')
		input = strings.TrimSpace(strings.ToLower(input))
		if input == "u" || input == "undo" {
			return -2
		}
		col, err := strconv.Atoi(input)
		if err != nil {
			fmt.Print("Invalid input. Enter 0-6 or 'u': ")
			continue
		}
		if col < 0 || col > 6 {
			fmt.Print("Column must be 0-6: ")
			continue
		}
		if !game.Board().CanPlace(col) {
			fmt.Print("Column is full. Choose another: ")
			continue
		}
		return col
	}
}

func printBoard(board *cf.Board) {
	fmt.Println()
	fmt.Println(board.String())
}

func printResult(game *cf.Game) {
	fmt.Println()
	switch game.State() {
	case cf.Won:
		winner := game.Winner()
		fmt.Printf("Game Over! %s (%s) wins!\n", winner.Name(), winner.Color())
	case cf.Draw:
		fmt.Println("Game Over! It's a draw!")
	}
}
```

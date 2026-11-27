# Board Game LLD

## Understanding the Problem

> "Design a two-player board game. Players move on an N×N grid, collect coins, and earn points. Coins regenerate elsewhere after collection."

This prompt is intentionally thin. Your first job is not to design — it is to ask questions that turn this vague statement into a concrete specification you can actually build against. The key design challenge is deciding where movement rules, coin mechanics, and game orchestration belong. Putting everything in one `Game` class is tempting but wrong — it creates a class with no clear reason to change and no clear boundary.

---

## Requirements

### Clarifying Questions

The goal is to surface ambiguity early and get to a concrete spec. This mirrors the same process we use when clarifying requirements on a real project.

A reliable way to structure your questions is to cover four areas: what the core actions are, how errors should be handled, what the boundaries of the system are, and whether we need to plan for future extensions.

Here's how a conversation between you and the interviewer might go:

> **You:** "How do players input their move? Do they specify a direction, or a destination cell?"
> **Interviewer:** "A direction. Up, Down, Left, Right."

Good. You've confirmed the main action. Now think about how the game ends.

> **You:** "Is there a win condition, like first to reach a score threshold? Or is the game open-ended?"
> **Interviewer:** "No win condition for now. Keep it out of scope."

Now think about what happens when things go wrong.

> **You:** "What should happen if a player tries to move outside the board, or onto an obstacle?"
> **Interviewer:** "Reject the move. Return an error. Do not update any state."

> **You:** "And if a player tries to move out of turn?"
> **Interviewer:** "Same thing. Reject it clearly."

Now you're covering error handling. Next, figure out the scope.

> **You:** "Is this designed for one game at a time, or do we need to handle multiple concurrent games?"
> **Interviewer:** "Just one game. Keep it simple."

> **You:** "And is this backend logic only, or do we need UI support as well?"
> **Interviewer:** "Backend only. Someone else will handle rendering."

Finally, check if there are any future features to plan for.

> **You:** "When a coin is collected, where does it respawn? Should the algorithm be configurable?"
> **Interviewer:** "Yes — somewhere valid on the board. The exact algorithm should be configurable."

> **You:** "Do we need diagonal movement, or four directions only?"
> **Interviewer:** "Four directions only."

> **You:** "Move history or undo?"
> **Interviewer:** "No. Don't overcomplicate it."

Perfect. You've now clarified scope and ruled out unnecessary complexity.

### Final Requirements

After that back-and-forth, you can write down the final requirements on the whiteboard.

```
FINAL REQUIREMENTS

Requirements:
1. Create an N×N board (N is at least 2). Fixed-size, defined before the game starts.
2. Mark certain cells as obstacles before play begins.
3. P1 starts at (0,0). P2 starts at (N-1, N-1).
4. Players take turns moving in one of four directions: Up, Down, Left, Right.
5. Invalid moves are rejected without changing any state:
   - Moving outside the board
   - Moving onto an obstacle
   - Moving out of turn
6. A player who moves onto a coin cell collects it immediately:
   - Their score increments by 1.
   - The coin respawns at another valid cell using a configurable algorithm.
7. Failed moves do not advance the turn. The same player retries.

Out of scope:
- UI or rendering
- Win conditions or score thresholds
- Diagonal movement
- Concurrent games
- AI opponents
- Move history or undo
```

---

## Core Entities and Relationships

With a clear set of requirements in hand, the next step is figuring out what objects we need and how they interact.

Start by asking yourself: what are the main "things" in this problem? Look for nouns in your requirements and think about what responsibilities each one should have.

In this game, a few things jump out immediately: the board where players move, the players themselves, and the game that orchestrates turns.

> **A common mistake is putting everything in one giant `Game` class or splitting things unnecessarily.** Good design means each class has a single, clear job. The `Board` manages grid state and cell rules. The `Game` orchestrates turns and game lifecycle. Players are just data — names and where they are. The service layer owns the rules that connect them.

For this problem, here's what makes sense:

| Entity | Responsibility |
|---|---|
| **Game** | The orchestrator. Tracks whose turn it is, manages game lifecycle (in progress / finished), and enforces turn-based rules. When a player makes a move, `Game` validates it's their turn, delegates to `GameService`, and advances the turn counter. |
| **Board** | The N×N grid where players move. Owns all cell-level state: which cells have obstacles, which have coins, and which are empty. Knows how to place and remove coins. Doesn't care whose turn it is or who's winning. |
| **Player** | Represents one participant. Simple data holder: an ID, a position on the board, and a score. No game logic lives here. |
| **MovementService** | Owns movement rules. Validates direction, checks boundaries and obstacles, and moves the player if the move is legal. If movement rules change, only this class changes. |
| **CoinService** | Owns the full coin lifecycle: detect a coin at the player's position, collect it, update the score, and trigger respawn. Depends on `CoinSpawnStrategy` through an interface — not a concrete type. |
| **CoinSpawnStrategy** | An interface with one method: given the current board, return a valid position for the next coin. The concrete algorithm is injected at construction time. |
| **GameService** | The orchestration layer for one complete player action. Sequences "move then collect" as a single atomic unit. Without this, `Game.PlayTurn` would need to know about both movement and coin mechanics. |
| **BoardGenerator** | Builds the board layout at startup by placing obstacles and coins. Discarded after setup. Its lifecycle doesn't match the game's lifetime — a signal it belongs in its own class. |

**Relationships:**

```
Game           ──► Board
               ──► []Player
               ──► GameService

GameService    ──► MovementService
               ──► CoinService

CoinService    ──► Board
               ──► CoinSpawnStrategy (interface)

MovementService ──► Board

BoardGenerator ──► Board
```

The important observation: `CoinService` depends on `CoinSpawnStrategy` through an **interface**, not a concrete type. That is the core extensibility point in the design.

---

## Class Design

Now that we've identified the entities, the next step is defining their interfaces — what data each class holds and what methods it exposes to the outside world.

I recommend starting with a top-down approach. Begin by designing `Game` first since it's the orchestrator and primary entry point. Once we've defined `Game`'s interface, work your way down to `Board`, `Player`, and the service layer. This keeps us focused on the public API instead of getting lost in implementation details.

For each entity, we'll derive both the state and the behavior (methods) directly from the final set of requirements.

### Game

`Game` is the orchestration layer. External code should interact with the game only through this class: creating a new game, asking whose turn it is, making a move, and checking whether the game is over.

You can derive almost everything about `Game` directly from the final set of requirements. During the interview, revisit the requirements and ask: "What does the Game need to remember to enforce this?" This is how you derive the state of the `Game` class.

| Requirement | What `Game` must track |
|---|---|
| "Two players take turns" | The two players, whose turn it is |
| "The game ends when finished" | Whether the game is in progress or finished |
| "Failed moves do not advance the turn" | The current turn index |

Let's first weigh some options for the game's status field.

---

**Bad Solution: Boolean Flags for Game Status**

```go
// BAD: two booleans to represent state
isOver    bool
hasWinner bool
```

This is fragile. `isOver == true` and `hasWinner == false` means draw. But what happens when you add "Paused"? You need a third boolean — `isPaused bool` — and now valid states multiply. `isPaused && isOver` is undefined. You're managing an implicit state machine with no compiler enforcement.

**Great Solution: GameStatus Enum**

```go
type GameStatus int

const (
    InProgress GameStatus = iota
    Finished
)
```

A typed enum makes every valid state explicit. Adding "Draw" or "Paused" is one new constant. The compiler rejects any comparison that doesn't account for all states. This leaves us with a simple, unambiguous status field.

---

Next, look at the actions the outside world needs to perform. Every method on `Game` should correspond to a concrete need in the requirements.

| Need from requirements | Method on `Game` |
|---|---|
| "Players take turns making moves" | `PlayTurn(direction Direction) error` — the core action |
| "Reject moves out of turn" | `CurrentPlayer() *Player` — caller needs to know whose turn it is |
| "The game ends when..." | `Status GameStatus` — caller needs to check if the game is over |

> While designing, we may discover methods we need that aren't explicitly in the requirements. For example, `PrintScores()` for display. That's normal. Feel free to add it. This iterative refinement is expected and shows good design thinking.

Adding the methods to the `Game` class:

```
GAME

class Game:
    + Board:        *Board          // public: callers and tests read the grid
    + Players:      []*Player       // public: callers read positions and scores
    - service:      *GameService    // private: use PlayTurn, not service directly
    - currentTurn:  int             // private: exposed via CurrentPlayer()
    + Status:       GameStatus      // public: callers check InProgress vs Finished

    + NewGame(board, service) (*Game, error)
    + PlayTurn(direction) error
    + CurrentPlayer() *Player
    + PrintScores()
```

`PlayTurn` is the only method that mutates game state. Everything else is read-only. `CurrentPlayer` lets UI layers show "Player X's turn" without duplicating turn logic. `Status` lets callers check the outcome without digging into internals.

Notice that `service` and `currentTurn` are **private** (lowercase in Go). `service` is private because callers have no business calling `service.MovePlayer` directly — they call `PlayTurn`, which enforces turn order. `currentTurn` is private to prevent external mutation; it's exposed safely through `CurrentPlayer()`. `Board` and `Players` are public because callers — `main`, tests, display layers — need read access to the grid and player state without requiring getters for every field.

### Board

`Board` owns the grid. It knows where obstacles are, which cells have coins, whether a position is in bounds, and what cells are free for respawn. It doesn't care about whose turn it is or who's winning.

Derive its state straight from the requirements:

| Requirement | What `Board` must track |
|---|---|
| "N×N board" | Fixed dimensions: `Size int` |
| "Mark certain cells as obstacles" | The current occupancy of each cell (the grid) |
| "A player who moves onto a coin cell collects it" | Whether each cell has a coin |
| "Coin respawns at another valid cell" | Enough information to find all free cells |

That leads to something like:

```
BOARD STATE

class Board:
    + Size:  int
    - cells: [][]Cell      // null if empty; otherwise the cell's state
    - mu:    sync.RWMutex  // private: implementation detail
```

We store `Cell` structs in the grid rather than `Player` references to keep the board separately testable. You could store player references instead if you prefer — both work as long as you're consistent. But from a testability perspective, `Cell` is a simpler type and doesn't require you to mock a `Player` object.

From the outside, `Board` needs to support a small set of actions:

| Need from requirements | Method on `Board` |
|---|---|
| "Check position validity" | `IsValid(pos Position) bool` |
| "Mark certain cells as obstacles" | `SetObstacle(pos Position) error` |
| "Moving onto an obstacle is invalid" | `IsObstacle(pos Position) bool` |
| "A player who moves onto a coin cell" | `HasCoin(pos Position) bool` |
| "The coin respawns at another valid cell" | `PlaceCoin(pos Position) error`, `RemoveCoin(pos Position)`, `AvailableCells() []Position` |

That gives you this interface:

```
BOARD

class Board:
    + Size:  int
    - cells: [][]Cell
    - mu:    sync.RWMutex

    + NewBoard(size) (*Board, error)
    + IsValid(pos) bool
    + IsObstacle(pos) bool
    + HasCoin(pos) bool
    + SetObstacle(pos) error
    + PlaceCoin(pos) error
    + RemoveCoin(pos)
    + AvailableCells() []Position
```

> **`Board.cells` is private.** This is the key encapsulation decision. No other class can reach into the grid and flip a cell directly. All reads and writes go through `Board` methods, which also hold the mutex. This means the internal grid representation can change — say, from `[][]Cell` to a flat `[]Cell` for performance — without breaking any caller. If `cells` were public, every caller would have to change with it.

`Board` encapsulates all grid math and cell state. `Game` doesn't know how to find a free cell — it just asks `Board` and updates its own state accordingly.

### Player

`Player` represents one participant in the game. From the requirements, the system only needs two things: a way to distinguish players, and their current position and score.

| Requirement | What `Player` must track |
|---|---|
| "Two players take turns..." | A name or ID so the `Game` can compare players |
| "Players earn points" | The score associated with that player |
| "Players move on the grid" | The current position |

This leads to a minimal struct:

```
PLAYER

class Player:
    + ID:       string
    + Position: Position   // {Row, Col}
    + Score:    int
    // No methods. Services operate on Player directly.
```

`Player` stays deliberately simple. All game flow, move validation, and win logic belong elsewhere. A common mistake is adding `Move()` or `CollectCoin()` to `Player`. The moment you do that, `Player` needs to know about the board, obstacle rules, and coin mechanics — it becomes tangled with the whole system. Every time any rule changes, `Player` might need to change too. Keeping `Player` as a passive data holder avoids this. Services operate **on** `Player` — they read its position, write its position, increment its score. `Player` is the subject, not the actor.

### MovementService

`MovementService` owns all movement rules. When you later want to add diagonal movement, a push mechanic, or a cooldown between moves, you change this file and nothing else.

```
MOVEMENTSERVICE

class MovementService:
    + Board: *Board

    + NewMovementService(board) *MovementService
    + Move(player, direction) error
```

`Move` returns a plain `error`, not `(bool, error)`. `MovementService` has only one failure mode: the move did not happen. The player is exactly where they started. A plain error expresses this cleanly. The `bool` lives in `GameService.MovePlayer` — it is built from whether `Move` errored.

### CoinService

`CoinService` owns the full coin lifecycle: detect a coin at the player's position, collect it, update the score, and trigger respawn. It depends on `CoinSpawnStrategy` through an interface, not a concrete type.

| Requirement | What `CoinService` must track |
|---|---|
| "Landing on a coin: collect it → score++ → coin respawns" | A reference to the board (to read and mutate cells) |
| "The respawn algorithm is configurable" | A reference to the pluggable spawn algorithm |

---

**Bad Solution: If-Else Chain for Spawn Algorithm**

```go
// BAD: adding a new strategy requires modifying CoinService
if mode == "random" {
    pos = randomSpawn(board)
} else if mode == "center" {
    pos = centerSpawn(board)
}
```

Every new spawn algorithm requires editing `CoinService`. `CoinService` is not closed for modification.

**Great Solution: CoinSpawnStrategy Interface**

```go
type CoinSpawnStrategy interface {
    Spawn(board *Board) (Position, error)
}
```

With an interface, you create a new struct that satisfies `Spawn(board) (Position, error)` and pass it to `NewCoinService`. `CoinService` never changes. This is the **Open/Closed Principle**: open for extension via new strategies, closed for modification.

---

```
COINSERVICE

class CoinService:
    + Board:   *Board
    + Spawner: CoinSpawnStrategy   // interface — not RandomCoinSpawnStrategy

    + NewCoinService(board, spawner) *CoinService
    + Collect(player) error
```

`Spawner` is typed as the **interface**, not the concrete `RandomCoinSpawnStrategy`. This is the Dependency Inversion Principle. `CoinService` depends on the abstraction — it only requires that it gets a valid `Position` back. The concrete implementation is injected at construction time.

### CoinSpawnStrategy (Strategy Pattern)

`CoinSpawnStrategy` is an interface with a single method: given the current board state, return a valid position for the next coin.

```go
type CoinSpawnStrategy interface {
    Spawn(board *Board) (Position, error)
}
```

**Provided implementations:**

| Struct | Behavior |
|---|---|
| `RandomCoinSpawnStrategy` | Collects all free cells via `AvailableCells()`, picks one at random |
| *(future)* `NearCenterStrategy` | Picks the free cell closest to the board center |
| *(future)* `FarthestFromPlayerStrategy` | Picks the cell farthest from the collecting player |

Each future implementation is a new file with a new struct. `CoinService` is not modified.

### GameService

`GameService` is the orchestration layer for a single player action. It sequences two operations: move the player, then check for a coin. If the move fails, it short-circuits without touching coins.

**Why not call `MovementService` and `CoinService` directly from `Game`?**

Without `GameService`, `Game.PlayTurn` would call both `movement.Move` and `coins.Collect` directly. That means `Game` has three independent reasons to change:

1. Turn order logic changes (add more players, add pass-turn rules)
2. Movement rules change (affecting when and how to call `Move`)
3. Coin rules change (affecting when and how to call `Collect`)

`GameService` extracts the sequencing — "move then collect" — as a single, coherent unit of work. `Game` calls `MovePlayer` and interprets the boolean result. It never knows that movement and coin collection are two separate steps.

```
GAMESERVICE

class GameService:
    + Movement: *MovementService
    + Coins:    *CoinService

    + NewGameService(movement, coins) *GameService
    + MovePlayer(player, direction) (moved bool, error)
```

**Why `MovePlayer` returns `(bool, error)` — two distinct failure modes:**

| Return value | Meaning | What `Game` does |
|---|---|---|
| `(false, err)` | Movement failed. Player did not move. | Do NOT advance turn. Same player retries. |
| `(true, nil)` | Move succeeded. No coin, or coin collected with successful respawn. | Advance turn. |
| `(true, err)` | Move succeeded, but coin respawn failed as a side effect. Player physically moved. | Advance turn. Surface error to caller. |

Without the `bool`, `Game` cannot distinguish "player didn't move" from "player moved but respawn failed." A single error value cannot carry both pieces of information at once.

### BoardGenerator

`BoardGenerator` is used once at startup. It places obstacles and coins onto the board according to the initial configuration. After setup, it is discarded.

```
BOARDGENERATOR

class BoardGenerator:
    + Board: *Board

    + NewBoardGenerator(board) *BoardGenerator
    + Generate(obstacles []Position, coins []Position) error
```

Its lifetime does not match the game's lifetime. That mismatch is a signal it belongs in its own class. If you later want to load board layouts from a JSON file or generate them randomly, only `BoardGenerator` changes — `Game`, `Board`, and every service stays the same.

### Final Class Design

With clear class boundaries established, here's how the pieces work together: `Game` orchestrates the entire flow by validating whose turn it is, delegating to `GameService` for the actual move-and-collect sequence, and switching turns. `GameService` sequences "move then collect" as one atomic action. `Board` owns all the grid state and handles cell-level rules. `Player` holds identifying information with no behavior. `CoinService` and `MovementService` own their respective rule sets and consult `Board` as needed.

```
FINAL CLASS DESIGN

class Game:
    + Board:        *Board          // public: callers and tests read the grid
    + Players:      []*Player       // public: callers read positions and scores
    - service:      *GameService    // private: use PlayTurn, not service directly
    - currentTurn:  int             // private: exposed via CurrentPlayer()
    + Status:       GameStatus      // InProgress, Finished

    + NewGame(board, service) (*Game, error)
    + PlayTurn(direction) error
    + CurrentPlayer() *Player
    + PrintScores()

class Board:
    + Size:  int
    - cells: [][]Cell
    - mu:    sync.RWMutex

    + NewBoard(size) (*Board, error)
    + IsValid(pos) bool
    + IsObstacle(pos) bool
    + HasCoin(pos) bool
    + SetObstacle(pos) error
    + PlaceCoin(pos) error
    + RemoveCoin(pos)
    + AvailableCells() []Position

class Player:
    + ID:       string
    + Position: Position
    + Score:    int

class MovementService:
    + Board: *Board

    + NewMovementService(board) *MovementService
    + Move(player, direction) error

class CoinService:
    + Board:   *Board
    + Spawner: CoinSpawnStrategy

    + NewCoinService(board, spawner) *CoinService
    + Collect(player) error

interface CoinSpawnStrategy:
    + Spawn(board) (Position, error)

class GameService:
    + Movement: *MovementService
    + Coins:    *CoinService

    + NewGameService(movement, coins) *GameService
    + MovePlayer(player, direction) (moved bool, error)

enum GameStatus:
    InProgress
    Finished

type Position struct:
    Row int
    Col int
```

The design keeps validation and orchestration in `Game`, sequencing in `GameService`, physical board rules in `Board`, movement rules in `MovementService`, and coin rules in `CoinService`. `Player` remains a pure data holder.

---

## Implementation

With the core classes defined, the next step is walking through how each method actually behaves. For each method, follow a consistent pattern:

1. **Define the core logic** — the happy path that fulfills the requirement.
2. **Consider edge cases** — what can go wrong? Invalid inputs, illegal states, boundary conditions.

This structure is natural because you first understand what the method should do, then think about what could break it. Interviewers notice when you systematically identify edge cases — it signals you think about production code, not just the happy path.

The most interesting methods to implement are `PlayTurn`, `Move`, and `Collect`, since they encapsulate the game's core flow.

### Game

For `Game`, the core method is `PlayTurn`. It encapsulates the entire game flow from the caller's perspective.

**Core logic:**
1. Reject the move if the game is already finished.
2. Get the current player via `CurrentPlayer()`.
3. Delegate to `service.MovePlayer(player, direction)`.
4. If `moved == true`, advance the turn counter.
5. Return any error from `MovePlayer`.

**Edge cases** (reject before touching state):
- Game is already finished (status is `Finished`) — return error immediately.
- Wrong player's turn — the caller is responsible for passing the current player; `Game` enforces it internally.
- Movement fails (out of bounds or obstacle) — `MovePlayer` returns `(false, err)`. Turn does not advance. Same player retries.
- Move succeeds but coin respawn fails — `MovePlayer` returns `(true, err)`. Turn **does** advance because the player physically moved.

```
PLAYTURN

PlayTurn(direction):
    if status != InProgress:
        return error("game is already finished")

    player = players[currentTurn]
    moved, err = service.MovePlayer(player, direction)

    if moved:
        currentTurn = (currentTurn + 1) % len(players)

    return err
```

Notice that we don't validate the destination position inside `Game`. That's `Board`'s responsibility. We let `MovePlayer` handle all board-related validation and return `(false, err)` if the move failed. This keeps concerns properly separated: `Game` handles turn rules (is the game running? whose turn is it?), `Board` handles grid rules (is the position valid? is there an obstacle?).

We'll want to talk through each decision and weigh your choice against alternatives:

- Have `PlayTurn` throw an exception instead of returning an error on invalid moves. This can be fine in some languages, but in Go, a simple error return keeps things clearer and forces callers to handle failure explicitly. If unsure, ask your interviewer.
- Have `PlayTurn` take both `player` and `direction` as arguments (instead of just `direction`). This makes the caller responsible for passing the right player, which could be useful in a networked setting where moves arrive tagged with a player ID. The downside: `Game` would need to validate that the player matches `currentTurn`, duplicating logic the caller shouldn't need to know. For a local two-player game, the implicit current player is simpler and correct.

### MovementService

For `MovementService`, the most interesting method is `Move`. It shows how direction transforms into a grid position and how cell validation is properly delegated to `Board`.

**Core logic:**
1. Get the row and column deltas from `direction.Delta()`.
2. Compute the target position.
3. If out of bounds, return error without touching state.
4. If the target cell is an obstacle, return error without touching state.
5. Update `player.Position`.

**Edge cases:**
- Position is outside the grid — `IsValid` returns false, return error.
- Position is an obstacle — `IsObstacle` returns true, return error.

```
MOVE

Move(player, direction):
    dr, dc = direction.Delta()   // Up=(-1,0)  Down=(1,0)  Left=(0,-1)  Right=(0,1)
    next = Position{ Row: player.Row + dr, Col: player.Col + dc }

    if not board.IsValid(next):
        return error("move is outside the board")

    if board.IsObstacle(next):
        return error("cannot move onto an obstacle")

    player.Position = next
    return nil
```

> **We keep all validation inside `Move` rather than having `Game` call `board.IsValid()` first.** This way, `Board` owns all grid-related validation in one place, and `Game` simply checks if `MovePlayer` returned an error. This is cleaner separation of concerns: `Game` handles game rules (turns, state), `Board` handles grid rules (bounds, placement).

### CoinService

For `CoinService`, the most interesting method is `Collect`. It shows the coin lifecycle and reveals a subtle ordering constraint.

**Core logic:**
1. Check if the player's current cell has a coin. If not, return nil (no-op).
2. Ask the spawner for a new position **before** touching the board.
3. Remove the coin from the current cell.
4. Increment the player's score.
5. Place the coin at the new position.

**Edge cases:**
- No coin at the current position — return nil silently.
- Board is completely full (no free cells for respawn) — `Spawn` returns an error **before** the coin is removed or the score is changed. Collection is skipped. Coin count stays stable.

```
COLLECT

Collect(player):
    pos = player.Position

    if not board.HasCoin(pos):
        return nil

    // Find a spawn position BEFORE removing the coin.
    // If no free cell exists, skip collection to keep the coin count stable.
    newPos, err = spawner.Spawn(board)
    if err != nil:
        return err

    board.RemoveCoin(pos)
    player.Score++
    return board.PlaceCoin(newPos)
```

> **The order matters: Spawn → Remove → Increment → Place.** If you remove the coin first and then `Spawn` fails, you've permanently lost a coin from the board. By checking `Spawn` first, the board stays in a consistent state on failure. The player doesn't collect anything, the coin count stays stable, and the error surfaces to the caller.

A common alternative: have `Collect` call `board.AvailableCells()` directly instead of delegating to a strategy. This works, but it hardcodes the "random free cell" logic into `CoinService`. You'd need to modify `CoinService` every time you want a different respawn behavior. The strategy interface keeps `CoinService` closed for modification.

### GameService

For `GameService`, `MovePlayer` is straightforward — it sequences two operations and uses the return values to encode two distinct failure modes.

**Core logic:**
1. Attempt `movement.Move(player, direction)`. If this returns an error, the player did not move — return `(false, err)` immediately without touching coins.
2. Attempt `coins.Collect(player)`. The player has already moved, so return `(true, coinErr)` whether or not coin collection succeeded.

```
MOVEPLAYER

MovePlayer(player, direction):
    if err = movement.Move(player, direction); err != nil:
        return false, err       // player did not move — same turn

    return true, coins.Collect(player)   // player moved — advance turn regardless
```

The two-value return is what lets `Game` make the right decision. Without the `bool`, `Game` would need to compare `player.Position` before and after the call to infer whether the player moved — fragile and error-prone.

---

## Verification

Let's trace through a quick game to verify the state transitions and move rejection work correctly. We start with a partially filled board to keep this concise.

```
GAME TRACE

Initial state:
  Board: 5×5. Obstacles: (1,1), (2,2). Coins: (0,1), (3,3).
  P1 at (0,0), Score=0
  P2 at (4,4), Score=0
  currentTurn = 0 (P1 goes first)
```

**Move 1: P1 → Right**
```
  next = (0,1). IsValid=true. IsObstacle=false.
  P1.Position = (0,1).
  HasCoin(0,1) = true.
    Spawn → picks a free cell, say (2,0).
    RemoveCoin(0,1). P1.Score = 1. PlaceCoin(2,0).
  MovePlayer returns (true, nil). currentTurn = 1 (P2).
```

**Move 2: P2 → Up**
```
  next = (3,4). IsValid=true. IsObstacle=false. No coin.
  P2.Position = (3,4).
  MovePlayer returns (true, nil). currentTurn = 0 (P1).
```

**Move 3: P1 → Down (from (0,1))**
```
  next = (1,1). IsObstacle=true.
  MovementService returns error. MovePlayer returns (false, err).
  Turn does NOT advance. currentTurn stays 0 (P1 retries).
```

**Move 4: P1 retries → Right (from (0,1))**
```
  next = (0,2). IsValid=true. IsObstacle=false. No coin.
  P1.Position = (0,2).
  MovePlayer returns (true, nil). currentTurn = 1 (P2).
```

**Move 5: P2 → Left (from (3,4))**
```
  next = (3,3). IsValid=true. IsObstacle=false.
  HasCoin(3,3) = true.
    Spawn → picks a free cell, say (1,0).
    RemoveCoin(3,3). P2.Score = 1. PlaceCoin(1,0).
  MovePlayer returns (true, nil). currentTurn = 0 (P1).

Final state:
  P1 at (0,2), Score=1
  P2 at (3,3), Score=1
```

This verifies player movement, coin collection, state transitions, and move rejection. Specifically:

- Failed move on Turn 3 didn't advance the turn — P1 retried on Turn 4. ✓
- Coin was removed then replaced — count stayed at 2 throughout. ✓
- Turn order alternated correctly around the retry. ✓
- Spawn happened before removal — board state stayed consistent. ✓

> **It's important to verify, but you don't need to write out all the states like this.** Check with your interviewer, but just verbally going over some test cases is usually enough. The goal is to catch logical errors before your interviewer finds them.

---

## Extensibility

If time allows, interviewers will sometimes add small twists to test whether your design can evolve cleanly. You typically won't need to fully implement these changes — just explain how your classes would adapt.

The depth and quantity of extensibility follow-ups correlate with the candidate's target level. Junior candidates often won't get any; mid-level may get one or two; senior candidates may be asked to go into more depth.

### 1. "How would you add a win condition (first to 5 coins wins)?"

Add a `targetScore int` field to `Game`. After `service.MovePlayer` succeeds in `PlayTurn`, check if `player.Score >= targetScore`. If true, set `Status = Finished` and store the winner's ID in a `winner *Player` field. Add a `Winner() *Player` method. No other class changes — the win condition is `Game`'s concern because `Game` owns game lifecycle.

### 2. "How would you add diagonal movement?"

Add four new `Direction` constants: `UpLeft`, `UpRight`, `DownLeft`, `DownRight`. Update `Direction.Delta()` to return the correct offsets (for example, `UpLeft` returns `(-1, -1)`). `MovementService.Move` does not change. No other class changes. This is exactly why `Direction.Delta()` exists — it's the single lookup point for direction-to-offset conversion.

### 3. "How would you add a new coin spawn algorithm?"

Create a new struct that satisfies `CoinSpawnStrategy`:

```go
type NearCenterStrategy struct{}

func (s *NearCenterStrategy) Spawn(board *Board) (Position, error) {
    // find the free cell closest to the board center
}
```

Pass it to `NewCoinService`. `CoinService` does not change. This is the Open/Closed Principle in action: the system is open for extension (new algorithms) and closed for modification (existing code unchanged).

### 4. "How would you prevent two players from occupying the same cell?"

Add a check in `MovementService.Move`: after computing `next`, compare it against all other players' positions. This requires passing the slice of players into `Move`, or having `Board` expose an `IsOccupied(pos Position) bool` method and tracking player positions on the grid. Either approach localizes the change to `MovementService` — `Game` and `CoinService` don't need to know about occupancy rules.

### 5. "How would you support concurrent play (multiple simultaneous games)?"

Each `Game` instance is fully independent. There is no shared global state. `Board` already uses `sync.RWMutex` on every read and write, so concurrent access within a single board is safe. To support multiple games, simply create multiple `Game` instances and run each in its own goroutine. The architecture doesn't change.

### 6. "How would you add move history or undo?"

Move history belongs in `Game` because `Game` controls all state transitions. After each successful `service.MovePlayer` call, push a record of the move onto a stack:

```
type MoveRecord struct {
    player        *Player
    direction     Direction
    oldPosition   Position
    oldScore      int
    coinCollected bool
    oldCoinPos    Position  // where coin was before collection
}
```

Undo pops the last record and restores the state: set the player's position and score back to the saved values. If a coin was collected, remove the respawned coin and put the original one back. The service layer doesn't need any new logic — `Board` already has `PlaceCoin` and `RemoveCoin`.

---

## What is Expected at Each Level

### Junior

At the junior level, I'm checking whether you can decompose the problem into logical pieces and implement a working game. You should identify that you need something to represent the board, something to represent players, and something to orchestrate turns. The exact class names don't matter as much as having sensible responsibilities assigned to each. Your movement logic should work — find the target cell, check if it's valid, move the player. Win checking is not required (it's out of scope), but handling invalid moves is. Edge cases like a full board (no respawn cell) can be mentioned even if not fully implemented. If you can play a complete game from start to finish and your code correctly handles invalid moves, you're doing well.

### Mid-level

For mid-level candidates, I expect a cleaner separation of concerns without needing guidance. `Board` should own its grid. `MovementService` should own movement rules. `CoinService` should own coin logic. `Game` manages turn order. You should be able to explain why each service has its responsibility without being prompted — "If I put movement logic in Game, then Game would have two independent reasons to change." Using `CoinSpawnStrategy` as an interface is a strong positive signal. You should handle at least the main edge cases — invalid move, coin collection, failed respawn — and be able to discuss one or two extensibility scenarios like a win condition or diagonal movement. A `bool` + `error` return from `MovePlayer` with a clear explanation of why each failure mode needs its own signal is what I'm looking for.

### Senior

Senior candidates should produce a design I'd be comfortable reviewing as production code. The class boundaries should be obvious and well-justified. You should proactively point out design decisions: why `Player` is just data, why `GameStatus` is an enum rather than boolean flags, why `cells` is unexported, why failed moves do not advance the turn and what the trade-off is. Your `Collect` implementation should handle the spawn-before-remove ordering and explain why getting it wrong would corrupt the board. I expect you to catch your own edge cases during the trace. For extensibility, you should be able to extend the design cleanly for concurrent play, win conditions, diagonal movement, and undo without redesigning any existing class. Strong senior candidates often finish early and can discuss how the design would change for a networked multiplayer version.

---

## Class Diagram

```mermaid
classDiagram
    class Position {
        +Row int
        +Col int
    }

    class Cell {
        +IsObstacle bool
        +HasCoin bool
    }

    class Direction {
        <<enum>>
        +Up
        +Down
        +Left
        +Right
        +Delta() (int, int)
    }

    class Player {
        +ID string
        +Position Position
        +Score int
    }

    class Board {
        +Size int
        -cells [][]Cell
        -mu sync.RWMutex
        +IsValid(p Position) bool
        +IsObstacle(p Position) bool
        +HasCoin(p Position) bool
        +SetObstacle(p Position) error
        +PlaceCoin(p Position) error
        +RemoveCoin(p Position)
        +AvailableCells() []Position
    }

    class GameStatus {
        <<enum>>
        +InProgress
        +Finished
    }

    class Game {
        +Board *Board
        +Players []*Player
        -service *GameService
        -currentTurn int
        +Status GameStatus
        +CurrentPlayer() *Player
        +PlayTurn(direction Direction) error
        +PrintScores()
    }

    class CoinSpawnStrategy {
        <<interface>>
        +Spawn(board *Board) (Position, error)
    }

    class RandomCoinSpawnStrategy {
        -rng *rand.Rand
        +Spawn(board *Board) (Position, error)
    }

    class CoinService {
        +Board *Board
        +Spawner CoinSpawnStrategy
        +Collect(player *Player) error
    }

    class MovementService {
        +Board *Board
        +Move(player *Player, direction Direction) error
    }

    class GameService {
        +Movement *MovementService
        +Coins *CoinService
        +MovePlayer(player *Player, direction Direction) (bool, error)
    }

    class BoardGenerator {
        +Board *Board
        +Generate(obstacles []Position, coins []Position) error
    }

    Board --> Cell : contains
    Board --> Position : uses
    Player --> Position : has
    Game --> Board : has
    Game --> Player : manages
    Game --> GameService : uses
    GameService --> MovementService : has
    GameService --> CoinService : has
    MovementService --> Board : uses
    CoinService --> Board : uses
    CoinService --> CoinSpawnStrategy : depends on
    RandomCoinSpawnStrategy ..|> CoinSpawnStrategy : implements
    BoardGenerator --> Board : uses
```

---

## Complete Implementation

### board_generator.go
```go
// BoardGenerator is used once at startup to place obstacles and coins.
// Separating construction from gameplay means you can change how boards are set up
// (read from a file, generate randomly, load from a template) without touching
// any class that runs during gameplay.
package main

// BoardGenerator places the initial obstacles and coins on a board.
// It is used once at startup; separating it from Board keeps board.go focused on
// per-turn operations (read, write cells) rather than setup.
type BoardGenerator struct {
	Board *Board
}

// NewBoardGenerator wraps board so callers can call Generate without accessing
// Board's unexported cell slice directly.
func NewBoardGenerator(board *Board) *BoardGenerator {
	return &BoardGenerator{Board: board}
}

// Generate places each obstacle and coin on the board in order, returning the first
// error encountered (e.g. position out of bounds, or coin on an obstacle cell).
func (g *BoardGenerator) Generate(obstacles []Position, coins []Position) error {
	for _, p := range obstacles {
		if err := g.Board.SetObstacle(p); err != nil {
			return err
		}
	}

	for _, p := range coins {
		if err := g.Board.PlaceCoin(p); err != nil {
			return err
		}
	}

	return nil
}
```

### board.go
```go
// Board owns the grid. All cell-level rules (boundaries, obstacles, coins) live here.
// No other class reads or writes cells directly -- encapsulation is enforced by keeping
// the cells slice unexported and routing all access through Board methods.
package main

import (
	"errors"
	"sync"
)

// Board owns the NxN grid. All cell-level reads and writes go through Board methods;
// the cells slice is unexported so no caller can bypass the RWMutex or the
// obstacle/bounds invariants that Board enforces.
type Board struct {
	Size  int
	cells [][]Cell // unexported: callers use IsObstacle, HasCoin, etc.
	mu    sync.RWMutex
}

// NewBoard allocates an empty NxN grid. Returns an error if size < 2.
func NewBoard(size int) (*Board, error) {
	if size < 2 {
		return nil, errors.New("board size must be at least 2")
	}

	cells := make([][]Cell, size)
	for i := range cells {
		cells[i] = make([]Cell, size)
	}

	return &Board{
		Size:  size,
		cells: cells,
	}, nil
}

// IsValid checks bounds only. It does not lock because Size never changes after construction.
func (b *Board) IsValid(p Position) bool {
	return p.Row >= 0 && p.Row < b.Size && p.Col >= 0 && p.Col < b.Size
}

func (b *Board) IsObstacle(p Position) bool {
	if !b.IsValid(p) {
		return false
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.cells[p.Row][p.Col].IsObstacle
}

func (b *Board) HasCoin(p Position) bool {
	if !b.IsValid(p) {
		return false
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.cells[p.Row][p.Col].HasCoin
}

func (b *Board) SetObstacle(p Position) error {
	if !b.IsValid(p) {
		return errors.New("position out of bounds")
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	b.cells[p.Row][p.Col].IsObstacle = true
	return nil
}

func (b *Board) PlaceCoin(p Position) error {
	if !b.IsValid(p) {
		return errors.New("position out of bounds")
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	// Take a pointer to the slice element so we can mutate it in place.
	// Assigning to a local copy (cell := b.cells[r][c]) would not update the slice.
	cell := &b.cells[p.Row][p.Col]
	if cell.IsObstacle {
		return errors.New("cannot place coin on obstacle")
	}

	cell.HasCoin = true
	return nil
}

func (b *Board) RemoveCoin(p Position) {
	if !b.IsValid(p) {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.cells[p.Row][p.Col].HasCoin = false
}

// AvailableCells returns all positions that are neither obstacles nor coins.
// CoinSpawnStrategy uses this instead of accessing cells directly, preserving encapsulation.
func (b *Board) AvailableCells() []Position {
	b.mu.RLock()
	defer b.mu.RUnlock()

	var positions []Position
	for r := 0; r < b.Size; r++ {
		for c := 0; c < b.Size; c++ {
			cell := b.cells[r][c]
			if !cell.IsObstacle && !cell.HasCoin {
				positions = append(positions, Position{Row: r, Col: c})
			}
		}
	}
	return positions
}
```

### coin_regeneration_strategy.go
```go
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
```

### coin_service.go
```go
// CoinService owns the coin lifecycle: detect, collect, score, and respawn.
// It depends on CoinSpawnStrategy through an interface (DIP), so the respawn
// algorithm can be changed without touching this file.
package main

// CoinService manages the full coin lifecycle for a single player action:
// detect a coin at the player's new position, award a point, remove the coin,
// and respawn it at a fresh cell via the injected CoinSpawnStrategy.
type CoinService struct {
	Board   *Board
	Spawner CoinSpawnStrategy
}

// NewCoinService wires CoinService with the board it reads/writes and the strategy
// it uses to pick a respawn cell.
func NewCoinService(board *Board, spawner CoinSpawnStrategy) *CoinService {
	return &CoinService{
		Board:   board,
		Spawner: spawner,
	}
}

func (c *CoinService) Collect(player *Player) error {
	pos := player.Position

	if !c.Board.HasCoin(pos) {
		return nil
	}

	// Find a spawn position BEFORE removing the coin.
	// If no free cell exists, we skip collection entirely so the coin count stays stable.
	newPos, err := c.Spawner.Spawn(c.Board)
	if err != nil {
		return err
	}

	c.Board.RemoveCoin(pos)
	player.Score++
	return c.Board.PlaceCoin(newPos)
}
```

### game_service.go
```go
// GameService is the orchestration layer for a single player action.
// It sequences two operations: move then collect. If the move fails,
// it short-circuits without touching coins.
//
// Why not put this inside Game? Game manages turn order and game lifecycle.
// GameService manages what happens during one turn. Separating them means
// each class has one reason to change.
package main

type GameService struct {
	Movement *MovementService
	Coins    *CoinService
}

func NewGameService(movement *MovementService, coins *CoinService) *GameService {
	return &GameService{
		Movement: movement,
		Coins:    coins,
	}
}

// MovePlayer returns (moved bool, err error).
// moved=false: the move itself failed; the caller should not advance the turn.
// moved=true: the move succeeded; the caller should advance the turn even if err is non-nil
// (a non-nil err here means coin respawn failed, but the player has already moved).
func (g *GameService) MovePlayer(player *Player, direction Direction) (bool, error) {
	if err := g.Movement.Move(player, direction); err != nil {
		return false, err
	}
	return true, g.Coins.Collect(player)
}
```

### game.go
```go
// Game is the top-level orchestrator. External callers only interact with Game.
// It knows who is playing, whose turn it is, and whether the game is active.
// It does not know how movement is validated or how coins work -- that is GameService's job.
package main

import (
	"errors"
	"fmt"
)

// GameStatus is a typed constant (enum equivalent) instead of boolean flags like isOver.
// An enum makes the state machine explicit and extensible: adding "Paused" or "Draw"
// is one new constant, not a new combination of booleans.
type GameStatus int

const (
	InProgress GameStatus = iota
	Finished
)

// Game is the top-level match orchestrator. It tracks who is playing, whose turn it is,
// and the overall game status. All rule enforcement is delegated to GameService.
type Game struct {
	Board       *Board
	Players     []*Player
	service     *GameService // unexported: callers use PlayTurn, not service directly
	currentTurn int          // index into Players; unexported to prevent external mutation
	Status      GameStatus
}

// NewGame wires a Board and GameService together, places the two players at opposite
// corners, and validates that neither starting cell is an obstacle.
func NewGame(board *Board, service *GameService) (*Game, error) {
	p1Pos := Position{Row: 0, Col: 0}
	p2Pos := Position{Row: board.Size - 1, Col: board.Size - 1}

	if board.IsObstacle(p1Pos) {
		return nil, errors.New("P1 starting position (0,0) is an obstacle")
	}
	if board.IsObstacle(p2Pos) {
		return nil, fmt.Errorf("P2 starting position (%d,%d) is an obstacle", p2Pos.Row, p2Pos.Col)
	}

	players := []*Player{
		{ID: "P1", Position: p1Pos},
		{ID: "P2", Position: p2Pos},
	}

	return &Game{
		Board:   board,
		Players: players,
		service: service,
		Status:  InProgress,
	}, nil
}

// CurrentPlayer returns the player whose turn it currently is.
func (g *Game) CurrentPlayer() *Player {
	return g.Players[g.currentTurn]
}

// PlayTurn attempts to move the current player in the given direction.
// If the move succeeds the turn advances to the next player.
// If the move fails (obstacle or out-of-bounds) the turn does NOT advance so the
// same player can retry with a different direction.
func (g *Game) PlayTurn(direction Direction) error {
	if g.Status == Finished {
		return errors.New("game is already finished")
	}

	player := g.CurrentPlayer()

	// moved=false means the move itself failed; the player can retry on the same turn.
	// moved=true means the player moved; advance the turn even if coin respawn errored.
	moved, err := g.service.MovePlayer(player, direction)
	if moved {
		g.currentTurn = (g.currentTurn + 1) % len(g.Players)
	}
	return err
}

// PrintScores prints each player's current score and position to stdout.
func (g *Game) PrintScores() {
	for _, p := range g.Players {
		fmt.Printf("Player %s | Score: %d | Position: (%d,%d)\n",
			p.ID, p.Score, p.Position.Row, p.Position.Col)
	}
}
```

### main.go
```go
// main is the composition root. All dependencies are created and wired here.
// This is the only place that knows about all concrete types. Everything else
// depends on interfaces or accepts injected dependencies -- this is Dependency Injection.
package main

import "fmt"

func main() {
	board, err := NewBoard(5)
	if err != nil {
		panic(err)
	}

	generator := NewBoardGenerator(board)
	err = generator.Generate(
		[]Position{{Row: 1, Col: 1}, {Row: 2, Col: 2}}, // obstacles
		[]Position{{Row: 0, Col: 1}, {Row: 3, Col: 3}}, // coins
	)
	if err != nil {
		panic(err)
	}

	movementService := NewMovementService(board)
	coinService := NewCoinService(board, NewRandomCoinSpawnStrategy())
	gameService := NewGameService(movementService, coinService)

	game, err := NewGame(board, gameService)
	if err != nil {
		panic(err)
	}

	playMove := func(dir Direction, label string) {
		player := game.CurrentPlayer()
		fmt.Printf("%s moves %s... ", player.ID, label)
		if err := game.PlayTurn(dir); err != nil {
			fmt.Printf("FAILED: %v\n", err)
		} else {
			fmt.Printf("now at (%d,%d), score=%d\n",
				player.Position.Row, player.Position.Col, player.Score)
		}
	}

	// Turn 1: P1 moves Right (0,0)->(0,1). Coin at (0,1) collected. P1 score=1.
	playMove(Right, "Right")
	// Turn 2: P2 moves Up (4,4)->(3,4). No coin.
	playMove(Up, "Up")
	// Turn 3: P1 moves Down (0,1)->(1,1). Obstacle -- FAIL. Turn stays P1.
	playMove(Down, "Down")
	// Turn 4: P1 retries Right (0,1)->(0,2). No coin. Move succeeds.
	playMove(Right, "Right")
	// Turn 5: P2 moves Left (3,4)->(3,3). Coin at (3,3) collected. P2 score=1.
	playMove(Left, "Left")

	fmt.Println("\n--- Final Scores ---")
	game.PrintScores()
}
```

### models.go
```go
package main

// Position and Cell are value objects: simple data structs with no behavior.
// Keeping them free of logic means they can be used across all layers without
// creating circular dependencies.

type Position struct {
	Row int
	Col int
}

// Cell is the smallest unit of the board. IsObstacle and HasCoin are mutually exclusive:
// PlaceCoin returns an error when called on an obstacle cell.
type Cell struct {
	IsObstacle bool
	HasCoin    bool
}

// Player is a data container. Game rules (movement, coin collection) live in
// the service layer, not here. This keeps Player decoupled from the board.
type Player struct {
	ID       string
	Position Position
	Score    int
}

// Direction is an enumeration of the four cardinal movement directions.
// Defining it as a typed int (not a plain int) lets the compiler reject
// arbitrary integers where a Direction is expected.
type Direction int

const (
	Up Direction = iota
	Down
	Left
	Right
)

// Delta returns the row and column offset for a direction.
// Defined on Direction so movement rules do not need a separate lookup table.
func (d Direction) Delta() (int, int) {
	switch d {
	case Up:
		return -1, 0
	case Down:
		return 1, 0
	case Left:
		return 0, -1
	case Right:
		return 0, 1
	default:
		return 0, 0
	}
}
```

### movement_service.go
```go
// MovementService owns all movement rules. If movement logic changes (add diagonal moves,
// add a push mechanic, add cooldowns), only this file changes. This is SRP in practice.
package main

import "errors"

// MovementService owns all movement validation for a single player action.
// Keeping movement rules here (not in Game or Player) means changing the rules —
// adding diagonals, adding push mechanics — requires touching only this file.
type MovementService struct {
	Board *Board
}

// NewMovementService creates a MovementService that validates moves against the given board.
func NewMovementService(board *Board) *MovementService {
	return &MovementService{Board: board}
}

// Move attempts to advance player one cell in direction, returning an error if the
// target cell is out-of-bounds or is an obstacle. On success the player's Position is updated.
func (m *MovementService) Move(player *Player, direction Direction) error {
	dr, dc := direction.Delta() // using Direction's own method avoids a duplicate lookup table

	next := Position{
		Row: player.Position.Row + dr,
		Col: player.Position.Col + dc,
	}

	if !m.Board.IsValid(next) {
		return errors.New("move is outside the board")
	}

	if m.Board.IsObstacle(next) {
		return errors.New("cannot move onto an obstacle")
	}

	player.Position = next
	return nil
}
```

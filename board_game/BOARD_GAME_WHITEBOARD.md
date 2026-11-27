# Board Game - Whiteboard Session

This document shows exactly what lands on the board during a 45-minute LLD interview.
No running code. No Go syntax. Pure whiteboard marks - boxes, arrows, pseudocode - plus
the one or two sentences to say out loud at each step.

Use `BOARD_GAME_LLD.md` for the full explanation of *why* each decision was made.
Use this doc to practice the *what* and *how fast*.

---

## Step 1 - Requirements (~5 min)

Write these verbatim. Mark out-of-scope explicitly - it signals discipline.

```
Requirements:
1. N x N grid board (N >= 2). Fixed-size, defined before game starts.
2. Mark certain cells as obstacles before play begins.
3. P1 starts at (0,0). P2 starts at (N-1, N-1).
4. Players take turns. Each turn: choose a direction (Up/Down/Left/Right).
5. Invalid moves are REJECTED (no state change). Same player retries:
   - Out of bounds
   - Onto an obstacle
6. Landing on a coin: collect it → score++ → coin respawns at a valid cell.
7. The respawn algorithm is configurable (pluggable).

Out of scope:
- Win condition / score threshold
- UI or rendering
- Concurrent / networked multiplayer
- Diagonal movement
- Move history / undo
- AI opponents
```

**Say:** "Let me confirm: failed moves don't advance the turn - same player retries.
And the respawn algorithm should be swappable. That's my two extensibility signals."

---

## Step 2 - Entities (~3 min)

Scan the requirements for meaningful nouns. Apply the filter test before writing
anything as a class:

```
Filter test:
  Does it own changing state or enforce a rule? → class
  Is it just data attached to something else?   → field on that class

Nouns from requirements:
  board      → class  (owns the grid, enforces cell rules)
  cell       → NOT a class (just a struct field inside Board)
  player     → class  (owns position + score)
  coin       → NOT a class (a boolean flag on a cell)
  direction  → NOT a class (an enum)
  move       → NOT a class (a parameter, not stored)
  game       → class  (orchestrator - manages turn order, lifecycle)

Additional design entities:
  MovementService    → class  (owns move validation + execution)
  CoinService        → class  (owns full coin lifecycle)
  CoinSpawnStrategy  → interface (the pluggable algorithm)
  GameService        → class  (sequences move → collect in one atomic action)
  BoardGenerator     → class  (builds the board at startup, then discarded)
```

**Say:** "Cell and Coin don't need classes - they're just state on Board cells.
I want them as fields, not objects, to avoid unnecessary indirection."

---

### Why each design entity exists (say this out loud for each one)

The two rules I always apply:

```
Rule 1 - Single Responsibility:
  Every class should have exactly ONE reason to change.
  If two things can change independently, they belong in separate classes.

Rule 2 - Dependency Inversion (Strategy Pattern signal):
  When a requirement says "configurable" or "pluggable," define an interface.
  The class that uses it depends on the interface, not the concrete implementation.
  This lets you swap algorithms without touching the class.
```

Applying Rule 1 to our services:

```
MovementService - Why not put Move() inside Game?
  Game would then have TWO reasons to change:
    1. Turn order changes (add more than 2 players)
    2. Movement rules change (add diagonals, push mechanic, cooldown)
  Those are independent. If movement rules change, Game should not need a rewrite.
  So I extract movement into its own class. Game never knows how movement works.
  It just calls Move() and gets success or error.

CoinService - Why not put Collect() inside Game?
  Same reasoning. Coin mechanics (detect coin, score++, respawn) can change
  independently of turn management. If we change how respawn works, Game should
  not change. CoinService is also the natural home for the strategy interface:
  it owns the respawn concern, so it holds the dependency on CoinSpawnStrategy.

GameService - Why not call MovementService and CoinService directly from Game?
  Without GameService, Game.PlayTurn would look like this:
    err = movement.Move(player, direction)
    err = coins.Collect(player)
  Game is now doing two things: managing turns AND sequencing move-then-collect.
  "Move then collect" is a reusable unit of work (one complete player action).
  GameService extracts that sequencing. Game just calls MovePlayer() and handles
  the boolean result. When we add win condition checks, diagonal support, or move
  history, we know exactly which file to touch and why.

BoardGenerator - Why not build the board inside main() or inside Game?
  Board construction (place obstacles, place coins) is a SETUP concern.
  Gameplay is a RUNTIME concern.
  They change for completely different reasons:
    - You might want to load board layout from a file → only BoardGenerator changes
    - You might want randomized boards → only BoardGenerator changes
  Game never needs to know how the board was constructed. BoardGenerator is used
  once, builds the board, and is then discarded. This tells us it has a different
  lifecycle - a signal that it belongs in its own class.

CoinSpawnStrategy - Why an interface instead of a function or if/else?
  The requirement explicitly says "configurable algorithm." That is the Strategy
  Pattern signal. Without an interface:
    if mode == "random" { ... } else if mode == "center" { ... }
  Every new spawn algorithm requires editing CoinService. CoinService is not
  closed for modification. With an interface, adding NearCenterStrategy is a new
  struct in a new file. CoinService never changes.
```

---

## Step 3 - Relationships (~3 min)

Draw boxes and arrows. No UML needed. Keep it readable.

```mermaid
graph TD
    Game --> Board
    Game --> Player
    Game --> GameService
    GameService --> MovementService
    GameService --> CoinService
    CoinService -->|spawner| CoinSpawnStrategy
    RandomSpawn -.->|implements| CoinSpawnStrategy
    MovementService --> Board
    CoinService --> Board
```

**Say:** "GameService is the layer between Game and the two services. Game stays
focused on turn order; GameService sequences move-then-collect as one atomic action."

**Key dependency:** `CoinService → CoinSpawnStrategy` goes through the **interface**,
not a concrete type. That's the Strategy Pattern - the extensibility point.

---

## Step 4 - Class Outlines (~10 min)

Write State + Behavior for each class. Use plain notation - not Go, not Java.
Interviewer reads state to verify encapsulation; behavior to verify API.

```
Convention: + = public (accessible from outside)
            - = private (accessible only within this class)

Why does public/private matter?
  Private fields force callers to use the API (methods). This means you can change
  the internal representation later without breaking any caller. That is encapsulation.
  Public fields mean any caller can read or write them directly - changes break callers.
  As a rule: expose the minimum. Only make something public if callers genuinely need it.
```

```
┌──────────────────────────────────────────────────────────────────────┐
│ Game                                                                 │
│ ─────────────────────────────────────────────────────────────────── │
│ State:                                                               │
│   + Board       → *Board       public: main needs to pass it around  │
│   + Players     → []*Player    public: main/tests read scores/pos     │
│   - service     → *GameService private: callers use PlayTurn, not    │
│                                         service directly             │
│   - currentTurn → int          private: prevent external mutation;    │
│                                         exposed via CurrentPlayer()  │
│   + Status      → GameStatus   public: callers check if game is done │
│ ─────────────────────────────────────────────────────────────────── │
│ Behavior:                                                            │
│   + NewGame(board, service) → (*Game, error)                         │
│   + PlayTurn(direction) → error                                      │
│   + CurrentPlayer() → *Player                                        │
│   + PrintScores()                                                    │
└──────────────────────────────────────────────────────────────────────┘
```

**Say for Status (GameStatus enum):** "I'm using a typed enum instead of a `bool`.
If we later add Draw or Paused, it's one new constant. With a bool, `isOver && !hasWinner`
is how you represent Draw - that combination is fragile and unreadable."

**Say for service (private):** "Callers have no business calling `service.MovePlayer`
directly. They call `PlayTurn`. Keeping service private enforces this boundary - the
caller cannot bypass the turn-order logic."

```
┌──────────────────────────────────────────────────────────────────────┐
│ Board                                                                │
│ ─────────────────────────────────────────────────────────────────── │
│ State:                                                               │
│   + Size  → int           public: callers need N to build positions  │
│   - cells → [][]Cell      PRIVATE - this is the key encapsulation   │
│                           No class touches cells directly. All       │
│                           reads/writes go through Board methods.     │
│                           If we change from [][]Cell to a flat       │
│                           []Cell later, zero callers break.          │
│   - mu    → sync.RWMutex  private: implementation detail            │
│ ─────────────────────────────────────────────────────────────────── │
│ Behavior: (all public - this IS the API)                             │
│   + IsValid(pos) → bool                                              │
│   + IsObstacle(pos) → bool                                           │
│   + HasCoin(pos) → bool                                              │
│   + SetObstacle(pos) → error                                         │
│   + PlaceCoin(pos) → error                                           │
│   + RemoveCoin(pos)                                                  │
│   + AvailableCells() → []Position                                    │
└──────────────────────────────────────────────────────────────────────┘
```

**Say for cells (private):** "Board.cells is private. No other class can reach into
the grid and flip a cell directly. Everything goes through Board methods, which also
hold the mutex. This is what encapsulation means in practice - the data is locked
behind a door, and the methods are the only key."

```
┌──────────────────────────────────────────────────────────────────────┐
│ Player  (intentionally a data holder - no game logic lives here)     │
│ ─────────────────────────────────────────────────────────────────── │
│ State:                                                               │
│   + ID       → string     public: needed to identify/display player  │
│   + Position → Position   public: services read/write it directly    │
│   + Score    → int        public: needed to display and check wins   │
│ ─────────────────────────────────────────────────────────────────── │
│ Behavior: none by design                                             │
└──────────────────────────────────────────────────────────────────────┘
```

**Say for Player (no methods):** "Player has no behavior on purpose. A common mistake
is to put Move() on Player. But then Player needs to know about the Board, obstacles,
and coin rules - it becomes tangled with the whole system. Keeping Player as a passive
data holder means services can operate on it freely, and Player never needs to change."

**Say for Position (all public):** "Position is public because services - MovementService,
CoinService - need to read and write it. We could make it private with getters, but that
adds verbosity without real benefit here. Services already own the rules; they are trusted."

```
┌──────────────────────────────────────────────────────────────────────┐
│ MovementService                                                      │
│ ─────────────────────────────────────────────────────────────────── │
│ State:                                                               │
│   + Board → *Board   public: injected via constructor, readable      │
│ ─────────────────────────────────────────────────────────────────── │
│ Behavior:                                                            │
│   + NewMovementService(board) → *MovementService                     │
│   + Move(player, direction) → error                                  │
└──────────────────────────────────────────────────────────────────────┘
```

**Say for MovementService.Move return type:** "Move returns a plain error, not bool+error.
The bool lives in GameService.MovePlayer - if Move errored, moved=false; if nil, moved=true.
I don't need bool here because Move has only one failure mode: the move did not happen."

```
┌──────────────────────────────────────────────────────────────────────┐
│ CoinService                                                          │
│ ─────────────────────────────────────────────────────────────────── │
│ State:                                                               │
│   + Board   → *Board              injected dependency                │
│   + Spawner → CoinSpawnStrategy   ← INTERFACE not concrete type!    │
│ ─────────────────────────────────────────────────────────────────── │
│ Behavior:                                                            │
│   + NewCoinService(board, spawner) → *CoinService                    │
│   + Collect(player) → error                                          │
└──────────────────────────────────────────────────────────────────────┘
```

**Say for Spawner (interface):** "Spawner is typed as CoinSpawnStrategy - an interface,
not RandomCoinSpawnStrategy. This is Dependency Inversion. CoinService does not care how
the algorithm picks a cell. It only cares that it gets a Position back. We can pass any
implementation at construction time - CoinService never changes."

```
┌──────────────────────────────────────────────────────────────────────┐
│ «interface» CoinSpawnStrategy                                        │
│ ─────────────────────────────────────────────────────────────────── │
│   + Spawn(board) → (Position, error)                                 │
│ ─────────────────────────────────────────────────────────────────── │
│ Implementations:                                                     │
│   RandomCoinSpawnStrategy   → picks a random free cell               │
│   (NearCenterStrategy)      → future, same interface, zero changes   │
│                               to CoinService                         │
└──────────────────────────────────────────────────────────────────────┘
```

```
┌──────────────────────────────────────────────────────────────────────┐
│ GameService                                                          │
│ ─────────────────────────────────────────────────────────────────── │
│ State:                                                               │
│   + Movement → *MovementService   injected dependency                │
│   + Coins    → *CoinService       injected dependency                │
│ ─────────────────────────────────────────────────────────────────── │
│ Behavior:                                                            │
│   + NewGameService(movement, coins) → *GameService                   │
│   + MovePlayer(player, direction) → (moved bool, error)              │
└──────────────────────────────────────────────────────────────────────┘
```

**Say for MovePlayer → (bool, error):** "Two distinct outcomes:
  moved=false, err≠nil → movement failed. Player stays put. Same player retries.
  moved=true,  err≠nil → player moved, but coin respawn failed as a side effect.
  Turn still advances because the player physically moved.
Without the bool, Game cannot tell these two cases apart. One return value is not enough."

---

## Step 5 - Pseudocode (~10 min)

Implement 3 key methods. Write in plain pseudocode - no types, no imports.
Happy path first, then edge cases.

### Game.PlayTurn

```
PlayTurn(direction):
    if status == Finished:
        return error("game is already finished")

    player = players[currentTurn]
    moved, err = service.MovePlayer(player, direction)

    if moved:
        currentTurn = (currentTurn + 1) % len(players)

    return err
```

**Edge cases to say out loud:**
- Game already Finished → reject immediately, no state touched.
- Move invalid (obstacle / out-of-bounds) → moved=false → turn stays → same player retries.
- Move OK but respawn fails → moved=true → turn advances anyway (player physically moved).

**Why (bool, error)?** Two distinct failure modes. A movement failure means the
player didn't move - they retry. A respawn failure means they did move - turn is consumed.
One return value can't express both; a bool+error can.

---

### MovementService.Move

```
Move(player, direction):
    dr, dc = direction.Delta()   // Up=(-1,0)  Down=(1,0)  Left=(0,-1)  Right=(0,1)
    next = Position{ row: player.row + dr, col: player.col + dc }

    if not board.IsValid(next):
        return error("out of bounds")

    if board.IsObstacle(next):
        return error("obstacle")

    player.position = next
    return nil
```

// Move returns a plain error (not bool+error). The bool in GameService.MovePlayer
// comes from whether Move errored: if err != nil → moved=false, else moved=true.

**Say:** "All the board knowledge lives on Board. MovementService just computes
the delta and delegates the cell checks. If movement rules change - say, we add
diagonal - I only touch MovementService."

---

### CoinService.Collect

```
Collect(player):
    pos = player.position

    if not board.HasCoin(pos):
        return nil                       // no coin here, nothing to do

    // Find spawn position BEFORE removing the coin.
    // If the board is full, skip collection rather than remove the coin and
    // fail to place a new one - that would decrease total coin count.
    newPos, err = spawner.Spawn(board)
    if err != nil:
        return err

    board.RemoveCoin(pos)
    player.score++
    return board.PlaceCoin(newPos)   // propagate PlaceCoin error - don't silently swallow it
```

**Say:** "The order matters: Spawn → Remove → Increment → Place.
If I remove first and Spawn fails, I've lost a coin permanently.
By checking Spawn first, the board stays consistent on failure."

---

## Step 6 - Verification Trace (~3 min)

Trace a concrete scenario. Catch bugs before the interviewer does.

```
Board: 5x5.  Obstacles: (1,1), (2,2).  Coins: (0,1), (3,3).
P1 at (0,0) | P2 at (4,4) | currentTurn = 0
```

```
Turn 1  P1 → Right
  next = (0,1). IsValid=true. IsObstacle=false.
  P1.position = (0,1).
  HasCoin(0,1) = true.
    Spawn → picks (2,0).
    RemoveCoin(0,1). P1.score=1. PlaceCoin(2,0).
  moved=true → currentTurn=1.

Turn 2  P2 → Up
  next = (3,4). IsValid=true. IsObstacle=false. No coin.
  P2.position = (3,4).
  moved=true → currentTurn=0.

Turn 3  P1 → Down (from (0,1))
  next = (1,1). IsObstacle=true.
  return false, error. Turn stays at 0. P1 retries.

Turn 4  P1 → Right (from (0,1), retry)
  next = (0,2). IsValid=true. IsObstacle=false. No coin.
  P1.position = (0,2).
  moved=true → currentTurn=1.

Turn 5  P2 → Left (from (3,4))
  next = (3,3). IsValid=true. IsObstacle=false.
  HasCoin(3,3) = true.
    Spawn → picks a free cell (say (1,0)).
    RemoveCoin(3,3). P2.score=1. PlaceCoin(1,0).
  moved=true → currentTurn=0.

Final:
  P1 at (0,2)  Score=1
  P2 at (3,3)  Score=1
```

**Check:** "Failed move on Turn 3 didn't advance the turn - P1 retried on Turn 4. ✓
Coin removed then replaced - count stayed at 2. ✓
Turn order alternated correctly around the retry. ✓"

---

## Step 7 - Extensibility (~5 min)

For each follow-up, name the class that changes and why everything else stays the same.

| Follow-up | What changes | What stays the same |
|---|---|---|
| Win condition (first to N coins) | Add `targetScore` field + check in `Game.PlayTurn`. Add `Winner() Player`. | No other class. |
| Diagonal movement | Add 4 Direction constants. Update `Direction.Delta()`. | `MovementService.Move` unchanged. |
| New respawn algorithm | New struct implementing `CoinSpawnStrategy.Spawn()`. Pass it to `CoinService`. | `CoinService` unchanged - depends on interface. |
| Block same-cell occupancy | `MovementService.Move` checks other players' positions (passed in or via Board `IsOccupied()`). | No other class. |
| Concurrent games | Each `Game` is independent. `Board` already has `sync.RWMutex`. Create multiple `Game` instances. | Architecture unchanged. |
| Move history / undo | Stack in `Game`. After each `MovePlayer`, push `{player, direction, oldPos, oldScore, coinCollected, oldCoinPos}`. Undo pops: restore position + score; if coin was collected, remove the respawned coin and put the original back. | Service layer unchanged. |

---

## Whiteboard Summary (what's on the board when time is called)

```
  REQUIREMENTS          ENTITIES + RELATIONSHIPS       CLASS OUTLINES
  ─────────────         ──────────────────────────     ─────────────────
  1-7 bullet list       ASCII box-and-arrow diagram    State + Behavior per class
  Out-of-scope list     with interface called out       (no types, pseudocode style)

  PSEUDOCODE            VERIFICATION TRACE
  ─────────────         ──────────────────
  PlayTurn              Turn-by-turn walkthrough
  MovementService.Move  State after each turn
  CoinService.Collect   Explicit checks at end
```

---

## Phrases to have ready

| Moment | What to say |
|---|---|
| Before drawing entities | "Let me scan the requirements for meaningful nouns and filter out the ones that are just data." |
| Deciding against a Cell class | "Cell doesn't maintain rules or change state independently - it's just two booleans on Board. Field, not class." |
| Introducing GameService | "I'm adding GameService as a seam between Game and the two services. Game owns turn order; GameService owns the atomic move-then-collect sequence. Without it, Game would need to know both movement and coin rules." |
| Introducing CoinSpawnStrategy | "The requirement said 'configurable algorithm' - that's the Strategy pattern signal. I'll define an interface and inject the implementation at construction time. CoinService never changes when we add new spawn behaviors." |
| Before writing pseudocode | "Do you want working Go, or is pseudocode fine for now? I'll write pseudocode for the core methods and can fill in syntax if you'd like." |
| After the trace | "This trace confirms: failed move didn't advance the turn, coin count stayed stable across collection, and turn order held through the retry." |
| When time runs out | "I haven't implemented BoardGenerator or the board-full edge case in Collect. The board-full case matters - if Spawn can't find a free cell, we skip collection to keep the coin count stable. The error surfaces to the caller. Given more time I'd add a max-retry guard inside RandomCoinSpawnStrategy." |

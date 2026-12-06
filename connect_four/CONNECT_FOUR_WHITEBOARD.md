# Connect Four - Whiteboard Session

This document shows exactly what lands on the board during a 45-minute LLD interview.
No running code. No Go syntax. Pure whiteboard marks - boxes, arrows, pseudocode - plus
the one or two sentences to say out loud at each step.

Use `docs/DESIGN.md` for the full explanation of *why* each decision was made.
Use this doc to practice the *what* and *how fast*.

---

## Step 1 - Requirements (~5 min)

Write these verbatim. Mark out-of-scope explicitly - it signals discipline.

```
Requirements:
1. Two players take turns dropping discs into a 7-column, 6-row board.
2. A disc falls to the lowest available row in the chosen column (gravity).
3. Win: first player to connect four discs in a row (H, V, or diagonal).
4. Draw: board full with no winner.
5. Invalid moves are rejected: full column, out of turn, game already over.

Out of scope:
- UI / rendering
- Concurrent / networked multiplayer
- AI opponent (mention as extension)
- Configurable board size (6x7 is fixed for base requirements)
- Move history / undo (mention as extension)
```

**Say:** "My clarifying questions: What are all end conditions? How should invalid
moves be reported? Do we need AI or undo? Each answer changes the class design."

---

## Step 2 - Entities (~3 min)

Scan requirements for meaningful nouns. Apply the filter test.

```
Filter test:
  Does it own changing state or enforce a rule? → class
  Is it just data attached to something else?   → field on that class

Nouns:
  game   → class  (Game - orchestrator: turns, state, outcome)
  board  → class  (Board - owns grid, enforces gravity, detects win)
  player → class  (Player - data holder: name + color. No game logic.)
  disc   → NOT a class (a DiscColor enum value on a grid cell)
  column → NOT a class (an int parameter)
  move   → class  (Move - value object for history/undo)

Enums:
  GameState  → {InProgress, Won, Draw}
  DiscColor  → {Empty, Red, Yellow}

Extension:
  BotEngine  → interface (Strategy Pattern - swappable AI)
```

**Key insight - Player is NOT an interface:**
"A player is identity: who they are. Decision-making (how they choose) belongs
in BotEngine. If I make Player an interface with ChooseMove, I'm mixing identity
and behavior - a human player doesn't 'choose moves', the UI does."

---

## Step 3 - Relationships (~3 min)

```
┌───────────────────────────────────────────────────┐
│                       Game                        │
│  board, player1, player2, currentPlayer,          │
│  state, winner, moveHistory                       │
└──────┬────────────────┬────────────────────────────┘
       │ has-a          │ has-many (player1, player2,
       ▼                │          currentPlayer)
   ┌───────┐            ▼
   │ Board │       ┌────────┐
   │       │       │ Player │
   │grid   │       │ name   │
   │[][]DC │       │ color  │
   └───────┘       └────────┘

Game ──has-many──► []Move   (move history)

Extension:
   Bot ──implements──► BotEngine «interface»
                       ChooseMove(game) → int
```

**State transitions (GameState enum):**
```
      ┌────────────┐ ──4-in-a-row──► ┌─────┐
      │ InProgress │                 │ Won │ ──┐
      │            │ ──board full──► ┌──────┐  │ UndoLastMove
      └─────┬──────┘                 │ Draw │ ─┘  (either end state)
            │  ▲                     └──────┘
            │  │
         MakeMove advances, UndoLastMove reverts
```

Note: `UndoLastMove` has no state guard - it restores InProgress from both Won and Draw.

**Say:** "GameState is a 3-value enum, not three boolean flags. Three booleans give
8 combinations; only 3 are valid. The enum makes the other 5 unrepresentable."

---

## Step 4 - Class Outlines (~10 min)

```
┌──────────────────────────────────────────────────────────┐
│ Game  (orchestrator)                                     │
│ ─────────────────────────────────────────────────────── │
│ State:                                                   │
│   board         → *Board                                 │
│   player1       → *Player                                │
│   player2       → *Player                                │
│   currentPlayer → *Player  (always set, never nil)       │
│   state         → GameState  {InProgress|Won|Draw}       │
│   winner        → *Player   (nil until someone wins)     │
│   moveHistory   → []Move                                 │
│ ─────────────────────────────────────────────────────── │
│ Behavior:                                                │
│   NewGame(p1, p2) → *Game                                │
│   MakeMove(player, col) → error                          │
│   MakeMoveByColumn(col) → error   (convenience)          │
│   UndoLastMove() → error                                 │
│   CurrentPlayer() → *Player                              │
│   State() → GameState                                    │
│   Winner() → *Player                                     │
│   IsOver() → bool   ← convenience wrapper over state    │
│   ValidMoves() → []int                                   │
│   Board() → *Board  ← used by BotEngine.ChooseMove      │
│   Opponent(player) → *Player                             │
└──────────────────────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────┐
│ Board                                                    │
│ ─────────────────────────────────────────────────────── │
│ State:                                                   │
│   rows, cols → int  (6, 7 by default)                    │
│   grid       → [][]DiscColor  (Empty by default)         │
│ ─────────────────────────────────────────────────────── │
│ Behavior:                                                │
│   PlaceDisc(col, color) → int   ← returns row, -1 if full│
│   CheckWin(row, col, color) → bool                       │
│   IsFull() → bool                                        │
│   CanPlace(col) → bool                                   │
│   InBounds(row, col) → bool  ← loop guard in countInDir  │
│   Cell(row, col) → DiscColor ← read access to grid cell  │
│   ClearCell(row, col) → bool   ← for undo               │
│   ValidMoves() → []int                                   │
│   Copy() → *Board  ← deep copy for bot move simulation   │
└──────────────────────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────┐
│ Player  (data holder - no game logic)                    │
│ ─────────────────────────────────────────────────────── │
│ State:                                                   │
│   name  → string   (immutable after construction)        │
│   color → DiscColor (immutable after construction)       │
│ ─────────────────────────────────────────────────────── │
│ Behavior: none by design - only getters (Name, Color)    │
└──────────────────────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────┐
│ Move  (value object - for history/undo)                  │
│ ─────────────────────────────────────────────────────── │
│ State:                                                   │
│   player → *Player  ← pointer; value copy breaks == comparisons│
│   row    → int                                           │
│   col    → int                                           │
│ ─────────────────────────────────────────────────────── │
│ Behavior: none - pure data record                        │
└──────────────────────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────┐
│ «interface» BotEngine  (extension - Strategy Pattern)    │
│ ─────────────────────────────────────────────────────── │
│   ChooseMove(game) → int  ← returns column to play       │
│ ─────────────────────────────────────────────────────── │
│ Implementations:                                         │
│   RandomBotEngine  → picks random valid column           │
│   SimpleBotEngine  → picks first valid column            │
│   SmartBotEngine   → win if possible, block, else center, else random │
└──────────────────────────────────────────────────────────┘
```

---

## Step 5 - Pseudocode (~10 min)

Implement 3 key methods. Write in plain pseudocode - no types, no imports.
Happy path first, then edge cases.

### Game.MakeMove

```
MakeMove(player, col):
    if state != InProgress:
        return ErrGameOver

    if player != currentPlayer:
        return ErrNotYourTurn

    row = board.PlaceDisc(col, player.Color())   // Color() getter - color field is unexported
    if row == -1:
        return ErrInvalidMove    // column full or out of bounds

    moveHistory.append(Move{player, row, col})

    if board.CheckWin(row, col, player.Color()):
        state = Won
        winner = player
    else if board.IsFull():
        state = Draw
    else:
        switchTurn()             // only advance turn on valid, non-terminal move

    return nil
```

**Edge cases to say out loud:**
- Game already over → reject immediately.
- Wrong player → ErrNotYourTurn.
- Full column → PlaceDisc returns -1 → ErrInvalidMove.
- Winning move → state becomes Won; turn does NOT switch.
- Draw (board full, no win) → state becomes Draw; turn does NOT switch.

---

### Board.PlaceDisc (gravity)

```
PlaceDisc(col, color):
    if not CanPlace(col):         // col out of bounds or column full
        return -1

    // Gravity: scan from bottom row upward
    for row = rows-1 downto 0:
        if grid[row][col] == Empty:
            grid[row][col] = color
            return row            // return landing row for win check

    return -1                     // should not reach here if CanPlace passed
```

**Say:** "I return the row because CheckWin needs to know exactly where the disc
landed. Without the row, win detection would have to scan the whole board."

---

### Board.CheckWin (direction vectors)

```
CheckWin(row, col, color):
    // Guard: anchor cell must be in-bounds and must actually hold the given color.
    // Without this, a Red anchor next to 3 Yellow discs would falsely return true
    // (count = 1 anchor + 3 Yellow forwards = 4 ≥ WinLength).
    if not inBounds(row, col): return false
    if grid[row][col] != color: return false

    // 4 axes to check - encoded as (dRow, dCol) direction vectors
    directions = [(0,1), (1,0), (1,1), (1,-1)]
    //            horiz   vert   diag\  diag/

    for each (dr, dc) in directions:
        count = 1                    // the disc just placed
        count += countInDir(row, col, +dr, +dc, color)   // forward
        count += countInDir(row, col, -dr, -dc, color)   // backward
        if count >= WinLength:   // WinLength=4; change to 5 for Connect Five (see Extensibility)
            return true

    return false

countInDir(row, col, dr, dc, color):
    count = 0
    r, c = row+dr, col+dc
    while inBounds(r,c) and grid[r][c] == color:
        count++
        r += dr; c += dc
    return count
```

**Say:** "One algorithm handles all four directions. The alternative - four separate
methods - means bug fixes must land in four places and they can silently drift apart.
This is data-driven design, not the Strategy Pattern: the directions are fixed data,
not runtime-swappable behaviors."

---

### Game.UndoLastMove (bonus - if time allows)

```
UndoLastMove():
    if moveHistory is empty:
        return ErrNoMovesToUndo

    lastMove = moveHistory.pop()
    board.ClearCell(lastMove.row, lastMove.col)
    currentPlayer = lastMove.player    // restore whose turn it was
    state = InProgress
    winner = nil
    return nil
```

**Say:** "Undo restores state atomically: board, currentPlayer, game state, winner -
all in one call. The Move struct carries everything needed to reverse itself."

---

## Step 6 - Verification Trace (~3 min)

Setup: 4-row × 3-column board (simplified). P1=Red, P2=Yellow. P1 goes first.

```
Start: board empty. currentPlayer=P1. state=InProgress.

Turn 1: P1 plays col=1
  PlaceDisc(1, Red) → scans from bottom → row=3 (bottom of 4-row board)
  grid[3][1]=Red. moveHistory=[{P1,3,1}]
  CheckWin(3,1,Red) → count=1 in all directions. No win.
  IsFull=false. switchTurn() → currentPlayer=P2.

Turn 2: P2 plays col=0
  PlaceDisc(0, Yellow) → row=3. grid[3][0]=Yellow.
  CheckWin → no win. switchTurn → currentPlayer=P1.

Turn 3: P1 plays col=1
  PlaceDisc(1, Red) → scans: row=3 is Red → row=2 is Empty → row=2.
  grid[2][1]=Red. CheckWin(2,1,Red):
    vertical: forward=1 (grid[3][1]=Red), backward=0 → total=2. No win.
  switchTurn → P2.

Turn 4: P2 plays col=2
  PlaceDisc(2, Yellow) → row=3. No win. switchTurn → P1.

Turn 5: P1 plays col=1
  PlaceDisc(1, Red) → row=1. grid[1][1]=Red.
  CheckWin(1,1,Red):
    vertical: forward=2 (rows 2,3 are Red), backward=0 → total=3. No win.
  switchTurn → P2.

Turn 6: P2 plays col=0
  PlaceDisc(0, Yellow) → row=2. No win. switchTurn → P1.

Turn 7: P1 plays col=1
  PlaceDisc(1, Red) → row=0. grid[0][1]=Red.
  CheckWin(0,1,Red):
    vertical: countInDir(0,1, +1,0, Red) → rows 1,2,3 all Red → 3
    total = 1 + 3 = 4 >= WinLength(4). WIN!
  state=Won. winner=P1. switchTurn NOT called.

UndoLastMove() (shown after Turn 2 as a separate mini-example):
  lastMove = {P2, 3, 0}. board.ClearCell(3,0) → Empty.
  currentPlayer = P2. state = InProgress. winner = nil.
  → board reverts, P2's turn restored.
```

**Check:** "switchTurn only called when move succeeds and game isn't over. ✓
Gravity: PlaceDisc always fills the lowest empty row. ✓
CheckWin uses direction vectors from exact landing cell (row=0). ✓
Winning move sets state=Won; turn does NOT switch. ✓
Undo correctly restores player and state. ✓"

---

## Step 7 - Extensibility (~5 min)

| Follow-up | What changes | What stays the same |
|---|---|---|
| Add an AI player | New struct implementing `BotEngine.ChooseMove(game) → int`. Caller decides when to call it. | Game, Board, Player unchanged. |
| Add Connect Five (5 in a row) | Change `WinLength` constant from 4 to 5 in Board. | CheckWin algorithm unchanged - it already uses `WinLength`. |
| Configurable board size | Pass rows/cols to `NewBoard(rows, cols)`. | Win detection, placement, all unchanged. |
| Add move replay | `MoveHistory() []Move` public accessor on Game (field exists, method to be added). | No new logic needed. |
| Undo (already implemented) | `UndoLastMove()` and `ClearCell(row, col)` on Board. | MakeMove unchanged. |
| Add a third player | Add player3 field, update switchTurn to rotate through 3. Add a third DiscColor. | Board and win detection unchanged. |

---

## Step 8 - Interviewer Follow-up Questions

| Follow-up | Expected discussion |
|---|---|
| How would you add an AI opponent? | `BotEngine` interface with `ChooseMove(game) → int`. Concrete: `RandomBotEngine`, `SmartBotEngine` (win if possible, block, else center, else random fallback). `Game` holds a `[2]BotEngine`; nil = human player. |
| What if the board size changes? | Pass `rows, cols` to `NewBoard`. `WinLength` stays separate. All logic (gravity, CheckWin direction vectors) uses `rows`/`cols` already - no hardcoded magic. |
| How do you support Connect Five? | Change `WinLength` constant from 4 to 5. `CheckWin` already uses `WinLength` - zero other changes. |
| How would you add undo for replaying a game? | `UndoLastMove()` already implemented. `MoveHistory() []Move` public accessor for full replay (field exists, method to be added). Bot uses `Copy()` for simulating ahead without modifying the real board. |
| How would you add networked multiplayer? | Server holds `Game` as source of truth. Clients send move commands; server validates and broadcasts state. Add server-side authority: reject moves from the wrong client. |
| How would you serialize game state for save/load? | Serialize `grid [][]DiscColor` + `moveHistory []Move` + `state GameState`. JSON is fine; for compactness, run-length encode the grid. |
| How would you add a timed turn? | `TimedGame` wrapper holds `Game` + per-player countdown. On each `MakeMove` call, deduct elapsed time. If timer expires, the other player wins. |

---

## Step 9 - The Most Important Extension: Concurrency

The current design is single-threaded - one `Game` instance per session. For networked multiplayer where two remote players send moves concurrently:

```
type Game struct {
    mu            sync.RWMutex
    board         *Board
    player1       *Player
    player2       *Player
    currentPlayer *Player
    state         GameState
    winner        *Player
    moveHistory   []Move
}
```

- **MakeMove:** `mu.Lock()` - covers validate, mutate board, switch turn atomically. Without this, two goroutines could both pass the `currentPlayer` check before either advances the turn.
- **Read-only methods** (`CurrentPlayer`, `State`, `Winner`, `ValidMoves`): `mu.RLock()` - multiple display goroutines can read in parallel.
- **BotEngine.ChooseMove:** runs on a background goroutine; acquires `mu.RLock`, calls `game.Board().Copy()` *while still holding the RLock* to get a snapshot, then releases RLock - so the bot simulates against an immutable copy, not the live board. Delivers result via channel; caller acquires Lock before calling `MakeMove`. (Releasing before `Copy()` would be a data race: another goroutine could mutate the board between `Board()` returning the pointer and `Copy()` finishing.)
- **Why not lock inside `PlaceDisc`?** The check (`CanPlace`) and the write (`grid[row][col] = color`) must be atomic. If the lock were per-cell, two players could both pass `CanPlace` and both write to the same cell. The game-level lock covers both steps.

---

## Whiteboard Summary (what's on the board when time is called)

```
  REQUIREMENTS          ENTITIES + RELATIONSHIPS       CLASS OUTLINES
  ─────────────         ──────────────────────────     ─────────────────
  1-5 bullet list       Box diagram: Game →            State + Behavior per class
  Out-of-scope list     Board, Player, Move            GameState enum called out
                        GameState transition diagram   "Player is NOT interface"

  PSEUDOCODE                VERIFICATION TRACE
  ─────────────             ──────────────────
  MakeMove                  Gravity placement
  PlaceDisc (gravity)       Win not triggered mid-game
  CheckWin (directions)     Full column rejection
  UndoLastMove (if time)    Undo restores state
```

---

## Phrases to have ready

| Moment | What to say |
|---|---|
| Before drawing entities | "Three core entities from requirements: Game (orchestrator), Board (grid + win), Player (identity only)." |
| Deciding Player is not an interface | "Player is identity - name and color. Decision-making (ChooseMove) belongs in BotEngine. If I mix them, human players would need a ChooseMove implementation, which makes no sense." |
| Introducing GameState enum | "Three boolean flags give 8 combinations; only 3 are valid. The enum makes the other 5 impossible to represent." |
| Explaining CheckWin direction vectors | "One algorithm handles all four directions. The alternative is four separate methods - same logic copy-pasted. Bug in one means fixing four. Direction vectors are data, not behavior." |
| Why PlaceDisc returns the row | "CheckWin needs the exact landing row to scan from that anchor point. Without it, I'd have to scan the whole grid to find where the disc landed." |
| switchTurn timing | "I only switch turns after a valid, non-terminal move. If the game is Won or Draw, the turn doesn't switch - the game is over." |
| When time runs out | "I haven't implemented ValidMoves or the SmartBot. ValidMoves scans each column for CanPlace. SmartBot priorities: win, then block, then center column, then random. The BotEngine interface means adding it touches zero existing code." |

# Online Chess LLD

## Understanding the Problem

> "Design an online chess game for two players."

The core design challenge is managing three concerns that must remain cleanly separated: geometric movement rules (which differ per piece type and are the natural home of the Strategy pattern), board state and spatial queries (path clearance and check detection, which belong to the Board), and game orchestration (turn management, move validation sequencing, and terminal condition detection, which is the Game's exclusive job). The difficulty is that these concerns interact deeply: checking for checkmate requires simulating moves, which requires temporarily mutating the board, which requires knowing geometric validity. Getting the ownership boundaries right is what separates a junior answer from a senior one.

---

## Requirements

### Clarifying Questions

The goal is to surface ambiguity early and get to a concrete spec. This mirrors the same process we use when clarifying requirements on a real project.

A reliable way to structure your questions is to cover four areas: what the core actions are, how errors should be handled, what the boundaries of the system are, and whether we need to plan for future extensions.

Here's how a conversation between you and the interviewer might go:

> **You:** "What are the core operations the system must support? Just making moves, or also handling game setup?"
> **Interviewer:** "Two players take turns submitting moves. The system validates each move, applies it if legal, and reports when the game ends."

Good. You've confirmed the main action. Now think about scope.

> **You:** "Should I implement the full FIDE ruleset, including castling, en passant, and draw by repetition?"
> **Interviewer:** "No. Focus on standard piece movement, check, checkmate, and stalemate. Treat the advanced rules as out of scope."

Now think about how the game ends.

> **You:** "What is the win condition? Do I need to implement full checkmate detection, or is capturing the king sufficient?"
> **Interviewer:** "Implement proper checkmate: the opponent is in check and has no legal move. Also detect stalemate."

> **You:** "Should pawn promotion be supported? If so, does the player choose the piece?"
> **Interviewer:** "Yes, support promotion. Auto-promote to queen for simplicity."

Now think about what happens when things go wrong.

> **You:** "How should illegal moves be handled? Does an illegal move end the game or just get rejected?"
> **Interviewer:** "Rejected. The player retries. The turn does not advance on a failed move."

Finally, check scope boundaries.

> **You:** "Is concurrency in scope? Could two requests arrive simultaneously for the same game?"
> **Interviewer:** "Single-threaded for now. You can mention where you would add locking at the end."

> **You:** "What is explicitly out of scope? Networking, authentication, timers?"
> **Interviewer:** "Yes, all of those. Focus on the in-process game logic."

Perfect. You've clarified scope and ruled out unnecessary complexity.

### Final Requirements

```
FINAL REQUIREMENTS

Requirements:
1. Two players (White and Black) take turns submitting moves.
2. White always moves first.
3. Each piece type enforces its own movement rules (Pawn, Rook, Knight, Bishop, Queen, King).
4. A move is illegal if: the piece does not belong to the current player, the destination
   is occupied by a friendly piece, the geometric move is invalid for the piece type,
   or the move would leave the moving player's king in check.
5. Illegal moves are rejected with a descriptive error; the turn does not advance.
6. Pawns that reach the last rank are automatically promoted to queens.
7. The game ends in checkmate when the current player is in check and has no legal move.
8. The game ends in stalemate (draw) when the current player is not in check but has
   no legal move.
9. No moves are accepted once the game is over.

Out of scope:
- Castling and en passant
- Draw by repetition, 50-move rule, insufficient material
- Interactive pawn promotion (auto-promotes to queen)
- Chess clocks and timed games
- Online networking, user accounts, authentication
- Move history export (PGN format)
- UI rendering
```

---

## Core Entities and Relationships

With a clear set of requirements in hand, the next step is figuring out what objects we need and how they interact.

Start by asking yourself: what are the main "things" in this problem? Look for nouns in your requirements and think about what responsibilities each one should have. Apply the filter: does this thing maintain changing state or enforce rules? If yes, it is a class. If it is just data attached to something else, it is a field.

> **A common mistake is putting all the logic inside Game, or trying to make Piece responsible for detecting check.** Good design means each class has a single, clear job. The Board manages grid state and spatial queries. The Game orchestrates turns and validates move legality. Each Piece type knows only its own movement geometry. Check detection lives on Board, not on any individual piece.

| Entity | Responsibility |
|---|---|
| **Game** | The orchestrator. Manages turn order, validates move legality (including check avoidance via simulate-then-undo), detects checkmate and stalemate. Does not know movement geometry or grid topology. |
| **Board** | Owns the 8x8 grid. Answers spatial queries: is a path clear, is a king in check, where is the king. Provides temporary mutation (ApplyMove / UndoMove) for legality simulation. Does not decide if a move is legal overall. |
| **Piece (interface)** | The Strategy interface. Each concrete type (pawn, rook, etc.) encodes its own geometric movement rules. Game and Board depend only on this interface, never on a concrete piece type. |
| **Pawn, Rook, Knight, Bishop, Queen, King** | Concrete Piece implementations. Each struct carries its color and implements IsValidMove for its own geometry. |
| **Player** | Simple data container: an ID and a color. No game logic lives here. |
| **Position** | Value object: row and column index. Carries no behavior beyond formatting. |
| **Move** | Value object: a from and to position, stored in move history. |

**Relationships:**

```
Game
  |-- has 1 Board
  |-- has 2 Players
  |-- currentTurn: Color

Board
  |-- has 8x8 grid of Piece (nil = empty)
  |-- IsPathClear(from, to)
  |-- IsInCheck(color)
  |-- ApplyMove / UndoMove

Piece (interface)   <-- Strategy Pattern
  |-- IsValidMove(from, to, board)
  |-- implemented by: pawn, rook, knight, bishop, queen, king

NewPiece(type, color)  <-- Factory Pattern
  |-- returns Piece interface (conceals concrete type from callers)
```

The main extensibility point is the `Piece` interface. Callers (Game, Board) depend only on this interface, never on a concrete piece type. Adding a new piece requires only a new struct and one new case in `NewPiece`.

---

## Class Design

I recommend starting with a top-down approach. Begin by designing `Game` first since it's the orchestrator and primary entry point. Once we've defined `Game`'s interface, work your way down to `Board`, `Piece`, and the value objects. This keeps us focused on the public API instead of getting lost in implementation details.

For each entity, we'll derive both the state and the behavior (methods) directly from the final set of requirements.

### Game

`Game` is the orchestration layer. External code should interact with the game only through this class: creating a new game, asking whose turn it is, making a move, and checking whether the game is over.

You can derive almost everything about `Game` directly from the final requirements. During the interview, revisit the requirements and ask: "What does Game need to remember to enforce this?"

| Requirement | What `Game` must track |
|---|---|
| "Two players take turns" | The two players and whose turn it is |
| "The game ends in checkmate or stalemate" | The current game status |
| "No moves accepted once the game is over" | The current game status (same field) |
| "Pawn promotion" | Nothing extra in state -- handled procedurally in MakeMove |
| Move history for future extensions | An append-only log of committed moves |

Let's weigh options for the game status field.

---

**Bad Solution: Boolean Flags for Game Status**

```go
// BAD: two booleans to represent state
isOver    bool
hasWinner bool
```

This is fragile. `isOver == true` and `hasWinner == false` means draw. But the moment you want to distinguish WhiteWon from BlackWon, you need a third boolean. Valid state combinations multiply. The compiler cannot stop you from setting `hasWinner = true` while `isOver = false`. You're managing an implicit state machine with no enforcement.

**Great Solution: GameStatus Enum**

```go
type GameStatus int

const (
    InProgress GameStatus = iota
    WhiteWon
    BlackWon
    Draw
)
```

Every valid state is explicit. Adding a new outcome (e.g., Abandoned, TimedOut) is one new constant. Invalid combinations are impossible to represent.

---

Next, look at what the outside world needs to do. Every method on `Game` should correspond to a concrete need.

| Need from requirements | Method on `Game` |
|---|---|
| "Two players take turns submitting moves" | `MakeMove(from, to Position) error` -- the core action |
| "The turn does not advance on a failed move" | Handled inside MakeMove -- not a separate method |
| "Reject moves once the game is over" | Checked at the top of MakeMove using `Status` |
| Caller needs to know whose turn it is | `CurrentPlayer() *Player` |
| Caller needs to render the board | `PrintBoard()` |
| Caller needs to display the outcome | `StatusString() string` |

> `hasAnyValidMove` is a private helper -- it is not part of the public API because callers never need to call it directly. It exists to serve checkmate and stalemate detection inside MakeMove.

```
GAME

class Game:
    - board:       *Board          // private: all board access goes through Game's methods
    - players:     [2]*Player      // private: exposed safely via CurrentPlayer()
    - currentTurn: Color           // private: advances only on legal moves
    + Status:      GameStatus      // public: callers check InProgress vs WhiteWon vs Draw
    + MoveHistory: []Move          // public: callers may read history; Game owns appending

    + NewGame() *Game
    + MakeMove(from, to Position) error
    + CurrentPlayer() *Player
    + PrintBoard()
    + StatusString() string
    - hasAnyValidMove(color Color) bool   // private helper: checkmate and stalemate detection
```

`MakeMove` is the only method that mutates game state. All other public methods are read-only. `board` and `players` are private because callers have no business reading grid squares or player structs directly -- they interact through `MakeMove`, `CurrentPlayer`, and `PrintBoard`.

### Board

`Board` owns the grid and all spatial operations. It answers "is this path clear?" and "is this king in check?" but it does not decide whether a move is legal overall -- that is `Game`'s job.

| Requirement | What `Board` must track |
|---|---|
| "8x8 board with pieces" | A fixed-size grid: `[8][8]Piece` (nil means empty) |
| "Path clearance for sliding pieces" | Enough information to scan between two squares |
| "Check detection" | The position of every piece (the grid already holds this) |
| "Temporary mutation for legality simulation" | No extra state -- ApplyMove / UndoMove operate on the grid |

The `ApplyMove / UndoMove` pair is a key design decision. `Game` applies a hypothetical move, checks for self-check via `IsInCheck`, then undoes the mutation if the move is illegal. This avoids copying the entire board on every legality check.

| Need from requirements | Method on `Board` |
|---|---|
| "Read piece at a position" | `GetPiece(pos Position) Piece` |
| "Pawn promotion (write piece)" | `SetPiece(pos Position, piece Piece)` |
| "Validate positions are on the board" | `IsInBounds(pos Position) bool` |
| "Sliding piece path clearance" | `IsPathClear(from, to Position) bool` |
| "Check detection needs king location" | `FindKing(color Color) Position` |
| "The move would leave the king in check" | `IsInCheck(color Color) bool` |
| "Simulate a move for legality testing" | `ApplyMove(from, to Position)` |
| "Restore after a failed simulation" | `UndoMove(from, to Position, fromPiece, toPiece Piece)` |
| "Render the board" | `Print()` |

> **`squares` is private.** No code outside this package can reach into the grid directly. Within the package, `Game.hasAnyValidMove` reads `squares` directly for iteration (same-package access in Go), but all writes go through `ApplyMove` and `UndoMove`, so mutation is always controlled. If we later change `[8][8]Piece` to a flat `[]Piece` for performance, every external caller is unaffected.

```
BOARD

class Board:
    - squares: [8][8]Piece      // private: all cell access goes through Board methods

    + NewBoard() *Board
    + GetPiece(pos) Piece
    + SetPiece(pos, piece)
    + IsInBounds(pos) bool
    + IsPathClear(from, to) bool
    + FindKing(color) Position
    + IsInCheck(color) bool
    + ApplyMove(from, to)
    + UndoMove(from, to, fromPiece, toPiece)
    + Print()
```

`Board` encapsulates all grid math and check detection. `Game` doesn't know how to scan for attacking pieces -- it just calls `IsInCheck` and interprets the result.

### Piece (Strategy Pattern)

`Piece` is the Strategy interface. Each concrete type encodes one piece's geometric movement rules. `Game` and `Board` depend only on this interface -- never on `*pawn` or `*queen`.

**Why Strategy here instead of a type switch?**

The bad alternative is a single function with a type switch:

---

**Bad Solution: Type Switch for Move Validation**

```go
// BAD: adding a new piece type means editing this function
func isValidMove(pt PieceType, from, to Position, board *Board) bool {
    if pt == Pawn {
        // pawn logic
    } else if pt == Rook {
        // rook logic
    } else if pt == Bishop {
        // bishop logic
    }
    // etc.
}
```

Every new piece type requires modifying this function. It is not closed for modification. The function grows indefinitely, and callers that inspect piece type must also be updated.

**Great Solution: Piece Interface (Strategy Pattern)**

```go
type Piece interface {
    Color() Color
    Type() PieceType
    IsValidMove(from, to Position, board *Board) bool
    Symbol() string
}
```

Each concrete type carries its own `IsValidMove`. Adding a new piece (e.g., Amazon = Queen plus Knight movement) requires only a new struct and one new case in `NewPiece`. No existing file changes.

---

`NewPiece` is a **Factory**: callers never construct concrete piece types directly. This keeps all concrete types unexported and swappable.

```
PIECE (interface)

interface Piece:
    + Color() Color
    + Type() PieceType
    + IsValidMove(from, to Position, board *Board) bool
    + Symbol() string
```

```
NEWPIECE (factory)

func NewPiece(pt PieceType, color Color) Piece:
    switch pt:
        PawnType   -> return &pawn{color}
        RookType   -> return &rook{color}
        KnightType -> return &knight{color}
        BishopType -> return &bishop{color}
        QueenType  -> return &queen{color}
        KingType   -> return &king{color}
```

**Provided implementations:**

| Struct | Movement geometry |
|---|---|
| `pawn` | Forward 1, forward 2 from starting row, diagonal capture only |
| `rook` | Same rank or file, path must be clear |
| `knight` | L-shape (2+1), jumps over pieces |
| `bishop` | Same diagonal, path must be clear |
| `queen` | Rook plus bishop (rank, file, or diagonal), path must be clear |
| `king` | One square in any direction |

The queen deliberately reuses the path-clear logic rather than inheriting from rook or bishop. Composition over inheritance: changing the rook struct never silently affects the queen.

### Player

`Player` represents one participant. From the requirements, the system only needs two things: an identity and a color.

| Requirement | What `Player` must track |
|---|---|
| "Two players take turns" | An ID so Game can display whose turn it is |
| "Each piece belongs to a player" | The color associated with that player |

```
PLAYER

class Player:
    + ID:    string
    + Color: Color
    // No methods. Game reads ID and Color directly.
```

`Player` stays deliberately simple. All game flow, move validation, and win logic belong in `Game` and `Piece`. A common mistake is adding `SubmitMove()` to `Player` -- the moment you do that, `Player` needs access to `Board` and `Game` state, and it becomes tangled with the whole system.

### Position and Move (Value Objects)

`Position` and `Move` are value structs with no game logic. Keeping them free of rules prevents circular dependencies: they can be used in every layer without import cycles.

```
VALUE OBJECTS

struct Position:
    + Row: int
    + Col: int
    + String() string    // for error messages

struct Move:
    + From: Position
    + To:   Position
    // No methods. Game owns appending to MoveHistory.
```

### Final Class Design

With clear class boundaries established, here's how the pieces work together: `Game` orchestrates the entire flow by validating whose turn it is, checking piece ownership, delegating geometric validation to each `Piece`, simulating the move on `Board` to detect self-check, and then detecting checkmate or stalemate. `Board` owns the grid and all spatial queries. Each `Piece` type knows only its own movement geometry. `Player` holds identity data.

```
FINAL CLASS DESIGN

class Game:
    - board:       *Board
    - players:     [2]*Player
    - currentTurn: Color
    + Status:      GameStatus      // InProgress, WhiteWon, BlackWon, Draw
    + MoveHistory: []Move

    + NewGame() *Game
    + MakeMove(from, to Position) error
    + CurrentPlayer() *Player
    + PrintBoard()
    + StatusString() string
    - hasAnyValidMove(color Color) bool

class Board:
    - squares: [8][8]Piece         // nil = empty square

    + NewBoard() *Board
    + GetPiece(pos) Piece
    + SetPiece(pos, piece)
    + IsInBounds(pos) bool
    + IsPathClear(from, to) bool
    + FindKing(color) Position
    + IsInCheck(color) bool
    + ApplyMove(from, to)
    + UndoMove(from, to, fromPiece, toPiece)
    + Print()

interface Piece:
    + Color() Color
    + Type() PieceType
    + IsValidMove(from, to Position, board *Board) bool
    + Symbol() string

// Concrete types: pawn, rook, knight, bishop, queen, king
// All unexported. Callers receive only the Piece interface via NewPiece.

class Player:
    + ID:    string
    + Color: Color

enum GameStatus:
    InProgress
    WhiteWon
    BlackWon
    Draw

enum Color:
    White
    Black

enum PieceType:
    PawnType, RookType, KnightType, BishopType, QueenType, KingType
```

`Game` stays focused on turn rules, legality sequencing, and terminal detection. `Board` stays focused on grid state and spatial queries. `Piece` implementations stay focused on movement geometry. No class does two jobs.

---

## Implementation

With the core classes defined, the next step is walking through how each method actually behaves. For each method, follow a consistent pattern:

1. **Define the core logic** -- the happy path that fulfills the requirement.
2. **Consider edge cases** -- what can go wrong? Invalid inputs, illegal states, boundary conditions.

The most interesting methods to implement are `MakeMove`, `IsInCheck`, `hasAnyValidMove`, and `Pawn.IsValidMove`, since they encapsulate the game's most complex logic.

### Game

For `Game`, the core method is `MakeMove`. It encapsulates the entire validation and state-transition sequence.

**Core logic:**
1. Reject if the game is already over (status is not InProgress).
2. Reject if either position is out of bounds.
3. Reject if from equals to.
4. Reject if no piece exists at from.
5. Reject if the piece at from does not belong to the current player.
6. Reject if the destination holds a friendly piece.
7. Reject if the piece's `IsValidMove` returns false (geometric check).
8. Simulate: call `board.ApplyMove`, then `board.IsInCheck` for the current player. If in check, call `board.UndoMove` and reject. The board is restored as if nothing happened.
9. Auto-promote the pawn if it reached the last rank.
10. Append to MoveHistory.
11. Check opponent status: if in check and `hasAnyValidMove` returns false, set WhiteWon or BlackWon. If not in check and `hasAnyValidMove` returns false, set Draw (stalemate).
12. Advance currentTurn to the opponent.

**Edge cases (reject before touching state):**
- Game is already over -- return error immediately at step 1.
- Moving a pinned piece (causes self-check) -- caught by step 8.
- Moving the king into an attacked square -- caught by step 8 (IsInCheck checks the king's new position after ApplyMove).
- Pawn promotion on the same move that causes checkmate -- promotion happens (step 9) before checkmate detection (step 11), so the new queen's power is included in the check evaluation.

> **All validation runs before any state is mutated.** Steps 1 through 7 are pure checks. Only after all pre-conditions pass does the board get temporarily mutated at step 8. If that simulation reveals self-check, the board is fully restored. This means a failed move leaves the entire game state unchanged -- no partial mutations ever persist.

```
MAKEMOVE

MakeMove(from, to):
    if Status != InProgress: return error("game is already over")
    if not board.IsInBounds(from, to): return error("position out of bounds")
    if from == to: return error("from and to are identical")

    piece = board.GetPiece(from)
    if piece == nil: return error("no piece at from")
    if piece.Color() != currentTurn: return error("wrong player's piece")

    dest = board.GetPiece(to)
    if dest != nil and dest.Color() == currentTurn: return error("cannot capture own piece")
    if not piece.IsValidMove(from, to, board): return error("invalid move for this piece")

    board.ApplyMove(from, to)
    if board.IsInCheck(currentTurn):
        board.UndoMove(from, to, piece, dest)
        return error("move leaves king in check")

    if pawn reached last rank: board.SetPiece(to, NewPiece(QueenType, currentTurn))
    MoveHistory.append(Move{from, to})

    opponent = currentTurn.Opponent()
    if board.IsInCheck(opponent) and not hasAnyValidMove(opponent):
        Status = winner(currentTurn)   // checkmate
    else if not hasAnyValidMove(opponent):
        Status = Draw                  // stalemate

    currentTurn = opponent
    return nil
```

We'll want to talk through each decision and weigh alternatives:

- Have `MakeMove` throw an exception instead of returning an error on invalid moves. This can work in some languages, but in Go, returning an error forces callers to handle failure explicitly. If unsure, ask your interviewer.
- Have the king's IsValidMove also check for attacked squares. This is tempting but wrong: it creates a circular dependency (`king.IsValidMove` calling `board.IsInCheck` which calls `IsValidMove` for all opponent pieces). The simulate-then-check approach in `MakeMove` is cleaner and avoids this cycle.

### Board

For `Board`, the most interesting method to walk through is `IsInCheck`. `ApplyMove` and `UndoMove` are intentionally simple two-line operations -- their design significance is the ordering in which `MakeMove` calls them, which is covered in the Game section above.

**Core logic for `IsInCheck`:**
1. Find the king's position using `FindKing(color)`.
2. If the king is not found (captured), return false immediately as a defensive guard.
3. For each opponent piece on the board, call its `IsValidMove` with the king's position as the destination.
4. If any `IsValidMove` returns true, the king is in check.

**Edge cases:**
- Pawn attacks the king diagonally: the pawn's `IsValidMove` checks `dest != nil and dest.Color() != pawn.Color()`. Since the king occupies the destination and is an opponent, this correctly returns true.
- Rook or bishop path blocked by an intermediate piece: `IsPathClear` catches this.
- King not found: `FindKing` returns (-1,-1) and `IsInCheck` returns false. This should not occur in a valid game because checkmate is detected before the king is captured, but the guard prevents a panic.

> **IsInCheck reuses each Piece's own IsValidMove instead of implementing separate attack-detection logic.** This means pawn diagonal attacks, knight jumps, and sliding-piece path clearance are all handled correctly by the same code that validates moves. There's one source of truth for geometric rules, and it lives on each Piece -- not duplicated inside Board.

```
ISINCHECK

IsInCheck(color):
    kingPos = FindKing(color)
    if kingPos == (-1,-1): return false     // defensive guard: king not found

    opponent = color.Opponent()
    for each square in board:
        piece = GetPiece(square)
        if piece != nil and piece.Color() == opponent:
            if piece.IsValidMove(square, kingPos, board):
                return true
    return false
```

We'll want to talk through the alternative: maintaining a precomputed attack map (a bitboard or set of attacked squares) updated after each move. This is what production chess engines use. For an interview, the full rescan is simpler, correct, and far easier to explain and verify. Mention the O(pieces x 64) cost and note that the precomputed approach would be a performance optimization, not a correctness improvement.

### Game

For `hasAnyValidMove`, the method systematically tries every piece and every destination square, using the same simulate-then-undo pattern as MakeMove.

**Core logic:**
1. For each piece of the given color on the board:
2. For each of the 64 possible destination squares:
3. Skip if the destination holds a friendly piece.
4. Skip if `piece.IsValidMove` returns false (geometry).
5. Simulate: `ApplyMove`, check `IsInCheck`, `UndoMove`.
6. If `IsInCheck` is false after the simulation, a legal move exists -- return true immediately.
7. If no legal move is found after all combinations, return false.

**Edge cases:**
- King can capture the attacking piece: included because the king's `IsValidMove` allows one-square moves, and step 5 confirms the destination is not still attacked after the capture.
- All moves leave the king in check (double check): all simulations return inCheck=true; the method returns false.

```
HASANYVALIDMOVE

hasAnyValidMove(color):
    for each square with a piece of color:
        from = square
        for each destination in [0..7][0..7]:
            dest = board.GetPiece(destination)
            if dest != nil and dest.Color() == color: skip
            if not piece.IsValidMove(from, destination, board): skip

            board.ApplyMove(from, destination)
            inCheck = board.IsInCheck(color)
            board.UndoMove(from, destination, piece, dest)

            if not inCheck: return true
    return false
```

This is the most expensive operation in the system: O(pieces x 64 x board-scan-for-check). For an interview, this is correct and acceptable. Mention that a production engine would maintain incremental attack maps.

### Piece

For `Piece` implementations, the pawn is the most complex because its capture direction differs from its advance direction, and it has a conditional two-square first move.

**Core logic for `Pawn.IsValidMove`:**
1. Determine direction: -1 (toward row 0) for White, +1 (toward row 7) for Black.
2. Determine starting row: 6 for White, 1 for Black.
3. Forward one square (same column): allowed only if destination is empty.
4. Forward two squares (same column, from starting row): allowed only if both intermediate and destination squares are empty.
5. Diagonal one square: allowed only if destination holds an opponent piece. An empty diagonal is never valid (en passant is out of scope).
6. Any other combination: return false.

**Edge cases:**
- Pawn tries to advance forward but destination is blocked: returns false (the empty-destination check catches this).
- Pawn on starting row tries to move two squares but intermediate square is occupied: the intermediate check catches this.
- Pawn attacks the opponent king diagonally during `IsInCheck`: works correctly because the king's presence satisfies `dest != nil and dest.Color() != pawn.Color()`.

> **The pawn is the only piece where capture direction differs from advance direction.** All other pieces can both advance to and capture at any reachable destination. The pawn's forward squares must be empty; its diagonal squares must be occupied by an opponent. These two conditions are checked independently, not combined.

```
PAWNISVALIDMOVE

pawn.IsValidMove(from, to, board):
    dir = -1 if White else +1
    startRow = 6 if White else 1
    rowDiff = to.Row - from.Row
    colDiff = to.Col - from.Col
    dest = board.GetPiece(to)

    if rowDiff == dir and colDiff == 0:
        return dest == nil                                // forward 1: destination must be empty

    if rowDiff == 2*dir and colDiff == 0 and from.Row == startRow:
        mid = {from.Row + dir, from.Col}
        return dest == nil and board.GetPiece(mid) == nil // forward 2: both squares empty

    if rowDiff == dir and abs(colDiff) == 1:
        return dest != nil and dest.Color() != pawn.Color // diagonal: must capture opponent

    return false
```

An alternative: implement en passant by adding an `enPassantTarget Position` field to `Game` and passing it into `Pawn.IsValidMove`. This is intentionally out of scope, but naming where the state would live and which class would change shows strong design thinking.

---

## Verification

Let's trace Scholar's Mate -- the fastest checkmate sequence in chess -- to verify state transitions, rejection, and checkmate detection work correctly.

```
CHESS TRACE

Initial state:
  Standard starting position. White moves first.
  currentTurn = White. Status = InProgress.
```

**Move 1: White e2 to e4 (pawn advance)**
```
  Piece at e2=(6,4): White pawn. Destination e4=(4,4): empty.
  IsValidMove: rowDiff=-2, colDiff=0, from.Row==6 (startRow),
    intermediate e3=(5,4) empty, dest empty. Valid.
  ApplyMove. IsInCheck(White): false. Committed.
  Opponent (Black) has valid moves. currentTurn = Black.
```

**Move 2: Black e7 to e5 (pawn advance)**
```
  Piece at e7=(1,4): Black pawn. Destination e5=(3,4): empty.
  IsValidMove: rowDiff=+2, colDiff=0, from.Row==1 (startRow),
    intermediate e6=(2,4) empty. Valid.
  Committed. currentTurn = White.
```

**Move 3: White f1 to c4 (bishop develops)**
```
  Piece at f1=(7,5): White bishop. Destination c4=(4,2): empty.
  IsValidMove: |rowDiff|=3, |colDiff|=3, diagonal.
    IsPathClear: (6,4)=e2 empty after pawn moved, (5,3)=d3 empty. Clear.
  Committed. currentTurn = Black.
```

**Move 4: Black b8 to c6 (knight develops)**
```
  Piece at b8=(0,1): Black knight. Destination c6=(2,2): empty.
  IsValidMove: |rowDiff|=2, |colDiff|=1, L-shape. Knight jumps. Valid.
  Committed. currentTurn = White.
```

**Move 5 (rejected): White c1 to e3 -- d2 pawn blocks the diagonal**
```
  Piece at c1=(7,2): White bishop. Destination e3=(5,4): empty.
  IsValidMove: |rowDiff|=2, |colDiff|=2, diagonal.
    IsPathClear: intermediate (6,3)=d2 holds White pawn. NOT clear.
  REJECTED: "Bishop cannot move from (7,2) to (5,4)".
  currentTurn stays White.
```

**Move 5 retry: White d1 to h5 (queen develops)**
```
  Piece at d1=(7,3): White queen. Destination h5=(3,7): empty.
  IsValidMove: |rowDiff|=4, |colDiff|=4, diagonal.
    IsPathClear: (6,4),(5,5),(4,6) all empty. Clear.
  Committed. currentTurn = Black.
```

**Move 6: Black g8 to f6 (knight -- blunder)**
```
  Piece at g8=(0,6): Black knight. Destination f6=(2,5): empty.
  IsValidMove: |rowDiff|=2, |colDiff|=1, L-shape. Valid.
  Committed. currentTurn = White.
```

**Move 7: White h5 to f7 (Scholar's Mate)**
```
  Piece at h5=(3,7): White queen. Destination f7=(1,5): Black pawn (opponent -- legal capture).
  IsValidMove: |rowDiff|=2, |colDiff|=2, diagonal.
    IsPathClear: intermediate (2,6)=g6 empty. Clear.
  ApplyMove: queen at (1,5). IsInCheck(White): false. Committed.

  No pawn promotion triggered (queen, not pawn).

  IsInCheck(Black):
    FindKing(Black) = e8=(0,4).
    White queen at (1,5): IsValidMove((1,5), (0,4), board)?
      rowDiff=-1, colDiff=-1, diagonal 1 step. Valid. Black is in check.

  hasAnyValidMove(Black)?
    King at (0,4) tries (0,3)=d8: holds Black queen. Friendly -- skip.
    King at (0,4) tries (0,5)=f8: holds Black bishop. Friendly -- skip.
    King at (0,4) tries (1,4)=e7: simulate. Queen at (1,5) covers (1,4) horizontally. InCheck=true.
    King at (0,4) tries (1,3)=d7: simulate. Queen at (1,5) covers (1,3) on the same rank. InCheck=true.
    King at (0,4) tries (1,5)=f7: captures the queen. Simulate.
      White bishop at (4,2) covers (1,5) via diagonal (3,3),(2,4). InCheck=true.
    Black knight at (2,2): no L-move reaches a square that interposes on a 1-step check.
    Black knight at (2,5): no L-move reaches a square that interposes.
    All other Black pieces: either geometrically blocked or leave king in check.
    Returns false.

  IsInCheck=true and hasAnyValidMove=false: Status = WhiteWon.

Final state:
  a b c d e f g h
8 r . b q k b . r 8
7 p p p p . Q p p 7
6 . . n . . n . . 6
5 . . . . p . . . 5
4 . . B . P . . . 4
3 . . . . . . . . 3
2 P P P P . P P P 2
1 R N B . K . N R 1
```

This trace verifies:

- Rejected move (step 5) did not advance the turn -- White retried on the same turn. ✓
- Blocked path rejection: the c1-e3 move was correctly rejected because `IsPathClear` caught the d2 pawn blocking the diagonal. The simulate-then-undo pattern was not involved. ✓
- Self-check detection: the simulate-then-undo pattern correctly caught that the Black king could not capture the queen on f7 because the White bishop on c4 covered that square. ✓
- Checkmate detection: `hasAnyValidMove` correctly evaluated king captures, interpositions, and all adjacent squares. ✓
- Pawn geometric rules: both two-square advances (e2-e4, e7-e5) validated correctly with intermediate-square checks. ✓
- Factory correctly placed all 32 pieces in the standard starting position. ✓

> **It's important to verify, but you don't need to write out all the states like this.** Check with your interviewer, but verbally going over some test cases is usually enough. The goal is to catch logical errors -- like the king-capture-the-queen simulation -- before your interviewer finds them.

---

## Extensibility

If time allows, interviewers will sometimes add small twists to test whether your design can evolve cleanly. You typically won't need to fully implement these changes -- just explain how your classes would adapt.

The depth and quantity of extensibility follow-ups correlate with the candidate's target level. Junior candidates often won't get any; mid-level may get one or two; senior candidates may be asked to go into more depth.

### 1. "How would you add castling?"

Castling is a special king move: the king moves two squares toward a rook and the rook jumps to the other side. `King.IsValidMove` gains a clause allowing two-square moves when the rook and king are both unmoved and the path is clear. `Board` needs an atomic two-piece move method (or `MakeMove` applies two `ApplyMove` calls when castling is detected). `Game.MakeMove` needs to call that two-piece application instead of the standard one when the castling clause fires. The pawn, bishop, queen, and all other pieces do not change.

### 2. "How would you add en passant?"

En passant requires knowing the previous move: a pawn can capture an adjacent pawn that just moved two squares. Add an `enPassantTarget Position` field to `Game`. After a pawn double-advance is committed in `MakeMove`, set this field to the skipped square. `Pawn.IsValidMove` receives the board, which can expose `EnPassantTarget()`, or the target is passed as extra context. `Game.MakeMove` removes the captured pawn from its original square (not from the destination) when an en passant capture is detected. No other piece type changes.

### 3. "How would you add draw by threefold repetition?"

The `MoveHistory` slice already stores all moves. Add a Zobrist hash (or a canonical board-state string) to a frequency map in `Game`. After each committed move, compute the hash and increment its count. If the count reaches 3, set `Status = Draw`. Only `Game` changes. `Board` and `Piece` do not change.

### 4. "How would you support user-selected pawn promotion?"

Currently `MakeMove` auto-promotes to queen. To support user choice, change `MakeMove` to return a sentinel (e.g., a `PromotionRequired` error type or a secondary return value) when a pawn reaches the last rank without promoting. Add a new method `ConfirmPromotion(pt PieceType) error` that completes the promotion. Only `Game` changes. `Board.SetPiece` already supports writing any piece type.

### 5. "How would you add an AI player?"

Define an interface: `type PlayerAgent interface { ChooseMove(game *Game) (from, to Position) }`. Human and AI both implement it. `Game` holds `[2]PlayerAgent` instead of `[2]*Player`. The minimax or alpha-beta logic lives in an `AIPlayer` struct; it calls `game.hasAnyValidMove` and `board.IsInCheck` as read-only queries. `Game.MakeMove`, `Board`, and `Piece` do not change -- the bot is just a different source of `(from, to)` pairs passed into the same `MakeMove` method.

### 6. "How would you add a chess clock (time control)?"

Wrap `Game` in a `TimedGame` struct that holds two countdowns and a ticker. On each call to `MakeMove`, the wrapper starts the opponent's clock and stops the current player's clock. `TimedGame` delegates to `Game.MakeMove` for all move logic. `Game` itself does not change -- timing is a cross-cutting concern that belongs in a wrapper, not in the game logic.

---

## What is Expected at Each Level

### Junior

At the junior level, I'm checking whether you can decompose the problem into logical pieces and implement a working game. You should identify that you need something to represent the board, something to represent pieces, and something to orchestrate turns. Defining a `Piece` interface with `IsValidMove` is the key signal -- even if your concrete implementations are incomplete. Your `MakeMove` should handle the happy path (turn check, friendly-fire check, geometric validity) and produce a board that renders correctly. Check detection and checkmate are often incomplete at this level, but the design should leave room for them without a full rewrite. If you can play a legal game from start to finish and correctly reject clearly invalid moves, you're doing well.

### Mid-level

For mid-level candidates, I expect full check detection using the simulate-then-IsInCheck approach and a clear explanation of why a simple "do not move into an attacked square" rule is insufficient for pinned pieces. You should apply the Strategy pattern for `Piece` without prompting and name the Open/Closed benefit. Handle at least three edge cases: pinned pieces, pawn promotion, and stalemate versus checkmate. The `hasAnyValidMove` method should correctly use the simulate-then-undo pattern rather than just scanning geometric moves. You should also identify where a mutex would be placed if the game were accessed concurrently and explain why the simulate-then-undo pattern is not thread-safe without a lock protecting the entire `MakeMove` sequence.

### Senior

Senior candidates drive the requirements conversation and explicitly scope out castling and en passant before writing a line of code. They explain the apply-undo pattern, name its limitation (not thread-safe, requires careful ordering so promotion happens before checkmate detection), and can fix both issues if asked. They answer all extensibility questions in under 60 seconds each by pointing to a specific method or struct. They discuss the performance characteristics of `hasAnyValidMove` (O(pieces x destinations x check-cost)) and note that a production engine would use incremental attack maps rather than full re-scans. They proactively note why all concrete piece types are unexported, why `Status` is an enum rather than boolean flags, and why `board` and `players` are private in `Game`. Strong senior candidates often finish early and can discuss how the design changes for networked multiplayer or time controls.

---

## Class Diagram

```mermaid
classDiagram
    class Piece {
        <<interface>>
        +Color() Color
        +Type() PieceType
        +IsValidMove(from Position, to Position, board Board) bool
        +Symbol() string
    }
    class pawn {
        -color Color
        +Color() Color
        +Type() PieceType
        +IsValidMove(from Position, to Position, board Board) bool
        +Symbol() string
    }
    class rook {
        -color Color
        +Color() Color
        +Type() PieceType
        +IsValidMove(from Position, to Position, board Board) bool
        +Symbol() string
    }
    class knight {
        -color Color
        +Color() Color
        +Type() PieceType
        +IsValidMove(from Position, to Position, board Board) bool
        +Symbol() string
    }
    class bishop {
        -color Color
        +Color() Color
        +Type() PieceType
        +IsValidMove(from Position, to Position, board Board) bool
        +Symbol() string
    }
    class queen {
        -color Color
        +Color() Color
        +Type() PieceType
        +IsValidMove(from Position, to Position, board Board) bool
        +Symbol() string
    }
    class king {
        -color Color
        +Color() Color
        +Type() PieceType
        +IsValidMove(from Position, to Position, board Board) bool
        +Symbol() string
    }
    class Board {
        -squares [8][8]Piece
        +GetPiece(pos Position) Piece
        +SetPiece(pos Position, piece Piece)
        +IsInBounds(pos Position) bool
        +IsPathClear(from Position, to Position) bool
        +FindKing(color Color) Position
        +IsInCheck(color Color) bool
        +ApplyMove(from Position, to Position)
        +UndoMove(from Position, to Position, fromPiece Piece, toPiece Piece)
        +Print()
    }
    class Game {
        -board Board
        -players [2]Player
        -currentTurn Color
        +Status GameStatus
        +MoveHistory []Move
        +MakeMove(from Position, to Position) error
        +CurrentPlayer() Player
        +PrintBoard()
        +StatusString() string
        -hasAnyValidMove(color Color) bool
    }
    class Player {
        +ID string
        +Color Color
    }
    class Position {
        +Row int
        +Col int
    }
    class Move {
        +From Position
        +To Position
    }
    pawn --|> Piece
    rook --|> Piece
    knight --|> Piece
    bishop --|> Piece
    queen --|> Piece
    king --|> Piece
    Board "1" *-- "0..*" Piece : squares
    Game "1" *-- "1" Board : board
    Game "1" *-- "2" Player : players
```

---

## Complete Implementation

### board.go
```go
// board.go - Board owns the 8x8 grid and all spatial operations.
// It knows where pieces are and whether paths are clear; it does not know
// whose turn it is or whether a move is legal -- that is Game's responsibility.
package main

import "fmt"

type Board struct {
	squares [8][8]Piece // nil means the square is empty
}

// NewBoard creates the standard chess starting position.
func NewBoard() *Board {
	b := &Board{}
	b.setup()
	return b
}

func (b *Board) setup() {
	// Back rank piece order follows standard chess layout.
	backRank := []PieceType{RookType, KnightType, BishopType, QueenType, KingType, BishopType, KnightType, RookType}
	for col, pt := range backRank {
		b.squares[0][col] = NewPiece(pt, Black)
		b.squares[7][col] = NewPiece(pt, White)
	}
	for col := 0; col < 8; col++ {
		b.squares[1][col] = NewPiece(PawnType, Black)
		b.squares[6][col] = NewPiece(PawnType, White)
	}
}

func (b *Board) GetPiece(pos Position) Piece {
	return b.squares[pos.Row][pos.Col]
}

func (b *Board) SetPiece(pos Position, piece Piece) {
	b.squares[pos.Row][pos.Col] = piece
}

func (b *Board) IsInBounds(pos Position) bool {
	return pos.Row >= 0 && pos.Row < 8 && pos.Col >= 0 && pos.Col < 8
}

// IsPathClear checks every square strictly between from and to.
// Assumes from and to lie on the same rank, file, or diagonal (the caller guarantees this).
// Used by sliding pieces (Rook, Bishop, Queen) but not by Knight, which jumps.
func (b *Board) IsPathClear(from, to Position) bool {
	rowDir := sign(to.Row - from.Row)
	colDir := sign(to.Col - from.Col)
	row := from.Row + rowDir
	col := from.Col + colDir
	for row != to.Row || col != to.Col {
		if b.squares[row][col] != nil {
			return false
		}
		row += rowDir
		col += colDir
	}
	return true
}

// FindKing locates the king of the given color. Called by IsInCheck on every move.
// Returns (-1,-1) only if the king has been captured, which signals game over.
func (b *Board) FindKing(color Color) Position {
	for row := 0; row < 8; row++ {
		for col := 0; col < 8; col++ {
			p := b.squares[row][col]
			if p != nil && p.Color() == color && p.Type() == KingType {
				return Position{row, col}
			}
		}
	}
	return Position{-1, -1}
}

// IsInCheck returns true if any opponent piece can legally capture the king of color.
// Each opponent piece's IsValidMove is called with kingPos as the destination;
// this correctly handles pawn diagonal attacks, knight jumps, and sliding-piece paths.
func (b *Board) IsInCheck(color Color) bool {
	kingPos := b.FindKing(color)
	if kingPos.Row == -1 {
		return false
	}
	opponent := color.Opponent()
	for row := 0; row < 8; row++ {
		for col := 0; col < 8; col++ {
			p := b.squares[row][col]
			if p != nil && p.Color() == opponent {
				if p.IsValidMove(Position{row, col}, kingPos, b) {
					return true
				}
			}
		}
	}
	return false
}

// ApplyMove moves the piece at from to to, overwriting any captured piece.
// The caller must save the captured piece before calling and restore it with UndoMove
// if the move turns out to be illegal (puts own king in check).
func (b *Board) ApplyMove(from, to Position) {
	b.squares[to.Row][to.Col] = b.squares[from.Row][from.Col]
	b.squares[from.Row][from.Col] = nil
}

// UndoMove reverses a previously applied move. Used by Game to test legality
// without permanently altering board state.
func (b *Board) UndoMove(from, to Position, fromPiece, toPiece Piece) {
	b.squares[from.Row][from.Col] = fromPiece
	b.squares[to.Row][to.Col] = toPiece
}

// Print renders the board with ranks (8..1) on the left and files (a..h) on top and bottom.
func (b *Board) Print() {
	fmt.Println("  a b c d e f g h")
	for row := 0; row < 8; row++ {
		fmt.Printf("%d ", 8-row)
		for col := 0; col < 8; col++ {
			p := b.squares[row][col]
			if p == nil {
				fmt.Print(". ")
			} else {
				fmt.Printf("%s ", p.Symbol())
			}
		}
		fmt.Printf("%d\n", 8-row)
	}
	fmt.Println("  a b c d e f g h")
}

func sign(n int) int {
	if n > 0 {
		return 1
	} else if n < 0 {
		return -1
	}
	return 0
}
```

### game.go
```go
// game.go - Game is the top-level orchestrator.
// It manages turn order, validates move legality (including check avoidance),
// and determines game-ending conditions. It delegates spatial questions to Board
// and movement geometry to Piece -- Game itself knows neither.
package main

import (
	"errors"
	"fmt"
)

type Game struct {
	board       *Board
	players     [2]*Player
	currentTurn Color // alternates after every legal move
	Status      GameStatus
	MoveHistory []Move
}

func NewGame() *Game {
	return &Game{
		board: NewBoard(),
		players: [2]*Player{
			{ID: "White", Color: White},
			{ID: "Black", Color: Black},
		},
		currentTurn: White,
		Status:      InProgress,
	}
}

func (g *Game) CurrentPlayer() *Player {
	return g.players[g.currentTurn]
}

// MakeMove is the single entry point for all player actions.
// Order of checks matters: validate first, simulate second, commit third.
// This prevents any state mutation on illegal moves.
func (g *Game) MakeMove(from, to Position) error {
	if g.Status != InProgress {
		return errors.New("game is already over")
	}
	if !g.board.IsInBounds(from) || !g.board.IsInBounds(to) {
		return fmt.Errorf("position out of bounds: %s -> %s", from, to)
	}
	if from == to {
		return fmt.Errorf("from and to positions are identical: %s", from)
	}

	piece := g.board.GetPiece(from)
	if piece == nil {
		return fmt.Errorf("no piece at %s", from)
	}
	if piece.Color() != g.currentTurn {
		return fmt.Errorf("%s piece at %s cannot move on %s's turn", piece.Color(), from, g.currentTurn)
	}

	dest := g.board.GetPiece(to)
	if dest != nil && dest.Color() == g.currentTurn {
		return fmt.Errorf("cannot capture own %s at %s", dest.Type(), to)
	}
	if !piece.IsValidMove(from, to, g.board) {
		return fmt.Errorf("%s cannot move from %s to %s", piece.Type(), from, to)
	}

	// Simulate the move; reject if the current player's king ends up in check.
	// This catches both moving a pinned piece and moving the king into an attacked square.
	g.board.ApplyMove(from, to)
	if g.board.IsInCheck(g.currentTurn) {
		g.board.UndoMove(from, to, piece, dest)
		return fmt.Errorf("move leaves %s king in check", g.currentTurn)
	}

	// Auto-promote pawn reaching the last rank to a queen (most common choice).
	if piece.Type() == PawnType {
		if (piece.Color() == White && to.Row == 0) || (piece.Color() == Black && to.Row == 7) {
			g.board.SetPiece(to, NewPiece(QueenType, piece.Color()))
		}
	}

	g.MoveHistory = append(g.MoveHistory, Move{from, to})

	// Check opponent status after the move is committed.
	opponent := g.currentTurn.Opponent()
	if g.board.IsInCheck(opponent) {
		if !g.hasAnyValidMove(opponent) {
			// Checkmate: opponent is in check with no legal escape.
			if g.currentTurn == White {
				g.Status = WhiteWon
			} else {
				g.Status = BlackWon
			}
		}
	} else if !g.hasAnyValidMove(opponent) {
		g.Status = Draw // stalemate: not in check but no legal moves
	}

	g.currentTurn = opponent
	return nil
}

// hasAnyValidMove returns true if the given color has at least one legal move.
// A legal move passes the piece's geometric check AND does not leave the
// moving side's king in check. This is used for checkmate and stalemate detection.
func (g *Game) hasAnyValidMove(color Color) bool {
	for row := 0; row < 8; row++ {
		for col := 0; col < 8; col++ {
			piece := g.board.squares[row][col]
			if piece == nil || piece.Color() != color {
				continue
			}
			from := Position{row, col}
			for toRow := 0; toRow < 8; toRow++ {
				for toCol := 0; toCol < 8; toCol++ {
					to := Position{toRow, toCol}
					dest := g.board.GetPiece(to)
					// Skip own-piece captures and geometrically invalid moves.
					if dest != nil && dest.Color() == color {
						continue
					}
					if !piece.IsValidMove(from, to, g.board) {
						continue
					}
					// Simulate to test self-check.
					g.board.ApplyMove(from, to)
					inCheck := g.board.IsInCheck(color)
					g.board.UndoMove(from, to, piece, dest)
					if !inCheck {
						return true
					}
				}
			}
		}
	}
	return false
}

// PrintBoard renders the current board state to stdout using algebraic notation.
func (g *Game) PrintBoard() {
	g.board.Print()
}

// StatusString returns a human-readable description of the current game result.
func (g *Game) StatusString() string {
	switch g.Status {
	case WhiteWon:
		return "White wins by checkmate"
	case BlackWon:
		return "Black wins by checkmate"
	case Draw:
		return "Draw by stalemate"
	default:
		return "In progress"
	}
}
```

### main.go
```go
// main.go - Composition root and demo.
// All dependencies are created and wired here. Everything else depends on interfaces
// or accepts injected dependencies -- this is the Dependency Injection principle.
package main

import "fmt"

// sq converts standard algebraic notation (e.g. 'e', 2) to an internal Position.
// col: 'a' = 0, 'b' = 1, ..., 'h' = 7
// row: chess rank 1 = array row 7, rank 8 = array row 0
func sq(col byte, rank int) Position {
	return Position{Row: 8 - rank, Col: int(col - 'a')}
}

func main() {
	game := NewGame()
	fmt.Println("=== Online Chess: Scholar's Mate Demo ===")
	fmt.Println("Demonstrates moves, rejection, retry, and checkmate detection.")
	fmt.Println()
	game.PrintBoard()
	fmt.Println()

	play := func(col1 byte, rank1 int, col2 byte, rank2 int, comment string) {
		from := sq(col1, rank1)
		to := sq(col2, rank2)
		player := game.CurrentPlayer()
		fmt.Printf("[%s] %c%d -> %c%d  (%s)\n", player.ID, col1, rank1, col2, rank2, comment)
		if err := game.MakeMove(from, to); err != nil {
			fmt.Printf("  REJECTED: %v\n\n", err)
		} else {
			fmt.Printf("  OK -- game status: %s\n\n", game.StatusString())
		}
	}

	// Turn 1 -- White: e2 -> e4 (pawn advances two squares from starting rank)
	play('e', 2, 'e', 4, "pawn advances two squares")

	// Turn 1 -- Black: e7 -> e5 (symmetric pawn response)
	play('e', 7, 'e', 5, "pawn advances two squares")

	// Turn 2 -- White: f1 -> c4 (bishop develops, aiming at the f7 weakness)
	play('f', 1, 'c', 4, "bishop develops toward f7")

	// Turn 2 -- Black: b8 -> c6 (knight develops)
	play('b', 8, 'c', 6, "knight develops")

	// Turn 3 -- White: tries c1 -> e3 but the d2 pawn blocks the diagonal path
	play('c', 1, 'e', 3, "INVALID: d2 pawn blocks diagonal path")

	// Turn 3 -- White retries: d1 -> h5 (queen swings out, threatening Qxf7#)
	play('d', 1, 'h', 5, "queen to h5, threatening checkmate on f7")

	// Turn 3 -- Black: g8 -> f6 (developing the knight -- this is a blunder)
	// Correct response is g7 -> g6 to push the queen back.
	play('g', 8, 'f', 6, "knight develops to f6 (blunder -- should play g6)")

	// Turn 4 -- White: h5 -> f7 (queen captures f7 pawn: Scholar's Mate)
	// The bishop on c4 covers e6; the queen on f7 covers d7, e7, e8 diagonal, and f8.
	// Black king cannot move to any adjacent square. Checkmate.
	play('h', 5, 'f', 7, "queen captures f7 -- Scholar's Mate")

	fmt.Println("=== Final Board ===")
	game.PrintBoard()
	fmt.Printf("\nResult: %s\n", game.StatusString())
}
```

### models.go
```go
// models.go - Value objects and enumerations shared across all layers.
// These types carry no game logic; they change only when the data model changes.
package main

import "fmt"

type Position struct {
	Row int
	Col int
}

func (p Position) String() string {
	return fmt.Sprintf("(%d,%d)", p.Row, p.Col)
}

type Color int

const (
	White Color = iota
	Black
)

func (c Color) String() string {
	if c == White {
		return "White"
	}
	return "Black"
}

// Opponent eliminates every if/else branch that switches between the two colors.
func (c Color) Opponent() Color {
	if c == White {
		return Black
	}
	return White
}

type PieceType int

const (
	PawnType PieceType = iota
	RookType
	KnightType
	BishopType
	QueenType
	KingType
)

func (pt PieceType) String() string {
	switch pt {
	case PawnType:
		return "Pawn"
	case RookType:
		return "Rook"
	case KnightType:
		return "Knight"
	case BishopType:
		return "Bishop"
	case QueenType:
		return "Queen"
	case KingType:
		return "King"
	default:
		return "Unknown"
	}
}

type GameStatus int

const (
	InProgress GameStatus = iota
	WhiteWon
	BlackWon
	Draw
)

// Player is a data container. Game rules live in Game and Piece, not here.
type Player struct {
	ID    string
	Color Color
}

// Move records a completed turn for history. Not used by game logic directly.
type Move struct {
	From Position
	To   Position
}
```

### piece.go
```go
// piece.go - Piece interface and all concrete piece types.
// Each piece encodes its own movement geometry (Strategy pattern).
// Adding a new piece type requires only a new struct here; Game and Board never change.
package main

// Piece is the Strategy interface for chess piece movement.
// IsValidMove checks only geometric rules. Bounds, turn ownership, self-capture,
// and self-check are all validated in Game.MakeMove before IsValidMove is called.
type Piece interface {
	Color() Color
	Type() PieceType
	// IsValidMove returns true if the piece can physically reach `to` from `from`
	// given the current board state (path clearance, capture direction for pawns).
	IsValidMove(from, to Position, board *Board) bool
	Symbol() string
}

// NewPiece is a Factory: callers never construct concrete piece types directly.
// This keeps the concrete types unexported and swappable.
func NewPiece(pt PieceType, color Color) Piece {
	switch pt {
	case PawnType:
		return &pawn{color: color}
	case RookType:
		return &rook{color: color}
	case KnightType:
		return &knight{color: color}
	case BishopType:
		return &bishop{color: color}
	case QueenType:
		return &queen{color: color}
	case KingType:
		return &king{color: color}
	default:
		return nil
	}
}

// --- pawn ---

type pawn struct{ color Color }

func (p *pawn) Color() Color    { return p.color }
func (p *pawn) Type() PieceType { return PawnType }
func (p *pawn) Symbol() string {
	if p.color == White {
		return "P"
	}
	return "p"
}

// Pawn movement is asymmetric: direction depends on color, and capture differs from advance.
// White moves toward row 0; black moves toward row 7.
func (p *pawn) IsValidMove(from, to Position, board *Board) bool {
	dir := -1    // white advances toward lower row indices
	startRow := 6 // white pawns start at row 6
	if p.color == Black {
		dir = 1
		startRow = 1
	}
	rowDiff := to.Row - from.Row
	colDiff := to.Col - from.Col
	dest := board.GetPiece(to)

	// Forward one square: destination must be empty.
	if rowDiff == dir && colDiff == 0 {
		return dest == nil
	}
	// Forward two squares from starting row: intermediate and destination must be empty.
	if rowDiff == 2*dir && colDiff == 0 && from.Row == startRow {
		mid := Position{from.Row + dir, from.Col}
		return dest == nil && board.GetPiece(mid) == nil
	}
	// Diagonal capture: destination must hold an opponent piece.
	if rowDiff == dir && abs(colDiff) == 1 {
		return dest != nil && dest.Color() != p.color
	}
	return false
}

// --- rook ---

type rook struct{ color Color }

func (r *rook) Color() Color    { return r.color }
func (r *rook) Type() PieceType { return RookType }
func (r *rook) Symbol() string {
	if r.color == White {
		return "R"
	}
	return "r"
}

func (r *rook) IsValidMove(from, to Position, board *Board) bool {
	if from.Row != to.Row && from.Col != to.Col {
		return false // must stay on the same rank or file
	}
	return board.IsPathClear(from, to)
}

// --- knight ---

type knight struct{ color Color }

func (k *knight) Color() Color    { return k.color }
func (k *knight) Type() PieceType { return KnightType }
func (k *knight) Symbol() string {
	if k.color == White {
		return "N"
	}
	return "n"
}

// Knight jumps in an L-shape and is the only piece that can skip over others.
func (k *knight) IsValidMove(from, to Position, board *Board) bool {
	rowDiff := abs(to.Row - from.Row)
	colDiff := abs(to.Col - from.Col)
	return (rowDiff == 2 && colDiff == 1) || (rowDiff == 1 && colDiff == 2)
}

// --- bishop ---

type bishop struct{ color Color }

func (b *bishop) Color() Color    { return b.color }
func (b *bishop) Type() PieceType { return BishopType }
func (b *bishop) Symbol() string {
	if b.color == White {
		return "B"
	}
	return "b"
}

func (b *bishop) IsValidMove(from, to Position, board *Board) bool {
	if abs(to.Row-from.Row) != abs(to.Col-from.Col) {
		return false // must move diagonally (equal row and column distance)
	}
	return board.IsPathClear(from, to)
}

// --- queen ---

type queen struct{ color Color }

func (q *queen) Color() Color    { return q.color }
func (q *queen) Type() PieceType { return QueenType }
func (q *queen) Symbol() string {
	if q.color == White {
		return "Q"
	}
	return "q"
}

// Queen combines rook and bishop movement rules, so its IsValidMove delegates to both checks.
func (q *queen) IsValidMove(from, to Position, board *Board) bool {
	rowDiff := abs(to.Row - from.Row)
	colDiff := abs(to.Col - from.Col)
	if from.Row == to.Row || from.Col == to.Col {
		return board.IsPathClear(from, to) // rook-like
	}
	if rowDiff == colDiff {
		return board.IsPathClear(from, to) // bishop-like
	}
	return false
}

// --- king ---

type king struct{ color Color }

func (k *king) Color() Color    { return k.color }
func (k *king) Type() PieceType { return KingType }
func (k *king) Symbol() string {
	if k.color == White {
		return "K"
	}
	return "k"
}

// King moves one square in any direction. Whether the destination is attacked
// is checked by Game.MakeMove via simulate-then-IsInCheck, not here.
func (k *king) IsValidMove(from, to Position, board *Board) bool {
	rowDiff := abs(to.Row - from.Row)
	colDiff := abs(to.Col - from.Col)
	return rowDiff <= 1 && colDiff <= 1 && (rowDiff+colDiff > 0)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
```

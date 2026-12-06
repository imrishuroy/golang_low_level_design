# Online Chess - Whiteboard Session

This document shows exactly what lands on the board during a 45-minute LLD interview.
No running code. No Go syntax. Pure whiteboard marks - boxes, arrows, pseudocode - plus
the one or two sentences to say out loud at each step.

Use `CHESS_LLD.md` for the full explanation of *why* each decision was made.
Use this doc to practice the *what* and *how fast*.

---

## Step 1 - Requirements (~5 min)

Write these verbatim. Mark out-of-scope explicitly - it signals discipline.

```
Clarifying questions:
  - Full FIDE rules or standard movement only?        → Standard. Castling/en passant are out of scope.
  - Illegal move: reject or end game?                 → Reject. Same player retries.
  - Win condition: capture king or proper checkmate?  → Proper checkmate + stalemate.
  - Pawn promotion: player-chosen or auto?            → Auto-promote to queen.
  - Thread safety / concurrency?                      → Single-threaded for now.

Requirements:
1. Two players (White, Black). White moves first. Players alternate turns.
2. Each piece type enforces its own movement rules (Pawn, Rook, Knight, Bishop, Queen, King).
3. A move is illegal if:
   - Piece doesn't belong to the current player
   - Destination holds a friendly piece
   - Geometric move is invalid for the piece type
   - Move leaves the moving player's own king in check
4. Illegal moves are rejected with a descriptive error; turn does NOT advance.
5. Pawn reaching last rank is auto-promoted to a queen.
6. Checkmate: opponent is in check AND has no legal move → current player wins.
7. Stalemate: opponent is NOT in check AND has no legal move → draw.
8. No moves accepted once game is over.

Out of scope:
- Castling, en passant, draw by repetition, 50-move rule
- Chess clocks, networking, authentication
- Interactive pawn promotion
- UI rendering, PGN export
```

**Say:** "My two design signals: (1) each piece type has its own movement rules - that's the
Strategy Pattern. (2) check/checkmate requires simulating hypothetical moves - I'll use
apply-then-undo rather than deep-copying the full board."

---

## Step 2 - Entities (~3 min)

Scan requirements for meaningful nouns. Apply the filter test.

```
Filter test:
  Does it own changing state or enforce a rule? → class
  Is it just data attached to something else?   → field on that class

Nouns:
  game     → class  (Game - orchestrator: turns, validation, win/draw detection)
  board    → class  (Board - 8x8 grid, spatial queries, check detection)
  piece    → interface  (Piece - Strategy: each type owns its geometry)
  player   → class  (Player - data holder: id, color. No game logic.)
  position → NOT a class (struct: row+col value object)
  move     → NOT a class (struct: from+to, stored in history)
  color    → NOT a class (enum: White/Black)
  rank/file → NOT a class (plain ints in Position)

Enums:
  Color      → {White, Black}
  PieceType  → {Pawn, Rook, Knight, Bishop, Queen, King}
  GameStatus → {InProgress, WhiteWon, BlackWon, Draw}

Concrete Piece types (all implement Piece interface):
  pawn, rook, knight, bishop, queen, king

Factory:
  NewPiece(type, color) → Piece   ← callers never see the concrete struct
```

**Key insight - Piece as interface (Strategy):**
"Each piece type has a different IsValidMove. The alternative - a type-switch in one function -
means adding a piece requires editing that function and every caller. With the interface,
adding a piece (e.g., Amazon = Queen+Knight) is a new struct + one factory case. Zero existing files change."

**Key insight - Position stays a plain struct:**
"Position has no behavior and no changing state. It's a (row, col) pair - a value object.
Promoting it to a class with methods would be over-engineering."

---

## Step 3 - Relationships (~3 min)

```
┌──────────────────────────────────────────────────────┐
│                       Game                           │
│  board       → *Board                                │
│  players     → [2]*Player   (indexed by Color)       │
│  currentTurn → Color                                 │
│  Status      → GameStatus                            │
│  MoveHistory → []Move                                │
└──────────┬────────────────┬─────────────────────────┘
           │ has-a          │ has-many (2)
           ▼                ▼
       ┌───────┐       ┌────────┐
       │ Board │       │ Player │
       │       │       │ id     │
       │ 8x8   │       │ color  │
       │ grid  │       └────────┘
       └───────┘
           │ contains 0..32
           ▼
       ┌──────────────────────────────┐
       │  «interface» Piece           │
       │  Color() → Color             │
       │  Type()  → PieceType         │
       │  IsValidMove(from,to,board)  │
       │  Symbol() → string           │
       └──────────────────────────────┘
              ▲ implements
     ┌────────┼────────┬────────┬────────┐
   pawn     rook   knight  bishop  queen  king

Factory: NewPiece(type, color) → Piece
```

**Check detection pattern (draw on the board):**
```
MakeMove calls:
  1. piece.IsValidMove(from, to, board)   ← geometry only
  2. board.ApplyMove(from, to)            ← temporarily mutate
  3. board.IsInCheck(currentTurn)         ← scan all opponent pieces
  4. if inCheck: board.UndoMove(...)      ← restore, reject move
  5. else: commit, check opponent status
```

**Say:** "I use apply-then-undo instead of deep-copying the board. It's cheaper - just
two square mutations - and correct because we're single-threaded. If we needed concurrency,
we'd add a mutex around this simulation block."

---

## Step 4 - Class Outlines (~10 min)

Write State + Behavior for each class. Use plain notation.

```
┌──────────────────────────────────────────────────────────┐
│ Game  (orchestrator)                                     │
│ ──────────────────────────────────────────────────────── │
│ State:                                                   │
│   board       → *Board                                   │
│   players     → [2]*Player                               │
│   currentTurn → Color                                    │
│   Status      → GameStatus  {InProgress|WhiteWon|BlackWon|Draw}│
│   MoveHistory → []Move                                   │
│ ──────────────────────────────────────────────────────── │
│ Behavior:                                                │
│   NewGame() → *Game                                      │
│   MakeMove(from, to) → error                             │
│   CurrentPlayer() → *Player                              │
│   StatusString() → string                                │
│   PrintBoard()                                           │
│   hasAnyValidMove(color) → bool   ← private             │
└──────────────────────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────┐
│ Board                                                    │
│ ──────────────────────────────────────────────────────── │
│ State:                                                   │
│   squares → [8][8]Piece  (nil = empty; unexported)       │
│ ──────────────────────────────────────────────────────── │
│ Behavior:                                                │
│   NewBoard() → *Board                                    │
│   GetPiece(pos) → Piece                                  │
│   SetPiece(pos, piece)         ← for promotion           │
│   IsInBounds(pos) → bool                                 │
│   IsPathClear(from, to) → bool ← for sliding pieces     │
│   FindKing(color) → Position                             │
│   IsInCheck(color) → bool                                │
│   ApplyMove(from, to)          ← temporary mutation     │
│   UndoMove(from, to, fromPiece, toPiece)  ← restore    │
│   Print()                                               │
└──────────────────────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────┐
│ «interface» Piece  (Strategy Pattern)                    │
│ ──────────────────────────────────────────────────────── │
│   Color() → Color                                        │
│   Type() → PieceType                                     │
│   IsValidMove(from, to, board) → bool  ← geometry ONLY  │
│   Symbol() → string                                      │
│ ──────────────────────────────────────────────────────── │
│ Implementations: pawn, rook, knight, bishop, queen, king │
│ Factory: NewPiece(type, color) → Piece                   │
└──────────────────────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────┐
│ Player  (data holder - no game logic)                    │
│ ──────────────────────────────────────────────────────── │
│ State:                                                   │
│   ID    → string  ("White" or "Black")                   │
│   Color → Color                                          │
│ ──────────────────────────────────────────────────────── │
│ Behavior: none. Pure data record.                        │
└──────────────────────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────┐
│ Position  (value object)    │  Move  (value object)      │
│ Row → int                   │  From → Position            │
│ Col → int                   │  To   → Position            │
│ No behavior.                │  No behavior. History only. │
└──────────────────────────────────────────────────────────┘
```

**Say for IsValidMove scope:** "IsValidMove checks geometry only - it assumes bounds, turn,
and friendly-fire have already been validated in MakeMove. This keeps each piece's logic
focused on one thing: 'can this piece physically reach that square?'"

---

## Step 5 - Pseudocode (~10 min)

Implement 3 key methods. Write in plain pseudocode - no types, no imports.
Happy path first, then edge cases.

### Game.MakeMove  (the main entry point)

```
MakeMove(from, to):
    if Status != InProgress: return error("game is over")
    if not board.IsInBounds(from) or not board.IsInBounds(to): return error("out of bounds")
    if from == to: return error("same position")

    piece = board.GetPiece(from)
    if piece == nil: return error("no piece at from")
    if piece.Color != currentTurn: return error("wrong player's piece")

    dest = board.GetPiece(to)
    if dest != nil and dest.Color == currentTurn: return error("cannot capture own piece")
    if not piece.IsValidMove(from, to, board): return error("invalid move geometry")

    // Simulate to check for self-check
    board.ApplyMove(from, to)
    if board.IsInCheck(currentTurn):
        board.UndoMove(from, to, piece, dest)   // restore board
        return error("leaves king in check")

    // Auto-promote pawn at last rank
    if piece.Type == Pawn and reached last rank:
        board.SetPiece(to, NewPiece(Queen, currentTurn))

    MoveHistory.append({from, to})

    // Detect checkmate and stalemate
    opponent = currentTurn.Opponent()
    if board.IsInCheck(opponent) and not hasAnyValidMove(opponent):
        Status = winner(currentTurn)   // checkmate
    else if not hasAnyValidMove(opponent):
        Status = Draw                  // stalemate

    currentTurn = opponent
    return nil
```

**Edge cases to say out loud:**
- Game already over → reject immediately.
- Moving a pinned piece → ApplyMove then IsInCheck catches it; UndoMove restores.
- Moving king into attacked square → same path as above.
- Pawn promotion on the same move that causes checkmate → promotion (SetPiece) happens BEFORE
  hasAnyValidMove, so the new queen's power is included in the opponent's legal move calculation.
- Stalemate vs checkmate → both check hasAnyValidMove; only checkmate requires IsInCheck(opponent)=true.

---

### Board.IsInCheck  (check detection)

```
IsInCheck(color):
    kingPos = FindKing(color)
    if kingPos == invalid: return false   // guard: shouldn't happen in valid game

    opponent = color.Opponent()
    for each square on board:
        p = GetPiece(square)
        if p != nil and p.Color == opponent:
            if p.IsValidMove(square, kingPos, board):
                return true
    return false
```

**Say:** "I ask every opponent piece whether it can legally reach the king's square.
If any can, the king is in check. This reuses the existing IsValidMove logic - I don't
need separate 'attack map' logic for the check path at this scale."

---

### pawn.IsValidMove  (the most complex piece - good to show)

```
IsValidMove(from, to, board):
    dir = -1 (White, toward row 0)  or  +1 (Black, toward row 7)
    startRow = 6 (White)  or  1 (Black)
    rowDiff = to.Row - from.Row
    colDiff = to.Col - from.Col
    dest = board.GetPiece(to)

    // Case 1: advance one square (must be empty)
    if rowDiff == dir and colDiff == 0:
        return dest == nil

    // Case 2: advance two squares from starting row (both squares must be empty)
    if rowDiff == 2*dir and colDiff == 0 and from.Row == startRow:
        mid = {from.Row + dir, from.Col}
        return dest == nil and board.GetPiece(mid) == nil

    // Case 3: diagonal capture (must hold opponent piece)
    if rowDiff == dir and abs(colDiff) == 1:
        return dest != nil and dest.Color != pawn.Color

    return false   // all other moves invalid
```

**Say:** "Three distinct cases. The pawn is the only piece where capture direction differs
from advance direction. That's why IsValidMove can't just check distance - it needs to know
the destination's occupancy. And this same code correctly handles IsInCheck: when the pawn
'attacks' the king diagonally, the king is the opponent piece at that square, so Case 3 returns true."

---

## Step 6 - Verification Trace (~3 min)

Scholar's Mate (fastest checkmate, 4 moves). Board uses (row, col): row 0 = rank 8, row 7 = rank 1.

```
State: standard start. currentTurn=White.

Move 1: White e2→e4  (pawn, (6,4)→(4,4))
  pawn.IsValidMove: rowDiff=-2, colDiff=0, from.Row=6=startRow,
    mid=(5,4) empty, dest empty → valid.
  ApplyMove. IsInCheck(White)=false. Committed.
  hasAnyValidMove(Black)=true. currentTurn=Black.

Move 2: Black e7→e5  ((1,4)→(3,4))
  pawn: rowDiff=+2, colDiff=0, from.Row=1=startRow, mid=(2,4) empty. Valid.
  Committed. currentTurn=White.

Move 3: White f1→c4  (bishop, (7,5)→(4,2))
  bishop: |rowDiff|=3=|colDiff|=3 → diagonal.
  IsPathClear: (6,4) empty (pawn left), (5,3) empty. Clear. Valid.
  Committed. currentTurn=Black.

Move 4: Black b8→c6  (knight, (0,1)→(2,2))
  knight: |rowDiff|=2, |colDiff|=1 → L-shape. Valid (jumps). Committed. currentTurn=White.

Move 5: White d1→h5  (queen, (7,3)→(3,7))
  queen: |rowDiff|=4=|colDiff|=4 → diagonal.
  IsPathClear: (6,4) empty, (5,5) empty, (4,6) empty. Clear. Valid.
  Committed. currentTurn=Black.

Move 6: Black g8→f6  (knight, (0,6)→(2,5))
  knight: |rowDiff|=2, |colDiff|=1. Valid. Committed. currentTurn=White.

Move 7: White h5→f7  (queen, (3,7)→(1,5))
  queen: |rowDiff|=2=|colDiff|=2 → diagonal.
  IsPathClear: (2,6) empty. Clear. Valid.
  dest = Black pawn at (1,5) → opponent → not friendly. Valid capture.
  ApplyMove: queen at (1,5). IsInCheck(White)=false. Committed.
  Pawn promotion: queen, not pawn. Skip.

  IsInCheck(Black): FindKing(Black)=(0,4).
    White queen at (1,5) → IsValidMove((1,5),(0,4),board): rowDiff=-1,colDiff=-1,diagonal,1 step,clear → TRUE.
    Black is in check.

  hasAnyValidMove(Black)?
    // Note: hasAnyValidMove scans ALL 64 squares (from=(0,0) to (7,7)).
    // Pieces at (0,0)–(0,3) are own pieces blocked or leaving king in check.
    // Shown below are the decisive results; the scan reaches the king at (0,4) in order.
    King at (0,4) → (0,3)=d8: has own queen. Skip (friendly).
    King at (0,4) → (0,5)=f8: has own bishop. Skip.
    King at (0,4) → (1,4)=e7: simulate. Queen at (1,5) covers horizontally → still in check. Skip.
    King at (0,4) → (1,3)=d7: has own pawn - skip (friendly). [no simulation: friendly-fire check fires first]
    King at (0,4) → (1,5)=f7: captures queen. Simulate.
      White bishop at (4,2) covers (1,5) via diagonal → still in check. Skip.
    All other Black pieces (rooks, knights, pawns) cannot interpose on a 1-step check or reach queen.
    hasAnyValidMove returns false.

  Status = WhiteWon. currentTurn = Black (but game over).
```

**Check:** "Move rejected on wrong turn leaves currentTurn unchanged. ✓
Illegal geometry (blocked path) returns error without touching board state. ✓
Checkmate correctly requires BOTH IsInCheck AND hasAnyValidMove=false. ✓
Stalemate path: not in check, but hasAnyValidMove=false → Draw. ✓"

---

## Step 7 - Extensibility (~5 min)

| Follow-up | What changes | What stays the same |
|---|---|---|
| Add castling | `king.IsValidMove` gains 2-square clause. Board.ApplyMove gets a two-piece variant. MakeMove detects and calls it. King and rook must each track `hasMoved` (a flag on the piece or a scan of MoveHistory). | Pawn, bishop, queen, knight unchanged. |
| Add en passant | `pawn.IsValidMove` checks `enPassantTarget` field exposed by Game/Board. MakeMove removes captured pawn from original square. | All other pieces unchanged. |
| Add draw by repetition | Game tracks position hash frequency in a map. After each move, increment count. If count=3, Status=Draw. | Board and all pieces unchanged. |
| Interactive pawn promotion | MakeMove returns a `PromotionRequired` sentinel when pawn reaches last rank. New `ConfirmPromotion(pt)` completes the move. | Board, all pieces unchanged. |
| Add AI player | `PlayerAgent` interface with `ChooseMove(game) → (from, to)`. Game holds `[2]PlayerAgent`. AI implements it via minimax/alpha-beta. | Game.MakeMove, Board, Piece all unchanged. |
| Add chess clock | `TimedGame` wraps Game, holds two countdowns, starts/stops on each MakeMove. Delegates to Game.MakeMove. | Game unchanged. |
| Add a new piece type (Amazon = Queen+Knight) | New `amazon` struct implementing Piece. One case in NewPiece factory. | All existing code unchanged. |

---

## Step 8 - Interviewer Follow-up Questions

| Follow-up | Expected discussion |
|---|---|
| How do you detect stalemate? | `hasAnyValidMove(opponent) = false` AND `IsInCheck(opponent) = false`. Same function, different branch. `MakeMove` checks both after every move. |
| How would you add castling? | `king.IsValidMove` gains a 2-square clause. `Board.ApplyMove` gets a two-piece variant. King and rook must track `hasMoved` (a flag on the piece, or scan `MoveHistory`). |
| How would you add en passant? | `pawn.IsValidMove` checks an `enPassantTarget` field exposed by `Game`/`Board`. `MakeMove` removes the captured pawn from its original square (not the target square). |
| How would you add an AI player? | `PlayerAgent interface { ChooseMove(game) → (from, to) }`. `Game` holds `[2]PlayerAgent`. AI implements via minimax/alpha-beta on a proposed `board.Copy()` to avoid mutating the live game. |
| How would you add a chess clock? | `TimedGame` wraps `Game`. Holds two countdowns. Starts the opponent's clock on each `MakeMove`. If a clock hits zero, the opponent wins on time. `Game.MakeMove` unchanged. |
| What is the complexity of `hasAnyValidMove`? | O(64 × 64) = 4096 outer-loop iterations. Color filter reduces to at most 16 × 64 = 1024 evaluated pairs. Geometry and friendly-fire prune further; worst-case simulations are well under 1024. Each simulation is 2 square writes + `IsInCheck` = O(32). Total ≈ constant for chess. |
| How would you add draw by repetition? | `Game` tracks position hashes in a `map[uint64]int`. After each move, increment count. If any hash reaches 3, `Status = Draw`. Zobrist hashing is the standard choice. |
| How would you serialize game state? | `MoveHistory []Move` (from+to pairs) is a complete replay log. Deserialize by replaying all moves from start position. Compact: each move is 4 bytes (2 positions). |

---

## Step 9 - The Most Important Extension: Concurrency

The current design is single-threaded - one `Game` per session. For networked play where two remote clients send moves concurrently:

```
type Game struct {
    mu          sync.RWMutex
    board       *Board
    players     [2]*Player
    currentTurn Color
    Status      GameStatus
    MoveHistory []Move
}
```

- **`MakeMove`:** `mu.Lock()` - covers validate → apply → undo-if-needed → update Status → switch turn, all under one lock. Without this, two goroutines could both pass the `currentTurn` check before either advances the turn.
- **Read-only methods** (`CurrentPlayer`, `StatusString`, `PrintBoard`): `mu.RLock()` - display goroutines read in parallel safely.
- **`hasAnyValidMove` uses apply-then-undo:** safe under `mu.Lock()` since no other goroutine can mutate the board during the scan. Without the mutex, apply-then-undo would be a race condition - a second goroutine could observe the board mid-simulation.
- **AI on background goroutine:** calls `board.Copy()` under `RLock`, then runs minimax on the snapshot independently. Delivers (from, to) via channel. The main goroutine acquires `Lock` and calls `MakeMove` - the AI never touches the live board directly.
- **Why not fine-grained per-cell locking?** `IsInCheck` reads all 64 squares; apply-then-undo writes 2. Per-cell locking would require acquiring up to 64 read locks per check - complex, deadlock-prone, and slower at chess board scale.

---

## Whiteboard Summary (what's on the board when time is called)

```
  REQUIREMENTS          ENTITIES + RELATIONSHIPS       CLASS OUTLINES
  ─────────────         ──────────────────────────     ─────────────────
  9 bullet list         Game → Board → Piece (iface)   State + Behavior per class
  Out-of-scope list     Player as data holder          "geometry only" rule for IsValidMove
  Clarifying questions  apply-undo simulation pattern  Factory: NewPiece()

  PSEUDOCODE                VERIFICATION TRACE
  ─────────────             ──────────────────
  Game.MakeMove             Scholar's Mate (7 moves)
  Board.IsInCheck           Check detection trace
  pawn.IsValidMove          Checkmate confirmation
```

---

## Phrases to have ready

| Moment | What to say |
|---|---|
| Opening | "Before drawing: full FIDE or standard movement? Proper checkmate or capture-the-king? Pawn promotion: player-chosen or auto? Concurrency in scope? Each answer changes what I design." |
| Introducing Piece interface | "Each piece has its own IsValidMove. The alternative is a type-switch in one function - adding a piece means editing that function everywhere. With the interface, adding Amazon (queen+knight) is a new struct and one factory case. Zero existing files change. That's OCP." |
| IsValidMove scope | "IsValidMove checks geometry only. Bounds, turn ownership, friendly-fire, and self-check are all validated in MakeMove before IsValidMove is ever called. This keeps each piece focused on one thing." |
| Apply-then-undo simulation | "To check whether a move leaves the king in check, I need to see the board after the move. I could deep-copy the whole board - expensive. Instead, I temporarily mutate two squares, check IsInCheck, then restore. Single-threaded only; concurrency needs a mutex around this block." |
| IsInCheck scanning | "I scan every opponent piece and ask its IsValidMove toward the king's position. This reuses existing logic. At 32 pieces max, O(32 × check-cost) is fine for a turn-based game." |
| hasAnyValidMove complexity | "hasAnyValidMove scans all 64 squares on the outer loop (filtering by color inside), then 64 destinations each - 4096 (from, to) pairs. Geometry and friendly-fire checks prune most of these before any simulation runs; at most ~1024 simulations (16 pieces × 64 destinations) happen in the worst case. For a turn-based game that's negligible. A production engine would use incremental attack maps to avoid re-scanning - but that's out of scope for this session." |
| Checkmate vs stalemate | "Both require hasAnyValidMove=false. Only checkmate additionally requires IsInCheck=true. The order matters: I check IsInCheck first, then hasAnyValidMove, so I can distinguish them." |
| Pawn promotion timing | "Promotion happens before checkmate detection. This matters: if the promoted queen's new line of attack causes checkmate, I need that queen on the board when hasAnyValidMove runs." |
| When time runs out | "I haven't implemented rook, knight, bishop, queen, king in full - but they all follow the same Piece interface. Rook: same row or file, IsPathClear. Bishop: equal row/col distance, IsPathClear. Knight: L-shape, no path check (jumps). Queen: rook OR bishop. King: one square any direction; attack detection handled by simulate-then-undo, not IsValidMove itself." |

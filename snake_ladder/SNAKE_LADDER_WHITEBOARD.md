# Snake and Ladder Whiteboard

This is what you write on the board in a 45-minute LLD interview. No running code. No imports. Pure whiteboard marks.

---

## Step 1 - Requirements (~5 min)

```
REQUIREMENTS

1. Configurable board (default 10x10 = 100 cells).
2. Any number of players; round-robin turn order.
3. Roll dice, move player, apply snake or ladder, detect win.
4. Overshoot: if roll exceeds the final cell, player does not move.
5. No chaining: exactly one snake or ladder applies per turn.
6. First to reach cell N (the final cell) wins. No further moves accepted.

Out of scope:
- Persistence / database
- Authentication / lobbying
- Animated movement
- Custom dice face values

Say: Two extensibility signals I caught:
  1. "Dice" is variable -- the problem says "roll dice" but not "one d6" -> Strategy pattern.
     Two-dice games, bonus-roll-on-six, and loaded dice for testing are all one new struct.
  2. "Board configuration" -> NewBoard validates at construction time, not at roll time.
     That way invalid placements are rejected before the game starts, not mid-game.
```

---

## Step 2 - Entities (~3 min)

```
FILTER TEST:
  Does it own changing state or enforce a rule? -> class
  Is it just data attached to something else?  -> field or value object

Nouns from requirements:
  player         -> class (owns position and name; position changes every turn)
  board          -> class (owns snake/ladder maps; enforces placement rules)
  game           -> class (owns players, turn order, status; orchestrates moves)
  snake          -> value object (input to NewBoard; two ints -- head and tail)
  ladder         -> value object (input to NewBoard; two ints -- bottom and top)
  game status    -> enum (InProgress, Finished; not a bool -- see Bad/Good callout)
  dice           -> interface (the behavior that varies; one die, two dice, test double)
  cell position  -> field on Player (int; position 0 = off-board, N = win)
```

**Why each design entity exists:**

Rule 1 - Single Responsibility: every class has exactly one reason to change.
Rule 2 - Dependency Inversion (Strategy Pattern signal): when a requirement says "configurable",
         define an interface.

```
Board - Why not embed snakes/ladders directly in Game?
  Game would then have three reasons to change:
    1. Turn order logic changes (round-robin -> priority queue)
    2. Snake/ladder placement rules change (add mine field, teleporter)
    3. Cell transformation rules change (double ladder, reverse snake)
  Those are independent. Board knows the layout; Game knows the players.

Dice interface - Why not rand.Intn(6)+1 inside RollAndMove?
  Game would then have one reason to change per dice variant:
    1. Single die
    2. Two dice, sum
    3. Bonus roll on six
    4. Test-controlled value
  Those are independent. Each variant is one struct. Game never changes.
```

---

## Step 3 - Relationships (~3 min)

```
+-------------------+        +-------------------+
|      Game         |------->|      Board        |
|  (orchestrator)   |        | (layout + rules)  |
+-------------------+        +-------------------+
   |   |   |                         uses
   |   |   |                 Snake, Ladder (value objects)
   |   |   |
   |   |   +---> []*Player
   |   |
   |   +-------> Dice (interface)   <-- Strategy pattern
   |               |
   |          StandardDice   MultiDice
   |
   +-----------> GameStatus (InProgress | Finished)
```

Say: The key interface dependency is `Game -> Dice`. Game depends on the interface, not on `StandardDice`. A test can pass `fixedDice{val: 6}` and control every roll. A production caller passes `NewStandardDice(seed)`. That is Dependency Inversion.

---

## Step 4 - Class Outlines (~10 min)

```
Convention: + = public (accessible from outside)
            - = private (accessible only within this class)
Why it matters: private fields force callers to use the API.
You can change the internal representation without breaking any caller.
```

```
+----------------------------------------------+
| Board                                        |
+----------------------------------------------+
| State:                                       |
|  + Size    int                               |
|  - snakes  map[int]int  (head -> tail)       |
|  - ladders map[int]int  (bottom -> top)      |
+----------------------------------------------+
| Behavior:                                    |
|  + NewBoard(size, snakes, ladders) (*B, e)   |
|  + ApplyCell(position int) int               |
|  + MaxPosition() int                         |
+----------------------------------------------+
```

Say for snakes/ladders (private): If the maps were public, a caller could write
`board.snakes[100] = 1` and add a snake at the final cell, bypassing the validation
that `NewBoard` enforces. The only way to change the layout is through `NewBoard`.

```
+----------------------------------------------+
| Dice (interface)                             |
+----------------------------------------------+
|   Roll() int                                 |
+----------------------------------------------+
  Implementations:
    StandardDice   -- single d6, seeded rng
    MultiDice      -- sums N constituent Dice
```

Say: `MultiDice` holds a `[]Dice` slice and sums their `Roll()` calls. Adding a third die
is passing one more `Dice` to `NewMultiDice`. `Game` is unchanged.

```
+----------------------------------------------+
| Game                                         |
+----------------------------------------------+
| State:                                       |
|  + Board    *Board                           |
|  + Players  []*Player                        |
|  + Status   GameStatus                       |
|  - dice        Dice                          |
|  - currentTurn int                           |
|  - winner      *Player                       |
+----------------------------------------------+
| Behavior:                                    |
|  + NewGame(board, players, dice) (*G, error) |
|  + CurrentPlayer() *Player                   |
|  + RollAndMove() (int, error)                |
|  + GetWinner() *Player                       |
|  + PrintBoard()                              |
+----------------------------------------------+
```

Say for dice (private): If `dice` were public, a caller could swap it mid-game, changing
the rolling strategy after some turns have been played. Making it private enforces that the
strategy is chosen once, at `NewGame`.

Say for currentTurn (private): Direct writes could skip a player or go backwards.
`RollAndMove` is the only entry point and always advances `(currentTurn+1) % len(Players)`.

Say for `RollAndMove` returning `(int, error)`: the `int` is the dice roll, returned so callers
can display "Alice rolled 5". The `error` signals "game is already finished" -- the caller
does not need to check `Status` before every call.

---

## Step 5 - Pseudocode (~10 min)

### NewBoard

```
func NewBoard(size, snakes, ladders):
    if size < 2: return "board size must be at least 2"
    max = size * size

    snakeMap = {}
    for each s in snakes:
        if s.Head <= s.Tail: return "snake head H must be above tail T"
        if s.Head == max:    return "snake cannot start at the final cell"
        if out of [1, max]:  return "snake position out of range"
        if duplicate:        return "duplicate snake head at H"
        snakeMap[s.Head] = s.Tail

    ladderMap = {}
    for each l in ladders:
        if l.Bottom >= l.Top: return "ladder bottom B must be below top T"
        if out of [1, max]:   return "ladder position out of range"
        if duplicate:         return "duplicate ladder bottom at B"
        if l.Bottom in snakeMap: return "position B is both snake head and ladder bottom"
        ladderMap[l.Bottom] = l.Top

    return Board{size, snakeMap, ladderMap}
```

Say: We validate before we write to the map. If a snake is invalid, we return immediately --
nothing has changed yet. This is "validate before commit": never touch state until you know
the full operation will succeed.

### RollAndMove

```
func RollAndMove():
    if Status == Finished:
        return 0, error("game is already finished")

    player = Players[currentTurn]
    roll = dice.Roll()
    newPos = player.Position + roll

    if newPos > Board.MaxPosition():
        newPos = player.Position      // overshoot: stay put, no transformation

    else:
        newPos = Board.ApplyCell(newPos)

    player.Position = newPos

    if player.Position == Board.MaxPosition():
        Status = Finished
        winner = player               // set before turn advances

    currentTurn = (currentTurn + 1) % len(Players)
    return roll, nil
```

Say: The ordering here is intentional. Win detection happens before `currentTurn` advances so
`GetWinner()` returns the right player immediately. Turn always advances -- even on overshoot --
so round-robin is never broken.

### ApplyCell

```
func ApplyCell(position):
    if position in snakes:  return snakes[position]
    if position in ladders: return ladders[position]
    return position
```

Say: One function, one lookup, no recursion. This encodes the no-chaining rule. The caller
(RollAndMove) calls this at most once per turn.

---

## Step 6 - Verification Trace (~3 min)

10x10 board. Snake: {Head:50, Tail:20}. Ladder: {Bottom:10, Top:60}.

```
Setup: Alice (A) at 0, Bob (B) at 0. Single die, range [1-6].

Turn 1: A rolls 4 -> 0+4=4.                            A at 4.
Turn 2: B rolls 2 -> 0+2=2.                            B at 2.
Turn 3: A rolls 6 -> 4+6=10 -> ladders[10]=60 -> 60.  A at 60. (ladder!)
  ... several turns pass ...
Turn N: A at 96, rolls 4 -> 96+4=100 == MaxPosition -> EXACT WIN.
         Status = Finished. Winner = Alice.
Turn N+1: B tries to roll -> error: "game is already finished".

Overshoot check: B at 97, rolls 5 -> 97+5=102 > 100 -> newPos=97.
                 ApplyCell NOT called. B stays at 97.
Snake check:     A at 44, rolls 6 -> 44+6=50 -> snakes[50]=20 -> A at 20. (snake!)
No chaining:     B at 25, rolls 5 -> 25+5=30. snakes has no entry for 30.
                 ladders has no entry for 30. B at 30. (plain)
                 If the snake above had Tail=10 and there was a Ladder{Bottom:10, Top:70},
                 ApplyCell(50) would still return 20 (snake wins), and 20 is NOT re-applied.

Check: total state changes = 0 until RollAndMove is called.
       overshoot leaves the board unchanged.
       win is detected before turn advances.
```

---

## Step 7 - Extensibility (~5 min)

| Follow-up | What changes | What stays the same |
|-----------|-------------|---------------------|
| Two dice per turn | Pass `NewMultiDice(d1, d2)` to `NewGame` | `Game`, `Board`, `Player` |
| Bonus roll on six | Add `BonusRollDice` wrapping `Dice` | `Game`, `Board`, `StandardDice` |
| Persist game state | Add `GameRepository` interface; wire impl in `main.go` | All business logic |
| Variable board size | `NewBoard` already takes `size` | Everything else |
| Observer for move events | Add `EventObserver` interface; `Game.RollAndMove` calls it | `Board`, `Dice`, strategies |

---

## Whiteboard Summary

What is physically on the board when time is called:

```
LEFT COLUMN                CENTER                      RIGHT COLUMN
-----------                ------                      ------------
REQUIREMENTS               RELATIONSHIPS               PSEUDOCODE
1. Configurable board                                  NewBoard:
2. Any players             Game ---------> Board        validate size
3. Roll, move, win           |                 uses     for each snake: validate
4. Overshoot: stay           |             Snake,Ldr    for each ladder: validate
5. No chaining               |                          check overlap
6. First to N wins           +----> []*Player
                             |                         RollAndMove:
Out of scope:                +----> Dice (iface)        if Finished: error
- persistence                       |                   roll = dice.Roll()
- auth                         Standard  Multi          newPos = pos + roll
                                                        if overshoot: stay
ENTITIES                                               else: ApplyCell(newPos)
player    -> class        CLASS OUTLINES                if newPos==max: win
board     -> class        Board: -snakes, -ladders      advance turn
game      -> class          +ApplyCell, +MaxPosition
snake     -> value obj    Game: -dice, -currentTurn
ladder    -> value obj      +RollAndMove, +GetWinner
GameStatus -> enum        Dice: Roll() int
```

---

## Phrases to have ready

| Moment | What to say |
|--------|-------------|
| Before drawing entities | "Let me find the nouns and apply the filter test: does it own changing state, or is it just data attached to something else?" |
| Deciding against embedding snakes in Game | "Snakes and ladders belong on Board, not on Game. If I add a new cell type (teleporter, mine), only Board changes. Game does not need to know what cells do." |
| Introducing the Dice interface | "Roll dice is a Strategy pattern signal. The requirement does not say one die. I am going to define an interface so a two-dice variant, a bonus-roll variant, and a test double all work without touching Game." |
| Before writing RollAndMove pseudocode | "Let me trace RollAndMove top-to-bottom: guard on finished, roll, overshoot check, ApplyCell, win check, turn advance. The key ordering rule: win detection before turn advance so GetWinner() returns the right player immediately." |
| When asked about chaining | "No chaining: ApplyCell is called at most once per turn. The function does one lookup and returns. If the result of that lookup is itself a snake head or ladder bottom, that is not applied. The test TestBoardNoChaining pins this." |
| When asked about the overshoot rule | "Overshoot: if roll would exceed MaxPosition, the player stays. The key implementation detail is that ApplyCell is NOT called on overshoot -- the player did not land on any cell." |
| When time runs out | "I have Board construction, the Dice interface, and RollAndMove. The remaining methods follow the same guard-before-commit pattern. Shall I walk through PrintBoard or the win condition verbally?" |

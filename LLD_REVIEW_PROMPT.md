# LLD Review Prompt

Use this prompt for any LLD question folder to fix bugs, add interview-ready comments, and create a comprehensive markdown breakdown following the Hello Interview teaching style.

Replace the three placeholders at the top before sending.

---

## The Prompt

```
I have a Go LLD implementation at [FOLDER PATH] for the question: "[QUESTION NAME]"
Brief description: [one sentence about what the system does]

Do the following in order. No em-dashes anywhere. No emojis.

---

## STEP 1: Review and fix all bugs

Read every .go file. Find and fix:

1. Logic bugs (inverted conditions, wrong operator, off-by-one, wrong variable used)
2. Typos in identifiers, method names, field names (e.g. IsObstable -> IsObstacle)
3. Duplicate code that should be consolidated (duplicate helper functions, etc.)
4. Unreachable code (comments or statements after a return)
5. Incorrect error handling (errors that are silently dropped, wrong error propagated)
6. Missing bounds/nil checks that cause panics (accessing slice/map without validation)
7. Incorrect return types (function returns single value but callers need to distinguish failure modes)
8. Hardcoded values that should be dynamic (fixed random seeds, hardcoded sizes)
9. Missing validation on constructor inputs (e.g. NewGame places player on unvalidated position)
10. go.mod version if it uses a non-existent Go version

For each bug: explain what it is, why it is wrong, and what the fix is.

After fixing, run:
  go build ./...
  go vet ./...
  go run .

All three must succeed with zero errors.

---

## STEP 1b: Improve the implementation for interview readiness

After fixing bugs, review the design itself. Feel free to change or improve anything
that would make the code clearer, more correct, or easier to explain in an interview.
Keep things simple -- do not add layers or abstractions that are not needed.

Check the following:

**Core execution flow**
Trace the main action from the top-level entry point down to the lowest operation.
You should be able to describe it in one sentence, for example:
  "Game.PlayTurn -> GameService.MovePlayer -> MovementService.Move -> CoinService.Collect"
If you cannot, the layering is wrong. Simplify or restructure.

**Class responsibilities**
For each class, ask: "Why does this class exist? What is its single reason to change?"
Apply the two rules that drive every structural decision:
  Rule 1 - Single Responsibility Principle: every class has exactly one reason to change.
    If two concerns can change independently, they belong in separate classes.
  Rule 2 - Strategy Pattern signal: when a requirement says "configurable" or "pluggable",
    define an interface. The class that uses it depends on the interface, not the concrete type.
If you cannot give a one-sentence answer rooted in one of these rules, the class should be split or merged.
If a class only exists to satisfy a naming convention without real behavior, remove it.

**Missing methods**
Add any method that an interviewer would naturally expect but is missing.
Common gaps: GetStatus(), GetWinner(), CurrentPlayer(), Reset(), PrintBoard().
Do not add methods speculatively -- only add what the requirements imply.

**Over-engineering**
Remove any interface that has only one concrete implementation and no stated
extensibility requirement. Remove any service layer that does nothing except
delegate one call to another service.

**Under-engineering**
Add validation on constructor parameters if the constructor can receive invalid input.
Add descriptive error messages (not just "error" or "invalid"). An interviewer notices.

**Simplicity**
If two files or structs do essentially the same thing, merge them.
If a method is three lines, it probably does not need its own service.
Prefer flat, readable code over clever abstractions.

---

## STEP 2: Add interview-ready comments to all Go files

Add comments to each file. Follow these rules:
- Comments explain the WHY (design decision, pattern, principle), not the WHAT
- Keep comments brief -- one or two lines maximum
- Do not state the obvious (do not write "Move moves the player")
- No em-dashes in any comment

For each file, add:

**Package-level comment (top of file):**
One sentence stating the single responsibility of this file/struct and when it changes.

**Interface declarations:**
If the file declares an interface, explain:
- Which design pattern it represents (Strategy, Observer, Factory, etc.)
- Why an interface is used here instead of a concrete type
- Which OOP principle it demonstrates (OCP, DIP, LSP)

**Key design decisions:**
Add a short comment wherever the WHY is non-obvious:
- Why a field is unexported (encapsulation)
- Why a mutex is used (concurrent safety)
- Why an operation is ordered a specific way (spawn before remove, move before collect)
- Why a constructor returns an error (input validation)
- Why a return type is (bool, error) instead of just error (distinguishing failure modes)
- Why failed operations do not advance state (turn retry design choice)

Do NOT add comments to:
- Obvious getters/setters
- Self-explanatory variable assignments
- Simple range loops

---

## STEP 3: Create [QUESTION_NAME]_LLD.md

Create a comprehensive markdown file following the Hello Interview LLD breakdown format exactly.
No em-dashes anywhere in the file.

The Hello Interview format has a specific teaching style: it derives state and methods from
requirements using tables, explicitly shows bad approaches before good ones for key decisions,
uses labeled pseudocode blocks, and discusses alternatives in every implementation section.
Follow this structure in this exact order:

---

### Understanding the Problem

- Restate the interview prompt as it would typically appear (in a blockquote)
- One paragraph explaining the core design challenge: what makes this problem interesting,
  and what the wrong instinct is (e.g. "the temptation is to put everything in one class")

---

### Requirements

#### Clarifying Questions

Frame the section with this opener:
  "The goal is to surface ambiguity early and get to a concrete spec. This mirrors the same
   process we use when clarifying requirements on a real project."

Then write: "A reliable way to structure your questions is to cover four areas: what the core
actions are, how errors should be handled, what the boundaries of the system are, and whether
we need to plan for future extensions."

Then write: "Here's how a conversation between you and the interviewer might go:"

Format each exchange as a blockquote with narrative between exchanges explaining what was learned:
  > **You:** "question"
  > **Interviewer:** "answer"

  One sentence of narration: what this exchange confirmed and what to think about next.

  > **You:** "next question"
  > **Interviewer:** "answer"

Cover minimum 6 exchanges across the four themes (core action, end condition, error handling,
scope, future extensions).

#### Final Requirements

Write a labeled code block:
  ```
  FINAL REQUIREMENTS

  Requirements:
  1. ...

  Out of scope:
  - ...
  ```

---

### Core Entities and Relationships

Open with: "Start by asking yourself: what are the main 'things' in this problem? Look for
nouns in your requirements and think about what responsibilities each one should have."

Include a design insight callout (blockquote with the common mistake): e.g. "A common mistake
is putting everything in one giant class or splitting things unnecessarily."

Apply the filter test to every noun from the requirements:
- Does it own changing state or enforce rules? -> class
- Is it just data attached to something else? -> field on that class

Write the entity table: Entity | Responsibility
  The Responsibility column must be a full sentence explaining the class's single job and
  what it deliberately does NOT know about.

Write the relationship diagram (ASCII or mermaid).

Call out explicitly which dependency goes through an interface (the extensibility point).

---

### Class Design

Open with: "I recommend starting with a top-down approach. Begin by designing the orchestrator
first since it's the primary entry point. Once we've defined its interface, work your way down
to the supporting classes. This keeps us focused on the public API instead of getting lost in
implementation details."

Then: "For each entity, we'll derive both the state and the behavior (methods) directly from
the final set of requirements."

One subsection per class, in top-down order (orchestrator first). For each class:

**1. Opening paragraph**
Describe the class's role in one sentence. Then: "You can derive almost everything about
[Class] directly from the final set of requirements. During the interview, revisit the
requirements and ask: 'What does [Class] need to remember to enforce this?'"

**2. State derivation table**
Label: "Requirement | What `[Class]` must track"
Derive each field from a specific requirement. Do not just list fields -- show which
requirement forces each one into existence.

**3. Bad Solution / Great Solution (for key design decisions only)**
When a field or return type has a non-obvious choice (e.g. enum vs bool, interface vs concrete):
  - "Bad Solution: [description]" with a code block showing the bad approach and why it breaks
  - "Great Solution: [description]" with the correct approach and why it works

Use this pattern for: status/state enums (vs boolean flags), interface dependencies (vs if/else),
and (bool, error) returns (vs single error).

**4. Method derivation table**
Label: "Need from requirements | Method on `[Class]`"
Map each method back to a concrete need. Add a note for any method discovered during design
that wasn't in the original requirements.

**5. Design insight callout (blockquote)**
One insight the interviewer notices about this class -- visibility decisions, encapsulation
boundaries, why a field is private.

**6. Labeled pseudocode block**
Header: ```CLASS NAME``` (all caps, matches the class name)
Use + for public, - for private. Add inline comments explaining visibility choices.

For the Strategy interface: show the interface definition separately labeled as the interface name.
List current and future implementations in a table.

**After all classes: Final Class Design**
One combined labeled pseudocode block showing all classes together.
Label: ```FINAL CLASS DESIGN```
Brief closing sentence: "[Orchestrator] stays focused on [X]. [Service] stays focused on [Y]."

---

### Implementation

Open with: "With the core classes defined, the next step is walking through how each method
actually behaves. For each method, follow a consistent pattern:
  1. Define the core logic -- the happy path that fulfills the requirement.
  2. Consider edge cases -- what can go wrong? Invalid inputs, illegal states, boundary conditions."

One subsection per key method (the most interesting 3-4). Name the most important method
upfront: "For [Class], the core method is [method]. It encapsulates..."

For each method:

**Core logic:** numbered steps in the correct order.
  Critical ordering rule: if two operations are "find new location" and "remove from old",
  always find first, then remove. If find fails after remove, state is permanently corrupted.

**Edge cases:** bullet list (label them "Edge cases (reject before touching state):" when
relevant to show the interviewer you reject early).

**Design insight callout (blockquote)**
The non-obvious insight about this method: ordering, return type, delegation boundary.
Example: "We keep all validation inside [Method] rather than having [Caller] call [check] first."

**Labeled pseudocode block**
Header: ```METHOD NAME``` (all caps, matches the method name)

**Alternative discussion**
Explicitly name 1-2 alternatives and their trade-offs. Format as a bullet list starting with
"We'll want to talk through each decision..."

---

### Verification

Open with: "Let's trace through a quick game/scenario to verify the state transitions work
correctly. We start with a partially filled [state] to keep this concise."

Labeled code block: ```[SYSTEM] TRACE```

For each step:
- Label: "Move/Action N: [actor] -> [input]"
- Show: validations run, state changes, counter/status after

End with "Final state:" block.

Then list the invariants the trace verifies: "This verifies..." as a bullet list.

Design insight callout: "It's important to verify, but you don't need to write out all the
states like this. Check with your interviewer -- verbally going over some test cases is usually
enough."

---

### Extensibility

Open with: "If time allows, interviewers will sometimes add small twists to test whether your
design can evolve cleanly. You typically won't need to fully implement these changes -- just
explain how your classes would adapt."

Then: "The depth and quantity of extensibility follow-ups correlate with the candidate's target
level. Junior candidates often won't get any; mid-level may get one or two; senior candidates
may be asked to go into more depth."

Minimum 5 follow-up questions. Format each as a numbered header:

  ### N. "How would you [change]?"

  One paragraph answer. Must:
  - Name exactly which class(es) change and why (which field, method, or interface)
  - Name which class(es) do NOT change (this is the point)
  - Explain WHY the unchanged classes don't need to change (the design absorbed the change)
  - Include a short code snippet for non-trivial changes

---

### What is Expected at Each Level

Three subsections: Junior, Mid-level, Senior.

Each is a paragraph (not bullet points) describing what the interviewer is specifically
looking for at that level for this problem. Name concrete signals:
  - Junior: "I expect you to..." / "If you can... you're doing well."
  - Mid-level: "I expect a cleaner separation... without needing guidance." Name the specific
    signals (which interface, which return type, which design decision).
  - Senior: "Senior candidates should produce a design I'd be comfortable reviewing as
    production code." Name the specific things they proactively explain (not just implement).

---

## STEP 4: Create [QUESTION_NAME]_WHITEBOARD.md

Create a whiteboard companion document. This is what you write on the board in a 45-minute LLD interview.
No running code. No Go syntax. Pure whiteboard marks -- boxes, arrows, pseudocode.
No em-dashes anywhere.

Structure it with these sections in this exact order:

### Step 1 - Requirements (~5 min)
Write requirements verbatim in a code block.
Include an "Out of scope" list. Marking out-of-scope signals discipline.
Add a "Say:" line with the two key extensibility signals you caught.

### Step 2 - Entities (~3 min)
Show the filter test in a code block:
  Does it own changing state or enforce a rule? -> class
  Is it just data attached to something else?  -> field on that class
List every noun from requirements and classify it.

Then add a "Why each design entity exists" subsection with the two rules stated explicitly:
  Rule 1 - Single Responsibility: ...
  Rule 2 - Dependency Inversion (Strategy Pattern signal): ...
Then for each non-obvious service or interface, show the reasoning as a code block:
  ServiceName - Why not put this method in [Orchestrator]?
    [Orchestrator] would then have N independent reasons to change:
      1. [concern A]
      2. [concern B]
    Those are independent. If [concern B] changes, [Orchestrator] should not need a rewrite.

### Step 3 - Relationships (~3 min)
Draw an ASCII box-and-arrow diagram (or mermaid). No UML needed.
Add a "Say:" line pointing out where the interface dependency goes.

### Step 4 - Class Outlines (~10 min)
Add this convention block first:
  Convention: + = public (accessible from outside)
              - = private (accessible only within this class)
  Why it matters: private fields force callers to use the API (methods). You can change the
  internal representation without breaking any caller. Public fields mean any caller can read
  or write them directly; changing them breaks callers.

Then one ASCII box per class:
  State: list each field with + or - prefix and a brief inline note explaining visibility choice
  Behavior: list each method with + prefix

After each box, add "Say for [field/method]:" lines explaining non-obvious decisions:
- Why a key field is private (what would break if it were public)
- Why a return type is (bool, error) instead of error
- Why the enum is better than a bool flag
- Why the interface dependency is not a concrete type

### Step 5 - Pseudocode (~10 min)
3 key methods. Write in plain pseudocode -- no types, no imports.
Happy path first, then edge cases.
After each method, add a "Say:" line with the critical insight (ordering, return type, etc.).

### Step 6 - Verification Trace (~3 min)
Trace a concrete scenario turn by turn.
For each turn show: input, validations, state changes, counter after.
End with a "Check:" line confirming invariants held.

### Step 7 - Extensibility (~5 min)
Table: Follow-up | What changes | What stays the same.
The "What stays the same" column is the point.

### Whiteboard Summary
Show what is physically on the board when time is called (column layout).

### Phrases to have ready
Table: Moment | What to say.
Cover: before drawing entities, deciding against a class, introducing each service,
introducing the interface, before writing pseudocode, after the trace, when time runs out.

---

## STEP 5: Update the demo in main.go

Design a demo sequence that tells a coherent story:
- Shows the happy path (normal successful actions)
- Shows at least one rejection/failure (invalid input, constraint violation)
- Shows the retry behavior after failure
- Shows all major actors participating (if two players, both should do something interesting)
- Each playMove/action call must have a comment that is factually accurate about
  which entity acts and what happens

After the final fix, run go run . and confirm the printed output matches every comment.

---

## Formatting rules (apply to all output)

- No em-dashes (use "and", "or", "because", "which" to connect clauses instead)
- No emojis
- Textbook-style explanations in the markdown (clear, precise, educational)
- Brief explanatory comments in Go (one or two lines, explain the why)
- Table of contents is not needed
- Do not create any extra files beyond the two .md files ([LLD].md and [WHITEBOARD].md) and the .go fixes
- Keep the implementation simple and readable: a junior engineer should be able to follow
  the code without any explanation
- Error messages must be specific and descriptive, not generic strings like "error" or "invalid"
```

---

## Placeholders to replace

| Placeholder | Example |
|---|---|
| `[FOLDER PATH]` | `/Users/rishu.kumar/Developer/golang_low_level_design/go_elevator_lld` |
| `[QUESTION NAME]` | `Elevator System` |
| `[one sentence about what the system does]` | `Multiple elevators serve floor requests in a building` |
| `[QUESTION_NAME]_LLD.md` | `ELEVATOR_LLD.md` |
| `[QUESTION_NAME]_WHITEBOARD.md` | `ELEVATOR_WHITEBOARD.md` |

---

## What this produces

| Output | Description |
|---|---|
| Fixed .go files | All bugs resolved, build and vet clean |
| Interview-ready comments | Every design decision explained in-file |
| `[QUESTION]_LLD.md` | Hello Interview-style breakdown: requirement derivation tables, Bad/Good callouts, labeled pseudocode blocks, alternative discussions, Final Class Design, numbered extensibility Q&A, What is Expected at Each Level paragraphs |
| `[QUESTION]_WHITEBOARD.md` | 45-min interview script: entities, class outlines with +/-, pseudocode, trace, phrases |
| Accurate main.go demo | Output matches comments, covers happy path and failures |

---

## Questions this has been used on

- Board Game (board_game folder) -- completed and verified

# LRU Cache LLD Review Prompt

Use this prompt once you have a Go implementation in the `lru_cache/` folder.
Copy the block below and send it as-is - all placeholders are already filled in.

---

## The Prompt

```
I have a Go LLD implementation at /Users/rishu.kumar/Developer/golang_low_level_design/lru_cache for the question: "LRU Cache"
Brief description: A fixed-capacity cache that evicts the least recently used entry when full, supporting O(1) get and put via a HashMap fused with a doubly linked list.

Do the following in order. No em-dashes anywhere. No emojis.

---

## STEP 1: Review and fix all bugs

Read every .go file. Find and fix:

1. Logic bugs (inverted conditions, wrong operator, off-by-one, wrong variable used)
2. Typos in identifiers, method names, field names
3. Duplicate code that should be consolidated
4. Unreachable code (comments or statements after a return)
5. Incorrect error handling (errors that are silently dropped, wrong error propagated)
6. Missing bounds/nil checks that cause panics
7. Incorrect return types
8. Hardcoded values that should be dynamic
9. Missing validation on constructor inputs (e.g. NewLRUCache with capacity <= 0)
10. go.mod version if it uses a non-existent Go version

LRU-specific bugs to look for:
- get on a missing key must NOT move anything in the list
- put on an existing key must update the value AND promote to MRU (not just update the value)
- eviction must happen BEFORE inserting the new node, not after
- the key must be stored inside the Node struct so eviction can delete the key from the map in O(1)
- sentinel head and tail nodes must be wired to each other at construction, not left nil
- pointer update order in remove/addToFront: always set the new node's prev/next first, then update neighbors -- wrong order corrupts the list
- concurrent get + put: get is NOT read-only (it mutates list order), so a plain read lock is insufficient; either use a full mutex or document the choice
- capacity of 1: eviction on every put that introduces a new key -- test this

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
You should be able to describe it in one sentence:
  "LRUCache.Put -> check map -> DoublyLinkedList.Remove + AddToFront -> map.delete for evicted key"
If you cannot, the layering is wrong. Simplify or restructure.

**Class responsibilities**

Node: stores key, value, prev, next. Must store the key (not just value) so eviction can delete the right map entry.
DoublyLinkedList: owns all pointer manipulation (addToFront, remove, removeLast). No map awareness.
LRUCache: owns the map and the list. Coordinates the two. Public API surface is only Get and Put.

If a class only exists to satisfy a naming convention without real behavior, remove it.

**Missing methods**
Add any method that an interviewer would naturally expect but is missing.
Common gaps: Len() int, Cap() int, Clear(), Stats() (hit rate, miss rate).
Do not add methods speculatively -- only add what the requirements imply.

**Over-engineering**
Remove any interface that has only one concrete implementation and no stated
extensibility requirement. Remove any service layer that only delegates.

**Under-engineering**
Add validation on constructor parameters: capacity <= 0 is invalid input.
Add descriptive error messages. An interviewer notices generic "error" strings.

**Simplicity**
Prefer flat, readable code over clever abstractions.
If a method is three lines, it probably does not need its own helper.

---

## STEP 2: Add interview-ready comments to all Go files

Add comments to each file. Follow these rules:
- Comments explain the WHY (design decision, pattern, principle), not the WHAT
- Keep comments brief -- one or two lines maximum
- Do not state the obvious
- No em-dashes in any comment

For each file, add:

**Package-level comment (top of file):**
One sentence stating the single responsibility of this file/struct and when it changes.

**Interface declarations:**
If the file declares an interface, explain:
- Which design pattern it represents
- Why an interface is used here instead of a concrete type
- Which OOP principle it demonstrates

**Key design decisions to call out for LRU Cache:**
- Why the key is stored inside the Node (O(1) eviction without map scan)
- Why sentinel head/tail nodes are used (eliminates nil checks on empty-list and boundary operations)
- Why get needs a write lock, not a read lock (it mutates list order)
- Why eviction happens before insert (capacity invariant must hold at all times)
- Why the map stores a pointer to the Node, not the value (direct O(1) pointer access for list ops)
- Why DoublyLinkedList is a separate struct (encapsulates pointer mutation; LRUCache stays readable)

Do NOT add comments to obvious getters/setters or self-explanatory assignments.

---

## STEP 3: Create LRU_CACHE_LLD.md

Create a comprehensive markdown file following the HelloInterview LLD breakdown format exactly.
No em-dashes anywhere in the file.

Structure it with these sections in this exact order:

### Understanding the Problem
- Restate the interview prompt as it would typically appear
- Explain the core design challenge in one paragraph: why a single data structure cannot achieve O(1) for both lookup and ordered eviction, and how the HashMap plus doubly linked list fusion solves it

### Requirements

#### Clarifying Questions
Write a realistic back-and-forth conversation between You and Interviewer.
Cover these themes: key/value types, missing-key return value, recency on put-of-existing-key,
thread safety, TTL, weight-based capacity, metrics.
Minimum 8 exchanges. Format:
  **You:** "question"
  **Interviewer:** "answer"

#### Final Requirements
Write a code-block formatted requirements list:
  Requirements:
  1. get(key): return value if present (marks as recently used); return -1 (or error) if absent
  2. put(key, value): insert or update; mark as most recently used; evict LRU item if at capacity
  3. Capacity is a constructor parameter and is fixed
  4. Both operations run in O(1) average time
  5. Thread-safe: get is not read-only (it promotes) so all operations require mutual exclusion

  Out of scope:
  - TTL / expiry
  - Weight-based capacity
  - Persistence or distributed caching
  - LFU or other eviction policies

### Core Entities and Relationships
- Scan requirements for meaningful nouns
- Apply the filter: does this thing maintain state or enforce rules? -> class. Otherwise -> field.
- Table: Entity | Responsibility
- ASCII relationship diagram showing which class owns or uses which
- Explain the key insight: why the Node must store the key (not just the value)
- Call out the sentinel pattern and what problem it solves

### Class Design
One subsection per class: Node, DoublyLinkedList, LRUCache (and Cache interface if used).
For each class:
- One paragraph explaining its role and what it deliberately does NOT know about
- State table: Field | Type | Purpose
- Behavior table: Requirement | Method
- Pseudocode class sketch (not Go syntax, language-agnostic):
    class Foo:
        - field: Type
        + Method(params) returnType
- For LRUCache: show the BAD alternative (using a slice or singly linked list) and explain why DLL + HashMap is better
- For DoublyLinkedList: explain why it is separated from LRUCache (encapsulation of pointer mutation)

### Implementation
One subsection per key method. Cover these four:
  1. Get(key)
  2. Put(key, value) -- include both the update-existing and insert-new paths
  3. removeFromList (or equivalent internal method)
  4. addToFront (or equivalent internal method)

For each method:
  **Core logic:** numbered steps
  **Edge cases:** bullet list of failure scenarios and what happens
  Pseudocode block

### Verification
Trace through this concrete scenario step by step (capacity = 3):
  put(A, 1), put(B, 2), put(C, 3), get(A), put(D, 4) -> evicts B (LRU), get(B) -> miss

For each step show:
- Which operation runs
- What the input is
- What validations run and their results
- What state changes in the map and list (show list order: MRU ... LRU)
- What the size becomes after

End with a "Final state" block showing the map contents and list order.
State which invariants the trace verifies (capacity bound, LRU eviction order, O(1) path).

### Extensibility
Minimum 7 "How would you..." follow-up questions with answers.
Cover: thread safety with striped locking, TTL, weight-based capacity, hit/miss metrics,
LFU instead of LRU, persistence, and distributed caching.
Each answer must:
- Name exactly which class(es) change
- Name which class(es) do NOT change
- Show a code snippet if the change is non-trivial

### Design Patterns Used
One subsection per pattern:
- Facade (LRUCache hiding HashMap + DLL complexity)
- Composition (LRUCache has-a DoublyLinkedList and has-a map)
- Sentinel / Null Object (dummy head/tail nodes)

For each:
- **Where:** which interface/struct
- **Why:** what requirement or design signal triggered it
- **Interview signal:** one sentence on what word/requirement in a problem statement should trigger this pattern

### OOP Principles Applied
Cover: SRP, Encapsulation, Composition over Inheritance, DIP (via Cache interface), OCP (swap to LFU without touching LRUCache).
For each: one paragraph with a concrete example from this codebase.

### What is Expected at Each Level
Three subsections: Junior, Mid-level, Senior.
Each subsection: 3-5 sentences describing what the interviewer looks for at that level for LRU Cache specifically.

Guidance:
- Junior: recognizes HashMap + some ordered structure; correct eviction on put; may start O(n) and optimize
- Mid: goes directly to HashMap + DLL; sentinel nodes; key inside Node; proves O(1); handles all edge cases
- Senior: immediately asks about thread safety; explains why get needs a write lock not read lock;
  discusses striped locking tradeoff; proposes TTL and metrics without being asked;
  defines a Cache interface enabling swap to LFU

---

## STEP 4: Update the demo in main.go

Design a demo sequence that tells a coherent story:
- Shows put of three items filling the cache to capacity
- Shows get of an item (promotes it to MRU)
- Shows put of a fourth item triggering eviction of the LRU item
- Shows get of the evicted key returning -1 (miss)
- Shows put of an existing key (update value and promote, no eviction)
- Each call must have a comment that is factually accurate about what happens

After the final fix, run go run . and confirm the printed output matches every comment.

---

## Formatting rules (apply to all output)

- No em-dashes (use "and", "or", "because", "which" to connect clauses instead)
- No emojis
- Textbook-style explanations in the markdown (clear, precise, educational)
- Brief explanatory comments in Go (one or two lines, explain the why)
- Table of contents is not needed
- Do not create any extra files beyond LRU_CACHE_LLD.md and the .go fixes
- Keep the implementation simple and readable: a junior engineer should be able to follow
  the code without any explanation
- Error messages must be specific and descriptive, not generic strings like "error" or "invalid"
```

---

## Placeholders (already filled)

| Placeholder | Value |
|---|---|
| Folder path | `/Users/rishu.kumar/Developer/golang_low_level_design/lru_cache` |
| Question name | `LRU Cache` |
| Brief description | `A fixed-capacity cache that evicts the least recently used entry when full, supporting O(1) get and put via a HashMap fused with a doubly linked list` |
| Output markdown | `LRU_CACHE_LLD.md` |

---

## What this produces

| Output | Description |
|---|---|
| Fixed .go files | All bugs resolved, build and vet clean |
| Interview-ready comments | Every design decision explained in-file |
| `LRU_CACHE_LLD.md` | Full HelloInterview-style breakdown |
| Accurate main.go demo | Output matches comments, covers happy path and eviction |

---

## LRU Cache-specific implementation notes (reference while building)

**Core data structure insight:**
A HashMap alone gives O(1) lookup but cannot track access order.
A singly linked list tracks order but middle removal is O(n) without a predecessor pointer.
A doubly linked list gives O(1) removal from any position IF you already hold a pointer to the node -- which the HashMap provides.
The fusion: `map[key]*Node` + DLL gives O(1) for all four operations: lookup, promote, evict tail, insert head.

**Key must live inside Node:**
On eviction, the cache removes the tail node from the DLL and must also delete its key from the map.
If the key is not stored in the Node, finding it requires an O(n) map scan.
Solution: every Node carries both key and value.

**Sentinel nodes eliminate boundary conditions:**
Initialize with a dummy head and dummy tail wired to each other.
Every real node sits between head and tail.
addToFront always inserts after head; removeLast always removes the node before tail.
No nil checks anywhere in the DLL operations.

**Thread safety note (senior signal):**
get is not a read-only operation -- it promotes the accessed node to MRU.
A `sync.RWMutex` read-lock on get would allow concurrent get calls to race on list pointer updates.
Use `sync.Mutex` (full mutual exclusion) for correctness, or document the tradeoff explicitly.

**Pointer update order (common bug):**
When adding a node after head:
  node.prev = head
  node.next = head.next
  head.next.prev = node  // must set neighbor's back-pointer BEFORE overwriting head.next
  head.next = node
Wrong order corrupts head.next.prev before you can dereference it.

**Edge cases checklist:**
- get on missing key: return miss sentinel, do NOT touch list
- put on existing key: update value AND promote (not just update value)
- put when at capacity: evict tail BEFORE inserting new node
- capacity = 1: every put of a new key evicts the previous entry
- get on empty cache: map lookup misses, return sentinel, done

---

## Questions this prompt has been used on

- LRU Cache (lru_cache folder) -- prompt created, implementation pending

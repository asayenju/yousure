# Spec: assign risk levels (#9)

## Context
#9 says "rank changes and assumptions by risk". It is done when the levels are defined with criteria and each note carries a level.

Every note already has a required `risk` of `low`, `medium` or `high`. What is missing:
- `skills/yousure/SKILL.md` says how to treat each level, not how to choose one.
- The criteria are three provisional lines in `docs/notes-format.md` and `docs/prd-notes.md`.
- Calling a note `low` skips the quote check, and nothing stops a saved level being lowered to get past it.
- Notes at the same level have no order, but #12 asks at most 3 questions.

## What
1. Levels defined by the harm if the claim is wrong, with a checklist and examples.
2. `notes save` rejects lowering a saved note's level while its code is unchanged.
3. Ties are broken by the order of notes in the file: the agent keeps the worst first.
4. The format doc, skill and PRD state these rules.

## Why
The level decides which quotes are verified, what the author is asked, which lines are marked risky (#31) and what the recall eval scores (#21, #23). Go cannot judge danger, so the agent chooses the level and Go guards only what it can check mechanically.

Not chosen: instructions only (nothing stops a downgrade); Go minimum levels by path or keyword (false alarms, depends on the language); weighing likelihood (the agent's confidence cannot be checked); a `rank` field (changes the version 1 format).

## How

### A. Criteria (`docs/notes-format.md` Risk section, and `SKILL.md`)
Ask: **if this claim is wrong, what happens?** Size of the change and the agent's confidence do not matter.

| Level | Use it when being wrong could |
|---|---|
| `high` | delete, overwrite or migrate stored data; repeat a side effect (retried or re-run payment, email, write); open a security hole (login, permissions, secrets, input reaching a query, shell or path); send data outside; crash, hang or corrupt shared state (including races) |
| `medium` | otherwise change what a user or caller sees: conditions, bounds, defaults, error handling, output or interface shape, dependency versions, removed or skipped tests |
| `low` | change nothing anyone sees: comments, formatting, doc wording, log text, renames with every caller updated |

- If unsure between two levels, take the higher.
- The same test applies to all four note types. For `rejected` and `verification`, ask what happens if that choice or that gap turns out to matter.
- Examples: retrying a non-idempotent API call is `high`; an off-by-one in pagination is `medium`; renaming a private variable is `low`.

### B. No downgrade (new `internal/notes/risk.go`)
`Save` (`internal/notes/store.go`) already loads the saved file with `previousFile(path)`. Load it once and pass it to both `verify` and the new check.

For each note whose `id` is in the saved file with a higher level, decide whether its code is unchanged:

| Saved note | Unchanged when | Result of lowering |
|---|---|---|
| Has an anchor | the saved snippet is still in the saved anchor file (moved lines count) | Rejected |
| No anchor | the `text` is the same | Rejected |
| Otherwise | the code or claim changed | Allowed |

- The error names the note ids and says to keep the saved level.
- Raising a level is always allowed.
- Read the file the way `gaps.go` does (`fileLines`), so CRLF endings match.

### C. Order (`docs/notes-format.md` "Asking", and `SKILL.md`)
Questions go highest level first, then in file order. When saving, the agent puts the worst notes first; on a later run it may reorder, keeping every `id`. `Save` already preserves order, so no code changes. #12 applies the order.

### D. Docs
Replace "Provisional risk levels (refined in #9)" in `docs/prd-notes.md` with a pointer to the format doc, so the criteria live in two places only (the doc and the skill, which the agent reads at run time).

## Limits
- A note marked `low` the first time is still unchecked.
- Deleting a note and adding it again under a new `id` gets past the rule.
- Unchanged means the snippet survives, so edits elsewhere in the anchor do not count. A renamed file counts as changed.
- If you disagree that a note is risky, its level still cannot be lowered until the code changes.

## Tasks (test first)
Branch `feat/risk-levels` from `feat/notes-grounding` (PR #42 is still open).

0. Copy this spec to `docs/superpowers/specs/2026-12-23-risk-levels-design.md` and commit it.
1. `internal/notes/risk_test.go`, then `risk.go`, then the call in `Save`.
2. Criteria and order in `docs/notes-format.md` and `skills/yousure/SKILL.md`.
3. PRD pointer.

## Verification
- `go test ./...` and `go vet ./...`, with tests for: high to low rejected; high to medium rejected; raise allowed; moved snippet rejected; changed or deleted code allowed; unanchored note with same and changed text; CRLF file; no saved file.
- Manual, in a scratch repo: save a `high` note, save it again as `low` (rejected), change the code, save as `low` (accepted).
- Not testable yet: whether the agent picks the right level. The command is still a stub; the planted-risk eval (#21, #23) measures that.

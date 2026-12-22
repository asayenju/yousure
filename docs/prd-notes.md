# PRD: yousure notes (data model, #7)

## Context
yousure records why the agent changed code and asks the author about the riskiest parts. #7 asks for the format of `.prnotes/<branch>.json`. Questions (#12), saving (#16), the PR body (#18) and evals (#23, #33) all depend on it.

## What
One JSON file per branch holding a list of **intents** (tasks) and a list of typed **notes**.

```json
{
  "version": 1,
  "branch": "retry-sync",
  "intents": [{ "id": "i1", "text": "Retry failed API calls in the sync job" }],
  "notes": [
    {
      "id": "n1",
      "intent": "i1",
      "type": "assumption",
      "text": "call_api is safe to retry",
      "why": "no reason recorded",
      "risk": "high",
      "evidence": null,
      "decidedBy": "agent",
      "anchor": { "file": "sync/client.py", "start": 40, "end": 58, "snippet": "for attempt in range(3):" },
      "status": "unconfirmed",
      "answer": null,
      "previous": null
    }
  ]
}
```

| Field | Values and rule |
|---|---|
| `type` | `change`, `assumption`, `rejected`, `verification` (what was run or left untested) |
| `text` | One line: the claim |
| `why` | Reason, or `no reason recorded`. For `rejected`, why it was rejected |
| `risk` | `low`, `medium`, `high` |
| `evidence` | `{ "speaker": "user" or "agent", "quote": "..." }` or null |
| `decidedBy` | `user` or `agent` |
| `anchor` | File, lines and snippet; null if the note has no code location |
| `status` | `unconfirmed`, `confirmed`, `corrected` |
| `answer` | The author's correction, or null |
| `previous` | `{ "text", "status", "answer" }` from before the last change, or null |

**Risky lines** are high or medium notes with an anchor.

### Rules
1. **Grounding.** A `high` or `medium` note needs a quote to carry a reason. With no quote, `why` must be `no reason recorded`; the note is still kept and can still be asked. `low` notes need no quote. No reason is ever invented.
2. **Reuse and modify.** Before writing, the agent reads the existing notes and edits them in place, keeping each `id`:

| On a later run | What happens to the note |
|---|---|
| Code and claim unchanged | Kept as is, not asked again |
| Code moved, same text | Line numbers updated, `status` and `answer` kept |
| Code changed | `text`, `why`, `evidence`, `risk` and `anchor` updated; `status` reset to `unconfirmed`; old `text`, `status` and `answer` saved in `previous` |
| Code removed or claim no longer applies | Note deleted |
| New claim | New note added |

`previous` is null until a note is modified and holds only the last version.
3. **Asking.** Take `assumption` notes that are `unconfirmed`, highest risk first, at most 3. A skipped one stays `unconfirmed`.
4. **Privacy.** The file stays local and uncommitted. Quotes are not copied into the PR.

### Provisional risk levels (refined in #9)
- `high`: wrong means data loss, duplicate side effects, a security hole or an outage.
- `medium`: wrong means incorrect behavior a user would see.
- `low`: cosmetic or internal.

### Not in v1
Side effects, test changes (#30), follow-ups. Each can be added later as a new `type`.

## Why
- One list with shared fields lets the agent pick questions with one filter (type, status, risk).
- Quotes on risky notes make grounding checkable without bloating low-risk ones.
- Reuse saves time and avoids asking the same question twice.
- Snippets catch notes whose line numbers have moved.

## How
- The agent writes the notes from its own session; no extra model calls.
- The Go helper does the mechanical parts: `yousure notes load` returns the notes and flags any whose snippet is no longer in the file; `yousure notes save` validates JSON from stdin and writes it.
- Matching "same claim" is the agent's judgment; checking the snippet is Go's.
- Branch names with slashes map to nested folders.

## Task slices

| # | Slice | Files | Done when | Issue |
|---|---|---|---|---|
| 1 | Format doc and example | `docs/notes-format.md`, `README.md` | Fields and rules documented, example parses | #7 |
| 2 | Types and validation, test first | `internal/notes/` | Bad type, risk or status, and a reason without a quote on high/medium, are rejected | #8, #16 |
| 3 | Load and save commands | `internal/notes/`, `cmd/yousure/main.go` | Round trip works, including `feature/x`; `.prnotes/` is excluded from git | #16 |
| 4 | Moved or changed snippets | `internal/notes/` | `load` flags stale notes | #16 |
| 5 | Skill writes and reuses notes | `skills/yousure/SKILL.md` | A second run creates no duplicates | #6, #9, #11 |
| 6 | Skill asks and records answers | `skills/yousure/SKILL.md` | At most 3 questions, skippable, answers saved | #12, #13 |

Only slice 1 is needed to close #7. Slices 2–4 extend `run()` in `cmd/yousure/main.go`, following its existing tests in `main_test.go`.

## Verification
- `jq . ` on the example.
- `go test ./...` after slices 2–4.
- `claude --plugin-dir .`, run `/yousure:yousure` twice on a sample change: notes written once, confirmed answers not asked again.

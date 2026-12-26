# Notes format (version 1)

yousure keeps one JSON file per branch at `.prnotes/<branch>.json`. A slash in a branch name becomes a folder: `feature/x` is saved as `.prnotes/feature/x.json`.

The file is local and is not committed. Its quotes are not copied into the pull request.

This page is the specification. `yousure notes load` prints the file for the current branch, and `yousure notes save` checks JSON from stdin and writes it. `save` adds `.prnotes/` to `.git/info/exclude`, so git ignores the folder without any change to your `.gitignore`. Unknown fields are rejected.

## Example

```json
{
  "version": 1,
  "branch": "retry-sync",
  "intents": [
    { "id": "i1", "text": "Retry failed API calls in the sync job" }
  ],
  "notes": [
    {
      "id": "n1",
      "intent": "i1",
      "type": "change",
      "text": "Retry call_api up to 3 times with backoff",
      "why": "The user asked for retries on failed calls",
      "risk": "medium",
      "evidence": { "speaker": "user", "quote": "retry the API calls when they fail" },
      "decidedBy": "user",
      "anchor": { "file": "sync/client.py", "start": 40, "end": 58, "snippet": "for attempt in range(3):" },
      "status": "unconfirmed",
      "answer": null,
      "previous": null
    },
    {
      "id": "n2",
      "intent": "i1",
      "type": "assumption",
      "text": "call_api is safe to retry",
      "why": "no reason recorded",
      "risk": "high",
      "evidence": null,
      "decidedBy": "agent",
      "anchor": { "file": "sync/client.py", "start": 44, "end": 44, "snippet": "response = call_api(items)" },
      "status": "confirmed",
      "answer": null,
      "previous": null
    },
    {
      "id": "n3",
      "intent": "i1",
      "type": "verification",
      "text": "The retry path has no test",
      "why": "no reason recorded",
      "risk": "medium",
      "evidence": null,
      "decidedBy": "agent",
      "anchor": null,
      "status": "unconfirmed",
      "answer": null,
      "previous": null
    }
  ]
}
```

## Fields

Every field is required. "Or null" means the key is present with the value `null`.

### File

| Field | Type | Meaning |
|---|---|---|
| `version` | number | Format version, `1` |
| `branch` | string | Git branch name |
| `intents` | list | The tasks the changes serve |
| `notes` | list | Everything recorded |

### Intent

| Field | Type | Meaning |
|---|---|---|
| `id` | string | Unique in the file, such as `i1` |
| `text` | string | The task, in one line |

### Note

| Field | Type | Meaning |
|---|---|---|
| `id` | string | Unique in the file, such as `n1`. Never changes |
| `intent` | string | The `id` of an intent |
| `type` | string | `change`, `assumption`, `rejected` or `verification` |
| `text` | string | The claim, in one line |
| `why` | string | The reason, or `no reason recorded`. For `rejected`, why the option was rejected |
| `risk` | string | `low`, `medium` or `high` |
| `evidence` | object or null | `speaker` (`user` or `agent`) and `quote`, taken from the session |
| `decidedBy` | string | `user` or `agent` |
| `anchor` | object or null | `file` (path from the repository root), `start` and `end` (line numbers, inclusive) and `snippet` (text copied from those lines). `notes save` adds `hash`, of those lines. Null if the note has no place in the code |
| `status` | string | `unconfirmed`, `confirmed` or `corrected` |
| `answer` | string or null | The author's correction. Set only when `status` is `corrected` |
| `previous` | object or null | `text`, `status` and `answer` from before the last change |

### Note types

| Type | Records |
|---|---|
| `change` | What changed |
| `assumption` | Something taken to be true without checking |
| `rejected` | An option considered and not used |
| `verification` | What was run, or what was left untested |

Risky lines have no type of their own. They are the `medium` and `high` notes that have an anchor.

## Rules

### Grounding

- No reason is ever invented on a `medium` or `high` note.
- A `medium` or `high` note may give a reason only if `evidence` holds a quote. Without one, `why` is `no reason recorded`. The note is still kept and can still be asked about.
- On a `medium` or `high` note, `decidedBy` may be `user` only with a quote from the user.
- A `low` note needs no quote. The agent gives the reason in its own words, and nothing about it is checked.

### Quote check

`notes save` looks for each `medium` and `high` quote in the current Claude Code session, including its subagents:

- A `user` quote must be in something the user typed or answered. An `agent` quote must be in the agent's replies. File contents, tool calls and their output do not count.
- A quote is at least 10 characters, copied exactly from one message. Only differences in spacing are ignored.
- A quote that is not found rejects the save.
- A quote already saved on the same note is not checked again, so it survives into a later session.
- If the session cannot be read, the save still succeeds. Unchecked quotes are dropped, with a warning.

The check shows that the words were said, not that they support the reason.

### Unexplained lines

`yousure notes gaps [--base <ref>]` lists every change that no note covers, as `{ "file", "start", "end", "why": "no reason recorded" }`. Changes are counted from where the branch left `--base`, or the default branch, up to the files as they are now, including new files that git does not ignore.

- A note covers its anchor lines only if its `snippet` is within them.
- Deleted lines are reported at the line before them.
- A deleted or binary file is reported once, with `start` and `end` 0.
- On a branch stacked on another, pass the parent as `--base`.

### Risk

The level answers one question: if this claim is wrong, what happens? The size of the change and how sure the agent is do not matter.

| Level | Use it when being wrong could |
|---|---|
| `high` | Delete, overwrite or migrate stored data. Repeat a side effect, such as a retried or re-run payment, email or write. Open a security hole: login, permissions, secrets, or input reaching a query, shell or path. Send data outside. Crash, hang or corrupt shared state, including through a race |
| `medium` | Otherwise change what a user or caller sees: conditions, bounds, defaults, error handling, the shape of output or an interface, dependency versions, removed or skipped tests |
| `low` | Change nothing anyone sees: comments, formatting, doc wording, log text, renames with every caller updated |

- When unsure between two levels, take the higher.
- The same test applies to all four note types. For `rejected` and `verification`, ask what happens if that choice or that gap turns out to matter.
- Examples: retrying a call that is not safe to repeat is `high`, an off-by-one in pagination is `medium`, and renaming a private variable is `low`.

`notes save` rejects a lower level on a saved note while what it is about has not changed: its saved `snippet` is still in the file, or, for a note with no anchor, its `text` is the same. This catches a note being lowered to get past the quote check. It does not check the level a note starts with.

### Later runs

The agent reads the existing file first and edits notes in place, keeping each `id`.

| What happened | Result |
|---|---|
| Code and claim unchanged | Note kept. Not asked again once `confirmed` or `corrected`; an `unconfirmed` one can be asked again |
| Code moved, or only its indentation changed | `start`, `end` and `snippet` updated, `status` and `answer` kept |
| Code changed | `text`, `why`, `evidence`, `risk` and `anchor` updated. Old `text`, `status` and `answer` saved in `previous`. `status` set to `unconfirmed` and `answer` to null |
| Code removed, or the claim no longer applies | Note deleted |
| Code changed to fix a note's own correction | `anchor` updated. `text`, `status` (`corrected`), `answer` and `previous` kept. Not asked again. This overrides the two rows above, for that note only |
| New claim | Note added with a new `id` |

`previous` holds only the last version.

The helper does not leave the first rows to the agent. Each anchor's `hash` is of its lines with every line trimmed. `notes load` looks for those lines in the file and takes the nearest copy: if it finds one, it moves `start` and `end` there, and if it finds none, it sets a `confirmed` or `corrected` note to `unconfirmed`, with what it was in `previous`, and writes that back. `notes save` does the same for a note still sent as `confirmed`; it leaves a `corrected` one, since the fix for a correction changes its code. Any other change to the lines counts, a comment or a reformat too: asking again is safer than calling changed code confirmed. A note saved without a `hash` is checked by its `snippet`.

### Questions

Ask about `assumption` notes that are `unconfirmed`, `medium` or `high`, and about code the agent wrote, highest risk first. The default is at most 3; the author can ask for another number for one run, including 0. Notes of the same level are asked in the order they appear in the file, so the agent keeps the worst first. Only an answer to one of these questions changes a note from `unconfirmed`; something said earlier in the session does not.

Nothing is asked if a run publishes changes (uncommitted ones in the task's files, and commits not yet pushed) and every one of them is low risk.

A yes, or typed text that agrees, makes it `confirmed`. A no, or typed text that disputes the claim, makes it `corrected`, and the code is fixed before the commit. A skipped question, or text that neither agrees nor disputes, leaves it `unconfirmed` and does not stop the run. Pressing Esc on the question is different: it interrupts Claude and stops the run, so pick `Skip` to carry on.

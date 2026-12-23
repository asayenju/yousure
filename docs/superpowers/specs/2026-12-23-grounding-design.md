# Spec: ground every reason in the session (#8)

## Context
#8 says "never invent a reason". It is done when unexplained lines say "no reason recorded". Today `internal/notes` checks only the shape of a note: a made-up quote passes, a changed line with no note says nothing, and `skills/yousure/SKILL.md` gives the agent no rules.

**Your decisions:** check quotes against the session transcript; treat every uncovered changed line as unexplained; leave low-risk notes alone, for speed.
**Low risk:** the AI is trusted to say why it made the change. Its own explanation counts as the reason, with no quote and no check. "No reason recorded" is for medium and high notes without a quote, and for lines no note covers.

## What
1. `notes save` verifies the quotes on medium and high notes against the session.
2. A new `notes gaps` command lists changed lines that no note covers, each as `no reason recorded`.
3. On medium and high notes, `decidedBy: "user"` requires a quote from the user. (My addition: otherwise a decision can be pinned on you with no proof.)
4. The format doc and skill state these rules.

## Why
A reviewer can trust a reason only if it was really said, and can trust the list of reasons only if the gaps in it are visible. Both checks are local: no model calls, nothing sent anywhere.

Not chosen: instructions only (nothing catches a made-up quote); rejecting low-risk reasons too (slower, your call).

## How

### A. Read the session: new `internal/session/`
- Find the transcript from `CLAUDE_CODE_SESSION_ID`: `<config>/projects/*/<id>.jsonl`, where `<config>` is `CLAUDE_CONFIG_DIR` or `~/.claude`. Include `<id>/subagents/*.jsonl` if present.
- **User text:** typed messages, plus answers to `AskUserQuestion` (stored as tool results).
- **Agent text:** assistant text blocks.
- **Never counted:** other tool results (file contents), tool call inputs (the agent's own `notes save` JSON would prove itself), thinking, injected messages (`isMeta`), system reminders, compaction summaries, command output.
- In subagent files, the "user" prompt was written by the agent, so it counts as agent.
- Matching: collapse whitespace, otherwise exact and case-sensitive. A quote needs at least 10 characters, so "yes" cannot match anything.

### B. Verify on save: `internal/notes/store.go`
- `Save` takes a small `Said` interface (`Contains(speaker, quote) bool`) and returns warnings.
- A quote that is not found **rejects** the save and names the note ids. The agent then sets `evidence: null` and `why: "no reason recorded"`.
- A quote already in the saved file (same id, speaker and quote, and medium or high then too) is not re-checked, so notes from an earlier session survive. The second condition stops an unchecked low note being raised to high.
- Transcript missing or unreadable: **do not block** (#13). Save, but drop unverifiable quotes, set `why` to `no reason recorded`, set `decidedBy` to `agent`, and print a warning.

### C. Find unexplained lines: new `internal/notes/gaps.go`
`yousure notes gaps [--base <ref>]` prints `[{file, start, end, why}]`. It is computed each time, so the file format does not change.

- Base: merge-base of `HEAD` with `--base`, else `origin/HEAD`, `main`, `master`. Compare it with the working tree. With none found, show uncommitted changes and warn. In a repo with no commits, everything is new.
- Include untracked, non-ignored files. Skip `.prnotes/`.
- A note covers its anchor lines only if its snippet is really within those lines. A wrong anchor covers nothing.
- Report merged ranges, and drop ranges that are only blank lines.

| Edge case | Behavior |
|---|---|
| Note with `anchor: null` | Covers nothing |
| Only deleted lines | Reported at the line where they were; covered by an anchor touching that line |
| Deleted or binary file | Reported once, without line numbers (`start` 0) |
| Rename or mode change only | Not reported |
| Spaces or non-ASCII in paths | Read file names with `-z` |
| Edits by you or a formatter | Reported; that is correct, no reason was given |
| Stacked branch | Parent's lines appear unless `--base` names the parent |

### D. Rules for the agent
- `docs/notes-format.md`, Grounding: quotes are verified; copy them exactly; `decidedBy: "user"` rule; what `gaps` reports.
- `skills/yousure/SKILL.md`: a "Writing notes" section. Wiring the full command stays in #11.
  - Low risk: always give the reason in your own words, with `evidence: null`.
  - Medium and high: give a reason only with a quote, otherwise `no reason recorded`. Do not paraphrase into a quote or lower the risk to avoid the rule.
  - After saving, run `notes gaps`. Add low notes for low-risk changes you made yourself. Leave lines you did not write as unexplained.

## Assumptions and limits
- The transcript format is internal to Claude Code and may change. All parsing stays in `internal/session`, and failure falls back to "no reason recorded". **Check first** against a real transcript, including messages typed while the agent is working.
- A check proves a quote was said, **not** that it supports the reason.
- The agent chooses the risk level, so calling a note `low` skips every check. #9 should tighten the criteria.
- One very wide anchor can hide many lines.
- Work done in an earlier session, noted for the first time now, gets `no reason recorded`.
- Lockfiles and generated files will show as unexplained. Filtering them is left for later.

## Tasks (test first)
Branch `feat/notes-grounding` from `feat/notes-commands`, which leaves out the stub commit `8863746`.

0. Copy this spec to `docs/superpowers/specs/2026-12-23-grounding-design.md` and commit it.
1. `internal/session/` with hand-written JSONL fixtures (no real transcripts in the repo).
2. `decidedBy` rule in `validate()` (`internal/notes/notes.go`).
3. Verification in `Save`.
4. `gaps.go`, reusing `locate`, `gitOutput` and `notesPath` from `store.go`.
5. `cmd/yousure/main.go`: add `notes gaps`, pass the environment into `run`.
6. Format doc and skill.

## Verification
- `go test ./...`, with tests for: a made-up quote; a quote found only in a tool result or tool input; an `AskUserQuestion` answer; an old quote with no transcript; low raised to high; each row of the edge case table.
- Manual, in a scratch repo inside a Claude Code session: save a real quote (accepted), save an invented one (rejected), edit a file by hand and see it in `notes gaps`.

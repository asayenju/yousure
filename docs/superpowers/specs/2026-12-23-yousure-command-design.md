# Spec: the /yousure command (#10: #11, #12, #13, #14)

## Context
You finish a task, type `/yousure:yousure`, answer at most 3 one-line questions, and get an open PR. The engine exists: `notes load`, `notes save`, `notes gaps`, quote checking and risk levels. The flow that drives it does not: `skills/yousure/SKILL.md` still reports the version and stops.

## What
| Issue | Delivers |
|---|---|
| #11 | The command runs end to end: branch, notes, commit, push, PR |
| #12 | At most 3 questions; answers saved; wrong assumptions fixed before the commit |
| #13 | Skippable; no questions when nothing risky |
| #14 | One real run by the author; problems filed as issues |

Decisions: the skill runs `git` and `gh` itself (no new Go); only this task's files are committed; no prompt after the questions; a branch is made when on `main`; questions only for medium or high assumptions; changed-code detection waits.

## Why
This is the shortest path to something usable, and real runs will show what to move into Go (#17, #18). Go already guards the parts an agent could cheat on: quotes and risk levels.

## How

### The flow (`skills/yousure/SKILL.md`, replacing the stub text)
1. **Check.** Stop with a clear message outside a git repo or on a detached HEAD.
2. **Branch.** On the default branch, create one named after the task. This comes first because notes are stored per branch.
3. **Read.** `yousure notes load`, `git status`, the diff from the default branch.
4. **Pick files.** Those the agent changed for this task. List the others to the user and leave them.
5. **Write notes** by the existing "Choosing the risk level" and "Reasons" rules, reusing ids. `notes save`, then `notes gaps`.
6. **Ask** (#12). One `AskUserQuestion` call, at most 3 questions: `unconfirmed` `assumption` notes, `medium` or `high`, highest first, then file order. Options: Correct, Wrong, Skip; typing an answer is a correction.
7. **Record.** Correct → `confirmed`. Wrong or typed → `corrected` with `answer`. Skip or dismissed → stays `unconfirmed`. Save.
8. **Fix** corrected assumptions, run the project's tests, update the anchors, save. If the fix fails, stop before committing and say so.
9. **Commit** only the picked files: `git add <paths>`, then `git commit -- <paths>`, so anything already staged stays out.
10. **Push and PR.** Never force. `gh pr create`, or `gh pr edit` if the branch has one. At most 10 lines: 3-line summary, confirmed and corrected assumptions, where to look (skipped ones marked unconfirmed). No quotes from the session.

**Skip rules (#13):** no medium or high assumption about code the agent wrote → no questions, straight to commit. A skipped or unanswerable question never stops the run.

**No remote, or `gh` missing or signed out:** commit, say what is left to do, stop.

### Also
- A fix made because of a correction keeps `corrected` and is not asked again. `docs/notes-format.md` needs that exception.
- The skill's `allowed-tools` pre-approves only `yousure` and read-only `git`. Commit and push follow the user's own permission settings.
- The README status line is updated in #11.

### Testing (`test/e2e.sh`)
A skill cannot be unit tested, so the script builds a scratch repo with a local bare remote and a fake `gh` on `PATH` that records its arguments. It has Claude make a small change, then runs `/yousure:yousure` in the same session, and checks:
- the notes file, the branch, the commit's file list, the pushed ref and the PR body length;
- an unrelated dirty file stays uncommitted;
- a comment-only change asks nothing.

These runs cannot answer questions, so confirm and correct are covered by #14. It uses Claude usage and is run by hand, not in `go test`.

## Subagents
One implementer per issue, in turn, because all three edit `SKILL.md`. Then a fresh reviewer. The result is checked before the next one starts.

| Step | Implementer gets | Reviewer tries to break |
|---|---|---|
| 1. #11 | Flow steps 1-5 and 9-10, `test/e2e.sh`, README | on `main`, unrelated dirty or staged files, no remote, existing PR |
| 2. #12 | Steps 6-8, the notes-format exception | more than 3 candidates, "Wrong" with no detail, a fix that fails tests |
| 3. #13 | Skip rules | dismissed dialog, human-only changes, comment-only diff |
| 4. #14 | No subagent: the author runs it, issues are filed | |

## Branches
- Stacked: `feat/command` from `main` → `feat/questions` → `feat/skip-rules`. One PR each, reviewed at the end.
- `Closes #11/12/13` takes effect once each PR targets `main`. #10 closes after #14.

## Verification
- `go test ./...`, `claude plugin validate .`, `test/e2e.sh` after each issue.
- #14 is the real proof: confirm one assumption, correct one, and time it (#12: under a minute).

## Limits
- "Only this task's files" is the agent's judgment. The user's own edits inside one of those files are committed with it.
- With changed-code detection waiting, a second run relies on the agent to reset notes whose code changed.
- Commits already on the branch are part of the PR.
- #17 and #18 stay open.

# PRD: the Go helper does the git and GitHub work (#15: #16, #17, #18, #19)

## Context
`/yousure` works, but Claude runs `git` and `gh` itself, following prose in `skills/yousure/SKILL.md`. That has three costs:
- Rules such as "never push to the default branch" or "at most 10 lines" are only instructions.
- One real run asked for about a dozen approvals (#48).
- None of the ship logic is tested except by a paid end-to-end run.

#16 is already met: `notes save` writes per branch, slash names are tested (`internal/notes/store_test.go`), and `notes gaps` reads the diff.

## What
| Command | Does | Approval |
|---|---|---|
| `yousure status` | JSON: branch, default branch, remote, changed files (secret files flagged), unpushed default-branch commits, `gh` state, open PR | Pre-approved |
| `yousure branch <name> [--from-default]` | Creates and switches to a new branch; never an existing one. From `HEAD`, stacked on the current branch if it has an open PR, or from the default branch (#65) | Pre-approved |
| `yousure diff` | Diff from the default branch, including new files; skips secret files | Pre-approved |
| `yousure size -- <files>` | Warns about a big PR and lists the intents | Pre-approved |
| `yousure ship --title <t> --body-file <f> [--comments <f>] [--trailer <t>] -- <files>` | Commit, push, open or update the PR, comment on its lines | **Asks** |

The title and file list are on the command line, so the one prompt shows what will be committed. Choosing "don't ask again" there makes later runs push silently; that is the user's choice.

### `ship` rules
All checks run before anything changes.
- Refuses: detached HEAD, the default branch, a merge/rebase/cherry-pick in progress, a path outside the repo, a secret file (`.env*` except examples, `*.pem`, `*.key`, `*.p12`, SSH keys, `credentials.json`, `.netrc`), anything in `.prnotes/`.
- Refuses a body over 100 lines (10 until #55; the skill's default aims at 15), without the `yousure` markers, or a title or body quoting the notes' evidence.
- Refuses to push commits that sit on local `main` but not on the remote, unless `--include-default-commits` is given. That flag shows in the prompt.
- Commits only the named files (`--literal-pathspecs`), whole. Hooks run; a hook failure stops. No amend, rebase, force or `--no-verify`.
- Git never waits for a password (`GIT_TERMINAL_PROMPT=0`).
- Open PR: replaces only the marked section. No PR, or a closed or merged one: creates one.
- A branch made on top of another's open PR opens its PR into that branch, and into the default branch once that PR is closed or merged.
- Line comments (#66): one review, event `COMMENT`, on lines the diff shows. Refused before anything changes if a body is empty, quotes the session, names an unknown note or one whose code changed, or leaves out an assumption's status. A marker in each comment stops reposts.
- No remote, no `gh`, signed out, a fork or another host: does what it can, says what is left.
- Running it again after a failure finishes the job without a second commit or PR.

### Size warning (#19)
Over 400 changed lines (tests and lock files not counted), or 2 or more intents. Terminal only, shown before the ship prompt, never blocks. A follow-up or fix to the same task is not a new intent.

## Why
- Code enforces the safety rules; instructions only ask.
- Go tests with a local bare remote and a fake `gh` cost no Claude usage.
- Permissions drop from about a dozen to the ship prompt, plus test runs when a fix is made.

## How
- New `internal/git`: the git runner and repository lookup, shared by `internal/notes` and `internal/ship`.
- New `internal/ship`: status, diff, size, ship. Reuse `notes.Load` for intents and quotes.
- `cmd/yousure/main.go`: add the cases to `run()`.
- Remote and default-branch lookup follow the order already in `SKILL.md`.
- `SKILL.md`: replace the check, branch, commit and push steps with these commands. Claude still picks files, writes notes, asks, fixes, and writes the title and body.
- `allowed-tools`: replace `Bash(yousure *)` with `status`, `branch`, `diff`, `size`, `notes` and `version` only.
- Also pre-approve writes to `.prnotes/**`, if the permission rules support it.

## Slices
| # | Slice | Done when | Issue |
|---|---|---|---|
| 0 | PRD in the repo | Committed; #16 closed | #16 |
| 1 | Read-only commands | `status`, `branch`, `diff` tested: detached HEAD, no remote, slash branch, untracked and secret files | #15 |
| 2 | Commit and push | Against a bare remote: every refusal above, deletes and renames, `[id].js`, unrelated staged file left alone, hook failure, rejected push, rerun | #17 |
| 3 | Open the PR | Fake `gh`: create, update keeps other text, closed PR, signed out, fork, body limit | #18 |
| 4 | Skill uses the commands | e2e passes; the fix step says to use Edit or Write; the question says `Skip`, not Esc, carries on | #48, #49, #47 |
| 5 | Big-PR warning | Threshold, excluded files and two intents tested | #19 |

## Verification
- `go test ./...`, `go vet ./...`, `claude plugin validate .` after every slice.
- `test/e2e.sh` once after slice 4 and once after slice 5 (uses Claude usage).
- #18 "PR opened on a real repo": one `yousure ship` run in a private test repository.
- #47 and #48 close only after a real run by a person confirms them.

## Limits
- "Only this task's files" is still Claude's judgment, and your own edits inside a picked file are committed with it.
- Secret files are caught by name, not by content.
- No fork PRs, and no detection of code changing under a saved note.

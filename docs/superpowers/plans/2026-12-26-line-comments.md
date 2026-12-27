# Line Comments Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `/yousure:yousure` comments on the changed lines of the PR, saying what was done and why.

**Architecture:** The skill writes the comment text to `.prnotes/.comments.json`, keyed by note id, and shows it in the preview. `yousure ship --comments <file>` takes the file and lines from each note's anchor, fits them to the diff, and posts them as one review through `gh api`. A hidden marker in each comment stops reposts.

**Tech Stack:** Go 1.22, `git`, `gh api` (GitHub REST: pull request reviews and review comments).

**Spec:** [issue #66](https://github.com/asayenju/yousure/issues/66)

**Before starting:** #65 is uncommitted on `main` and this builds on it (`State.Target`, `State.Base`). Commit it on its own branch first, then branch from there.

## Global Constraints

- Go 1.22 or newer, standard library only.
- Only text the author was shown is published. Session quotes are never published.
- Every check of the input runs before anything is committed.
- A comment that cannot be placed is reported and never stops the run.
- No force push, no `event` other than `COMMENT` (never approve or request changes).

## Review Focus

1. A note whose lines are outside every diff hunk: reported, the others still post (one bad line makes GitHub reject the whole review). Task 2.
2. A second run where the model words a comment differently: no duplicate. Task 3.
3. An assumption answered between two runs: the old "Not checked:" comment is rewritten, not left standing. Task 3.
4. A renamed file, a path with spaces or brackets, or a user's `diff.noprefix`: lines still found. Task 2.
5. Posting fails after the PR opened: says the PR is open and comments are not; a rerun posts them. Task 3.

---

### Task 1: Read and check the comments file

**Files:**
- Create: `internal/ship/comments.go`, `internal/ship/comments_test.go`
- Modify: `internal/ship/ship.go` (`Options`, `Ship`, `readBody`)

**Interfaces:**
- Produces: `Options.CommentsFile string` (empty means no comments); `type comment struct { note notes.Note; body string }`; `readComments(root, file string) ([]comment, error)`; `quotedNote(f *notes.File, text string) (id string, found bool)`, moved out of `readBody` and used by both.

File format: `[{"note": "n1", "body": "Retries the charge because ..."}]`

- [ ] **Step 1: Write the failing test** `TestShipRefusesBadComments`: each case returns an error containing the text shown, and `HEAD` does not move.

| Case | Error contains |
|---|---|
| not JSON, or an unknown field | `comments:` |
| unknown note id | `no note n9` |
| same note twice | `twice` |
| note with no anchor | `no anchor` |
| empty body | `empty` |
| body holds a note's evidence quote | `quotes the session` |
| body holds `<!--` | `marker` |
| assumption whose body does not start with the prefix for its status (`Confirmed:`, `Corrected:`, `Not checked:`) | the expected prefix |

- [ ] **Step 2:** Run `go test ./internal/ship -run Comments -v`. Expected: FAIL to compile, `CommentsFile` undefined.
- [ ] **Step 3:** Implement the interfaces above. Call `readComments` in `Ship` next to `readBody`. Decode with `DisallowUnknownFields`.
- [ ] **Step 4:** Run `go test ./internal/ship`. Expected: PASS.
- [ ] **Step 5:** Commit `Check the line comments before shipping`.

### Task 2: Fit comments to the diff

**Files:**
- Create: `internal/ship/place.go`, `internal/ship/place_test.go`

**Interfaces:**
- Produces: `hunks(s *State) (map[string][][2]int, error)`, new-side line ranges per path from `forkPoint(s)` to `HEAD`; `fit(start, end int, ranges [][2]int) (from, to int, ok bool)`, the anchor cut down to the first range it overlaps.

- [ ] **Step 1: Write the failing tests.** `TestFit` against ranges `{{5,12},{30,40}}`:

```go
// anchor      -> from, to, ok
{6, 8}   // 6, 8, true
{1, 6}   // 5, 6, true
{10, 35} // 10, 12, true
{20, 25} // 0, 0, false
```

`TestHunks`, on a branch with commits: a changed line has 3 lines of context each side; a new file covers all its lines; a renamed and edited file is keyed by its new name with only the edited hunk; `dir with space/[id].py` is keyed by that exact path; all of this holds with `git config diff.noprefix true`; a deleted file has no key.

- [ ] **Step 2:** Run `go test ./internal/ship -run 'Fit|Hunks' -v`. Expected: FAIL, undefined.
- [ ] **Step 3:** Implement. One diff over the whole range: `git -c core.quotePath=false diff -M -U3 --inter-hunk-context=0 --src-prefix=a/ --dst-prefix=b/ --no-color --no-ext-diff --no-textconv <from> HEAD`. Read paths from `+++ b/` lines (trim the tab git adds after a name with spaces) and ranges from `@@` headers.
- [ ] **Step 4:** Run the tests. Expected: PASS.
- [ ] **Step 5:** Commit `Find the lines a PR can be commented on`.

### Task 3: Post the comments once

**Files:**
- Modify: `internal/ship/comments.go`, `internal/ship/ship.go` (after `openOrUpdate`), `internal/ship/helpers_test.go`, `test/lib.sh`

**Interfaces:**
- Consumes: `[]comment`, `hunks`, `fit`.
- Produces: `postComments(s *State, prURL string, cs []comment, w io.Writer) error`.

GitHub calls, with host, owner, repo and number parsed from the PR URL (`https://HOST/OWNER/REPO/pull/N`), and `--hostname HOST`:

- List: `gh api --paginate repos/O/R/pulls/N/comments`
- Post: `gh api --method POST repos/O/R/pulls/N/reviews --input <file>` with `{"commit_id": <HEAD>, "event": "COMMENT", "body": "Notes on the changed lines, from yousure.", "comments": [{"path", "line", "side": "RIGHT", "start_line", "start_side": "RIGHT", "body"}]}`. Leave out `start_line` and `start_side` for a single line.
- Rewrite: `gh api --method PATCH repos/O/R/pulls/comments/ID --input <file>` with `{"body"}`

Each body ends with `<!-- yousure:note id=n1 code=<Anchor.Hash> status=<status> -->`. Against the existing comments that are not replies:

| Existing marker | Do |
|---|---|
| same `id`, `code` and `status` | skip, even if the wording differs |
| same `id` and `code`, other `status` | PATCH |
| none, or other `code` | post |

- [ ] **Step 1:** Change the fake gh's PR URL to `https://example.invalid/o/r/pull/1` in both fakes and the tests that expect it. Teach them `api`: record the request to `$FAKE_GH/review` or `$FAKE_GH/patch`, list from `$FAKE_GH/comments.json` (default `[]`), and fail a POST when `$FAKE_GH/review-fails` exists. Run `go test ./...`. Expected: PASS.
- [ ] **Step 2: Write the failing tests** in `comments_test.go`:
  - `TestShipPostsComments`: one review, `event` is `COMMENT`, `commit_id` is `HEAD`, path and lines match the anchor, the marker is last.
  - `TestShipReportsACommentOutsideTheDiff`: output contains `not placed: n2`, only `n1` is in the review, no error.
  - `TestShipDoesNotRepeatAComment`: with a matching marker and different wording, no POST and no PATCH.
  - `TestShipRewritesAnAnsweredComment`: status went `unconfirmed` to `confirmed`, one PATCH, no POST.
  - `TestShipSaysThePROpenedWhenCommentsFail`: error contains `the PR is open, but the comments failed`; a rerun posts them.
  - `TestShipWithNothingToPost`: empty list or all skipped makes no POST.
- [ ] **Step 3:** Run them. Expected: FAIL, no review recorded.
- [ ] **Step 4:** Implement `postComments`. Print `commented on <n> places`, `already posted: <n>` and one `not placed: <id> (<file>:<start>)` per miss.
- [ ] **Step 5:** Run `go test ./...`. Expected: PASS.
- [ ] **Step 6:** Commit `Post line comments on the PR`.

### Task 4: CLI, skill and docs

**Files:**
- Modify: `cmd/yousure/main.go` (`shipOptions`, `usage`), `cmd/yousure/main_test.go`, `skills/yousure/SKILL.md`, `README.md`, `docs/prd-ship.md`, `test/e2e.sh`

**Interfaces:**
- Consumes: `Options.CommentsFile`.
- Produces: `yousure ship ... --comments <file> -- <files>`.

- [ ] **Step 1:** Write a failing test that `shipOptions` reads `--comments`. Run `go test ./cmd/...`. Expected: FAIL.
- [ ] **Step 2:** Add the flag. Run again. Expected: PASS.
- [ ] **Step 3:** In `SKILL.md`, add under "Ship":
  - Write `.prnotes/.comments.json` with the Write tool: one entry for each anchored `change` or `assumption` note on the picked files. Skip low-risk ones that only reformat, rename or edit comments or docs.
  - Each body is one or two lines in your own words: what was done, then why. With `why` as `no reason recorded`, say that. An assumption starts with its status prefix.
  - The preview question shows, after the description, `Line comments:`, the review's one-line body, and every comment as `file:line` and its full text. The author can change or drop any. "no comments", said with the command or earlier, skips the file and the flag.
  - Pass `--comments .prnotes/.comments.json`, and tell the author every `not placed` line.
- [ ] **Step 4:** Update `README.md` (step list and "In the pull request") and `docs/prd-ship.md` (command table and `ship` rules).
- [ ] **Step 5:** In `test/e2e.sh`, check after the first run that `$FAKE_GH/review` exists, holds no evidence quote, and every posted body appears in the `PR draft` question; after the `stay` run, that no marker `id` and `code` pair was posted twice. The first run must use `ask_watched` for the question to be seen.
- [ ] **Step 6:** Run `go vet ./... && go test ./... && claude plugin validate .`. Expected: all pass.
- [ ] **Step 7:** Commit `Preview and post line comments from /yousure`.
- [ ] **Step 8:** Run `test/e2e.sh` (uses Claude usage; ask the author first). Then one run by a person against a real private repository, since the fake `gh` cannot show that GitHub accepts the line numbers.

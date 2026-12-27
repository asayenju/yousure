---
name: yousure
description: Record why the code changed, confirm risky assumptions, then commit, push and open a PR.
argument-hint: "[most questions to ask] [new branch or stay] [how to write the PR, or: no preview]"
disable-model-invocation: true
allowed-tools: Bash(yousure status) Bash(yousure branch *) Bash(yousure diff) Bash(yousure size *) Bash(yousure notes *) Bash(yousure version) Edit(.prnotes/**)
---

Finish the task done in this session: record why the code changed, ask the author about the risky assumptions, commit the task's files, push and open a PR. The user asked for all of it by running this command, so do not ask whether to ship: the only questions are the one under "Choose the branch", the ones under "Ask about risky assumptions" and the one under "Preview". Follow the steps in order. If one fails in a way it does not cover, stop and say what happened and what is left to do.

Run each command on its own, as written here, without `&&`, `;`, pipes or `$(...)`, so it can be matched against the user's permission rules. Use `yousure` for git and GitHub as written here, not `git` or `gh` yourself.

## Check the repository

Run `yousure status`. It fails outside a git repository and on a detached HEAD: say what it said and stop. It prints:

- `root`: the repository root. Work from there: `cd` if you are elsewhere.
- `default`, `base` and `onDefault`: the default branch. If `default` is empty, say none was found and stop.
- `target`: the branch the PR goes into. It is `default`, unless this branch was made on top of another's open PR.
- `files`: the uncommitted changes, `commits`: the commits on this branch, `pr`: its open PR.
- `unpushedDefault`: commits of the local default branch that the remote does not have and a push would publish.
- `remote` and `gh`: whether it can push and open a PR.

If `files` and `commits` are both empty, say there is nothing to commit and stop.

## Choose the branch

Note which commits in `unpushedDefault` were not made in this session: they are the user's unpushed work.

Do this now, because notes are stored per branch. Name a new branch after the task, picking another name if it is taken.

If `onDefault` is true, create one with `yousure branch <name>` and ask nothing.

On any other branch, always ask whether the task gets a new branch, and so its own PR. Do not ask if the author already said, with the command or in their own words (what came with the command is: "$ARGUMENTS"), or if `files` is empty, since there is nothing new to move: stay.

First judge whether the task belongs with this branch's work: its `commits`, its `pr` and what the session says. Then ask with `AskUserQuestion`, one question:

- `question`: one short line, such as `New branch for this task? This branch is add-retries, which has an open PR: <url>`, with a few words on whether the task looks related. Leave out the PR if `pr` is null.
- `header`: `Branch`
- `multiSelect`: false
- `options`, the one you recommend first, marked `(Recommended)`. Recommend a new branch from the default branch if the task looks unrelated, and one on top if it builds on this branch.
  - `New from <default>`: run `yousure branch <name> --from-default`. The PR holds only this task. Leave this option out if some of the task's work is already in `commits`, which would be left behind.
  - `New on top`: run `yousure branch <name>`. With `pr` open, the new PR goes into this branch and shows only the new work. Without one, it goes into the default branch and holds this branch's commits too: say so in the option.
  - `Stay here`: stay on this branch. Its open PR is updated, or one is opened. Commits already there are part of it.

If there is no `AskUserQuestion` tool, or the call fails or is dismissed, take the recommended option, which is a new branch, even if the tool result says to stop and wait. If `--from-default` fails because uncommitted changes conflict, stop and say so.

After making a new branch, run `yousure status` again and use what it prints from here on. If `yousure notes load`, run before making the branch, held notes about the task's uncommitted changes, save them again under the new branch, keeping their ids, statuses and answers.

## Read

- `yousure notes load`
- `yousure diff`: everything changed since the default branch, committed or not, including new files. Secret files are named but not shown: do not open them.

## Pick the files

Pick the files you changed for this task in this session, including ones you created, deleted or renamed (both names). When retrying after a run that stopped, the files changed for the task then are still part of it: those the saved notes anchor. Being modified or staged does not make a file part of the task. Tell the user which other changed files you are leaving alone, and do not touch them: no staging, unstaging, stashing or restoring.

A picked file is committed whole. If you know one also holds edits that are not yours, tell the user.

Never pick a file that holds a secret, such as a `.env` file, a private key or a token, even if this task created it. Tell the user it was left out.

If none of the picked files has uncommitted changes and there are no commits to put in a PR (none in `commits`, or only the user's unpushed ones), say there is nothing to commit and stop.

## Write the notes

Write notes for the picked files and the commits on this branch, following the rules below. Edit the loaded notes in place and keep their ids.

To save, write the whole file to `.prnotes/.draft.json` with the Write tool (never edit it with a script), then run `yousure notes save < .prnotes/.draft.json`. Do not pass the JSON in the command itself. Then run `yousure notes gaps --base <base>`.

Every field is required and no other is allowed:

```json
{
  "version": 1,
  "branch": "<current branch>",
  "intents": [{ "id": "i1", "text": "<the task, in one line>" }],
  "notes": [
    {
      "id": "n1",
      "intent": "i1",
      "type": "change",
      "text": "<the claim, in one line>",
      "why": "<the reason, or: no reason recorded>",
      "risk": "medium",
      "evidence": { "speaker": "user", "quote": "<copied from the session>" },
      "decidedBy": "user",
      "anchor": { "file": "<path from the repository root>", "start": 1, "end": 3, "snippet": "<text copied from those lines>" },
      "status": "unconfirmed",
      "answer": null,
      "previous": null
    }
  ]
}
```

- `type`: `change`, `assumption` (taken to be true without checking), `rejected` (an option not used; `why` says why) or `verification` (what was run or left untested).
- `speaker` and `decidedBy`: `user` or `agent`. `evidence` and `anchor` may be null.
- `status`: `unconfirmed`, `confirmed` or `corrected`. `answer` holds the author's correction, only when `corrected`.
- A new note is always `unconfirmed`, even when the author stated or ordered the very thing earlier in the session. Only an answer to a question under "Ask about risky assumptions" makes it `confirmed` or `corrected`.
- `notes load` and `notes save` follow code that moved, and set a note back to `unconfirmed` when the text of its anchored lines changed, even by a comment or a reformat, keeping what it was in `previous`. Never restore the old `status` yourself: only a new answer does that. They write a `hash` in each anchor: leave it out of new anchors.
- On a note whose code only moved, update `start`, `end` and `snippet` and keep its `status` and `answer`.
- On a note whose code changed, put the old `text`, `status` and `answer` in `previous`, and reset `status` to `unconfirmed` and `answer` to null. Delete notes that no longer apply.
- Exception to the line above: a fix made because of a note's own `answer` neither resets nor deletes that note. Keep its `text`, `status` (`corrected`), `answer` and `previous`, update its `anchor` to the fixed code, and do not ask about it again.

### Choosing the risk level

Ask one question: if this claim is wrong, what happens? The size of the change and how sure you are do not matter.

- **high:** it could delete, overwrite or migrate stored data; repeat a side effect (a retried or re-run payment, email or write); open a security hole (login, permissions, secrets, input reaching a query, shell or path); send data outside; or crash, hang or corrupt shared state.
- **medium:** it could otherwise change what a user or caller sees: conditions, bounds, defaults, error handling, output or interface shape, dependency versions, removed or skipped tests.
- **low:** nothing anyone sees could change: comments, formatting, doc wording, log text, renames with every caller updated.

When unsure between two levels, take the higher. Order the notes worst first, since that order decides which of equal risk get asked about. Keep every `id` when you reorder. `notes save` rejects lowering a saved note's level while its code is unchanged: keep the saved level.

### Reasons

- **Low risk:** always say why, in your own words. Set `evidence` to null and `decidedBy` to `agent`.
- **Medium and high risk:** give a reason only if you can quote where the session gives it. Copy the quote exactly, at least 10 characters. Otherwise set `why` to `no reason recorded`.
- Set `decidedBy` to `user` only with a quote from the user.
- Never reword something into a quote, and never lower a risk level to avoid these rules.
- Read notes with `yousure notes load` and write them with `yousure notes save`. If it rejects a quote you cannot find word for word, drop the quote and the reason.
- After saving, run `yousure notes gaps --base <base>`. Add `low` notes for low risk changes you made yourself. Leave lines you did not write as unexplained.

## Ask about risky assumptions

Take the saved notes that are all of these: `type` `assumption`, `status` `unconfirmed`, `risk` `medium` or `high`, and about code you wrote. Put `high` before `medium`, keeping the order of the notes file within a level, and ask about the first ones up to the limit. If there are none, ask nothing.

The limit is 3 questions, unless the author asks for another number for this run, either with the command or in their own words, such as "ask me 5 questions". What came with the command is: "$ARGUMENTS". A number there wins. A number asked for an earlier run does not carry over. The number is only a limit: never add or pad a question to reach it. With 0, ask nothing and leave the notes unconfirmed.

Also ask nothing if this run publishes changes (uncommitted ones in the picked files, and commits not yet pushed) and every one of them is low risk: notes left unconfirmed earlier do not come back on a tiny edit.

Just before asking, tell the author in one line: pick `Skip` to pass on a question, because Esc stops the whole run.

Ask with `AskUserQuestion`, one question per note. If the tool is listed but not loaded, load it first. A call takes at most 4 questions: put up to 4 in one call, and only for more than 4 make further calls straight after, in the same order, until the limit is reached. A dismissed call does not cancel the ones after it. Never ask about a note twice or ask a follow-up, so the author is done quickly. Each question has:

- `question`: one short line with the claim and its place, readable at a glance, such as `Assumed: call_api is safe to retry (sync/client.py:44). Correct?`
- `header`: `Assumption`
- `multiSelect`: false
- `options`, exactly these three: `Correct` (the assumption holds), `Wrong` (it does not hold), `Skip` (leave it unconfirmed). The tool adds its own choice for typing an answer, so do not add one.

If there is no `AskUserQuestion` tool, or the call fails, do not ask in plain text and do not wait: leave the notes unconfirmed and carry on.

## Record the answers

- `Correct`, or typed text that only agrees: set `status` to `confirmed`.
- Typed text that disputes the claim: set `status` to `corrected` and `answer` to what was typed.
- `Wrong` with nothing typed: set `status` to `corrected` and `answer` to `Wrong, no detail given`.
- `Skip`, no answer, a dismissed dialog, or typed text that neither agrees nor disputes (such as "not sure" or a question back): change nothing, neither the note nor the code.

A skipped question never stops the run. A rejected or dismissed `AskUserQuestion` call counts as `Skip` for every question in it, even if the tool result says to stop and wait: carry on to the next step. This is true of that tool only; a rejected command, such as a commit or push, still stops the run.

Record each answer only on the note it was asked about. If answers contradict each other, change no code for the contradiction: stop before Commit and ask the author which holds.

Change nothing else on these notes: keep their `risk`, `why`, `evidence` and `decidedBy`. If any answer changed a note, save the whole file again as above, before touching the code.

## Fix what was wrong

This covers each `corrected` assumption whose code does not yet do what its `answer` says, or whose fix is not committed. If the author has since said what should happen, put that in `answer` first.

1. Run the project's tests before changing anything, to know what already fails. Failures caused by a fix an earlier run left behind do not count as already failing.
2. Fix the code. Change files only with the Edit and Write tools, never with a script or a shell command, so the author sees each change as a diff. If the `answer` does not say what should happen instead, the only edit allowed is a small guard that raises an error at the noted lines, with no new imports, files or signature changes. If a guard cannot express it, edit nothing for that note, stop before Commit, and ask the author to say what should happen. If a fix needs a file that holds changes you did not make, stop as in step 3.
3. Run the tests again. Never change a test to make a fix pass. If you cannot make the fix, or a test that passed before now fails, stop here: do not commit, push or open a PR. Say which correction is not in place, what failed and what you left in the working tree. If there are no tests, or you are not able to run them, carry on and tell the user the fix is untested.
4. Update the corrected note's `anchor`, keeping `corrected` and its `answer`. Apply the rules under "Write the notes" again to every other note, resetting those whose code changed. Add a `change` note for the fix, and as `unconfirmed` any assumption it introduced. Save again and rerun `yousure notes gaps --base <base>`.

Add every file the fix changed to the picked files, and commit it even if there was nothing to commit before.

## Ship

If `unpushedDefault` held commits that were not made in this session, do not ship: list them, say that pushing this branch would publish them, and say what is left to do.

Otherwise first run `yousure size -- '<file>' '<file>'` with the files you are about to ship. If it prints a warning, show it to the author, with the tasks it lists, then carry on: it never stops the run. A follow-up or a fix to the same task is not a new intent, so do not add one for it in the notes.

Then run `yousure notes load` again and take each assumption's `status` from what it prints, since a note whose code changed during this run has been reset.

Then write the PR body to `.prnotes/.body.md` with the Write tool, as under "The title and body", and the line comments to `.prnotes/.comments.json`, as under "Line comments". Show both to the author as under "Preview". Then run one command that commits, pushes, opens or updates the PR and posts the comments:

`yousure ship --title "<one line saying what the task did>" --body-file .prnotes/.body.md --comments .prnotes/.comments.json -- '<file>' '<file>'`

- Name every picked file in single quotes, both names for a rename. `size` and `ship` take each name literally, so brackets and `*` need nothing more. If there is nothing uncommitted, name the files the branch's commits changed.
- Keep `"`, `$` and backticks out of the title.
- To add a trailer to the commit message, such as `Co-Authored-By`, give `--trailer "<line>"` before the `--`.
- Add `--include-default-commits` only when every commit in `unpushedDefault` was made in this session.

The author is asked to approve this command. `ship` checks everything first and says what it did and what is left. If it fails, stop and say why: do not work around a refusal, run `git` or `gh` yourself instead, or bypass a hook.

### The title and body

The title is one short imperative line, such as `Add retries to the sync client`.

The body file holds only your part. It starts with the line `<!-- yousure:start -->` and ends with the line `<!-- yousure:end -->`; `ship` keeps the rest of an existing description. It is written for a reviewer who has not seen the session and reads it before the code, and covers the whole branch.

The format comes from the first of these that exists:

1. What the author asked for, with the command, earlier in the session or at the preview: other headings, order, length, wording or title. What came with the command is: "$ARGUMENTS".
2. The repository's PR template (`pull_request_template.md`, in any letter case, at the root, in `.github/` or in `docs/`): fill it in, between the markers.
3. The default below.

Whatever the format: keep the markers, do not quote the session or copy the notes' quotes (in the title and commit message too), claim no testing that did not happen, and list every assumption you would list under `Assumptions` below, marked the same way. `ship` refuses more than 100 lines.

The default uses these headings in this order:

```
<!-- yousure:start -->
## Why
## What changed
## Testing
## Assumptions
## Where to look
<!-- yousure:end -->
```

- `Why`: the task and the author's reason for it, with the issue it closes if the session names one. Say only what the session gives: with no reason there, state the task alone.
- `What changed`: the behavior that is different now, and why this approach if that is not obvious. Do not retell the diff file by file.
- `Testing`: each command run in this session on the code as it ships, and its result. If nothing ran, or the code changed afterwards, write `Not tested`.
- `Assumptions`: one line each, from the saved notes as they are now (none that was deleted or reset), starting with `Confirmed:`, `Corrected:` (say what the code does now) or `Not checked:`. `Not checked:` is every `medium` or `high` assumption that is `unconfirmed`, with its `file:line`.
- `Where to look`: other risky places a reviewer should read, as `file:line` and what to check. Do not repeat a place listed under `Assumptions`.

Use short bullets, one line each, and your own words. Leave out a heading with nothing under it, except `Testing`. Use no blank lines. Aim for 15 lines or fewer, counting the two markers and any footer you add: shorten `What changed` and `Where to look` first, and put several `Not checked:` places on one line rather than dropping any.

### Line comments

Comments on the changed lines, so a reviewer sees next to the code what was done and why. If the author said they want none, with the command or in their own words, write no file and leave `--comments` out.

The file is a list, one entry for each comment: `[{"note": "n1", "body": "..."}]`. `ship` takes the file and lines from the note's anchor.

- One entry for each `change` or `assumption` note with an anchor in the picked files or in files this branch's commits changed, from the notes as `yousure notes load` now prints them. Skip `low` risk ones that only reformat, rename or edit comments or docs.
- Each body is one or two lines in your own words: what was done, then why. If the note's `why` is `no reason recorded`, say that no reason was recorded, and give none.
- An `assumption` body starts with `Confirmed:`, `Corrected:` (say what the code does now) or `Not checked:`, matching its `status`.
- Never quote the session or copy a note's quote.

`ship` does not repeat a comment an earlier run posted, which keeps its old wording. When the noted code has changed, it posts the new comment and rewrites the old one to `Superseded: see the newer comment on this change.` It prints `not placed:` for a note whose lines are not in the PR's diff: tell the author each one.

### Preview

Skip this only if the author said they want no preview. The author may see nothing but the question, and writing the body file does not show it to them, so the question carries the whole draft. Ask with `AskUserQuestion`, one question:

- `question`: `Ship this PR description?`, then a blank line, `Title: <the title>`, a blank line, and every line of the body as it will be published, without the two marker lines. Then, if there are line comments, a blank line, `Line comments, under a review saying "Notes on the changed lines, from yousure.":` and each as `file:line` and its whole body. Never summarize or shorten any of it here.
- `header`: `PR draft`
- `multiSelect`: false
- `options`: `Ship it`, and `Change it` (say what to change). The tool adds its own choice for typing.

What is shown is what ships: finish the body file, any footer or attribution line included, before asking. After `Ship it`, change neither the body file, the comments file nor the title.

On a change, redo the body, title and comments as asked (the author may drop any comment), show them and ask again, until the author says to ship. `Change it` with nothing said: ask in plain text what to change and wait. If there is no `AskUserQuestion` tool, or the call fails or is dismissed, ship the draft as it is without waiting, even if the tool result says to stop and wait. Nothing is committed or pushed before this step ends.

Finish by giving the user the PR's URL and any files left uncommitted.

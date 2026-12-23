---
name: yousure
description: Record why the code changed, confirm risky assumptions, then commit, push and open a PR.
disable-model-invocation: true
allowed-tools: Bash(yousure *) Bash(git status *) Bash(git rev-parse *) Bash(git merge-base *) Bash(git ls-files *) Bash(git branch --show-current) Bash(git remote) Bash(git remote -v) Bash(git symbolic-ref --quiet --short HEAD) Bash(git symbolic-ref --short refs/remotes/origin/HEAD)
---

Finish the task done in this session: record why the code changed, ask the author about the risky assumptions, commit the task's files, push and open a PR. The user asked for all of it by running this command, so do not ask before committing or pushing: the only questions are the ones under "Ask about risky assumptions". Follow the steps in order. If one fails in a way it does not cover, stop and say what happened and what is left to do.

Run each command on its own, as written here, without `&&`, `;`, pipes or `$(...)`, so it can be matched against the user's permission rules.

## Check the repository

- Outside a git repository (`git rev-parse --show-toplevel` fails), say so and stop.
- On a detached HEAD (`git symbolic-ref --quiet --short HEAD` fails), say to check out a branch first and stop.
- Work from the repository root, the folder that command prints: `cd` there if you are elsewhere.
- Find the remote to push to: the first that is set of `git config --get branch.<branch>.pushRemote`, `git config --get remote.pushDefault` and `git config --get branch.<branch>.remote` (ignore `.`), or else `origin`, or else the only remote. Run these as three separate commands in exactly this form: other `git config` forms, such as `--get-regexp`, are not pre-approved. A command that prints nothing means the setting is unset.
- Find the default branch, trying in order. Run one at a time and stop at the first that answers: the later ones may ask the author for permission.
  1. `git symbolic-ref --short refs/remotes/<remote>/HEAD`
  2. `git ls-remote --symref <remote> HEAD`
  3. `gh repo view --json defaultBranchRef`
  4. a branch named `main`, or else `master`

  If none does, say so and stop. Below, `<default>` is the remote's copy, such as `origin/main`, when there is one.
- If `git status` is clean and the current branch has no commits beyond the default branch (`git log <default>..HEAD`), say there is nothing to commit and stop.

## Make a branch

If the current branch is the default branch, first look at `git log <default>..HEAD`. Any commit there that was not made in this session is the user's unpushed work: remember it, because it stops the push later.

Then create a branch named after the task with `git switch -c <name>`, picking another name if it is taken. Do this now, because notes are stored per branch.

On any other branch, stay on it. Commits already there are part of the PR.

## Read

- `yousure notes load`
- `git status --porcelain --untracked-files=all`
- The diff from the default branch, committed or not: get the commit with `git merge-base HEAD <default>`, then `git diff <commit>`. Read new untracked files too.

## Pick the files

Pick the files you changed for this task in this session, including ones you created, deleted or renamed (both names). When retrying after a run that stopped, the files changed for the task then are still part of it: those the saved notes anchor. Being modified or staged does not make a file part of the task. Tell the user which other changed files you are leaving alone, and do not touch them: no staging, unstaging, stashing or restoring.

Never pick a file that holds a secret, such as a `.env` file, a private key or a token, even if this task created it. Tell the user it was left out.

If none of the picked files has uncommitted changes, skip the commit below. If there are also no commits to put in a PR (none beyond the default branch, or only the user's unpushed ones found above), say there is nothing to commit, delete the branch if you made it just now, and stop.

## Write the notes

Write notes for the picked files and the commits on this branch, following the rules below. Edit the loaded notes in place and keep their ids.

To save, write the whole file to `.prnotes/.draft.json` with the Write tool (never edit it with a script), then run `yousure notes save < .prnotes/.draft.json`. Do not pass the JSON in the command itself. Then run `yousure notes gaps --base <default>`.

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
- An edit that cannot affect a note's claim (formatting, comments, renames) counts as moved, not changed.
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
- After saving, run `yousure notes gaps --base <default>`. Add `low` notes for low risk changes you made yourself. Leave lines you did not write as unexplained.

## Ask about risky assumptions

Take the saved notes that are all of these: `type` `assumption`, `status` `unconfirmed`, `risk` `medium` or `high`, and about code you wrote. Put `high` before `medium`, keeping the order of the notes file within a level, and ask about the first 3 at most. If there are none, ask nothing.

Also ask nothing if this run publishes changes (uncommitted ones in the picked files, and commits not yet pushed) and every one of them is low risk: notes left unconfirmed earlier do not come back on a tiny edit.

Ask with one `AskUserQuestion` call holding one question per note. If the tool is listed but not loaded, load it first. Never make a second call or ask a follow-up, so the author is done in under a minute. Each question has:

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
2. Fix the code. If the `answer` does not say what should happen instead, the only edit allowed is a small guard that raises an error at the noted lines, with no new imports, files or signature changes. If a guard cannot express it, edit nothing for that note, stop before Commit, and ask the author to say what should happen. If a fix needs a file that holds changes you did not make, stop as in step 3.
3. Run the tests again. Never change a test to make a fix pass. If you cannot make the fix, or a test that passed before now fails, stop here: do not commit, push or open a PR. Say which correction is not in place, what failed and what you left in the working tree. If there are no tests, or you are not able to run them, carry on and tell the user the fix is untested.
4. Update the corrected note's `anchor`, keeping `corrected` and its `answer`. Apply the rules under "Write the notes" again to every other note, resetting those whose code changed. Add a `change` note for the fix, and as `unconfirmed` any assumption it introduced. Save again and rerun `yousure notes gaps --base <default>`.

Add every file the fix changed to the picked files, and commit it even if there was nothing to commit before.

## Commit

Commit only the picked files, naming each path in single quotes:

1. `git --literal-pathspecs add -- <paths>` for those that are new or have unstaged changes.
2. `git --literal-pathspecs commit -m "<one line saying what the task did>" -- <all picked paths>`

`--literal-pathspecs` stops a name such as `pages/[id].js` from also matching other files, and the paths after `--` keep anything else that is already staged out of the commit. To add a trailer, such as `Co-Authored-By`, give a second `-m` before the `--`.

Never use `git add -A`, `git add .` or `git commit -a`. Never amend or rebase, even to fix your own message. If a hook rejects the commit, stop and say why. Do not bypass it.

## Push and open the PR

Stop after the commit, and say what was committed and what is left (push the branch, open the PR), in any of these cases:

- there is no remote
- `gh auth status` fails (`gh` missing or signed out)
- you found unpushed commits on the default branch that were not made in this session: list them, and say that pushing this branch would publish them

Otherwise:

1. `git push -u <remote> <branch>`. Never push to the default branch, and never force push. If the push is rejected, stop and say so.
2. Run `gh pr view --json state,url,body`.
3. Write the PR body to `.prnotes/.body.md` with the Write tool. Always pass it with `--body-file`, never in the command itself.
   - If there is an `OPEN` PR, keep its description. Replace only the part from `<!-- yousure:start -->` to `<!-- yousure:end -->`, or add that part at the end if there is none. Then run `gh pr edit --body-file .prnotes/.body.md`.
   - Otherwise write only that part and run `gh pr create --title "<the task in one line>" --body-file .prnotes/.body.md`.

Your part of the body starts with the line `<!-- yousure:start -->` and ends with the line `<!-- yousure:end -->`. It is at most 10 lines, counting those two, blank lines and any footer you add, and covers the whole branch:

- a summary of 3 lines
- on at most 2 lines, the assumptions the saved notes now hold as confirmed or corrected (none that was deleted or reset), saying which is which and, for a corrected one, what the code does now, in your own words rather than the author's
- on at most 2 lines, where to look: the riskiest places as `file:line`, including every `medium` or `high` assumption that is `unconfirmed` now, marked with that word, several to a line

Do not quote the session in the title, the body or the commit message, and do not copy the notes' quotes there.

Finish by giving the user the PR's URL and any files left uncommitted.

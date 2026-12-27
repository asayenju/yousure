# yousure

A Claude Code plugin that records why the agent changed your code, asks you to confirm its riskiest assumptions, and puts both in the pull request.

An agent can write a retry loop around a payment call and never mention that it assumed the call is safe to repeat. yousure asks you about that before it pushes:

```
Assumed: resending a charge is safe, with no idempotency key (billing.py:4). Correct?

  Correct
  Wrong
  Skip
```

If you say it is wrong, Claude fixes the code first. Either way, the reviewer sees what was checked and what was not.

**Status:** early. Progress is in [the issues](https://github.com/asayenju/yousure/issues).

## Contents

- [Install](#install)
- [Use](#use)
- [What the reviewer sees](#what-the-reviewer-sees)
- [Safety](#safety)
- [Limits](#limits)
- [Does it work?](#does-it-work)
- [Develop](#develop)

## Install

In Claude Code 2.1.275 or later:

```
/plugin install yousure --marketplace asayenju/yousure
```

You also need:

- [Go](https://go.dev/dl) 1.22 or newer. The plugin builds its helper from source when it runs.
- git, with a remote to push to.
- [gh](https://cli.github.com), signed in, to open the pull request. Without it, yousure still commits and pushes, and tells you what is left.

To get a newer release:

```
/plugin marketplace update yousure
```

### For a team

Commit this to the project's `.claude/settings.json`:

```json
{
  "extraKnownMarketplaces": {
    "yousure": {
      "source": { "source": "github", "repo": "asayenju/yousure" }
    }
  },
  "enabledPlugins": {
    "yousure@yousure": true
  }
}
```

Each teammate trusts the folder, then runs this once in their clone:

```sh
claude plugin install yousure@yousure --scope project
```

## Use

Finish a task with Claude, then type this in the same session:

```
/yousure:yousure
```

It only runs when you type it.

```mermaid
flowchart TD
    A[Finish a task with Claude] --> B["/yousure:yousure"]
    B --> C[Pick a branch]
    C --> D[Write notes: what changed, what was assumed, why]
    D --> E{Risky assumptions?}
    E -- yes --> F[Ask you, 3 at most by default]
    F --> G[Fix what you marked wrong and run the tests]
    E -- no --> H[Show you the PR draft]
    G --> H
    H --> I[Commit, push, open or update the PR]
```

1. **Branch.** On the default branch, it makes a new one. On any other branch, it asks whether this task gets its own branch and PR. The new branch can start from the default branch, or on top of the current one, in which case its PR goes into that branch while the first PR is open.
2. **Notes.** It records what changed, what was assumed and why.
3. **Questions.** It asks about the assumptions that would hurt most if wrong. Pick `Skip` to pass on one. Pressing Esc stops the whole run.
4. **Fixes.** Where you say an assumption is wrong, it fixes the code and runs the tests. If a fix breaks a test that passed before, it stops without committing.
5. **Preview.** You see the title, description and line comments. Ask for changes, or ship it.
6. **Ship.** It commits the task's files, pushes and opens a pull request, or updates the open one. You approve this command once.

### Options

Give these with the command, or say the same thing in your own words:

| You want | Type |
|---|---|
| Up to 5 questions instead of 3 | `/yousure:yousure 5` |
| No questions | `/yousure:yousure 0` |
| Stay on the current branch | `/yousure:yousure stay` |
| A shorter description | `/yousure:yousure keep it to five lines` |
| Skip the preview | `/yousure:yousure no preview` |
| No line comments | `/yousure:yousure no comments` |

The number of questions is a limit. You get fewer if fewer assumptions are risky enough.

## What the reviewer sees

### In the description

A short section, about 15 lines. The content below is made up to show the shape:

```markdown
## Why
- Retry failed charges in the billing job
## What changed
- `charge()` is retried up to 3 times with backoff
- Each charge now sends an idempotency key
## Testing
- `pytest`: 12 passed
## Assumptions
- Corrected: resending a charge needs an idempotency key, which is now sent
- Not checked: the gateway times out within 30 s (billing.py:9)
## Where to look
- billing.py:14: which errors are retried
```

The section sits between `<!-- yousure:start -->` and `<!-- yousure:end -->`, and anything outside those markers is left as it is. If the repository has a pull request template, yousure fills that in instead. You can also ask for other headings, another order or your own words. A PR that is large or holds more than one task gets a warning before it ships.

### On the changed lines

yousure comments on what was done and why, and whether an assumption there was checked. Later runs do not repeat a comment. They rewrite one whose assumption you have since answered, and mark one superseded when its code has changed. GitHub only takes comments on lines in the diff, so you are told about any that could not be placed.

## Safety

- Notes are saved in `.prnotes/<branch>.json` on your machine and are not committed.
- A reason on a medium or high risk note must be backed by words from your session. Those quotes are not copied into the pull request.
- Only the task's files are committed. Other changed files are left alone.
- It does not push to the default branch or force push, and it refuses files whose names look like secrets.

## Limits

- Which files belong to the task, and what counts as risky, are the model's judgment. Read the list before you approve.
- A committed file is committed whole, including any edits of your own in it.
- Secret files are recognized by name, not by content.
- It opens pull requests on GitHub only, and not from a fork.
- The reasons it records are the agent's own account, which may be written after the fact. A quote from your session shows the words were said, not that they were why the code was written that way.

## Does it work?

A [first small eval](docs/eval-results.md) planted risks in easy tasks. In the runs where there was a risk to catch:

| | Caught the planted risk |
|---|---|
| yousure asked about it | 42 of 42 |
| Plain Claude, asked for its riskiest assumptions, listed it | 40 of 42 |

That is not clearly better at finding risks. The tasks were few and small. Whether your answers lead to correct fixes, or whether the pull request is quicker to review, has not been measured.

## Develop

The plugin is a [skill](skills/yousure/SKILL.md) that drives the session, and a Go helper that does the git, GitHub and notes work.

| Path | Holds |
|---|---|
| [`skills/yousure/`](skills/yousure/SKILL.md) | The steps Claude follows |
| `cmd/yousure/` | The helper's command line |
| `internal/` | Notes, shipping, git and session reading |
| `test/`, `eval/` | End-to-end run and planted-risk eval |

```sh
go test ./...
claude plugin validate .
claude --plugin-dir .    # then type /yousure:yousure
test/e2e.sh              # a real run in a throwaway repo; uses Claude usage
eval/run.sh              # the eval; uses Claude usage
```

The notes file is specified in [docs/notes-format.md](docs/notes-format.md).

## License

[MIT](LICENSE)

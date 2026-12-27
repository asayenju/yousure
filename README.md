# yousure

A Claude Code plugin that records why the agent changed your code, asks you to confirm its riskiest assumptions, and puts both in the pull request.

**Status:** early. Progress is in [the issues](https://github.com/asayenju/yousure/issues).

## Install

In Claude Code 2.1.275 or later:

```
/plugin install yousure --marketplace asayenju/yousure
```

You also need:

- **Go 1.22 or newer.** The plugin builds its small helper from source the first time it runs.
- **git**, with a remote to push to.
- **[gh](https://cli.github.com)**, signed in, to open the pull request. Without it, yousure still commits and pushes, and tells you what is left.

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

It will:

1. Make a branch, if you are on the default one. On any other branch, ask whether this task gets a new branch and its own PR, which is the default. The new one starts from the default branch, or on top of the current one, in which case its PR goes into that branch while the first PR is open. You can answer ahead with the command (`/yousure:yousure stay`).
2. Write notes on what changed, what was assumed and why.
3. Ask you about risky assumptions, 3 at most unless you say otherwise. A question looks like this:

   ```
   Assumed: resending a charge is safe, with no idempotency key (billing.py:4). Correct?
   ```

4. Record your answers, and fix the code where you say an assumption is wrong.
5. Show you the pull request's title, description and line comments. Say what to change, or ship it.
6. Commit the task's files, push and open a pull request, or update the open one. You approve this once.

To change the number for one run, give it with the command (`/yousure:yousure 5`, or `0` for no questions) or just ask ("ask me 5 questions"). You get fewer if fewer assumptions are risky enough.

Pick **Skip** to pass on a question. Pressing Esc stops the whole run.

## In the pull request

A short section, about 15 lines, between `<!-- yousure:start -->` and `<!-- yousure:end -->`:

- **Why** the change was made
- **What changed**
- **Testing:** what was run and the result, or "Not tested"
- **Assumptions:** what you confirmed, what you corrected and what nobody checked
- **Where to look:** other risky places

Anything outside those markers is left as it is.

On the changed lines themselves, yousure comments on what was done and why, and whether an assumption there was checked. A later run does not repeat a comment. It rewrites one whose assumption you have since answered, and marks one superseded when its code has changed. GitHub only takes comments on lines in the diff, so you are told about any that could not be placed. Say `no comments` to skip them.

That is the default. You see the draft before anything is committed, and can ask for other headings, another order or length, or your own words. You can also say it with the command (`/yousure:yousure keep it to five lines`), or `/yousure:yousure no preview` to skip the question. A repository's PR template is used instead of the default.

## What it keeps to itself

- Notes are saved in `.prnotes/<branch>.json` on your machine and are not committed.
- A reason on a risky note must be backed by words from your session. Those quotes are not copied into the pull request.
- Only the task's files are committed. Other changed files are left alone.
- It does not push to the default branch or force push, and it refuses files whose names look like secrets.

## Limits

- Which files belong to the task, and what counts as risky, are the model's judgment. Read the list before you approve.
- A file it commits is committed whole, including any edits of your own in it.
- Secret files are recognized by name, not by content.
- It opens pull requests on GitHub only, and not from a fork.
- The reasons it records are the agent's own account, which may be written after the fact. A quote from your session shows the words were said, not that they were why the code was written that way.

## Does it work?

A [first small eval](docs/eval-results.md) planted risks in easy tasks. Where there was one to catch, yousure asked about it 42 times out of 42, and plain Claude, asked for its riskiest assumptions, listed it 40 times. So it is not clearly better at finding risks. The tasks were few and small. Whether your answers lead to correct fixes, or whether the pull request is quicker to review, has not been measured.

## Docs

- [Notes format](docs/notes-format.md): what yousure records
- [Eval results](docs/eval-results.md): what was tested, and its limits

## Develop

```sh
go test ./...
claude plugin validate .
claude --plugin-dir .    # then type /yousure:yousure
test/e2e.sh              # a real run in a throwaway repo; uses Claude usage
eval/run.sh              # the eval; uses Claude usage
```

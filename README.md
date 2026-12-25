# yousure

A Claude Code plugin that records why the agent changed your code, asks you to confirm its riskiest assumptions, and puts both in the pull request.

**Status:** early. `/yousure:yousure` writes notes, asks you at most 3 questions about risky assumptions, fixes the ones you say are wrong, commits the task's files, pushes and opens a PR. You are asked once, before it commits and pushes. Progress is in [the issues](https://github.com/asayenju/yousure/issues).

## Docs

- [Notes format](docs/notes-format.md): what yousure records in `.prnotes/<branch>.json`
- [Eval results](docs/eval-results.md): a first, small check on planted risks, and its limits

## Develop

Needs Go 1.22 or newer.

```sh
go test ./...
claude plugin validate .
claude --plugin-dir .    # then type /yousure:yousure
```

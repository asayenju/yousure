# yousure

A Claude Code plugin that records why the agent changed your code, asks you to confirm its riskiest assumptions, and puts both in the pull request.

**Status:** skeleton only. `/yousure:yousure` does not write notes or open PRs yet. Progress is in [the issues](https://github.com/asayenju/yousure/issues).

## Docs

- [Notes format](docs/notes-format.md): what yousure records in `.prnotes/<branch>.json`

## Develop

Needs Go 1.22 or newer.

```sh
go test ./...
claude plugin validate .
claude --plugin-dir .    # then type /yousure:yousure
```

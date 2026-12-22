# Prior art

Checked on Dec 21, 2026 from public READMEs and pull requests. Neither tool has been installed or tried yet.

| | cogit | Intent Trail | yousure (planned) |
|---|---|---|---|
| Records decisions and rejected options | Yes | Yes | Yes |
| Shows them on the PR | `cogit pr`, optional GitHub Action | Chrome extension panel | PR description |
| Surfaces unverified assumptions | Not mentioned | Yes, at most three things to check | Yes |
| Asks the author to confirm before pushing | Not mentioned | Not mentioned | Yes, at most 3 questions |
| Records when | Hooks, during every message | Plugin, stored as git notes | Only when you run it |
| Setup | Node 22.13+, global npm CLI | Plugin, plus extension to read | Plugin and Go |

Sources:
- cogit: https://github.com/erensrtky/cogit (MIT, 227 stars)
- Intent Trail: described in https://github.com/thatprakhar/stacked-prs-for-github (README). The plugin's own repo was not found.

## What this means

"Capture the why" is already taken. The part neither README mentions is the author answering questions before the push. Lead with that.

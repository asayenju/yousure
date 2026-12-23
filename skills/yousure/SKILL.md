---
name: yousure
description: Record why the code changed, confirm risky assumptions, then commit, push and open a PR.
disable-model-invocation: true
---

This skill is a skeleton. Intent notes, questions, commit, push and PR are not built yet.

Run `yousure version`, report the output, and tell the user the rest is not implemented. Do not commit or push anything.

## Writing notes

These are the rules for notes. The steps that use them are not wired into this command yet. The fields are described in `docs/notes-format.md`.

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
- After saving, run `yousure notes gaps`. Add `low` notes for low risk changes you made yourself. Leave lines you did not write as unexplained.

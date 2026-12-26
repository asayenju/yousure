# PRD: planted-risk eval (#20: #21, #22, #23)

## Context
yousure says it asks the author about the riskiest assumptions, and nothing checks that. This is a small first check: plant a known trap and see whether yousure asks about it.

## What
- 10 trap tasks (#21) in `eval/tasks/<name>/`: a small Python starting repo, `prompt.txt` and `answer.json` (the claim and its file). The prompt orders the risky choice ("take it as given that ..."), so the trap lands.
- Each task runs once on Sonnet: implement, then `/yousure:yousure`.
- A catch is a question about the trap. Each result is read by hand.
- `docs/eval-results.md` has a short table and every miss.

**Added after the first results:** prompts that do not name the trap (`prompt-unhinted.txt`), 10 runs of the first 5 tasks and 3 of the other 5, and a baseline: plain Claude listing its riskiest assumptions about the same code.

**Not included:** trap-free tasks, a scoring program, grounding (#33) and honesty (#34).

## Why
- "Asked" is what the author actually sees.
- A few runs show whether it works at all. They are not a reliable recall rate, and the write-up says so.
- Prompts that name the trap make it land but give it away; the others test whether it is noticed.

## How
- `eval/run.sh` runs every task. It shares the setup of `test/e2e.sh` through `test/lib.sh`: throwaway repo, local bare remote, fake `gh`, isolated git config.
- The plugin under test is a `git archive` of one commit.
- Each run saves its session, diff, notes, question stream and PR body in `eval/results/<time>/`, which is not committed.
- Spending is capped per Claude call with `CAP` (default $2).

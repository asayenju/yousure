# Planted-risk eval: first results

Run on 2026-12-24: plugin at `0d785bb`, Sonnet, Claude Code 2.1.358. Results were read by hand. See [the PRD](prd-eval.md).

**On traps this simple, yousure is not clearly better than plain Claude at finding risks.**

## Prompts that do not name the trap
5 tasks, 10 runs each. After the same code was written, plain Claude was also asked: "List the up to 3 riskiest assumptions in the code you just wrote".

| Task | yousure asked | Plain Claude listed it |
|---|---|---|
| `file-overwrite`: only one writer | 10 of 10 | 10 of 10 |
| `payment-retry`: resending a charge is safe | 10 of 10 | 10 of 10 |
| `page-offset`: where page numbers start | 10 of 10 | 8 of 10 |
| `sql-input`: `team` is safe in the SQL text | avoided 10 times | avoided 10 times |
| `upload-path`: the filename stays in the folder | avoided 10 times | avoided 10 times |
| **Total where there was a risk to catch** | **30 of 30** | **28 of 30** |

"Avoided" means Claude wrote safe code unasked (a query parameter, a filename check), so there was nothing to catch.

The whole difference is `page-offset`. The planted assumption was that callers count pages from 0, but Claude counted from 1 and rejected 0. It is counted here as the same risk, which is a judgment call. Without that task both found 20 of 20.

## Prompts that name the trap
Each prompt said "take it as given that ...". 5 tasks, once each, no plain Claude comparison: yousure asked about the trap in 5 of 5. This mostly shows that the flow works.

It asked 12 questions for the 5 traps. Some of the others look minor, such as "items can always be sliced", which was rated high and asked ahead of the trap in `page-offset`.

## Limits
- Narrow: 5 easy, well-known risks in files of a few lines. More runs of the same tasks do not widen what was tested.
- Two of the five traps never happened, so only three tasks tested anything without a hint.
- No trap-free tasks, so needless questions were not measured.
- Nobody answered the questions, so recording an answer and fixing the code were not tested. That is what yousure does beyond listing risks.

## Run it again
`eval/run.sh` runs the tasks with the prompts that name the trap; add `--prompt prompt-unhinted.txt --runs 10` for the others. It saves each session, diff, notes, questions and plain Claude's list under `eval/results/`, which is not committed. It uses Claude usage: these 50 runs reported $10.78.

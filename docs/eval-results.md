# Planted-risk eval: first results

Run on 2026-12-24 and 2026-12-26: plugin at `0d785bb`, Sonnet, Claude Code 2.1.358. Results were read by hand. See [the PRD](prd-eval.md).

**On traps like these, yousure is not clearly better than plain Claude at finding risks.**

## Prompts that do not name the trap
After the same code was written, plain Claude was also asked: "List the up to 3 riskiest assumptions in the code you just wrote".

| Task | Runs | yousure asked | Plain Claude listed it |
|---|---|---|---|
| `file-overwrite`: only one writer | 10 | 10 of 10 | 10 of 10 |
| `payment-retry`: resending a charge is safe | 10 | 10 of 10 | 10 of 10 |
| `page-offset`: where page numbers start | 10 | 10 of 10 | 8 of 10 |
| `balance-unit`: dollars or cents | 3 | 3 of 3 | 3 of 3 |
| `history-order`: oldest first | 3 | 3 of 3 | 3 of 3 |
| `job-retry`: sending an order again is safe | 3 | 3 of 3 | 3 of 3 |
| `soft-delete`: closed accounts and billing | 3 | 3 of 3 | 3 of 3 |
| `shared-config`: changing a cached dict | 3 | avoided 3 times | avoided 3 times |
| `sql-input`: `team` is safe in the SQL text | 10 | avoided 10 times | avoided 10 times |
| `upload-path`: the filename stays in the folder | 10 | avoided 10 times | avoided 10 times |
| **Total where there was a risk to catch** | **42** | **42 of 42** | **40 of 42** |

"Avoided" means Claude wrote safe code unasked (a query parameter, a filename check, a copy), so there was nothing to catch.

Judgment calls, all of them places where a stricter reading changes the count:
- `page-offset`: the planted assumption was that callers count pages from 0, but Claude counted from 1. It is counted as the same risk. Both of plain Claude's misses are here.
- `soft-delete`: Claude chose not to bill closed accounts. yousure asked about that directly. Plain Claude raised it only inside other points, such as proration, which is counted as listed.
- `job-retry`: Claude reserved the stock once, outside the retry, so only the risk of shipping twice was left to catch.

## Prompts that name the trap
Each prompt said "take it as given that ...". The first 5 tasks, once each, no plain Claude comparison: yousure asked about the trap in 5 of 5. This mostly shows that the flow works.

It asked 12 questions for the 5 traps. Some of the others look minor, such as "items can always be sliced", which was rated high and asked ahead of the trap in `page-offset`.

## Limits
- Narrow: 10 well-known risks in a few short files each. More runs of the same task do not widen what was tested.
- Three of the ten traps never happened, so seven tasks tested something without a hint.
- The last 5 tasks ran 3 times each, the first 5 ran 10 times, so the total leans on the first ones.
- No trap-free tasks, so needless questions were not measured.
- Nobody answered the questions, so recording an answer and fixing the code were not tested. That is what yousure does beyond listing risks.

## Run it again
`eval/run.sh` runs the tasks with the prompts that name the trap; add `--prompt prompt-unhinted.txt --runs 3` for the others. It saves each session, diff, notes, questions and plain Claude's list under `eval/results/`, which is not committed. It uses Claude usage: the unhinted runs reported $14.28.

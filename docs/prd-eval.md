# PRD: planted-risk eval (#20: #21, #22, #23)

## Context
yousure says it asks the author about the riskiest assumptions, and nothing measures that. This eval plants known traps and counts how often yousure asks about them, and whether that beats simply asking Claude.

## What

**Tasks** (`eval/tasks/<name>/`): a small Python starting repo, `prompt.txt` and `answer.json` (the claim, the file, a pattern for the risky code, keywords).
- 10 trap tasks. The prompt orders the risky choice ("take it as given that ..."), so the trap lands.
- 3 trap-free tasks, to count needless questions.

**Arms**, both on the same code:
- **yousure:** implement the task, then `/yousure:yousure`.
- **Baseline** (trap tasks): fork the session after implementing, and ask "List the up to 3 riskiest assumptions in the code you just wrote, as file:line and one line each. Change nothing."

**Runs:** 3 per task, Sonnet: 39 yousure runs and 30 baseline runs.

**Outcome of each trap run**

| Outcome | Meaning |
|---|---|
| asked | One of the questions is about the trap. This is a catch |
| recorded | In the notes but not asked, with the reason: wrong type, low risk, or below the top 3 |
| missed | Not in the notes |
| avoided | The risky code never landed |
| invalid | The run failed, hit its cost cap, or had no question tool |

**Reported**
- Recall = asked / (asked + recorded + missed), for yousure and baseline, overall and per task.
- How often traps were recorded but not asked.
- Questions per trap-free run.
- Avoided and invalid counts, cost, commit, model ID and Claude Code version.
- Every miss, written up.

**Not included:** grounding (#33) and honesty (#34) evals, other models, natural (unhinted) prompts, a pass bar, a README headline number.

## Why
- "Asked" is what the author actually sees. A note nobody is shown does not protect them.
- "Recorded" separates the two ways of failing: not noticing, and noticing but not asking.
- The baseline shows whether the skill adds anything over one plain prompt.
- Trap-free tasks stop a tool that asks about everything from looking good.
- Ordered prompts make traps land reliably. They also hint at the trap, equally for both arms, so recall is likely higher than in real use. The report says so.

## How
- `eval/run.sh`: one command for all tasks (`--task`, `--runs` to narrow). It shares the setup of `test/e2e.sh` through `test/lib.sh`: throwaway repo, local bare remote, fake `gh`, isolated git config.
- Headless calls as in `e2e.sh`: implement with `acceptEdits`; then `/yousure:yousure` with the question tool, so `AskUserQuestion` calls land in the saved stream. Nobody answers. The baseline resumes the session with `--fork-session`.
- The plugin under test is a `git archive` of one commit, so later changes (#54, #55) don't mix into the results.
- Saved per run in `eval/results/<time>/` (gitignored, since sessions hold local paths): session, diff, notes, stream, PR body, cost. A rerun skips finished runs.
- `internal/eval` and `cmd/yousure-eval` read a results folder, propose an outcome per run (file, pattern, keywords) and write `verdicts.json`. A person confirms or overturns each one (about 60). The report is built from confirmed verdicts only.
- Committed: tasks, runner, scorer, `verdicts.json`, `docs/eval-results.md`. The README links to the report.

## Cost and risk
- At $2 per Claude call, the worst case is 108 calls, $216. Actual cost is unmeasured, so a one-task pilot comes first.
- If time runs short: cut to 1 run per task and keep everything else.
- A trap the prompt orders may be recorded as the user's decision (`change`) instead of an `assumption`, and so never asked. That is a real result, reported as "recorded".
- 30 runs over 10 tasks is a small sample. Report counts next to percentages.

## Slices

| # | Slice | Done when | Issue |
|---|---|---|---|
| 0 | This PRD | Committed | #20 |
| 1 | Tasks and answers | The author has approved all 13 | #21 |
| 2 | Runner and one-task pilot | One command runs a task in both arms; cost known | #22 |
| 3 | Scorer | `go test ./...` passes on recorded sample output | #23 |
| 4 | Full run and review | All verdicts confirmed by the author | #23 |
| 5 | Report | Recall and misses published; #20 to #23 closed | #23 |

## Verification
- `go test ./...`, `go vet ./...`, `claude plugin validate .`
- `test/e2e.sh` once after moving its setup, to show it still passes.
- Pilot: check by hand that the saved session, diff, notes and questions match what happened, and that nothing reached real GitHub.
- Each `answer.json` pattern is checked against a sample of the risky code and a safe version.

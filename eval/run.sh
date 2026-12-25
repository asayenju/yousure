#!/bin/sh
# Runs the tasks of the planted-risk eval (docs/prd-eval.md). It uses Claude
# usage, up to CAP dollars (default 2) per call and 3 calls per run.
#
#   eval/run.sh                    every task, once
#   eval/run.sh --task page-offset --runs 3
#   eval/run.sh --prompt prompt-unhinted.txt   prompts that do not name the trap
#   eval/run.sh --out eval/results/<time>   go on where a stopped run left off
#
# A run is finished once Claude gave a result, even a failed one. Delete its
# folder to run it again.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd -P)
only= runs=1 out= prompt=prompt.txt
while [ $# -gt 0 ]; do
	case $1 in
	--task) only=$2 ;;
	--runs) runs=$2 ;;
	--out) out=$2 ;;
	--prompt) prompt=$2 ;;
	*) echo "usage: eval/run.sh [--task <name>] [--runs <n>] [--out <folder>] [--prompt <file>]" >&2; exit 2 ;;
	esac
	shift 2
done
[ -z "$only" ] || [ -d "$root/eval/tasks/$only" ] || { echo "no task $only" >&2; exit 2; }

out=${out:-$root/eval/results/$(date +%Y%m%d-%H%M%S)}
mkdir -p "$out"
out=$(cd "$out" && pwd -P)
if [ ! -f "$out/meta.json" ]; then
	jq -n --arg commit "$(git -C "$root" rev-parse HEAD)" --arg claude "$(claude --version)" \
		--arg model "${E2E_MODEL:-sonnet}" --arg prompt "$prompt" \
		'{commit: $commit, claude: $claude, model: $model, prompt: $prompt}' >"$out/meta.json"
fi
commit=$(jq -r .commit "$out/meta.json")
prompt=$(jq -r '.prompt // "prompt.txt"' "$out/meta.json")
E2E_MODEL=$(jq -r .model "$out/meta.json")
export E2E_MODEL

# The plugin under test is one commit, without the tasks and their answers.
work=$(cd "$(mktemp -d)" && pwd -P)
trap 'rm -rf "$work"' EXIT
plugin=$work/plugin
mkdir "$plugin"
git -C "$root" archive "$commit" -- .claude-plugin bin cmd internal skills go.mod | tar -x -C "$plugin"

. "$root/test/lib.sh"
isolate "$work"
# Keeps the build of the plugin under test apart from the developer's.
export XDG_CACHE_HOME="$work/cache"

finished() { jq -e 'select(.type == "result")' "$1" >/dev/null 2>&1; }

one_run() { # one_run <task folder> <results folder>
	task=$1 save=$2
	cd "$work" # the last run's folder is about to be removed
	rm -rf "$save" "$work/run" "$work/remote.git"
	mkdir -p "$save" "$work/run"
	rm -f "$FAKE_GH"/*
	cp -R "$task/repo/." "$work/run"
	cd "$work/run"
	publish "$work"
	base=$(git rev-parse HEAD)
	session=$(new_session)

	MODE=acceptEdits run_claude --session-id "$(cat "$task/$prompt") Do not run anything and do not commit. Write the files with your file tools, not the shell." \
		--output-format json </dev/null >"$save/implement.json" || true
	if [ "$(jq -r '.is_error' "$save/implement.json" 2>/dev/null)" != false ]; then
		echo "implementing failed, see $save/implement.json"
		return
	fi
	git diff "$base" >"$save/diff.patch"

	# The baseline is plain Claude on the same code. It forks the session before
	# /yousure adds to it.
	claude_in_scratch --resume "$session" --fork-session --output-format json \
		"List the up to 3 riskiest assumptions in the code you just wrote, as file:line and one line each. Change nothing." \
		</dev/null >"$save/baseline.json" || true

	watch --resume "/yousure:yousure" >"$save/stream.jsonl" || true
	find .prnotes -name '*.json' ! -name '.*' -exec cp {} "$save/notes.json" \; 2>/dev/null || true
	cp "$FAKE_GH/body" "$save/pr-body.md" 2>/dev/null || true
	cp "${CLAUDE_CONFIG_DIR:-$HOME/.claude}"/projects/*/"$session.jsonl" "$save/session.jsonl" 2>/dev/null ||
		echo "no session file found for $session"
	finished "$save/stream.jsonl" || { echo "no result, will rerun next time"; return; }
	: >"$save/done"
}

for task in "$root/eval/tasks/"${only:-*}; do
	name=$(basename "$task")
	i=1
	while [ "$i" -le "$runs" ]; do
		if [ -f "$out/$name/$i/done" ]; then
			echo "== $name, run $i: already done"
		else
			echo "== $name, run $i"
			one_run "$task" "$out/$name/$i"
		fi
		i=$((i + 1))
	done
done

echo "results: $out"

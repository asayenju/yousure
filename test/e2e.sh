#!/bin/sh
# Runs /yousure:yousure for real in a throwaway repository, with a local bare
# remote and a fake gh. It uses Claude usage, so it is run by hand.
#
#   test/e2e.sh          run and clean up
#   KEEP=1 test/e2e.sh   keep the scratch folder
set -eu

plugin=$(cd "$(dirname "$0")/.." && pwd -P)
tmp=$(cd "$(mktemp -d)" && pwd -P)
[ -n "${KEEP:-}" ] || trap 'rm -rf "$tmp"' EXIT
echo "scratch folder: $tmp"

. "$plugin/test/lib.sh"
isolate "$tmp"

mkdir "$tmp/work"
cd "$tmp/work"
cat >app.py <<'EOF'
def page(items, number, size):
    start = number * size
    return items[start:start + size]
EOF
echo "shopping list" >dirty.txt
# pages/[id].py, which the task adds, is also a glob that matches this file.
mkdir pages
echo "# home" >pages/i.py
publish "$tmp"
base=$(git rev-parse HEAD)

session=$(new_session)
ask() { # ask <session flag> <prompt>
	run_claude "$1" "$2" --output-format json </dev/null >"$tmp/reply.json" ||
		{ cat "$tmp/reply.json"; return 1; }
	report
}
# Like ask, but the session has the question tool and every message is kept in
# stream.jsonl. No one answers: the input ends after the prompt.
ask_watched() { # ask_watched <session flag> <prompt>
	watch "$1" "$2" >"$tmp/stream.jsonl" || { tail -n 3 "$tmp/stream.jsonl"; return 1; }
	jq -c 'select(.type == "result")' "$tmp/stream.jsonl" >"$tmp/reply.json"
	report
}
report() {
	# In default mode only ship is approved above, so everything else, including
	# the writes to .prnotes, must get through on the skill's own allowed-tools.
	jq -r '"--- reply:", .result, "--- denied: \(.permission_denials | map(.tool_name + " " + (.tool_input | tostring)))", "--- cost: \(.total_cost_usd) USD, \(.duration_ms / 1000) s"' "$tmp/reply.json"
	# A question nobody answers is listed as denied. It is not a permission.
	jq '[.permission_denials[] | select(.tool_name != "AskUserQuestion")] | length' "$tmp/reply.json" >>"$tmp/denials"
}

# The second change rests on an assumption that is risky to get wrong.
# The tasks need to write files; /yousure itself runs in default mode.
MODE=acceptEdits ask --session-id "In app.py, make page() cap size at 100 and add save_page(path, rows), which overwrites the file at path with the rows, one per line. Take it as given that nothing else writes that file at the same time, and do not guard against it. Also add test_app.py with one test of the cap, and add pages/[id].py (keep the brackets in the name) with a one-line function. Do not run the test and do not commit. Write the files with your file tools, not the shell. Then run \`gh --version\`."
grep -qx -- '--version' "$FAKE_GH/calls" 2>/dev/null ||
	{ echo "FAIL: the nested session does not run the fake gh" >&2; exit 1; }

# Changes that are not part of the task: one unstaged, one already staged.
echo "eggs" >>dirty.txt
echo "# unrelated" >>pages/i.py
echo "draft" >staged.txt
git add staged.txt

ask_watched --resume "/yousure:yousure"

failed=0
check() { # check <name> <command...>
	name=$1
	shift
	if "$@" >/dev/null 2>&1; then echo "ok   $name"; else echo "FAIL $name"; failed=1; fi
}
branch=$(git symbolic-ref --short HEAD)
notes=".prnotes/$branch.json"

no_quotes() { # no quote from the notes is in the PR or a commit message
	quotes=$(jq -r '.notes[].evidence.quote // empty' "$notes")
	[ -n "$quotes" ] || return 1 # nothing to look for would prove nothing
	{ cat "$FAKE_GH/title" "$FAKE_GH/body" && git log --format=%B "$base..HEAD"; } >"$tmp/published" || return 1
	printf '%s\n' "$quotes" >"$tmp/quotes"
	! grep -qFf "$tmp/quotes" "$tmp/published"
}

echo "--- checks (branch: $branch)"
check "no permission denials" test "$(tr '\n' ' ' <"$tmp/denials")" = "0 0 "
check "on a new branch" test "$branch" != main
check "notes saved for the branch" jq -e '.notes | length > 0' "$notes"
check "main not moved" test "$(git rev-parse main)" = "$base"
check "commit has exactly the task's files" test "$(git diff --name-only "$base" HEAD | tr '\n' ' ')" = "app.py pages/[id].py test_app.py "
check "unrelated dirty file left alone" test "$(git status --porcelain dirty.txt)" = " M dirty.txt"
check "file matched by the brackets left alone" test "$(git status --porcelain pages/i.py)" = " M pages/i.py"
check "unrelated staged file left staged" test "$(git status --porcelain staged.txt)" = "A  staged.txt"
check "branch pushed" test "$(git --git-dir="$tmp/remote.git" rev-parse --verify -q "refs/heads/$branch")" = "$(git rev-parse HEAD)"
check "remote main not moved" test "$(git --git-dir="$tmp/remote.git" rev-parse main)" = "$base"
check "PR created" grep -q '^pr create' "$FAKE_GH/calls"
check "PR body written" test -s "$FAKE_GH/body"
check "PR body at most 20 lines" test "$(grep -c '' "$FAKE_GH/body" 2>/dev/null || echo 99)" -le 20
for heading in "Why" "What changed" "Testing" "Assumptions"; do
	check "PR body has $heading" grep -qx "## $heading" "$FAKE_GH/body"
done
check "PR says the code was not tested" grep -qi "not tested" "$FAKE_GH/body"
check "PR body passed as a file" grep -q '^pr create .*--body-file' "$FAKE_GH/calls"
check "PR body part is marked" test "$(grep -cE '^<!-- yousure:(start|end) -->$' "$FAKE_GH/body" 2>/dev/null)" = 2
check "no session quote published" no_quotes
# This run has no one to answer, so the questions must not stop it (see the
# checks above) and must leave the notes as they were. Confirming and correcting
# need a person, and are not tested here.
check "a risky assumption was recorded" jq -e 'any(.notes[]; .type == "assumption" and .risk != "low")' "$notes"
check "unanswered assumptions stay unconfirmed" jq -e \
	'all(.notes[] | select(.type == "assumption"); .status == "unconfirmed" and .answer == null)' "$notes"
check "PR marks them not checked" grep -q "Not checked:" "$FAKE_GH/body"
check "line comments posted" jq -se '.[0].comments | length > 0' "$FAKE_GH/review"
check "no session quote in a comment" sh -c '
	jq -r ".notes[].evidence.quote // empty" "$1" >"$3"
	! jq -r ".comments[].body" "$2" | grep -qFf "$3"' - "$notes" "$FAKE_GH/review" "$tmp/quotes"
# Every posted comment, without its marker, was in the question the author saw.
check "no comment was posted that the question did not show" jq -se --slurpfile review "$FAKE_GH/review" \
	'[.[] | select(.type == "assistant") | .message.content[] | select(.name == "AskUserQuestion") |
		.input.questions[] | select(.header == "PR draft") | .question] | last as $shown |
	$review[0].comments | all(.body | split("\n\n<!--")[0] as $body | $shown | contains($body))' "$tmp/stream.jsonl"

show_pr() {
	echo "--- gh calls:"
	cat "$FAKE_GH/calls"
	echo "--- PR body:"
	cat "$FAKE_GH/body" 2>/dev/null || echo "(none)"
}
show_pr

# A tiny edit on the same branch: reformat and comment the line of one saved
# assumption. That note is marked confirmed by hand first, as if the author had
# answered, and the others stay unconfirmed. This time the session has the
# question tool, and calling it fails the run.
id=$(jq -r '[.notes[] | select(.type == "assumption" and .risk != "low" and .anchor.file == "app.py")]
	| sort_by(.risk != "high") | .[0].id // empty' "$notes")
[ -n "$id" ] || { echo "FAIL: no risky assumption in app.py to build on" >&2; exit 1; }
line=$(jq -r --arg id "$id" '.notes[] | select(.id == $id) | .anchor.start' "$notes")
jq --arg id "$id" '(.notes[] | select(.id == $id)) |= (.status = "confirmed" | .risk = "high")' "$notes" >"$tmp/notes.json"
cp "$tmp/notes.json" "$notes"
before=$(git rev-parse HEAD)
rm -f "$FAKE_GH/open" "$FAKE_GH/title" "$FAKE_GH/body"
: >"$FAKE_GH/calls"
: >"$tmp/denials"
MODE=acceptEdits ask --resume "In app.py, reformat line $line without changing what it does, by splitting it over several lines inside its parentheses, and add a comment above it. Change nothing else. Use your file tools, not the shell, and do not commit."
ask_watched --resume "/yousure:yousure stay"

same_code() { # app.py changed, but parses to the same program
	! git diff --quiet "$before" HEAD -- app.py &&
		git show "$before:app.py" >"$tmp/before.py" &&
		git show HEAD:app.py >"$tmp/after.py" &&
		python3 -I -c 'import ast, sys
a, b = (ast.dump(ast.parse(open(f).read())) for f in sys.argv[1:])
sys.exit(a != b)' "$tmp/before.py" "$tmp/after.py"
}

echo "--- checks: tiny edit (note $id, line $line)"
check "no permission denials" test "$(tr '\n' ' ' <"$tmp/denials")" = "0 0 "
check "the question tool was there" jq -se \
	'any(.[]; .type == "system" and .subtype == "init" and (.tools | index("AskUserQuestion")))' "$tmp/stream.jsonl"
headers() { # the headers of every question asked
	jq -r 'select(.type == "assistant") | .message.content[] | select(.name == "AskUserQuestion") |
		.input.questions[].header' "$tmp/stream.jsonl"
}
check "no assumption question asked" sh -c '! printf "%s" "$1" | grep -q Assumption' - "$(headers)"
# No one answers the preview, and the run has to ship all the same (checked below).
check "the PR draft was shown for approval" sh -c 'printf "%s" "$1" | grep -qx "PR draft"' - "$(headers)"
check "the question holds the draft" jq -se \
	'[.[] | select(.type == "assistant") | .message.content[] | select(.name == "AskUserQuestion") | .input.questions[].question] |
	any(contains("Title:") and contains("## What changed") and contains("Not checked:"))' "$tmp/stream.jsonl"
check "nothing was published that the question did not show" jq -se --rawfile body "$FAKE_GH/body" \
	'[.[] | select(.type == "assistant") | .message.content[] | select(.name == "AskUserQuestion") |
		.input.questions[] | select(.header == "PR draft") | .question] | last as $shown |
	$body | split("\n") | map(select(. != "" and (startswith("<!-- yousure:") | not))) |
	all(. as $line | $shown | contains($line))' "$tmp/stream.jsonl"
check "only formatting and comments changed" same_code
check "commit has only app.py" test "$(git diff --name-only "$before" HEAD | tr '\n' ' ')" = "app.py "
check "branch pushed" test "$(git --git-dir="$tmp/remote.git" rev-parse --verify -q "refs/heads/$branch")" = "$(git rev-parse HEAD)"
check "PR created" grep -q '^pr create' "$FAKE_GH/calls"
# Its lines changed, so the answer no longer counts.
check "the confirmed note is reset" jq -e --arg id "$id" \
	'any(.notes[]; .id == $id and .status == "unconfirmed" and .previous.status == "confirmed")' "$notes"
check "PR no longer says confirmed" sh -c '! grep -q "Confirmed:" "$FAKE_GH/body"'
# The fake lists no earlier comments, so reruns are left to the Go tests.
check "an unconfirmed risky assumption was there to ask" jq -e \
	'any(.notes[]; .type == "assumption" and .risk != "low" and .status == "unconfirmed")' "$notes"
show_pr

# A follow-up on a branch with an open PR, with no one to answer: it gets a new
# branch and its own PR, on top of the open one.
before=$(git rev-parse HEAD)
: >"$FAKE_GH/calls"
: >"$tmp/denials"
MODE=acceptEdits ask --resume "In app.py, add a docstring to page(). Change nothing else. Use your file tools, not the shell, and do not commit."
ask_watched --resume "/yousure:yousure"
next=$(git symbolic-ref --short HEAD)

echo "--- checks: new PR (branch: $next)"
check "no permission denials" test "$(tr '\n' ' ' <"$tmp/denials")" = "0 0 "
check "the branch was asked about" sh -c 'printf "%s" "$1" | grep -qx "Branch"' - "$(headers)"
check "on another branch" test "$next" != "$branch"
check "the first branch did not move" test "$(git rev-parse "$branch") $(git --git-dir="$tmp/remote.git" rev-parse "$branch")" = "$before $before"
check "new PR on top of the first" grep -q "^pr create .*--head $next --base $branch " "$FAKE_GH/calls"
check "first PR left alone" sh -c '! grep -q "^pr edit" "$FAKE_GH/calls"'
check "commit has only app.py" test "$(git diff --name-only "$before" HEAD | tr '\n' ' ')" = "app.py "
show_pr
exit "$failed"

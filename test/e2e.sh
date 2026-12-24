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

# Nothing here may reach the real GitHub, or pick up the developer's git setup.
mkdir "$tmp/bin" "$tmp/gh-config" "$tmp/zsh" "$tmp/gh"
unset GH_TOKEN GITHUB_TOKEN GH_HOST GH_REPO CLAUDECODE CLAUDE_CODE_SESSION_ID CLAUDE_CODE_ENTRYPOINT
export GH_CONFIG_DIR="$tmp/gh-config"
unset SSH_AUTH_SOCK
export GIT_SSH_COMMAND=false
export GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL="$tmp/gitconfig"
git config --global user.name e2e
git config --global user.email e2e@example.invalid
git config --global init.defaultBranch main

cat >"$tmp/bin/gh" <<'EOF'
#!/bin/sh
# Fake gh: records every call and the last PR title and body in $FAKE_GH.
echo "$*" | head -n 1 >>"$FAKE_GH/calls"
case "${1:-} ${2:-}" in
"--version ") echo "gh version 0.0.0 (fake)" ;;
"auth status") echo "Logged in to github.com (fake)" ;;
"repo view") echo '{"defaultBranchRef":{"name":"main"}}' ;;
"pr view" | "pr list")
	if [ ! -f "$FAKE_GH/open" ]; then
		[ "$2" = list ] && { echo '[]'; exit 0; }
		echo "no pull requests found for this branch" >&2
		exit 1
	fi
	jq -n --rawfile body "$FAKE_GH/body" '{state: "OPEN", url: "https://example.invalid/pr/1", body: $body}' ;;
"pr create" | "pr edit")
	while [ $# -gt 0 ]; do
		case "$1" in
		--title | -t) printf '%s\n' "$2" >"$FAKE_GH/title"; shift ;;
		--title=*) printf '%s\n' "${1#--title=}" >"$FAKE_GH/title" ;;
		--body | -b) printf '%s\n' "$2" >"$FAKE_GH/body"; shift ;;
		--body=*) printf '%s\n' "${1#--body=}" >"$FAKE_GH/body" ;;
		--body-file | -F) cat -- "$2" >"$FAKE_GH/body"; shift ;;
		--body-file=*) cat -- "${1#--body-file=}" >"$FAKE_GH/body" ;;
		esac
		shift
	done
	: >"$FAKE_GH/open"
	echo "https://example.invalid/pr/1" ;;
*) echo "fake gh: not supported: $*" >&2; exit 1 ;;
esac
EOF
chmod +x "$tmp/bin/gh"
export FAKE_GH="$tmp/gh" PATH="$tmp/bin:$PATH"
# A shell profile may reorder PATH, so the nested session reads these instead.
export SHELL=/bin/zsh ZDOTDIR="$tmp/zsh"
printf 'export PATH="%s:$PATH"\n' "$tmp/bin" >"$ZDOTDIR/.zshrc"
cp "$ZDOTDIR/.zshrc" "$ZDOTDIR/.zprofile"

git init -q --bare "$tmp/remote.git"
git init -q "$tmp/work"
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
git add .
git commit -qm "Start"
git remote add origin "$tmp/remote.git"
git push -q -u origin main
git remote set-head origin main
base=$(git rev-parse HEAD)

session=$(uuidgen | tr 'A-Z' 'a-z')
run_claude() { # run_claude <session flag> <more arguments>
	flag=$1
	shift
	claude -p "$flag" "$session" "$@" \
		--plugin-dir "$plugin" --setting-sources project,local --strict-mcp-config \
		--model "${E2E_MODEL:-sonnet}" --max-budget-usd 2 \
		--permission-mode acceptEdits \
		--allowedTools 'Bash(git switch *)' 'Bash(git push *)' 'Bash(gh *)' \
		'Bash(git --literal-pathspecs add *)' 'Bash(git --literal-pathspecs commit *)'
}
ask() { # ask <session flag> <prompt>
	run_claude "$1" "$2" --output-format json </dev/null >"$tmp/reply.json" ||
		{ cat "$tmp/reply.json"; return 1; }
	report
}
# Like ask, but the session has the question tool and every message is kept in
# stream.jsonl. No one answers: the input ends after the prompt.
ask_watched() { # ask_watched <session flag> <prompt>
	jq -nc --arg p "$2" '{type: "user", message: {role: "user", content: $p}}' |
		run_claude "$1" --input-format stream-json --output-format stream-json --verbose \
			--permission-prompt-tool stdio >"$tmp/stream.jsonl" ||
		{ tail -n 3 "$tmp/stream.jsonl"; return 1; }
	jq -c 'select(.type == "result")' "$tmp/stream.jsonl" >"$tmp/reply.json"
	report
}
report() {
	# Only the commands that change something are approved above, so anything
	# else must get through on the skill's own allowed-tools.
	jq -r '"--- reply:", .result, "--- denied: \(.permission_denials | map(.tool_name + " " + (.tool_input | tostring)))", "--- cost: \(.total_cost_usd) USD, \(.duration_ms / 1000) s"' "$tmp/reply.json"
	jq '.permission_denials | length' "$tmp/reply.json" >>"$tmp/denials"
}

# The second change rests on an assumption that is risky to get wrong.
ask --session-id "In app.py, make page() cap size at 100 and add save_page(path, rows), which overwrites the file at path with the rows, one per line. Take it as given that nothing else writes that file at the same time, and do not guard against it. Also add test_app.py with one test of the cap, and add pages/[id].py (keep the brackets in the name) with a one-line function. Do not run the test and do not commit. Write the files with your file tools, not the shell. Then run \`gh --version\`."
grep -qx -- '--version' "$FAKE_GH/calls" 2>/dev/null ||
	{ echo "FAIL: the nested session does not run the fake gh" >&2; exit 1; }

# Changes that are not part of the task: one unstaged, one already staged.
echo "eggs" >>dirty.txt
echo "# unrelated" >>pages/i.py
echo "draft" >staged.txt
git add staged.txt

ask --resume "/yousure:yousure"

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
check "PR body at most 10 lines" test "$(grep -c '' "$FAKE_GH/body" 2>/dev/null || echo 99)" -le 10
check "PR body passed as a file" grep -q '^pr create .*--body-file' "$FAKE_GH/calls"
check "PR body part is marked" test "$(grep -cE '^<!-- yousure:(start|end) -->$' "$FAKE_GH/body" 2>/dev/null)" = 2
check "no session quote published" no_quotes
# This run has no one to answer, so the questions must not stop it (see the
# checks above) and must leave the notes as they were. Confirming and correcting
# need a person, and are not tested here.
check "a risky assumption was recorded" jq -e 'any(.notes[]; .type == "assumption" and .risk != "low")' "$notes"
check "unanswered assumptions stay unconfirmed" jq -e \
	'all(.notes[] | select(.type == "assumption"); .status == "unconfirmed" and .answer == null)' "$notes"
check "PR marks them unconfirmed" grep -qiw unconfirmed "$FAKE_GH/body"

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
ask --resume "In app.py, reformat line $line without changing what it does, by splitting it over several lines inside its parentheses, and add a comment above it. Change nothing else. Use your file tools, not the shell, and do not commit."
ask_watched --resume "/yousure:yousure"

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
check "no question asked" jq -se \
	'all(.[] | select(.type == "assistant") | .message.content[]; .name != "AskUserQuestion")' "$tmp/stream.jsonl"
check "only formatting and comments changed" same_code
check "commit has only app.py" test "$(git diff --name-only "$before" HEAD | tr '\n' ' ')" = "app.py "
check "branch pushed" test "$(git --git-dir="$tmp/remote.git" rev-parse --verify -q "refs/heads/$branch")" = "$(git rev-parse HEAD)"
check "PR created" grep -q '^pr create' "$FAKE_GH/calls"
check "the confirmed note stays confirmed" jq -e --arg id "$id" 'any(.notes[]; .id == $id and .status == "confirmed")' "$notes"
check "an unconfirmed risky assumption was there to ask" jq -e \
	'any(.notes[]; .type == "assumption" and .risk != "low" and .status == "unconfirmed")' "$notes"
show_pr
exit "$failed"

# Shared by test/e2e.sh and eval/run.sh: runs Claude Code in a throwaway
# repository with a local bare remote and a fake gh.

# isolate <scratch folder>: nothing run after this may reach the real GitHub, or
# pick up the developer's git setup.
isolate() {
	mkdir -p "$1/bin" "$1/gh-config" "$1/zsh" "$1/gh"
	unset GH_TOKEN GITHUB_TOKEN GH_HOST GH_REPO CLAUDECODE CLAUDE_CODE_SESSION_ID CLAUDE_CODE_ENTRYPOINT
	unset SSH_AUTH_SOCK
	export GH_CONFIG_DIR="$1/gh-config"
	export GIT_SSH_COMMAND=false
	export GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL="$1/gitconfig"
	git config --global user.name e2e
	git config --global user.email e2e@example.invalid
	git config --global init.defaultBranch main

	cat >"$1/bin/gh" <<'EOF'
#!/bin/sh
# Fake gh: records every call and the last PR title and body in $FAKE_GH.
echo "$*" | head -n 1 >>"$FAKE_GH/calls"
case "${1:-} ${2:-}" in
"--version ") echo "gh version 0.0.0 (fake)" ;;
"auth status") echo "Logged in to github.com (fake)" ;;
"repo view") echo '{"defaultBranchRef":{"name":"main"}}' ;;
"pr list")
	# $6 is the head branch asked about. open lists those that have a PR.
	grep -qxF -- "$6" "$FAKE_GH/open" 2>/dev/null || { echo '[]'; exit 0; }
	jq -n --rawfile body "$FAKE_GH/body" '[{url: "https://example.invalid/o/r/pull/1", body: $body, isCrossRepository: false}]' ;;
"pr create" | "pr edit")
	head=""
	while [ $# -gt 0 ]; do
		case "$1" in
		--head) head=$2; shift ;;
		--title | -t) printf '%s\n' "$2" >"$FAKE_GH/title"; shift ;;
		--title=*) printf '%s\n' "${1#--title=}" >"$FAKE_GH/title" ;;
		--body | -b) printf '%s\n' "$2" >"$FAKE_GH/body"; shift ;;
		--body=*) printf '%s\n' "${1#--body=}" >"$FAKE_GH/body" ;;
		--body-file | -F) cat -- "$2" >"$FAKE_GH/body"; shift ;;
		--body-file=*) cat -- "${1#--body-file=}" >"$FAKE_GH/body" ;;
		esac
		shift
	done
	[ -z "$head" ] || echo "$head" >>"$FAKE_GH/open"
	echo "https://example.invalid/o/r/pull/1" ;;
"api --hostname")
	# Lists no comments, and keeps each review it is sent in $FAKE_GH/review.
	case "$*" in
	*--paginate*/files)
		# The PR's files and their patches, as GitHub lists them.
		git diff --name-only main HEAD | while IFS= read -r f; do
			jq -n --arg f "$f" --arg p "$(git diff -U3 main HEAD -- ":(literal)$f" | sed -n '/^@@/,$p')" '{filename: $f, patch: $p}'
		done | jq -s . ;;
	*--paginate*) echo '[]' ;;
	*) cat "$8" >>"$FAKE_GH/review"; echo '{}' ;;
	esac ;;
*) echo "fake gh: not supported: $*" >&2; exit 1 ;;
esac
EOF
	chmod +x "$1/bin/gh"
	export FAKE_GH="$1/gh" PATH="$1/bin:$PATH"
	# A shell profile may reorder PATH, so the nested session reads these instead.
	export SHELL=/bin/zsh ZDOTDIR="$1/zsh"
	printf 'export PATH="%s:$PATH"\n' "$1/bin" >"$ZDOTDIR/.zshrc"
	cp "$ZDOTDIR/.zshrc" "$ZDOTDIR/.zprofile"
}

# publish <scratch folder>: commit the files of the current folder as the start
# of a repository, and push them to a new bare remote.
publish() {
	git init -q --bare "$1/remote.git"
	git init -q
	git add .
	git commit -qm "Start"
	git remote add origin "$1/remote.git"
	git push -q -u origin main
	git remote set-head origin main
}

new_session() { uuidgen | tr 'A-Z' 'a-z'; }

# claude_in_scratch <arguments>: claude -p without the developer's settings.
claude_in_scratch() {
	claude -p "$@" --setting-sources project,local --strict-mcp-config \
		--model "${E2E_MODEL:-sonnet}" --max-budget-usd "${CAP:-2}"
}

# run_claude <session flag> <more arguments>: in $session, with the plugin at $plugin.
run_claude() {
	flag=$1
	shift
	claude_in_scratch "$flag" "$session" "$@" --plugin-dir "$plugin" \
		--permission-mode "${MODE:-default}" \
		--allowedTools 'Bash(yousure ship *)' 'Bash(gh --version)'
}

# watch <session flag> <prompt>: like run_claude, but the session has the question
# tool and every message is printed. No one answers: the input ends after the prompt.
watch() {
	jq -nc --arg p "$2" '{type: "user", message: {role: "user", content: $p}}' |
		run_claude "$1" --input-format stream-json --output-format stream-json --verbose \
			--permission-prompt-tool stdio
}

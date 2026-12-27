package ship

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeGH records its calls and keeps the PR body in $FAKE_GH. The files
// signed-out, not-github, fork and closed change what it answers.
const fakeGH = `#!/bin/sh
echo "$*" >>"$FAKE_GH/calls"
case "$1 $2" in
"auth status") [ ! -f "$FAKE_GH/signed-out" ] || exit 1 ;;
"repo view")
	[ ! -f "$FAKE_GH/not-github" ] || { echo "not a GitHub repository" >&2; exit 1; }
	fork=false
	[ ! -f "$FAKE_GH/fork" ] || fork=true
	printf '{"isFork":%s,"defaultBranchRef":{"name":"main"}}\n' "$fork" ;;
"pr list")
	# $6 is the head branch asked about; pr-<head>.json answers for that one only.
	if [ -f "$FAKE_GH/pr-$6.json" ]; then cat "$FAKE_GH/pr-$6.json"
	elif [ -f "$FAKE_GH/pr.json" ]; then cat "$FAKE_GH/pr.json"
	else echo '[]'; fi ;;
"pr create" | "pr edit")
	verb=$2
	while [ $# -gt 0 ]; do
		case "$1" in
		--body-file) cp "$2" "$FAKE_GH/body"; shift ;;
		--title) printf '%s' "$2" >"$FAKE_GH/title"; shift ;;
		esac
		shift
	done
	echo "$verb" >>"$FAKE_GH/verbs"
	echo "https://example.invalid/o/r/pull/1" ;;
"api --hostname")
	case "$*" in
	*--paginate*/files)
		if [ -f "$FAKE_GH/files.json" ]; then cat "$FAKE_GH/files.json"; else echo '[]'; fi ;;
	*--paginate*)
		if [ -f "$FAKE_GH/comments.json" ]; then cat "$FAKE_GH/comments.json"; else echo '[]'; fi ;;
	*)
		method=$5 path=$6
		[ "$method" != POST ] || [ ! -f "$FAKE_GH/review-fails" ] || { echo "Validation Failed" >&2; exit 1; }
		[ "$method" != PATCH ] || [ ! -f "$FAKE_GH/patch-fails" ] || { echo "Forbidden" >&2; exit 1; }
		kind=review
		[ "$method" = POST ] || kind=patch
		cat "$8" >>"$FAKE_GH/$kind"
		echo "$method $path" >>"$FAKE_GH/api"
		echo '{}' ;;
	esac ;;
*) echo "fake gh: not supported: $*" >&2; exit 1 ;;
esac
`

type repo struct {
	t           *testing.T
	dir, remote string
	gh          string // the fake gh's folder
}

// newRepo makes a repository on main with one commit, pushed to a bare remote,
// and puts a fake gh on PATH.
func newRepo(t *testing.T) *repo {
	t.Helper()
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := &repo{t: t, dir: filepath.Join(tmp, "work"), remote: filepath.Join(tmp, "remote.git"), gh: filepath.Join(tmp, "gh")}
	bin := filepath.Join(tmp, "bin")
	for _, d := range []string{r.dir, r.remote, r.gh, bin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(fakeGH), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_GH", r.gh)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(tmp, "gitconfig"))
	for _, k := range []string{"NAME", "EMAIL"} {
		t.Setenv("GIT_AUTHOR_"+k, "t@example.invalid")
		t.Setenv("GIT_COMMITTER_"+k, "t@example.invalid")
	}

	r.git("-C", r.remote, "init", "-q", "--bare", "-b", "main")
	r.git("init", "-q", "-b", "main")
	r.write("app.py", "one\n")
	r.git("add", ".")
	r.git("commit", "-qm", "Start")
	r.git("remote", "add", "origin", r.remote)
	r.git("push", "-q", "-u", "origin", "main")
	r.git("remote", "set-head", "origin", "main")
	return r
}

func (r *repo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = r.dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %s", args, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *repo) write(path, text string) {
	r.t.Helper()
	full := filepath.Join(r.dir, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

// flag changes how the fake gh answers.
func (r *repo) flag(name, content string) {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(r.gh, name), []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *repo) read(name string) string {
	data, _ := os.ReadFile(filepath.Join(r.gh, name))
	return string(data)
}

package ship

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const body = "<!-- yousure:start -->\nAdds a thing\n<!-- yousure:end -->\n"

// onTask is a repository on branch task with one change to app.py.
func onTask(t *testing.T) *repo {
	r := newRepo(t)
	r.git("switch", "-qc", "task")
	r.write("app.py", "two\n")
	return r
}

func shipIt(r *repo, o Options) (string, error) {
	r.t.Helper()
	if o.Title == "" {
		o.Title = "Do the task"
	}
	if o.BodyFile == "" {
		r.write(".git/body.md", body)
		o.BodyFile = filepath.Join(r.dir, ".git", "body.md")
	}
	var out bytes.Buffer
	err := Ship(r.dir, o, &out)
	return out.String(), err
}

func committed(r *repo) []string {
	return strings.Fields(r.git("show", "--name-only", "--no-renames", "--format=", "HEAD"))
}

func (r *repo) pushed(branch string) bool {
	return r.git("ls-remote", "origin", "refs/heads/"+branch) != ""
}

func TestShipCommitsPushesAndOpensThePR(t *testing.T) {
	r := onTask(t)
	r.write("pages/[id].js", "new\n")
	r.write("pages/i.js", "not mine\n")
	r.write("staged.txt", "not mine\n")
	r.git("add", "staged.txt")

	out, err := shipIt(r, Options{Files: []string{"app.py", "pages/[id].js"}, Trailer: "Co-Authored-By: A <a@example.invalid>"})
	if err != nil {
		t.Fatal(err, out)
	}
	if got := committed(r); !slices.Equal(got, []string{"app.py", "pages/[id].js"}) {
		t.Errorf("committed %v", got)
	}
	if got := r.git("log", "-1", "--format=%B"); !strings.Contains(got, "Do the task\n\nCo-Authored-By:") {
		t.Errorf("message %q", got)
	}
	if got := r.git("status", "--porcelain", "--", "staged.txt"); !strings.HasPrefix(got, "A ") {
		t.Errorf("staged file: %q", got)
	}
	if r.git("ls-remote", "origin", "refs/heads/task") == "" || r.git("rev-parse", "origin/task") != r.git("rev-parse", "HEAD") {
		t.Error("not pushed")
	}
	if r.read("verbs") != "create\n" || r.read("body") != body || r.read("title") != "Do the task" {
		t.Errorf("gh: %q %q %q", r.read("verbs"), r.read("body"), r.read("title"))
	}
	if !strings.Contains(r.read("calls"), "--head task --base main") || !strings.Contains(out, "https://example.invalid/o/r/pull/1") {
		t.Errorf("calls %q, output %q", r.read("calls"), out)
	}
}

func TestShipDeletionsAndRenames(t *testing.T) {
	r := newRepo(t)
	r.write("old.py", "a\nb\nc\n")
	r.write("gone.py", "g\n")
	r.write("removed.py", "r\n")
	r.git("add", ".")
	r.git("commit", "-qm", "More")
	r.git("push", "-q")
	r.git("switch", "-qc", "task")
	r.git("mv", "old.py", "new.py")
	r.git("rm", "-q", "gone.py")
	if err := os.Remove(filepath.Join(r.dir, "removed.py")); err != nil {
		t.Fatal(err)
	}

	files := []string{"new.py", "old.py", "gone.py", "removed.py"}
	if _, err := shipIt(r, Options{Files: []string{"new.py"}}); err == nil || !strings.Contains(err.Error(), "old.py") {
		t.Fatalf("half a rename: %v", err)
	}
	if out, err := shipIt(r, Options{Files: files}); err != nil {
		t.Fatal(err, out)
	}
	if got := r.git("status", "--porcelain"); got != "" {
		t.Errorf("left over: %q", got)
	}
	// A second run has nothing new to commit, though three of the names are gone.
	head := r.git("rev-parse", "HEAD")
	r.flag("pr.json", `[{"url":"u","body":""}]`)
	if out, err := shipIt(r, Options{Files: files}); err != nil {
		t.Fatal(err, out)
	}
	if r.git("rev-parse", "HEAD") != head || r.read("verbs") != "create\nedit\n" {
		t.Errorf("rerun: verbs %q", r.read("verbs"))
	}
}

func TestShipRefuses(t *testing.T) {
	tests := []struct {
		name  string
		setup func(r *repo)
		o     Options
		want  string
	}{
		{name: "default branch", setup: func(r *repo) { r.git("switch", "-q", "main") }, want: "default branch"},
		{name: "merge in progress", setup: func(r *repo) { r.write(".git/MERGE_HEAD", r.git("rev-parse", "HEAD")+"\n") }, want: "in progress"},
		{name: "rebase in progress", setup: func(r *repo) { r.write(".git/rebase-merge/x", "") }, want: "in progress"},
		{name: "secret file", setup: func(r *repo) { r.write(".env", "K=1\n") }, o: Options{Files: []string{".env"}}, want: "secret"},
		{name: "secret in an earlier commit", setup: func(r *repo) {
			r.write("k.pem", "K\n")
			r.git("add", "k.pem")
			r.git("commit", "-qm", "Add key")
			r.git("rm", "-q", "k.pem")
			r.git("commit", "-qm", "Drop key")
		}, want: "k.pem"},
		{name: "notes", setup: func(r *repo) { r.write(".prnotes/x", "") }, o: Options{Files: []string{".prnotes/x"}}, want: ".prnotes"},
		{name: "outside", o: Options{Files: []string{"../x"}}, want: "inside"},
		{name: "a directory", setup: func(r *repo) { r.write("sub/.env", "K=1\n") }, o: Options{Files: []string{"sub"}}, want: "directory"},
		{name: "everything", o: Options{Files: []string{"."}}, want: "directory"},
		{name: "ignored file", setup: func(r *repo) {
			r.write(".git/info/exclude", "local.cfg\n")
			r.write("local.cfg", "x\n")
		}, o: Options{Files: []string{"local.cfg"}}, want: "ignored"},
		{name: "unknown file", o: Options{Files: []string{"nope.py"}}, want: "nope.py"},
		{name: "two line title", o: Options{Title: "a\nb"}, want: "title"},
		{name: "two line trailer", o: Options{Trailer: "a\nb"}, want: "trailer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := onTask(t)
			if tt.setup != nil {
				tt.setup(r)
			}
			if tt.o.Files == nil {
				tt.o.Files = []string{"app.py"}
			}
			head := r.git("rev-parse", "HEAD")
			_, err := shipIt(r, tt.o)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got %v, want %q", err, tt.want)
			}
			if r.git("rev-parse", "HEAD") != head || r.pushed("task") || r.read("verbs") != "" {
				t.Error("something changed")
			}
		})
	}
}

func TestShipRefusesABadBody(t *testing.T) {
	quote := "please retry it three times"
	for name, text := range map[string]string{
		"no markers":   "Adds a thing\n",
		"text outside": "hello\n" + body,
		"two sections": body + body,
		"too long":     "<!-- yousure:start -->\n" + strings.Repeat("x\n", 99) + "<!-- yousure:end -->\n",
		"quotes":       "<!-- yousure:start -->\nThe user said: please retry  it three\ntimes\n<!-- yousure:end -->\n",
	} {
		t.Run(name, func(t *testing.T) {
			r := onTask(t)
			r.write(".prnotes/task.json", `{"version":1,"branch":"task","intents":[{"id":"i1","text":"t"}],"notes":[{"id":"n1","intent":"i1","type":"change","text":"c","why":"w","risk":"high","evidence":{"speaker":"user","quote":"`+quote+`"},"decidedBy":"user","anchor":null,"status":"unconfirmed","answer":null,"previous":null}]}`)
			r.write(".git/body.md", text)
			_, err := shipIt(r, Options{Files: []string{"app.py"}, BodyFile: filepath.Join(r.dir, ".git/body.md")})
			if err == nil || !strings.Contains(err.Error(), "body") {
				t.Errorf("got %v", err)
			}
			if r.pushed("task") {
				t.Error("pushed")
			}
		})
	}
}

func TestShipAcceptsAHundredLineBody(t *testing.T) {
	r := onTask(t)
	r.write(".git/body.md", "<!-- yousure:start -->\n"+strings.Repeat("x\n", 98)+"<!-- yousure:end -->\n")
	if _, err := shipIt(r, Options{Files: []string{"app.py"}, BodyFile: filepath.Join(r.dir, ".git/body.md")}); err != nil {
		t.Fatal(err)
	}
}

func TestShipUnpushedDefaultBranchCommits(t *testing.T) {
	r := newRepo(t)
	r.write("mine.txt", "x\n")
	r.git("add", ".")
	r.git("commit", "-qm", "My unpushed work")
	r.git("switch", "-qc", "task")
	r.write("app.py", "two\n")

	o := Options{Files: []string{"app.py"}}
	if _, err := shipIt(r, o); err == nil || !strings.Contains(err.Error(), "My unpushed work") {
		t.Fatalf("got %v", err)
	}
	o.IncludeDefaultCommits = true
	if out, err := shipIt(r, o); err != nil || !r.pushed("task") {
		t.Fatal(err, out)
	}
}

func TestShipNeverPushesToTheUpstream(t *testing.T) {
	r := newRepo(t)
	r.git("switch", "-qc", "task", "--track", "origin/main")
	r.git("config", "push.default", "upstream")
	r.write("app.py", "two\n")
	main := r.git("rev-parse", "origin/main")
	if out, err := shipIt(r, Options{Files: []string{"app.py"}}); err != nil {
		t.Fatal(err, out)
	}
	if !r.pushed("task") || !strings.HasPrefix(r.git("ls-remote", "origin", "refs/heads/main"), main) {
		t.Error("main moved")
	}
}

func TestShipStopsWhenAHookFails(t *testing.T) {
	r := onTask(t)
	r.write(".git/hooks/pre-commit", "#!/bin/sh\necho lint failed\nexit 1\n")
	if err := os.Chmod(filepath.Join(r.dir, ".git/hooks/pre-commit"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := shipIt(r, Options{Files: []string{"app.py"}})
	if err == nil || !strings.Contains(err.Error(), "lint failed") || r.pushed("task") {
		t.Errorf("got %v", err)
	}
}

func TestShipReportsARejectedPush(t *testing.T) {
	r := onTask(t)
	r.git("push", "-q", "origin", "main:refs/heads/task")
	other := filepath.Join(t.TempDir(), "other")
	r.git("clone", "-q", "-b", "task", r.remote, other)
	if err := os.WriteFile(filepath.Join(other, "theirs"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.git("-C", other, "add", "theirs")
	r.git("-C", other, "commit", "-qm", "Theirs")
	r.git("-C", other, "push", "-q")

	_, err := shipIt(r, Options{Files: []string{"app.py"}})
	if err == nil || !strings.Contains(err.Error(), "committed, but the push failed") || r.read("verbs") != "" {
		t.Errorf("got %v", err)
	}
}

func TestShipUpdatesOnlyItsPartOfTheBody(t *testing.T) {
	for old, want := range map[string]string{
		"Mine\n\n<!-- yousure:start -->\nold\n<!-- yousure:end -->\n\nAlso mine\n":       "Mine\n\n" + strings.TrimSpace(body) + "\n\nAlso mine\n",
		"Mine\r\n<!-- yousure:start -->\r\nold\r\n<!-- yousure:end -->\r\nAlso mine\r\n": "Mine\n" + strings.TrimSpace(body) + "\nAlso mine\n",
		"Mine only\n": "Mine only\n\n" + body,
		"":            body,
	} {
		r := onTask(t)
		data := strings.NewReplacer("\r", `\r`, "\n", `\n`).Replace(old)
		r.flag("pr.json", `[{"url":"u","body":"`+data+`"}]`)
		if out, err := shipIt(r, Options{Files: []string{"app.py"}}); err != nil {
			t.Fatal(err, out)
		}
		if r.read("verbs") != "edit\n" || r.read("body") != want {
			t.Errorf("from %q: %q %q", old, r.read("verbs"), r.read("body"))
		}
	}
}

func TestShipWithoutAWayToOpenAPR(t *testing.T) {
	for _, state := range []string{"signed-out", "not-github", "fork"} {
		r := onTask(t)
		r.flag(state, "")
		out, err := shipIt(r, Options{Files: []string{"app.py"}})
		if err != nil || !r.pushed("task") || r.read("verbs") != "" || !strings.Contains(out, "open the PR") {
			t.Errorf("%s: %v %q", state, err, out)
		}
	}
	r := onTask(t)
	r.git("remote", "remove", "origin")
	out, err := shipIt(r, Options{Files: []string{"app.py"}})
	if err != nil || !strings.Contains(out, "no remote") || len(committed(r)) != 1 {
		t.Errorf("no remote: %v %q", err, out)
	}
}

func TestShipWithNothingToDo(t *testing.T) {
	r := newRepo(t)
	r.git("switch", "-qc", "task")
	if _, err := shipIt(r, Options{Files: []string{"app.py"}}); err == nil || !strings.Contains(err.Error(), "nothing") {
		t.Errorf("got %v", err)
	}
}

package ship

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func (r *repo) hook(name, script string) {
	r.t.Helper()
	r.write(".git/hooks/"+name, "#!/bin/sh\n"+script+"\n")
	if err := os.Chmod(filepath.Join(r.dir, ".git/hooks", name), 0o755); err != nil {
		r.t.Fatal(err)
	}
}

func mustShip(t *testing.T, r *repo, files ...string) string {
	t.Helper()
	out, err := shipIt(r, Options{Files: files})
	if err != nil {
		t.Fatal(err, out)
	}
	return out
}

func TestShipUndoesACommitAHookAddedFilesTo(t *testing.T) {
	r := onTask(t)
	r.write("mine.txt", "wip\n")
	r.hook("pre-commit", "git add -A")
	head := r.git("rev-parse", "HEAD")
	for range 2 { // running it again must not publish them either
		_, err := shipIt(r, Options{Files: []string{"app.py"}})
		if err == nil || !strings.Contains(err.Error(), "mine.txt") {
			t.Fatalf("got %v", err)
		}
		if r.git("rev-parse", "HEAD") != head || r.pushed("task") {
			t.Fatal("the commit was kept or pushed")
		}
	}
}

func TestDiffHidesASecretInADirectoryThatReplacedAFile(t *testing.T) {
	r := newRepo(t)
	r.write("conf", "old\n")
	r.git("add", ".")
	r.git("commit", "-qm", "Conf")
	r.git("push", "-q")
	r.git("switch", "-qc", "task")
	r.git("rm", "-q", "conf")
	r.write("conf/.env", "SECRET_ONE\n")
	r.git("add", "conf/.env")
	var out bytes.Buffer
	if err := Diff(r.dir, &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "SECRET_ONE") {
		t.Errorf("shown:\n%s", out.String())
	}
}

func TestShipRefusesWithoutTheRemotesDefaultBranch(t *testing.T) {
	r := onTask(t)
	r.git("update-ref", "-d", "refs/remotes/origin/main")
	if _, err := shipIt(r, Options{Files: []string{"app.py"}}); err == nil || !strings.Contains(err.Error(), "git fetch origin") {
		t.Errorf("got %v", err)
	}
	if r.pushed("task") {
		t.Error("pushed")
	}
}

func TestMoreSecretNames(t *testing.T) {
	for _, p := range []string{".envrc", ".env-local", ".env_production"} {
		if !Secret(p) {
			t.Errorf("%s: not secret", p)
		}
	}
}

func TestShipFindsSecretsInMergesAndTypeChanges(t *testing.T) {
	t.Run("added by a merge commit", func(t *testing.T) {
		r := onTask(t)
		r.git("stash", "-q")
		r.git("switch", "-qc", "side")
		r.write("side.txt", "s\n")
		r.git("add", ".")
		r.git("commit", "-qm", "Side")
		r.git("switch", "-q", "task")
		r.git("merge", "-q", "--no-commit", "--no-ff", "side")
		r.write(".env", "K=1\n")
		r.git("add", ".env")
		r.git("commit", "-qm", "Merge")
		r.git("rm", "-q", ".env")
		r.git("commit", "-qm", "Drop")
		r.git("stash", "pop", "-q")
		if _, err := shipIt(r, Options{Files: []string{"app.py"}}); err == nil || !strings.Contains(err.Error(), ".env") {
			t.Errorf("got %v", err)
		}
	})
	t.Run("a link turned into a file", func(t *testing.T) {
		r := newRepo(t)
		if err := os.Symlink("app.py", filepath.Join(r.dir, ".env")); err != nil {
			t.Fatal(err)
		}
		r.git("add", ".")
		r.git("commit", "-qm", "Link")
		r.git("push", "-q")
		r.git("switch", "-qc", "task")
		if err := os.Remove(filepath.Join(r.dir, ".env")); err != nil {
			t.Fatal(err)
		}
		r.write(".env", "KEY=real\n")
		r.git("add", ".env")
		r.git("commit", "-qm", "Real")
		r.write("app.py", "two\n")
		if _, err := shipIt(r, Options{Files: []string{"app.py"}}); err == nil || !strings.Contains(err.Error(), ".env") {
			t.Errorf("got %v", err)
		}
	})
	t.Run("merging the default branch brings nothing new", func(t *testing.T) {
		r := newRepo(t)
		r.git("switch", "-qc", "task")
		r.write("mine.py", "m\n")
		r.git("add", ".")
		r.git("commit", "-qm", "Mine")
		r.git("switch", "-q", "main")
		r.write("test.pem", "fixture\n")
		r.git("add", ".")
		r.git("commit", "-qm", "Fixture")
		r.git("push", "-q")
		r.git("switch", "-q", "task")
		r.git("merge", "-q", "--no-edit", "main")
		r.write("app.py", "two\n")
		mustShip(t, r, "app.py")
	})
}

func TestShipRefusesTheDefaultBranchInAnyCase(t *testing.T) {
	r := newRepo(t)
	r.git("symbolic-ref", "HEAD", "refs/heads/Main")
	r.write("app.py", "two\n")
	if _, err := shipIt(r, Options{Files: []string{"app.py"}}); err == nil || !strings.Contains(err.Error(), "default branch") {
		t.Errorf("got %v", err)
	}
}

func TestShipLeavesHooksTheirPathPatterns(t *testing.T) {
	r := onTask(t)
	r.write("x.go", "package x\n")
	r.hook("pre-commit", `test -z "$(git diff --cached --name-only -- '*.go')" || { echo go check; exit 1; }`)
	if _, err := shipIt(r, Options{Files: []string{"x.go"}}); err == nil || !strings.Contains(err.Error(), "go check") {
		t.Errorf("got %v", err)
	}
}

func TestShipPushesNoTags(t *testing.T) {
	r := onTask(t)
	r.git("add", "app.py")
	r.git("commit", "-qm", "Two")
	r.git("tag", "-a", "private", "-m", "secret note")
	r.git("config", "push.followTags", "true")
	mustShip(t, r, "app.py")
	if got := r.git("ls-remote", "--tags", "origin"); got != "" {
		t.Errorf("pushed %q", got)
	}
}

func TestReplaceSectionMatchesWholeLinesOnly(t *testing.T) {
	old := "Writes `<!-- yousure:start -->` first.\nKeep me\n<!-- yousure:start -->\nold\n<!-- yousure:end -->\nAfter"
	want := "Writes `<!-- yousure:start -->` first.\nKeep me\n" + strings.TrimSpace(body) + "\nAfter"
	if got := replaceSection(old, body); got != want {
		t.Errorf("got %q", got)
	}
}

func TestShipChecksTheTrailerForQuotes(t *testing.T) {
	r := onTask(t)
	r.write(".prnotes/task.json", `{"version":1,"branch":"task","intents":[{"id":"i1","text":"t"}],"notes":[{"id":"n1","intent":"i1","type":"change","text":"c","why":"w","risk":"high","evidence":{"speaker":"user","quote":"our client is about to leave"},"decidedBy":"user","anchor":null,"status":"unconfirmed","answer":null,"previous":null}]}`)
	_, err := shipIt(r, Options{Files: []string{"app.py"}, Trailer: "our client is about to leave"})
	if err == nil || !strings.Contains(err.Error(), "quotes") {
		t.Errorf("got %v", err)
	}
}

func TestShipRerunAfterAFailedPushOfARename(t *testing.T) {
	r := newRepo(t)
	r.git("switch", "-qc", "task")
	r.write("a.go", "a\n")
	r.write("c.go", "c\n")
	r.git("add", ".")
	r.git("commit", "-qm", "Add")
	r.git("mv", "a.go", "b.go")
	r.git("rm", "-qf", "c.go")
	r.write("-remote-hook", "")
	hook := filepath.Join(r.remote, "hooks", "pre-receive")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := []string{"a.go", "b.go", "c.go"}
	if _, err := shipIt(r, Options{Files: files}); err == nil {
		t.Fatal("the push did not fail")
	}
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	mustShip(t, r, files...)
}

func TestStatusDoesNotWaitForAPasswordProgram(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("WWW-Authenticate", `Basic realm="x"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()
	r := newRepo(t)
	r.git("remote", "set-head", "origin", "--delete")
	r.git("remote", "set-url", "origin", server.URL+"/o/r.git")
	asked := filepath.Join(r.gh, "asked")
	r.flag("askpass", "#!/bin/sh\ntouch "+asked+"\nsleep 30\n")
	if err := os.Chmod(filepath.Join(r.gh, "askpass"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_ASKPASS", filepath.Join(r.gh, "askpass"))
	status(t, r)
	if _, err := os.Stat(asked); err == nil {
		t.Error("asked for a password")
	}
}

func TestShipDoesNotWaitForWhatAHookLeftRunning(t *testing.T) {
	r := onTask(t)
	r.hook("post-commit", "sleep 30 &")
	start := time.Now()
	mustShip(t, r, "app.py")
	if took := time.Since(start); took > 20*time.Second {
		t.Errorf("took %v", took)
	}
}

func TestShipKeepsPartialStagingWhenTheCommitFails(t *testing.T) {
	r := onTask(t)
	r.git("add", "app.py")
	r.write("app.py", "two\nthree\n")
	r.hook("pre-commit", "exit 1")
	staged := r.git("diff", "--cached")
	if _, err := shipIt(r, Options{Files: []string{"app.py"}}); err == nil {
		t.Fatal("no error")
	}
	if got := r.git("diff", "--cached"); got != staged {
		t.Errorf("staged now:\n%s", got)
	}
}

func TestShipReadsThePRAgainAfterThePush(t *testing.T) {
	r := onTask(t)
	r.flag("pr.json", `[{"url":"u","body":"old"}]`)
	r.hook("pre-commit", `echo '[{"url":"u","body":"edited while hooks ran"}]' > "$FAKE_GH/pr.json"`)
	mustShip(t, r, "app.py")
	got := strings.Split(r.read("body"), "\n")
	if !slices.Contains(got, "edited while hooks ran") {
		t.Errorf("body %q", got)
	}
}

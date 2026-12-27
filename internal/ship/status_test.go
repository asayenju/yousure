package ship

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"
)

func status(t *testing.T, r *repo) *State {
	t.Helper()
	s, err := Status(r.dir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestStatus(t *testing.T) {
	r := newRepo(t)
	r.git("switch", "-qc", "feature/x")
	r.write("app.py", "two\n")
	r.write("new file.py", "x\n")
	r.write(".env", "KEY=1\n")

	s := status(t, r)
	if s.Branch != "feature/x" || s.Remote != "origin" || s.Default != "main" || s.Base != "origin/main" || s.OnDefault {
		t.Errorf("got %+v", s)
	}
	want := []Change{
		{Path: "app.py", Status: " M"},
		{Path: ".env", Status: "??", Secret: true},
		{Path: "new file.py", Status: "??"},
	}
	if !slices.Equal(s.Files, want) {
		t.Errorf("files: got %+v", s.Files)
	}
	if s.GH != "ok" || s.PR != nil {
		t.Errorf("gh: %q %+v", s.GH, s.PR)
	}
}

func TestStatusFindsTheOpenPR(t *testing.T) {
	r := newRepo(t)
	r.git("switch", "-qc", "task")
	r.flag("pr.json", `[{"url":"u","body":"b","isCrossRepository":true},{"url":"mine","body":"b","isCrossRepository":false}]`)
	if s := status(t, r); s.PR == nil || s.PR.URL != "mine" {
		t.Errorf("got %+v", s.PR)
	}
}

func TestStatusSaysWhyThereCanBeNoPR(t *testing.T) {
	for _, state := range []string{"signed-out", "not-github", "fork"} {
		r := newRepo(t)
		r.flag(state, "")
		if got, want := status(t, r).GH, strings.ReplaceAll(state, "-", " "); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestStatusReportsUnpushedDefaultBranchCommits(t *testing.T) {
	r := newRepo(t)
	r.write("mine.txt", "x\n")
	r.git("add", ".")
	r.git("commit", "-qm", "My unpushed work")
	for _, branch := range []string{"main", "task"} {
		if branch == "task" {
			r.git("switch", "-qc", "task")
		}
		s := status(t, r)
		if len(s.UnpushedDefault) != 1 || !strings.HasSuffix(s.UnpushedDefault[0], "My unpushed work") {
			t.Errorf("%s: got %v", branch, s.UnpushedDefault)
		}
	}
}

func TestStatusWithoutARemote(t *testing.T) {
	r := newRepo(t)
	r.git("remote", "remove", "origin")
	s := status(t, r)
	if s.Remote != "" || s.Default != "main" || s.Base != "main" || !s.OnDefault || s.GH != "" {
		t.Errorf("got %+v", s)
	}
}

func TestStatusNeedsABranch(t *testing.T) {
	r := newRepo(t)
	r.git("switch", "-q", "--detach")
	if _, err := Status(r.dir); err == nil || !strings.Contains(err.Error(), "detached") {
		t.Errorf("got %v", err)
	}
}

func TestBranch(t *testing.T) {
	r := newRepo(t)
	r.git("branch", "taken")
	for _, name := range []string{"taken", "-f", "--discard-changes", "a b", ""} {
		if err := Branch(r.dir, name, false); err == nil {
			t.Errorf("%q: no error", name)
		}
	}
	if err := Branch(r.dir, "feature/y", false); err != nil {
		t.Fatal(err)
	}
	if got := r.git("branch", "--show-current"); got != "feature/y" {
		t.Errorf("on %q", got)
	}
}

func TestDiff(t *testing.T) {
	r := newRepo(t)
	r.git("switch", "-qc", "task")
	r.write("committed.py", "committed\n")
	r.git("add", ".")
	r.git("commit", "-qm", "Add")
	r.write("app.py", "changed\n")
	r.write("untracked.py", "brand new\n")
	r.write(".env", "SECRET_ONE\n")
	r.write("tracked.pem", "SECRET_TWO\n")
	r.git("add", "tracked.pem")
	r.write("bin.dat", "a\x00b")
	if err := os.Symlink("/etc/hosts", r.dir+"/link"); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := Diff(r.dir, &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{"+committed", "+changed", "+brand new", "untracked.py", "tracked.pem", ".env", "bin.dat", "link"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	for _, not := range []string{"SECRET_ONE", "SECRET_TWO", "localhost"} {
		if strings.Contains(got, not) {
			t.Errorf("shows %q", not)
		}
	}
}

func TestSecret(t *testing.T) {
	for _, p := range []string{".env", "a/.env.local", "k.PEM", "x.key", "c.p12", "id_rsa", ".ssh/id_ed25519", "credentials.json", ".netrc"} {
		if !Secret(p) {
			t.Errorf("%s: not secret", p)
		}
	}
	for _, p := range []string{".env.example", ".env.sample", "env.go", "key.py", "id_rsa.pub", "monkey"} {
		if Secret(p) {
			t.Errorf("%s: secret", p)
		}
	}
}

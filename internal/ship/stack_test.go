package ship

import (
	"slices"
	"strings"
	"testing"
)

// onPR is a repository on branch first, which has one pushed commit and an open
// PR, with a further uncommitted change.
func onPR(t *testing.T) *repo {
	r := newRepo(t)
	r.git("switch", "-qc", "first")
	r.write("app.py", "two\n")
	r.git("commit", "-qam", "First task")
	r.git("push", "-q", "-u", "origin", "first")
	r.flag("pr-first.json", `[{"url":"https://example.invalid/o/r/pull/1","body":"first"}]`)
	r.write("new.py", "new\n")
	return r
}

func stateOf(r *repo) *State {
	r.t.Helper()
	s, err := Status(r.dir)
	if err != nil {
		r.t.Fatal(err)
	}
	return s
}

func TestBranchOnTopOfAnOpenPR(t *testing.T) {
	r := onPR(t)
	if err := Branch(r.dir, "second", false); err != nil {
		t.Fatal(err)
	}
	s := stateOf(r)
	if s.Target != "first" || s.Base != "origin/first" || len(s.Commits) != 0 || s.PR != nil {
		t.Errorf("target %q, base %q, commits %v, pr %v", s.Target, s.Base, s.Commits, s.PR)
	}

	before := r.git("rev-parse", "origin/first")
	if out, err := shipIt(r, Options{Files: []string{"new.py"}}); err != nil {
		t.Fatal(err, out)
	}
	if !strings.Contains(r.read("calls"), "--head second --base first") || r.read("verbs") != "create\n" {
		t.Errorf("calls %q", r.read("calls"))
	}
	if r.git("rev-parse", "origin/first") != before || r.git("rev-parse", "first") != before {
		t.Error("the first branch moved")
	}
	if got := committed(r); !slices.Equal(got, []string{"new.py"}) {
		t.Errorf("committed %v", got)
	}
}

func TestBranchFromTheDefaultBranch(t *testing.T) {
	r := onPR(t)
	if err := Branch(r.dir, "other", true); err != nil {
		t.Fatal(err)
	}
	s := stateOf(r)
	if s.Target != "main" || s.Base != "origin/main" || len(s.Commits) != 0 {
		t.Errorf("target %q, base %q, commits %v", s.Target, s.Base, s.Commits)
	}
	if r.git("rev-parse", "HEAD") != r.git("rev-parse", "origin/main") {
		t.Error("not started from the default branch")
	}
	if len(s.Files) != 1 || s.Files[0].Path != "new.py" {
		t.Errorf("uncommitted changes %v", s.Files)
	}
	if up := r.git("for-each-ref", "--format=%(upstream)", "refs/heads/other"); up != "" {
		t.Errorf("tracks %s", up)
	}
}

func TestBranchFromTheDefaultBranchKeepsConflictingChanges(t *testing.T) {
	r := onPR(t)
	r.write("app.py", "three\n")
	if err := Branch(r.dir, "other", true); err == nil {
		t.Fatal("switched over a conflicting change")
	}
	if got := r.git("branch", "--show-current"); got != "first" {
		t.Errorf("on %s", got)
	}
	if r.git("branch", "--list", "other") != "" {
		t.Error("the branch was left behind")
	}
}

func TestBranchWithoutAnOpenPRGoesIntoTheDefaultBranch(t *testing.T) {
	r := onTask(t)
	r.git("commit", "-qam", "Task")
	if err := Branch(r.dir, "next", false); err != nil {
		t.Fatal(err)
	}
	if s := stateOf(r); s.Target != "main" || len(s.Commits) != 1 {
		t.Errorf("target %q, commits %v", s.Target, s.Commits)
	}
}

func TestAClosedParentPRIsNoLongerTheTarget(t *testing.T) {
	r := onPR(t)
	if err := Branch(r.dir, "second", false); err != nil {
		t.Fatal(err)
	}
	r.flag("pr-first.json", `[]`)
	if s := stateOf(r); s.Target != "main" || s.Base != "origin/main" || len(s.Commits) != 1 {
		t.Errorf("target %q, base %q, commits %v", s.Target, s.Base, s.Commits)
	}
}

package ship

import (
	"bytes"
	"strings"
	"testing"
)

func sizeOf(t *testing.T, r *repo, files ...string) string {
	t.Helper()
	var out bytes.Buffer
	if err := Size(r.dir, files, &out); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func lines(n int) string { return strings.Repeat("x\n", n) }

func TestSizeCountsCommittedAndPickedLines(t *testing.T) {
	r := newRepo(t)
	r.git("switch", "-qc", "task")
	r.write("committed.py", lines(200))
	r.git("add", ".")
	r.git("commit", "-qm", "More")
	r.write("new.py", lines(200))
	r.write("not-picked.py", lines(900))

	if got := sizeOf(t, r, "new.py"); got != "size: 400 changed lines, fine\n" {
		t.Errorf("at the limit: %q", got)
	}
	r.write("app.py", "two\n") // one line removed, one added
	if got := sizeOf(t, r, "new.py", "app.py"); !strings.HasPrefix(got, "warning: big PR: 402 changed lines") {
		t.Errorf("over the limit: %q", got)
	}
}

func TestSizeLeavesOutTestsAndLockFiles(t *testing.T) {
	r := newRepo(t)
	r.git("switch", "-qc", "task")
	files := []string{"a_test.go", "test_a.py", "a.test.ts", "a.spec.js", "tests/a.py", "test/a.sh", "src/__tests__/a.js",
		"go.sum", "package-lock.json", "pnpm-lock.yaml", "Cargo.lock"}
	for _, f := range files {
		r.write(f, lines(500))
	}
	r.write("latest.py", lines(3)) // only looks like a test name
	if got := sizeOf(t, r, append(files, "latest.py")...); got != "size: 3 changed lines, fine\n" {
		t.Errorf("got %q", got)
	}
}

func TestSizeWarnsAboutTwoTasks(t *testing.T) {
	r := onTask(t)
	note := func(id, intent string) string {
		return `{"id":"` + id + `","intent":"` + intent + `","type":"change","text":"c","why":"w","risk":"low","evidence":null,"decidedBy":"agent","anchor":null,"status":"unconfirmed","answer":null,"previous":null}`
	}
	save := func(notes ...string) {
		r.write(".prnotes/task.json", `{"version":1,"branch":"task","intents":[{"id":"i1","text":"Add retries"},{"id":"i2","text":"Rename the config"}],"notes":[`+strings.Join(notes, ",")+`]}`)
	}

	save(note("n1", "i1"))
	if got := sizeOf(t, r, "app.py"); strings.Contains(got, "warning") {
		t.Errorf("an intent with no note counted: %q", got)
	}
	save(note("n1", "i1"), note("n2", "i2"))
	want := "warning: big PR: 2 changed lines, 2 tasks. Consider a PR for each:\n- Add retries\n- Rename the config\n"
	if got := sizeOf(t, r, "app.py"); got != want {
		t.Errorf("got %q", got)
	}
}

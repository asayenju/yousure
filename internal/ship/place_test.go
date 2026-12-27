package ship

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestFit(t *testing.T) {
	ranges := [][2]int{{5, 12}, {30, 40}}
	for _, c := range []struct {
		start, end, from, to int
		ok                   bool
	}{
		{6, 8, 6, 8, true},
		{1, 6, 5, 6, true},
		{10, 35, 10, 12, true},
		{20, 25, 0, 0, false},
	} {
		from, to, ok := fit(c.start, c.end, ranges)
		if from != c.from || to != c.to || ok != c.ok {
			t.Errorf("%d-%d: %d, %d, %v", c.start, c.end, from, to, ok)
		}
	}
}

func TestHunks(t *testing.T) {
	var lines []string
	for i := 1; i <= 20; i++ {
		lines = append(lines, "line "+strconv.Itoa(i))
	}
	all := strings.Join(lines, "\n") + "\n"
	edited := strings.Replace(all, "line 10\n", "ten\n", 1)

	r := newRepo(t)
	r.write("long.py", all)
	r.write("old.py", all)
	r.write("gone.py", "bye\n")
	r.git("add", ".")
	r.git("commit", "-qm", "More")
	r.git("push", "-q", "origin", "main")
	r.git("config", "diff.noprefix", "true")
	r.git("switch", "-qc", "task")

	r.write("long.py", edited)
	r.git("mv", "old.py", "renamed.py")
	r.write("renamed.py", edited)
	r.write("dir with space/[id].py", "a\nb\n")
	r.git("rm", "-q", "gone.py")
	r.git("add", ".")
	r.git("commit", "-qm", "Change")

	got, err := hunks(stateOf(r))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][][2]int{
		"long.py":                {{7, 13}},
		"renamed.py":             {{7, 13}},
		"dir with space/[id].py": {{1, 2}},
	}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("got %v", got)
	}
}

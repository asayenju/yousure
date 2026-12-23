package notes

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func put(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func commit(t *testing.T, dir string) {
	t.Helper()
	git(t, dir, "add", "-A")
	git(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false",
		"commit", "-q", "--allow-empty", "-m", "x")
}

// lines returns the lines "line 1" to "line n".
func lines(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	return b.String()
}

// feature returns a repository on a branch off main, which holds files.
func feature(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := repo(t, "main")
	for name, content := range files {
		put(t, dir, name, content)
	}
	commit(t, dir)
	git(t, dir, "checkout", "-q", "-b", "work")
	return dir
}

// note saves one low risk note anchored to lines of file.
func note(t *testing.T, dir, file string, start, end int, snippet string) {
	t.Helper()
	f, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	f.Intents = []Intent{{ID: "i1", Text: "t"}}
	n := Note{ID: fmt.Sprintf("n%d", len(f.Notes)+1), Intent: "i1", Type: "change", Text: "t", Why: "w",
		Risk: "low", DecidedBy: "agent", Status: "unconfirmed"}
	if file != "" {
		n.Anchor = &Anchor{File: file, Start: start, End: end, Snippet: snippet}
	}
	f.Notes = append(f.Notes, n)
	data, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := Save(dir, data, nil); err != nil {
		t.Fatal(err)
	}
}

// gaps returns the gaps as "file:start-end".
func gaps(t *testing.T, dir, base string) []string {
	t.Helper()
	found, _, err := Gaps(dir, base)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, g := range found {
		if g.Why != NoReason {
			t.Errorf("why = %q", g.Why)
		}
		out = append(out, fmt.Sprintf("%s:%d-%d", g.File, g.Start, g.End))
	}
	return out
}

func expect(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("gaps = %v, want %v", got, want)
	}
}

func TestGapsChangedLines(t *testing.T) {
	dir := feature(t, map[string]string{"a.txt": lines(10)})
	put(t, dir, "a.txt", strings.Replace(lines(10), "line 3\n", "three\nand more\n", 1))
	commit(t, dir) // committed and uncommitted changes both count
	put(t, dir, "a.txt", strings.Replace(lines(10), "line 3\n", "three\nand more\n", 1)+"tail\n")

	expect(t, gaps(t, dir, ""), "a.txt:3-4", "a.txt:12-12")

	note(t, dir, "a.txt", 4, 4, "and more")
	expect(t, gaps(t, dir, ""), "a.txt:3-3", "a.txt:12-12")
}

func TestGapsAnchorThatDoesNotMatchCoversNothing(t *testing.T) {
	dir := feature(t, map[string]string{"a.txt": lines(3)})
	put(t, dir, "a.txt", lines(3)+"new\n")
	note(t, dir, "a.txt", 1, 4, "not in the file")
	note(t, dir, "", 0, 0, "")
	note(t, dir, "a.txt", 90, 99, "new")

	expect(t, gaps(t, dir, ""), "a.txt:4-4")
}

func TestGapsDeletedLines(t *testing.T) {
	dir := feature(t, map[string]string{"a.txt": lines(10)})
	put(t, dir, "a.txt", strings.Replace(lines(10), "line 5\n", "", 1))

	expect(t, gaps(t, dir, ""), "a.txt:4-4")

	note(t, dir, "a.txt", 5, 5, "line 6") // the line after the deletion
	expect(t, gaps(t, dir, ""))
}

func TestGapsNewDeletedRenamedAndBinaryFiles(t *testing.T) {
	dir := feature(t, map[string]string{"old.txt": lines(3), "gone.txt": lines(2), "run.sh": lines(1)})
	git(t, dir, "mv", "old.txt", "moved.txt")
	if err := os.Remove(filepath.Join(dir, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, "run.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	put(t, dir, "new file é [1].txt", "one\ntwo\n")
	put(t, dir, "image.bin", "a\x00b")
	put(t, dir, "empty.txt", "")
	put(t, dir, "staged.bin", "\x00\x01")
	git(t, dir, "add", "staged.bin")

	expect(t, gaps(t, dir, ""), "gone.txt:0-0", "image.bin:0-0", "new file é [1].txt:1-2", "staged.bin:0-0")
}

func TestGapsSkipsBlankLinesAndNotesAndIgnoredFiles(t *testing.T) {
	dir := feature(t, map[string]string{"a.txt": lines(2), ".gitignore": "*.log\n"})
	put(t, dir, "a.txt", lines(2)+"\n\n")
	put(t, dir, "debug.log", "noise\n")
	note(t, dir, "", 0, 0, "")

	expect(t, gaps(t, dir, ""))
}

func TestGapsBase(t *testing.T) {
	dir := feature(t, map[string]string{"a.txt": lines(1)})
	put(t, dir, "parent.txt", "p\n")
	commit(t, dir)
	git(t, dir, "checkout", "-q", "-b", "child")
	put(t, dir, "child.txt", "c\n")

	expect(t, gaps(t, dir, ""), "child.txt:1-1", "parent.txt:1-1")
	expect(t, gaps(t, dir, "work"), "child.txt:1-1")

	if _, _, err := Gaps(dir, "nope"); err == nil {
		t.Error("an unknown base was accepted")
	}
}

func TestGapsWithoutADefaultBranch(t *testing.T) {
	dir := repo(t, "work")
	put(t, dir, "a.txt", "one\n")

	// No commits yet: everything is new.
	expect(t, gaps(t, dir, ""), "a.txt:1-1")

	commit(t, dir)
	put(t, dir, "b.txt", "two\n")
	found, warnings, err := Gaps(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].File != "b.txt" || len(warnings) != 1 {
		t.Errorf("gaps %v, warnings %q", found, warnings)
	}
}

func TestGapsFromASubdirectory(t *testing.T) {
	dir := feature(t, map[string]string{"sub/a.txt": lines(1)})
	put(t, dir, "sub/a.txt", "changed\n")
	put(t, dir, "top.txt", "new\n")

	expect(t, gaps(t, filepath.Join(dir, "sub"), ""), "sub/a.txt:1-1", "top.txt:1-1")
}

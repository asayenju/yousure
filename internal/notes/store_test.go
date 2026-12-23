package notes

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// repo makes an empty repository with branch checked out.
func repo(t *testing.T, branch string) string {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	git(t, dir, "symbolic-ref", "HEAD", "refs/heads/"+branch)
	return dir
}

// example is the doc example, rewritten to belong to branch.
func example(t *testing.T, branch string) []byte {
	t.Helper()
	return bytes.Replace(docExample(t), []byte(`"retry-sync"`), []byte(`"`+branch+`"`), 1)
}

func TestSaveThenLoad(t *testing.T) {
	for _, branch := range []string{"retry-sync", "feature/x"} {
		t.Run(branch, func(t *testing.T) {
			dir := repo(t, branch)
			path, _, err := Save(dir, example(t, branch), saidAll{})
			if err != nil {
				t.Fatal(err)
			}
			want := filepath.Join(".prnotes", filepath.FromSlash(branch)+".json")
			if !strings.HasSuffix(path, want) {
				t.Errorf("path = %q, want it to end in %q", path, want)
			}
			f, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}
			if f.Branch != branch || len(f.Notes) != 3 {
				t.Errorf("loaded branch %q with %d notes", f.Branch, len(f.Notes))
			}
		})
	}
}

func TestLoadWithoutAFileIsEmpty(t *testing.T) {
	f, err := Load(repo(t, "new"))
	if err != nil {
		t.Fatal(err)
	}
	if f.Version != 1 || f.Branch != "new" || f.Intents == nil || f.Notes == nil || len(f.Notes) != 0 {
		t.Errorf("got %+v", f)
	}
}

func TestSaveFromASubdirectoryWritesAtTheRoot(t *testing.T) {
	dir := repo(t, "main")
	sub := filepath.Join(dir, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Save(sub, example(t, "main"), saidAll{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".prnotes", "main.json")); err != nil {
		t.Error(err)
	}
}

func TestSaveKeepsNotesOutOfGit(t *testing.T) {
	dir := repo(t, "main")
	exclude := filepath.Join(dir, ".git", "info", "exclude")
	// No trailing newline: the new line must not be glued to this one.
	if err := os.WriteFile(exclude, []byte("*.log"), 0o644); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, _, err := Save(dir, example(t, "main"), saidAll{}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(exclude)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "*.log\n.prnotes/\n" {
		t.Errorf("exclude = %q", got)
	}
	if status := git(t, dir, "status", "--porcelain"); status != "" {
		t.Errorf("git status = %q, want clean", status)
	}
}

// A draft written for a save that is rejected holds session quotes, so git must
// already ignore the folder.
func TestRejectedSaveKeepsTheDraftOutOfGit(t *testing.T) {
	dir := repo(t, "main")
	if err := os.MkdirAll(filepath.Join(dir, ".prnotes"), 0o755); err != nil {
		t.Fatal(err)
	}
	draft := []byte(`{"version": 2}`)
	if err := os.WriteFile(filepath.Join(dir, ".prnotes", ".draft.json"), draft, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Save(dir, draft, saidAll{}); err == nil {
		t.Fatal("Save succeeded")
	}
	if status := git(t, dir, "status", "--porcelain"); status != "" {
		t.Errorf("git status = %q, want clean", status)
	}
}

func TestSaveRejectsAndKeepsTheOldFile(t *testing.T) {
	tests := map[string]struct {
		branch string // branch written in the rejected data
		old    string // text in the doc example
		new    string // what replaces it
		want   string // must appear in the error
	}{
		"invalid notes":  {branch: "main", old: `"high"`, new: `"huge"`, want: "risk"},
		"another branch": {branch: "other", want: "other"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			dir := repo(t, "main")
			path, _, err := Save(dir, example(t, "main"), saidAll{})
			if err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			data := bytes.Replace(example(t, tt.branch), []byte(tt.old), []byte(tt.new), 1)
			if _, _, err := Save(dir, data, saidAll{}); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want one mentioning %q", err, tt.want)
			}
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, after) {
				t.Error("the old file changed")
			}
		})
	}
}

func TestLoadAndSaveNeedABranch(t *testing.T) {
	detached := repo(t, "main")
	git(t, detached, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false",
		"commit", "-q", "--allow-empty", "-m", "x")
	git(t, detached, "checkout", "-q", "--detach")

	for name, dir := range map[string]string{"detached HEAD": detached, "not a repository": t.TempDir()} {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(dir); err == nil {
				t.Error("Load succeeded")
			}
			if _, _, err := Save(dir, example(t, "main"), saidAll{}); err == nil {
				t.Error("Save succeeded")
			}
		})
	}
}

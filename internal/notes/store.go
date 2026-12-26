package notes

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	gitcmd "github.com/asayenju/yousure/internal/git"
)

// folder holds the notes, at the root of the repository.
const folder = ".prnotes"

// Load returns the notes of the current branch in the repository at dir. A
// branch with no notes yet gets an empty File.
func Load(dir string) (*File, error) {
	root, branch, err := locate(dir)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(notesPath(root, branch))
	if errors.Is(err, fs.ErrNotExist) {
		return &File{Version: 1, Branch: branch, Intents: []Intent{}, Notes: []Note{}}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("notes: %w", err)
	}
	f, err := Parse(data)
	if err != nil {
		return nil, err
	}
	// What no longer holds is written back, so that a later save is compared
	// with the reset notes and keeps an answer given again.
	if refresh(root, f) {
		if err := writeNotes(notesPath(root, branch), f); err != nil {
			return nil, err
		}
	}
	return f, nil
}

func writeNotes(path string, f *File) error {
	out, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return fmt.Errorf("notes: %w", err)
	}
	if err := write(path, append(out, '\n')); err != nil {
		return fmt.Errorf("notes: %w", err)
	}
	return nil
}

// Save checks data and writes it as the notes of the current branch. It returns
// the path written. Quotes are checked against said; see verify.
func Save(dir string, data []byte, said Said) (path string, warnings []string, err error) {
	root, branch, err := locate(dir)
	if err != nil {
		return "", nil, err
	}
	// Exclude before any check, so neither the notes nor a rejected draft in
	// their folder is ever visible to git.
	if err := exclude(root); err != nil {
		return "", nil, err
	}
	f, err := Parse(data)
	if err != nil {
		return "", nil, err
	}
	if f.Branch != branch {
		return "", nil, fmt.Errorf("notes: the file is for branch %q, but %q is checked out", f.Branch, branch)
	}
	path = notesPath(root, branch)
	old := previousFile(path)
	if ids := lowered(root, f, old); len(ids) > 0 {
		return "", nil, fmt.Errorf("notes: the risk on %s was lowered but what it is about has not changed: keep the saved level",
			strings.Join(ids, ", "))
	}
	warnings, err = verify(f, old, said)
	if err != nil {
		return "", nil, fmt.Errorf("notes: %w", err)
	}
	stamp(root, f, old)
	if err := writeNotes(path, f); err != nil {
		return "", nil, err
	}
	return path, warnings, nil
}

func notesPath(root, branch string) string {
	return filepath.Join(root, folder, filepath.FromSlash(branch)+".json")
}

// locate finds the repository root and the checked-out branch.
func locate(dir string) (root, branch string, err error) {
	root, branch, err = gitcmd.Locate(dir)
	if err != nil {
		err = fmt.Errorf("notes: %w", err)
	}
	return root, branch, err
}

// exclude adds the notes folder to the repository's own ignore list, which
// leaves the user's .gitignore alone.
func exclude(root string) error {
	path, err := gitOutput(root, "rev-parse", "--git-path", "info/exclude")
	if err != nil {
		return fmt.Errorf("notes: %w", err)
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("notes: %w", err)
	}
	line := folder + "/"
	if slices.Contains(strings.Split(string(old), "\n"), line) {
		return nil
	}
	if len(old) > 0 && !bytes.HasSuffix(old, []byte("\n")) {
		old = append(old, '\n')
	}
	if err := write(path, append(old, line+"\n"...)); err != nil {
		return fmt.Errorf("notes: %w", err)
	}
	return nil
}

// write replaces path in one step, so a failed write cannot leave half a file.
func write(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // does nothing after the rename
	_, err = tmp.Write(data)
	if err := errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func gitOutput(dir string, args ...string) (string, error) { return gitcmd.Output(dir, args...) }

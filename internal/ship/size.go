package ship

import (
	"fmt"
	"io"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/asayenju/yousure/internal/git"
	"github.com/asayenju/yousure/internal/notes"
)

// maxLines is the most changed lines a PR has without a warning.
const maxLines = 400

// Size writes a warning if the PR that shipping files would make is big: many
// changed lines, or more than one task. It never stops anything.
func Size(dir string, files []string, w io.Writer) error {
	s, err := Status(dir)
	if err != nil {
		return err
	}
	lines, err := changedLines(s, files)
	if err != nil {
		return err
	}
	tasks, err := tasks(s.Root)
	if err != nil {
		return err
	}
	switch {
	case len(tasks) > 1:
		fmt.Fprintf(w, "warning: big PR: %d changed lines, %d tasks. Consider a PR for each:\n", lines, len(tasks))
		for _, t := range tasks {
			fmt.Fprintln(w, "-", t)
		}
	case lines > maxLines:
		fmt.Fprintf(w, "warning: big PR: %d changed lines, over %d, not counting tests and lock files\n", lines, maxLines)
	default:
		fmt.Fprintf(w, "size: %d changed lines, fine\n", lines)
	}
	return nil
}

// tasks returns the text of each intent that has a note.
func tasks(root string) ([]string, error) {
	f, err := notes.Load(root)
	if err != nil {
		return nil, err
	}
	var tasks []string
	for _, in := range f.Intents {
		if slices.ContainsFunc(f.Notes, func(n notes.Note) bool { return n.Intent == in.ID }) {
			tasks = append(tasks, in.Text)
		}
	}
	return tasks, nil
}

// generated reports whether a file's lines are left out of the size.
func generated(file string) bool {
	name := path.Base(file)
	stem := strings.TrimSuffix(name, path.Ext(name))
	for _, dir := range strings.Split(path.Dir(file), "/") {
		if dir == "test" || dir == "tests" || dir == "__tests__" {
			return true
		}
	}
	return strings.HasPrefix(name, "test_") || strings.HasSuffix(stem, "_test") ||
		strings.HasSuffix(stem, ".test") || strings.HasSuffix(stem, ".spec") ||
		strings.HasSuffix(name, ".lock") ||
		slices.Contains([]string{"go.sum", "package-lock.json", "npm-shrinkwrap.json", "pnpm-lock.yaml"}, name)
}

// changedLines counts the lines added and removed since the default branch, in
// the named files and in those the branch's commits changed.
func changedLines(s *State, files []string) (int, error) {
	from, err := forkPoint(s)
	if err != nil {
		return 0, err
	}
	count := map[string]bool{}
	for _, f := range files {
		count[path.Clean(filepath.ToSlash(f))] = true
	}
	if s.hasHead() {
		out, err := git.Output(s.Root, "diff", "--name-only", "--no-renames", "-z", from, "HEAD", "--")
		if err != nil {
			return 0, err
		}
		for _, f := range strings.Split(strings.TrimSuffix(out, "\x00"), "\x00") {
			count[f] = true
		}
	}

	// From the fork point to the files as they are now.
	out, err := git.Output(s.Root, "diff", "--numstat", "--no-renames", "--no-ext-diff", "--no-textconv", "-z", from, "--")
	if err != nil {
		return 0, err
	}
	total := 0
	for _, entry := range strings.Split(strings.TrimSuffix(out, "\x00"), "\x00") {
		added, rest, ok := strings.Cut(entry, "\t")
		removed, file, ok2 := strings.Cut(rest, "\t")
		if !ok || !ok2 || !count[file] || generated(file) {
			continue
		}
		// A binary file shows "-", which counts as no lines.
		a, _ := strconv.Atoi(added)
		r, _ := strconv.Atoi(removed)
		total += a + r
	}
	for _, c := range s.Files {
		if c.Status != "??" || !count[c.Path] || generated(c.Path) {
			continue
		}
		if data, ok := text(filepath.Join(s.Root, c.Path)); ok && data != "" {
			total += strings.Count(strings.TrimSuffix(data, "\n"), "\n") + 1
		}
	}
	return total, nil
}

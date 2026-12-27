package ship

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/asayenju/yousure/internal/git"
)

// Secret reports whether a file name says it holds a secret. Only the name is
// looked at, not the content.
func Secret(file string) bool {
	name := strings.ToLower(path.Base(filepath.ToSlash(file)))
	switch {
	case name == ".env.example" || name == ".env.sample" || name == ".env.template":
		return false
	case strings.HasPrefix(name, ".env"):
		return true
	case slices.Contains([]string{"id_rsa", "id_dsa", "id_ecdsa", "id_ed25519", "credentials.json", ".netrc"}, name):
		return true
	}
	return slices.Contains([]string{".pem", ".key", ".p12", ".pfx"}, path.Ext(name))
}

// isNotes reports whether file is in the notes folder.
func isNotes(file string) bool { return file == ".prnotes" || strings.HasPrefix(file, ".prnotes/") }

// parentKey is the git setting naming the branch that branch was made on top of.
func parentKey(branch string) string { return "branch." + branch + ".yousureBase" }

// Branch creates a branch and switches to it. It never switches to one that
// exists. It starts at HEAD, and if the branch it leaves has an open PR, the new
// branch's PR goes into that one. With fromDefault it starts at the default
// branch instead, taking the uncommitted changes along.
func Branch(dir, name string, fromDefault bool) error {
	if strings.HasPrefix(name, "-") {
		return fmt.Errorf("%q is not a branch name", name)
	}
	if _, err := git.Output(dir, "check-ref-format", "refs/heads/"+name); err != nil {
		return fmt.Errorf("%q is not a branch name", name)
	}
	s, err := inspect(dir)
	if err != nil {
		return err
	}
	args := []string{"switch", "-c", name}
	if fromDefault {
		if s.defaultRef == "" {
			return errors.New("no default branch found")
		}
		args = append(args, "--no-track", s.defaultRef)
	}
	if _, err := git.Output(s.Root, args...); err != nil {
		return err
	}
	if !fromDefault && !s.OnDefault && s.PR != nil {
		if _, err := git.Output(s.Root, "config", parentKey(name), s.Branch); err != nil {
			return err
		}
	}
	return nil
}

// forkPoint returns where HEAD left base, or the empty tree when there is no
// commit yet.
func forkPoint(s *State) (string, error) {
	if !s.hasHead() {
		return git.Output(s.Root, "hash-object", "-t", "tree", os.DevNull)
	}
	if s.Base == "" {
		return "", errors.New("no default branch found")
	}
	return git.Output(s.Root, "merge-base", "HEAD", s.Base)
}

// Diff writes what changed since the default branch, committed or not, including
// new files. Secret files are named but not shown.
func Diff(dir string, w io.Writer) error {
	s, err := inspect(dir)
	if err != nil {
		return err
	}
	from, err := forkPoint(s)
	if err != nil {
		return err
	}

	// -z pairs are a status letter and one path, two paths for a rename.
	out, err := git.Output(s.Root, "diff", "--name-status", "-z", "-M", from, "--")
	if err != nil {
		return err
	}
	// A path also matches what is under it, when a directory replaced a file, so
	// the secret files are excluded by name as well.
	var show, hide []string
	fields := strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
	for i := 0; i+1 < len(fields); {
		n := 1
		if strings.HasPrefix(fields[i], "R") || strings.HasPrefix(fields[i], "C") {
			n = 2
		}
		paths := fields[i+1 : i+1+n]
		i += 1 + n
		switch {
		case slices.ContainsFunc(paths, Secret):
			fmt.Fprintf(w, "secret file changed, not shown: %s\n", paths[len(paths)-1])
			for _, p := range paths {
				hide = append(hide, ":(exclude,literal)"+p)
			}
		case !slices.ContainsFunc(paths, isNotes):
			show = append(show, literal(paths)...)
		}
	}
	if len(show) > 0 {
		args := []string{"diff", "-M", "--no-color", "--no-ext-diff", "--no-textconv", from, "--"}
		text, err := git.Output(s.Root, append(append(args, show...), hide...)...)
		if err != nil {
			return err
		}
		fmt.Fprintln(w, text)
	}

	others, err := git.Output(s.Root, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return err
	}
	for _, file := range strings.Split(others, "\x00") {
		switch {
		case file == "" || isNotes(file):
		case Secret(file):
			fmt.Fprintf(w, "new secret file, not shown: %s\n", file)
		default:
			if data, ok := text(filepath.Join(s.Root, file)); ok {
				fmt.Fprintf(w, "new file: %s\n", file)
				for _, line := range strings.Split(strings.TrimSuffix(data, "\n"), "\n") {
					fmt.Fprintln(w, "+"+line)
				}
			} else {
				fmt.Fprintf(w, "new file, not text: %s\n", file)
			}
		}
	}
	return nil
}

// text reads a regular text file. A link is not followed, since it can point
// outside the repository.
func text(file string) (string, bool) {
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	data, err := os.ReadFile(file)
	if err != nil || bytes.IndexByte(data, 0) >= 0 {
		return "", false
	}
	return string(data), true
}

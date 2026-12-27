package ship

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/asayenju/yousure/internal/git"
	"github.com/asayenju/yousure/internal/notes"
)

const (
	startMarker = "<!-- yousure:start -->"
	endMarker   = "<!-- yousure:end -->"
	// Room for a longer format the author asks for; the skill aims far lower.
	bodyLines = 100
)

// Options is what to publish.
type Options struct {
	Title    string // the commit message and the title of a new PR
	BodyFile string // the yousure part of the PR body
	Trailer  string // a last paragraph for the commit message, may be empty
	// CommentsFile holds the comments to put on lines of the PR, may be empty.
	CommentsFile string
	// Files are the only files committed, named from the repository root.
	Files []string
	// IncludeDefaultCommits allows pushing commits that are on the local default
	// branch but not on the remote.
	IncludeDefaultCommits bool
}

// Ship commits the files, pushes the branch and opens or updates its PR. Every
// check runs before anything changes. Running it again after a failure finishes
// what is left.
func Ship(dir string, o Options, w io.Writer) error {
	s, err := Status(dir)
	if err != nil {
		return err
	}
	if err := checkRepository(s); err != nil {
		return err
	}
	if !oneLine(o.Title) {
		return errors.New("the title must be one non-empty line")
	}
	if o.Trailer != "" && !oneLine(o.Trailer) {
		return errors.New("the trailer must be one line")
	}
	section, err := readBody(s.Root, o)
	if err != nil {
		return err
	}
	var comments []comment
	if o.CommentsFile != "" {
		if comments, err = readComments(s.Root, o.CommentsFile); err != nil {
			return err
		}
	}
	add, commit, err := plan(s, o.Files)
	if err != nil {
		return err
	}
	if len(commit) == 0 && len(s.Commits) == 0 {
		return errors.New("nothing to commit, and no commit for a PR")
	}
	if err := checkPushed(s, o); err != nil {
		return err
	}

	if len(commit) > 0 {
		if err := makeCommit(s, o, add, commit); err != nil {
			return err
		}
		fmt.Fprintln(w, "committed", strings.Join(commit, ", "))
	}

	if s.Remote == "" {
		fmt.Fprintln(w, "there is no remote: left to do, push the branch and open the PR")
		return nil
	}
	// The full refspec keeps push.default and an upstream such as main out of it,
	// and the flags keep settings from publishing tags or submodules.
	ref := "refs/heads/" + s.Branch
	if err := run(s.Root, "push", "--no-follow-tags", "--recurse-submodules=no", "-u", s.Remote, ref+":"+ref); err != nil {
		return fmt.Errorf("committed, but the push failed: %w", err)
	}
	fmt.Fprintln(w, "pushed", s.Branch, "to", s.Remote)

	if s.GH != "ok" {
		fmt.Fprintf(w, "gh: %s: left to do, open the PR\n", s.GH)
		return nil
	}
	url, err := openOrUpdate(s, o.Title, section)
	if err != nil {
		return fmt.Errorf("pushed, but the PR failed: %w", err)
	}
	fmt.Fprintln(w, "PR:", url)
	if err := postComments(s, url, comments, w); err != nil {
		return fmt.Errorf("the PR is open, but the comments failed: %w", err)
	}
	return nil
}

func oneLine(s string) bool {
	return strings.TrimSpace(s) != "" && !strings.ContainsAny(s, "\r\n")
}

// run runs git, keeping what hooks print for the error.
func run(root string, args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	// A hook may leave a process running that holds the output open.
	cmd.WaitDelay = 2 * time.Second
	out, err := cmd.CombinedOutput()
	if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		return fmt.Errorf("%w\n%s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// literal marks each path so that git does not read it as a pattern. The global
// --literal-pathspecs would do the same, but hooks would inherit it.
func literal(paths []string) []string {
	out := make([]string, len(paths))
	for i, p := range paths {
		out[i] = ":(literal)" + p
	}
	return out
}

// makeCommit commits the files, and takes the commit back if a hook put anything
// else into it.
func makeCommit(s *State, o Options, add, commit []string) error {
	before, err := git.Output(s.Root, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	// Only new files need adding: commit takes the others itself, and leaves what
	// was staged alone if it fails.
	if len(add) > 0 {
		if err := run(s.Root, append([]string{"add", "--"}, literal(add)...)...); err != nil {
			return fmt.Errorf("could not stage the files: %w", err)
		}
	}
	args := []string{"commit", "-q", "-m", o.Title}
	if o.Trailer != "" {
		args = append(args, "-m", o.Trailer)
	}
	if err := run(s.Root, append(append(args, "--"), literal(commit)...)...); err != nil {
		return fmt.Errorf("the commit failed, nothing was pushed: %w", err)
	}

	out, err := git.Output(s.Root, "diff", "--name-only", "--no-renames", "-z", before, "HEAD", "--")
	if err != nil {
		return err
	}
	var extra []string
	for _, f := range strings.Split(strings.TrimSuffix(out, "\x00"), "\x00") {
		if f != "" && !slices.Contains(commit, f) {
			extra = append(extra, f)
		}
	}
	if len(extra) == 0 {
		return nil
	}
	if err := run(s.Root, "reset", "-q", "--soft", before); err != nil {
		return fmt.Errorf("a hook added %s to the commit, which could not be taken back: %w", strings.Join(extra, ", "), err)
	}
	return fmt.Errorf("a hook added %s to the commit, so it was taken back and nothing was pushed: "+
		"the files are still staged. Name them too if they belong", strings.Join(extra, ", "))
}

func checkRepository(s *State) error {
	if s.Default == "" {
		return errors.New("no default branch found")
	}
	if s.OnDefault {
		return fmt.Errorf("%s is the default branch: make a branch first", s.Branch)
	}
	for _, name := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-merge", "rebase-apply"} {
		p, err := git.Output(s.Root, "rev-parse", "--git-path", name)
		if err != nil {
			return err
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(s.Root, p)
		}
		if _, err := os.Lstat(p); err == nil {
			return fmt.Errorf("a merge, rebase, cherry-pick or revert is in progress (%s)", name)
		}
	}
	for _, c := range s.Files {
		if strings.Contains(c.Status, "U") || c.Status == "AA" || c.Status == "DD" {
			return fmt.Errorf("%s has an unresolved conflict, so a merge is still in progress", c.Path)
		}
	}
	return nil
}

// readBody returns the checked yousure part of the PR body.
func readBody(root string, o Options) (string, error) {
	file := o.BodyFile
	if !filepath.IsAbs(file) {
		file = filepath.Join(root, file)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return "", fmt.Errorf("body: %w", err)
	}
	text := strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n"))
	if !strings.HasPrefix(text, startMarker+"\n") || !strings.HasSuffix(text, "\n"+endMarker) ||
		strings.Count(text, startMarker) != 1 || strings.Count(text, endMarker) != 1 {
		return "", fmt.Errorf("body: it must start with %q, end with %q and hold each once", startMarker, endMarker)
	}
	if n := strings.Count(text, "\n") + 1; n > bodyLines {
		return "", fmt.Errorf("body: %d lines, at most %d", n, bodyLines)
	}

	f, err := notes.Load(root)
	if err != nil {
		return "", err
	}
	if id, found := quotedNote(f, o.Title+" "+o.Trailer+" "+text); found {
		return "", fmt.Errorf("body: the title or body quotes the session (note %s): say it in your own words", id)
	}
	return text + "\n", nil
}

// plan checks the files, and returns those to stage and those to commit.
func plan(s *State, files []string) (add, commit []string, err error) {
	if len(files) == 0 {
		return nil, nil, errors.New("no files named")
	}
	changed := map[string]Change{}
	for _, c := range s.Files {
		changed[c.Path] = c
		if c.From != "" && strings.Contains(c.Status, "R") {
			changed[c.From] = c
		}
	}
	named := map[string]bool{}
	for _, f := range files {
		named[path.Clean(filepath.ToSlash(f))] = true
	}

	for _, f := range files {
		if !filepath.IsLocal(f) {
			return nil, nil, fmt.Errorf("%s is not a path inside the repository", f)
		}
		f = path.Clean(filepath.ToSlash(f))
		info, statErr := os.Lstat(filepath.Join(s.Root, f))
		switch {
		case isNotes(f):
			return nil, nil, fmt.Errorf("%s: .prnotes stays local", f)
		case Secret(f):
			return nil, nil, fmt.Errorf("%s looks like a secret file", f)
		case statErr == nil && info.IsDir():
			return nil, nil, fmt.Errorf("%s is a directory: name each file", f)
		}

		c, dirty := changed[f]
		if !dirty {
			if err := checkClean(s, f, statErr == nil); err != nil {
				return nil, nil, err
			}
			continue
		}
		if c.From != "" && strings.Contains(c.Status, "R") && (!named[c.Path] || !named[c.From]) {
			return nil, nil, fmt.Errorf("%s was renamed to %s: name both", c.From, c.Path)
		}
		if slices.Contains(commit, f) {
			continue
		}
		commit = append(commit, f)
		if c.Status == "??" {
			add = append(add, f)
		}
	}
	return add, commit, nil
}

// checkClean accepts a file without changes only if git knows it, or a commit on
// this branch touched it before it went away.
func checkClean(s *State, f string, onDisk bool) error {
	if onDisk {
		if _, err := git.Output(s.Root, "ls-files", "--error-unmatch", "--", ":(literal)"+f); err != nil {
			return fmt.Errorf("%s is ignored by git, or its name is not spelled as git has it", f)
		}
		return nil
	}
	if s.Base != "" && s.hasHead() {
		out, err := git.Output(s.Root, "log", "--format=%h", s.Base+"..HEAD", "--", ":(literal)"+f)
		if err == nil && out != "" {
			return nil
		}
	}
	return fmt.Errorf("%s: no such file", f)
}

// checkPushed looks at the commits a push would publish besides the new one.
func checkPushed(s *State, o Options) error {
	if s.Remote == "" {
		return nil
	}
	// Without it there is no telling which commits the remote already has.
	if !exists(s.Root, "refs/remotes/"+s.Remote+"/"+s.Default) {
		return fmt.Errorf("%s/%s is not here: run git fetch %s first (the default branch must be on the remote)",
			s.Remote, s.Default, s.Remote)
	}
	if len(s.UnpushedDefault) > 0 && !o.IncludeDefaultCommits {
		return fmt.Errorf("pushing would also publish these unpushed commits of %s:\n%s\n"+
			"if they belong in this PR, add --include-default-commits",
			s.Default, strings.Join(s.UnpushedDefault, "\n"))
	}
	if s.Base == "" || !s.hasHead() {
		return nil
	}
	// Every commit counts, since a file removed later is still in the history.
	// For a merge, combined lists only what neither side already had.
	out, err := git.Output(s.Root, "log", "--format=", "--name-only", "--no-renames", "--diff-merges=combined",
		"--diff-filter=AMT", "-z", s.Base+"..HEAD", "--")
	if err != nil {
		return err
	}
	for _, f := range strings.FieldsFunc(out, func(r rune) bool { return r == 0 || r == '\n' }) {
		if Secret(f) {
			return fmt.Errorf("a commit on this branch holds a secret file, %s", f)
		}
	}
	return nil
}

// replaceSection puts section where the old one is in body, or at the end.
func replaceSection(body, section string) string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	// A marker counts only as a whole line, so that text mentioning one is kept.
	lines := strings.Split(body, "\n")
	start := -1
	for i, line := range lines {
		switch strings.TrimSpace(line) {
		case startMarker:
			start = i
		case endMarker:
			if start >= 0 {
				rest := append([]string{strings.TrimSuffix(section, "\n")}, lines[i+1:]...)
				return strings.Join(append(lines[:start:start], rest...), "\n")
			}
		}
	}
	if body = strings.TrimRight(body, "\n"); body == "" {
		return section
	}
	return body + "\n\n" + section
}

func openOrUpdate(s *State, title, section string) (string, error) {
	url, err := git.Output(s.Root, "remote", "get-url", "--push", s.Remote)
	if err != nil {
		return "", err
	}
	// Read again: the description may have been edited while hooks ran.
	if s.PR, err = openPR(s.Root, url, s.Branch); err != nil {
		return "", err
	}
	body := section
	if s.PR != nil {
		body = replaceSection(s.PR.Body, section)
	}
	file, err := os.CreateTemp("", "yousure-body-*.md")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	_, err = file.WriteString(body)
	if err := errors.Join(err, file.Close()); err != nil {
		return "", err
	}

	if s.PR != nil {
		if _, err := gh(s.Root, "pr", "edit", s.PR.URL, "--body-file", file.Name()); err != nil {
			return "", err
		}
		return s.PR.URL, nil
	}
	return gh(s.Root, "pr", "create", "--repo", url, "--head", s.Branch, "--base", s.Target,
		"--title", title, "--body-file", file.Name())
}

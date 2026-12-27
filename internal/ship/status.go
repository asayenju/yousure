// Package ship does the git and GitHub work behind /yousure:yousure.
package ship

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/asayenju/yousure/internal/git"
)

// State is what the skill needs to know before it commits.
type State struct {
	Root   string `json:"root"`
	Branch string `json:"branch"`
	Remote string `json:"remote"` // empty if there is none
	// Default is the name of the default branch, Target the branch the PR goes
	// into and Base the ref that changes are counted from, such as origin/main.
	// Target differs from Default for a branch made on top of another's open PR.
	// All are empty if no default branch was found.
	Default   string   `json:"default"`
	Target    string   `json:"target"`
	Base      string   `json:"base"`
	OnDefault bool     `json:"onDefault"`
	Files     []Change `json:"files"`   // uncommitted changes
	Commits   []string `json:"commits"` // on this branch, not on Base
	// UnpushedDefault are commits made on the local default branch that the
	// remote does not have, and that a push of this branch would publish.
	UnpushedDefault []string `json:"unpushedDefault"`
	// GH is "ok", or why no PR can be opened: "missing", "signed out",
	// "not github" or "fork". It is empty when there is no remote.
	GH string `json:"gh"`
	PR *PR    `json:"pr"` // the open PR of this branch
	// defaultRef is the ref of the default branch, whatever Target is.
	defaultRef string
}

// Change is one line of git status.
type Change struct {
	Path   string `json:"path"`
	From   string `json:"from,omitempty"` // the old name of a renamed file
	Status string `json:"status"`         // the two letters git status prints
	Secret bool   `json:"secret,omitempty"`
}

// PR is an open pull request.
type PR struct {
	URL  string `json:"url"`
	Body string `json:"body"`
}

// Status describes the repository at dir.
func Status(dir string) (*State, error) {
	s, err := inspect(dir)
	if err != nil {
		return nil, err
	}
	if s.Files, err = changes(s.Root); err != nil {
		return nil, err
	}
	s.Commits = []string{}
	if s.Base != "" && s.hasHead() {
		if s.Commits, err = log(s.Root, s.Base+"..HEAD"); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// inspect finds the branch, the remote, the default branch and what can be done
// on GitHub.
func inspect(dir string) (*State, error) {
	root, branch, err := git.Locate(dir)
	if err != nil {
		return nil, err
	}
	s := &State{Root: root, Branch: branch, Files: []Change{}, Commits: []string{}, UnpushedDefault: []string{}}
	if s.Remote, err = remoteFor(root, branch); err != nil {
		return nil, err
	}
	url := ""
	if s.Remote != "" {
		if url, err = git.Output(root, "remote", "get-url", "--push", s.Remote); err != nil {
			return nil, err
		}
	}
	var named string // the default branch, as GitHub has it
	s.GH, named = ghState(root, url)
	s.Default = defaultBranch(root, s.Remote, named)
	if s.Default == "" {
		return s, nil
	}
	// GitHub's name counts too, in case the remote's HEAD here is out of date.
	// Case is ignored: on macOS, Main and main are the same local branch.
	s.OnDefault = strings.EqualFold(branch, s.Default) || strings.EqualFold(branch, named)
	s.Target, s.Base = s.Default, s.Default
	if s.Remote != "" && exists(root, "refs/remotes/"+s.Remote+"/"+s.Default) {
		s.Base = s.Remote + "/" + s.Default
		if exists(root, "refs/heads/"+s.Default) && s.hasHead() {
			if s.UnpushedDefault, err = unpushed(root, s.Base, s.Default); err != nil {
				return nil, err
			}
		}
	}
	s.defaultRef = s.Base
	if s.GH == "ok" && !s.OnDefault {
		if s.PR, err = openPR(root, url, branch); err != nil {
			return nil, err
		}
		if err := s.stack(url); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// stack makes the branch's parent its target, while the parent's PR is open.
func (s *State) stack(url string) error {
	parent, err := git.Output(s.Root, "config", "--get", parentKey(s.Branch))
	if err != nil || !exists(s.Root, "refs/remotes/"+s.Remote+"/"+parent) {
		return nil // not made on top of another branch, or that one is gone
	}
	pr, err := openPR(s.Root, url, parent)
	if err != nil || pr == nil {
		return err
	}
	s.Target, s.Base = parent, s.Remote+"/"+parent
	return nil
}

func (s *State) hasHead() bool { return exists(s.Root, "HEAD") }

func exists(root, ref string) bool {
	_, err := git.Output(root, "rev-parse", "--verify", "--quiet", ref)
	return err == nil
}

// remoteFor picks the remote to push branch to.
func remoteFor(root, branch string) (string, error) {
	out, err := git.Output(root, "remote")
	if err != nil {
		return "", err
	}
	remotes := strings.Fields(out)
	for _, key := range []string{"branch." + branch + ".pushRemote", "remote.pushDefault", "branch." + branch + ".remote"} {
		if name, err := git.Output(root, "config", "--get", key); err == nil && slices.Contains(remotes, name) {
			return name, nil
		}
	}
	if slices.Contains(remotes, "origin") {
		return "origin", nil
	}
	if len(remotes) == 1 {
		return remotes[0], nil
	}
	return "", nil
}

// defaultBranch finds the default branch: what the remote's HEAD points at, then
// what the remote or GitHub says, then main or master.
func defaultBranch(root, remote, named string) string {
	if remote != "" {
		prefix := "refs/remotes/" + remote + "/"
		if ref, err := git.Output(root, "symbolic-ref", "--quiet", prefix+"HEAD"); err == nil {
			return strings.TrimPrefix(ref, prefix)
		}
		if out, err := git.Quiet(root, "ls-remote", "--symref", remote, "HEAD"); err == nil {
			// The first line reads "ref: refs/heads/main\tHEAD".
			if rest, ok := strings.CutPrefix(out, "ref: refs/heads/"); ok {
				name, _, _ := strings.Cut(rest, "\t")
				return name
			}
		}
	}
	if named != "" {
		return named
	}
	for _, name := range []string{"main", "master"} {
		if exists(root, "refs/heads/"+name) || remote != "" && exists(root, "refs/remotes/"+remote+"/"+name) {
			return name
		}
	}
	return ""
}

// unpushed lists the commits on the local default branch, reachable from HEAD,
// that base does not have.
func unpushed(root, base, def string) ([]string, error) {
	fork, err := git.Output(root, "merge-base", "HEAD", "refs/heads/"+def)
	if err != nil {
		return []string{}, nil // nothing in common
	}
	return log(root, base+".."+fork)
}

// log lists the commits in a range as "hash subject".
func log(root, span string) ([]string, error) {
	out, err := git.Output(root, "log", "--format=%h %s", span, "--")
	if err != nil {
		return nil, err
	}
	if out == "" {
		return []string{}, nil
	}
	return strings.Split(out, "\n"), nil
}

// changes lists the uncommitted files.
func changes(root string) ([]Change, error) {
	out, err := git.Output(root, "status", "--porcelain", "-z", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	files := []Change{}
	fields := strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
	for i := 0; i < len(fields); i++ {
		if len(fields[i]) < 4 {
			continue
		}
		c := Change{Status: fields[i][:2], Path: fields[i][3:]}
		if strings.ContainsAny(c.Status, "RC") && i+1 < len(fields) {
			i++
			c.From = fields[i]
		}
		if isNotes(c.Path) {
			continue
		}
		c.Secret = Secret(c.Path) || c.From != "" && Secret(c.From)
		files = append(files, c)
	}
	return files, nil
}

// gh runs the GitHub CLI and returns what it printed to stdout.
func gh(root string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.Dir = root
	cmd.WaitDelay = 2 * time.Second
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		err = fmt.Errorf("gh %s %s: %s", args[0], args[1], strings.TrimSpace(string(exit.Stderr)))
	}
	return strings.TrimSpace(string(out)), err
}

// ghState reports whether a PR can be opened for the repository at url, and its
// default branch if GitHub was asked.
func ghState(root, url string) (state, defaultName string) {
	if url == "" {
		return "", ""
	}
	if _, err := exec.LookPath("gh"); err != nil {
		return "missing", ""
	}
	if _, err := gh(root, "auth", "status"); err != nil {
		return "signed out", ""
	}
	// The URL is given so that gh cannot pick another remote, such as a fork's parent.
	out, err := gh(root, "repo", "view", url, "--json", "isFork,defaultBranchRef")
	var view struct {
		IsFork           bool
		DefaultBranchRef struct{ Name string }
	}
	if err != nil || json.Unmarshal([]byte(out), &view) != nil {
		return "not github", ""
	}
	if view.IsFork {
		return "fork", view.DefaultBranchRef.Name
	}
	return "ok", view.DefaultBranchRef.Name
}

// openPR returns the open PR from branch in the same repository, or nil.
func openPR(root, url, branch string) (*PR, error) {
	out, err := gh(root, "pr", "list", "--repo", url, "--head", branch, "--state", "open", "--json", "url,body,isCrossRepository")
	if err != nil {
		return nil, err
	}
	var list []struct {
		PR
		IsCrossRepository bool
	}
	if err := json.Unmarshal([]byte(out), &list); err != nil {
		return nil, fmt.Errorf("gh pr list: %w", err)
	}
	for _, p := range list {
		if !p.IsCrossRepository {
			return &p.PR, nil
		}
	}
	return nil, nil
}

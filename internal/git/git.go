// Package git runs git for the other packages.
package git

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Output runs git in dir and returns what it printed, without the final newline.
// Git never stops to ask for a password.
func Output(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		err = fmt.Errorf("%w: %s", err, strings.TrimSpace(string(exit.Stderr)))
	}
	return strings.TrimSuffix(string(out), "\n"), err
}

// Locate finds the repository root and the checked-out branch.
func Locate(dir string) (root, branch string, err error) {
	root, err = Output(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", "", fmt.Errorf("not inside a git repository: %w", err)
	}
	ref, err := Output(dir, "symbolic-ref", "--quiet", "HEAD")
	if err != nil {
		return "", "", errors.New("no branch is checked out (detached HEAD)")
	}
	return root, strings.TrimPrefix(ref, "refs/heads/"), nil
}

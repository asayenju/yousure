// Package git runs git for the other packages.
package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Output runs git in dir and returns what it printed, without the final newline.
// Git never stops to ask for a password.
func Output(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	return output(cmd)
}

// Quiet is Output for asking a remote something that can be done without: no
// password program is run, and it gives up after a while.
func Quiet(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	// An empty GIT_ASKPASS also stops core.askPass and SSH_ASKPASS being used.
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=", "SSH_ASKPASS=")
	cmd.WaitDelay = 2 * time.Second
	return output(cmd)
}

func output(cmd *exec.Cmd) (string, error) {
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

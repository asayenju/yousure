// Command yousure does the git and GitHub work behind the /yousure:yousure skill.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/asayenju/yousure/internal/notes"
	"github.com/asayenju/yousure/internal/session"
)

const version = "0.1.0"

const usage = `usage: yousure <command>

commands:
  notes load  print the notes of the current branch
  notes save  check notes read from stdin and save them
  version     print the version
`

func main() {
	os.Exit(run(os.Args[1:], ".", os.Getenv, os.Stdin, os.Stdout, os.Stderr))
}

// run carries out one command in the repository at dir and returns the exit code.
func run(args []string, dir string, getenv func(string) string, stdin io.Reader, stdout, stderr io.Writer) int {
	var err error
	switch {
	case slices.Equal(args, []string{"version"}):
		fmt.Fprintln(stdout, "yousure", version)
	case slices.Equal(args, []string{"notes", "load"}):
		err = load(dir, stdout)
	case slices.Equal(args, []string{"notes", "save"}):
		err = save(dir, getenv, stdin, stdout, stderr)
	default:
		fmt.Fprint(stderr, usage)
		return 2
	}
	if err != nil {
		fmt.Fprintln(stderr, "yousure:", err)
		return 1
	}
	return 0
}

func load(dir string, stdout io.Writer) error {
	f, err := notes.Load(dir)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(f)
}

func save(dir string, getenv func(string) string, stdin io.Reader, stdout, stderr io.Writer) error {
	data, err := io.ReadAll(stdin)
	if err != nil {
		return err
	}
	path, warnings, err := notes.Save(dir, data, transcript(getenv))
	if err != nil {
		return err
	}
	for _, w := range warnings {
		fmt.Fprintln(stderr, "yousure: warning:", w)
	}
	fmt.Fprintln(stdout, "saved", path)
	return nil
}

// transcript returns what was said in the current Claude Code session, or nil if
// that cannot be read.
func transcript(getenv func(string) string) notes.Said {
	config := getenv("CLAUDE_CONFIG_DIR")
	if config == "" {
		config = filepath.Join(getenv("HOME"), ".claude")
	}
	t, err := session.Load(config, getenv("CLAUDE_CODE_SESSION_ID"))
	if err != nil {
		return nil // not a *Transcript, which would not compare equal to nil
	}
	return t
}

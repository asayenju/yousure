// Command yousure does the git and GitHub work behind the /yousure:yousure skill.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/asayenju/yousure/internal/notes"
)

const version = "0.1.0"

const usage = `usage: yousure <command>

commands:
  notes load  print the notes of the current branch
  notes save  check notes read from stdin and save them
  version     print the version
`

func main() {
	os.Exit(run(os.Args[1:], ".", os.Stdin, os.Stdout, os.Stderr))
}

// run carries out one command in the repository at dir and returns the exit code.
func run(args []string, dir string, stdin io.Reader, stdout, stderr io.Writer) int {
	var err error
	switch {
	case slices.Equal(args, []string{"version"}):
		fmt.Fprintln(stdout, "yousure", version)
	case slices.Equal(args, []string{"notes", "load"}):
		err = load(dir, stdout)
	case slices.Equal(args, []string{"notes", "save"}):
		err = save(dir, stdin, stdout)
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

func save(dir string, stdin io.Reader, stdout io.Writer) error {
	data, err := io.ReadAll(stdin)
	if err != nil {
		return err
	}
	path, err := notes.Save(dir, data)
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, "saved", path)
	return nil
}

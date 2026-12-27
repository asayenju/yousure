// Command yousure does the git and GitHub work behind the /yousure:yousure skill.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/asayenju/yousure/internal/notes"
	"github.com/asayenju/yousure/internal/session"
	"github.com/asayenju/yousure/internal/ship"
)

const version = "0.3.1"

const usage = `usage: yousure <command>

commands:
  status                    print what /yousure needs to know about the repository
  branch <name> [--from-default]
                            create a branch and switch to it
  diff                      print the changes since the default branch
  size -- <files>           warn if the PR would be big or hold two tasks
  ship --title<t> --body-file <f> [--comments <f>] [--trailer <t>]
       [--include-default-commits] -- <files>
                            commit the files, push, open or update the PR and
                            comment on its lines
  notes load              print the notes of the current branch
  notes save                check notes read from stdin and save them
  notes gaps [--base <ref>] list changed lines that no note explains
  version                   print the version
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
	case slices.Equal(args, []string{"status"}):
		var s *ship.State
		if s, err = ship.Status(dir); err == nil {
			err = printJSON(stdout, s)
		}
	case len(args) == 2 && args[0] == "branch",
		len(args) == 3 && args[0] == "branch" && args[2] == "--from-default":
		if err = ship.Branch(dir, args[1], len(args) == 3); err == nil {
			fmt.Fprintln(stdout, "switched to", args[1])
		}
	case slices.Equal(args, []string{"diff"}):
		err = ship.Diff(dir, stdout)
	case len(args) > 0 && args[0] == "ship":
		o, ok := shipOptions(args[1:])
		if !ok {
			fmt.Fprint(stderr, usage)
			return 2
		}
		err = ship.Ship(dir, o, stdout)
	case len(args) > 2 && args[0] == "size" && args[1] == "--":
		err = ship.Size(dir, args[2:], stdout)
	case slices.Equal(args, []string{"notes", "load"}):
		err = load(dir, stdout)
	case slices.Equal(args, []string{"notes", "save"}):
		err = save(dir, getenv, stdin, stdout, stderr)
	case slices.Equal(args, []string{"notes", "gaps"}):
		err = gaps(dir, "", stdout, stderr)
	case len(args) == 4 && slices.Equal(args[:3], []string{"notes", "gaps", "--base"}):
		err = gaps(dir, args[3], stdout, stderr)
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

// shipOptions reads the arguments of ship, and reports whether they are complete.
func shipOptions(args []string) (o ship.Options, ok bool) {
	flags := flag.NewFlagSet("ship", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&o.Title, "title", "", "")
	flags.StringVar(&o.BodyFile, "body-file", "", "")
	flags.StringVar(&o.Trailer, "trailer", "", "")
	flags.StringVar(&o.CommentsFile, "comments", "", "")
	flags.BoolVar(&o.IncludeDefaultCommits, "include-default-commits", false, "")
	if err := flags.Parse(args); err != nil {
		return o, false
	}
	o.Files = flags.Args()
	return o, o.Title != "" && o.BodyFile != "" && len(o.Files) > 0
}

func load(dir string, stdout io.Writer) error {
	f, err := notes.Load(dir)
	if err != nil {
		return err
	}
	return printJSON(stdout, f)
}

func printJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func gaps(dir, base string, stdout, stderr io.Writer) error {
	found, warnings, err := notes.Gaps(dir, base)
	if err != nil {
		return err
	}
	for _, w := range warnings {
		fmt.Fprintln(stderr, "yousure: warning:", w)
	}
	return printJSON(stdout, found)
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

// Command yousure does the git and GitHub work behind the /yousure:yousure skill.
package main

import (
	"fmt"
	"io"
	"os"
)

const version = "0.1.0"

const usage = "usage: yousure <command>\n\ncommands:\n  version  print the version\n"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && args[0] == "version" {
		fmt.Fprintln(stdout, "yousure", version)
		return 0
	}
	fmt.Fprint(stderr, usage)
	return 2
}

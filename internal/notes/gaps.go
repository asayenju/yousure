package notes

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Gap is a change that no note explains. Start and End are line numbers, both
// zero for a whole file that has no lines to point at, such as a deleted one.
type Gap struct {
	File  string `json:"file"`
	Start int    `json:"start"`
	End   int    `json:"end"`
	Why   string `json:"why"`
}

// change is one file that differs from the base.
type change struct {
	file  string
	lines []int // new or changed lines
	cuts  []int // lines after which something was only deleted
	whole bool  // no lines to point at
}

// hunk matches the new side of a hunk header, "@@ -a,b +start,count @@".
var hunk = regexp.MustCompile(`(?m)^@@ -\S+ \+(\d+)(?:,(\d+))? @@`)

// Gaps lists the changes in the repository at dir that no note on the current
// branch covers. Changes are counted from where HEAD left base, or the default
// branch if base is empty, up to the files as they are now.
func Gaps(dir, base string) (gaps []Gap, warnings []string, err error) {
	root, _, err := locate(dir)
	if err != nil {
		return nil, nil, err
	}
	f, err := Load(dir)
	if err != nil {
		return nil, nil, err
	}
	from, warnings, err := forkPoint(root, base)
	if err != nil {
		return nil, nil, fmt.Errorf("notes: %w", err)
	}
	changes, err := changesSince(root, from)
	if err != nil {
		return nil, nil, fmt.Errorf("notes: %w", err)
	}
	gaps = []Gap{}
	for _, c := range changes {
		gaps = append(gaps, unexplained(root, c, f.Notes)...)
	}
	return gaps, warnings, nil
}

// forkPoint returns the commit, or tree, to compare the files with.
func forkPoint(root, base string) (from string, warnings []string, err error) {
	if base != "" {
		from, err = gitOutput(root, "merge-base", "HEAD", base)
		if err != nil {
			return "", nil, fmt.Errorf("no common commit with %q", base)
		}
		return from, nil, nil
	}
	if _, err := gitOutput(root, "rev-parse", "--verify", "--quiet", "HEAD"); err != nil {
		// No commits yet: compare with the empty tree, so everything is new.
		from, err = gitOutput(root, "hash-object", "-t", "tree", os.DevNull)
		return from, nil, err
	}
	for _, ref := range []string{"origin/HEAD", "main", "master"} {
		if from, err = gitOutput(root, "merge-base", "HEAD", ref); err == nil {
			return from, nil, nil
		}
	}
	return "HEAD", []string{"no default branch found, so only uncommitted changes are shown; use --base"}, nil
}

func changesSince(root, from string) ([]change, error) {
	status, err := gitOutput(root, "diff", "--name-status", "-z", "-M", from, "--")
	if err != nil {
		return nil, errors.New("git diff failed")
	}
	var changes []change
	fields := strings.Split(strings.TrimSuffix(status, "\x00"), "\x00")
	for i := 0; i+1 < len(fields); {
		kind, paths := fields[i], fields[i+1:i+2]
		if kind[0] == 'R' || kind[0] == 'C' {
			paths = fields[i+1 : i+3]
		}
		i += 1 + len(paths)
		file := paths[len(paths)-1]
		if kind[0] == 'D' {
			changes = append(changes, change{file: file, whole: true})
			continue
		}
		// Literal, so a name such as "a[1].txt" is not read as a pattern.
		args := []string{"--literal-pathspecs", "diff", "-U0", "-M", "--no-color", "--no-ext-diff", "--no-textconv", from, "--"}
		out, err := gitOutput(root, append(args, paths...)...)
		if err != nil {
			return nil, fmt.Errorf("git diff %s failed", file)
		}
		c := change{file: file, whole: strings.Contains(out, "\nBinary files ")}
		for _, m := range hunk.FindAllStringSubmatch(out, -1) {
			start, _ := strconv.Atoi(m[1])
			count := 1
			if m[2] != "" {
				count, _ = strconv.Atoi(m[2])
			}
			if count == 0 {
				c.cuts = append(c.cuts, start)
			}
			for n := start; n < start+count; n++ {
				c.lines = append(c.lines, n)
			}
		}
		changes = append(changes, c)
	}

	untracked, err := gitOutput(root, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, errors.New("git ls-files failed")
	}
	for _, file := range strings.Split(untracked, "\x00") {
		if file == "" {
			continue
		}
		c := change{file: file}
		path := filepath.Join(root, file)
		info, err := os.Lstat(path)
		var data []byte
		if err == nil && info.Mode().IsRegular() {
			data, err = os.ReadFile(path)
		}
		switch {
		case err != nil || !info.Mode().IsRegular() || bytes.IndexByte(data, 0) >= 0:
			c.whole = true
		default:
			for n := range fileLines(data) {
				c.lines = append(c.lines, n+1)
			}
		}
		changes = append(changes, c)
	}

	changes = slices.DeleteFunc(changes, func(c change) bool { return strings.HasPrefix(c.file, folder+"/") })
	slices.SortFunc(changes, func(a, b change) int { return strings.Compare(a.file, b.file) })
	return changes, nil
}

func fileLines(data []byte) []string {
	s := strings.TrimSuffix(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if len(data) == 0 {
		return nil
	}
	return strings.Split(s, "\n")
}

// unexplained returns the parts of a change that no note covers.
func unexplained(root string, c change, notes []Note) []Gap {
	if c.whole {
		return []Gap{{File: c.file, Why: NoReason}}
	}
	if len(c.lines) == 0 && len(c.cuts) == 0 {
		return nil // only renamed, or only its mode changed
	}
	data, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(c.file)))
	text := fileLines(data)
	covered := covered(c.file, text, notes)

	var gaps []Gap
	add := func(start, end int) {
		gaps = append(gaps, Gap{File: c.file, Start: start, End: end, Why: NoReason})
	}
	// Report runs of uncovered lines, unless a run is only blank lines.
	start, end, blank := 0, 0, true
	flush := func() {
		if start != 0 && !blank {
			add(start, end)
		}
		start, blank = 0, true
	}
	for _, n := range c.lines {
		if covered[n] {
			flush()
			continue
		}
		if start != 0 && n != end+1 {
			flush()
		}
		if start == 0 {
			start = n
		}
		end = n
		if n <= len(text) && strings.TrimSpace(text[n-1]) != "" {
			blank = false
		}
	}
	flush()
	for _, n := range c.cuts {
		// An anchor on the line before or after the deletion covers it.
		if !covered[n] && !covered[n+1] {
			add(max(n, 1), max(n, 1))
		}
	}
	slices.SortFunc(gaps, func(a, b Gap) int { return a.Start - b.Start })
	return gaps
}

// covered returns the lines of file that a note is anchored to. An anchor whose
// snippet is not in those lines is wrong or out of date, and covers nothing.
func covered(file string, text []string, notes []Note) map[int]bool {
	lines := map[int]bool{}
	for _, n := range notes {
		a := n.Anchor
		if a == nil || filepath.ToSlash(filepath.Clean(a.File)) != file || a.Start > len(text) {
			continue
		}
		end := min(a.End, len(text))
		if !strings.Contains(strings.Join(text[a.Start-1:end], "\n"), strings.ReplaceAll(a.Snippet, "\r\n", "\n")) {
			continue
		}
		for i := a.Start; i <= end; i++ {
			lines[i] = true
		}
	}
	return lines
}

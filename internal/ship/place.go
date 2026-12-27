package ship

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/asayenju/yousure/internal/git"
)

// hunkHeader matches the new side of "@@ -a,b +start,count @@".
var hunkHeader = regexp.MustCompile(`^@@ -\S+ \+(\d+)(?:,(\d+))? @@`)

// hunks returns, for each file of the PR, the line ranges its diff shows, which
// are the only lines GitHub takes comments on.
func hunks(s *State) (map[string][][2]int, error) {
	from, err := forkPoint(s)
	if err != nil {
		return nil, err
	}
	// The flags keep the user's settings from changing what is read below.
	out, err := git.Output(s.Root, "-c", "core.quotePath=false", "diff", "-M", "-U3", "--inter-hunk-context=0",
		"--src-prefix=a/", "--dst-prefix=b/", "--no-color", "--no-ext-diff", "--no-textconv", from, "HEAD", "--")
	if err != nil {
		return nil, err
	}
	ranges := map[string][][2]int{}
	file, header := "", false
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "diff --git ") {
			file, header = "", true
			continue
		}
		// Only before the first hunk, since an added line may look the same.
		if header && strings.HasPrefix(line, "+++ b/") {
			// git ends a name that has spaces with a tab.
			file = strings.TrimSuffix(strings.TrimPrefix(line, "+++ b/"), "\t")
			continue
		}
		m := hunkHeader.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		header = false
		start, _ := strconv.Atoi(m[1])
		count := 1
		if m[2] != "" {
			count, _ = strconv.Atoi(m[2])
		}
		if file != "" && count > 0 {
			ranges[file] = append(ranges[file], [2]int{start, start + count - 1})
		}
	}
	return ranges, nil
}

// fit cuts the lines start to end down to the first range they overlap.
func fit(start, end int, ranges [][2]int) (from, to int, ok bool) {
	for _, r := range ranges {
		if from, to = max(start, r[0]), min(end, r[1]); from <= to {
			return from, to, true
		}
	}
	return 0, 0, false
}

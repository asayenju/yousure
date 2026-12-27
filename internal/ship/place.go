package ship

import (
	"regexp"
	"strconv"
	"strings"
)

// hunkHeader matches the new side of "@@ -a,b +start,count @@".
var hunkHeader = regexp.MustCompile(`^@@ -\S+ \+(\d+)(?:,(\d+))? @@`)

// prHunks returns, for each file of the PR, the line ranges its diff shows, which
// are the only lines GitHub takes comments on. GitHub's own diff is read, since a
// local one can differ with the PR's base or the user's git settings.
func prHunks(root, host, endpoint string) (map[string][][2]int, error) {
	files, err := list[struct {
		Filename string `json:"filename"`
		Patch    string `json:"patch"` // empty for a binary or very large change
	}](root, host, endpoint)
	if err != nil {
		return nil, err
	}
	ranges := map[string][][2]int{}
	for _, f := range files {
		ranges[f.Filename] = patchRanges(f.Patch)
	}
	return ranges, nil
}

// patchRanges returns the new-side line ranges of a file's patch.
func patchRanges(patch string) [][2]int {
	var ranges [][2]int
	for _, line := range strings.Split(patch, "\n") {
		m := hunkHeader.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		start, _ := strconv.Atoi(m[1])
		count := 1
		if m[2] != "" {
			count, _ = strconv.Atoi(m[2])
		}
		if count > 0 {
			ranges = append(ranges, [2]int{start, start + count - 1})
		}
	}
	return ranges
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

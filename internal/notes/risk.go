package notes

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// lowered returns the ids of notes in f whose risk is below what old saved,
// although what they are about has not changed. A low note's quote is not
// checked, so lowering the risk would otherwise get past the check.
func lowered(root string, f, old *File) []string {
	if old == nil {
		return nil
	}
	saved := map[string]Note{}
	for _, n := range old.Notes {
		saved[n.ID] = n
	}
	var ids []string
	for _, n := range f.Notes {
		o, ok := saved[n.ID]
		// risks is in order, lowest first.
		if ok && slices.Index(risks, n.Risk) < slices.Index(risks, o.Risk) && unchanged(root, o, n) {
			ids = append(ids, n.ID)
		}
	}
	return ids
}

// unchanged reports whether the saved note's code is still there. A note with no
// code is unchanged while its claim reads the same.
func unchanged(root string, old, now Note) bool {
	a := old.Anchor
	if a == nil {
		return old.Text == now.Text
	}
	data, err := os.ReadFile(filepath.Join(root, a.File))
	if err != nil {
		return false
	}
	text := strings.Join(fileLines(data), "\n")
	return strings.Contains(text, strings.ReplaceAll(a.Snippet, "\r\n", "\n"))
}

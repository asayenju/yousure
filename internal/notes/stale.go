package notes

// An answer holds only for the code it was given about. Each anchor keeps a hash
// of its lines, so that a change to them is noticed without relying on the model.

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
)

// hashLines identifies lines by their text, ignoring indentation and trailing
// space.
func hashLines(lines []string) string {
	trimmed := make([]string, len(lines))
	for i, line := range lines {
		trimmed[i] = strings.TrimSpace(line)
	}
	sum := sha256.Sum256([]byte(strings.Join(trimmed, "\n")))
	return hex.EncodeToString(sum[:8])
}

// inRange returns the anchored lines, or nil if the file is too short for them.
func (a *Anchor) inRange(lines []string) []string {
	if a.Start < 1 || a.End < a.Start || a.End > len(lines) {
		return nil
	}
	return lines[a.Start-1 : a.End]
}

// find returns the line the anchored code now starts on. Of several copies it
// takes the nearest one. An anchor without a hash, saved before there were any,
// is found by its snippet and stays where it is.
func (a *Anchor) find(root string) (start int, found bool) {
	data, err := os.ReadFile(filepath.Join(root, a.File))
	if err != nil {
		return 0, false
	}
	lines := fileLines(data)
	if a.Hash == "" {
		return a.Start, strings.Contains(strings.Join(lines, "\n"), strings.ReplaceAll(a.Snippet, "\r\n", "\n"))
	}
	n := a.End - a.Start + 1
	for i := 0; n > 0 && i+n <= len(lines); i++ {
		if hashLines(lines[i:i+n]) == a.Hash && (!found || abs(i+1-a.Start) < abs(start-a.Start)) {
			start, found = i+1, true
		}
	}
	return start, found
}

func abs(n int) int { return max(n, -n) }

func (a *Anchor) moveTo(start int) {
	a.Start, a.End = start, start+a.End-a.Start
}

// reset makes a note unconfirmed, keeping what it was.
func (n *Note) reset() {
	n.Previous = &Previous{Text: n.Text, Status: n.Status, Answer: n.Answer}
	n.Status, n.Answer = "unconfirmed", nil
}

// refresh follows each note's code to where it is now, and resets the answered
// notes whose code is gone. It reports whether it changed anything.
func refresh(root string, f *File) (changed bool) {
	for i := range f.Notes {
		n := &f.Notes[i]
		if n.Anchor == nil {
			continue
		}
		start, found := n.Anchor.find(root)
		switch {
		case found && start != n.Anchor.Start:
			n.Anchor.moveTo(start)
			changed = true
		case !found && n.Status != "unconfirmed":
			n.reset()
			changed = true
		}
	}
	return changed
}

// stamp prepares the notes about to be saved over old, which may be nil. A note
// still sent as confirmed although its code is gone is reset. A corrected one is
// not, since the fix for the correction changes that code. Then every anchor
// gets the hash of the lines it now points at.
func stamp(root string, f, old *File) {
	saved := map[string]Note{}
	if old != nil {
		for _, n := range old.Notes {
			saved[n.ID] = n
		}
	}
	for i := range f.Notes {
		n := &f.Notes[i]
		if o, ok := saved[n.ID]; ok && o.Anchor != nil {
			start, found := o.Anchor.find(root)
			switch {
			case !found && o.Status == "confirmed" && n.Status == "confirmed":
				n.reset()
			case found && n.Anchor != nil && n.Anchor.File == o.Anchor.File &&
				n.Anchor.Start == o.Anchor.Start && n.Anchor.End == o.Anchor.End:
				n.Anchor.moveTo(start) // sent without following the code
			}
		}
		if n.Anchor == nil {
			continue
		}
		n.Anchor.Hash = ""
		if data, err := os.ReadFile(filepath.Join(root, n.Anchor.File)); err == nil {
			if lines := n.Anchor.inRange(fileLines(data)); lines != nil {
				n.Anchor.Hash = hashLines(lines)
			}
		}
	}
}

package notes

import (
	"fmt"
	"os"
	"strings"
)

// Said tells whether speaker, "user" or "agent", wrote quote in the session.
type Said interface {
	Contains(speaker, quote string) bool
}

// previousFile returns the notes saved at path, or nil if there are none that
// can be read.
func previousFile(path string) *File {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	f, err := Parse(data)
	if err != nil {
		return nil
	}
	return f
}

// checked reports whether a note's quote was already verified when old was
// saved. This keeps notes from an earlier session. Low risk notes are never
// verified, so a quote that was on one does not count.
func checked(n *Note, old *File) bool {
	if old == nil {
		return false
	}
	for _, o := range old.Notes {
		if o.ID == n.ID {
			return o.Risk != "low" && o.Evidence != nil && *o.Evidence == *n.Evidence
		}
	}
	return false
}

// verify checks the quotes on medium and high risk notes. Low risk notes are
// left to the agent.
//
// A quote nobody said is an error. With no transcript to check against (said is
// nil), saving must not be blocked, so the quote is dropped instead.
func verify(f, old *File, said Said) (warnings []string, err error) {
	var unsaid, dropped []string
	for i := range f.Notes {
		n := &f.Notes[i]
		if n.Risk == "low" || n.Evidence == nil || checked(n, old) {
			continue
		}
		switch {
		case said == nil:
			n.Evidence, n.Why, n.DecidedBy = nil, NoReason, "agent"
			dropped = append(dropped, n.ID)
		case !said.Contains(n.Evidence.Speaker, n.Evidence.Quote):
			unsaid = append(unsaid, n.ID)
		}
	}
	if len(unsaid) > 0 {
		return nil, fmt.Errorf("the quote on %s is not in the session: copy at least 10 characters exactly, "+
			"or set evidence to null, why to %q and decidedBy to \"agent\"", strings.Join(unsaid, ", "), NoReason)
	}
	if len(dropped) > 0 {
		warnings = append(warnings, fmt.Sprintf("no session transcript, so the quote on %s could not be checked and was dropped",
			strings.Join(dropped, ", ")))
	}
	return warnings, nil
}

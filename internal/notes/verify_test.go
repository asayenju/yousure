package notes

import (
	"encoding/json"
	"strings"
	"testing"
)

// saidAll is a session in which every quote was said.
type saidAll struct{}

func (saidAll) Contains(string, string) bool { return true }

type saidNone struct{}

func (saidNone) Contains(string, string) bool { return false }

// with returns notes for main holding one note: the doc example's first note,
// which has a quote from the user, after change.
func with(t *testing.T, change func(note *Note)) []byte {
	t.Helper()
	f, err := Parse(example(t, "main"))
	if err != nil {
		t.Fatal(err)
	}
	f.Notes = f.Notes[:1]
	change(&f.Notes[0])
	data, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func same(*Note) {}

func saved(t *testing.T, dir string) Note {
	t.Helper()
	f, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return f.Notes[0]
}

func TestSaveRejectsAQuoteNobodySaid(t *testing.T) {
	_, _, err := Save(repo(t, "main"), with(t, same), saidNone{})
	if err == nil || !strings.Contains(err.Error(), "n1") {
		t.Errorf("error = %v, want one naming n1", err)
	}
}

func TestSaveDoesNotCheckLowRiskNotes(t *testing.T) {
	dir := repo(t, "main")
	data := with(t, func(n *Note) { n.Risk = "low" })
	if _, _, err := Save(dir, data, saidNone{}); err != nil {
		t.Fatal(err)
	}
	if n := saved(t, dir); n.Evidence == nil || n.Why == NoReason {
		t.Errorf("low note was changed: %+v", n)
	}
}

func TestSaveTrustsQuotesAlreadyChecked(t *testing.T) {
	for name, said := range map[string]Said{"later session": saidNone{}, "no transcript": nil} {
		t.Run(name, func(t *testing.T) {
			dir := repo(t, "main")
			if _, _, err := Save(dir, with(t, same), saidAll{}); err != nil {
				t.Fatal(err)
			}
			_, warnings, err := Save(dir, with(t, same), said)
			if err != nil || len(warnings) != 0 {
				t.Fatalf("warnings %v, error %v", warnings, err)
			}
			if saved(t, dir).Evidence == nil {
				t.Error("the checked quote was dropped")
			}
		})
	}
}

func TestSaveRechecks(t *testing.T) {
	low := func(n *Note) { n.Risk = "low" }
	for name, tt := range map[string]struct{ before, after func(*Note) }{
		"low raised to high": {low, func(n *Note) { n.Risk = "high" }},
		"changed quote":      {same, func(n *Note) { n.Evidence.Quote = "something else entirely" }},
		"changed speaker": {same, func(n *Note) {
			n.Evidence.Speaker, n.DecidedBy = "agent", "agent"
		}},
		"moved to another id": {same, func(n *Note) { n.ID = "n9" }},
	} {
		t.Run(name, func(t *testing.T) {
			dir := repo(t, "main")
			if _, _, err := Save(dir, with(t, tt.before), saidAll{}); err != nil {
				t.Fatal(err)
			}
			if _, _, err := Save(dir, with(t, tt.after), saidNone{}); err == nil {
				t.Error("accepted")
			}
		})
	}
}

func TestSaveWithoutATranscriptDropsUncheckedQuotes(t *testing.T) {
	dir := repo(t, "main")
	_, warnings, err := Save(dir, with(t, same), nil)
	if err != nil {
		t.Fatal(err)
	}
	n := saved(t, dir)
	if n.Evidence != nil || n.Why != NoReason || n.DecidedBy != "agent" {
		t.Errorf("got %+v", n)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "n1") {
		t.Errorf("warnings = %q, want one naming n1", warnings)
	}
}

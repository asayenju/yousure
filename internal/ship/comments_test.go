package ship

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/asayenju/yousure/internal/notes"
)

// note is an unconfirmed change on line 1 of app.py, as onTask leaves it.
func note(id string, change ...func(*notes.Note)) notes.Note {
	n := notes.Note{
		ID: id, Intent: "i1", Type: "change", Text: "app.py says two", Why: "no reason recorded",
		Risk: "medium", DecidedBy: "agent", Status: "unconfirmed",
		Anchor: &notes.Anchor{File: "app.py", Start: 1, End: 1, Snippet: "two"},
	}
	for _, c := range change {
		c(&n)
	}
	return n
}

// saveNotes writes the notes of the current branch.
func saveNotes(r *repo, list ...notes.Note) {
	r.t.Helper()
	branch := r.git("branch", "--show-current")
	data, err := json.Marshal(notes.File{Version: 1, Branch: branch,
		Intents: []notes.Intent{{ID: "i1", Text: "Do the task"}}, Notes: list})
	if err != nil {
		r.t.Fatal(err)
	}
	r.write(".prnotes/"+branch+".json", string(data))
}

// shipComments ships app.py with the comments file holding text.
func shipComments(r *repo, text string) (string, error) {
	r.t.Helper()
	r.write(".prnotes/.comments.json", text)
	return shipIt(r, Options{Files: []string{"app.py"}, CommentsFile: ".prnotes/.comments.json"})
}

func TestShipRefusesBadComments(t *testing.T) {
	quoted := note("n1", func(n *notes.Note) {
		n.Why = "asked for"
		n.Evidence = &notes.Evidence{Speaker: "user", Quote: "please make it say two"}
	})
	assumed := func(status string, answer *string) notes.Note {
		return note("n1", func(n *notes.Note) { n.Type, n.Status, n.Answer = "assumption", status, answer })
	}
	wrong := "it must not"
	for name, c := range map[string]struct {
		note       notes.Note
		file, want string
	}{
		"not JSON":      {note("n1"), `nope`, "comments:"},
		"unknown field": {note("n1"), `[{"note":"n1","body":"b","line":3}]`, "comments:"},
		"unknown note":  {note("n1"), `[{"note":"n9","body":"b"}]`, "no note n9"},
		"twice":         {note("n1"), `[{"note":"n1","body":"b"},{"note":"n1","body":"c"}]`, "twice"},
		"no anchor":     {note("n1", func(n *notes.Note) { n.Anchor = nil }), `[{"note":"n1","body":"b"}]`, "no anchor"},
		"code changed": {note("n1", func(n *notes.Note) { n.Anchor.Snippet = "gone" }),
			`[{"note":"n1","body":"b"}]`, "changed"},
		"empty body":  {note("n1"), `[{"note":"n1","body":"  "}]`, "empty"},
		"quote":       {quoted, `[{"note":"n1","body":"You said please make it   say two."}]`, "quotes the session"},
		"marker":      {note("n1"), `[{"note":"n1","body":"b <!-- x -->"}]`, "marker"},
		"not checked": {assumed("unconfirmed", nil), `[{"note":"n1","body":"It holds."}]`, "Not checked:"},
		"confirmed":   {assumed("confirmed", nil), `[{"note":"n1","body":"Not checked: holds."}]`, "Confirmed:"},
		"corrected":   {assumed("corrected", &wrong), `[{"note":"n1","body":"Confirmed: holds."}]`, "Corrected:"},
	} {
		r := onTask(t)
		saveNotes(r, c.note)
		head := r.git("rev-parse", "HEAD")
		_, err := shipComments(r, c.file)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
		if r.git("rev-parse", "HEAD") != head {
			t.Errorf("%s: committed", name)
		}
	}
}

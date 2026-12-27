package ship

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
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
	if r.read("files.json") == "" {
		diffOnGitHub(r, "app.py", "@@ -1 +1,2 @@")
	}
	return shipIt(r, Options{Files: []string{"app.py"}, CommentsFile: ".prnotes/.comments.json"})
}

// diffOnGitHub sets the one file GitHub lists for the PR, and its patch.
func diffOnGitHub(r *repo, file, patch string) {
	r.flag("files.json", `[{"filename":"`+file+`","patch":"`+patch+`"}]`)
}

// posted is the review the fake gh was sent.
type posted struct {
	CommitID string `json:"commit_id"`
	Event    string `json:"event"`
	Body     string `json:"body"`
	Comments []struct {
		Path      string `json:"path"`
		Line      int    `json:"line"`
		StartLine int    `json:"start_line"`
		Side      string `json:"side"`
		Body      string `json:"body"`
	} `json:"comments"`
}

func review(r *repo) (p posted) {
	r.t.Helper()
	if err := json.Unmarshal([]byte(r.read("review")), &p); err != nil {
		r.t.Fatal(err, r.read("review"))
	}
	return p
}

// existing puts one comment on the PR, as an earlier run would have left it.
func existing(r *repo, marker string) {
	r.flag("comments.json", `[{"id":7,"path":"app.py","body":"Older words.\n\n`+marker+`"}]`)
}

const one = `[{"note":"n1","body":"Says two, as the task asks."}]`

func TestShipPostsComments(t *testing.T) {
	r := onTask(t)
	r.write("app.py", "two\nthree\n")
	saveNotes(r, note("n1", func(n *notes.Note) { n.Anchor.End, n.Anchor.Hash = 2, "abc" }))
	out, err := shipComments(r, one)
	if err != nil {
		t.Fatal(err, out)
	}
	p := review(r)
	if p.Event != "COMMENT" || p.CommitID != r.git("rev-parse", "HEAD") || p.Body == "" || len(p.Comments) != 1 {
		t.Fatalf("%+v", p)
	}
	c := p.Comments[0]
	want := "Says two, as the task asks.\n\n<!-- yousure:note id=n1 code=abc status=unconfirmed -->"
	if c.Path != "app.py" || c.StartLine != 1 || c.Line != 2 || c.Side != "RIGHT" || c.Body != want {
		t.Errorf("%+v", c)
	}
	if r.read("api") != "POST repos/o/r/pulls/1/reviews\n" || !strings.Contains(out, "commented on 1") {
		t.Errorf("api %q, output %q", r.read("api"), out)
	}
}

func TestShipReportsACommentOutsideTheDiff(t *testing.T) {
	r := onTask(t)
	r.write("far.py", "x\n")
	saveNotes(r, note("n1"), note("n2", func(n *notes.Note) { n.Anchor.File, n.Anchor.Snippet = "far.py", "x" }))
	out, err := shipComments(r, `[{"note":"n1","body":"a"},{"note":"n2","body":"b"}]`)
	if err != nil {
		t.Fatal(err, out)
	}
	if !strings.Contains(out, "not placed: n2 (far.py:1)") || len(review(r).Comments) != 1 {
		t.Errorf("output %q, review %q", out, r.read("review"))
	}
}

func TestShipDoesNotRepeatAComment(t *testing.T) {
	r := onTask(t)
	saveNotes(r, note("n1", func(n *notes.Note) { n.Anchor.Hash = "abc" }))
	existing(r, "<!-- yousure:note id=n1 code=abc status=unconfirmed -->")
	out, err := shipComments(r, one)
	if err != nil || r.read("api") != "" || !strings.Contains(out, "already posted: 1") {
		t.Errorf("%v, output %q, api %q", err, out, r.read("api"))
	}
}

func TestShipSupersedesACommentWhenTheCodeChanged(t *testing.T) {
	r := onTask(t)
	saveNotes(r, note("n1", func(n *notes.Note) { n.Anchor.Hash = "new" }))
	existing(r, "<!-- yousure:note id=n1 code=old status=unconfirmed -->")
	out, err := shipComments(r, one)
	if err != nil || r.read("api") != "POST repos/o/r/pulls/1/reviews\nPATCH repos/o/r/pulls/comments/7\n" {
		t.Fatalf("%v %q %q", err, out, r.read("api"))
	}
	if patch := r.read("patch"); !strings.Contains(patch, "Superseded") || !strings.Contains(patch, "status=superseded") {
		t.Errorf("patch %q", patch)
	}
}

func TestShipRewritesInPlaceWhenTheNewLinesAreNotInTheDiff(t *testing.T) {
	r := onTask(t)
	saveNotes(r, note("n1", func(n *notes.Note) { n.Anchor.Hash = "new" }))
	existing(r, "<!-- yousure:note id=n1 code=old status=unconfirmed -->")
	r.flag("files.json", `[{"filename":"app.py"}]`) // too big for GitHub to show
	out, err := shipComments(r, one)
	if err != nil || r.read("api") != "PATCH repos/o/r/pulls/comments/7\n" || !strings.Contains(r.read("patch"), "Says two") {
		t.Errorf("%v %q, api %q, patch %q", err, out, r.read("api"), r.read("patch"))
	}
}

func TestShipLeavesSupersededAndOtherFilesComments(t *testing.T) {
	for _, old := range []string{
		`{"id":7,"path":"app.py","body":"<!-- yousure:note id=n1 code=old status=superseded -->"}`,
		`{"id":7,"path":"other.py","body":"<!-- yousure:note id=n1 code=old status=unconfirmed -->"}`,
	} {
		r := onTask(t)
		saveNotes(r, note("n1", func(n *notes.Note) { n.Anchor.Hash = "new" }))
		r.flag("comments.json", "["+old+"]")
		if out, err := shipComments(r, one); err != nil || r.read("api") != "POST repos/o/r/pulls/1/reviews\n" {
			t.Errorf("%s: %v %q %q", old, err, out, r.read("api"))
		}
	}
}

func TestShipStillPostsWhenARewriteFails(t *testing.T) {
	r := onTask(t)
	saveNotes(r, note("n1", func(n *notes.Note) { n.Anchor.Hash = "new" }), note("n2"))
	existing(r, "<!-- yousure:note id=n1 code=old status=unconfirmed -->")
	r.flag("patch-fails", "")
	out, err := shipComments(r, `[{"note":"n1","body":"a"},{"note":"n2","body":"b"}]`)
	if err == nil || !strings.Contains(err.Error(), "Forbidden") || len(review(r).Comments) != 2 {
		t.Errorf("%v %q %q", err, out, r.read("review"))
	}
}

func TestShipFollowsCodeAHookMoved(t *testing.T) {
	r := onTask(t)
	r.write(".git/hooks/pre-commit", "#!/bin/sh\nprintf 'a\\nb\\n' | cat - app.py >.git/t && cp .git/t app.py && git add app.py\n")
	if err := os.Chmod(filepath.Join(r.dir, ".git/hooks/pre-commit"), 0o755); err != nil {
		t.Fatal(err)
	}
	saveNotes(r, note("n1"))
	diffOnGitHub(r, "app.py", "@@ -1 +1,3 @@")
	out, err := shipComments(r, one)
	if err != nil {
		t.Fatal(err, out)
	}
	if c := review(r).Comments[0]; c.Line != 3 {
		t.Errorf("line %d", c.Line)
	}
}

func TestShipRewritesAnAnsweredComment(t *testing.T) {
	r := onTask(t)
	// The real hash of the line, or loading would reset the answer.
	sum := sha256.Sum256([]byte("two"))
	code := hex.EncodeToString(sum[:8])
	saveNotes(r, note("n1", func(n *notes.Note) {
		n.Type, n.Status, n.Anchor.Hash = "assumption", "confirmed", code
	}))
	existing(r, "<!-- yousure:note id=n1 code="+code+" status=unconfirmed -->")
	out, err := shipComments(r, `[{"note":"n1","body":"Confirmed: two is right."}]`)
	if err != nil || r.read("api") != "PATCH repos/o/r/pulls/comments/7\n" ||
		!strings.Contains(r.read("patch"), "status=confirmed") {
		t.Errorf("%v %q, api %q, patch %q", err, out, r.read("api"), r.read("patch"))
	}
}

func TestShipSaysThePROpenedWhenCommentsFail(t *testing.T) {
	r := onTask(t)
	saveNotes(r, note("n1"))
	r.flag("review-fails", "")
	out, err := shipComments(r, one)
	if err == nil || !strings.Contains(err.Error(), "the PR is open, but the comments failed") || !strings.Contains(out, "PR: ") {
		t.Fatalf("%v %q", err, out)
	}
	if err := os.Remove(filepath.Join(r.gh, "review-fails")); err != nil {
		t.Fatal(err)
	}
	if out, err := shipComments(r, one); err != nil || len(review(r).Comments) != 1 {
		t.Errorf("rerun: %v %q", err, out)
	}
}

func TestShipWithNothingToPost(t *testing.T) {
	r := onTask(t)
	saveNotes(r, note("n1"))
	if out, err := shipComments(r, `[]`); err != nil || r.read("api") != "" {
		t.Errorf("%v %q %q", err, out, r.read("api"))
	}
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
		"quote case":  {quoted, `[{"note":"n1","body":"You said Please make it say two."}]`, "quotes the session"},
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

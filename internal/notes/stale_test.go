package notes

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

const sendCode = "def send(client):\n    for attempt in range(3):\n        client.post()\n"

// anchored is a notes file with one note on lines 2 and 3 of app.py.
func anchored(status string) []byte {
	answer := "null"
	if status == "corrected" {
		answer = `"never retry"`
	}
	return []byte(`{"version":1,"branch":"main","intents":[{"id":"i1","text":"t"}],"notes":[{
		"id":"n1","intent":"i1","type":"assumption","text":"resending is safe","why":"no reason recorded",
		"risk":"high","evidence":null,"decidedBy":"agent",
		"anchor":{"file":"app.py","start":2,"end":3,"snippet":"for attempt in range(3):"},
		"status":"` + status + `","answer":` + answer + `,"previous":null}]}`)
}

// saved is a repository holding sendCode and the note of anchored(status).
func savedNote(t *testing.T, status string) string {
	t.Helper()
	dir := repo(t, "main")
	setCode(t, dir, sendCode)
	save(t, dir, anchored(status))
	return dir
}

func setCode(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "app.py"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func save(t *testing.T, dir string, data []byte) {
	t.Helper()
	if _, _, err := Save(dir, data, saidAll{}); err != nil {
		t.Fatal(err)
	}
}

func loadNote(t *testing.T, dir string) Note {
	t.Helper()
	f, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return f.Notes[0]
}

func checkKept(t *testing.T, n Note, status string, start, end int) {
	t.Helper()
	if n.Status != status || n.Previous != nil || n.Anchor.Start != start || n.Anchor.End != end {
		t.Errorf("got status %q, previous %+v, lines %d-%d", n.Status, n.Previous, n.Anchor.Start, n.Anchor.End)
	}
}

func checkReset(t *testing.T, n Note, was string) {
	t.Helper()
	if n.Status != "unconfirmed" || n.Answer != nil || n.Previous == nil || n.Previous.Status != was {
		t.Errorf("got status %q, answer %v, previous %+v", n.Status, n.Answer, n.Previous)
	}
}

func TestSaveRecordsAHashOfTheLines(t *testing.T) {
	if n := loadNote(t, savedNote(t, "confirmed")); n.Anchor.Hash == "" {
		t.Error("no hash")
	}
}

func TestLoadFollowsCodeThatMoved(t *testing.T) {
	dir := savedNote(t, "confirmed")
	setCode(t, dir, "import os\n\n"+sendCode)
	checkKept(t, loadNote(t, dir), "confirmed", 4, 5)
}

func TestLoadIgnoresReindentation(t *testing.T) {
	dir := savedNote(t, "confirmed")
	setCode(t, dir, "class A:\n\tdef send(client):\n\t\tfor attempt in range(3):\n\t\t\tclient.post()\n")
	checkKept(t, loadNote(t, dir), "confirmed", 3, 4)
}

func TestLoadPicksTheNearestOfTwoCopies(t *testing.T) {
	dir := savedNote(t, "confirmed")
	setCode(t, dir, "#\n"+sendCode+"#\n#\n#\n"+sendCode)
	checkKept(t, loadNote(t, dir), "confirmed", 3, 4)
}

func TestLoadResetsANoteWhoseCodeChanged(t *testing.T) {
	for _, status := range []string{"confirmed", "corrected"} {
		t.Run(status, func(t *testing.T) {
			dir := savedNote(t, status)
			// Only the second anchored line changes, so the snippet is still there.
			setCode(t, dir, "def send(client):\n    for attempt in range(3):\n        client.post(timeout=1)\n")
			checkReset(t, loadNote(t, dir), status)
			checkReset(t, loadNote(t, dir), status) // and stays so
		})
	}
}

func TestLoadResetsANoteWhoseFileIsGone(t *testing.T) {
	dir := savedNote(t, "confirmed")
	if err := os.Remove(filepath.Join(dir, "app.py")); err != nil {
		t.Fatal(err)
	}
	checkReset(t, loadNote(t, dir), "confirmed")
}

func TestLoadLeavesAnUnconfirmedNoteWithoutAPrevious(t *testing.T) {
	dir := savedNote(t, "unconfirmed")
	setCode(t, dir, "nothing\n")
	if n := loadNote(t, dir); n.Status != "unconfirmed" || n.Previous != nil {
		t.Errorf("got %q %+v", n.Status, n.Previous)
	}
}

// Notes saved before hashes existed are checked by their snippet.
func TestLoadChecksTheSnippetOfAnOldNote(t *testing.T) {
	for name, c := range map[string]struct {
		code  string
		reset bool
	}{
		"there": {sendCode, false},
		"gone":  {"nothing\n", true},
	} {
		t.Run(name, func(t *testing.T) {
			dir := savedNote(t, "confirmed")
			if err := os.WriteFile(filepath.Join(dir, ".prnotes", "main.json"), anchored("confirmed"), 0o644); err != nil {
				t.Fatal(err)
			}
			setCode(t, dir, c.code)
			if n := loadNote(t, dir); (n.Status == "unconfirmed") != c.reset {
				t.Errorf("status %q", n.Status)
			}
		})
	}
}

func TestSaveResetsAConfirmedNoteWhoseCodeChanged(t *testing.T) {
	dir := savedNote(t, "confirmed")
	setCode(t, dir, "def send(client):\n    for attempt in range(9):\n        client.post()\n")
	save(t, dir, anchored("confirmed"))
	checkReset(t, loadNote(t, dir), "confirmed")
}

func TestSaveKeepsAnswerGivenAfterAReset(t *testing.T) {
	dir := savedNote(t, "confirmed")
	setCode(t, dir, "def send(client):\n    for attempt in range(9):\n        client.post()\n")
	f, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	f.Notes[0].Status = "confirmed" // asked again, and answered
	data, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	save(t, dir, data)
	if n := loadNote(t, dir); n.Status != "confirmed" {
		t.Errorf("status %q", n.Status)
	}
}

// The fix made for the author's correction changes the code the note is on.
func TestSaveKeepsACorrectionThatWasFixed(t *testing.T) {
	dir := savedNote(t, "corrected")
	setCode(t, dir, "def send(client):\n    client.post()\n")
	f, err := Parse(anchored("corrected"))
	if err != nil {
		t.Fatal(err)
	}
	f.Notes[0].Anchor = &Anchor{File: "app.py", Start: 2, End: 2, Snippet: "client.post()"}
	data, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	save(t, dir, data)
	checkKept(t, loadNote(t, dir), "corrected", 2, 2)
}

func TestSaveMovesAnAnchorThatWasNotUpdated(t *testing.T) {
	dir := savedNote(t, "confirmed")
	setCode(t, dir, "import os\n"+sendCode)
	save(t, dir, anchored("confirmed"))
	checkKept(t, loadNote(t, dir), "confirmed", 3, 4)
}

package ship

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/asayenju/yousure/internal/notes"
)

// comment is one line comment to publish, about the code of a note.
type comment struct {
	note notes.Note
	body string
}

// prefixes start an assumption's comment, so a reader knows if anyone checked it.
var prefixes = map[string]string{"unconfirmed": "Not checked:", "confirmed": "Confirmed:", "corrected": "Corrected:"}

// readComments returns the checked comments of file.
func readComments(root, file string) ([]comment, error) {
	if !filepath.IsAbs(file) {
		file = filepath.Join(root, file)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("comments: %w", err)
	}
	var entries []struct {
		Note string `json:"note"`
		Body string `json:"body"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&entries); err != nil {
		return nil, fmt.Errorf("comments: %w", err)
	}
	f, err := notes.Load(root)
	if err != nil {
		return nil, err
	}
	byID := map[string]notes.Note{}
	for _, n := range f.Notes {
		byID[n.ID] = n
	}

	var comments []comment
	seen := map[string]bool{}
	for _, e := range entries {
		n, ok := byID[e.Note]
		body := strings.TrimSpace(e.Body)
		switch {
		case !ok:
			return nil, fmt.Errorf("comments: there is no note %s", e.Note)
		case seen[e.Note]:
			return nil, fmt.Errorf("comments: note %s is there twice", e.Note)
		case n.Anchor == nil:
			return nil, fmt.Errorf("comments: note %s has no anchor, so no line to comment on", e.Note)
		case !anchored(root, n.Anchor):
			return nil, fmt.Errorf("comments: the code of note %s changed: update its anchor and save the notes", e.Note)
		case body == "":
			return nil, fmt.Errorf("comments: the body for note %s is empty", e.Note)
		case strings.Contains(body, "<!--"):
			return nil, fmt.Errorf("comments: the body for note %s holds an HTML comment marker", e.Note)
		case n.Type == "assumption" && !strings.HasPrefix(body, prefixes[n.Status]):
			return nil, fmt.Errorf("comments: note %s is an assumption, so its body must start with %q", e.Note, prefixes[n.Status])
		}
		if id, found := quotedNote(f, body); found {
			return nil, fmt.Errorf("comments: the body for note %s quotes the session (note %s): say it in your own words", e.Note, id)
		}
		seen[e.Note] = true
		comments = append(comments, comment{note: n, body: body})
	}
	return comments, nil
}

// anchored reports whether the noted lines still hold the noted code.
func anchored(root string, a *notes.Anchor) bool {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(a.File)))
	if err != nil {
		return false
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if a.Start > len(lines) {
		return false
	}
	return strings.Contains(strings.Join(lines[a.Start-1:min(a.End, len(lines))], "\n"),
		strings.ReplaceAll(a.Snippet, "\r\n", "\n"))
}

// quotedNote returns the note whose quote from the session text repeats.
func quotedNote(f *notes.File, text string) (id string, found bool) {
	squash := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	published := squash(text)
	for _, n := range f.Notes {
		if n.Evidence == nil {
			continue
		}
		if q := squash(n.Evidence.Quote); utf8.RuneCountInString(q) >= 10 && strings.Contains(published, q) {
			return n.ID, true
		}
	}
	return "", false
}

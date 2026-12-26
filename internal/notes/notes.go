// Package notes reads and checks the files described in docs/notes-format.md.
package notes

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
)

// NoReason is the why of a note whose reason the session does not give.
const NoReason = "no reason recorded"

var (
	types    = []string{"change", "assumption", "rejected", "verification"}
	risks    = []string{"low", "medium", "high"}
	statuses = []string{"unconfirmed", "confirmed", "corrected"}
	people   = []string{"user", "agent"}
)

// File is the notes for one branch.
type File struct {
	Version int      `json:"version"`
	Branch  string   `json:"branch"`
	Intents []Intent `json:"intents"`
	Notes   []Note   `json:"notes"`
}

// Intent is a task that changes serve.
type Intent struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// Note is one recorded claim.
type Note struct {
	ID        string    `json:"id"`
	Intent    string    `json:"intent"`
	Type      string    `json:"type"`
	Text      string    `json:"text"`
	Why       string    `json:"why"`
	Risk      string    `json:"risk"`
	Evidence  *Evidence `json:"evidence"`
	DecidedBy string    `json:"decidedBy"`
	Anchor    *Anchor   `json:"anchor"`
	Status    string    `json:"status"`
	Answer    *string   `json:"answer"`
	Previous  *Previous `json:"previous"`
}

// Evidence is the quote from the session that backs a reason.
type Evidence struct {
	Speaker string `json:"speaker"`
	Quote   string `json:"quote"`
}

// Anchor is the code a note is about.
type Anchor struct {
	File    string `json:"file"`
	Start   int    `json:"start"`
	End     int    `json:"end"`
	Snippet string `json:"snippet"`
	// Hash identifies the text of the lines. Save writes it; see stale.go.
	Hash string `json:"hash,omitempty"`
}

// Previous is a note as it was before its last change.
type Previous struct {
	Text   string  `json:"text"`
	Status string  `json:"status"`
	Answer *string `json:"answer"`
}

// Parse decodes a notes file and rejects one that breaks the format.
func Parse(data []byte) (*File, error) {
	var f File
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("notes: %w", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("notes: unexpected data after the JSON object")
	}
	if err := checkKeys(data); err != nil {
		return nil, fmt.Errorf("notes: %w", err)
	}
	if err := f.validate(); err != nil {
		return nil, fmt.Errorf("notes: %w", err)
	}
	return &f, nil
}

// checkKeys reports a missing field. Decoding into a struct cannot tell a
// missing field from an empty or null one.
func checkKeys(data []byte) error {
	type object = map[string]json.RawMessage
	var file struct {
		Intents []object
		Notes   []object
	}
	var top object
	if err := json.Unmarshal(data, &top); err != nil {
		return err
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return err
	}
	need := func(where string, o object, keys ...string) error {
		for _, k := range keys {
			if _, ok := o[k]; !ok {
				return fmt.Errorf("%s: missing field %q", where, k)
			}
		}
		return nil
	}

	if err := need("file", top, "version", "branch", "intents", "notes"); err != nil {
		return err
	}
	for i, in := range file.Intents {
		if err := need(fmt.Sprintf("intent %d", i), in, "id", "text"); err != nil {
			return err
		}
	}
	for i, n := range file.Notes {
		where := fmt.Sprintf("note %d", i)
		if err := need(where, n, "id", "intent", "type", "text", "why", "risk",
			"evidence", "decidedBy", "anchor", "status", "answer", "previous"); err != nil {
			return err
		}
		for name, keys := range map[string][]string{
			"evidence": {"speaker", "quote"},
			"anchor":   {"file", "start", "end", "snippet"},
			"previous": {"text", "status", "answer"},
		} {
			var nested object // stays nil when the value is null
			if err := json.Unmarshal(n[name], &nested); err != nil {
				return err
			}
			if nested != nil {
				if err := need(where+" "+name, nested, keys...); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (f *File) validate() error {
	if f.Version != 1 {
		return fmt.Errorf("version is %d, want 1", f.Version)
	}
	if f.Branch == "" {
		return errors.New("branch is empty")
	}
	if f.Intents == nil || f.Notes == nil {
		return errors.New("intents and notes must be lists, not null")
	}

	intents := map[string]bool{}
	for _, in := range f.Intents {
		if in.ID == "" || intents[in.ID] {
			return fmt.Errorf("empty or duplicate intent id %q", in.ID)
		}
		intents[in.ID] = true
		if !oneLine(in.Text) {
			return fmt.Errorf("intent %s: text must be one non-empty line", in.ID)
		}
	}

	ids := map[string]bool{}
	for _, n := range f.Notes {
		if n.ID == "" || ids[n.ID] {
			return fmt.Errorf("empty or duplicate note id %q", n.ID)
		}
		ids[n.ID] = true
		if !intents[n.Intent] {
			return fmt.Errorf("note %s: unknown intent %q", n.ID, n.Intent)
		}
		if err := n.validate(); err != nil {
			return fmt.Errorf("note %s: %w", n.ID, err)
		}
	}
	return nil
}

func (n *Note) validate() error {
	for _, c := range []struct {
		field, value string
		allowed      []string
	}{
		{"type", n.Type, types},
		{"risk", n.Risk, risks},
		{"status", n.Status, statuses},
		{"decidedBy", n.DecidedBy, people},
	} {
		if !slices.Contains(c.allowed, c.value) {
			return fmt.Errorf("%s is %q, want one of %s", c.field, c.value, strings.Join(c.allowed, ", "))
		}
	}
	if !oneLine(n.Text) {
		return errors.New("text must be one non-empty line")
	}
	if n.Risk != "low" && n.DecidedBy == "user" && (n.Evidence == nil || n.Evidence.Speaker != "user") {
		return errors.New("decidedBy is user, which needs a quote from the user")
	}
	if strings.TrimSpace(n.Why) == "" {
		return fmt.Errorf("why is empty, use %q", NoReason)
	}
	if e := n.Evidence; e != nil {
		if !slices.Contains(people, e.Speaker) {
			return fmt.Errorf("evidence speaker is %q, want user or agent", e.Speaker)
		}
		if strings.TrimSpace(e.Quote) == "" {
			return errors.New("evidence quote is empty")
		}
	} else if n.Risk != "low" && n.Why != NoReason {
		return fmt.Errorf("%s risk note has no quote, so why must be %q", n.Risk, NoReason)
	}
	if a := n.Anchor; a != nil {
		switch {
		case !filepath.IsLocal(a.File):
			return fmt.Errorf("anchor file %q must be a path inside the repository", a.File)
		case a.Start < 1:
			return fmt.Errorf("anchor start is %d, want 1 or more", a.Start)
		case a.End < a.Start:
			return fmt.Errorf("anchor end %d is before start %d", a.End, a.Start)
		case strings.TrimSpace(a.Snippet) == "":
			return errors.New("anchor snippet is empty")
		}
	}
	if err := checkAnswer(n.Status, n.Answer); err != nil {
		return err
	}
	if p := n.Previous; p != nil {
		if !oneLine(p.Text) || !slices.Contains(statuses, p.Status) {
			return errors.New("previous needs a one-line text and a valid status")
		}
		if err := checkAnswer(p.Status, p.Answer); err != nil {
			return fmt.Errorf("previous: %w", err)
		}
	}
	return nil
}

// checkAnswer requires an answer exactly when the note was corrected.
func checkAnswer(status string, answer *string) error {
	has := answer != nil && strings.TrimSpace(*answer) != ""
	if status == "corrected" && !has {
		return errors.New("corrected needs an answer")
	}
	if status != "corrected" && answer != nil {
		return fmt.Errorf("answer must be null when status is %s", status)
	}
	return nil
}

func oneLine(s string) bool {
	return strings.TrimSpace(s) != "" && !strings.ContainsAny(s, "\r\n")
}

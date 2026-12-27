package ship

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/asayenju/yousure/internal/git"
	"github.com/asayenju/yousure/internal/notes"
)

// comment is one line comment to publish, about the code of a note.
type comment struct {
	note  notes.Note
	body  string
	lines []string // the noted code, to find it again after the commit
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
		case body == "":
			return nil, fmt.Errorf("comments: the body for note %s is empty", e.Note)
		case strings.Contains(body, "<!--"):
			return nil, fmt.Errorf("comments: the body for note %s holds an HTML comment marker", e.Note)
		case n.Type == "assumption" && !strings.HasPrefix(body, prefixes[n.Status]):
			return nil, fmt.Errorf("comments: note %s is an assumption, so its body must start with %q", e.Note, prefixes[n.Status])
		}
		lines := anchored(root, n.Anchor)
		if lines == nil {
			return nil, fmt.Errorf("comments: the code of note %s changed: update its anchor and save the notes", e.Note)
		}
		if id, found := quotedNote(f, body); found {
			return nil, fmt.Errorf("comments: the body for note %s quotes the session (note %s): say it in your own words", e.Note, id)
		}
		seen[e.Note] = true
		comments = append(comments, comment{note: n, body: body, lines: lines})
	}
	return comments, nil
}

// anchored returns the noted lines, or nil if they no longer hold the noted code.
func anchored(root string, a *notes.Anchor) []string {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(a.File)))
	if err != nil {
		return nil
	}
	lines := splitLines(string(data))
	if a.Start > len(lines) {
		return nil
	}
	lines = lines[a.Start-1 : min(a.End, len(lines))]
	if !strings.Contains(strings.Join(lines, "\n"), strings.ReplaceAll(a.Snippet, "\r\n", "\n")) {
		return nil
	}
	return lines
}

func splitLines(text string) []string {
	return strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
}

// committedStart returns the line the noted code starts on in HEAD, where a hook
// may have moved it. Of several copies it takes the nearest to near.
func committedStart(root, file string, code []string, near int) (start int, found bool) {
	text, err := git.Output(root, "cat-file", "blob", "HEAD:"+file)
	if err != nil {
		return 0, false
	}
	lines := splitLines(text)
	same := func(a, b string) bool { return strings.TrimSpace(a) == strings.TrimSpace(b) }
	for i := 0; i+len(code) <= len(lines); i++ {
		if slices.EqualFunc(lines[i:i+len(code)], code, same) && (!found || max(i+1-near, near-i-1) < max(start-near, near-start)) {
			start, found = i+1, true
		}
	}
	return start, found
}

// reviewBody is the text of the review that holds the line comments.
const reviewBody = "Notes on the changed lines, from yousure."

// marker ends each comment, and tells a later run what was posted.
var marker = regexp.MustCompile(`<!-- yousure:note id=(.*?) code=(\S*) status=(\S+) -->`)

type lineComment struct {
	Path      string `json:"path"`
	Line      int    `json:"line"`
	Side      string `json:"side"`
	StartLine int    `json:"start_line,omitempty"`
	StartSide string `json:"start_side,omitempty"`
	Body      string `json:"body"`
}

// postedComment is a line comment already on the PR.
type postedComment struct {
	ID      int64  `json:"id"`
	Path    string `json:"path"`
	Body    string `json:"body"`
	ReplyTo int64  `json:"in_reply_to_id"`
}

// superseded is what an outdated comment is rewritten to.
const superseded = "Superseded: see the newer comment on this change."

// signed ends body with the marker.
func signed(body, id, code, status string) string {
	return fmt.Sprintf("%s\n\n<!-- yousure:note id=%s code=%s status=%s -->", body, id, code, status)
}

// postComments puts the comments on the PR, as one review. A comment posted
// before is left alone, or rewritten if its assumption has been answered since.
// One about code that changed since is replaced by a new one.
func postComments(s *State, prURL string, comments []comment, w io.Writer) error {
	if len(comments) == 0 {
		return nil
	}
	u, err := url.Parse(prURL)
	if err != nil {
		return err
	}
	// https://host/owner/repo/pull/number
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 4 || parts[2] != "pull" {
		return fmt.Errorf("%s is not a pull request URL", prURL)
	}
	repo := "repos/" + parts[0] + "/" + parts[1] + "/pulls/"
	existing, err := list[postedComment](s.Root, u.Host, repo+parts[3]+"/comments")
	if err != nil {
		return err
	}
	ranges, err := prHunks(s.Root, u.Host, repo+parts[3]+"/files")
	if err != nil {
		return err
	}

	// One comment that cannot be edited must not keep the others back.
	var errs []error
	patch := func(id int64, body string) bool {
		err := send(s.Root, u.Host, "PATCH", fmt.Sprintf("%scomments/%d", repo, id), map[string]string{"body": body})
		errs = append(errs, err)
		return err == nil
	}
	var add []lineComment
	var missed []string
	var outdated, replaced []string // the bodies, for those with and without a new comment
	var outdatedIDs, replacedIDs []int64
	already, rewritten := 0, 0
	for _, c := range comments {
		a := c.note.Anchor
		file := path.Clean(filepath.ToSlash(a.File))
		body := signed(c.body, c.note.ID, a.Hash, c.note.Status)

		var current *postedComment // about the code as it is
		var stale []int64          // about code that has changed
		posted := false
		for i, p := range existing {
			m := marker.FindStringSubmatch(p.Body)
			switch {
			case p.ReplyTo != 0 || p.Path != file || m == nil || m[1] != c.note.ID || m[3] == "superseded":
			case m[2] == a.Hash:
				current, posted = &existing[i], posted || m[3] == c.note.Status
			default:
				stale = append(stale, p.ID)
			}
		}
		supersede := func(ids []int64) {
			for _, id := range ids {
				outdatedIDs = append(outdatedIDs, id)
				outdated = append(outdated, signed(superseded, c.note.ID, a.Hash, "superseded"))
			}
		}
		switch {
		case posted:
			already++
			supersede(stale)
			continue
		case current != nil:
			if patch(current.ID, body) {
				rewritten++
			}
			supersede(stale)
			continue
		}

		start, found := committedStart(s.Root, file, c.lines, a.Start)
		from, to, ok := fit(start, start+len(c.lines)-1, ranges[file])
		if !found || !ok {
			missed = append(missed, fmt.Sprintf("%s (%s:%d)", c.note.ID, file, a.Start))
			// The old comment must not go on saying what no longer holds.
			if len(stale) > 0 {
				replacedIDs = append(replacedIDs, stale[len(stale)-1])
				replaced = append(replaced, body)
				supersede(stale[:len(stale)-1])
			}
			continue
		}
		lc := lineComment{Path: file, Line: to, Side: "RIGHT", Body: body}
		if from < to {
			lc.StartLine, lc.StartSide = from, "RIGHT"
		}
		add = append(add, lc)
		supersede(stale)
	}

	if len(add) > 0 {
		head, err := git.Output(s.Root, "rev-parse", "HEAD")
		if err != nil {
			return err
		}
		review := map[string]any{"commit_id": head, "event": "COMMENT", "body": reviewBody, "comments": add}
		if err := send(s.Root, u.Host, "POST", repo+parts[3]+"/reviews", review); err != nil {
			return errors.Join(append(errs, err)...)
		}
		fmt.Fprintln(w, "commented on", len(add), "places")
	}
	// Only now, so that nothing points at a comment that was not posted.
	for i, id := range outdatedIDs {
		patch(id, outdated[i])
	}
	for i, id := range replacedIDs {
		if patch(id, replaced[i]) {
			rewritten++
		}
	}
	if rewritten > 0 {
		fmt.Fprintln(w, "rewritten:", rewritten)
	}
	if already > 0 {
		fmt.Fprintln(w, "already posted:", already)
	}
	for _, m := range missed {
		fmt.Fprintln(w, "not placed:", m)
	}
	return errors.Join(errs...)
}

// list returns every item of a GitHub API list.
func list[T any](root, host, endpoint string) ([]T, error) {
	out, err := gh(root, "api", "--hostname", host, "--paginate", endpoint)
	if err != nil {
		return nil, err
	}
	// Some versions of gh print one list for each page.
	var all []T
	dec := json.NewDecoder(strings.NewReader(out))
	for dec.More() {
		var page []T
		if err := dec.Decode(&page); err != nil {
			return nil, fmt.Errorf("gh api: %w", err)
		}
		all = append(all, page...)
	}
	return all, nil
}

// send makes a GitHub API request with value as its JSON body.
func send(root, host, method, endpoint string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp("", "yousure-api-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	_, err = gh(root, "api", "--hostname", host, "--method", method, endpoint, "--input", file.Name())
	return err
}

// quotedNote returns the note whose quote from the session text repeats.
func quotedNote(f *notes.File, text string) (id string, found bool) {
	// Case is ignored: a quote starting a sentence is still the quote.
	squash := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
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
